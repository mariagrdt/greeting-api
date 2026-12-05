# greeting-api

## Table of contents
- [Description](#description)
- [Instructions](#instructions)
- [Usage](#usage)
- [Technical Choices](#technical-choices)
- [Project Architecture](#project-architecture)
- [Limits & Next Steps](#limits--next-steps)
- [Resources](#resources)

## Description

A small HTTP service written in Go: a client sends a `GET` request to `/hello` with a first name and a last name, and the server answers with a greeting, or a `400` error if one is missing.

It is built for the Wiremind technical test: the service is containerized and deployed on a GKE cluster, reachable over plain HTTP on a public IP.

## Instructions

### Requirements

### Run locally

```bash
git clone https://github.com/mariagrdt/greeting-api.git
cd greeting-api
go run .
```
The server listens on port `8080`.

### Build the image

The GKE nodes are x86 (`amd64`), so the image must be built for `linux/amd64`, even from an ARM Mac.
 
**Test locally** (native architecture):
 
```bash
docker build -f Containerfile -t greeting-api:dev .
docker run --rm -p 8080:8080 greeting-api:dev
```

**Build for the cluster and push to Artifact Registry:**
 
```bash
gcloud auth configure-docker europe-west4-docker.pkg.dev
docker buildx build --platform linux/amd64 -f Containerfile \
  -t europe-west4-docker.pkg.dev/<PROJECT_ID>/greeting-api/greeting-api:v1 \
  --push .
```
 
**With Cloud Build** (`cloudbuild.yaml`, builds on x86 machines):
```bash
gcloud builds submit --region europe-west4 \
  --default-buckets-behavior regional-user-owned-bucket
```
 
The Cloud Build step succeeds, but the push fails in this project: the Cloud Build service account has no write access to Artifact Registry, and my Editor role can't grant IAM roles. I asked for the role. In the meantime, the image was built locally with `buildx` and pushed with my own account.

 
```bash
gcloud builds submit --region europe-west4 \
  --default-buckets-behavior regional-user-owned-bucket
```
 
Cloud Build is the preferred way: the image is built on x86 machines, the same way for everyone, whatever their laptop (ARM Mac, x86 PC…), and every build is recorded with its logs.
 
`cloudbuild.yaml` runs: `docker build` → **Trivy scan** (`--severity HIGH,CRITICAL --exit-code 1`) → push. If Trivy finds a high or critical vulnerability, the build fails and the image is never pushed.
 
In this project, Cloud Build runs as the default compute service account, which has almost no permissions. My Editor role lets me manage bucket permissions, but not Artifact Registry or project permissions. So:
 
| Problem | What I did |
|---|---|
| The service account can't read the source in the Cloud Build bucket | Granted `roles/storage.objectViewer` on this bucket only |
| It can't write logs to Cloud Logging | Created my own logs bucket and granted `roles/storage.objectUser` + `roles/storage.legacyBucketReader` on it (`logsBucket` + `GCS_ONLY` in `cloudbuild.yaml`) |
| It can't push the image to Artifact Registry | **Can't fix with my role.** The build step succeeds, the push is denied (`artifactregistry.repositories.uploadArtifacts`). |
 
That's why the image currently in Artifact Registry was built locally with `buildx --platform linux/amd64` and pushed with my own account.
 
**Once the service account has the missing roles** (`roles/artifactregistry.writer` on the repository, `roles/logging.logWriter` on the project):
 
1. In `cloudbuild.yaml`, replace `logsBucket` + `GCS_ONLY` with `logging: CLOUD_LOGGING_ONLY` (centralized logs, searchable in the console).
2. Build with `gcloud beta builds submit` (same flags as above) to stream the logs.
3. Delete the temporary logs bucket: `gcloud storage rm --recursive gs://<PROJECT_ID>-build-logs`.
If only `roles/artifactregistry.writer` is granted, keep the logs bucket and run `gcloud builds submit` as is.
 
### Deploy on GKE
 
TODO
 
## Usage

### Live URL
http://35.204.161.94/hello?firstname=Maria&lastname=Makarova

Health check: http://35.204.161.94/healthz

### Route
 
`GET /hello?firstname=<firstname>&lastname=<lastname>`
 
| Case | Status | Response |
|---|---|---|
| Both arguments given | `200 OK` | `Hello <firstname> <lastname>` |
| An argument is missing or empty | `400 Bad Request` | `400 Bad Request: firstname and lastname are required` |
| Any other route | `404 Not Found` | `404 page not found` |

### Examples

```bash
curl -i "localhost:8080/hello?firstname=Maria&lastname=Makarova"
# HTTP/1.1 200 OK
# Hello Maria Makarova
 
curl -i "localhost:8080/hello?firstname=Maria"
# HTTP/1.1 400 Bad Request
# 400 Bad Request: firstname and lastname are required
```

## Technical Choices

### Language: Go
 
I chose Go because it fits this project better. It is a small service: Go builds a single executable, with the web server included in the standard library (`net/http`), so there are no external dependencies.
 
In Python, the image would need the interpreter, the libraries and a server like gunicorn: more parts to install, update and scan with Trivy. With Go, the image is lighter: it downloads and starts faster when Kubernetes creates new pods, and the attack surface is smaller.
 
I first wrote a Python (Flask) version, which also worked, but Go is simpler to ship and to secure for this kind of service.

### API behaviour

- **A missing argument returns `400`, not `500`.** It is a client mistake (4xx), not a server error (5xx). The message says what is missing, so the client knows how to fix the request.
- **Errors are plain text** (`text/plain`), not an HTML page: this is an API, mostly called by programs, not a website.
- **Plain text is also safer:** the user input is sent back in the response. With `text/plain`, the browser displays it as text and never executes it (no XSS).
- **Port `8080`:** ports below 1024 need root privileges. With `8080`, the service can run as a non-root user.

### Health check: `/healthz`

`GET /healthz` → `200 OK` and `ok`
 
Kubernetes calls this route regularly (liveness and readiness probes) to check that the server is alive and ready to receive traffic.
 
I chose an HTTP check rather than a TCP check: a TCP check only proves the port is open, while an HTTP check proves the Go code actually answers.

### Container image

The `Containerfile` uses a multi-stage build:
 
1. **Build stage** (`golang:1.27.4-alpine`): compiles the server into a static binary, with cgo disabled (`CGO_ENABLED=0`), so it doesn't depend on the C library (libc).
2. **Runtime stage** (`gcr.io/distroless/static-debian13:nonroot`): copies only this binary into a distroless image, with no shell and no package manager, and runs it as a non-root user (`65532`).
Result: a very small image, with a reduced attack surface.
 
- **Base images pinned by tag + digest** (`golang:1.27.4-alpine@sha256:...`), not `latest`: the tag is for humans (readable), the digest guarantees the exact same image at every build, even if the tag is moved. Every image change is a deliberate, traceable change. In production, Renovate or Dependabot would open a PR when a new version is released, and a Trivy scan in CI would flag vulnerabilities in the base images.
- **No shell in the image**: to debug, I use the logs, `/healthz`, and `kubectl debug` if I need a shell.

### Kubernetes setup


## Limits & Next Steps
 
- **No HTTPS:** the service is exposed over plain HTTP on a raw IP, as asked. In production, I would:
  - use a domain name, with a DNS `A` record pointing to a reserved static IP;
  - add an Ingress in front of the Service (which becomes internal, `ClusterIP`), listening on `443` and redirecting `80` to `443`;
  - let cert-manager (Let's Encrypt) or a Google-managed certificate issue and renew the TLS certificate.
  TLS is terminated at the Ingress: the Go server stays plain HTTP on `8080`, and certificates are managed in one place, not in each app.
- **Spot VM:** the cluster runs on a Spot VM, which Google can reclaim at any time. A short downtime is possible.
- **Manual setup:** the Artifact Registry repository was created by hand for this test. In production, it would be managed with Terraform, with a dedicated service account for Cloud Build holding only the roles it needs.
- **Logs:** plain text for now. In production, I would write structured JSON logs to stdout with `log/slog`, so they can be collected and searched (Loki, Elasticsearch).
## Resources
 
- [Go: Writing Web Applications (net/http)](https://go.dev/doc/articles/wiki/)
- [net/http package documentation](https://pkg.go.dev/net/http)
- AI was used as a tutor to understand concepts. The code was written and is understood by me.
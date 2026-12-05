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
 
### Deploy on GKE
 
TODO
 
## Usage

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
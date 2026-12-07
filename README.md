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

### Run locally

```bash
git clone https://github.com/mariagrdt/greeting-api.git
cd greeting-api
go run .
```

### Configuration

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | Port the server listens on |

```bash
PORT=9090 go run .
```

On the cluster, `PORT` is set in `k8s/deployment.yaml` (`env`).

### Build the image

The GKE nodes are x86 (`amd64`), so the image must be built for `linux/amd64`, even from an ARM Mac (my case).
 
**Test locally** (native architecture):
 
```bash
docker build -f Containerfile -t greeting-api:dev .
docker run --rm -p 8080:8080 greeting-api:dev
```

**Build for the cluster and push to Artifact Registry:**
 
```bash
gcloud auth configure-docker europe-west4-docker.pkg.dev
docker buildx build --platform linux/amd64 -f Containerfile \
  -t europe-west4-docker.pkg.dev/<PROJECT_ID>/greeting-api/greeting-api:v3 \
  --push .
```
 
**With Cloud Build** (preferred method):

```bash
gcloud builds submit --region europe-west4 \
  --default-buckets-behavior regional-user-owned-bucket
```

Cloud Build builds the image on x86 machines, the same way for everyone whatever their laptop (ARM Mac, x86 PC…), and every build is recorded with its logs. `cloudbuild.yaml` runs: `docker build` → Trivy scan (`--severity HIGH,CRITICAL --exit-code 1`) → push. If Trivy finds a high or critical vulnerability, the build fails and the image is never pushed.
 
#### Why the image was built with `buildx` for this test

Cloud Build runs as the project's default compute service account, which has almost no permissions. My Editor role lets me manage bucket permissions, but not Artifact Registry or project permissions:

| Problem | What I did |
|---|---|
| The service account can't read the source in the Cloud Build bucket | Granted `roles/storage.objectViewer` on this bucket only |
| It can't write logs to Cloud Logging | Created my own logs bucket and granted `roles/storage.objectUser` + `roles/storage.legacyBucketReader` on it (`logsBucket` + `GCS_ONLY` in `cloudbuild.yaml`) |
| It can't push the image to Artifact Registry | **Can't fix with my role.** The build and Trivy steps succeed, the push is denied (`artifactregistry.repositories.uploadArtifacts`). |

So the image was built locally for `linux/amd64` with `buildx` and pushed with my own account.

**Once the service account has the missing roles** (`roles/artifactregistry.writer` on the repository, `roles/logging.logWriter` on the project):

1. In `cloudbuild.yaml`, replace `logsBucket` + `GCS_ONLY` with `logging: CLOUD_LOGGING_ONLY` (centralized logs, searchable in the console).
2. Build with `gcloud beta builds submit` to stream the logs:
   ```bash
   gcloud beta builds submit --region europe-west4 \
     --default-buckets-behavior regional-user-owned-bucket
   ```
3. Delete the temporary logs bucket: `gcloud storage rm --recursive gs://<PROJECT_ID>-build-logs`.

If only `roles/artifactregistry.writer` is granted, keep the logs bucket and run `gcloud builds submit` as is.
 
### Deploy on GKE
 
```bash
# Connect kubectl to the cluster
gcloud container clusters get-credentials <CLUSTER_NAME> --location <LOCATION>
 
# Check the manifests without changing anything, then apply them
kubectl apply --dry-run=server -f k8s/
kubectl apply -f k8s/
 
# Follow the rollout, check the pods and get the public IP
kubectl rollout status deployment/greeting-api
kubectl get pods
kubectl get service greeting-api      # EXTERNAL-IP column
```

**Check which version is running and read the logs:**

```bash
kubectl get deployment greeting-api -o wide   # IMAGES column: ...:v3
kubectl logs -l app=greeting-api              # JSON logs of all the pods (label selector)
```

**Deploy a new version:** build and push the image with a new tag (e.g. `v4`), update `image:` in `k8s/deployment.yaml`, then `kubectl apply -f k8s/`. Kubernetes replaces the pods one by one (rolling update): a new pod only receives traffic once its readiness probe passes, so the service is never down.

**Roll back:**

```bash
kubectl rollout history deployment/greeting-api   # list of revisions
kubectl rollout undo deployment/greeting-api      # back to the previous revision
kubectl apply -f k8s/                             # back to what the manifest (and Git) says
```

To debug a pod: `kubectl describe pod <name>` (Events at the bottom), then `kubectl logs <name>`.
 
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
- **Plain text responses, not HTML:** this is an API, called by programs (curl, other services), not a website. Plain text is simpler for them to read than an HTML page.
- **Safer against XSS:** the response repeats what the user sent (first and last name). If someone sends code as a name (e.g. `<script>...</script>`), a browser would run it in an HTML page. In plain text, it is only displayed, never run.
- **Port `8080`:** ports below 1024 need root privileges. With `8080`, the service can run as a non-root user.

### Health check: `/healthz`

`GET /healthz` → `200 OK` and `ok`
 
Kubernetes calls this route regularly (liveness and readiness probes) to check that the server is alive and ready to receive traffic.
 
I chose an HTTP check rather than a TCP check: a TCP check only proves the port is open, while an HTTP check proves the Go code actually answers.

### Logs

The server writes structured JSON logs to stdout with `log/slog` (Go standard library, no dependency):

- one line at startup (`server starting`, with the port);
- one line per request on `/hello` and unknown routes (404): path, status code, duration in milliseconds;
- one line if the server can't start (e.g. port already in use), then it exits with code `1` so Kubernetes sees a failure and restarts the container.

```json
{"time":"...","level":"INFO","msg":"request","path":"/hello","status":200,"duration_ms":0.05}
```

- **Logged by hand in each handler:** `/hello` and the catch-all `/` (404) call a small `logRequest` function. It is simple and enough for a service with one route; with more routes, a logging middleware would be better (see Limits).
- **JSON on stdout:** Kubernetes collects stdout, and each field (`level`, `status`…) can be searched and filtered in Cloud Logging, ELK or Loki, without fragile parsing rules. The collection itself is the platform's job (an agent like Vector or Fluent Bit), not the app's. Writing to stdout also works with the read-only filesystem.
- **No personal data in logs:** `firstname` and `lastname` are not logged (GDPR). Logs describe the service's behaviour (path, status, duration), not user data.
- **`/healthz` is not logged:** it's an internal check called every few seconds by the Kubernetes probes (about 50,000 lines a day with 2 pods). These lines would drown the real requests. If a probe fails, Kubernetes already shows it in the pod Events (`kubectl describe pod`).

### Container image

The `Containerfile` uses a multi-stage build:
 
1. **Build stage** (`golang:1.27.4-alpine`): compiles the server into a static binary, with cgo disabled (`CGO_ENABLED=0`), so it doesn't depend on the C library (libc).
2. **Runtime stage** (`gcr.io/distroless/static-debian13:nonroot`): copies only this binary into a distroless image, with no shell and no package manager, and runs it as a non-root user (`65532`).

Result: a very small image (~10 MB), with a reduced attack surface. A Trivy scan of the image reports no vulnerabilities. 
 
- **Base images pinned by tag + digest** (`golang:1.27.4-alpine@sha256:...`), not `latest`: the tag is for humans (readable), the digest guarantees the exact same image at every build, even if the tag is moved. Every image change is a deliberate, traceable change. In production, Renovate or Dependabot would open a PR when a new version is released, and a Trivy scan in CI would flag vulnerabilities in the base images.
- **No shell in the image**: to debug, I use the logs, `/healthz`, and `kubectl debug` if I need a shell.

### Kubernetes setup
 
Two manifests in `k8s/`:
 
**`deployment.yaml`**
- **2 replicas**: if one pod fails or restarts, the other keeps serving traffic.
- **Probes on `/healthz`**:
  - readiness every 5 s: if it fails 3 times (~15 s), the Service stops sending traffic to the pod;
  - liveness every 10 s: if it fails 3 times (~30 s), the container is restarted.
  Readiness reacts fast to protect traffic; liveness is more tolerant, to avoid restarting a pod that is only slow for a moment.
- **Resources**, based on measurements (`kubectl top pods`: ~1m CPU, ~1Mi memory at rest):
  - requests `50m` CPU / `32Mi` memory: reserved on the node, used by the scheduler to place the pod;
  - memory limit `64Mi`: a memory leak can't take down the node (the container is OOMKilled and restarted);
  - **no CPU limit**: a CPU limit can throttle the pod even when the node has idle CPU. The CPU request still guarantees its share.
- **`securityContext`**, following the [Pod Security Standards](https://kubernetes.io/docs/concepts/security/pod-security-standards/) `restricted` profile: `runAsNonRoot`, `allowPrivilegeEscalation: false`, all Linux capabilities dropped, `seccompProfile: RuntimeDefault`. Plus `readOnlyRootFilesystem: true`, since the server writes no files. The image is already non-root: Kubernetes enforces it and locks down the rest.
- **Image pinned to `v3`**, built for `linux/amd64`.

**`service.yaml`**
- **Type `LoadBalancer`**: Google creates a load balancer with a public IP, as asked (plain HTTP on a raw IP).
- **Port `80` → `targetPort` `8080`**: clients use the standard HTTP port, the container listens on `8080` without special privileges.
- **Selector `app: greeting-api`**: the Service finds the pods by their label, and follows them when they are recreated.

### What goes in CI / at runtime, not in the image
 
**The image contains only the binary**: no secrets, no environment-specific configuration. The same image can run in dev, staging and production without being rebuilt.

| In the image | In CI | At runtime |
|---|---|---|
| The compiled binary | Tests, image build, Trivy scan, push to the registry | Configuration through environment variables (e.g. `PORT`) |
| | | Secrets through Kubernetes Secrets |
| | | Replicas, resources, probes, security settings (Kubernetes manifests) |

**Secrets:** this service has none. If it needed one (e.g. a database password), it would be stored in a Kubernetes Secret, ideally synced from a vault (Vault or Google Secret Manager) with External Secrets, and injected at runtime as an environment variable: never in the image or in Git.

How it would fit together in production (with GitLab CI and ArgoCD):

```
1. CI (pipeline)               2. Deployment (CD)                  3. Runtime
GitLab CI / GitHub Actions    ArgoCD                             Kubernetes
─────────────────────────     ──────────────────────────         ─────────────────────────
• tests                       • reads the manifests in Git       • starts the pods
• image build                 • renders them with Kustomize      • gives them their config:
• Trivy scan                    (base + prod overlay)              PORT, secrets…
• image push                  • applies them to the cluster      • watches them (probes)
• updates the image tag
  in Git
```


**Already in place:** 
- `cloudbuild.yaml` describes the CI pipeline (build → Trivy → push). It works up to the scan; only the push is blocked by the service account permissions.
- The port is read from the `PORT` environment variable, set in `k8s/deployment.yaml`: an example of configuration given at runtime.
- Deployment is a manual `kubectl apply -f k8s/` with plain manifests.

 
**What I would add in production:**
- A CI pipeline triggered on every push, tagging the image with the commit SHA, so we always know which code is running.
- Automated deployment with GitOps (ArgoCD): the CI updates the image tag in the manifests, and ArgoCD syncs the cluster from Git. Every change goes through a reviewed merge request, and a rollback is a `git revert`.

## Project Architecture
 
```
greeting-api/
├── main.go             # the HTTP server (/hello, /healthz, 404 for other routes)
├── go.mod              # Go module definition
├── Containerfile       # multi-stage build → distroless image
├── cloudbuild.yaml     # CI: build → Trivy scan → push
├── k8s/
│   ├── deployment.yaml # 2 replicas, probes, resources, securityContext
│   └── service.yaml    # LoadBalancer, port 80 → 8080
├── .gitignore
└── README.md
```
 
Request flow:
 
```
client ──► public IP :80 (Google load balancer) ──► Service greeting-api ──┬──► pod 1 :8080
                                                                           └──► pod 2 :8080
                                                   image pulled from Artifact Registry
```

## Limits & Next Steps
 
- **No HTTPS:** the service is exposed over plain HTTP on a raw IP, as asked. In production, I would:
  - use a domain name, with a DNS `A` record pointing to a reserved static IP;
  - add an Ingress in front of the Service (which becomes internal, `ClusterIP`), listening on `443` and redirecting `80` to `443`;
  - let cert-manager (Let's Encrypt) or a Google-managed certificate issue and renew the TLS certificate.
  TLS is terminated at the Ingress: the Go server stays plain HTTP on `8080`, and certificates are managed in one place, not in each app.
- **Single node, Spot VM:** the cluster has one node, a Spot VM that Google can reclaim at any time. The 2 replicas protect against a pod failure, not a node failure: a short downtime is possible. In production: several nodes across zones, pods spread across them, and a cluster autoscaler.
- **Request logging is done by hand:** each handler (`/hello`, and the catch-all `/` for 404s) calls `logRequest` itself. In production, a logging middleware would log every request in one place. An Ingress would also log all HTTP traffic, outside the app.
- **No graceful shutdown:** on `SIGTERM` (sent by Kubernetes when it stops a pod, e.g. during a rolling update), the server stops at once, so an in-flight request could be cut. Next step: catch `SIGTERM` and call `http.Server.Shutdown` to finish in-flight requests before exiting.
- **No CI pipeline on push yet:** `cloudbuild.yaml` describes the build, but nothing runs automatically on each push (see "What goes in CI / at runtime" above). With GitHub Actions or GitLab CI, the stages would be the same: `go vet`, image build, Trivy scan, push.
- **No autoscaling:** in production, I would add a HorizontalPodAutoscaler based on CPU usage (relative to the CPU request), with a minimum and a maximum number of replicas.
- **Simple YAML manifests:** fine for a single environment. With several environments, I would use Kustomize overlays (image, replicas per environment).
- **Manual setup:** the Artifact Registry repository was created by hand for this test. In production, it would be managed with Terraform, and Cloud Build would get its own dedicated service account with only the roles it needs, like the `gke-nodes` account used by the cluster nodes.
- **Observability:** logs are structured JSON, but there are no metrics yet. Next step: expose a `/metrics` endpoint (Prometheus client library) with a request counter and a duration histogram, scraped by Prometheus, with a Grafana dashboard (rate, errors, duration) and alerts. 

## Resources
 
- [Go: Writing Web Applications (net/http)](https://go.dev/doc/articles/wiki/)
- [net/http package documentation](https://pkg.go.dev/net/http)
- [Kubernetes: Pod Security Standards](https://kubernetes.io/docs/concepts/security/pod-security-standards/)
- [Distroless images](https://github.com/GoogleContainerTools/distroless)
- AI was used as a tutor to understand concepts. The code was written and is understood by me.
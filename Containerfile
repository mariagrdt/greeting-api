# Multi-stage build:
#   1. "build" stage: compile the Go server into a single static binary
#   2. final stage: copy only the binary into a minimal distroless image
# Result: a very small image, no shell, runs as non-root.


# Base images pinned by tag (readable) + digest (reproducible).
# --- Stage 1: build ---
# CGO_ENABLED=0 -> static binary, no dependency on the C library (libc),
# so it can run in distroless/static, which has no libc.
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
WORKDIR /greeting-api
COPY go.* main.go ./
RUN CGO_ENABLED=0 go build -o hello .


# --- Stage 2: runtime ---
# distroless/static: no shell, no package manager -> small attack surface.
# :nonroot (65532) -> the server doesn't run as root.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS runner
COPY --from=build /greeting-api/hello /greeting-api/
USER 65532
EXPOSE 8080
ENTRYPOINT ["/greeting-api/hello"]
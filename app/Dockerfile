# syntax=docker/dockerfile:1

# One Dockerfile, two runtime targets: `frontend` and `worker`
# build from the same module and differ only in the binary they
# run, so compose selects a stage with `target:` instead of the
# repository carrying two nearly identical files.
#
# Build context is app/.

ARG GO_VERSION=1.26.6
ARG TAILWIND_VERSION=4.3.3

# --- stylesheet ---------------------------------------------
# On the Go toolchain image because it is pulled anyway and
# carries curl and glibc, which is all the standalone Tailwind
# CLI needs. That CLI embeds its own runtime, so Node never
# enters the build.
FROM golang:${GO_VERSION} AS css
ARG TAILWIND_VERSION
WORKDIR /src

# The architecture is read from the running stage rather than
# from a build argument, so the download works the same under
# every builder and under emulation.
RUN set -eu; \
    case "$(uname -m)" in \
      x86_64) arch=x64 ;; \
      aarch64 | arm64) arch=arm64 ;; \
      *) echo "unsupported build architecture: $(uname -m)" >&2; exit 1 ;; \
    esac; \
    curl -fsSL -o /usr/local/bin/tailwindcss \
    "https://github.com/tailwindlabs/tailwindcss/releases/download/v${TAILWIND_VERSION}/tailwindcss-linux-${arch}"; \
    chmod +x /usr/local/bin/tailwindcss

# The whole context: Tailwind v4 decides which utilities to
# keep by scanning the sources around the stylesheet, so the
# templates have to be there when it runs.
COPY . .
RUN tailwindcss --input web/app.css --output web/static/app.css --minify

# --- binaries -----------------------------------------------
FROM golang:${GO_VERSION} AS build
WORKDIR /src

# Manifests first, so a source-only change keeps the download
# layer.
COPY go.mod go.sum ./
RUN --mount=type=cache,id=gomod,target=/go/pkg/mod \
    go mod download

COPY . .
# The Go source embeds web/ with embed.FS, so the compiled
# stylesheet has to be in the tree before the compiler reads
# it.
COPY --from=css /src/web/static/app.css ./web/static/app.css

# A directory output builds both commands in one pass, each
# binary named after its package.
RUN --mount=type=cache,id=gomod,target=/go/pkg/mod \
    --mount=type=cache,id=gobuild,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o /out/ ./cmd/frontend ./cmd/worker

# --- runtime ------------------------------------------------
# Distroless static: the binaries are static and need only CA
# certificates and time zone data. No shell, no package
# manager, and UID 65532 out of the box.
#
# No init process: the Go runtime installs its own SIGTERM
# handler, so a Go binary as PID 1 stops on `compose down`.
FROM gcr.io/distroless/static-debian12:nonroot AS worker
COPY --from=build /out/worker /usr/local/bin/worker
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/worker"]

# Last, so a build that names no target yields the UI.
FROM gcr.io/distroless/static-debian12:nonroot AS frontend
COPY --from=build /out/frontend /usr/local/bin/frontend
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/frontend"]

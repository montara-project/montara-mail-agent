# syntax=docker/dockerfile:1

# Standalone Go API image (no embedded SPA). Build from apps/api:
#   docker build -f apps/api/deploy/Dockerfile --build-arg EDITION=cloud apps/api
#   docker build -f apps/api/deploy/Dockerfile --build-arg EDITION=community apps/api
#
# The Go stage runs on the builder's own architecture and cross-compiles. The
# Rust one runs on the image's, so that it can try its program.

# anydoc-convert turns uploaded CVs into Markdown. A layer of its own, first:
# it takes minutes to compile and seldom changes.
FROM rust:1.100.1-alpine AS convert
WORKDIR /src
RUN apk add --no-cache musl-dev
COPY convert ./
RUN cargo build --release --locked && mv target/release/anydoc-convert / && rm -rf target
# An image whose converter does not work is never pushed.
# memory.docx needs more than the program may use: it has to die by a signal.
RUN /anydoc-convert pdf < testdata/cv.pdf | grep -q 'Go engineer in Jakarta' \
    && /anydoc-convert docx < testdata/cv.docx | grep -q 'Go engineer in Jakarta' \
    && { code=0; /anydoc-convert docx < testdata/memory.docx || code=$?; [ "$code" -ge 128 ]; }

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
ARG TARGETOS TARGETARCH
ARG EDITION=cloud
# config.Edition stops every binary, cmd/migrate included, on a value other
# than cloud or community.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath \
    -ldflags="-s -w -X montara-mail-agent/api/internal/config.Edition=${EDITION}" \
    -o /out/ ./cmd/api ./cmd/migrate ./cmd/healthcheck

# Static image with CA certificates and tzdata, no shell, running as nonroot.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app

COPY --from=build /out/api /out/migrate /out/healthcheck ./
COPY --from=convert /anydoc-convert ./
# The API serves ./public relative to its working directory; the SQL
# migrations are embedded in the binaries.
COPY public ./public

EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s --retries=3 CMD ["/app/healthcheck"]
ENTRYPOINT ["/app/api"]

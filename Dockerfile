# syntax=docker/dockerfile:1
# Build stage: compile the evcalc CLI with Go 1.26. The TARGETOS/TARGETARCH
# args are injected by buildx, enabling native cross-compilation for amd64 and
# arm64 without QEMU emulation (CGO is disabled, so the binary is static).
FROM golang:1.26-bookworm AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/evcalc ./cmd/evcalc

# Runtime stage: slim image containing only the binary and sample data.
FROM debian:bookworm-slim AS runtime
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=builder /out/evcalc /usr/local/bin/evcalc
WORKDIR /workspace
COPY config.json ./
COPY testdata ./testdata
ENTRYPOINT ["evcalc"]

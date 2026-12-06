# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.26.4-alpine AS build

ARG TARGETOS
ARG TARGETARCH
ARG VERSION

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/barista ./cmd/barista

FROM ghcr.io/astral-sh/uv:python3.15-trixie-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        git \
        openssh-client \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 barista \
    && useradd --uid 10001 --gid barista --create-home --shell /usr/sbin/nologin barista \
    && mkdir -p /workspace \
    && chown barista:barista /workspace

COPY --from=build /out/barista /usr/local/bin/barista
COPY LICENSE /usr/local/share/licenses/barista/LICENSE

ENV UV_TOOL_BIN_DIR=/home/barista/.local/bin \
    PATH=/home/barista/.local/bin:$PATH

USER barista
WORKDIR /workspace

ENTRYPOINT ["/usr/local/bin/barista"]

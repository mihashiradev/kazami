# syntax=docker/dockerfile:1
# The agent: one static binary, exporters of databases and journalctl, which reads the journal of the machine.
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/kazami-agent ./cmd/kazami-agent
COPY agent ./agent
COPY pkg ./pkg
COPY internal ./internal
ARG VERSION=dev COMMIT=unknown DATE=unknown
ARG TARGETOS TARGETARCH TARGETVARIANT
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -o /out/kazami-agent -ldflags "-s -w \
      -X github.com/mihashiradev/kazami/internal/version.Version=$VERSION \
      -X github.com/mihashiradev/kazami/internal/version.Commit=$COMMIT \
      -X github.com/mihashiradev/kazami/internal/version.Date=$DATE" \
    ./cmd/kazami-agent

# Exporters are programs of somebody else. The agent starts them without its rights and only when a
# database is connected. They have their own stage: a change of the agent does not build them again.
FROM --platform=$BUILDPLATFORM golang:1.27 AS exporters
WORKDIR /src
COPY deploy/exporters ./
RUN go mod download
ARG TARGETOS TARGETARCH TARGETVARIANT
RUN --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} sh build.sh /out

# journalctl with its libraries and nothing else of Debian. It opens the libraries of
# compression by name, so ldd does not show them. The last four are for nvidia-smi, which
# Docker puts into the container itself (--gpus all).
FROM debian:stable-slim AS journal
RUN apt-get update && apt-get install -y --no-install-recommends systemd libzstd1 liblz4-1 liblzma5 && \
    mkdir /out && lib=$(dirname "$(ldconfig -p | sed -n 's/.*=> \(.*libzstd\.so\.1\)$/\1/p' | head -n1)") && \
    { echo /usr/bin/journalctl; ldd /usr/bin/journalctl | grep -o '/[^ ]*'; ls "$lib"/libzstd.so.1 "$lib"/liblz4.so.1 "$lib"/liblzma.so.5 \
      "$lib"/libm.so.6 "$lib"/libdl.so.2 "$lib"/libpthread.so.0 "$lib"/librt.so.1; } | \
    sort -u | while read -r f; do cp --parents -L "$f" /out; done && mkdir -p /out/var/lib/kazami-agent

FROM gcr.io/distroless/static-debian12
COPY --from=journal /out/ /
COPY --from=exporters /out/ /usr/local/lib/kazami-agent/
COPY --from=build /out/kazami-agent /usr/local/bin/kazami-agent
# The agent must not collect its own log, and nobody should stop it from the hub: there would be
# nobody left to start it again.
LABEL kazami.logs=false kazami.actions=false
VOLUME /var/lib/kazami-agent
ENTRYPOINT ["/usr/local/bin/kazami-agent"]

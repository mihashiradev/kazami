# syntax=docker/dockerfile:1
# Build from the repository root: docker build -f deploy/hub.Dockerfile .

FROM --platform=$BUILDPLATFORM node:22-alpine AS ui
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY index.html vite.config.js ./
COPY public ./public
COPY styles ./styles
COPY src ./src
COPY internal/programs/types ./internal/programs/types
RUN mkdir -p web/dist && npm run build

FROM --platform=$BUILDPLATFORM golang:1.27 AS hub
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY pkg ./pkg
COPY web/embed.go ./web/
COPY --from=ui /src/web/dist ./web/dist
ARG VERSION=dev COMMIT=unknown DATE=unknown
ARG TARGETOS TARGETARCH TARGETVARIANT
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -o /out/kazami-hub -ldflags "-s -w \
      -X github.com/mihashiradev/kazami/internal/version.Version=$VERSION \
      -X github.com/mihashiradev/kazami/internal/version.Commit=$COMMIT \
      -X github.com/mihashiradev/kazami/internal/version.Date=$DATE" \
    ./cmd/kazami-hub
# A new named volume copies the owner of this directory, so the nonroot user can write to it.
RUN mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=hub /out/kazami-hub /usr/local/bin/kazami-hub
COPY --from=hub --chown=65532:65532 --chmod=700 /out/data /var/lib/kazami
# A stopped hub cannot be started from its own page.
LABEL kazami.actions=false
VOLUME /var/lib/kazami
EXPOSE 8080 4317 4318 514/tcp 514/udp
ENTRYPOINT ["/usr/local/bin/kazami-hub"]

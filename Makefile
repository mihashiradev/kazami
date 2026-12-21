# Kazami build. Needs Go 1.27+ and Node 22+.
# "make e2e", "make proto" and "make agent" appear with the stages that need them.

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell git log -1 --format=%cI 2>/dev/null || echo unknown)
IMAGE   ?= kazami-hub:dev

PKG     := github.com/mihashiradev/kazami/internal/version
LDFLAGS := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)
EXE     := $(shell go env GOEXE)

GOLANGCI_VERSION    := v2.16.0
GOVULNCHECK_VERSION := v1.11.0
SQLC_VERSION        := 1.31.1

.PHONY: all ui hub image smoke generate sqlc openapi rbac test integration lint vuln check

all: ui hub

ui:
	npm ci
	npm run build

hub:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/kazami-hub$(EXE) ./cmd/kazami-hub

image:
	docker build -f deploy/hub.Dockerfile --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE) -t $(IMAGE) .

smoke:
	sh deploy/smoke.sh $(IMAGE)

# Generated files are committed, CI checks that they are fresh.
generate: sqlc openapi rbac

sqlc:
	docker run --rm -v "$(CURDIR):/src" -w //src sqlc/sqlc:$(SQLC_VERSION) generate

openapi:
	KAZAMI_UPDATE=1 go test -count=1 -run TestOpenAPIIsFresh ./internal/httpapi
	npm run api:types

rbac:
	KAZAMI_UPDATE=1 go test -count=1 -run TestRBACFileIsFresh ./internal/authz

# The race detector needs cgo and a C compiler.
test:
	CGO_ENABLED=1 go test -race ./...

# Starts containers with the docker command.
integration:
	go test -count=1 -tags integration ./...

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION) run

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

check: lint test
	npm run i18n:check
	npm run types:check
	npm run docs:check

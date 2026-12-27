# Kazami build. Needs Go 1.27+ and Node 22+.

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell git log -1 --format=%cI 2>/dev/null || echo unknown)
IMAGE   ?= kazami-hub:dev
AGENT_IMAGE ?= kazami-agent:dev

PKG     := github.com/mihashiradev/kazami/internal/version
LDFLAGS := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)
EXE     := $(shell go env GOEXE)

GOLANGCI_VERSION    := v2.16.0
GOVULNCHECK_VERSION := v1.11.0
SQLC_VERSION        := 1.31.1
BUF_VERSION         := v1.76.0

.PHONY: all ui hub agent exporters image agent-image smoke install-test publish-agent generate sqlc proto openapi rbac test integration e2e loadgen release-files kubernetes-test manifest lint vuln check

all: ui hub agent

ui: node_modules/.package-lock.json
	npm run build

# npm writes this file at the end of an installation, so packages are installed again only when they change.
node_modules/.package-lock.json: package.json package-lock.json
	npm ci --no-audit --no-fund
	@touch $@

hub:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/kazami-hub$(EXE) ./cmd/kazami-hub

agent:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/kazami-agent$(EXE) ./cmd/kazami-agent

# Exporters of databases that the agent starts, only for Linux.
exporters:
	GOOS=linux sh deploy/exporters/build.sh bin/exporters

image:
	docker build -f deploy/hub.Dockerfile --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE) -t $(IMAGE) .

agent-image:
	docker build -f deploy/agent.Dockerfile --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE) -t $(AGENT_IMAGE) .

# To Docker Hub, for everybody. Run "docker login -u mihashiradev" once before it.
publish-agent:
	sh deploy/publish-agent.sh

smoke:
	sh deploy/smoke.sh $(IMAGE) $(AGENT_IMAGE)

install-test:
	sh deploy/install-test.sh $(IMAGE) $(AGENT_IMAGE)

# Both charts in a cluster made with kind. Needs kind, kubectl and helm.
kubernetes-test:
	sh deploy/kubernetes-test.sh $(IMAGE) $(AGENT_IMAGE)

# The manifest for those who live without Helm is made of the chart. Needs helm.
manifest:
	sh deploy/helm/manifest.sh

# Generated files are committed, CI checks that they are fresh.
generate: sqlc proto openapi rbac

sqlc:
	docker run --rm -v "$(CURDIR):/src" -w //src sqlc/sqlc:$(SQLC_VERSION) generate

proto:
	go run github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION) generate

openapi:
	KAZAMI_UPDATE=1 go test -count=1 -run TestOpenAPIIsFresh ./internal/httpapi
	npm run api:types

rbac:
	KAZAMI_UPDATE=1 go test -count=1 -run TestRBACFileIsFresh ./internal/authz

# The race detector needs cgo and a C compiler. The tests of the API take more than the usual 10 minutes with it.
test:
	CGO_ENABLED=1 go test -race -timeout 30m ./...

# Starts containers with the docker command. Runs only the tests of *_integration_test.go, "make test" runs the rest.
INTEGRATION = $(shell git ls-files -co --exclude-standard "*_integration_test.go")
integration: exporters
	go test -count=1 -tags integration \
	  -run "^($$(sed -n 's/^func \(Test[A-Za-z0-9_]*\)(.*/\1/p' $(INTEGRATION) | paste -sd '|' -))\$$" \
	  $(addprefix ./,$(sort $(dir $(INTEGRATION))))

# A real hub and agent in a real browser. "npx playwright install chromium" once, or E2E_CHANNEL=chrome.
# E2E_DOCKER=1 adds the log of a container.
e2e: hub agent
	npx playwright test -c e2e

# Twice the expected load by default: make loadgen LOAD="--hosts 100 --series 200000 --duration 1m"
loadgen:
	sh deploy/load.sh $(LOAD)

# Archives of a release and its programs in bin/release without publishing: make release-files VERSION=1.0.0
release-files:
	sh deploy/release.sh $(VERSION)

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION) run

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

check: lint test
	npm run i18n:check
	npm run types:check
	npm run docs:check
	npm run steps:check
	npm run grafana:check

# The binary never uses cgo (ADR-0003).
export CGO_ENABLED = 0

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null)
PKG     := github.com/DIGYSKY/virtualfleet
LDFLAGS := -s -w -X $(PKG)/internal/version.version=$(VERSION) -X $(PKG)/internal/version.commit=$(COMMIT)

LINT_VERSION := v2.16.0
LINT         := bin/golangci-lint-$(LINT_VERSION)
VULN_VERSION := v1.11.0

.PHONY: build build-all test test-integration lint audit fmt generate generate-check check web-deps web-build web-check web-browsers deb notices sbom clean

build: ## Build for this machine
	go build -trimpath -ldflags '$(LDFLAGS)' -o bin/vfctl ./cmd/vfctl

build-all: web-build ## Build for every supported platform (ENF-41)
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/vfctl-linux-amd64 ./cmd/vfctl
	GOOS=linux GOARCH=arm64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/vfctl-linux-arm64 ./cmd/vfctl

ARCHITECTURES ?= amd64 arm64
PACKAGE_VERSION = $(shell packaging/version)

deb: build-all notices ## Build the Debian packages (needs dpkg-deb)
	mkdir -p dist/completion
	for shell in bash zsh fish; do go run ./cmd/vfctl completion $$shell > dist/completion/$$shell || exit 1; done
	mkdir -p dist/release
	for arch in $(ARCHITECTURES); do cp dist/vfctl-linux-$$arch dist/release/ && packaging/build-deb $$arch $(PACKAGE_VERSION) || exit 1; done

notices: web-deps ## Gather the licences of what the binary holds, and check them
	mkdir -p dist
	packaging/third-party > dist/third-party.txt

sbom: notices ## List what the binary holds, in the CycloneDX format
	mkdir -p dist/release
	node packaging/sbom.mjs $(PACKAGE_VERSION) > dist/release/virtualfleet.cdx.json

# The race detector needs cgo. Only the test binaries are concerned.
test: ## Unit tests
	CGO_ENABLED=1 go test -race -coverprofile=coverage.out ./...

test-integration: ## Tests against a real Docker and libvirt (Linux only)
	go test -tags integration -count=1 -timeout 20m -skip '^TestFirewallOnARealKernel$$' ./test/integration/...
	go test -tags integration -count=1 -timeout 5m -v -run '^TestFirewallOnARealKernel$$' ./test/integration

generate: web-deps ## Rebuild the code generated from api/openapi.yaml
	go generate ./...
	cd web && pnpm run api
	go test ./internal/cli -run TestReference -update

generate-check: ## Fail when the generated code is not up to date
	go generate ./...
	git diff --exit-code -- internal/api/v1

lint: $(LINT) ## Formatting, static analysis and go.mod
	$(LINT) run
	go mod tidy -diff

audit: ## Look for known vulnerabilities in the dependencies
	GOBIN=$(CURDIR)/bin go install golang.org/x/vuln/cmd/govulncheck@$(VULN_VERSION)
	GOOS=linux bin/govulncheck ./...
	cd web && pnpm audit

fmt: $(LINT) ## Format the code
	$(LINT) fmt

check: generate-check lint test build-all ## Everything the CI runs in a container

web-deps: ## Install what the web interface needs
	cd web && pnpm install --frozen-lockfile

web-build: web-deps ## Build the web interface, which go build then embeds
	cd web && pnpm build

web-check: ## Everything the CI checks in web/
	cd web && pnpm check

web-browsers: web-deps ## Test the web interface in Firefox and in the engine of Safari
	cd web && pnpm exec playwright install firefox webkit
	cd web && BROWSER=firefox pnpm test
	cd web && BROWSER=webkit pnpm test

$(LINT):
	curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/$(LINT_VERSION)/install.sh | sh -s -- -b bin $(LINT_VERSION)
	mv bin/golangci-lint $(LINT)

clean: ## Remove what was built
	rm -rf bin dist coverage.out

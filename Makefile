BUF_VERSION ?= v1.67.0
GOVULNCHECK_VERSION ?= v1.10.0
GOLANGCI_LINT_VERSION ?= v2.15.0
# GOLANGCI_LINT is the golangci-lint command; set it to an installed binary
# to skip building golangci-lint on every run.
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

# generate runs buf once the service has local contracts (buf.yaml).
.PHONY: generate
generate:
	@if [ -f buf.yaml ]; then buf lint && buf generate; fi

.PHONY: test
test:
	go test -race ./...

# integration runs only the tests behind the integration build tag: the Test
# functions declared in files that start with //go:build integration, so
# make test covers the rest. Give them names no unit test uses. They start
# the database with testcontainers, so they need Docker. The schema check replays
# the patches added since the merge-base with SCHEMA_BASE (origin/HEAD by
# default).
INTEGRATION_TESTS = $(shell grep -rl --include='*_test.go' '^//go:build integration' . | xargs sed -n 's/^func \(Test[A-Za-z0-9_]*\).*/\1/p' | sort -u | paste -sd'|' -)

.PHONY: integration
integration:
	go test -race -tags integration -run '^($(INTEGRATION_TESTS))$$' ./...

.PHONY: vet
vet:
	go vet -tags integration ./...

# lint checks the service against the go-jimu conventions with the jimu
# version go.mod pins (go tool jimu explain <rule> explains a finding), then
# runs golangci-lint with .golangci.yml for the general Go checks; go run
# keeps golangci-lint out of go.mod, and --allow-parallel-runners lets
# services that share a cache lint at the same time.
.PHONY: lint
lint:
	go tool jimu lint ./...
	$(GOLANGCI_LINT) run --allow-parallel-runners

# verify is the definition of done for a change.
.PHONY: verify
verify: generate test vet lint

# vulncheck reports known vulnerabilities in the code paths the service
# reaches; go run keeps govulncheck out of go.mod.
.PHONY: vulncheck
vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

.PHONY: server
server:
	go run ./cmd/server

# tools installs buf, which local contracts need.
.PHONY: tools
tools:
	go install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)

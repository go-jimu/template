BUF_VERSION ?= v1.67.0
GOVULNCHECK_VERSION ?= v1.10.0

# generate runs buf once the service has local contracts (buf.yaml).
.PHONY: generate
generate:
	@if [ -f buf.yaml ]; then buf lint && buf generate; fi

.PHONY: test
test:
	go test -race ./...

# integration adds the tests behind the integration build tag; they start
# MySQL with testcontainers, so they need Docker. The schema check replays
# the patches added since the merge-base with SCHEMA_BASE (origin/HEAD by
# default).
.PHONY: integration
integration:
	go test -race -tags integration ./...

.PHONY: vet
vet:
	go vet -tags integration ./...

# lint checks the service against the go-jimu conventions with the jimu
# version go.mod pins; go tool jimu explain <rule> explains a finding.
.PHONY: lint
lint:
	go tool jimu lint ./...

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

.PHONY: test
test:
	go test -race -covermode=atomic -coverprofile=coverage.txt ./...

# integration starts MySQL with testcontainers, so it needs Docker.
.PHONY: integration
integration:
	go test -race -tags integration -run MySQL ./internal/business/... ./internal/pkg/database/...

.PHONY: vet
vet:
	go vet ./...

.PHONY: generate
generate:
	go tool buf lint
	go tool buf generate

.PHONY: verify
verify: generate test vet

.PHONY: server
server:
	go run ./cmd/server

.PHONY: client
client:
	go run ./cmd/client

.PHONY: mod-tidy
mod-tidy:
	go mod tidy

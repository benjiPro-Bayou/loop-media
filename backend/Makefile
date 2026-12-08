# Backend developer tasks. Go and Node versions: see go.mod and tools/package.json.
SPEC      := api/openapi/core-api.v1.yaml
SPEC30    := build/core-api.v1.openapi30.yaml
TOOLS     := tools/node_modules/.bin
GOBIN     ?= $(shell go env GOPATH)/bin

.PHONY: tools generate openapi sqlc lint test test-unit test-integration check-generated

tools:
	cd tools && npm ci
	go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1

# The 3.1 spec is the source of truth. oapi-codegen reads OpenAPI 3.0, so
# it is fed a mechanically down-converted copy in build/ (never edited).
openapi:
	mkdir -p build
	$(TOOLS)/openapi-down-convert --input $(SPEC) --output $(SPEC30)
	$(GOBIN)/oapi-codegen -config api/openapi/oapi-codegen.core-api.yaml $(SPEC30)

sqlc:
	$(GOBIN)/sqlc generate

generate: openapi sqlc

lint:
	$(TOOLS)/spectral lint $(SPEC) --ruleset api/openapi/.spectral.yaml --fail-severity error
	go vet ./...

test-unit:
	go test ./internal/... ./test/architecture/...

# Needs Docker (testcontainers starts PostgreSQL 16).
test-integration:
	go test -count=1 ./test/integration/...

test: test-unit test-integration

# Fails if generated code is out of date with the spec or queries.
check-generated: generate
	git diff --exit-code -- cmd/core-api/api internal/*/store

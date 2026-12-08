# Backend developer tasks. Go and Node versions: see go.mod and tools/package.json.
SPEC      := api/openapi/core-api.v1.yaml
SPEC30    := build/core-api.v1.openapi30.yaml
TOOLS     := tools/node_modules/.bin
GOBIN     ?= $(shell go env GOPATH)/bin
SWAGGER   := tools/node_modules/swagger-ui-dist
DOCS      := internal/platform/apidocs/assets
SCHEMATHESIS ?= uvx schemathesis==4.35.2

.PHONY: tools generate openapi sqlc docs-assets lint test test-unit test-integration test-contract check-generated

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

# Swagger UI is vendored from the pinned swagger-ui-dist package and
# embedded in the binary (no CDN; works on premises under a strict CSP).
docs-assets:
	cp $(SWAGGER)/swagger-ui-bundle.js $(SWAGGER)/swagger-ui.css $(SWAGGER)/LICENSE $(SWAGGER)/NOTICE $(DOCS)/

generate: openapi sqlc docs-assets

lint:
	$(TOOLS)/spectral lint $(SPEC) --ruleset api/openapi/.spectral.yaml --fail-severity error
	go vet ./...

test-unit:
	go test ./internal/... ./test/architecture/...

# Needs Docker (testcontainers starts PostgreSQL 16).
test-integration:
	go test -count=1 ./test/integration/...

# Schemathesis against core-api (real PostgreSQL and Redis), all checks.
# Needs Docker and uv. JUnit report in build/contract/.
test-contract:
	mkdir -p build/contract
	LOOP_SCHEMATHESIS="$(SCHEMATHESIS)" LOOP_CONTRACT_REPORTS=$(CURDIR)/build/contract \
		go test -count=1 -run TestContractSchemathesis -v ./test/integration/...

test: test-unit test-integration test-contract

# Fails if generated code is out of date with the spec or queries.
check-generated: generate
	git diff --exit-code -- cmd/core-api/api internal/*/store $(DOCS)

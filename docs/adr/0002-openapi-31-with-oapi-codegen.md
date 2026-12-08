# ADR 0002: OpenAPI 3.1 source with a generated 3.0 build for code generation

- Status: Accepted for Gate C; review when oapi-codegen supports 3.1

## Context

The brief requires OpenAPI 3.1 as the source of truth and oapi-codegen for
server stubs. oapi-codegen v2.9.0 and kin-openapi (its validator) read
OpenAPI 3.0 only.

## Decision

`backend/api/openapi/core-api.v1.yaml` is written in OpenAPI 3.1 and is the
only file people edit. `make openapi` converts it mechanically to 3.0.3 in
`backend/build/` (not committed) with `@apiture/openapi-down-convert`, then runs
oapi-codegen. The spec avoids 3.1 features the converter cannot express (for
example, multi-type `type` arrays other than `[T, "null"]`).

CI fails if the generated code differs from what is committed.

## Consequences

Request validation runs against the converted 3.0 copy embedded in the binary.
Spectral lints the 3.1 source.

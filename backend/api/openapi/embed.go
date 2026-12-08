// Package openapi embeds the OpenAPI 3.1 contracts so services can publish
// the exact file they were built from.
package openapi

import _ "embed"

// CoreAPIv1 is core-api.v1.yaml, the source of truth for core-api.
//
//go:embed core-api.v1.yaml
var CoreAPIv1 []byte

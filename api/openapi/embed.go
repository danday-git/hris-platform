package openapi

import _ "embed"

// SpecYAML holds the embedded OpenAPI 3.1 YAML specification.
//
//go:embed openapi.yaml
var SpecYAML []byte

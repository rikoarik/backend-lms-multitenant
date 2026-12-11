// Package openapi embeds the reviewed API contract so the running service can
// serve exactly the document it implements.
package openapi

import _ "embed"

// V1 is the provisional v1 OpenAPI document.
//
//go:embed v1.yaml
var V1 []byte

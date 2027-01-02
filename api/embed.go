// Package contract holds the contract of the API, for what reads it while VirtualFleet runs.
package contract

import _ "embed"

// OpenAPI is the contract, as api/openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPI []byte

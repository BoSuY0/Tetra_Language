// Package canonical preserves the v1 roadmap execution-kernel canonical JSON
// API. The shared implementation is authoritative for roadmap and product
// outputs.
package canonical

import "tetra_language/internal/strictjson"

const MaxInputBytes = strictjson.MaxCanonicalInputBytes

func Canonicalize(input []byte) ([]byte, error) {
	return strictjson.Canonicalize(input)
}

func CanonicalizeBounded(input []byte, maxInputBytes int) ([]byte, error) {
	return strictjson.CanonicalizeBounded(input, maxInputBytes)
}

// Package surfacev2runtime owns the compiler-pinned Surface 2 runtime inputs.
package surfacev2runtime

import _ "embed"

//go:generate go run ./cmd/genfonthdr
//go:generate go run ./cmd/gentextweb

//go:embed surface_v2_text_web.wasm
var webTextWASM []byte

// WebTextWASM returns a copy so callers cannot mutate compiler-owned bytes.
func WebTextWASM() []byte {
	return append([]byte(nil), webTextWASM...)
}

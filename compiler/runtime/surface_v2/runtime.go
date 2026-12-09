// Package surfacev2runtime verifies the optional Surface 2 Web runtime.
package surfacev2runtime

import (
	"bytes"
	_ "embed"

	"tetra_language/compiler/frontend/surfacebundle"
)

//go:embed trusted-native-inputs.json
var nativeInputs []byte

// TrustedNativeInputs returns the manifest for the embedded native runtime.
func TrustedNativeInputs() []byte { return bytes.Clone(nativeInputs) }

//go:generate go run ./cmd/genfonthdr
//go:generate go run ./cmd/gentextweb

// WebTextWASM returns the verified runtime or an empty slice if it is unavailable.
func WebTextWASM() []byte {
	module, _ := VerifiedWebTextWASM()
	return module
}

func VerifiedWebTextWASM() ([]byte, error) {
	return surfacebundle.Read("web/surface_v2_text_web.wasm", WebTextWASMSHA256)
}

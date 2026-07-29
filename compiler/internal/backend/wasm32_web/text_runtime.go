package wasm32_web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"

	surfacev2runtime "tetra_language/compiler/runtime/surface_v2"
)

const textRuntimeSuffix = ".surface-v2-text.wasm"

func TextRuntimeModule() []byte {
	return surfacev2runtime.WebTextWASM()
}

func VerifiedTextRuntimeModule() ([]byte, error) {
	module := TextRuntimeModule()
	digest := sha256.Sum256(module)
	if got := hex.EncodeToString(digest[:]); got != TextRuntimeWASMSHA256() {
		return nil, fmt.Errorf("compiler-owned Surface v2 Web text runtime SHA-256 = %s, want %s", got, TextRuntimeWASMSHA256())
	}
	return module, nil
}

func TextRuntimeSourceSHA256() string {
	return surfacev2runtime.WebTextSourceSHA256
}

func TextRuntimeWASMSHA256() string {
	return surfacev2runtime.WebTextWASMSHA256
}

func TextRuntimeSidecarPath(wasmPath string) string {
	ext := filepath.Ext(wasmPath)
	if strings.EqualFold(ext, ".wasm") {
		return strings.TrimSuffix(wasmPath, ext) + textRuntimeSuffix
	}
	return wasmPath + textRuntimeSuffix
}

func textRuntimeFileName(wasmFileName string) string {
	return filepath.Base(TextRuntimeSidecarPath(wasmFileName))
}

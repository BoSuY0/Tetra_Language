package wasm32_web

import (
	"path/filepath"
	"slices"
	"strings"

	"tetra_language/compiler/runtime/runtimeabi"
	surfacev2runtime "tetra_language/compiler/runtime/surface_v2"
)

const textRuntimeSuffix = ".surface-v2-text.wasm"

func TextRuntimeModule() []byte {
	return surfacev2runtime.WebTextWASM()
}

func VerifiedTextRuntimeModule() ([]byte, error) {
	return surfacev2runtime.VerifiedWebTextWASM()
}

// TextRuntimeRequired reports whether the linked application imports the sidecar.
func TextRuntimeRequired(obj *Object) bool {
	text := runtimeabi.SurfaceV2TextSymbols()
	assets := runtimeabi.SurfaceV2AssetSymbols()
	for _, imp := range wasmImportsForObject(obj.Functions) {
		if imp.Module == "tetra_surface_runtime_v2" &&
			(imp.Name == "__tetra_surface_v2_text_capabilities" ||
				slices.Contains(text, imp.Name) || slices.Contains(assets, imp.Name)) {
			return true
		}
	}
	return false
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

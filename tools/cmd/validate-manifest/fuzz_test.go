package main

import "testing"

const maxManifestFuzzInputBytes = 16 * 1024

func manifestFuzzInputWithinBudget(raw []byte) bool {
	return len(raw) <= maxManifestFuzzInputBytes
}

func TestValidateManifestFuzzInputBudgetRejectsOversizedRaw(t *testing.T) {
	if manifestFuzzInputWithinBudget(make([]byte, maxManifestFuzzInputBytes+1)) {
		t.Fatalf("oversized manifest fuzz input should be outside the bounded smoke budget")
	}
}

func FuzzValidateManifestDoesNotPanic(f *testing.F) {
	f.Add([]byte(`{
  "compiler_version": "v0.1.0",
  "targets": [],
  "builtins": [],
  "runtime_abi": {}
}`))
	f.Add([]byte(`{"targets":null,"builtins":[]}`))
	f.Add([]byte(""))
	f.Add([]byte{0x00, 0xff, '{', '}'})

	f.Fuzz(func(t *testing.T, raw []byte) {
		if !manifestFuzzInputWithinBudget(raw) {
			t.Skip("manifest fuzz input exceeds bounded smoke budget")
		}
		_ = validateManifest(raw)
	})
}

func TestManifestNegativePropertySuite(t *testing.T) {
	tests := map[string][]byte{
		"missing compiler": []byte(`{"targets":[],"builtins":[],"runtime_abi":{}}`),
		"targets null":     []byte(`{"compiler_version":"v0.1.0","targets":null,"builtins":[],"runtime_abi":{}}`),
		"builtins null":    []byte(`{"compiler_version":"v0.1.0","targets":[],"builtins":null,"runtime_abi":{}}`),
	}
	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			if err := validateManifest(raw); err == nil {
				t.Fatalf("expected validation error")
			}
		})
	}
}

package elf

import (
	"bytes"
	debugelf "debug/elf"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/debuginfo"
)

func TestLifecycleDebugDoesNotChangeExecutable(t *testing.T) {
	const line = 7
	image := &Image{
		Code:        []byte{0xc3},
		RData:       make([]byte, LifecycleProfileBytesV1+LifecycleConfigurationBytesV1),
		LifecycleV1: true,
		Lifecycle: &LifecycleMetadataV1{
			ConfigurationRDataOffset: LifecycleProfileBytesV1,
		},
	}
	path := filepath.Join(t.TempDir(), "example")
	at := debuginfo.Position{File: "main.t4", Line: line}
	debug := &DebugInfo{
		Symbols: []DebugSymbol{{Name: "main", Size: 1}},
		Functions: []debuginfo.Function{{
			Name: "main", Size: 1, Source: &debuginfo.Source{Name: "main", At: at},
			Lines: []debuginfo.Line{{At: at}},
		}},
	}
	want, err := renderELF64LinuxX64StaticV3(image)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteLinuxX64LifecycleWithDebug(path, image, debug); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, actual) {
		t.Fatal("the debug file changed the executable")
	}
	sidecar, err := debugelf.Open(path + ".debug")
	if err != nil {
		t.Fatal(err)
	}
	defer sidecar.Close()
	if _, err := sidecar.DWARF(); err != nil {
		t.Fatal(err)
	}
	symbols, err := sidecar.Symbols()
	if err != nil || len(symbols) != 1 || symbols[0].Name != "main" ||
		symbols[0].Value != sidecar.Entry {
		t.Fatalf("sidecar symbols: %v (%v)", symbols, err)
	}
}

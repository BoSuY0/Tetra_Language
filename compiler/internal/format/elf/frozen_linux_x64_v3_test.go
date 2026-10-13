package elf

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestFrozenLinuxX64V3WritesInspectedBytesOnce(t *testing.T) {
	image := &Image{Code: []byte{0xc3}, RData: []byte{7}, Data: []byte{9}}
	legacyPath := filepath.Join(t.TempDir(), "legacy")
	if err := WriteELF64LinuxX64(legacyPath, image); err != nil {
		t.Fatal(err)
	}
	legacy, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := FreezeLinuxX64V3(image)
	if err != nil {
		t.Fatal(err)
	}
	inspected := frozen.BytesCopyV3()
	if !bytes.Equal(inspected, legacy) {
		t.Fatal("frozen and legacy render bytes differ")
	}
	image.Code[0] = 0x90
	image.RData[0] = 0xff
	image.Data[0] = 0xff
	inspected[0] = 0xff
	path := filepath.Join(t.TempDir(), "frozen")
	if err := frozen.WriteV3(path); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(written, legacy) || !bytes.Equal(frozen.BytesCopyV3(), legacy) {
		t.Fatal("caller mutation changed frozen ELF bytes")
	}
	if err := frozen.WriteV3(filepath.Join(t.TempDir(), "second")); err == nil {
		t.Fatal("frozen ELF was written twice")
	}
}

func TestFrozenLinuxX64V3RejectsCodeEndAndDynamicEntry(t *testing.T) {
	for _, image := range []*Image{
		{Code: []byte{0xc3}, EntryOffset: 1},
		{Code: []byte{0xc3}, DynamicImports: []DynamicImport{{Library: "x", Symbol: "y"}}},
	} {
		if _, err := FreezeLinuxX64V3(image); err == nil {
			t.Fatal("strict frozen ELF accepted an unproved entry")
		}
	}
}

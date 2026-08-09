package macho

import (
	debugmacho "debug/macho"
	"path/filepath"
	"testing"
)

func TestImmutableSectionV1MapsConstAndMutableData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "immutable-macho")
	if err := WriteMachO64MacOSX64(path, &MachOImage{
		Text: []byte{0xc3}, RData: []byte("immutable"), Data: []byte("mutable"),
	}); err != nil {
		t.Fatalf("write Mach-O: %v", err)
	}
	f, err := debugmacho.Open(path)
	if err != nil {
		t.Fatalf("open Mach-O: %v", err)
	}
	defer f.Close()
	foundConst, foundData := false, false
	for _, section := range f.Sections {
		if section.Seg == "__TEXT" && section.Name == "__const" {
			foundConst = true
		}
		if section.Seg == "__DATA" && section.Name == "__data" {
			foundData = true
		}
	}
	if !foundConst || !foundData {
		t.Fatalf("sections: __TEXT,__const=%v __DATA,__data=%v", foundConst, foundData)
	}
}

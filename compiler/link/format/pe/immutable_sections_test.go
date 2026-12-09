package pe

import (
	debugpe "debug/pe"
	"path/filepath"
	"testing"
)

func TestImmutableSectionV1MapsRDataAndMutableData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "immutable.exe")
	if err := WritePE64WindowsX64(path, &PEImage{
		Text: []byte{0xc3}, RData: []byte("immutable"), Data: []byte("mutable"),
		Imports: []string{"kernel32.ExitProcess"},
	}); err != nil {
		t.Fatalf("write PE: %v", err)
	}
	f, err := debugpe.Open(path)
	if err != nil {
		t.Fatalf("open PE: %v", err)
	}
	defer f.Close()
	sections := map[string]uint32{}
	for _, section := range f.Sections {
		sections[section.Name] = section.Characteristics
	}
	const writable = uint32(0x80000000)
	if flags, ok := sections[".rdata"]; !ok || flags&writable != 0 {
		t.Fatalf(".rdata flags = %#x, present=%v", flags, ok)
	}
	if flags, ok := sections[".data"]; !ok || flags&writable == 0 {
		t.Fatalf(".data flags = %#x, present=%v", flags, ok)
	}
}

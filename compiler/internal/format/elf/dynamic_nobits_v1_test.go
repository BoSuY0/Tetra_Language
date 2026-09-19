package elf

import (
	debugelf "debug/elf"
	"path/filepath"
	"testing"
)

// A dynamic image with a generic NOBITS region must map that region in the
// writable load segment and report the same address the linker patches its
// relocations against.
func TestLinuxX64DynamicNOBITSRegionIsMappedAndAddressable(t *testing.T) {
	const (
		bssSize  = 4096
		bssAlign = 64
	)
	code := []byte{0xe8, 0, 0, 0, 0, 0x31, 0xc0, 0xc3}
	imports := []DynamicImport{{Library: "libc.so.6", Symbol: "getpid"}}
	img := &Image{
		Code:           code,
		Data:           []byte("mutable"),
		BSSSize:        bssSize,
		BSSAlign:       bssAlign,
		DynamicImports: imports,
		DynamicCallRelocs: []DynamicCallReloc{
			{At: 1, Library: "libc.so.6", Symbol: "getpid"},
		},
	}
	path := filepath.Join(t.TempDir(), "dynamic-nobits")
	if err := WriteELF64LinuxX64(path, img); err != nil {
		t.Fatalf("write dynamic ELF: %v", err)
	}
	file, err := debugelf.Open(path)
	if err != nil {
		t.Fatalf("open dynamic ELF: %v", err)
	}
	defer file.Close()

	var writable *debugelf.Prog
	for _, prog := range file.Progs {
		if prog.Type != debugelf.PT_LOAD {
			continue
		}
		if prog.Flags == debugelf.PF_R|debugelf.PF_W {
			writable = prog
		}
	}
	if writable == nil {
		t.Fatal("dynamic ELF has no writable load segment")
	}
	if writable.Memsz <= writable.Filesz {
		t.Fatalf(
			"writable segment memsz = %d, filesz = %d, want a NOBITS extent",
			writable.Memsz,
			writable.Filesz,
		)
	}

	startRel, err := LinuxX64DynamicBSSStartRelV8(
		len(img.Code),
		len(img.RData),
		len(img.Data),
		imports,
		NOBITSRequest{Size: bssSize, Align: bssAlign},
	)
	if err != nil {
		t.Fatalf("dynamic NOBITS start: %v", err)
	}
	codeVaddr := uint64(LinuxX64DynamicCodeVaddrV8(len(img.Code), len(img.RData), len(imports)))
	bssVaddr := codeVaddr + uint64(startRel)
	if bssVaddr%bssAlign != 0 {
		t.Fatalf("NOBITS vaddr %#x is not %d-aligned", bssVaddr, bssAlign)
	}
	if bssVaddr < writable.Vaddr+writable.Filesz {
		t.Fatalf(
			"NOBITS vaddr %#x overlaps the file-backed data ending at %#x",
			bssVaddr,
			writable.Vaddr+writable.Filesz,
		)
	}
	if bssVaddr+bssSize > writable.Vaddr+writable.Memsz {
		t.Fatalf(
			"NOBITS region ends at %#x, past the mapped end %#x",
			bssVaddr+bssSize,
			writable.Vaddr+writable.Memsz,
		)
	}
}

// Without a NOBITS region the writable segment keeps its exact file size, so
// the NOBITS plumbing cannot grow an image that never asked for one.
func TestLinuxX64DynamicWithoutNOBITSKeepsExactWritableExtent(t *testing.T) {
	img := &Image{
		Code:           []byte{0xe8, 0, 0, 0, 0, 0x31, 0xc0, 0xc3},
		Data:           []byte("mutable"),
		DynamicImports: []DynamicImport{{Library: "libc.so.6", Symbol: "getpid"}},
		DynamicCallRelocs: []DynamicCallReloc{
			{At: 1, Library: "libc.so.6", Symbol: "getpid"},
		},
	}
	path := filepath.Join(t.TempDir(), "dynamic-without-nobits")
	if err := WriteELF64LinuxX64(path, img); err != nil {
		t.Fatalf("write dynamic ELF: %v", err)
	}
	file, err := debugelf.Open(path)
	if err != nil {
		t.Fatalf("open dynamic ELF: %v", err)
	}
	defer file.Close()
	for _, prog := range file.Progs {
		if prog.Type != debugelf.PT_LOAD || prog.Flags != debugelf.PF_R|debugelf.PF_W {
			continue
		}
		if prog.Memsz != prog.Filesz {
			t.Fatalf("writable memsz = %d, filesz = %d, want equal", prog.Memsz, prog.Filesz)
		}
	}
}

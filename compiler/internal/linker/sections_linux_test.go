package linker

import (
	"debug/elf"
	"errors"
	"os/exec"
	"testing"

	tetraelf "tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
)

// sectionProbeCode loads rdata[0] (5), reads the zero NOBITS word at +8, stores
// the sum there and reads it back, returning 10 as the exit code.
var sectionProbeCode = []byte{
	0x48, 0x8d, 0x05, 0, 0, 0, 0, // lea rax, [rip+rdata]
	0x48, 0x8d, 0x0d, 0, 0, 0, 0, // lea rcx, [rip+bss+8]
	0x8b, 0x11, // mov edx, [rcx]
	0x0f, 0xb6, 0x00, // movzx eax, byte [rax]
	0x01, 0xd0, // add eax, edx
	0x89, 0x01, // mov [rcx], eax
	0x03, 0x01, // add eax, [rcx]
	0xc3,
}

func runSectionProbe(t *testing.T, image *tetraelf.Image, wantMemSize uint64) {
	t.Helper()
	path := t.TempDir() + "/section-probe"
	if err := tetraelf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatalf("write ELF: %v", err)
	}
	file, err := elf.Open(path)
	if err != nil {
		t.Fatalf("parse ELF: %v", err)
	}
	defer file.Close()
	var writable *elf.Prog
	for _, prog := range file.Progs {
		if prog.Type == elf.PT_LOAD && prog.Flags&elf.PF_W != 0 {
			writable = prog
		}
	}
	if writable == nil || writable.Memsz != wantMemSize || writable.Memsz <= writable.Filesz {
		t.Fatalf("writable segment = %+v, want memsz %d above filesz", writable, wantMemSize)
	}
	output, err := exec.Command(path).CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 10 {
		t.Fatalf("run probe: err=%v output=%q", err, output)
	}
}

func TestLinkLinuxX64ExecutesReadOnlyDataAndNOBITSReferences(t *testing.T) {
	obj := &tobj.Object{
		Target: "linux-x64", Module: "section.probe", Code: sectionProbeCode,
		Data: []byte{0x2a}, RData: []byte{5, 0, 0, 0}, RDataAlign: 64,
		BSSBytes: 4096, BSSAlign: 4096,
		Symbols: []tobj.Symbol{{
			Name: "section.probe.main", Offset: 0, HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocRDataDisp32, At: 3, Addend: 0},
			{Kind: tobj.RelocBSSDisp32, At: 10, Addend: 8},
		},
	}
	image, err := LinkLinuxX64([]*tobj.Object{obj}, "section.probe.main")
	if err != nil {
		t.Fatalf("link: %v", err)
	}
	if string(image.RData) != "\x05\x00\x00\x00" || image.RDataAlign != 64 ||
		image.BSSSize != 4096 || image.BSSAlign != 4096 {
		t.Fatalf("image sections = rdata %q/%d bss %d/%d", image.RData, image.RDataAlign,
			image.BSSSize, image.BSSAlign)
	}
	runSectionProbe(t, image, 4096+4096)
}

func TestLinkLinuxX64DynamicImageKeepsReadOnlyDataAndNOBITS(t *testing.T) {
	code := append([]byte{
		0x48, 0x83, 0xec, 0x08, // sub rsp, 8
		0xe8, 0, 0, 0, 0, // call getpid
		0x48, 0x83, 0xc4, 0x08, // add rsp, 8
	}, sectionProbeCode...)
	obj := &tobj.Object{
		Target: "linux-x64", Module: "section.dynamic", Code: code,
		Data: []byte{0x2a}, RData: []byte{5}, RDataAlign: 64, BSSBytes: 4096, BSSAlign: 4096,
		Symbols: []tobj.Symbol{{
			Name: "section.dynamic.main", Offset: 0, HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocImportCallRel32, At: 5, Name: "libc.so.6:getpid"},
			{Kind: tobj.RelocRDataDisp32, At: 13 + 3, Addend: 0},
			{Kind: tobj.RelocBSSDisp32, At: 13 + 10, Addend: 8},
		},
	}
	image, err := LinkLinuxX64([]*tobj.Object{obj}, "section.dynamic.main")
	if err != nil {
		t.Fatalf("link: %v", err)
	}
	layout, err := tetraelf.LinuxX64DynamicSectionLayout(tetraelf.SectionSizes{
		CodeSize: len(image.Code), RDataSize: len(image.RData), RDataAlign: image.RDataAlign,
		DataSize: len(image.Data), BSSSize: image.BSSSize, BSSAlign: image.BSSAlign,
	}, image.DynamicImports)
	if err != nil {
		t.Fatalf("dynamic layout: %v", err)
	}
	runSectionProbe(t, image, uint64(layout.MemSize))
}

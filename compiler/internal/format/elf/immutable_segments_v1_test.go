package elf

import (
	debugelf "debug/elf"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func TestImmutableSegmentV1MapsRXRDataAndRWData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "immutable-segments")
	rdata := make([]byte, LifecycleProfileBytesV1+LifecycleConfigurationBytesV1)
	if err := WriteELF64LinuxX64(path, &Image{
		Code: []byte{0xc3}, RData: rdata, Data: []byte("mutable"),
		LifecycleV1: true,
		Lifecycle: &LifecycleMetadataV1{
			ProfileRDataOffset:       0,
			ConfigurationRDataOffset: LifecycleProfileBytesV1,
			FreezeHelperCodeOffset:   0,
		},
	}); err != nil {
		t.Fatalf("write ELF: %v", err)
	}
	f, err := debugelf.Open(path)
	if err != nil {
		t.Fatalf("open ELF: %v", err)
	}
	defer f.Close()
	var loads []*debugelf.Prog
	for _, p := range f.Progs {
		if p.Type == debugelf.PT_LOAD {
			loads = append(loads, p)
		}
	}
	if len(loads) != 3 {
		t.Fatalf("PT_LOAD count = %d, want 3", len(loads))
	}
	want := []debugelf.ProgFlag{debugelf.PF_R | debugelf.PF_X, debugelf.PF_R, debugelf.PF_R | debugelf.PF_W}
	for i := range want {
		if loads[i].Flags != want[i] {
			t.Fatalf("PT_LOAD[%d] flags = %v, want %v", i, loads[i].Flags, want[i])
		}
		if loads[i].Off%4096 != loads[i].Vaddr%4096 {
			t.Fatalf("PT_LOAD[%d] page congruence broken", i)
		}
	}
	if loads[2].Memsz-loads[2].Filesz != LifecyclePageExtentBytesV1 {
		t.Fatalf(
			"RW NOBITS extent = %d, want %d",
			loads[2].Memsz-loads[2].Filesz,
			LifecyclePageExtentBytesV1,
		)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	layout := LinuxX64LayoutV8(1, len(rdata), len("mutable"), true)
	if info.Size() <= int64(layout.FileSize) {
		t.Fatalf("ELF metadata was not appended after %d load bytes: file=%d", layout.FileSize, info.Size())
	}
	if layout.LifecycleLogicalBytes != 527168 ||
		layout.LifecyclePageExtentBytes != 536576 {
		t.Fatalf(
			"lifecycle extents = logical %d/page %d, want 527168/536576",
			layout.LifecycleLogicalBytes,
			layout.LifecyclePageExtentBytes,
		)
	}
	if layout.LifecycleEvidenceOffset-layout.LifecycleControlOffset != 4096 ||
		layout.LifecyclePlanOffset-layout.LifecycleEvidenceOffset != 4096 {
		t.Fatalf("lifecycle regions are not page-disjoint: %#v", layout)
	}

	wantSections := map[string]struct {
		typeID debugelf.SectionType
		size   uint64
	}{
		".text":                               {debugelf.SHT_PROGBITS, 1},
		".rodata":                             {debugelf.SHT_PROGBITS, uint64(len(rdata))},
		".data":                               {debugelf.SHT_PROGBITS, uint64(len("mutable"))},
		".bss.tetra.memrt.lifecycle.control":  {debugelf.SHT_NOBITS, LifecycleAuthorityBytesV1 + LifecycleMutableBytesV1},
		".bss.tetra.memrt.lifecycle.evidence": {debugelf.SHT_NOBITS, LifecycleEvidenceLogicalV1},
		".bss.tetra.memrt.plan":               {debugelf.SHT_NOBITS, LifecyclePlanLogicalV1},
		".symtab":                             {debugelf.SHT_SYMTAB, 8 * 24},
		".strtab":                             {debugelf.SHT_STRTAB, 0},
		".shstrtab":                           {debugelf.SHT_STRTAB, 0},
	}
	for name, wantSection := range wantSections {
		section := f.Section(name)
		if section == nil {
			t.Fatalf("missing section %q", name)
		}
		if section.Type != wantSection.typeID {
			t.Fatalf("section %q type = %v, want %v", name, section.Type, wantSection.typeID)
		}
		if wantSection.size != 0 && section.Size != wantSection.size {
			t.Fatalf("section %q bytes = %d, want %d", name, section.Size, wantSection.size)
		}
	}

	wantSymbols := map[string]uint64{
		"__tetra_memrt_lifecycle_profile_v1":      LifecycleProfileBytesV1,
		"__tetra_memrt_teardown_configuration_v3": LifecycleConfigurationBytesV1,
		"__tetra_memrt_lifecycle_authority_v1":    LifecycleAuthorityBytesV1,
		"__tetra_memrt_lifecycle_mutable_v2":      LifecycleMutableBytesV1,
		"__tetra_memrt_lifecycle_evidence_v1":     LifecycleEvidenceLogicalV1,
		"__tetra_memrt_teardown_plan_v5":          LifecyclePlanLogicalV1,
		"__tetra_memrt_freeze_teardown_plan_v5":   0,
	}
	symbols, err := f.Symbols()
	if err != nil {
		t.Fatalf("read static symbols: %v", err)
	}
	if len(symbols) != len(wantSymbols) {
		t.Fatalf("static symbol count = %d, want %d: %#v", len(symbols), len(wantSymbols), symbols)
	}
	for _, symbol := range symbols {
		wantSize, ok := wantSymbols[symbol.Name]
		if !ok {
			t.Fatalf("unexpected static symbol %q", symbol.Name)
		}
		if symbol.Size != wantSize || debugelf.ST_BIND(symbol.Info) != debugelf.STB_LOCAL ||
			debugelf.ST_VISIBILITY(symbol.Other) != debugelf.STV_HIDDEN {
			t.Fatalf("symbol %q = size %d info %#x other %#x", symbol.Name, symbol.Size, symbol.Info, symbol.Other)
		}
	}
	if dynamic, err := f.DynamicSymbols(); err == nil && len(dynamic) != 0 {
		t.Fatalf("lifecycle symbols leaked into dynamic table: %#v", dynamic)
	}
	for _, section := range f.Sections {
		if section.Type == debugelf.SHT_RELA || section.Type == debugelf.SHT_REL {
			t.Fatalf("lifecycle ELF contains relocation section %q", section.Name)
		}
	}
}

func TestImmutableSegmentV1NativeRDataWriteFaults(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native ELF64 write-fault gate requires linux/amd64")
	}
	code := []byte{
		0x48, 0x8d, 0x05, 0, 0, 0, 0, // lea rax,[rip+disp32]
		0xc6, 0x00, 0x01, // mov byte ptr [rax],1
		0xb8, 0x3c, 0, 0, 0, // mov eax,60
		0x31, 0xff, // xor edi,edi
		0x0f, 0x05, // syscall
	}
	rdata := []byte{0}
	layout := LinuxX64LayoutV8(len(code), len(rdata), 0, false)
	codeAddress := int64(LinuxX64BaseVaddr + layout.CodeOffset)
	targetAddress := int64(LinuxX64BaseVaddr + layout.RDataOffset)
	displacement := targetAddress - (codeAddress + 7)
	if displacement < -1<<31 || displacement > 1<<31-1 {
		t.Fatalf("RData displacement out of range: %d", displacement)
	}
	binary.LittleEndian.PutUint32(code[3:7], uint32(int32(displacement)))

	path := filepath.Join(t.TempDir(), "rdata-write-fault")
	if err := WriteELF64LinuxX64(path, &Image{Code: code, RData: rdata}); err != nil {
		t.Fatalf("write ELF: %v", err)
	}
	err := exec.Command(path).Run()
	if err == nil {
		t.Fatal("native RData write unexpectedly succeeded")
	}
	exitError, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("execute immutable ELF: %T: %v", err, err)
	}
	status, ok := exitError.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() {
		t.Fatalf("RData write did not terminate by signal: %v", exitError)
	}
	if signal := status.Signal(); signal != syscall.SIGSEGV && signal != syscall.SIGBUS {
		t.Fatalf("RData write signal = %v, want SIGSEGV or SIGBUS", signal)
	}
}

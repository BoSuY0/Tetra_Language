package elf

import (
	debugelf "debug/elf"
	"encoding/binary"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func actorTaskLifecycleImageForTestV2(code []byte) *Image {
	return &Image{
		Code:        code,
		RData:       make([]byte, LifecycleProfileBytesV1+LifecycleConfigurationBytesV1),
		Data:        []byte("mutable"),
		LifecycleV1: true,
		Lifecycle: &LifecycleMetadataV1{
			ProfileRDataOffset:       0,
			ConfigurationRDataOffset: LifecycleProfileBytesV1,
			FreezeHelperCodeOffset:   0,
		},
		ActorTaskNOBITSV2: &ActorTaskNOBITSRequestV2{},
	}
}

func TestLinuxX64ActorTaskLifecycleV2PlacesTwoClosedNOBITSRegions(t *testing.T) {
	img := actorTaskLifecycleImageForTestV2([]byte{0xc3})
	old := LinuxX64LayoutV8(len(img.Code), len(img.RData), len(img.Data), true)
	layout, err := LinuxX64ActorTaskLifecycleLayoutV2(
		len(img.Code), len(img.RData), len(img.Data),
	)
	if err != nil {
		t.Fatal(err)
	}
	if layout.CodeOffset != old.CodeOffset || layout.RDataOffset != old.RDataOffset ||
		layout.DataOffset != old.DataOffset || layout.DataFileSize != old.DataFileSize ||
		layout.FileSize != old.FileSize ||
		layout.LifecycleControlOffset != old.LifecycleControlOffset ||
		layout.LifecycleEvidenceOffset != old.LifecycleEvidenceOffset ||
		layout.LifecyclePlanOffset != old.LifecyclePlanOffset ||
		layout.LifecyclePageExtentBytes != old.LifecyclePageExtentBytes ||
		layout.ActorTaskLocatorOffset != old.LifecyclePlanOffset+LifecyclePlanPageBytesV1 ||
		layout.ActorTaskTicketOffset != layout.ActorTaskLocatorOffset+ActorTaskLocatorPageBytesV2 ||
		layout.DataMemorySize != old.DataMemorySize+ActorTaskLocatorPageBytesV2+
			ActorTaskTicketArenaBytesV2 {
		t.Fatalf("Actor/Task successor changed V1 geometry or lost NOBITS: %#v, old %#v", layout, old)
	}
	path := filepath.Join(t.TempDir(), "actor-task-lifecycle")
	if err := WriteELF64LinuxX64(path, img); err != nil {
		t.Fatal(err)
	}
	file, err := debugelf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var loads []*debugelf.Prog
	for _, prog := range file.Progs {
		if prog.Type == debugelf.PT_LOAD {
			loads = append(loads, prog)
		}
	}
	if len(loads) != 3 || loads[0].Flags != debugelf.PF_R|debugelf.PF_X ||
		loads[1].Flags != debugelf.PF_R ||
		loads[2].Flags != debugelf.PF_R|debugelf.PF_W ||
		loads[2].Memsz-loads[2].Filesz !=
			LifecyclePageExtentBytesV1+ActorTaskLocatorPageBytesV2+ActorTaskTicketArenaBytesV2 {
		t.Fatalf("Actor/Task load segments are not closed RX/R/RW: %#v", loads)
	}
	for _, region := range []struct {
		name   string
		offset int
		bytes  int
		symbol string
	}{
		{".bss.tetra.actor.p68.locator.v2", layout.ActorTaskLocatorOffset,
			ActorTaskLocatorPageBytesV2, "__tetra_actor_task_p68_locator_page_v2"},
		{".bss.tetra.kernel.actor_ticket_arena.v2", layout.ActorTaskTicketOffset,
			ActorTaskTicketArenaBytesV2, "__tetra_kernel_ticket_arena_v2"},
	} {
		section := file.Section(region.name)
		if section == nil || section.Type != debugelf.SHT_NOBITS ||
			section.Flags != debugelf.SHF_ALLOC|debugelf.SHF_WRITE ||
			section.Addralign != 4096 || section.Size != uint64(region.bytes) ||
			section.Addr != uint64(LinuxX64BaseVaddr+region.offset) ||
			section.Addr < loads[2].Vaddr+loads[2].Filesz ||
			section.Addr+section.Size > loads[2].Vaddr+loads[2].Memsz {
			t.Fatalf("successor NOBITS section %q is unbound: %#v", region.name, section)
		}
	}
	symbols, err := file.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		name   string
		offset int
		bytes  uint64
	}{
		{"__tetra_actor_task_p68_locator_page_v2", layout.ActorTaskLocatorOffset,
			ActorTaskLocatorPageBytesV2},
		{"__tetra_kernel_ticket_arena_v2", layout.ActorTaskTicketOffset,
			ActorTaskTicketArenaBytesV2},
	} {
		found := false
		for _, symbol := range symbols {
			if symbol.Name == want.name {
				found = symbol.Value == uint64(LinuxX64BaseVaddr+want.offset) &&
					symbol.Size == want.bytes &&
					debugelf.ST_BIND(symbol.Info) == debugelf.STB_LOCAL &&
					debugelf.ST_VISIBILITY(symbol.Other) == debugelf.STV_HIDDEN
			}
		}
		if !found {
			t.Fatalf("successor NOBITS symbol %q is absent or unbound", want.name)
		}
	}
}

func TestLinuxX64ActorTaskLifecycleV2RejectsGenericOrNonLifecycleNOBITS(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*Image)
	}{
		{"not lifecycle", func(img *Image) { img.LifecycleV1 = false }},
		{"generic size", func(img *Image) { img.BSSSize = 4096 }},
		{"generic alignment", func(img *Image) { img.BSSAlign = 4096 }},
		{"dynamic", func(img *Image) {
			img.DynamicImports = []DynamicImport{{Library: "libc.so.6", Symbol: "getpid"}}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			img := actorTaskLifecycleImageForTestV2([]byte{0xc3})
			test.mutate(img)
			if err := WriteELF64LinuxX64(filepath.Join(t.TempDir(), "reject"), img); err == nil {
				t.Fatal("unowned or non-lifecycle NOBITS request was accepted")
			}
		})
	}
}

func TestLinuxX64ActorTaskLifecycleV2NativePagesAreMappedWritable(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native successor ELF test requires linux/amd64")
	}
	code := []byte{
		0x48, 0x8d, 0x05, 0, 0, 0, 0, // lea rax,[rip+locator]
		0xc6, 0x00, 0x5a, // mov byte ptr [rax],0x5a
		0x48, 0x8d, 0x05, 0, 0, 0, 0, // lea rax,[rip+ticket]
		0xc6, 0x00, 0x5a, // mov byte ptr [rax],0x5a
		0xb8, 0x3c, 0, 0, 0, // mov eax,60
		0x31, 0xff, // xor edi,edi
		0x0f, 0x05, // syscall
	}
	img := actorTaskLifecycleImageForTestV2(code)
	layout, err := LinuxX64ActorTaskLifecycleLayoutV2(len(code), len(img.RData), len(img.Data))
	if err != nil {
		t.Fatal(err)
	}
	for _, patch := range []struct{ at, target int }{
		{3, layout.ActorTaskLocatorOffset},
		{13, layout.ActorTaskTicketOffset},
	} {
		displacement := int64(patch.target-layout.CodeOffset) - int64(patch.at+4)
		if displacement < -1<<31 || displacement > 1<<31-1 {
			t.Fatal("native successor LEA exceeds signed disp32")
		}
		binary.LittleEndian.PutUint32(code[patch.at:patch.at+4], uint32(int32(displacement)))
	}
	path := filepath.Join(t.TempDir(), "mapped-successor-pages")
	if err := WriteELF64LinuxX64(path, img); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command(path).Run(); err != nil {
		t.Fatalf("successor NOBITS pages were not mapped writable: %v", err)
	}
}

func TestLinuxX64ActorTaskLifecycleV2NativePagesAreNonExecutable(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native successor ELF test requires linux/amd64")
	}
	for _, region := range []struct {
		name string
		base func(LinuxX64LayoutInfo) int
	}{
		{"locator", func(layout LinuxX64LayoutInfo) int { return layout.ActorTaskLocatorOffset }},
		{"ticket", func(layout LinuxX64LayoutInfo) int { return layout.ActorTaskTicketOffset }},
	} {
		t.Run(region.name, func(t *testing.T) {
			code := []byte{
				0x48, 0x8d, 0x05, 0, 0, 0, 0, // lea rax,[rip+NOBITS]
				0xc6, 0x00, 0xc3, // mov byte ptr [rax],ret
				0xff, 0xd0, // call rax
				0xb8, 0x3c, 0, 0, 0, // mov eax,60
				0x31, 0xff, // xor edi,edi
				0x0f, 0x05, // syscall
			}
			img := actorTaskLifecycleImageForTestV2(code)
			layout, err := LinuxX64ActorTaskLifecycleLayoutV2(
				len(code), len(img.RData), len(img.Data),
			)
			if err != nil {
				t.Fatal(err)
			}
			displacement := int64(region.base(layout)-layout.CodeOffset) - 7
			if displacement < -1<<31 || displacement > 1<<31-1 {
				t.Fatal("native successor LEA exceeds signed disp32")
			}
			binary.LittleEndian.PutUint32(code[3:7], uint32(int32(displacement)))
			path := filepath.Join(t.TempDir(), "nonexecuting-successor-page")
			if err := WriteELF64LinuxX64(path, img); err != nil {
				t.Fatal(err)
			}
			err = exec.Command(path).Run()
			failure, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatalf("NOBITS call did not fault: %v", err)
			}
			status, ok := failure.Sys().(syscall.WaitStatus)
			if !ok || !status.Signaled() ||
				(status.Signal() != syscall.SIGSEGV && status.Signal() != syscall.SIGBUS) {
				t.Fatalf("NOBITS execution did not fault by memory signal: %v", err)
			}
		})
	}
}

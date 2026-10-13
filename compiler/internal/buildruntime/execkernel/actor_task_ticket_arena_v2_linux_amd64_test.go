//go:build linux && amd64

package execkernel

import (
	"encoding/binary"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestKernelTicketArenaV2ClosedConstructor(t *testing.T) {
	object, err := BuildLinuxX64KernelTicketArenaObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinuxX64KernelTicketArenaObjectV2(object); err != nil {
		t.Fatal(err)
	}
	if object.BSSBytes != 1_572_864 || object.BSSAlign != 4096 ||
		len(object.Data) != 8 || len(object.Relocs) != 3 ||
		object.Relocs[0].Kind != tobj.RelocDataDisp32 ||
		object.Relocs[1].Kind != tobj.RelocBSSDisp32 ||
		object.Relocs[2].Kind != tobj.RelocDataDisp32 {
		t.Fatalf("ticket arena object has an unexpected extent or relocation inventory")
	}
	for _, mutation := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"code", func(o *tobj.Object) { o.Code[0] ^= 1 }},
		{"nobits-size", func(o *tobj.Object) { o.BSSBytes-- }},
		{"nobits-alignment", func(o *tobj.Object) { o.BSSAlign = 64 }},
		{"guard-initial", func(o *tobj.Object) { o.Data[0] = 1 }},
		{"bss-relocation", func(o *tobj.Object) { o.Relocs[1].Addend = 8 }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := *object
			changed.Code = append([]byte(nil), object.Code...)
			changed.Data = append([]byte(nil), object.Data...)
			changed.Relocs = append([]tobj.Reloc(nil), object.Relocs...)
			mutation.edit(&changed)
			if ValidateLinuxX64KernelTicketArenaObjectV2(&changed) == nil {
				t.Fatal("substituted ticket arena was accepted")
			}
		})
	}
}

// This executes the constructor against a real ELF NOBITS mapping. The
// linker, rather than test byte patching, resolves the local BSS displacement.
func TestKernelTicketArenaV2NativeLinkedExtent(t *testing.T) {
	arena, err := BuildLinuxX64KernelTicketArenaObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	main := kernelTicketArenaNativeMainV2(t)
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{main, arena}, "ticket_arena_v2_test_main",
	)
	if err != nil {
		t.Fatal(err)
	}
	if image.BSSSize != KernelTicketArenaBytesV2 || image.BSSAlign != 4096 {
		t.Fatalf("linked NOBITS = %d bytes, alignment %d", image.BSSSize, image.BSSAlign)
	}
	path := filepath.Join(t.TempDir(), "ticket-arena-v2")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).CombinedOutput()
	if err != nil {
		t.Fatalf("native ticket arena: %v, output %q", err, output)
	}
}

func kernelTicketArenaNativeMainV2(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle1V1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	e.PushR12() // align RSP before calls
	firstCall := e.CallRel32()
	e.TestRaxRax()
	var fail []int
	fail = append(fail, e.JzRel32())
	e.Emit(0x49, 0x89, 0xc4) // mov r12,rax
	e.Emit(0x49, 0xf7, 0xc4, 0xff, 0x0f, 0, 0)
	fail = append(fail, e.JnzRel32())
	activation, _ := runtimeabi.PackKernelTicketControlV1(
		runtimeabi.TicketKindActivationV1,
		runtimeabi.ActivationTicketUnboundV1, 1,
	)
	batch, _ := runtimeabi.PackKernelTicketControlV1(
		runtimeabi.TicketKindBatchV1,
		runtimeabi.BatchTicketFreeV1, 1,
	)
	for _, check := range []struct {
		offset int
		value  uint64
	}{
		{0, activation},
		{168, uint64(1) << 32},
		{8, 0},
		{176, 0},
		{4095 * 192, activation},
		{4095*192 + 168, uint64(1) << 32},
		{4096 * 192, batch},
		{4096*192 + 168, uint64(1) << 32},
		{8191 * 192, batch},
		{8191*192 + 168, uint64(1) << 32},
		{KernelTicketArenaBytesV2 - 8, 0},
	} {
		e.Emit(0x49, 0x8b, 0x84, 0x24)
		var displacement [4]byte
		binary.LittleEndian.PutUint32(displacement[:], uint32(check.offset))
		e.Emit(displacement[:]...)
		e.MovRdxImm64(check.value)
		e.CmpRdxRax()
		fail = append(fail, e.JnzRel32())
	}
	secondCall := e.CallRel32()
	e.TestRaxRax()
	fail = append(fail, e.JnzRel32()) // one-shot retry must fail
	e.Emit(0x31, 0xc0)                // success exit status
	e.PopR12()
	e.Ret()
	failure := len(e.Buf)
	e.MovEaxImm32(1)
	e.PopR12()
	e.Ret()
	for _, at := range fail {
		if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
			t.Fatal(err)
		}
	}
	return &tobj.Object{
		Target: "linux-x64", Module: "ticket_arena_v2_native_test",
		RequirementProfile: &profile,
		Code:               e.Buf,
		Symbols: []tobj.Symbol{{
			Name: "ticket_arena_v2_test_main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocCallRel32, At: uint32(firstCall), Name: KernelTicketArenaBootstrapSymbolV2},
			{Kind: tobj.RelocCallRel32, At: uint32(secondCall), Name: KernelTicketArenaBootstrapSymbolV2},
		},
	}
}

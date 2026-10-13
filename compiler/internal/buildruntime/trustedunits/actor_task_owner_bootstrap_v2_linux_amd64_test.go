//go:build linux && amd64

package trustedunits_test

import (
	"encoding/binary"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

const actorTaskBootstrapNativeGenerationV2 = uint64(0x1_0000_0007)

func TestActorTaskOwnerBootstrapV2ClosedConstructor(t *testing.T) {
	object, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := trustedunits.ValidateActorTaskOwnerBootstrapObjectV2(object); err != nil {
		t.Fatal(err)
	}
	if len(object.Data) != 8 || object.BSSBytes != 0 || len(object.Relocs) != 3 ||
		object.Relocs[0].Kind != tobj.RelocDataDisp32 ||
		object.Relocs[1].Kind != tobj.RelocCallRel32 ||
		object.Relocs[1].Name != runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol ||
		object.Relocs[2].Kind != tobj.RelocDataDisp32 {
		t.Fatal("Actor/Task producer has an unexpected data or call inventory")
	}
	for _, mutation := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"code", func(o *tobj.Object) { o.Code[0] ^= 1 }},
		{"guard", func(o *tobj.Object) { o.Data[0] = 1 }},
		{"binder-target", func(o *tobj.Object) { o.Relocs[1].Name = "other" }},
		{"actor-owner-profile", func(o *tobj.Object) { o.RequirementProfile = nil }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := *object
			changed.Code = append([]byte(nil), object.Code...)
			changed.Data = append([]byte(nil), object.Data...)
			changed.Relocs = append([]tobj.Reloc(nil), object.Relocs...)
			mutation.edit(&changed)
			if trustedunits.ValidateActorTaskOwnerBootstrapObjectV2(&changed) == nil {
				t.Fatal("substituted Actor/Task producer was accepted")
			}
		})
	}
}

// This executes the production constructor's mmap, row initialization,
// descriptor construction, bind call, one-shot guard and exact-length munmap.
// The bind target is a native test oracle, not the Memory provider. A separate
// integration test must exercise the actual Memory binder after Runtime owner
// handle 3 is produced by a closed caller.
func TestActorTaskOwnerBootstrapV2NativeMappingAndBindingArguments(t *testing.T) {
	producer, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	main := actorTaskBootstrapNativeMainV2(t)
	binder := actorTaskBootstrapNativeBinderOracleV2(t)
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{main, producer, binder}, "actor_task_bootstrap_v2_test_main",
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "actor-task-bootstrap-v2")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).CombinedOutput()
	if err != nil {
		t.Fatalf("native Actor/Task bootstrap: %v, output %q", err, output)
	}
}

func TestActorTaskOwnerBootstrapV2NativeBindFailureUnmapsAndBurnsGuard(t *testing.T) {
	producer, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	main := actorTaskBootstrapNativeRejectMainV2(t)
	binder := actorTaskBootstrapNativeRejectBinderV2(t)
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{main, producer, binder}, "actor_task_bootstrap_v2_reject_main",
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "actor-task-bootstrap-v2-reject")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).CombinedOutput()
	if err != nil {
		t.Fatalf("native Actor/Task rollback: %v, output %q", err, output)
	}
}

func actorTaskBootstrapNativeRejectMainV2(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	var fails []int
	e.PushR12()
	e.SubRspImm32(16) // aligned SysV call frame and mincore vector
	e.MovRaxImm64(actorTaskBootstrapNativeGenerationV2)
	e.MovRdiRax()
	firstCall := e.CallRel32()
	e.TestRaxRax()
	fails = append(fails, e.JnzRel32())
	dataAt := e.LeaRaxRipDisp()
	e.Emit(0x4c, 0x8b, 0x20) // mov r12,[rax]: exact rejected mmap base
	e.Emit(0x4d, 0x85, 0xe4)
	fails = append(fails, e.JzRel32())
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	e.MovEsiImm32(4096)
	e.Emit(0x48, 0x89, 0xe2) // mov rdx,rsp
	e.MovEaxImm32(27)        // SYS_mincore
	e.Emit(0x0f, 0x05)
	e.MovRdxImm64(^uint64(11)) // -ENOMEM
	e.CmpRdxRax()
	fails = append(fails, e.JnzRel32())
	e.MovRaxImm64(actorTaskBootstrapNativeGenerationV2)
	e.MovRdiRax()
	secondCall := e.CallRel32()
	e.TestRaxRax()
	fails = append(fails, e.JnzRel32()) // no retry after bind failure
	e.Emit(0x31, 0xc0)
	e.AddRspImm32(16)
	e.PopR12()
	e.Ret()
	failure := len(e.Buf)
	e.MovEaxImm32(1)
	e.AddRspImm32(16)
	e.PopR12()
	e.Ret()
	for _, at := range fails {
		if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
			t.Fatal(err)
		}
	}
	return &tobj.Object{
		Target: "linux-x64", Module: "actor_task_bootstrap_v2_reject_main",
		RequirementProfile: &profile,
		Code:               e.Buf,
		Symbols: []tobj.Symbol{{
			Name:         "actor_task_bootstrap_v2_reject_main",
			Section:      tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{
			{
				Kind: tobj.RelocCallRel32,
				At:   uint32(firstCall),
				Name: trustedunits.ActorTaskOwnerBootstrapSymbolV2,
			},
			{Kind: tobj.RelocDataDisp32, At: uint32(dataAt), Name: "actor_task_bootstrap_v2_rejected_base"},
			{
				Kind: tobj.RelocCallRel32,
				At:   uint32(secondCall),
				Name: trustedunits.ActorTaskOwnerBootstrapSymbolV2,
			},
		},
	}
}

func actorTaskBootstrapNativeRejectBinderV2(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	e.MovRaxFromRdiDisp(16)
	e.Emit(0x48, 0x8d, 0x15, 0, 0, 0, 0) // lea rdx,[rip+saved base]
	dataAt := len(e.Buf) - 4
	e.Emit(0x48, 0x89, 0x02) // mov [rdx],rax
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
	e.Ret()
	return &tobj.Object{
		Target: "linux-x64", Module: "actor_task_bootstrap_v2_reject_binder",
		RequirementProfile: &profile,
		Code:               e.Buf, Data: make([]byte, 8),
		Symbols: []tobj.Symbol{
			{
				Name:         runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol,
				Section:      tobj.SymbolSectionCodeV1,
				HasSignature: true, ParamSlots: 2, ReturnSlots: 1,
			},
			{
				Name:    "actor_task_bootstrap_v2_rejected_base",
				Section: tobj.SymbolSectionDataV1,
			},
		},
		Relocs: []tobj.Reloc{{Kind: tobj.RelocDataDisp32, At: uint32(dataAt)}},
	}
}

func actorTaskBootstrapNativeMainV2(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	var fails []int
	e.PushR12() // SysV call alignment
	e.MovRaxImm64(0)
	e.MovRdiRax()
	zeroGenerationCall := e.CallRel32()
	e.TestRaxRax()
	fails = append(fails, e.JnzRel32())
	e.MovRaxImm64(actorTaskBootstrapNativeGenerationV2)
	e.MovRdiRax()
	validCall := e.CallRel32()
	e.TestRaxRax()
	fails = append(fails, e.JzRel32())
	e.Emit(0x49, 0x89, 0xc4) // mov r12,rax
	e.Emit(0x49, 0xf7, 0xc4, 0xff, 0x0f, 0, 0)
	fails = append(fails, e.JnzRel32())
	// Check the five persistent words and adjacent virgin bytes in both edge
	// rows and a middle row.
	for _, check := range []struct {
		offset int
		value  uint64
	}{
		{0, 1}, {8, 0x10000}, {16, 0}, {96, 0x10}, {104, 0},
		{360, 0x100}, {368, 0}, {512, 1}, {520, 0},
		{2048*896 + 0, 1}, {2048*896 + 8, 0x10000},
		{2048*896 + 96, 0x10}, {2048*896 + 360, 0x100},
		{2048*896 + 512, 1},
		{4095*896 + 0, 1}, {4095*896 + 8, 0x10000},
		{4095*896 + 96, 0x10}, {4095*896 + 360, 0x100},
		{4095*896 + 512, 1}, {4095*896 + 520, 0},
		{3_670_016 - 8, 0},
	} {
		e.Emit(0x49, 0x8b, 0x84, 0x24)
		var displacement [4]byte
		binary.LittleEndian.PutUint32(displacement[:], uint32(check.offset))
		e.Emit(displacement[:]...)
		e.MovRdxImm64(check.value)
		e.CmpRdxRax()
		fails = append(fails, e.JnzRel32())
	}
	e.MovRaxImm64(actorTaskBootstrapNativeGenerationV2)
	e.MovRdiRax()
	secondCall := e.CallRel32()
	e.TestRaxRax()
	fails = append(fails, e.JnzRel32())
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	e.MovEsiImm32(3_670_016)
	e.MovEaxImm32(11)
	e.Emit(0x0f, 0x05) // native munmap of the one original extent
	e.TestEaxEax()
	fails = append(fails, e.JnzRel32())
	e.Emit(0x31, 0xc0)
	e.PopR12()
	e.Ret()
	failure := len(e.Buf)
	e.MovEaxImm32(1)
	e.PopR12()
	e.Ret()
	for _, at := range fails {
		if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
			t.Fatal(err)
		}
	}
	return &tobj.Object{
		Target: "linux-x64", Module: "actor_task_bootstrap_v2_native_main",
		RequirementProfile: &profile,
		Code:               e.Buf,
		Symbols: []tobj.Symbol{{
			Name:         "actor_task_bootstrap_v2_test_main",
			Section:      tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{
			{
				Kind: tobj.RelocCallRel32,
				At:   uint32(zeroGenerationCall),
				Name: trustedunits.ActorTaskOwnerBootstrapSymbolV2,
			},
			{
				Kind: tobj.RelocCallRel32,
				At:   uint32(validCall),
				Name: trustedunits.ActorTaskOwnerBootstrapSymbolV2,
			},
			{
				Kind: tobj.RelocCallRel32,
				At:   uint32(secondCall),
				Name: trustedunits.ActorTaskOwnerBootstrapSymbolV2,
			},
		},
	}
}

func actorTaskBootstrapNativeBinderOracleV2(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
		actorTaskBootstrapNativeGenerationV2,
	)
	if !ok {
		t.Fatal("Actor/Task shape is absent")
	}
	e := &x64.Emitter{}
	var fails []int
	e.CmpRsiImm32(runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2)
	fails = append(fails, e.JnzRel32())
	fields := [12]uint64{
		uint64(96)<<32 | 2,
		uint64(shape.OwnerKindMask)<<32 | uint64(shape.ResolverClass),
		0, actorTaskBootstrapNativeGenerationV2,
		uint64(shape.RowBytes)<<32 | uint64(shape.ArenaBytes),
		uint64(shape.StateOffset)<<32 | uint64(shape.RowCount),
		uint64(shape.DomainOffset)<<32 | uint64(shape.GenerationOffset),
		uint64(shape.ResolverProfile)<<32 | uint64(shape.AuthorityOffset),
	}
	for word := 0; word < 4; word++ {
		fields[8+word] = binary.LittleEndian.Uint64(
			shape.LayoutDigest[word*8 : (word+1)*8],
		)
	}
	for word, value := range fields {
		if word == 2 {
			continue
		}
		e.MovRaxFromRdiDisp(int32(word * 8))
		e.MovRdxImm64(value)
		e.CmpRdxRax()
		fails = append(fails, e.JnzRel32())
	}
	e.MovRaxFromRdiDisp(16)
	e.TestRaxRax()
	fails = append(fails, e.JzRel32())
	e.Emit(0x48, 0xf7, 0xc0, 0xff, 0x0f, 0, 0)
	fails = append(fails, e.JnzRel32())
	e.Emit(0x49, 0x89, 0xc0) // mov r8,rax
	e.MovEcxImm32(4096)
	loop := len(e.Buf)
	for _, check := range []struct {
		offset int32
		value  int32
	}{
		{0, 1}, {8, 0x10000}, {16, 0}, {96, 0x10}, {104, 0},
		{360, 0x100}, {368, 0}, {512, 1}, {520, 0},
	} {
		e.Emit(0x49, 0x8b, 0x80) // mov rax,[r8+disp32]
		var displacement [4]byte
		binary.LittleEndian.PutUint32(displacement[:], uint32(check.offset))
		e.Emit(displacement[:]...)
		e.CmpRaxImm32(check.value)
		fails = append(fails, e.JnzRel32())
	}
	e.AddR8Imm32(896)
	e.Emit(0xff, 0xc9)
	back := e.JnzRel32()
	e.Emit(0x31, 0xc0)
	e.Ret()
	failure := len(e.Buf)
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusInvalidArgument))
	e.Ret()
	for _, at := range fails {
		if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
			t.Fatal(err)
		}
	}
	if err := x64.PatchRel32(e.Buf, back, loop); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target: "linux-x64", Module: "actor_task_bootstrap_v2_binder_oracle",
		RequirementProfile: &profile,
		Code:               e.Buf,
		Symbols: []tobj.Symbol{{
			Name:         runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol,
			Section:      tobj.SymbolSectionCodeV1,
			HasSignature: true, ParamSlots: 2, ReturnSlots: 1,
		}},
	}
}

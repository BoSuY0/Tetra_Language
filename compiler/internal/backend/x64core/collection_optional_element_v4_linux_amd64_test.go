//go:build linux && amd64

package x64core

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
)

// The native fixtures exercise the private physical transport contract. They
// do not bypass the checker gate in a source build or prove source admission.
func TestCollectionOptionalTransportNativeV4(t *testing.T) {
	for _, test := range []struct {
		name       string
		iterations int32
		present    bool
		payloadLen int32
	}{
		{"mixed_1500", 1500, true, 1048576},
		{"absent_1500", 1500, false, 0},
		{"empty_some_1500", 1500, true, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := collectionOptionalNativeFunctionV4(t)
			fn.Instrs = collectionOptionalNativeLifecycleV4(
				test.iterations, test.present, test.payloadLen,
			)
			runCollectionOptionalNativeV4(t, fn, test.name, 0, true)
		})
	}
}

func TestCollectionOptionalStateNativeV4(t *testing.T) {
	for _, test := range []struct {
		name               string
		filled, tag, token uint64
		live               uint64
		wantStatus         int
	}{
		{"none_poisoned_payload", 1, 0, 0, 0, 0},
		{"unfilled", 0, 0, 0, 0, 1},
		{"invalid_filled", 2, 0, 0, 0, 1},
		{"invalid_tag", 1, 2, 0, 0, 1},
		{"negative_tag", 1, ^uint64(0), 0, 0, 1},
		{"none_live", 1, 0, 0, 1, 1},
		{"none_token", 1, 0, 9, 0, 1},
		{"some_not_live", 1, 1, 9, 0, 1},
		{"some_invalid_live", 1, 1, 9, 2, 1},
	} {
		for _, take := range []bool{false, true} {
			name := fmt.Sprintf("state_%s_take_%t", test.name, take)
			t.Run(name, func(t *testing.T) {
				record := make([]byte, 48)
				for offset, value := range map[int]uint64{
					0: ^uint64(0), 8: ^uint64(0), 16: test.tag,
					24: test.filled, 32: test.token, 40: test.live,
				} {
					binary.LittleEndian.PutUint64(record[offset:], value)
				}
				kind := ir.IRCollectionLoadV1
				if take {
					kind = ir.IRCollectionTakeV1
				}
				instr := collectionOptionalNativeLayoutV4(kind)
				instr.CollectionTokenLocals = []int{1}
				code := []ir.IRInstr{
					{Kind: ir.IRStrLit, Str: record, BlobStorage: ir.IRBlobStorageMutableV1},
					{Kind: ir.IRStoreLocal, Local: 1}, {Kind: ir.IRStoreLocal, Local: 0},
					{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRConstI32, Imm: 1},
					{Kind: ir.IRConstI32}, instr,
					{Kind: ir.IRStoreLocal, Local: 4}, {Kind: ir.IRStoreLocal, Local: 3},
					{Kind: ir.IRStoreLocal, Local: 2},
				}
				for _, local := range []int{2, 3, 4} {
					code = append(code, ir.IRInstr{Kind: ir.IRLoadLocal, Local: local},
						ir.IRInstr{Kind: ir.IRConstI64}, ir.IRInstr{Kind: ir.IRCmpEqI64},
						ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 99})
				}
				code = append(code, ir.IRInstr{Kind: ir.IRConstI32},
					ir.IRInstr{Kind: ir.IRReturn}, ir.IRInstr{Kind: ir.IRLabel, Label: 99},
					ir.IRInstr{Kind: ir.IRConstI32, Imm: 71}, ir.IRInstr{Kind: ir.IRReturn})
				fn := ir.IRFunc{Name: "main", LocalSlots: 5, ReturnSlots: 1, Instrs: code,
					ContractDigest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(name)))}
				runCollectionOptionalNativeV4(t, fn, name, test.wantStatus, false)
			})
		}
	}
}

func collectionOptionalNativeLayoutV4(kind ir.IRInstrKind) ir.IRInstr {
	layout := &ir.CollectionOptionalElementV4{
		ValueBytes: 24, Stride: 48, TagOffset: 16, FilledOffset: 24, PresentValue: 1,
		Leaves: []ir.CollectionOptionalLeafV4{{
			ValueOffset: 0, TokenOffset: 32, LiveOffset: 40, TagOffset: 16, PresentValue: 1,
		}},
	}
	return ir.IRInstr{
		Kind: kind, ArgSlots: 3, CollectionStride: 48, CollectionOptionalV4: layout,
		CollectionSlotOffsets: []uint32{0, 8, 16}, CollectionValueOffsets: []uint32{0},
		CollectionTokenOffsets: []uint32{32}, CollectionLiveOffsets: []uint32{40},
		CollectionValueLocals: []int{5, 6, 7}, CollectionTokenLocals: []int{8},
		CollectionLengthLocal: 3, CollectionAddressLocal: 9,
		CollectionBaseLocal: 10, CollectionIndexLocal: 11,
		RequiresMemDomain: true, MemoryDomainLocal: 0, AllocatorAuthorityLocal: 1,
	}
}

func collectionOptionalNativeAllocationV4(kind ir.IRInstrKind, token int) ir.IRInstr {
	role := "produce"
	if kind == ir.IRDropOwned || kind == ir.IRReleaseAllocation {
		role = "drop"
	}
	instr := annotatedMemoryV2Instr(kind, testAllocationReleasePlanRef(role, role), token)
	instr.MemoryDomainLocal, instr.AllocatorAuthorityLocal = 0, 1
	if kind == ir.IRCollectionMakeV1 || kind == ir.IRDropOwned && token == 4 {
		layout := collectionOptionalNativeLayoutV4(kind)
		layout.LayoutID = instr.LayoutID
		layout.OwnershipDomain, layout.ReleaseKind = instr.OwnershipDomain, instr.ReleaseKind
		layout.ReleasePlan, layout.OwnerTokenLocal = instr.ReleasePlan, instr.OwnerTokenLocal
		layout.HasOwnerToken = true
		return layout
	}
	return instr
}

func collectionOptionalNativeFunctionV4(t *testing.T) ir.IRFunc {
	t.Helper()
	fn := islandCapabilityNativeFunctionForTest(t)
	fn.LocalSlots = 18
	return fn
}

func collectionOptionalNativeLifecycleV4(
	iterations int32, present bool, payloadLen int32,
) []ir.IRInstr {
	var code []ir.IRInstr
	emit := func(in ...ir.IRInstr) { code = append(code, in...) }
	storeConstant := func(local int, value uint64) {
		emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: value},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: local})
	}
	checkLocal := func(local int, value uint64) {
		emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local},
			ir.IRInstr{Kind: ir.IRConstI64, Imm64: value}, ir.IRInstr{Kind: ir.IRCmpEqI64},
			ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 99})
	}
	index := func(slot int32) {
		emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2},
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 3}, ir.IRInstr{Kind: ir.IRConstI32, Imm: slot})
	}
	put := func(slot int32, emptyOnly bool) {
		index(slot)
		instr := collectionOptionalNativeLayoutV4(ir.IRCollectionPutV1)
		instr.CollectionPutEmptyOnly = emptyOnly
		if emptyOnly {
			instr.RequiresMemDomain = false
			instr.MemoryDomainLocal, instr.AllocatorAuthorityLocal = -1, -1
		}
		emit(instr)
		checkLocal(8, 0)
	}
	read := func(slot int32, take bool, wantTag uint64) {
		index(slot)
		kind := ir.IRCollectionLoadV1
		first := 14
		if take {
			kind, first = ir.IRCollectionTakeV1, 5
		}
		emit(collectionOptionalNativeLayoutV4(kind))
		for valueSlot := 2; valueSlot >= 0; valueSlot-- {
			emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: first + valueSlot})
		}
		checkLocal(first+2, wantTag)
		if wantTag == 0 {
			checkLocal(first, 0)
			checkLocal(first+1, 0)
			if take {
				checkLocal(8, 0)
			}
		} else {
			checkLocal(first+1, uint64(payloadLen))
			if payloadLen > 0 {
				emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: first},
					ir.IRInstr{Kind: ir.IRLoadLocal, Local: first + 1}, ir.IRInstr{Kind: ir.IRConstI32},
					ir.IRInstr{Kind: ir.IRIndexLoadU8}, ir.IRInstr{Kind: ir.IRConstI32, Imm: 23},
					ir.IRInstr{Kind: ir.IRCmpEqI32}, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 99})
			} else {
				checkLocal(first, 0)
			}
		}
	}
	none := func() {
		// The inactive operands contain poison. No payload or token is copied.
		storeConstant(5, ^uint64(0))
		storeConstant(6, ^uint64(0))
		storeConstant(7, 0)
		storeConstant(8, 0xfeed)
	}
	some := func() {
		emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: payloadLen},
			collectionOptionalNativeAllocationV4(ir.IRMakeSliceU8, 8),
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: 6},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: 5})
		storeConstant(7, 1)
		if payloadLen > 0 {
			emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 5},
				ir.IRInstr{Kind: ir.IRLoadLocal, Local: 6}, ir.IRInstr{Kind: ir.IRConstI32},
				ir.IRInstr{Kind: ir.IRConstI32, Imm: 23}, ir.IRInstr{Kind: ir.IRIndexStoreU8})
		}
	}
	// The root is a distinct 1.5 MiB allocation. Syscall tracing can count its
	// birth/release separately from the 1 MiB optional payload generations.
	emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 32768},
		collectionOptionalNativeAllocationV4(ir.IRCollectionMakeV1, 4),
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: 3},
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2})
	storeConstant(12, 0)
	emit(ir.IRInstr{Kind: ir.IRLabel, Label: 20},
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 12},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: iterations}, ir.IRInstr{Kind: ir.IRCmpLtI32},
		ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 21})
	if present {
		some()
		put(0, false)
		read(0, false, 1)
		read(0, true, 1)
		put(1, false)
	}
	none()
	put(0, false)
	read(0, false, 0)
	read(0, true, 0)
	put(0, true)
	none()
	put(1, false)
	read(1, false, 0)
	emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 12}, ir.IRInstr{Kind: ir.IRConstI32, Imm: 1},
		ir.IRInstr{Kind: ir.IRAddI32}, ir.IRInstr{Kind: ir.IRStoreLocal, Local: 12},
		ir.IRInstr{Kind: ir.IRJmp, Label: 20}, ir.IRInstr{Kind: ir.IRLabel, Label: 21})
	if present {
		some()
		put(1, false)
	}
	emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2},
		collectionOptionalNativeAllocationV4(ir.IRDropOwned, 4),
		collectionOptionalNativeAllocationV4(ir.IRReleaseAllocation, 4),
		ir.IRInstr{Kind: ir.IRConstI32}, ir.IRInstr{Kind: ir.IRReturn},
		ir.IRInstr{Kind: ir.IRLabel, Label: 99}, ir.IRInstr{Kind: ir.IRConstI32, Imm: 71},
		ir.IRInstr{Kind: ir.IRReturn})
	return code
}

func runCollectionOptionalNativeV4(
	t *testing.T, fn ir.IRFunc, name string, wantStatus int, memory bool,
) {
	t.Helper()
	object, err := x64obj.BuildObject([]ir.IRFunc{fn}, NewEmitFunc(x64abi.LinuxSysV()),
		x64.CodegenOptions{ReleaseOptimize: true}, x64obj.Options{})
	if err != nil {
		t.Fatal(err)
	}
	object.Target, object.Module = "linux-x64", "fixture.collection.optional.v4"
	profile, err := tobj.DeriveObjectRequirementsV1(object.Target, []ir.IRFunc{fn})
	if err != nil {
		t.Fatal(err)
	}
	object.RequirementProfile = &profile
	objects := []*tobj.Object{object}
	entryName := "main"
	if memory {
		entry, binding, err := buildruntime.BuildMemoryRuntimeV2EntryFuncsWithBinding(
			"main", true,
		)
		if err != nil {
			t.Fatal(err)
		}
		entryObject, err := x64obj.BuildObject([]ir.IRFunc{entry, binding},
			NewEmitFunc(x64abi.LinuxSysV()), x64.CodegenOptions{}, x64obj.Options{})
		if err != nil {
			t.Fatal(err)
		}
		entryObject.Target, entryObject.Module = "linux-x64", "__memrt_entry"
		entryProfile, err := tobj.DeriveObjectRequirementsV1(
			"linux-x64", []ir.IRFunc{entry, binding},
		)
		if err != nil {
			t.Fatal(err)
		}
		entryObject.RequirementProfile = &entryProfile
		objects = append(objects, entryObject)
		objects, err = memrt.SelectProvider("linux-x64", objects)
		if err != nil {
			t.Fatal(err)
		}
		entryName = buildruntime.MemoryRuntimeV2EntrySymbol
	}
	// This is the ordinary explicit-V2 source product: the generated entry
	// attaches the worker and forwards its binding. RTM products have a
	// different lifecycle root and are not the product under test here.
	image, err := linker.LinkLinuxX64(objects, entryName)
	if err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("W3_COLLECTION_NATIVE_OUT")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", "-c", "ulimit -v 1600000; exec \"$1\"", "sh", path)
	output, err := command.CombinedOutput()
	if command.ProcessState == nil || ctx.Err() != nil ||
		command.ProcessState.ExitCode() != wantStatus || len(output) != 0 {
		t.Fatalf("native status=%v error=%v output=%q, want %d",
			command.ProcessState, err, output, wantStatus)
	}
	wire, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("native binary=%s sha256=%x cap_kib=1600000 status=%d",
		path, sha256.Sum256(wire), command.ProcessState.ExitCode())
}

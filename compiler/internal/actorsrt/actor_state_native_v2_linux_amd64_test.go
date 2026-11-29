//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
	"unsafe"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

// These tests run the unselected Actor state V2 native Code
// (execkernel.BuildActorStateNativeCodeV2) in static ELF executables and the
// Go model actor_state_v2.go on the same 896-byte record image. The native
// provider stubs log every call, so the stub log is compared with the
// provider calls the model makes, argument by argument. Each case owns one
// 8192-byte cell:
//
//	0..4864  the record at (ordinal*896) % 4096, mapping base below it
//	4880     DROP block            5000  step count, 5008+16k steps
//	5072     mapping base          5080  ordinal
//	5120     PUBLISH block         5280  BORROW block
//	5376     environment           5632  drop field pairs
//	5760     injected stub+1       5768  its RAX
//	5824     ALLOC result (40)     5888  initial bytes, 5920 INOUT bytes
//	5952     BORROW destination    6016  INOUT block
//	6144     stub log count        6152+64n {stub, RDI, RSI, RDX, RCX, R8, R9}
//	8080+16k step RAX and RDX
const (
	asndCellV2      = 8192
	asndDropV2      = 4880
	asndStepsV2     = 5000
	asndBaseV2      = 5072
	asndOrdinalV2   = 5080
	asndPublishV2   = 5120
	asndBorrowV2    = 5280
	asndEnvV2       = 5376
	asndFieldsV2    = 5632
	asndInjectV2    = 5760
	asndStatusV2    = 5768
	asndAllocV2     = 5824
	asndInitialV2   = 5888
	asndInoutSrcV2  = 5920
	asndDestV2      = 5952
	asndInoutV2     = 6016
	asndLogV2       = 6144
	asndLogMaxV2    = 30
	asndResultsV2   = 8080
	asndStepMaxV2   = 4
	asndRecordMaxV2 = 4864
)

const (
	asndPublishStepV2 = iota
	asndBorrowStepV2
	asndInoutStepV2
	asndDropStepV2
)

const (
	asndDCV2 = execkernel.ActorStateNativeStubDomainCheckV2
	asndChV2 = execkernel.ActorStateNativeStubChargeV2
	asndAlV2 = execkernel.ActorStateNativeStubAllocV2
	asndWrV2 = execkernel.ActorStateNativeStubWriteV2
	asndDBV2 = execkernel.ActorStateNativeStubDropBeginV2
	asndZRV2 = execkernel.ActorStateNativeStubZeroRangeV2
	asndZAV2 = execkernel.ActorStateNativeStubZeroAllV2
	asndDFV2 = execkernel.ActorStateNativeStubDropFinishV2
	asndReV2 = execkernel.ActorStateNativeStubReleaseV2
	asndClV2 = execkernel.ActorStateNativeStubCloseV2
	asndTkV2 = execkernel.ActorStateNativeStubTicketV2
	asndSRV2 = execkernel.ActorStateNativeStubSlotReleaseV2
	asndRdV2 = execkernel.ActorStateNativeStubReadV2

	asndRefusedV2    = execkernel.ActorStateNativeRefusedV2
	asndDoneV2       = execkernel.ActorStateNativeDoneV2
	asndRolledBackV2 = execkernel.ActorStateNativeRolledBackV2
)

// asndArgcV2 is the number of meaningful arguments of each stub.
var asndArgcV2 = []int{4, 1, 5, 5, 4, 6, 5, 4, 1, 4, 2, 2, 5}

type asndCallV2 struct {
	stub int
	args [6]uint64
}

func (call asndCallV2) String() string {
	return fmt.Sprintf("stub%d%x", call.stub, call.args[:asndArgcV2[call.stub]])
}

type asndCaseV2 struct {
	name       string
	record     []byte
	ordinal    uint32
	descriptor ActorStateRuntimeDescriptorV2
	steps      []int
	// PUBLISH block.
	generation, domain, authority, fault uint64
	initial                              []byte
	alloc                                [40]byte
	// BORROW, INOUT and DROP blocks.
	handle            ActorStateHandleV2
	inoutOffset       uint64
	inoutValue        []byte
	reason, dropFault uint64
	inject            int
	status            uint64
}

type asndResultV2 struct {
	cell   uint64
	record []byte
	raw    []byte
	calls  []asndCallV2
	routes [][2]uint64
}

func asndRecordOffsetV2(ordinal uint32) int { return int(ordinal) * acndRecordV1 % 4096 }

func asndRecordBytesV2(t *testing.T, owner *ActorRuntimeOwnerV1, ordinal uint32) []byte {
	t.Helper()
	record, err := owner.RegistryV1().RecordV1(ordinal)
	if err != nil {
		t.Fatal(err)
	}
	if unsafe.Sizeof(*record) != acndRecordV1 {
		t.Fatalf("ACTOR_TASK record is %d bytes", unsafe.Sizeof(*record))
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(record)), acndRecordV1)
}

func asndPutHandleV2(raw []byte, at int, handle ActorStateHandleV2) {
	acndPutV1(raw, at+execkernel.ActorStateNativeHandleOrdinalV2, uint64(handle.Ordinal))
	acndPutV1(raw, at+execkernel.ActorStateNativeHandleGenerationV2, handle.Generation)
	acndPutV1(raw, at+execkernel.ActorStateNativeHandleRootV2, handle.StateRoot)
	acndPutV1(raw, at+execkernel.ActorStateNativeHandleTokenV2, handle.AllocationToken)
	acndPutV1(raw, at+execkernel.ActorStateNativeHandleBytesV2, handle.StateBytes)
	copy(raw[at+execkernel.ActorStateNativeHandleDigestV2:], handle.DescriptorDigest[:])
	acndPutV1(raw, at+execkernel.ActorStateNativeHandleMoveCountV2, handle.MoveCount)
}

// asndStubV2 logs one call and returns the injected status or 0. ALLOC
// copies the cell's 40-byte allocation to [R8]. It clobbers RAX, R10, R11.
func asndStubV2(a *acndAsmV1, stub int) {
	a.label(fmt.Sprintf("stub.%d", stub))
	a.movabs(11, acndControlV1)
	a.load(11, 11, 8)
	a.load(10, 11, asndLogV2)
	a.ri(7, 10, asndLogMaxV2)
	a.jcc(0x3, "fail") // jae: log overflow
	a.rr(0x89, 0, 10)
	a.shift(4, 0, 6)
	a.rr(0x01, 0, 11)
	a.ri(0, 10, 1)
	a.store(11, asndLogV2, 10)
	a.movabs(10, uint64(stub))
	a.store(0, asndLogV2+8, 10)
	for slot, reg := range []int{7, 6, 2, 1, 8, 9} {
		a.store(0, int32(asndLogV2+16+8*slot), reg)
	}
	if stub == asndAlV2 {
		for word := int32(0); word < 40; word += 8 {
			a.load(10, 11, asndAllocV2+word)
			a.store(8, word, 10)
		}
	}
	a.load(10, 11, asndInjectV2)
	a.ri(7, 10, int32(stub+1))
	a.jcc(0x5, fmt.Sprintf("stub.ok.%d", stub))
	a.load(0, 11, asndStatusV2)
	a.emit(0xc3)
	a.label(fmt.Sprintf("stub.ok.%d", stub))
	a.emit(0x31, 0xc0, 0xc3)
}

// asndProgramV2 walks count cells. For each step it calls one entry with
// RDI = base, RSI = ordinal, RDX = cell+block and RCX = cell env, then checks
// RBX, RBP, R12..R15, RSP and DF and stores RAX and RDX.
func asndProgramV2(t *testing.T, count int) ([]byte, map[string]int) {
	t.Helper()
	code, err := execkernel.BuildActorStateNativeCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateActorStateNativeCodeV2(code); err != nil {
		t.Fatal(err)
	}
	a := &acndAsmV1{}
	a.movabs(11, acndControlV1)
	a.store(11, 0, 4)
	a.movabs(3, acndMagicV1(3))
	a.movabs(5, acndMagicV1(5))
	a.movabs(12, acndArenaV1)
	a.movabs(13, uint64(count))
	a.label("case")
	a.load(15, 12, asndStepsV2)
	a.rr(0x89, 14, 12)
	a.ri(0, 14, asndStepsV2+8)
	a.rr(0x85, 15, 15)
	a.jcc(0x4, "case.next")
	a.label("step")
	a.movabs(11, acndControlV1)
	for index, reg := range []int{12, 13, 14, 15} {
		a.store(11, int32(8+8*index), reg)
	}
	a.load(7, 12, asndBaseV2)
	a.load(6, 12, asndOrdinalV2)
	a.load(2, 14, 8)
	a.rr(0x01, 2, 12)
	a.rr(0x89, 1, 12)
	a.ri(0, 1, asndEnvV2)
	a.load(0, 14, 0)
	for entry := 0; entry < 4; entry++ {
		a.ri(7, 0, int32(entry))
		a.jcc(0x4, fmt.Sprintf("call.%d", entry))
	}
	a.jmp("fail")
	for entry := 0; entry < 4; entry++ {
		a.label(fmt.Sprintf("call.%d", entry))
		a.callEntry(entry)
		a.jmp("after")
	}
	a.label("after")
	a.movabs(11, acndControlV1)
	for index, reg := range []int{12, 13, 14, 15} {
		a.cmpRM(reg, 11, int32(8+8*index))
		a.jcc(0x5, "fail")
	}
	a.cmpRM(4, 11, 0)
	a.jcc(0x5, "fail")
	for _, reg := range []int{3, 5} {
		a.movabs(11, acndMagicV1(reg))
		a.rr(0x39, reg, 11)
		a.jcc(0x5, "fail")
	}
	a.store(14, asndResultsV2-asndStepsV2-8, 0)
	a.store(14, asndResultsV2-asndStepsV2, 2)
	a.emit(0x9c, 0x58, 0x25, 0, 4, 0, 0) // pushfq; pop rax; and eax, DF
	a.jcc(0x5, "fail")
	a.ri(0, 14, 16)
	a.ri(5, 15, 1)
	a.jcc(0x5, "step")
	a.label("case.next")
	a.ri(0, 12, asndCellV2)
	a.ri(5, 13, 1)
	a.jcc(0x5, "case")
	acndDumpV1(a, []acndRegionV1{{base: acndArenaV1, size: count * asndCellV2}}, "fail")
	a.exit(0)
	a.label("fail")
	a.exit(99)
	for stub := 0; stub < execkernel.ActorStateNativeStubCountV2; stub++ {
		asndStubV2(a, stub)
	}
	raw := a.link(t, code.Code, []uint32{
		code.PublishOffset, code.BorrowOffset, code.InoutOffset, code.DropOffset,
	})
	return raw, a.labels
}

func asndRunV2(t *testing.T, name string, cases []asndCaseV2) []asndResultV2 {
	t.Helper()
	program, labels := asndProgramV2(t, len(cases))
	arena := make([]byte, len(cases)*asndCellV2)
	for index, test := range cases {
		cell := arena[index*asndCellV2:][:asndCellV2]
		address := acndArenaV1 + uint64(index*asndCellV2)
		at := asndRecordOffsetV2(test.ordinal)
		if len(test.record) != acndRecordV1 || len(test.steps) > asndStepMaxV2 {
			t.Fatalf("%s: malformed case", test.name)
		}
		copy(cell[at:], test.record)
		acndPutV1(cell, asndBaseV2, address+uint64(at)-uint64(test.ordinal)*acndRecordV1)
		acndPutV1(cell, asndOrdinalV2, uint64(test.ordinal))
		acndPutV1(cell, asndStepsV2, uint64(len(test.steps)))
		for step, entry := range test.steps {
			block := []int{asndPublishV2, asndBorrowV2, asndInoutV2, asndDropV2}[entry]
			acndPutV1(cell, asndStepsV2+8+16*step, uint64(entry))
			acndPutV1(cell, asndStepsV2+16+16*step, uint64(block))
		}
		publish := cell[asndPublishV2:]
		acndPutV1(publish, execkernel.ActorStateNativePublishGenerationV2, test.generation)
		acndPutV1(publish, execkernel.ActorStateNativePublishDomainV2, test.domain)
		acndPutV1(publish, execkernel.ActorStateNativePublishAuthorityV2, test.authority)
		acndPutV1(publish, execkernel.ActorStateNativePublishFaultV2, test.fault)
		acndPutV1(publish, execkernel.ActorStateNativePublishInitialV2, address+asndInitialV2)
		copy(cell[asndInitialV2:asndInoutSrcV2], test.initial)
		copy(cell[asndInoutSrcV2:asndDestV2], test.inoutValue)
		copy(cell[asndAllocV2:], test.alloc[:])
		for _, block := range []int{asndBorrowV2, asndInoutV2, asndDropV2} {
			asndPutHandleV2(cell, block, test.handle)
		}
		acndPutV1(cell, asndBorrowV2+execkernel.ActorStateNativeBorrowDestinationV2,
			address+asndDestV2)
		acndPutV1(cell, asndInoutV2+execkernel.ActorStateNativeInoutOffsetV2, test.inoutOffset)
		acndPutV1(cell, asndInoutV2+execkernel.ActorStateNativeInoutSourceV2,
			address+asndInoutSrcV2)
		acndPutV1(cell, asndInoutV2+execkernel.ActorStateNativeInoutLengthV2,
			uint64(len(test.inoutValue)))
		acndPutV1(cell, asndDropV2+execkernel.ActorStateNativeDropReasonV2, test.reason)
		acndPutV1(cell, asndDropV2+execkernel.ActorStateNativeDropFaultV2, test.dropFault)
		acndPutV1(cell, asndInjectV2, uint64(test.inject))
		acndPutV1(cell, asndStatusV2, test.status)
		env := cell[asndEnvV2:]
		descriptor := test.descriptor
		copy(env[execkernel.ActorStateNativeEnvRuntimeDigestV2:], descriptor.Digest[:])
		copy(env[execkernel.ActorStateNativeEnvStateDigestV2:],
			descriptor.StateDescriptorDigest[:])
		acndPutV1(env, execkernel.ActorStateNativeEnvStateBytesV2, descriptor.StateBytes)
		acndPutV1(env, execkernel.ActorStateNativeEnvAlignmentV2, descriptor.Alignment)
		acndPutV1(env, execkernel.ActorStateNativeEnvDropCountV2,
			uint64(len(descriptor.DropFields)))
		acndPutV1(env, execkernel.ActorStateNativeEnvDropFieldsV2, address+asndFieldsV2)
		for field, drop := range descriptor.DropFields {
			acndPutV1(cell, asndFieldsV2+16*field, drop.OffsetBytes)
			acndPutV1(cell, asndFieldsV2+16*field+8, drop.Bytes)
		}
		for stub := 0; stub < execkernel.ActorStateNativeStubCountV2; stub++ {
			acndPutV1(env, execkernel.ActorStateNativeEnvStubsV2+8*stub,
				acndCodeV1+uint64(labels[fmt.Sprintf("stub.%d", stub)]))
		}
	}
	elf := acndELFV1(program, []acndRegionV1{
		{base: acndControlV1, size: 4096, data: make([]byte, 4096)},
		{base: acndArenaV1, size: len(arena), data: arena},
	})
	out := acndExecV1(t, name, elf, 60*time.Second)
	if len(out) != len(arena) {
		t.Fatalf("%s: native dump is %d bytes, want %d", name, len(out), len(arena))
	}
	results := make([]asndResultV2, len(cases))
	for index, test := range cases {
		cell := out[index*asndCellV2:][:asndCellV2]
		at := asndRecordOffsetV2(test.ordinal)
		result := asndResultV2{
			cell:   acndArenaV1 + uint64(index*asndCellV2),
			record: cell[at : at+acndRecordV1],
			raw:    cell,
		}
		for call := 0; call < int(acndGetV1(cell, asndLogV2)); call++ {
			entry := asndLogV2 + 8 + 64*call
			got := asndCallV2{stub: int(acndGetV1(cell, entry))}
			for arg := range got.args {
				got.args[arg] = acndGetV1(cell, entry+8+8*arg)
			}
			result.calls = append(result.calls, got)
		}
		for step := range test.steps {
			result.routes = append(result.routes, [2]uint64{
				acndGetV1(cell, asndResultsV2+16*step), acndGetV1(cell, asndResultsV2+16*step+8),
			})
		}
		results[index] = result
	}
	return results
}

func asndAssertCallsV2(t *testing.T, name string, got, want []asndCallV2) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: stub log %v, want %v", name, got, want)
	}
	for index := range want {
		if got[index].stub != want[index].stub {
			t.Fatalf("%s: stub log %v, want %v", name, got, want)
		}
		for arg := 0; arg < asndArgcV2[want[index].stub]; arg++ {
			if got[index].args[arg] != want[index].args[arg] {
				t.Fatalf("%s: call %d = %v, want %v", name, index, got[index], want[index])
			}
		}
	}
}

func asndAllocationV2(record []byte) (allocation [40]byte) {
	copy(allocation[:], record[ActorTaskOwnedRegionOffsetV1+8+actorStateAllocationOffsetV2:])
	return allocation
}

type asndFixtureV2 struct {
	owner      *ActorRuntimeOwnerV1
	foundation ActorTaskSlotFoundationV1
	descriptor ActorStateRuntimeDescriptorV2
	initial    []byte
}

// asndFoundationV2 opens an owner and reserves extra Actor foundations
// before the one it returns, so the record lands at a nonzero ordinal.
func asndFoundationV2(t *testing.T, extra int) asndFixtureV2 {
	t.Helper()
	return asndReserveV2(t, openActorRuntimeOwnerForTestV1(t), extra)
}

// asndOwnerFoundationV2 opens an owner, optionally fills the dynamic ledger
// to its cap, and reserves one Actor foundation.
func asndOwnerFoundationV2(t *testing.T, ledger bool) asndFixtureV2 {
	t.Helper()
	owner := openActorRuntimeOwnerForTestV1(t)
	if ledger {
		if err := owner.ledger.ReserveDynamicV1(
			StateTaskDynamicTaskPayloadV1, StateTaskDynamicCapBytesV1,
		); err != nil {
			t.Fatal(err)
		}
	}
	return asndReserveV2(t, owner, 0)
}

func asndReserveV2(t *testing.T, owner *ActorRuntimeOwnerV1, extra int) asndFixtureV2 {
	t.Helper()
	for index := 0; index < extra; index++ {
		if _, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1); err != nil {
			t.Fatal(err)
		}
	}
	foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
	if err != nil {
		t.Fatal(err)
	}
	return asndFixtureV2{
		owner:      owner,
		foundation: foundation,
		descriptor: actorStateRuntimeDescriptorForTestV2(t),
		initial:    []byte{1, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0},
	}
}

func (fixture asndFixtureV2) nativeCase(name string, record []byte) asndCaseV2 {
	return asndCaseV2{
		name:       name,
		record:     acndCloneV1(record),
		ordinal:    fixture.foundation.Ordinal,
		descriptor: fixture.descriptor,
		generation: fixture.foundation.Generation,
		domain:     fixture.foundation.Binding.DomainHandle,
		authority:  fixture.foundation.Binding.AllocatorAuthority,
		initial:    fixture.initial,
	}
}

func (fixture asndFixtureV2) publishCalls(cell uint64, allocation [40]byte) []asndCallV2 {
	foundation := fixture.foundation
	root, token := acndGetV1(allocation[:], 0), acndGetV1(allocation[:], 8)
	return []asndCallV2{
		{asndDCV2, [6]uint64{uint64(foundation.Ordinal), foundation.Generation,
			foundation.Binding.DomainHandle, foundation.Binding.AllocatorAuthority}},
		{asndChV2, [6]uint64{fixture.descriptor.StateBytes}},
		{asndAlV2, [6]uint64{fixture.descriptor.StateBytes, fixture.descriptor.Alignment,
			foundation.Binding.DomainHandle, foundation.Binding.AllocatorAuthority,
			cell + asndPublishV2 + execkernel.ActorStateNativePublishAllocationV2}},
		{asndWrV2, [6]uint64{root, token, 0, cell + asndInitialV2,
			fixture.descriptor.StateBytes}},
	}
}

func (fixture asndFixtureV2) dropCalls(allocation [40]byte, requested uint64) []asndCallV2 {
	root, token := acndGetV1(allocation[:], 0), acndGetV1(allocation[:], 8)
	domain, authority := acndGetV1(allocation[:], 24), acndGetV1(allocation[:], 32)
	calls := []asndCallV2{{asndDBV2, [6]uint64{root, token, domain, authority}}}
	for index := len(fixture.descriptor.DropFields) - 1; index >= 0; index-- {
		field := fixture.descriptor.DropFields[index]
		calls = append(calls, asndCallV2{asndZRV2,
			[6]uint64{root, token, domain, authority, field.OffsetBytes, field.Bytes}})
	}
	return append(calls,
		asndCallV2{asndZAV2, [6]uint64{root, token, domain, authority, requested}},
		asndCallV2{asndDFV2, [6]uint64{root, token, domain, authority}},
	)
}

func (fixture asndFixtureV2) closeCalls() []asndCallV2 {
	foundation := fixture.foundation
	ordinal, generation := uint64(foundation.Ordinal), foundation.Generation
	return []asndCallV2{
		{asndClV2, [6]uint64{ordinal, generation, foundation.Binding.DomainHandle,
			foundation.Binding.AllocatorAuthority}},
		{asndTkV2, [6]uint64{ordinal, generation}},
		{asndSRV2, [6]uint64{ordinal, generation}},
	}
}

func asndAssertLedgerZeroV2(t *testing.T, name string, fixture asndFixtureV2) {
	t.Helper()
	if snapshot := fixture.owner.StateTaskLedgerSnapshotV2(); snapshot.ActorStateBytes != 0 {
		t.Fatalf("%s: model ledger %#v", name, snapshot)
	}
	domain, ok := fixture.owner.allocator.DomainSnapshotV2(fixture.foundation.Binding)
	if ok && (domain.LiveBlocks != 0 || domain.LiveLogicalBytes != 0 ||
		domain.RemotePending != 0) {
		t.Fatalf("%s: model domain %#v", name, domain)
	}
}

func TestActorStateNativeV2PublishMatchesGoModel(t *testing.T) {
	var cases []asndCaseV2
	var fixtures []asndFixtureV2
	var posts [][]byte
	var handles []ActorStateHandleV2
	for _, extra := range []int{0, 1, 5, 37} {
		fixture := asndFoundationV2(t, extra)
		owner, foundation := fixture.owner, fixture.foundation
		pre := acndCloneV1(asndRecordBytesV2(t, owner, foundation.Ordinal))
		handle, err := owner.InitializeActorStateV2(foundation, fixture.descriptor,
			fixture.initial, ActorStateInitFaultNoneV2)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := owner.InitializeActorStateV2(foundation, fixture.descriptor,
			fixture.initial, ActorStateInitFaultNoneV2); err == nil {
			t.Fatal("model accepted a second Actor state root")
		}
		borrowed, err := owner.BorrowActorStateV2(handle)
		if err != nil || !slices.Equal(borrowed, fixture.initial) {
			t.Fatalf("model borrow = %v, %v", borrowed, err)
		}
		if err := owner.InoutActorStateV2(handle, 8, []byte{9}); err != nil {
			t.Fatal(err)
		}
		post := acndCloneV1(asndRecordBytesV2(t, owner, foundation.Ordinal))
		test := fixture.nativeCase(fmt.Sprintf("ordinal %d", foundation.Ordinal), pre)
		test.alloc = asndAllocationV2(post)
		test.handle = handle
		test.inoutOffset, test.inoutValue = 8, []byte{9}
		test.steps = []int{asndPublishStepV2, asndPublishStepV2, asndBorrowStepV2,
			asndInoutStepV2}
		cases = append(cases, test)
		fixtures = append(fixtures, fixture)
		posts = append(posts, post)
		handles = append(handles, handle)

		// A Task-zero foundation and a substituted owner pair both refuse.
		task, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindTaskV1)
		if err != nil {
			t.Fatal(err)
		}
		other, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
		if err != nil {
			t.Fatal(err)
		}
		substitutedBinding := other.Binding
		substitutedBinding.AllocatorAuthority ^= uint64(1) << 32
		for _, refusal := range []struct {
			name       string
			foundation ActorTaskSlotFoundationV1
			call       ActorTaskSlotFoundationV1
		}{
			{"task zero", task, ActorTaskSlotFoundationV1{Ordinal: task.Ordinal,
				Generation: task.Generation, Kind: ActorSlotKindActorV1, Binding: task.Binding}},
			{"substituted authority", other, ActorTaskSlotFoundationV1{Ordinal: other.Ordinal,
				Generation: other.Generation, Kind: other.Kind, Binding: substitutedBinding}},
		} {
			refusalPre := acndCloneV1(asndRecordBytesV2(t, owner, refusal.foundation.Ordinal))
			if _, err := owner.InitializeActorStateV2(refusal.call, fixture.descriptor,
				fixture.initial, ActorStateInitFaultNoneV2); err == nil {
				t.Fatalf("model accepted %s", refusal.name)
			}
			refusalFixture := fixture
			refusalFixture.foundation = refusal.call
			native := refusalFixture.nativeCase(refusal.name, refusalPre)
			native.steps = []int{asndPublishStepV2}
			cases = append(cases, native)
			fixtures = append(fixtures, refusalFixture)
			posts = append(posts,
				acndCloneV1(asndRecordBytesV2(t, owner, refusal.foundation.Ordinal)))
			handles = append(handles, ActorStateHandleV2{})
		}
	}
	results := asndRunV2(t, "actor-state-publish", cases)
	for index, result := range results {
		test, fixture := cases[index], fixtures[index]
		if !bytes.Equal(result.record, posts[index]) {
			t.Fatalf("%s: native record differs from the Go model", test.name)
		}
		if handles[index] == (ActorStateHandleV2{}) {
			if result.routes[0] != [2]uint64{asndRefusedV2, 0} || len(result.calls) != 0 {
				t.Fatalf("%s: routes %x calls %v", test.name, result.routes, result.calls)
			}
			continue
		}
		root := handles[index].StateRoot
		want := [][2]uint64{
			{asndDoneV2, root}, {asndRefusedV2, 0}, {asndDoneV2, root}, {asndDoneV2, root},
		}
		if !slices.Equal(result.routes, want) {
			t.Fatalf("%s: routes %x, want %x", test.name, result.routes, want)
		}
		calls := append(fixture.publishCalls(result.cell, test.alloc),
			asndCallV2{asndRdV2, [6]uint64{root, handles[index].AllocationToken, 0,
				result.cell + asndDestV2, fixture.descriptor.StateBytes}},
			asndCallV2{asndWrV2, [6]uint64{root, handles[index].AllocationToken, 8,
				result.cell + asndInoutSrcV2, 1}},
		)
		asndAssertCallsV2(t, test.name, result.calls, calls)
		handle := make([]byte, execkernel.ActorStateNativeHandleSizeV2)
		asndPutHandleV2(handle, 0, handles[index])
		got := result.raw[asndPublishV2+execkernel.ActorStateNativePublishHandleV2:][:len(handle)]
		if !bytes.Equal(got, handle) {
			t.Fatalf("%s: native handle %x, model %x", test.name, got, handle)
		}
		out := result.raw[asndPublishV2+execkernel.ActorStateNativePublishAllocationV2:][:40]
		if !bytes.Equal(out, test.alloc[:]) {
			t.Fatalf("%s: native allocation out differs", test.name)
		}
	}
	t.Logf("Actor state publish differential: %d cases, %d executables",
		len(cases), acndExecutablesV1)
}

func TestActorStateNativeV2InjectedFaultsRollBack(t *testing.T) {
	happy := asndFoundationV2(t, 0)
	if _, err := happy.owner.InitializeActorStateV2(happy.foundation, happy.descriptor,
		happy.initial, ActorStateInitFaultNoneV2); err != nil {
		t.Fatal(err)
	}
	allocation := asndAllocationV2(asndRecordBytesV2(t, happy.owner, happy.foundation.Ordinal))
	tests := []struct {
		name   string
		fault  ActorStateInitFaultV2
		ledger bool
	}{
		{"before allocation", ActorStateInitFaultBeforeAllocationV2, false},
		{"after allocation", ActorStateInitFaultAfterAllocationV2, false},
		{"after initialization", ActorStateInitFaultAfterInitializationV2, false},
		{"allocation capacity", ActorStateInitFaultAllocationCapacityV2, false},
		{"ledger capacity", ActorStateInitFaultNoneV2, true},
	}
	var cases []asndCaseV2
	var fixtures []asndFixtureV2
	var posts [][]byte
	for _, test := range tests {
		// The ledger case reserves the cap before the foundation, as the model
		// test does, so the Actor state charge alone fails.
		fixture := asndOwnerFoundationV2(t, test.ledger)
		owner, foundation := fixture.owner, fixture.foundation
		pre := acndCloneV1(asndRecordBytesV2(t, owner, foundation.Ordinal))
		if _, err := owner.InitializeActorStateV2(foundation, fixture.descriptor,
			fixture.initial, test.fault); err == nil {
			t.Fatalf("%s: model construction did not fail", test.name)
		}
		var dynamic uint64
		if test.ledger {
			dynamic = StateTaskDynamicCapBytesV1
		}
		assertActorStateConstructionRolledBackV2(t, owner, foundation, dynamic, dynamic)
		if test.ledger {
			if err := owner.ledger.ReleaseDynamicV1(
				StateTaskDynamicTaskPayloadV1, StateTaskDynamicCapBytesV1,
			); err != nil {
				t.Fatal(err)
			}
		}
		native := fixture.nativeCase(test.name, pre)
		native.fault = uint64(test.fault)
		if test.ledger {
			native.inject, native.status = asndChV2+1, 1
		}
		native.alloc = allocation
		native.steps = []int{asndPublishStepV2}
		cases = append(cases, native)
		fixtures = append(fixtures, fixture)
		posts = append(posts, acndCloneV1(asndRecordBytesV2(t, owner, foundation.Ordinal)))
	}
	results := asndRunV2(t, "actor-state-rollback", cases)
	for index, result := range results {
		test, fixture := tests[index], fixtures[index]
		if !bytes.Equal(result.record, posts[index]) {
			t.Fatalf("%s: native rollback record differs from the Go model", test.name)
		}
		cause := uint64(test.fault)
		if test.ledger {
			cause = 0x10 | asndChV2
		}
		if result.routes[0] != [2]uint64{asndRolledBackV2, cause} {
			t.Fatalf("%s: route %x", test.name, result.routes[0])
		}
		publish := fixture.publishCalls(result.cell, allocation)
		requested := fixture.descriptor.StateBytes
		var want []asndCallV2
		switch {
		case test.fault == ActorStateInitFaultBeforeAllocationV2:
			want = publish[:1]
		case test.ledger:
			want = publish[:2]
		case test.fault == ActorStateInitFaultAllocationCapacityV2:
			want = append(publish[:2:2], asndCallV2{asndReV2, [6]uint64{requested}})
		default:
			want = publish[:3:3]
			if test.fault == ActorStateInitFaultAfterInitializationV2 {
				want = publish[:4:4]
			}
			drop := fixture.dropCalls(allocation, requested)
			want = append(want, drop[0], drop[3], drop[4],
				asndCallV2{asndReV2, [6]uint64{requested}})
		}
		want = append(want, fixture.closeCalls()...)
		asndAssertCallsV2(t, test.name, result.calls, want)
		if births, drops := asndCountV2(result.calls, asndAlV2),
			asndCountV2(result.calls, asndDFV2); births != drops {
			t.Fatalf("%s: %d allocations, %d drop_finish", test.name, births, drops)
		}
		if asndCountV2(result.calls, asndChV2) != asndCountV2(result.calls, asndReV2) &&
			!test.ledger {
			t.Fatalf("%s: charges and releases do not balance", test.name)
		}
	}
}

func asndCountV2(calls []asndCallV2, stub int) int {
	count := 0
	for _, call := range calls {
		if call.stub == stub {
			count++
		}
	}
	return count
}

// asndPreDropV2 publishes the state, binds and readies the slot and claims
// cleanup, and returns the record image before DROP.
func asndPreDropV2(t *testing.T, fixture asndFixtureV2) ActorStateHandleV2 {
	t.Helper()
	owner, foundation := fixture.owner, fixture.foundation
	handle, err := owner.InitializeActorStateV2(foundation, fixture.descriptor,
		fixture.initial, ActorStateInitFaultNoneV2)
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.BindActivationTicketV1(foundation.Ordinal,
		foundation.Binding.DomainHandle, foundation.Generation); err != nil {
		t.Fatal(err)
	}
	if err := owner.PublishActorSlotReadyV1(foundation.Ordinal, foundation.Generation,
		ActorProgramBindingV1{
			EntryID: 0x1000, RowDigest: sha256.Sum256([]byte("Worker.run")),
			Kind: ActorSlotKindActorV1, Operation: 1,
		}); err != nil {
		t.Fatal(err)
	}
	claimActorCleanupForStateTestV2(t, owner, foundation.Ordinal)
	return handle
}

func TestActorStateNativeV2DropOncePerTerminalReason(t *testing.T) {
	var cases []asndCaseV2
	var fixtures []asndFixtureV2
	var posts [][]byte
	var injected []uint64
	for reason := ActorStateTerminalNormalV2; reason <= ActorStateTerminalRestartV2; reason++ {
		for _, fault := range []ActorStateDropFaultV2{
			ActorStateDropFaultNoneV2, ActorStateDropFaultAfterFirstFieldV2,
		} {
			fixture := asndFoundationV2(t, int(reason)*2+int(fault))
			owner, foundation := fixture.owner, fixture.foundation
			handle := asndPreDropV2(t, fixture)
			pre := acndCloneV1(asndRecordBytesV2(t, owner, foundation.Ordinal))
			receipt, err := owner.DropActorStateV2(handle, reason, fault)
			var fired *ActorStateInjectedFaultErrorV2
			want := uint64(0)
			switch {
			case fault == ActorStateDropFaultNoneV2 && err == nil:
			case fault != ActorStateDropFaultNoneV2 && errors.As(err, &fired):
				want = 1
			default:
				t.Fatalf("model drop: %v", err)
			}
			if !receipt.Completed || !slices.Equal(receipt.DropOrder, []string{"second", "first"}) {
				t.Fatalf("model receipt %#v", receipt)
			}
			if _, err := owner.DropActorStateV2(handle, reason,
				ActorStateDropFaultNoneV2); err == nil {
				t.Fatal("model accepted a second drop")
			}
			if _, err := owner.BorrowActorStateV2(handle); err == nil {
				t.Fatal("model borrowed a dropped state")
			}
			name := fmt.Sprintf("reason %d fault %d", reason, fault)
			asndAssertLedgerZeroV2(t, name, fixture)
			test := fixture.nativeCase(name, pre)
			test.handle = handle
			test.reason, test.dropFault = uint64(reason), uint64(fault)
			test.alloc = asndAllocationV2(pre)
			test.steps = []int{asndDropStepV2, asndDropStepV2, asndBorrowStepV2}
			cases = append(cases, test)
			fixtures = append(fixtures, fixture)
			posts = append(posts, acndCloneV1(asndRecordBytesV2(t, owner, foundation.Ordinal)))
			injected = append(injected, want)
		}
	}
	// Refusals: DROP before cleanup and invalid reason or fault inputs.
	fixture := asndFoundationV2(t, 4)
	handle, err := fixture.owner.InitializeActorStateV2(fixture.foundation, fixture.descriptor,
		fixture.initial, ActorStateInitFaultNoneV2)
	if err != nil {
		t.Fatal(err)
	}
	published := acndCloneV1(asndRecordBytesV2(t, fixture.owner, fixture.foundation.Ordinal))
	if _, err := fixture.owner.DropActorStateV2(handle, ActorStateTerminalNormalV2,
		ActorStateDropFaultNoneV2); err == nil {
		t.Fatal("model dropped state before cleanup")
	}
	refusals := []struct {
		name          string
		reason, fault uint64
	}{{"before cleanup", 1, 0}, {"reason 0", 0, 0}, {"reason 5", 5, 0}, {"fault 2", 1, 2}}
	cleanup := asndFoundationV2(t, 6)
	cleanupHandle := asndPreDropV2(t, cleanup)
	ready := acndCloneV1(asndRecordBytesV2(t, cleanup.owner, cleanup.foundation.Ordinal))
	for _, refusal := range refusals {
		test := fixture.nativeCase(refusal.name, published)
		test.handle = handle
		current := fixture
		if refusal.name != "before cleanup" {
			test = cleanup.nativeCase(refusal.name, ready)
			test.handle = cleanupHandle
			current = cleanup
			if _, err := cleanup.owner.DropActorStateV2(cleanupHandle,
				ActorStateTerminalReasonV2(refusal.reason),
				ActorStateDropFaultV2(refusal.fault)); err == nil {
				t.Fatalf("model accepted %s", refusal.name)
			}
		}
		test.reason, test.dropFault = refusal.reason, refusal.fault
		test.steps = []int{asndDropStepV2}
		cases = append(cases, test)
		fixtures = append(fixtures, current)
		posts = append(posts, test.record)
		injected = append(injected, 2)
	}
	results := asndRunV2(t, "actor-state-drop", cases)
	for index, result := range results {
		test, fixture := cases[index], fixtures[index]
		if !bytes.Equal(result.record, posts[index]) {
			t.Fatalf("%s: native record differs from the Go model", test.name)
		}
		if injected[index] == 2 {
			if result.routes[0] != [2]uint64{asndRefusedV2, 0} || len(result.calls) != 0 {
				t.Fatalf("%s: routes %x calls %v", test.name, result.routes, result.calls)
			}
			continue
		}
		want := [][2]uint64{
			{asndDoneV2, injected[index]}, {asndRefusedV2, 0}, {asndRefusedV2, 0},
		}
		if !slices.Equal(result.routes, want) {
			t.Fatalf("%s: routes %x, want %x", test.name, result.routes, want)
		}
		requested := fixture.descriptor.StateBytes
		calls := append(fixture.dropCalls(test.alloc, requested),
			asndCallV2{asndReV2, [6]uint64{requested}})
		asndAssertCallsV2(t, test.name, result.calls, calls)
		if asndCountV2(result.calls, asndDBV2) != 1 || asndCountV2(result.calls, asndDFV2) != 1 ||
			asndCountV2(result.calls, asndReV2) != 1 {
			t.Fatalf("%s: drop is not exactly once: %v", test.name, result.calls)
		}
	}
}

func TestActorStateNativeV2HandleValidationMatchesGoModel(t *testing.T) {
	fixture := asndFoundationV2(t, 11)
	owner, foundation := fixture.owner, fixture.foundation
	handle, err := owner.InitializeActorStateV2(foundation, fixture.descriptor,
		fixture.initial, ActorStateInitFaultNoneV2)
	if err != nil {
		t.Fatal(err)
	}
	live := asndRecordBytesV2(t, owner, foundation.Ordinal)
	published := acndCloneV1(live)
	type expectation struct {
		accept bool
		calls  []asndCallV2
	}
	var cases []asndCaseV2
	var wants []expectation
	borrow := func(name string, record []byte, mutated ActorStateHandleV2) {
		_, err := owner.BorrowActorStateV2(mutated)
		test := fixture.nativeCase(name, record)
		test.handle = mutated
		test.steps = []int{asndBorrowStepV2}
		cases = append(cases, test)
		wants = append(wants, expectation{accept: err == nil})
	}
	for _, mask := range []byte{0x01, 0x80} {
		for offset := 0; offset < acndRecordV1; offset++ {
			live[offset] ^= mask
			flipped := acndCloneV1(live)
			borrow(fmt.Sprintf("byte %d ^ %#x", offset, mask), flipped, handle)
			live[offset] ^= mask
		}
	}
	if !bytes.Equal(live, published) {
		t.Fatal("model record was not restored")
	}
	mutations := map[string]func(*ActorStateHandleV2){
		"ordinal":       func(h *ActorStateHandleV2) { h.Ordinal++ },
		"generation":    func(h *ActorStateHandleV2) { h.Generation++ },
		"generation 0":  func(h *ActorStateHandleV2) { h.Generation = 0 },
		"root":          func(h *ActorStateHandleV2) { h.StateRoot += 8 },
		"root 0":        func(h *ActorStateHandleV2) { h.StateRoot = 0 },
		"token":         func(h *ActorStateHandleV2) { h.AllocationToken ^= 1 },
		"token 0":       func(h *ActorStateHandleV2) { h.AllocationToken = 0 },
		"bytes":         func(h *ActorStateHandleV2) { h.StateBytes-- },
		"move count 0":  func(h *ActorStateHandleV2) { h.MoveCount = 0 },
		"move count 2":  func(h *ActorStateHandleV2) { h.MoveCount = 2 },
		"digest first":  func(h *ActorStateHandleV2) { h.DescriptorDigest[0] ^= 1 },
		"digest last":   func(h *ActorStateHandleV2) { h.DescriptorDigest[31] ^= 0x80 },
		"digest middle": func(h *ActorStateHandleV2) { h.DescriptorDigest[17] ^= 0x10 },
	}
	for _, name := range []string{
		"ordinal", "generation", "generation 0", "root", "root 0", "token", "token 0",
		"bytes", "move count 0", "move count 2", "digest first", "digest last",
		"digest middle",
	} {
		mutated := handle
		mutations[name](&mutated)
		borrow("handle "+name, published, mutated)
	}
	for _, bound := range []struct {
		offset uint64
		length int
	}{{8, 1}, {0, 16}, {17, 0}, {8, 9}, {16, 1}} {
		value := make([]byte, bound.length)
		for index := range value {
			value[index] = byte(0x40 + index)
		}
		err := owner.InoutActorStateV2(handle, bound.offset, value)
		test := fixture.nativeCase(fmt.Sprintf("inout %d+%d", bound.offset, bound.length),
			published)
		test.handle = handle
		test.inoutOffset, test.inoutValue = bound.offset, value
		test.steps = []int{asndInoutStepV2}
		cases = append(cases, test)
		want := expectation{accept: err == nil}
		if err == nil {
			want.calls = []asndCallV2{{asndWrV2, [6]uint64{handle.StateRoot,
				handle.AllocationToken, bound.offset, 0, uint64(bound.length)}}}
		}
		wants = append(wants, want)
	}
	results := asndRunV2(t, "actor-state-handle", cases)
	accepted, refused := 0, 0
	for index, result := range results {
		test, want := cases[index], wants[index]
		if !bytes.Equal(result.record, test.record) {
			t.Fatalf("%s: BORROW or INOUT changed the record", test.name)
		}
		if (result.routes[0][0] == asndDoneV2) != want.accept {
			t.Fatalf("%s: native route %x, model accept %v",
				test.name, result.routes[0], want.accept)
		}
		if !want.accept {
			refused++
			if result.routes[0] != [2]uint64{asndRefusedV2, 0} || len(result.calls) != 0 {
				t.Fatalf("%s: refusal route %x calls %v", test.name, result.routes[0],
					result.calls)
			}
			continue
		}
		accepted++
		if result.routes[0][1] != handle.StateRoot {
			t.Fatalf("%s: route value %#x", test.name, result.routes[0][1])
		}
		calls := want.calls
		if test.steps[0] == asndBorrowStepV2 {
			calls = []asndCallV2{{asndRdV2, [6]uint64{handle.StateRoot, handle.AllocationToken,
				0, result.cell + asndDestV2, fixture.descriptor.StateBytes}}}
		} else {
			calls[0].args[3] = result.cell + asndInoutSrcV2
		}
		asndAssertCallsV2(t, test.name, result.calls, calls)
	}
	t.Logf("Actor state handle differential: %d cases, %d accepted, %d refused",
		len(cases), accepted, refused)
}

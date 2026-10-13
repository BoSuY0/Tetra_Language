//go:build linux && amd64

package memrt

import (
	"encoding/binary"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const childDomainRDataSymbolV2 = "test_child_domain_rdata_v2"
const childDomainFatalSymbolV2 = "test_child_domain_fatal_v2"

func childDomainEntrySymbolV2(entry string) string {
	return "test_child_domain_" + entry + "_v2"
}

// TestLinuxX64ActorChildDomainSpawnBindingV2 drives the P68 spawn-side child
// domain binding against the real Memory providers: the composite directory
// open, ActorSlot pair publication, the real ownership query, unpublished
// rollback and the terminal close lease through the Actor maintenance closure.
func TestLinuxX64ActorChildDomainSpawnBindingV2(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	query := actorBindingQueryFixtureV1(t, root)
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		for _, ordinal := range []uint32{0, 4095} {
			t.Run(fmt.Sprintf("kind%d_slot%d", kind, ordinal), func(t *testing.T) {
				main := actorTypedOwnerBindMainForTest(t, root, nil,
					func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
						emitChildDomainSpawnRoundTripV2(e, relocs, done, kind, ordinal)
					})
				childDomainAppendCodeV2(t, main, kind)
				path := linkMemoryRuntimeObjectsForTest(t, "child-domain-spawn",
					main, full, maintenance, query)
				runLifecycleConcurrentRoundForTest(t, path, 0)
			})
		}
	}
}

// A forged process-root pair in the ActorSlot is never closed as a child.
func TestLinuxX64ActorChildDomainRefusesProcessPairV2(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	query := actorBindingQueryFixtureV1(t, root)
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		for _, entry := range []string{"rollback", "close"} {
			t.Run(fmt.Sprintf("kind%d_%s", kind, entry), func(t *testing.T) {
				const ordinal = 127
				task := kind == actorprogram.EntryKindTaskV1
				main := actorTypedOwnerBindMainForTest(t, root, nil,
					func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
						emitActorDomainRowForTest(e, task, ordinal, false, false)
						emitChildDomainHelperCallV2(e, relocs, "open", ordinal,
							actorDomainGenerationForTest)
						emitLifecycleStatusCheckForTest(e,
							runtimeabi.MemoryRuntimeV2StatusOK, 130, done)
						if entry == "close" {
							emitActorDomainRowForTest(e, task, ordinal, true, true)
							emitChildDomainSetControlV2(e, ordinal, 13)
						}
						emitActorDomainRowAddressForTest(e, ordinal)
						emitTestMovRegImm64(e, testRegRax, runtimeabi.MemoryProcessRootDomainHandleV2)
						e.MovMem64RdiDispRax(464)
						emitTestMovRegImm64(e, testRegRax, linuxX64MemoryProcessAllocatorAuthorityHandle)
						e.MovMem64RdiDispRax(472)
						emitChildDomainHelperCallV2(e, relocs, entry, ordinal,
							actorDomainGenerationForTest)
						emitLifecycleFailureForTest(e, 131, done) // must not return
					})
				childDomainAppendCodeV2(t, main, kind)
				path := linkMemoryRuntimeObjectsForTest(t, "child-domain-process-pair",
					main, full, maintenance, query)
				runP68QueryExecutableV2(t, path, 70)
			})
		}
	}
}

func emitChildDomainSpawnRoundTripV2(
	e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int,
	kind actorprogram.EntryKindV1, ordinal uint32,
) {
	const pairA, pairB = 96, 64
	task := kind == actorprogram.EntryKindTaskV1
	other := ordinal ^ 1
	stale := runtimeabi.MemoryRuntimeV2StatusStaleHandle
	gen := actorDomainGenerationForTest
	// Two private RESERVED constructions in INITIALIZING slots.
	emitActorDomainRowForTest(e, task, ordinal, false, false)
	emitActorDomainRowForTest(e, task, other, false, false)
	// A stale generation is refused before Memory and publishes nothing.
	emitChildDomainHelperCallV2(e, relocs, "open", ordinal, gen+1)
	emitLifecycleStatusCheckForTest(e, stale, 100, done)
	emitActorDomainPairForTest(e, ordinal, true, done)
	// Spawn-side open publishes the authenticated pair into the ActorSlot.
	emitChildDomainHelperCallV2(e, relocs, "open", ordinal, gen)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 101, done)
	emitActorDomainSavePairForTest(e)
	emitActorDomainPairForTest(e, ordinal, false, done)
	emitChildDomainHelperCallV2(e, relocs, "open", other, gen)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 102, done)
	emitTestMovRspReg(e, pairB, testRegRdx)
	emitTestMovRspReg(e, pairB+8, testRegRcx)
	for _, disp := range []byte{pairA, pairA + 8, pairB, pairB + 8} {
		emitTestMovRegRsp(e, testRegRax, disp)
		emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
		e.Emit(0x48, 0x39, 0xd0)
		emitChildDomainRequireDifferentV2(e, 103, done)
	}
	emitTestMovRegRsp(e, testRegRax, pairA)
	emitTestMovRegRsp(e, testRegRdx, pairB)
	e.Emit(0x48, 0x39, 0xd0)
	emitChildDomainRequireDifferentV2(e, 104, done)
	// A second open of a bound slot is refused without changing its pair.
	emitChildDomainHelperCallV2(e, relocs, "open", ordinal, gen)
	emitLifecycleStatusCheckForTest(e, stale, 105, done)
	emitActorDomainPairForTest(e, ordinal, false, done)
	// The real query authenticates each published pair only for its own slot.
	emitChildDomainQueryV2(e, relocs, task, pairA, ordinal, ordinal)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 106, done)
	emitChildDomainQueryV2(e, relocs, task, pairB, other, other)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 107, done)
	for n, query := range []struct {
		pair          byte
		owner, slotAt uint32
	}{
		{pairA, other, other}, {pairA, ordinal, other}, {pairB, ordinal, ordinal},
		{pairB, other, ordinal},
	} {
		emitChildDomainQueryV2(e, relocs, task, query.pair, query.owner, query.slotAt)
		emitLifecycleStatusCheckForTest(e, stale, 108+uint32(n), done)
	}
	for n, mutation := range []actorQueryMutationForTest{
		{target: "argument", offset: 4, value: gen + 1},
		{target: "argument", offset: 6, value: actorBindGenerationForTest + 1},
	} {
		emitActorQueryCallForTest(e, relocs, task, ordinal, &mutation)
		emitLifecycleStatusCheckForTest(e, stale, 112+uint32(n), done)
	}
	emitActorDomainUnlockedForTest(e, done)
	// Unpublished rollback: local close, pair zero, union scrubbed to EMPTY.
	emitChildDomainHelperCallV2(e, relocs, "rollback", other, gen)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 114, done)
	emitActorDomainPairForTest(e, other, true, done)
	emitChildDomainEmptyCheckV2(e, other, 115, done)
	emitChildDomainQueryV2(e, relocs, task, pairB, other, other)
	emitLifecycleStatusCheckForTest(e, stale, 116, done)
	emitChildDomainHelperCallV2(e, relocs, "rollback", other, gen)
	emitLifecycleStatusCheckForTest(e, stale, 117, done)
	// Terminal close with an outstanding allocation in the child domain.
	emitWorkerAttachForTest(e, relocs, 7310, 0, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 118, done)
	emitTestMovRspReg(e, 80, testRegRdx)
	emitActorDomainAllocateForTest(e, relocs, 33)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 119, done)
	for n := int32(0); n < 2; n++ {
		e.MovRaxFromRspDisp(n * 8)
		e.MovMem64RspDispRax(48 + n*8) // live pointer and token, outside out40
	}
	emitActorDomainRowForTest(e, task, ordinal, true, true)
	emitChildDomainSetControlV2(e, ordinal, 13)
	emitChildDomainHelperCallV2(e, relocs, "close", ordinal, gen+1)
	emitLifecycleStatusCheckForTest(e, stale, 120, done)
	emitChildDomainControlCheckV2(e, ordinal, uint64(3)<<8|13, 121, done)
	emitChildDomainHelperCallV2(e, relocs, "close", ordinal, gen)
	emitLifecycleStatusCheckForTest(e,
		runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty, 122, done)
	emitActorDomainPairForTest(e, ordinal, false, done)
	emitChildDomainControlCheckV2(e, ordinal, uint64(3)<<8|13, 123, done)
	emitActorDomainUnlockedForTest(e, done)
	// A held operation pin is a retryable BUSY that restores REQUESTED.
	emitActorDomainSlotAddressForTest(e)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	emitChildDomainHelperCallV2(e, relocs, "close", ordinal, gen)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusBusy, 124, done)
	emitActorDomainPairForTest(e, ordinal, false, done)
	emitChildDomainControlCheckV2(e, ordinal, uint64(3)<<8|13, 125, done)
	emitActorDomainSlotAddressForTest(e)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	for _, symbol := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		emitTestMovRegRsp(e, testRegRdi, 48)
		emitTestMovRegRsp(e, testRegRsi, 56)
		emitTestMovRegRsp(e, testRegRdx, pairA)
		emitTestMovRegRsp(e, testRegRcx, pairA+8)
		emitRuntimeCallForTest(e, relocs, symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 126, done)
	}
	emitChildDomainHelperCallV2(e, relocs, "close", ordinal, gen)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 127, done)
	emitActorDomainPairForTest(e, ordinal, true, done)
	emitChildDomainEmptyCheckV2(e, ordinal, 128, done)
	emitActorDomainUnlockedForTest(e, done)
	emitChildDomainQueryV2(e, relocs, task, pairA, ordinal, ordinal)
	emitLifecycleStatusCheckForTest(e, stale, 129, done)
	emitChildDomainHelperCallV2(e, relocs, "close", ordinal, gen)
	emitLifecycleStatusCheckForTest(e, stale, 130, done)
	emitTestMovRegRsp(e, testRegRdi, 80)
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 131, done)
}

func emitChildDomainHelperCallV2(
	e *x64.Emitter, relocs *[]tobj.Reloc, entry string, ordinal uint32, generation uint64,
) {
	emitTestMovRegReg(e, testRegRdi, testRegR13)
	emitTestMovRegImm64(e, testRegRsi, uint64(ordinal)+1)
	emitTestMovRegImm64(e, testRegRdx, generation)
	emitTestMovRegImm64(e, testRegRcx, actorBindGenerationForTest)
	emitRuntimeCallForTest(e, relocs, childDomainEntrySymbolV2(entry))
}

// emitChildDomainQueryV2 calls the real query with the pair saved at
// [rsp+pair], the owner handle of owner and the ActorSlot row of slotAt.
func emitChildDomainQueryV2(
	e *x64.Emitter, relocs *[]tobj.Reloc, task bool, pair byte, owner, slotAt uint32,
) {
	emitActorDomainRowAddressForTest(e, slotAt)
	emitTestMovRegReg(e, testRegR9, testRegRdi)
	emitTestMovRegRsp(e, testRegRdi, pair)
	emitTestMovRegRsp(e, testRegRsi, pair+8)
	kind := runtimeabi.MemoryDomainOwnerActorV2
	if task {
		kind = runtimeabi.MemoryDomainOwnerTaskV2
	}
	e.MovEdxImm32(uint32(kind))
	emitTestMovRegImm64(e, testRegRcx, uint64(owner)+1)
	emitTestMovRegImm64(e, testRegR8, actorDomainGenerationForTest)
	e.MovRaxImm64(actorBindGenerationForTest)
	e.MovMem64RspDispRax(0)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeActorBindingQuerySymbolV1)
}

func emitChildDomainSetControlV2(e *x64.Emitter, ordinal uint32, state uint64) {
	emitActorDomainRowAddressForTest(e, ordinal)
	e.MovRaxImm64(uint64(3)<<8 | state)
	e.MovMem64RdiDispRax(640)
}

func emitChildDomainControlCheckV2(
	e *x64.Emitter, ordinal uint32, want uint64, code uint32, done *[]int,
) {
	emitActorDomainRowAddressForTest(e, ordinal)
	e.MovRaxFromRdiDisp(640)
	emitDomainMovRdxImm64(e, want)
	e.Emit(0x48, 0x39, 0xd0)
	emitChildRequireEqualForTest(e, code, done)
}

// emitChildDomainEmptyCheckV2 requires EMPTY at the unchanged epoch and every
// union byte 8..255 zero.
func emitChildDomainEmptyCheckV2(e *x64.Emitter, ordinal uint32, code uint32, done *[]int) {
	emitChildDomainControlCheckV2(e, ordinal, uint64(3)<<8, code, done)
	emitActorDomainRowAddressForTest(e, ordinal)
	for offset := int32(648); offset < 896; offset += 8 {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		emitChildRequireEqualForTest(e, code, done)
	}
}

func emitChildDomainRequireDifferentV2(e *x64.Emitter, code uint32, done *[]int) {
	different := e.JnzRel32()
	emitLifecycleFailureForTest(e, code, done)
	patchMemoryRuntimeJump(e, different, len(e.Buf))
}

// childDomainAppendCodeV2 links the exact constructor output into the test
// main: one CALL each to domain_open and the query, one JMP to domain_close
// and one JMP to the fixture FATAL role. Production selection stays denied.
func childDomainAppendCodeV2(t *testing.T, object *tobj.Object, kind actorprogram.EntryKindV1) {
	t.Helper()
	body, err := actorprogramrt.BuildChildDomainBindingV2(kind)
	if err != nil {
		t.Fatal(err)
	}
	if err := actorprogramrt.ValidateChildDomainBindingCodeV2(kind, body); err != nil {
		t.Fatal(err)
	}
	object.RData, object.RDataAlign = []byte(actorprogramrt.FatalMessageV2), 16
	object.Symbols = append(object.Symbols,
		tobj.Symbol{Name: childDomainRDataSymbolV2, Section: tobj.SymbolSectionRDataV1},
	)
	align := func() uint32 {
		for len(object.Code)%16 != 0 {
			object.Code = append(object.Code, 0x90)
		}
		return uint32(len(object.Code))
	}
	fatal, err := actorprogramrt.BuildFatalV2(0x100000, 0x200000)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(fatal.Code[14:18], 0)
	fatalAt := align()
	object.Symbols = append(object.Symbols, tobj.Symbol{
		Name: childDomainFatalSymbolV2, Section: tobj.SymbolSectionCodeV1, Offset: fatalAt,
		HasSignature: true,
	})
	object.Code = append(object.Code, fatal.Code...)
	object.Relocs = append(object.Relocs, tobj.Reloc{
		Kind: tobj.RelocRDataDisp32, At: fatalAt + 14, Name: childDomainRDataSymbolV2,
	})
	bodyAt := align()
	object.Code = append(object.Code, body.Code...)
	for _, entry := range []struct {
		name   string
		offset uint32
		params int
	}{
		{"open", body.OpenOffset, 4}, {"rollback", body.RollbackOffset, 3},
		{"close", body.CloseOffset, 3},
	} {
		object.Symbols = append(object.Symbols, tobj.Symbol{
			Name: childDomainEntrySymbolV2(entry.name), Section: tobj.SymbolSectionCodeV1,
			Offset: bodyAt + entry.offset, HasSignature: true,
			ParamSlots: entry.params, ReturnSlots: 1,
		})
	}
	for _, edge := range []struct {
		at     uint32
		symbol string
	}{
		{body.DomainOpenRel32, runtimeabi.MemoryRuntimeDomainOpenV2Symbol},
		{body.QueryRel32, runtimeabi.MemoryRuntimeActorBindingQuerySymbolV1},
		{body.DomainCloseRel32, runtimeabi.MemoryRuntimeDomainCloseV2Symbol},
		{body.FatalRel32, childDomainFatalSymbolV2},
	} {
		object.Relocs = append(object.Relocs, tobj.Reloc{
			Kind: tobj.RelocCallRel32, At: bodyAt + edge.at, Name: edge.symbol,
		})
	}
}

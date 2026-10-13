//go:build linux && amd64

package memrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// The unchanged full provider remains the only authenticated Memory source.
// This separate object rewrites only its own root and lifecycle references to
// test-instrumented Data. Main loads the full provider's real root, then
// injects the root, ACTIVE phase and main TID. This is not caller authority.
const (
	actorChildFixtureRootSlotV1    = "actor_child_fixture_root_slot_v1"
	actorChildFixturePhaseV1       = "actor_child_fixture_phase_v1"
	actorChildFixtureOutV1         = "actor_child_fixture_out_v1"
	actorChildFixtureDigestV1      = "actor_child_fixture_digest_v1"
	actorChildFixtureReceiptV1     = "actor_child_fixture_receipt_v1"
	actorChildFixtureReceiptHashV1 = "actor_child_fixture_receipt_hash_v1"
	actorChildFixtureMmapFailureV1 = "actor_child_fixture_mmap_failure_v1"
	actorChildFixturePhaseOffsetV1 = 64
	// Keep the instrumented lifecycle BSS disjoint from the private ledger
	// and output windows. The production lifecycle region has this full size.
	actorChildFixtureLedgerOffsetV1 = actorChildFixturePhaseOffsetV1 +
		linuxX64MemoryLifecycleBSSBytes
	actorChildFixtureOutOffsetV1 = actorChildFixtureLedgerOffsetV1 +
		runtimeabi.MemoryActorChildLedgerBytesV1
	actorChildFixtureDigestOffsetV1 = actorChildFixtureOutOffsetV1 +
		runtimeabi.MemoryActorChildCountV1*runtimeabi.MemoryActorChildOutBytesV1
	actorChildFixtureReceiptOffsetV1 = actorChildFixtureDigestOffsetV1 +
		runtimeabi.MemoryActorChildCountV1*32
	actorChildFixtureReceiptHashOffsetV1 = actorChildFixtureReceiptOffsetV1 +
		runtimeabi.MemoryActorChildCountV1*runtimeabi.MemoryActorChildReceiptBytesV1
	actorChildFixtureDataBytesV1 = actorChildFixtureReceiptHashOffsetV1 +
		runtimeabi.MemoryActorChildCountV1*32
)

func actorChildInstrumentedForTest(t *testing.T, failMmap bool) *tobj.Object {
	t.Helper()
	child, err := buildLinuxX64ActorChildExternalUnverifiedV1()
	if err != nil {
		t.Fatal(err)
	}
	if failMmap {
		if len(child.Symbols) < 2 || child.Symbols[0].Offset != 0 {
			t.Fatal("private create entry is not the first closed function")
		}
		create := append([]byte(nil), child.Code[:child.Symbols[1].Offset]...)
		mmapCall := []byte{0xb8, byte(linuxSysMmap), 0, 0, 0, 0x0f, 0x05}
		if bytes.Count(create, mmapCall) != 1 {
			t.Fatal("test-only mmap oracle cannot identify the one create syscall")
		}
		callAt := bytes.Index(create, mmapCall)
		copy(create[callAt:callAt+len(mmapCall)],
			[]byte{0x48, 0xc7, 0xc0, 0xf7, 0xff, 0xff, 0xff}) // mov rax,-9; no syscall
		for len(child.Code)%16 != 0 {
			child.Code = append(child.Code, 0)
		}
		codeBase := uint32(len(child.Code))
		child.Code = append(child.Code, create...)
		child.Symbols = append(child.Symbols, tobj.Symbol{
			Name:    actorChildFixtureMmapFailureV1,
			Section: tobj.SymbolSectionCodeV1, Offset: codeBase,
			HasSignature: true, ParamSlots: 5, ReturnSlots: 1,
		})
		originalRelocs := append([]tobj.Reloc(nil), child.Relocs...)
		for _, reloc := range originalRelocs {
			if reloc.At >= child.Symbols[1].Offset {
				continue
			}
			reloc.At += codeBase
			child.Relocs = append(child.Relocs, reloc)
		}
	}
	child.Data = append(make([]byte, actorChildFixtureLedgerOffsetV1), child.Data...)
	child.Data = append(child.Data, make([]byte, actorChildFixtureDataBytesV1-len(child.Data))...)
	child.BSSBytes = 0
	child.BSSAlign = 0
	child.Symbols = append(child.Symbols,
		tobj.Symbol{Name: actorChildFixtureRootSlotV1, Section: tobj.SymbolSectionDataV1, Offset: 0},
		tobj.Symbol{Name: actorChildFixturePhaseV1, Section: tobj.SymbolSectionDataV1,
			Offset: actorChildFixturePhaseOffsetV1},
		tobj.Symbol{Name: actorChildFixtureOutV1, Section: tobj.SymbolSectionDataV1,
			Offset: actorChildFixtureOutOffsetV1},
		tobj.Symbol{Name: actorChildFixtureDigestV1, Section: tobj.SymbolSectionDataV1,
			Offset: actorChildFixtureDigestOffsetV1},
		tobj.Symbol{Name: actorChildFixtureReceiptV1, Section: tobj.SymbolSectionDataV1,
			Offset: actorChildFixtureReceiptOffsetV1},
		tobj.Symbol{Name: actorChildFixtureReceiptHashV1, Section: tobj.SymbolSectionDataV1,
			Offset: actorChildFixtureReceiptHashOffsetV1},
	)
	for index := range child.Relocs {
		reloc := &child.Relocs[index]
		switch {
		case reloc.Kind == tobj.RelocDataDisp32 &&
			reloc.Name == runtimeabi.MemoryActorChildRootSlotV1Symbol:
			reloc.Name = ""
		case reloc.Kind == tobj.RelocDataDisp32 && reloc.Name == "" && reloc.Addend == 0:
			reloc.Addend = actorChildFixtureLedgerOffsetV1
		case reloc.Kind == tobj.RelocBSSDisp32 && reloc.Name == "" && reloc.Addend == 0:
			reloc.Kind = tobj.RelocDataDisp32
			reloc.Addend = actorChildFixturePhaseOffsetV1
		case reloc.Kind == tobj.RelocCallRel32 && reloc.Name == linuxX64MemorySha256Symbol:
		default:
			t.Fatalf("unexpected child relocation in native fixture: %+v", reloc)
		}
	}
	return child
}

// This native test uses the real Memory root, Runtime typed owner, handle-3
// domain, charge fields, mmap, and raw abort munmap. Only the closed service
// placement and the Actor owner arena bootstrap are test fixtures.
func TestLinuxX64ActorChildCreateChargeAbortRealMemory(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	before, err := tobj.MarshalObject(full)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	child := actorChildInstrumentedForTest(t, false)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			// Before test instrumentation, the private service must reject a
			// call even when the real Memory Runtime domain exists.
			emitActorChildCreateCallForTest(e, relocs)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusNotInitialized, 60, done)
			emitActorChildInjectRootPhaseForTest(e, relocs)
			emitActorChildCreateCallForTest(e, relocs)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 61, done)
			e.MovRaxFromRspDisp(runtimeabi.MemoryActorChildOutBaseOffsetV1)
			e.TestRaxRax()
			present := e.JnzRel32()
			emitLifecycleFailureForTest(e, 62, done)
			patchMemoryRuntimeJump(e, present, len(e.Buf))
			emitTestMovRegRsp(e, testRegRdi, runtimeabi.MemoryActorChildOutBaseOffsetV1)
			e.MovMem32RdiDispImm32(0, 0x125a)
			e.MovEaxFromRdiDisp(0)
			e.CmpEaxImm32(0x125a)
			written := e.JzRel32()
			emitLifecycleFailureForTest(e, 63, done)
			patchMemoryRuntimeJump(e, written, len(e.Buf))
			e.MovRaxFromRspDisp(runtimeabi.MemoryActorChildOutExtentOffsetV1)
			e.CmpRaxImm32(262144)
			extent := e.JzRel32()
			emitLifecycleFailureForTest(e, 64, done)
			patchMemoryRuntimeJump(e, extent, len(e.Buf))
			emitActorChildDomainCountersForTest(e, 262144, 1, 65, done)
			emitTestMovRegRsp(e, testRegRdi, runtimeabi.MemoryActorChildOutTokenOffsetV1)
			emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildAbortV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 66, done)
			emitActorChildDomainCountersForTest(e, 0, 0, 67, done)
			emitTestMovRegRsp(e, testRegRdi, runtimeabi.MemoryActorChildOutTokenOffsetV1)
			emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildAbortV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 68, done)
			emitTestMovRegRsp(e, testRegRdi, runtimeabi.MemoryActorChildOutBaseOffsetV1)
			e.MovRsiFromRspDisp(runtimeabi.MemoryActorChildOutExtentOffsetV1)
			e.MovEdxImm32(1)
			e.MovEaxImm32(linuxSysMprotect)
			e.Syscall()
			e.TestRaxRax()
			unmapped := e.JlRel32()
			emitLifecycleFailureForTest(e, 69, done)
			patchMemoryRuntimeJump(e, unmapped, len(e.Buf))
			// The native Actor coordinator has not been selected. Supply only
			// its Runtime row ACTIVE->CLOSING transition before real Memory close.
			emitTestMovRegReg(e, testRegRdi, testRegR12)
			e.MovMem32RdiDispImm32(128, domainOwnerRowStateClosing)
			emitActorChildRuntimeCloseForTest(e, relocs)
			e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOK))
			closed := e.JzRel32()
			e.AddEaxImm32(100) // retain the real Memory close status in the exit code
			*done = append(*done, e.JmpRel32())
			patchMemoryRuntimeJump(e, closed, len(e.Buf))
		})
	after, err := tobj.MarshalObject(full)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("native child fixture changed the frozen full Memory provider")
	}
	path := linkMemoryRuntimeObjectsForTest(
		t,
		"actor-child-create-abort",
		main,
		full,
		maintenance,
		child,
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func emitActorChildCreateCallForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	emitTestMovRegReg(e, testRegRdi, testRegR14)
	emitTestMovRegReg(e, testRegRsi, testRegRbx)
	emitTestMovRegImm64(e, testRegRdx, actorBindGenerationForTest)
	e.MovEcxImm32(uint32(runtimeabi.MemoryActorChildSidecarV1))
	e.LeaR8RspDisp(0)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildCreateV1Symbol)
}

func emitActorChildRuntimeCloseForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	emitTestMovRegReg(e, testRegRdi, testRegR14)
	emitTestMovRegReg(e, testRegRsi, testRegRbx)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	e.MovEcxImm32(3)
	emitTestMovRegImm64(e, testRegR8, actorBindGenerationForTest)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
}

func emitActorChildInjectRootPhaseForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	at := e.LeaRaxRipDisp()
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: actorChildFixtureRootSlotV1})
	e.MovRdiRax()
	emitTestMovRegReg(e, testRegRax, testRegR15)
	e.MovMem64RdiDispRax(0)
	at = e.LeaRaxRipDisp()
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: actorChildFixturePhaseV1})
	e.MovRdiRax()
	e.MovRaxImm64(linuxX64MemoryLifecycleControlActive)
	e.MovMem64RdiDispRax(0)
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	e.MovMem32RdiDispEax(linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	emitTestMovRegReg(e, testRegRcx, testRegRdi)
	emitTestMovRegReg(e, testRegRdi, testRegR15)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	emitTestMovRegReg(e, testRegRdi, testRegRcx)
	e.MovMem64RdiDispRax(linuxX64MemoryLifecycleAuthorityRootGenerationOffset)
}

func emitActorChildOutAddressForTest(e *x64.Emitter, relocs *[]tobj.Reloc, kind int) {
	emitActorChildRecordAddressForTest(e, relocs, kind,
		actorChildFixtureOutV1, runtimeabi.MemoryActorChildOutBytesV1)
}

func emitActorChildRecordAddressForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, kind int, name string, bytes int,
) {
	if kind < 1 || kind > runtimeabi.MemoryActorChildCountV1 {
		panic("child fixture kind outside closed six")
	}
	at := e.LeaRaxRipDisp()
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: name})
	e.AddRaxImm32(int32((kind - 1) * bytes))
}

func emitActorChildCreateKindForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, kind int, symbol string,
) {
	emitTestMovRegReg(e, testRegRdi, testRegR14)
	emitTestMovRegReg(e, testRegRsi, testRegRbx)
	emitTestMovRegImm64(e, testRegRdx, actorBindGenerationForTest)
	e.MovEcxImm32(uint32(kind))
	emitActorChildOutAddressForTest(e, relocs, kind)
	emitTestMovRegReg(e, testRegR8, testRegRax)
	emitRuntimeCallForTest(e, relocs, symbol)
}

func emitActorChildTokenCallForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, kind int, symbol string,
) {
	emitActorChildOutAddressForTest(e, relocs, kind)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildOutTokenOffsetV1)
	e.MovRdiRax()
	emitRuntimeCallForTest(e, relocs, symbol)
}

func emitActorChildCloseAfterAbortForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int,
) {
	emitTestMovRegReg(e, testRegRdi, testRegR12)
	e.MovMem32RdiDispImm32(128, domainOwnerRowStateClosing)
	emitActorChildRuntimeCloseForTest(e, relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 90, done)
}

func actorChildZeroReceiptDataForTest(t *testing.T, child *tobj.Object) {
	t.Helper()
	var page [4096]byte
	for kind := 1; kind <= runtimeabi.MemoryActorChildCountV1; kind++ {
		descriptor, ok := runtimeabi.MemoryActorChildDescriptorForKindV1(
			runtimeabi.MemoryActorChildKindV1(kind))
		if !ok || descriptor.Extent%uint64(len(page)) != 0 {
			t.Fatal("closed child extent is not page-multiple")
		}
		hash := sha256.New()
		for pageIndex := uint64(0); pageIndex < descriptor.Extent/uint64(len(page)); pageIndex++ {
			if _, err := hash.Write(page[:]); err != nil {
				t.Fatal(err)
			}
		}
		digest := hash.Sum(nil)
		digestOffset := actorChildFixtureDigestOffsetV1 + (kind-1)*32
		copy(child.Data[digestOffset:digestOffset+32], digest)
		receiptOffset := actorChildFixtureReceiptOffsetV1 +
			(kind-1)*runtimeabi.MemoryActorChildReceiptBytesV1
		receipt := child.Data[receiptOffset : receiptOffset+runtimeabi.MemoryActorChildReceiptBytesV1]
		binary.LittleEndian.PutUint32(receipt[0:], 1)
		binary.LittleEndian.PutUint32(receipt[4:], runtimeabi.MemoryActorChildReceiptBytesV1)
		binary.LittleEndian.PutUint32(receipt[8:], descriptor.GroupRank)
		binary.LittleEndian.PutUint32(receipt[12:], descriptor.EntryKind)
		copy(receipt[48:80], descriptor.LayoutDigest[:])
		copy(receipt[80:112], digest)
	}
}

func emitActorChildPrepareForTest(e *x64.Emitter, relocs *[]tobj.Reloc, kind int) {
	emitTestMovRegReg(e, testRegRdi, testRegR15)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	emitTestMovRegReg(e, testRegRdx, testRegRax)
	emitActorChildOutAddressForTest(e, relocs, kind)
	emitTestMovRegReg(e, testRegRsi, testRegRax)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildOutTokenOffsetV1)
	e.MovRdiRax()
	emitActorChildRecordAddressForTest(e, relocs, kind,
		actorChildFixtureDigestV1, 32)
	emitTestMovRegReg(e, testRegRcx, testRegRax)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildPrepareV1Symbol)
}

func emitActorChildReleaseForTest(e *x64.Emitter, relocs *[]tobj.Reloc, kind int) {
	emitActorChildOutAddressForTest(e, relocs, kind)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildOutTokenOffsetV1)
	emitTestMovRegReg(e, testRegR9, testRegRax)
	emitActorChildRecordAddressForTest(e, relocs, kind,
		actorChildFixtureReceiptV1, runtimeabi.MemoryActorChildReceiptBytesV1)
	emitTestMovRegReg(e, testRegRsi, testRegRax)
	emitActorChildRecordAddressForTest(e, relocs, kind,
		actorChildFixtureReceiptHashV1, 32)
	emitTestMovRegReg(e, testRegRdx, testRegRax)
	emitTestMovRegReg(e, testRegRdi, testRegR9)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildReleaseChargeV1Symbol)
}

func emitActorChildStoreR8ReceiptQwordForTest(e *x64.Emitter, offset int32) {
	e.Emit(0x49, 0x89, 0x80) // mov [r8+disp32],rax
	emitDomainUint32(e, uint32(offset))
}

func emitActorChildFinalizeReceiptForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, kind int,
) {
	emitActorChildRecordAddressForTest(e, relocs, kind,
		actorChildFixtureReceiptV1, runtimeabi.MemoryActorChildReceiptBytesV1)
	emitTestMovRegReg(e, testRegR8, testRegRax)
	emitActorChildOutAddressForTest(e, relocs, kind)
	e.MovRdiRax()
	for _, field := range []struct{ out, receipt int32 }{
		{runtimeabi.MemoryActorChildOutMappingGenerationV1, 24},
		{runtimeabi.MemoryActorChildOutBaseOffsetV1, 32},
		{runtimeabi.MemoryActorChildOutExtentOffsetV1, 40},
	} {
		e.MovRaxFromRdiDisp(field.out)
		emitActorChildStoreR8ReceiptQwordForTest(e, field.receipt)
	}
	emitTestMovRegReg(e, testRegRdi, testRegR15)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	emitActorChildStoreR8ReceiptQwordForTest(e, 16)
	e.Emit(0x41, 0xc7, 0x80) // UNMAPPED2 is the final receipt field
	emitDomainUint32(e, 124)
	emitDomainUint32(e, 2)
	emitActorChildRecordAddressForTest(e, relocs, kind,
		actorChildFixtureReceiptV1, runtimeabi.MemoryActorChildReceiptBytesV1)
	e.MovRdiRax()
	e.MovEsiImm32(runtimeabi.MemoryActorChildReceiptBytesV1)
	emitActorChildRecordAddressForTest(e, relocs, kind,
		actorChildFixtureReceiptHashV1, 32)
	emitTestMovRegReg(e, testRegRdx, testRegRax)
	emitRuntimeCallForTest(e, relocs, linuxX64MemorySha256Symbol)
}

func emitActorChildRequireRawUnmapForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, kind int, done *[]int,
) {
	emitActorChildOutAddressForTest(e, relocs, kind)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildOutBaseOffsetV1)
	emitTestMovRegReg(e, testRegR9, testRegRax)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildOutExtentOffsetV1)
	emitTestMovRegReg(e, testRegRsi, testRegRax)
	emitTestMovRegReg(e, testRegRdi, testRegR9)
	e.MovEdxImm32(1)
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	unmapped := e.JlRel32()
	emitLifecycleFailureForTest(e, uint32(200+kind), done)
	patchMemoryRuntimeJump(e, unmapped, len(e.Buf))
}

// Test data is six zero-initialized anonymous VMAs. The producer-side Actor
// content proofs are separate. This checks the real private terminal syscalls
// and Memory charge ordering, with an explicit test-only phase/root premise.
func TestLinuxX64ActorChildTerminalReceiptBeforeChargeRealMemory(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	before, err := tobj.MarshalObject(full)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	child := actorChildInstrumentedForTest(t, false)
	actorChildZeroReceiptDataForTest(t, child)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			emitActorChildInjectRootPhaseForTest(e, relocs)
			var charged uint32
			for kind := 1; kind <= runtimeabi.MemoryActorChildCountV1; kind++ {
				descriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
					runtimeabi.MemoryActorChildKindV1(kind))
				emitActorChildCreateKindForTest(e, relocs, kind,
					runtimeabi.MemoryActorChildCreateV1Symbol)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(210+kind), done)
				charged += uint32(descriptor.Extent)
				emitActorChildTokenCallForTest(e, relocs, kind,
					runtimeabi.MemoryActorChildMarkInitializedV1Symbol)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(220+kind), done)
			}
			emitTestMovRegReg(e, testRegRdi, testRegR14)
			emitTestMovRegReg(e, testRegRsi, testRegRbx)
			emitTestMovRegImm64(e, testRegRdx, actorBindGenerationForTest)
			emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildrenCommitV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 230, done)
			emitWorkerAttachForTest(e, relocs, 7310, 0, 0, 1)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 231, done)
			emitTestMovRspReg(e, 80, testRegRdx)
			for kind := 1; kind <= runtimeabi.MemoryActorChildCountV1; kind++ {
				descriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
					runtimeabi.MemoryActorChildKindV1(kind))
				emitActorChildPrepareForTest(e, relocs, kind)
				e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOK))
				prepared := e.JzRel32()
				e.AddEaxImm32(100) // expose the native status during fixture diagnosis
				*done = append(*done, e.JmpRel32())
				patchMemoryRuntimeJump(e, prepared, len(e.Buf))
				if kind == 1 {
					emitActorChildReleaseForTest(e, relocs, kind)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
						238, done)
				}
				emitActorChildTokenCallForTest(e, relocs, kind,
					runtimeabi.MemoryActorChildUnmapOnceV1Symbol)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(240+kind), done)
				emitActorChildRequireRawUnmapForTest(e, relocs, kind, done)
				emitActorChildDomainCountersForTest(e, charged,
					uint32(runtimeabi.MemoryActorChildCountV1-kind+1),
					uint32(250+kind), done)
				emitActorChildFinalizeReceiptForTest(e, relocs, kind)
				emitActorChildReleaseForTest(e, relocs, kind)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(260+kind), done)
				charged -= uint32(descriptor.Extent)
				emitActorChildDomainCountersForTest(e, charged,
					uint32(runtimeabi.MemoryActorChildCountV1-kind),
					uint32(270+kind), done)
				emitActorChildReleaseForTest(e, relocs, kind)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
					uint32(280+kind), done)
			}
			emitTestMovRegRsp(e, testRegRdi, 80)
			e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
			emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 291, done)
			emitActorChildCloseAfterAbortForTest(e, relocs, done)
		})
	after, err := tobj.MarshalObject(full)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("terminal fixture changed the full Memory provider")
	}
	path := linkMemoryRuntimeObjectsForTest(t, "actor-child-terminal", main, full, maintenance, child)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

// The injected `mov rax,-9` is a test-only mmap failure oracle. All earlier
// creations, provisional charge rollbacks, abort munmaps and Memory closes
// execute native code. It does not prove kernel ENOMEM timing.
func TestLinuxX64ActorChildConstructionFailurePositions(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	before, err := tobj.MarshalObject(full)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	for failedKind := 1; failedKind <= runtimeabi.MemoryActorChildCountV1; failedKind++ {
		t.Run(fmt.Sprintf("mmap-fails-at-kind-%d", failedKind), func(t *testing.T) {
			child := actorChildInstrumentedForTest(t, true)
			main := actorTypedOwnerBindMainForTest(t, root, nil,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					emitActorChildInjectRootPhaseForTest(e, relocs)
					var charged uint32
					for kind := 1; kind < failedKind; kind++ {
						descriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
							runtimeabi.MemoryActorChildKindV1(kind))
						emitActorChildCreateKindForTest(e, relocs, kind,
							runtimeabi.MemoryActorChildCreateV1Symbol)
						emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
							uint32(100+kind), done)
						charged += uint32(descriptor.Extent)
						emitActorChildDomainCountersForTest(e, charged, uint32(kind),
							uint32(110+kind), done)
						if kind%2 == 0 {
							emitActorChildTokenCallForTest(e, relocs, kind,
								runtimeabi.MemoryActorChildMarkInitializedV1Symbol)
							emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
								uint32(120+kind), done)
						}
					}
					emitActorChildCreateKindForTest(e, relocs, failedKind,
						actorChildFixtureMmapFailureV1)
					emitTestMovRegReg(e, testRegRdx, testRegRax)
					e.Emit(0x48, 0xc1, 0xea, 0x20) // detail = high 32 bits
					e.Emit(0x48, 0x83, 0xfa, 0x09) // injected EBADF detail
					detail := e.JzRel32()
					emitLifecycleFailureForTest(e, 130, done)
					patchMemoryRuntimeJump(e, detail, len(e.Buf))
					e.Emit(0x89, 0xc0) // isolate low status code
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOSError,
						131, done)
					emitActorChildOutAddressForTest(e, relocs, failedKind)
					e.MovRdiRax()
					e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildOutBaseOffsetV1)
					e.TestRaxRax()
					zero := e.JzRel32()
					emitLifecycleFailureForTest(e, 132, done)
					patchMemoryRuntimeJump(e, zero, len(e.Buf))
					emitActorChildDomainCountersForTest(e, charged, uint32(failedKind-1),
						133, done)
					for kind := failedKind - 1; kind >= 1; kind-- {
						descriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
							runtimeabi.MemoryActorChildKindV1(kind))
						emitActorChildTokenCallForTest(e, relocs, kind,
							runtimeabi.MemoryActorChildAbortV1Symbol)
						emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
							uint32(140+kind), done)
						charged -= uint32(descriptor.Extent)
						emitActorChildDomainCountersForTest(e, charged, uint32(kind-1),
							uint32(150+kind), done)
					}
					emitActorChildCloseAfterAbortForTest(e, relocs, done)
				})
			path := linkMemoryRuntimeObjectsForTest(t,
				fmt.Sprintf("actor-child-fail-%d", failedKind), main, full, maintenance, child)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
	after, err := tobj.MarshalObject(full)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("construction failure fixtures changed the full Memory provider")
	}
}

func TestLinuxX64ActorChildCommitExposureRejectsAbort(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	child := actorChildInstrumentedForTest(t, false)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			emitActorChildInjectRootPhaseForTest(e, relocs)
			var charged uint32
			for kind := 1; kind <= runtimeabi.MemoryActorChildCountV1; kind++ {
				descriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
					runtimeabi.MemoryActorChildKindV1(kind))
				emitActorChildCreateKindForTest(e, relocs, kind,
					runtimeabi.MemoryActorChildCreateV1Symbol)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(160+kind), done)
				charged += uint32(descriptor.Extent)
				emitActorChildDomainCountersForTest(e, charged, uint32(kind),
					uint32(170+kind), done)
				emitActorChildTokenCallForTest(e, relocs, kind,
					runtimeabi.MemoryActorChildMarkInitializedV1Symbol)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(180+kind), done)
			}
			emitTestMovRegReg(e, testRegRdi, testRegR14)
			emitTestMovRegReg(e, testRegRsi, testRegRbx)
			emitTestMovRegImm64(e, testRegRdx, actorBindGenerationForTest)
			emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildrenCommitV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 190, done)
			emitActorChildTokenCallForTest(e, relocs, 1,
				runtimeabi.MemoryActorChildAbortV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
				191, done)
			emitActorChildDomainCountersForTest(e, charged,
				runtimeabi.MemoryActorChildCountV1, 192, done)
		})
	path := linkMemoryRuntimeObjectsForTest(t, "actor-child-commit", main, full, maintenance, child)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func emitActorChildDomainCountersForTest(
	e *x64.Emitter, bytes, blocks uint32, failure uint32, done *[]int,
) {
	emitTestMovRspReg(e, 96, testRegR14)
	emitActorDomainSlotAddressForTest(e)
	for _, field := range []struct {
		offset int32
		want   uint32
	}{
		{linuxX64MemoryDomainRequestedBytesOffset, bytes},
		{linuxX64MemoryDomainUsableBytesOffset, bytes},
		{linuxX64MemoryDomainLiveBytesOffset, bytes},
		{linuxX64MemoryDomainLiveBlocksOffset, blocks},
		{linuxX64MemoryDomainOperationPinsOffset, 0},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		e.CmpRaxImm32(int32(field.want))
		matched := e.JzRel32()
		emitLifecycleFailureForTest(e, failure, done)
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
}

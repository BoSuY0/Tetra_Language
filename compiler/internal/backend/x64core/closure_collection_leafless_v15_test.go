package x64core

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

func leaflessEnumBackendInstrV15(kind ir.IRInstrKind) ir.IRInstr {
	return ir.IRInstr{
		Kind: kind, ArgSlots: 2, CollectionStride: 24, CollectionSlotOffsets: []uint32{0, 8},
		CollectionValueLocals: []int{1, 2}, CollectionAddressLocal: 3,
		CollectionBaseLocal: 4, CollectionLengthLocal: 5, CollectionIndexLocal: 6,
		RequiresMemDomain: true, MemoryDomainLocal: 7, AllocatorAuthorityLocal: 8,
		CollectionEnumV7: &ir.CollectionEnumElementV7{
			ValueBytes: 16, FilledOffset: 16, Stride: 24, SingleCaseV12: true,
			Cases: []ir.CollectionEnumCaseV7{{Ordinal: 0, ValueOffsets: []uint32{8}}},
		},
	}
}

func TestCollectionLeaflessEnumBackendV15(t *testing.T) {
	abi := x64abi.LinuxSysV()
	var calls []x64obj.CallPatch
	var imports []x64obj.ImportPatch
	put := leaflessEnumBackendInstrV15(ir.IRCollectionPutV1)
	if !collectionLeaflessEnumV15(put) {
		t.Fatal("leafless put was not recognized")
	}
	depth := 3
	if err := emitCollectionEnumPutV7(&x64.Emitter{}, put, &depth, abi, &calls, &imports); err != nil {
		t.Fatalf("leafless put: %v", err)
	}
	for _, take := range []bool{false, true} {
		kind := ir.IRCollectionLoadV1
		if take {
			kind = ir.IRCollectionTakeV1
		}
		depth := 3
		e := &x64.Emitter{}
		instr := leaflessEnumBackendInstrV15(kind)
		if err := emitCollectionEnumLoadV8(e, instr, &depth, abi, &imports, take); err != nil {
			t.Fatalf("leafless load take=%v: %v", take, err)
		}
		if depth != instr.ArgSlots || len(e.Buf) == 0 {
			t.Fatalf("leafless load take=%v: depth=%d bytes=%d", take, depth, len(e.Buf))
		}
		withToken := leaflessEnumBackendInstrV15(kind)
		withToken.CollectionTokenLocals = []int{9}
		depth = 3
		if err := emitCollectionEnumLoadV8(&x64.Emitter{}, withToken, &depth, abi,
			&imports, take); err == nil && take {
			t.Fatal("leafless take accepted a token local")
		}
	}
	drop := leaflessEnumBackendInstrV15(ir.IRDropOwned)
	e := &x64.Emitter{}
	if err := emitCollectionEnumDropContentsV7(e, drop, 1, abi, &calls, &imports); err != nil {
		t.Fatalf("leafless drop: %v", err)
	}
	if len(e.Buf) != 0 || len(calls) != 0 {
		t.Fatalf("leafless backing drop walked elements: bytes=%d calls=%d", len(e.Buf), len(calls))
	}
}

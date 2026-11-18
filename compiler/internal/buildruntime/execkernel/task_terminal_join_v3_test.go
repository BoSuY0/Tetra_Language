package execkernel

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestTaskTerminalJoinV3ClosedLeaseSequence(t *testing.T) {
	object, err := BuildTaskTerminalJoinObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTaskTerminalJoinObjectV3(object); err != nil {
		t.Fatal(err)
	}
	if len(object.Data) != taskTerminalJoinStateBytesV3 ||
		!bytes.Equal(object.Data, make([]byte, taskTerminalJoinStateBytesV3)) ||
		object.BSSBytes != 0 || object.RequirementProfile == nil {
		t.Fatal("Task terminal join v3 does not own exact virgin private state")
	}
	symbols := make(map[string]tobj.Symbol)
	for _, symbol := range object.Symbols {
		symbols[symbol.Name] = symbol
	}
	join, ok := symbols[TaskTerminalJoinV3Symbol]
	if !ok || !join.HasSignature || join.ParamSlots != 0 || join.ReturnSlots != 1 ||
		!join.HasContractDigest || join.ContractDigest == ([32]byte{}) ||
		!join.HasCallABIDigest || join.CallABIDigest == ([32]byte{}) {
		t.Fatal("no-argument retained join ABI changed")
	}
	getter, ok := symbols[TaskTerminalFrozenGetV3Symbol]
	if !ok || !getter.HasSignature || getter.ParamSlots != 1 || getter.ReturnSlots != 1 ||
		!getter.HasContractDigest || getter.ContractDigest == ([32]byte{}) ||
		!getter.HasCallABIDigest || getter.CallABIDigest == ([32]byte{}) {
		t.Fatal("frozen getter ABI changed")
	}
	if len(symbols) != 2 {
		t.Fatal("private state unexpectedly has a public symbol")
	}

	wantCalls := []string{
		taskOwnerFinalizeV3,
		taskOwnerLeaseClaimV3,
		taskOwnerScopeDrainV3,
		taskOwnerLeaseReleaseV3,
		taskOwnerLeaseClaimV3,
		taskTerminalProducerV4,
		taskTerminalProducerGetV4,
		taskOwnerLeaseReleaseV3,
	}
	for _, pair := range []struct {
		operation string
	}{
		{taskOwnerWorkerJoinV3},
		{taskOwnerDomainCloseV3},
		{taskOwnerCensusGetV3},
		{taskOwnerConstructionV3},
	} {
		wantCalls = append(
			wantCalls,
			taskOwnerLeaseClaimV3,
			pair.operation,
			taskOwnerLeaseReleaseV3,
		)
	}
	var calls []string
	var dataRelocs int
	for _, reloc := range object.Relocs {
		switch reloc.Kind {
		case tobj.RelocCallRel32:
			calls = append(calls, reloc.Name)
			if reloc.At == 0 || object.Code[reloc.At-1] != 0xe8 {
				t.Fatal("native lease edge is not an actual E8 call")
			}
		case tobj.RelocDataDisp32:
			dataRelocs++
			if reloc.Name != "" || reloc.Addend != 0 {
				t.Fatal("join uses a foreign or interior state origin")
			}
		default:
			t.Fatalf("unexpected Task terminal relocation kind %d", reloc.Kind)
		}
	}
	if dataRelocs != 2 || len(calls) != len(wantCalls) {
		t.Fatalf("native edge inventory = %v, data relocations %d", calls, dataRelocs)
	}
	for index := range wantCalls {
		if calls[index] != wantCalls[index] {
			t.Fatalf("native edge %d = %q, want %q", index, calls[index], wantCalls[index])
		}
	}
}

func TestTaskTerminalJoinV3ReplayRejectsSubstitution(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{"code", func(object *tobj.Object) { object.Code[0] ^= 1 }},
		{"prefilled claim", func(object *tobj.Object) { object.Data[0] = 1 }},
		{"extra private byte", func(object *tobj.Object) {
			object.Data = append(object.Data, 0)
		}},
		{"foreign lease", func(object *tobj.Object) {
			for index := range object.Relocs {
				if object.Relocs[index].Kind == tobj.RelocCallRel32 {
					object.Relocs[index].Name = "caller_lease"
					return
				}
			}
		}},
		{"interior state", func(object *tobj.Object) {
			for index := range object.Relocs {
				if object.Relocs[index].Kind == tobj.RelocDataDisp32 {
					object.Relocs[index].Addend = 8
					return
				}
			}
		}},
		{"getter authority input", func(object *tobj.Object) {
			object.Symbols[1].ParamSlots = 2
		}},
		{"selected requirement", func(object *tobj.Object) {
			object.RequirementProfile = nil
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			object, err := BuildTaskTerminalJoinObjectV3()
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(object)
			if ValidateTaskTerminalJoinObjectV3(object) == nil {
				t.Fatal("substituted join construction was accepted")
			}
		})
	}
}

func TestTaskTerminalJoinV3FrozenRecordLayout(t *testing.T) {
	if TaskTerminalFrozenRecordBytesV3 != 2_560 ||
		taskTerminalJoinRecordOffsetV3 != 64 ||
		taskTerminalJoinCensusOffsetV3 != 96 ||
		taskTerminalJoinConstructOffsetV3 != 224 ||
		taskTerminalJoinProducerOffsetV3 != 560 ||
		taskTerminalJoinProducerOffsetV3+2_048+16 != taskTerminalJoinStateBytesV3 ||
		taskTerminalPhaseFrozenV3 != 7 || taskTerminalOperationMask != 0x3f {
		t.Fatal("exact A/B output or retained join geometry changed")
	}
}

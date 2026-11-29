package trustedunits

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestTaskTerminalProducerV4ClosedConstruction(t *testing.T) {
	object, err := BuildTaskTerminalProducerObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTaskTerminalProducerObjectV4(object); err != nil {
		t.Fatal(err)
	}
	if len(object.Data) != taskTerminalProducerStateBytesV4 ||
		!bytes.Equal(object.Data, make([]byte, taskTerminalProducerStateBytesV4)) ||
		object.BSSBytes != 0 || object.RequirementProfile == nil {
		t.Fatal("Task terminal producer v4 private state differs")
	}
	symbols := make(map[string]tobj.Symbol)
	for _, symbol := range object.Symbols {
		symbols[symbol.Name] = symbol
	}
	producer := symbols[runtimeabi.TaskTerminalProducerV4Symbol]
	if !producer.HasSignature || producer.ParamSlots != 3 ||
		producer.ReturnSlots != 1 || !producer.HasContractDigest ||
		!producer.HasCallABIDigest {
		t.Fatal("Task terminal producer v4 entry ABI differs")
	}
	getter := symbols[runtimeabi.TaskTerminalProducerFrozenGetV4Symbol]
	if !getter.HasSignature || getter.ParamSlots != 1 || getter.ReturnSlots != 1 ||
		!getter.HasContractDigest || !getter.HasCallABIDigest {
		t.Fatal("Task terminal producer v4 getter ABI differs")
	}
	state := symbols[runtimeabi.TaskTerminalProducerStateV4Symbol]
	if state.Section != tobj.SymbolSectionDataV1 || state.HasSignature ||
		len(symbols) != 3 {
		t.Fatal("Task terminal producer v4 state symbol differs")
	}
}

func TestTaskTerminalProducerV4ExactNativeEdges(t *testing.T) {
	object, err := BuildTaskTerminalProducerObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := make([]string, 0, 43)
	for range runtimeabi.TaskOwnerChildCountV3 {
		wantCalls = append(
			wantCalls,
			runtimeabi.TaskOwnerChildIdentityGetV3Symbol,
			runtimeabi.TaskOwnerChildPrepareV3Symbol,
			runtimeabi.TaskOwnerChildDigestGetV3Symbol,
			runtimeabi.TaskOwnerChildIdentityGetV3Symbol,
			runtimeabi.TaskOwnerChildUnmapOnceV3Symbol,
			runtimeabi.TaskOwnerChildReleaseV3Symbol,
			runtimeabi.TaskOwnerChildIdentityGetV3Symbol,
		)
	}
	wantCalls = append(wantCalls, runtimeabi.TaskOwnerChildrenFreezeV3Symbol)
	var calls []string
	dataRelocations := 0
	for _, relocation := range object.Relocs {
		switch relocation.Kind {
		case tobj.RelocCallRel32:
			calls = append(calls, relocation.Name)
			if relocation.At == 0 || object.Code[relocation.At-1] != 0xe8 {
				t.Fatal("Task terminal producer edge is not a direct call")
			}
		case tobj.RelocDataDisp32:
			dataRelocations++
			if relocation.Name != runtimeabi.TaskTerminalProducerStateV4Symbol ||
				relocation.Addend != 0 {
				t.Fatal("Task terminal producer uses a foreign state origin")
			}
		default:
			t.Fatalf("unexpected producer relocation kind %d", relocation.Kind)
		}
	}
	if dataRelocations != 2 || len(calls) != len(wantCalls) {
		t.Fatalf("producer edges=%d data edges=%d", len(calls), dataRelocations)
	}
	for index := range wantCalls {
		if calls[index] != wantCalls[index] {
			t.Fatalf("producer edge %d=%q, want %q", index, calls[index], wantCalls[index])
		}
	}
}

func TestTaskTerminalProducerV4ReplayRejectsSubstitution(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{"code", func(object *tobj.Object) { object.Code[0] ^= 1 }},
		{"prefilled-state", func(object *tobj.Object) { object.Data[0] = 1 }},
		{"extra-state", func(object *tobj.Object) { object.Data = append(object.Data, 0) }},
		{"foreign-call", func(object *tobj.Object) {
			for index := range object.Relocs {
				if object.Relocs[index].Kind == tobj.RelocCallRel32 {
					object.Relocs[index].Name = "caller_child_endpoint"
					return
				}
			}
		}},
		{"interior-state", func(object *tobj.Object) {
			for index := range object.Relocs {
				if object.Relocs[index].Kind == tobj.RelocDataDisp32 {
					object.Relocs[index].Addend = 8
					return
				}
			}
		}},
		{"entry-authority-input", func(object *tobj.Object) {
			object.Symbols[0].ParamSlots = 4
		}},
		{"selected-requirement", func(object *tobj.Object) {
			object.RequirementProfile = nil
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			object, err := BuildTaskTerminalProducerObjectV4()
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(object)
			if ValidateTaskTerminalProducerObjectV4(object) == nil {
				t.Fatal("substituted producer construction was accepted")
			}
		})
	}
}

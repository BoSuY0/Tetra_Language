package plir

import (
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestOwnedStringOptionalInjectionProofV10(t *testing.T) {
	descriptor, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*Function, *Operation)
		want   bool
	}{
		{"exact", func(*Function, *Operation) {}, true},
		{"default", func(fn *Function, _ *Operation) {
			fn.ExplicitMemoryRuntimeV2 = false
		}, false},
		{"wrong_header", func(fn *Function, _ *Operation) {
			fn.Values[0].Type = "Box?"
		}, false},
		{"wrong_payload", func(_ *Function, op *Operation) {
			op.Outputs[1] = "box.other.value"
		}, false},
		{"wrong_ordinal", func(fn *Function, _ *Operation) {
			fn.ReleaseBindings[1].BirthID = "move:output:0"
		}, false},
		{"missing_token", func(fn *Function, _ *Operation) {
			fn.ReleaseBindings[1].Tokens = nil
		}, false},
		{"different_allocation", func(fn *Function, _ *Operation) {
			fn.ReleaseBindings[1].Tokens[0].Allocation.AllocationValueID = "other"
		}, false},
		{"guarded_root", func(fn *Function, _ *Operation) {
			fn.ReleaseBindings[1].DropFlags = []releasecontract.ReleaseDropFlagBindingV1{{}}
		}, false},
		{"different_function", func(fn *Function, _ *Operation) {
			fn.ReleaseBindings[1].FunctionID = "other"
		}, false},
		{"consume_role", func(_ *Function, op *Operation) {
			op.ReleaseUses[0].Role = ReleaseUseConsume
		}, false},
		{"saved_guard", func(_ *Function, op *Operation) {
			op.ReleaseUses[1].GuardIDs = []string{"present"}
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			stage := "alloc_intent:box.text.value$overwrite0"
			allocation := releasecontract.ReleaseAllocationRefV1{
				Kind: releasecontract.ReleaseAllocationIntent, AllocationValueID: stage,
			}
			fn := Function{Name: "main", ExplicitMemoryRuntimeV2: true,
				Values: []Value{{ID: "local:box.text", Type: "str?"}},
				ReleaseBindings: []ReleaseBindingV1{
					{ID: "source", FunctionID: "main", ValueID: stage,
						TypeName: "str", DescriptorID: descriptor,
						Tokens: []releasecontract.ReleaseTokenBindingV1{
							{TokenValueID: "source-token", Allocation: allocation},
						}},
					{ID: "target", FunctionID: "main", ValueID: "local:box.text.value",
						TypeName: "str", BirthID: "move:output:1", DescriptorID: descriptor,
						Tokens: []releasecontract.ReleaseTokenBindingV1{
							{TokenValueID: "target-token", Allocation: allocation},
						}},
				}}
			op := Operation{ID: "move", Kind: OpAssign,
				Inputs: []string{stage}, Outputs: []string{"box.text", "local:box.text.value"},
				ReleaseUses: []ReleaseUseV1{
					{Role: ReleaseUseTransfer, BindingID: "source", DescriptorID: descriptor},
					{Role: ReleaseUseProduce, BindingID: "target", DescriptorID: descriptor},
				}}
			test.mutate(&fn, &op)
			_, _, exact := ownedStringOptionalInjectionSuccessorV10(fn, op)
			if exact != test.want {
				t.Fatalf("proof = %v, want %v", exact, test.want)
			}
		})
	}
}

func TestOwnedStringSuccessorLoopBirthProofV10(t *testing.T) {
	descriptor, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*Function, map[string]bool)
		want   bool
	}{
		{"exact", func(*Function, map[string]bool) {}, true},
		{"default", func(fn *Function, _ map[string]bool) {
			fn.ExplicitMemoryRuntimeV2 = false
		}, false},
		{"not_a_producer", func(fn *Function, _ map[string]bool) {
			fn.Ops[0].ReleaseUses[0].Role = ReleaseUseConsume
		}, false},
		{"same_old_group", func(_ *Function, group map[string]bool) {
			group["new"] = true
		}, false},
		{"after_read", func(fn *Function, _ map[string]bool) {
			fn.Blocks[0].Ops = []string{"read", "birth"}
		}, false},
		{"other_storage", func(fn *Function, _ map[string]bool) {
			fn.ReleaseBindings[0].ValueID = "alloc_intent:other.text.value"
		}, false},
		{"other_block", func(fn *Function, _ map[string]bool) {
			fn.Ops[0].Block = "other"
		}, false},
		{"wrong_birth", func(fn *Function, _ map[string]bool) {
			fn.ReleaseBindings[0].BirthID = "other:output:0"
		}, false},
		{"wrong_output", func(fn *Function, _ map[string]bool) {
			fn.Ops[0].Outputs[0] = "unrelated"
		}, false},
		{"missing_token", func(fn *Function, _ map[string]bool) {
			fn.ReleaseBindings[0].Tokens = nil
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			value := "alloc_intent:box.text.value"
			fn := Function{Name: "main", ExplicitMemoryRuntimeV2: true,
				Blocks: []BasicBlock{{ID: "body", Ops: []string{"birth", "read"}}},
				Ops: []Operation{{ID: "birth", Kind: OpCall, Block: "body",
					Outputs: []string{value}, ReleaseUses: []ReleaseUseV1{
						{Role: ReleaseUseProduce, BindingID: "new", DescriptorID: descriptor},
					}}},
				ReleaseBindings: []ReleaseBindingV1{{ID: "new", FunctionID: "main",
					ValueID: value, TypeName: "str", DescriptorID: descriptor,
					BirthID: "birth:output:0", Tokens: []releasecontract.ReleaseTokenBindingV1{
						{TokenValueID: "new-token"},
					}}}}
			group := map[string]bool{"old": true}
			test.mutate(&fn, group)
			got := ownedStringStageStorageBornBeforeReadV10(fn, group, "box.text.value",
				Operation{ID: "read", Block: "body"})
			if got != test.want {
				t.Fatalf("proof = %v, want %v", got, test.want)
			}
		})
	}
}

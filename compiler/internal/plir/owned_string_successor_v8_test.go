package plir

import (
	"encoding/json"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestOwnedStringSuccessorSourceProofV8(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"struct", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1000:
        var first: Box = Box(text: "abc".copy())
        first.text = "defg".copy()
        let second: Box = first
        let copied: String = core.string_copy(second.text)
        drop(copied)
        drop(second)
        i = i + 1
    return 0
`},
		{"optional", `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1000:
        var text: String? = "abc".copy()
        text = "defg".copy()
        if let value = text:
            let n: Int = value.len
        text = none
        drop(text)
        i = i + 1
    return 0
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(test.source), "string-successor-v8.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			program, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(program); err != nil {
				for _, fn := range program.Funcs {
					data, _ := json.Marshal(struct {
						Ops      []Operation
						Values   []Value
						Bindings []ReleaseBindingV1
					}{fn.Ops, fn.Values, fn.ReleaseBindings})
					t.Log(string(data))
				}
				t.Fatal(err)
			}
		})
	}
}

func TestOwnedStringSuccessorAliasBoundariesV8(t *testing.T) {
	descriptor, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*Function, *Operation)
		want   bool
	}{
		{"exact_successor", func(*Function, *Operation) {}, false},
		{"default_lane", func(fn *Function, _ *Operation) {
			fn.ExplicitMemoryRuntimeV2 = false
		}, true},
		{"missing_token", func(fn *Function, _ *Operation) {
			fn.ReleaseBindings[1].Tokens = nil
		}, true},
		{"different_allocation", func(fn *Function, _ *Operation) {
			fn.ReleaseBindings[1].Tokens[0].Allocation.AllocationValueID = "other"
		}, true},
		{"move_after_read", func(fn *Function, _ *Operation) {
			fn.Blocks[0].Ops = []string{"read", "move"}
		}, true},
		{"different_field", func(fn *Function, _ *Operation) {
			fn.Ops[0].Outputs[0] = "first.other"
			fn.ReleaseBindings[1].ValueID = "local:first.other"
		}, true},
		{"missing_transfer", func(fn *Function, _ *Operation) {
			fn.Ops[0].ReleaseUses[0].Role = ReleaseUseDrop
		}, true},
		{"exact_stage_read", func(_ *Function, op *Operation) {
			op.Inputs = []string{"first.text$overwrite1"}
		}, true},
		{"stage_descendant_read", func(_ *Function, op *Operation) {
			op.Inputs = []string{"first.text$overwrite1.len"}
		}, true},
		{"other_root", func(_ *Function, op *Operation) {
			op.Inputs = []string{"other"}
		}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			stage := "alloc_intent:first.text$overwrite1"
			fn := Function{Name: "main", ExplicitMemoryRuntimeV2: true,
				ReleaseBindings: []ReleaseBindingV1{
					{ID: "stage", FunctionID: "main", ValueID: stage, TypeName: "str",
						DescriptorID: descriptor,
						Tokens: []releasecontract.ReleaseTokenBindingV1{{TokenValueID: "old-token",
							Allocation: releasecontract.ReleaseAllocationRefV1{
								Kind: releasecontract.ReleaseAllocationIntent, AllocationValueID: stage,
							}}}},
					{ID: "field", FunctionID: "main", ValueID: "local:first.text", TypeName: "str",
						BirthID: "move:output:0", DescriptorID: descriptor,
						Tokens: []releasecontract.ReleaseTokenBindingV1{{TokenValueID: "new-token",
							Allocation: releasecontract.ReleaseAllocationRefV1{
								Kind: releasecontract.ReleaseAllocationIntent, AllocationValueID: stage,
							}}}},
				},
				Blocks: []BasicBlock{{ID: "body", Ops: []string{"move", "read"}}},
				Ops: []Operation{{ID: "move", Kind: OpAssign, Block: "body",
					Inputs: []string{"first.text$overwrite1"}, Outputs: []string{"first.text"},
					ReleaseUses: []ReleaseUseV1{
						{Role: ReleaseUseTransfer, BindingID: "stage", DescriptorID: descriptor},
						{Role: ReleaseUseProduce, BindingID: "field", DescriptorID: descriptor},
					}}},
			}
			op := Operation{ID: "read", Kind: OpAssign, Block: "body",
				Inputs: []string{"first"}, Outputs: []string{"second"}}
			test.mutate(&fn, &op)
			aliases := map[string]bool{stage: true, "view:saved": true}
			got := ownedStringSuccessorReadAliasesV8(fn, map[string]bool{"stage": true}, op, aliases)
			if got[stage] != test.want || !got["view:saved"] {
				t.Fatalf("aliases = %v, want stage=%v and saved=true", got, test.want)
			}
		})
	}
}

func TestOwnedStringEmptySuccessorBoundariesV8(t *testing.T) {
	descriptor, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*Function, *Operation, *Operation)
		want   bool
	}{
		{"exact_empty_successor", func(*Function, *Operation, *Operation) {}, true},
		{"default_lane", func(fn *Function, _, _ *Operation) {
			fn.ExplicitMemoryRuntimeV2 = false
		}, false},
		{"not_none", func(_ *Function, op, _ *Operation) {
			op.Inputs[0] = "other"
		}, false},
		{"wrong_optional", func(fn *Function, _, _ *Operation) {
			fn.Values[0].Type = "Box?"
		}, false},
		{"no_release", func(_ *Function, _, prior *Operation) {
			prior.ReleaseUses = nil
		}, false},
		{"wrong_field", func(fn *Function, _, prior *Operation) {
			fn.ReleaseBindings[0].ValueID = "local:text.other"
			prior.Inputs = []string{"text.other"}
		}, false},
		{"nonadjacent_block", func(_ *Function, _, prior *Operation) {
			prior.Block = "other"
		}, false},
		{"different_statement", func(_ *Function, _, prior *Operation) {
			prior.Source = "other"
		}, false},
		{"successor_mints_token", func(_ *Function, op, _ *Operation) {
			op.ReleaseUses = []ReleaseUseV1{{Role: ReleaseUseProduce, BindingID: "new"}}
		}, false},
		{"missing_token", func(fn *Function, _, _ *Operation) {
			fn.ReleaseBindings[0].Tokens = nil
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := Function{Name: "main", ExplicitMemoryRuntimeV2: true,
				Values: []Value{{ID: "local:text", Type: "str?"}},
				ReleaseBindings: []ReleaseBindingV1{{ID: "old", TypeName: "str",
					ValueID: "local:text.value", DescriptorID: descriptor,
					Tokens: []releasecontract.ReleaseTokenBindingV1{{TokenValueID: "token"}},
				}}}
			op := Operation{Kind: OpAssign, Block: "body", Source: "statement",
				Inputs: []string{"none"}, Outputs: []string{"text"}, Note: ownedStringEmptySuccessorV8}
			prior := Operation{Kind: OpRelease, Block: "body", Source: "statement",
				Inputs: []string{"text.value"}, ReleaseUses: []ReleaseUseV1{{
					Role: ReleaseUseDrop, BindingID: "old", DescriptorID: descriptor,
				}}}
			test.mutate(&fn, &op, &prior)
			_, got := ownedStringEmptyProofV8(fn, op, prior)
			if got != test.want {
				t.Fatalf("empty successor proof = %v, want %v", got, test.want)
			}
		})
	}
}

package plir

import (
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestOwnedStringStorageAssemblyProofV7(t *testing.T) {
	descriptor, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*Function, *Operation)
		want   bool
	}{
		{"exact_storage", func(*Function, *Operation) {}, true},
		{"default_lane", func(fn *Function, _ *Operation) {
			fn.ExplicitMemoryRuntimeV2 = false
		}, false},
		{"other_root", func(_ *Function, op *Operation) {
			op.Outputs = []string{"other"}
		}, false},
		{"missing_token", func(fn *Function, _ *Operation) {
			fn.ReleaseBindings[0].Tokens = nil
		}, false},
		{"wrong_descriptor", func(fn *Function, _ *Operation) {
			fn.ReleaseBindings[0].DescriptorID = "other"
		}, false},
		{"release_at_assembly", func(_ *Function, op *Operation) {
			op.ReleaseUses = []ReleaseUseV1{{Role: ReleaseUseDrop, BindingID: "owner"}}
		}, false},
		{"different_value", func(_ *Function, op *Operation) {
			op.Inputs = []string{"box.other"}
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := Function{
				ExplicitMemoryRuntimeV2: true,
				ReleaseBindings: []ReleaseBindingV1{{
					ID: "owner", ValueID: "local:box.text", TypeName: "str",
					DescriptorID: descriptor,
					Tokens:       []releasecontract.ReleaseTokenBindingV1{{TokenValueID: "token"}},
				}},
			}
			op := Operation{
				Kind: OpAggregate, Note: ownedStringAssemblyNoteV7,
				Inputs: []string{"box.text"}, Outputs: []string{"box"},
			}
			test.mutate(&fn, &op)
			if got := ownedStringAssemblyUseV7(fn, op, "local:box.text", "str"); got != test.want {
				t.Fatalf("assembly proof = %v, want %v", got, test.want)
			}
		})
	}
}

package plir

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// priorOpsCallSiteFunctionForTestV1 is one block of four operations. The
// third empties an optional String right after the second drops its payload;
// the first is there so that the operation two before the third is not the
// drop.
func priorOpsCallSiteFunctionForTestV1(t *testing.T) (Function, map[string]Operation) {
	t.Helper()
	descriptor, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil {
		t.Fatal(err)
	}
	fn := Function{
		Name: "main", ExplicitMemoryRuntimeV2: true,
		Values: []Value{{ID: "local:text", Type: "str?"}},
		ReleaseBindings: []ReleaseBindingV1{
			{
				ID: "old", TypeName: "str", ValueID: "local:text.value", DescriptorID: descriptor,
				Tokens: []releasecontract.ReleaseTokenBindingV1{{TokenValueID: "token"}},
			},
			{ID: "isle", TypeName: "island", ValueID: "local:text.value.some.0"},
		},
		Blocks: []BasicBlock{
			{ID: "body", Entry: true, Ops: []string{"pad", "drop", "empty", "after"}},
		},
		Ops: []Operation{
			{ID: "pad", Kind: OpAggregate, Block: "body", Source: "statement"},
			{
				ID: "drop", Kind: OpRelease, Block: "body", Source: "statement",
				Inputs: []string{"text.value"},
				ReleaseUses: []ReleaseUseV1{{
					Role: ReleaseUseDrop, BindingID: "old", DescriptorID: descriptor,
				}},
			},
			{
				ID: "empty", Kind: OpAssign, Block: "body", Source: "statement",
				Inputs: []string{"none"}, Outputs: []string{"text"},
				Note: ownedStringEmptySuccessorV8,
			},
			{ID: "after", Kind: OpAggregate, Block: "body", Source: "later"},
		},
	}
	ops := map[string]Operation{}
	for _, op := range fn.Ops {
		ops[op.ID] = op
	}
	return fn, ops
}

func aliasSetForTestV1(aliases ...string) map[string]bool {
	set := map[string]bool{}
	for _, alias := range aliases {
		set[alias] = true
	}
	return set
}

// The read-alias pass hands the empty-successor proof the operation right
// before the assignment, at each of its three uses. In every case below the
// proof holds with that operation and fails with the operation two before it
// or with no operation, and the answer shows which one was handed over.
func TestReleaseDataflowReadAliasesUseTheOperationBefore(t *testing.T) {
	const text, none, saved = "local:text.value", "local:none.value", "view:saved"
	fn, ops := priorOpsCallSiteFunctionForTestV1(t)
	old, isle := fn.ReleaseBindings[0], fn.ReleaseBindings[1]

	if path, proved := ownedStringEmptyProofV8(fn, ops["empty"], ops["drop"]); !proved ||
		path != "text.value" {
		t.Fatalf("proof with the drop before = %q, %v", path, proved)
	}
	for _, wrong := range []Operation{ops["pad"], {}, ops["empty"], ops["after"]} {
		if _, proved := ownedStringEmptyProofV8(fn, ops["empty"], wrong); proved {
			t.Fatalf("proof holds with %q before", wrong.ID)
		}
	}

	for _, test := range []struct {
		name    string
		binding ReleaseBindingV1
		aliases map[string]bool
		want    map[string]map[string]bool
	}{
		{
			// No alias sits under the assigned local, so only the proof keeps
			// the pass from answering nil.
			name: "successor found", binding: old, aliases: aliasSetForTestV1(saved),
			want: map[string]map[string]bool{
				"pad": aliasSetForTestV1(saved), "drop": aliasSetForTestV1(saved),
				"empty": aliasSetForTestV1(saved), "after": aliasSetForTestV1(saved),
			},
		},
		{
			// The assignment itself puts the payload alias back, because an
			// alias of its source path is active; the proof then retires it.
			name: "after an assignment", binding: old,
			aliases: aliasSetForTestV1(text, none, saved),
			want: map[string]map[string]bool{
				"pad":   aliasSetForTestV1(text, none, saved),
				"drop":  aliasSetForTestV1(text, none, saved),
				"empty": aliasSetForTestV1(text, none, saved),
				"after": aliasSetForTestV1(none, saved),
			},
		},
		{
			// For a nested Island under the local the assignment is not an
			// alias assignment, so the proof alone retires the payload alias.
			name: "without an assignment", binding: isle,
			aliases: aliasSetForTestV1(text, saved),
			want: map[string]map[string]bool{
				"pad":   aliasSetForTestV1(text, saved),
				"drop":  aliasSetForTestV1(text, saved),
				"empty": aliasSetForTestV1(text, saved),
				"after": aliasSetForTestV1(saved),
			},
		},
	} {
		group := map[string]bool{test.binding.ID: true}
		got := releaseDataflowReadAliasesAtOpsV1(
			fn, test.binding, group, test.aliases, ops, nil, releaseReleasedV1,
			map[string]releasecontract.ReleaseDescriptorV1{},
		)
		if !reflect.DeepEqual(got, test.want) {
			t.Fatalf("%s: read aliases = %v, want %v", test.name, got, test.want)
		}
	}

	// Without the drop right before it, the assignment proves nothing and the
	// pass has no successor to follow.
	swapped := fn
	swapped.Blocks = []BasicBlock{
		{ID: "body", Entry: true, Ops: []string{"drop", "pad", "empty", "after"}},
	}
	if got := releaseDataflowReadAliasesAtOpsV1(
		swapped, old, map[string]bool{"old": true}, aliasSetForTestV1(saved), ops, nil,
		releaseReleasedV1, map[string]releasecontract.ReleaseDescriptorV1{},
	); got != nil {
		t.Fatalf("read aliases with the drop two before = %v, want none", got)
	}
}

// ownedStringHasSuccessorV8 asks for the operation before each operation by
// that operation's own ID.
func TestOwnedStringHasSuccessorV8AsksByOperationID(t *testing.T) {
	fn, ops := priorOpsCallSiteFunctionForTestV1(t)
	var asked []string
	beforeEmpty := func(holder string) func(string) Operation {
		return func(id string) Operation {
			asked = append(asked, id)
			if id == holder {
				return ops["drop"]
			}
			return Operation{}
		}
	}
	if !ownedStringHasSuccessorV8(fn, beforeEmpty("empty")) {
		t.Fatal("no successor with the drop before the empty assignment")
	}
	if want := []string{"pad", "drop", "empty"}; !reflect.DeepEqual(asked, want) {
		t.Fatalf("asked for %v, want %v", asked, want)
	}
	for _, holder := range []string{"pad", "drop", "after", "", "absent"} {
		asked = nil
		if ownedStringHasSuccessorV8(fn, beforeEmpty(holder)) {
			t.Fatalf("a successor with the drop before %q", holder)
		}
		if want := []string{"pad", "drop", "empty", "after"}; !reflect.DeepEqual(asked, want) {
			t.Fatalf("asked for %v, want %v", asked, want)
		}
	}
	fn.ExplicitMemoryRuntimeV2 = false
	asked = nil
	if ownedStringHasSuccessorV8(fn, beforeEmpty("empty")) || asked != nil {
		t.Fatalf("the default lane has a successor or asked for %v", asked)
	}
}

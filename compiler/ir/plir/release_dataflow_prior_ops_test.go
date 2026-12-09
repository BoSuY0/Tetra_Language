package plir

import (
	"reflect"
	"testing"
)

// priorOpsReferenceForTestV1 is the table the release dataflow built before
// it kept neighbours by ID: whole operations, copied out of ops for every
// listed operation.
func priorOpsReferenceForTestV1(
	blocks []BasicBlock, ops map[string]Operation,
) (previous, beforePrevious map[string]Operation) {
	previous = map[string]Operation{}
	beforePrevious = map[string]Operation{}
	for _, block := range blocks {
		for index := 1; index < len(block.Ops); index++ {
			previous[block.Ops[index]] = ops[block.Ops[index-1]]
			if index > 1 {
				beforePrevious[block.Ops[index]] = ops[block.Ops[index-2]]
			}
		}
	}
	return previous, beforePrevious
}

// Neighbours kept by ID give the operations the copied table gave, for every
// listed and unlisted ID. The blocks hold zero to five operations, list one
// ID in two blocks (the later listing decides), list an ID twice in one
// block, list IDs that ops does not hold, and use the empty ID.
func TestReleaseDataflowPriorOpsV1MatchTheCopiedTable(t *testing.T) {
	ops := map[string]Operation{}
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "", "lone", "shared"} {
		ops[id] = Operation{
			ID: id, Kind: OpAssign, Note: "note of " + id,
			Inputs: []string{"in:" + id}, Outputs: []string{"out:" + id},
		}
	}
	blocks := []BasicBlock{
		{ID: "empty"},
		{ID: "one", Ops: []string{"lone"}},
		{ID: "two", Ops: []string{"a", "b"}},
		{ID: "three", Ops: []string{"c", "shared", "d"}},
		{ID: "five", Ops: []string{"e", "f", "missing", "g", "h"}},
		{ID: "again", Ops: []string{"b", "shared", "", "a", "a"}},
		{ID: "ghosts", Ops: []string{"ghost1", "ghost2", "ghost3"}},
	}
	wantPrevious, wantBeforePrevious := priorOpsReferenceForTestV1(blocks, ops)
	prior := newReleaseDataflowPriorOpsV1(blocks, ops)

	ids := []string{"never listed"}
	for id := range ops {
		ids = append(ids, id)
	}
	for _, block := range blocks {
		ids = append(ids, block.Ops...)
	}
	named := 0
	for _, id := range ids {
		if got := prior.previousOf(id); !reflect.DeepEqual(got, wantPrevious[id]) {
			t.Fatalf("operation before %q = %+v, the copied table gives %+v",
				id, got, wantPrevious[id])
		}
		got := prior.beforePreviousOf(id)
		if !reflect.DeepEqual(got, wantBeforePrevious[id]) {
			t.Fatalf("operation two before %q = %+v, the copied table gives %+v",
				id, got, wantBeforePrevious[id])
		}
		if got.ID != "" || prior.previousOf(id).ID != "" {
			named++
		}
	}
	if named < 8 {
		t.Fatalf("only %d operations have a named operation before them", named)
	}

	// The answers the blocks were built to give. "-" stands for the zero
	// operation; the empty string is the ID of a real operation.
	for id, want := range map[string][2]string{
		"lone":   {"-", "-"},      // opens its block
		"e":      {"-", "-"},      // opens its block
		"c":      {"-", "-"},      // opens its block
		"f":      {"e", "-"},      // second of five
		"d":      {"shared", "c"}, // third of three
		"shared": {"b", "-"},      // listed in two blocks: the later one decides
		"b":      {"a", "-"},      // opening a later block leaves the earlier answer
		"a":      {"a", ""},       // listed twice in one block: the later place decides
		"g":      {"-", "f"},      // the operation before it is not in ops
		"h":      {"g", "-"},      // the operation two before it is not in ops
		"ghost3": {"-", "-"},      // neighbours that ops does not hold
		"":       {"shared", "b"}, // the empty ID is an ID like any other
		"never":  {"-", "-"},      // no block lists it
	} {
		before, twoBefore := prior.previousOf(id), prior.beforePreviousOf(id)
		wantNote := func(neighbour string) string {
			if neighbour == "-" {
				return ""
			}
			return "note of " + neighbour
		}
		if before.Note != wantNote(want[0]) || twoBefore.Note != wantNote(want[1]) {
			t.Fatalf("before %q: %q and %q, want %q and %q",
				id, before.Note, twoBefore.Note, wantNote(want[0]), wantNote(want[1]))
		}
	}

	// No blocks: every operation has the zero operation before it.
	none := newReleaseDataflowPriorOpsV1(nil, ops)
	if got := none.previousOf("a"); !reflect.DeepEqual(got, Operation{}) {
		t.Fatalf("operation before a with no blocks = %+v", got)
	}
	if got := none.beforePreviousOf("a"); !reflect.DeepEqual(got, Operation{}) {
		t.Fatalf("operation two before a with no blocks = %+v", got)
	}
}

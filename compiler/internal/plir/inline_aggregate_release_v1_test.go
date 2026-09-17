package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestInlineAggregateAllocationLeavesPreserveProducerBindings(t *testing.T) {
	file, err := frontend.ParseFile([]byte(`
struct Pair:
    left: []u8
    right: []u8

func consume_pair(value: consume Pair) -> Int:
    return value.left.len + value.right.len

func main() -> Int uses alloc, mem:
    let value: Pair = Pair(left: make_u8(1), right: make_u8(2))
    return consume_pair(value) - 3
`), "inline.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
	if err != nil {
		t.Fatal(err)
	}
	for name, sig := range checked.FuncSigs {
		if marker := sig.ReleaseLifecycleUnsupported; marker != "" {
			t.Fatalf("%s remains quarantined: %s", name, marker)
		}
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatal(err)
	}
	fn := prog.Funcs[findPLIRFunctionIndex(t, prog, "main")]
	for _, op := range fn.Ops {
		if len(op.AggregateTransfers) != 2 {
			continue
		}
		left, right := op.AggregateTransfers[0], op.AggregateTransfers[1]
		if left.TargetLeafPath == "right" {
			left, right = right, left
		}
		if left.TargetLeafPath != "left" || right.TargetLeafPath != "right" ||
			left.SourceBindingID == right.SourceBindingID ||
			left.SourceTokenValueID == right.SourceTokenValueID {
			t.Fatalf("inline leaves lost exact independent producers: %+v", op.AggregateTransfers)
		}
		return
	}
	t.Fatal("missing two-leaf aggregate ownership claim")
}

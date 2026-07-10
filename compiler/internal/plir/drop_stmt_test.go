package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestDropStmtOperandIsWalkedIntoPLIR(t *testing.T) {
	checked := checkedProgram(t, `
func make_island() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(16)

func main() -> Int
uses alloc, islands, mem:
    drop(make_island())
    return 0
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	fn := findPLIRFunction(t, prog, "main")
	callOutput := ""
	for _, op := range fn.Ops {
		if op.Kind == OpCall && op.Note == "make_island" {
			if len(op.Outputs) != 1 || op.Outputs[0] == "" {
				t.Fatalf("drop rvalue call has no concrete output: %#v", op)
			}
			callOutput = op.Outputs[0]
		}
	}
	if callOutput == "" {
		t.Fatalf("drop operand call is absent from PLIR: %#v", fn.Ops)
	}
	for _, op := range fn.Ops {
		if op.Kind == OpRelease && len(op.Inputs) == 1 && op.Inputs[0] == callOutput {
			return
		}
	}
	t.Fatalf(
		"drop release is not bound to call output %q: %#v",
		callOutput,
		fn.Ops,
	)
}

func TestIndirectFunctionValueCallCannotRetainNoReleaseFactsOnNameCollision(
	t *testing.T,
) {
	checked := checkedProgram(t, `
func cb(isl: consume island) -> Int:
    return 0

func dropper(isl: consume island) -> Int:
    drop(isl)
    return 0

func invoke(cb: fn(consume island) -> Int, isl: consume island) -> Int:
    return cb(isl)

func main() -> Int:
    return 0
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	fn := findPLIRFunction(t, prog, "invoke")
	indirectSeen := false
	for _, op := range fn.Ops {
		if op.Kind == OpCall && op.CallDispatch == CallDispatchIndirect {
			indirectSeen = true
		}
	}
	if !indirectSeen {
		t.Fatalf("function-valued parameter call is not marked indirect: %#v", fn.Ops)
	}
	for _, fact := range fn.Facts {
		if fact.Kind == FactPureCall || fact.Kind == FactNoMemWrite {
			t.Fatalf("indirect callback retained invalid fact %s: %#v", fact.Kind, fn.Facts)
		}
	}
}

func TestDropStmtOperandParticipatesInCallBoundaryIndexProofScan(t *testing.T) {
	index := &frontend.IndexExpr{
		Base:  &frontend.IdentExpr{Name: "items"},
		Index: &frontend.IdentExpr{Name: "i"},
	}
	got := (&builder{}).callBoundaryDirectIndexLoadBases(
		[]frontend.Stmt{&frontend.DropStmt{Value: index}},
		"i",
	)
	if len(got) != 1 || got[0].name != "items" {
		t.Fatalf("drop index proof bases = %#v, want items", got)
	}
}

func TestDropStmtSuppressesPureAndNoMemWriteFacts(t *testing.T) {
	checked := checkedProgram(t, `
func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0

func main() -> Int:
    return 0
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	fn := findPLIRFunction(t, prog, "dispose")
	releaseSeen := false
	for _, op := range fn.Ops {
		if op.Kind == OpRelease && len(op.Inputs) == 1 && op.Inputs[0] == "isl" {
			releaseSeen = true
		}
	}
	if !releaseSeen {
		t.Fatalf("drop function is missing value-specific release op: %#v", fn.Ops)
	}
	for _, fact := range fn.Facts {
		if fact.Kind == FactPureCall || fact.Kind == FactNoMemWrite {
			t.Fatalf("drop function retained invalid effect fact %s: %#v", fact.Kind, fn.Facts)
		}
	}
}

func TestDropReleaseFactsPropagateToCaller(t *testing.T) {
	checked := checkedProgram(t, `
func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0

func relay(isl: consume island) -> Int:
    return dispose(isl)

func main() -> Int:
    return 0
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	fn := findPLIRFunction(t, prog, "relay")
	for _, fact := range fn.Facts {
		if fact.Kind == FactPureCall || fact.Kind == FactNoMemWrite {
			t.Fatalf("release caller retained invalid effect fact %s: %#v", fact.Kind, fn.Facts)
		}
	}
}

func TestDropReleaseFactsPropagateAcrossModules(t *testing.T) {
	prog := cleanupPlanWorldProgram(t, map[string]string{
		"lib/memory.tetra": `
module lib.memory

pub func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0
`,
		"app/main.tetra": `
module app.main
import lib.memory as memory

func relay(isl: consume island) -> Int:
    return memory.dispose(isl)

func main() -> Int:
    return 0
`,
	})
	fn := cleanupFindFunction(t, prog, "app.main.relay")
	for _, fact := range fn.Facts {
		if fact.Kind == FactPureCall || fact.Kind == FactNoMemWrite {
			t.Fatalf("cross-module release caller retained fact %s: %#v", fact.Kind, fn.Facts)
		}
	}
}

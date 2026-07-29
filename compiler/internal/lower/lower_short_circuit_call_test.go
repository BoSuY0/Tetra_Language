package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func TestCallArgumentsSpillBeforeShortCircuitControlFlow(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func combine(a: Int, b: Int, c: Int, d: Int, e: Int, f: Bool) -> Int:
    if f:
        return a + b + c + d + e
    return 0

func merge(left: Bool, right: Bool) -> Int:
    return combine(1, 2, 3, 4, 5, left || right)

func main() -> Int:
    return merge(false, true)
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	lowered, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	merge := findIRFuncByName(t, lowered.Funcs, "merge")
	firstBranch := -1
	lastLabel := -1
	callIndex := -1
	storesBeforeBranch := 0
	for index, instr := range merge.Instrs {
		if instr.Kind == ir.IRJmpIfZero && firstBranch < 0 {
			firstBranch = index
		}
		if instr.Kind == ir.IRLabel {
			lastLabel = index
		}
		if instr.Kind == ir.IRCall && instr.Name == "combine" {
			callIndex = index
			break
		}
		if firstBranch < 0 && instr.Kind == ir.IRStoreLocal {
			storesBeforeBranch++
		}
	}
	if firstBranch < 0 || callIndex < 0 || lastLabel < firstBranch || storesBeforeBranch < 5 {
		t.Fatalf("short-circuit call arguments were not spilled: %#v", merge.Instrs)
	}
	loadsAfterLabel := 0
	for _, instr := range merge.Instrs[lastLabel+1 : callIndex] {
		if instr.Kind == ir.IRLoadLocal {
			loadsAfterLabel++
		}
	}
	if loadsAfterLabel < 6 {
		t.Fatalf("spilled call arguments were not reloaded after control flow: %#v", merge.Instrs)
	}
}

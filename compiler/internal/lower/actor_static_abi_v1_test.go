package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func TestActorStaticABINeverUsesLegacyLowering(t *testing.T) {
	ast, err := frontend.Parse([]byte(`
func echo(value: ActorRef<Int>) -> ActorRef<Int>:
    return value
func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.Check(ast)
	if err != nil {
		t.Fatal(err)
	}
	_, err = LowerPlannedProgram(checked, nil, Options{})
	if err == nil || !strings.Contains(err.Error(), "ACTV1099") {
		t.Fatalf("new opaque ABI reached legacy plan/lowering: %v", err)
	}
	previous := &ProgramResult{Program: &ir.IRProgram{}}
	_, err = LowerPlannedProgramIncrementalFunctions(
		checked, nil, Options{}, previous, nil, nil,
	)
	if err == nil || !strings.Contains(err.Error(), "ACTV1099") {
		t.Fatalf("incremental reuse bypassed opaque ABI guard: %v", err)
	}
}

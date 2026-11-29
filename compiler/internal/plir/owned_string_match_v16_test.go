package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const ownedStringMatchSourceV16 = `enum Kind:
    case short
    case long
func step(i: Int) -> Int uses alloc, mem:
    var kind: Kind = Kind.short
    if i % 2 == 0:
        kind = Kind.long
    let text: String = match kind:
    case Kind.short:
        "ab".copy()
    case Kind.long:
        "abcd".copy()
    if i % 2 == 0:
        return text.len - 4
    return text.len - 2
func main() -> Int uses alloc, mem:
    return step(0) + step(1)
`

func ownedStringProgramV16(t *testing.T, source string) (*Program, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "owned-string-v16.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return FromCheckedProgram(checked)
}

func ownedStringFunctionV16(t *testing.T, program *Program, name string) Function {
	t.Helper()
	for _, fn := range program.Funcs {
		if fn.Name == name || strings.HasSuffix(fn.Name, "."+name) {
			return fn
		}
	}
	t.Fatalf("function %q missing", name)
	return Function{}
}

// TestOwnedStringMatchLetBirthsOnEveryArmV16 proves a String let initialized
// by a closed match births the let owner once on each arm, and that each arm
// keeps its own copy-loop proof.
func TestOwnedStringMatchLetBirthsOnEveryArmV16(t *testing.T) {
	program, err := ownedStringProgramV16(t, ownedStringMatchSourceV16)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	fn := ownedStringFunctionV16(t, program, "step")
	produced := map[string]bool{}
	outputs := map[string]bool{}
	for _, op := range fn.Ops {
		if op.Kind != OpAllocIntent {
			continue
		}
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				produced[use.BindingID] = true
				outputs[op.Outputs[0]] = true
			}
		}
	}
	if len(produced) != 2 || len(outputs) != 1 || !outputs["alloc_intent:text"] {
		t.Fatalf("String match produces=%v outputs=%v, want two births of text", produced, outputs)
	}
	bound := 0
	for _, binding := range fn.ReleaseBindings {
		if produced[binding.ID] && binding.TypeName == "str" {
			bound++
		}
	}
	if bound != 2 {
		t.Fatalf("String match release bindings = %d, want 2", bound)
	}
	proofs := 0
	for _, guard := range fn.ProofGuards {
		if strings.HasPrefix(guard.ID, "proof:copy-loop:") {
			proofs++
		}
	}
	if proofs != 2 {
		t.Fatalf("String match copy-loop proofs = %d, want 2", proofs)
	}
}

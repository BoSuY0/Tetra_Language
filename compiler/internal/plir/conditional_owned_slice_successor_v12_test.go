package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const conditionalOwnedSliceSuccessorSourceV12 = `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func step(flag: Bool) -> Int uses alloc, mem:
    var value: []u8 = fill()
    if flag:
        value = fill()
    return value.len - 8
func main() -> Int uses alloc, mem:
    return step(true)
`

func conditionalOwnedSliceProgramV12(t *testing.T, explicit bool) *Program {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(conditionalOwnedSliceSuccessorSourceV12),
		"conditional-owned-slice-successor-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     explicit,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func TestConditionalOwnedSliceSuccessorV12(t *testing.T) {
	program := conditionalOwnedSliceProgramV12(t, true)
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	legacy := conditionalOwnedSliceProgramV12(t, false)
	if err := VerifyProgram(legacy); err == nil ||
		!strings.Contains(err.Error(), "is not released on every path") {
		t.Fatalf("default lane verification = %v", err)
	}

	step := findPLIRFunction(t, program, "step")
	changed := false
	for index := range step.Ops {
		op := &step.Ops[index]
		if op.Note != "owned overwrite drops previous value after RHS evaluation" {
			continue
		}
		op.ReleaseUses = nil
		changed = true
		break
	}
	if !changed {
		t.Fatal("conditional overwrite drop was not materialized")
	}
	if err := VerifyProgram(program); err == nil {
		t.Fatal("conditional overwrite without predecessor drop was accepted")
	}
}

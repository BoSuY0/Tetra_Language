package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

// Two exits copy a String into the same return field. The later copy keeps
// its own allocation identity under the field's overwrite name and is the
// field's birth on its own exit, so each exit transfers exactly its own copy.
const aggregateOverwriteReturnCopyV15 = `struct Named:
    name: String
    id: Int
func make(n: Int) -> Named uses alloc, mem:
    if n == 0:
        return Named(name: "abc".copy(), id: 0)
    let inner: Named = make(n - 1)
    return Named(name: inner.name.copy(), id: inner.id + 1)
func main() -> Int uses alloc, mem:
    let rec: Named = make(3)
    return rec.id + rec.name.len - 6
`

func aggregateOverwriteProgramV15(t *testing.T, source string) *Program {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "main.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true})
	if err != nil {
		t.Fatal(err)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("plir: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("verify: %v", err)
	}
	return prog
}

func TestAggregateOverwriteV15ReturnFieldCopyPerExit(t *testing.T) {
	prog := aggregateOverwriteProgramV15(t, aggregateOverwriteReturnCopyV15)
	var fn *Function
	for index := range prog.Funcs {
		if prog.Funcs[index].Name == "make" || strings.HasSuffix(prog.Funcs[index].Name, ".make") {
			fn = &prog.Funcs[index]
		}
	}
	if fn == nil {
		t.Fatal("make not lowered to PLIR")
	}
	byID := map[string]ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		byID[binding.ID] = binding
	}
	var births, transfers []string
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			binding := byID[use.BindingID]
			if binding.TypeName != "str" || !strings.Contains(binding.ValueID, "$return.name") {
				continue
			}
			switch {
			case op.Kind == OpAllocIntent && use.Role == ReleaseUseProduce:
				births = append(births, binding.ValueID)
			case op.Kind == OpReturn && use.Role == ReleaseUseTransfer:
				transfers = append(transfers, binding.ValueID)
			}
		}
	}
	if len(births) != 2 || births[0] != "alloc_intent:$return.name" ||
		!strings.HasPrefix(births[1], "alloc_intent:$return.name$overwrite") {
		t.Fatalf("return field copy births = %v", births)
	}
	if len(transfers) != 2 || transfers[0] != births[0] || transfers[1] != births[1] {
		t.Fatalf("return transfers = %v, want the births %v", transfers, births)
	}
}

// A single exit keeps the field path itself as the copy's birth.
func TestAggregateOverwriteV15SingleExitCopyKeepsFieldPath(t *testing.T) {
	prog := aggregateOverwriteProgramV15(t, `struct Named:
    name: String
func make() -> Named uses alloc, mem:
    return Named(name: "abc".copy())
func main() -> Int uses alloc, mem:
    let rec: Named = make()
    return rec.name.len - 3
`)
	for _, fn := range prog.Funcs {
		for _, value := range fn.Values {
			if strings.Contains(value.ID, "$overwrite") {
				t.Fatalf("%s stages %s", fn.Name, value.ID)
			}
		}
	}
}

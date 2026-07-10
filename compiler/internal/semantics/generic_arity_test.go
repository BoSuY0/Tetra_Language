package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestCheckedGenericSignatureUsesDeclarationTypeParameterCount(t *testing.T) {
	file, err := frontend.ParseFile([]byte(`module app.main

func choose<T, U>(left: T, right: U) -> T:
    return left

func main() -> Int:
    return 0
`), "app/main.t4")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &module.World{
		EntryModule: "app.main",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"app.main": file},
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	sig := checked.FuncSigs["app.main.choose"]
	if !sig.Generic || sig.GenericArity != 2 {
		t.Fatalf("checked generic signature = %#v, want arity 2", sig)
	}
	contract, err := ProjectFunctionContractV1("app.main.choose", sig)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	if contract.GenericArity != 2 {
		t.Fatalf("contract GenericArity = %d, want 2", contract.GenericArity)
	}
}

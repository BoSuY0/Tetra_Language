package compiler_test

import (
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
)

func TestActorStateCleanupLoweringUsesTypedAggregateSlotsAndExactObjectClosure(t *testing.T) {
	prog, err := compiler.Parse([]byte(`
struct Pair:
    left: Int
    right: Int

actor Worker:
    var pair: Pair = Pair(left: 1, right: 2)
    func run() -> Int:
        pair = Pair(left: 3, right: 4)
        return pair.right

func main() -> Int
uses actors:
    let _peer: actor = core.spawn("Worker.run")
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.Check(prog)
	if err != nil {
		t.Fatal(err)
	}
	lowered, err := compiler.Lower(checked)
	if err != nil {
		t.Fatal(err)
	}
	stateCalls := 0
	stores := 0
	for _, fn := range lowered.Funcs {
		for _, instruction := range fn.Instrs {
			if instruction.Name != "__tetra_actor_state_load" &&
				instruction.Name != "__tetra_actor_state_store" {
				continue
			}
			stateCalls++
			if instruction.Name == "__tetra_actor_state_store" {
				stores++
			}
			if instruction.RequirementUses&ir.IRRequirementActorTaskOperation == 0 {
				t.Fatalf("Actor state call lacks Actor Runtime requirement: %#v", instruction)
			}
		}
	}
	if stateCalls < 3 || stores < 2 {
		t.Fatalf("Actor aggregate state calls = %d, stores = %d", stateCalls, stores)
	}
	profile, err := tobj.DeriveObjectRequirementsV1("linux-x64", lowered.Funcs)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []tobj.ObjectContractKindV1{
		tobj.ObjectContractActorRuntimeIntegratedV1,
		tobj.ObjectContractActorTaskCompositeLayoutV1,
		tobj.ObjectContractKernelCombinedV1,
		tobj.ObjectContractActorEntryABIV1,
		tobj.ObjectContractActorStructuredScopeV1,
	} {
		if !profile.HasRow(kind) {
			t.Fatalf("Actor state TOBJ closure lacks row %d: %#v", kind, profile)
		}
	}
}

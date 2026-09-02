package compiler_test

import (
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/semantics"
)

func TestTaskScopeAndTaskCarryHiddenAffineLifetimeMetadata(t *testing.T) {
	program, err := compiler.Parse([]byte(`
struct Failure:
    code: Int

func inspect(scope: borrow TaskScope, task: consume Task<Failure>) -> Int:
    return 0

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	scope := checked.Types["TaskScope"]
	task := checked.Types["Task<Failure>"]
	if scope == nil || task == nil || !scope.Affine || !task.Affine ||
		scope.HiddenLifetimeParams != 1 || task.HiddenLifetimeParams != 1 ||
		scope.ScopeSubordinate || !task.ScopeSubordinate ||
		scope.ActorSendable || task.ActorSendable {
		t.Fatalf("scope/task metadata = %#v / %#v", scope, task)
	}
}

func TestTaskLifetimeRejectsCrossScopeAndErasure(t *testing.T) {
	first, _ := semantics.NewStructuredScopeIdentityV1("$scope.1", "main", 1)
	second, _ := semantics.NewStructuredScopeIdentityV1("$scope.2", "main", 2)
	task, _ := semantics.NewStructuredTaskIdentityV1(first, 3)
	err := semantics.ValidateStructuredScopeUseV1(semantics.StructuredScopeUseV1{
		Operation:       semantics.StructuredScopePollV1,
		Scope:           second,
		Task:            &task,
		DeclaredEffects: []string{"tasks"},
	})
	if err == nil || !strings.Contains(err.Error(), "different scope") {
		t.Fatalf("cross-scope error = %v", err)
	}
	second.Lifetime = ""
	err = semantics.ValidateStructuredScopeUseV1(semantics.StructuredScopeUseV1{
		Operation:       semantics.StructuredScopeCheckpointV1,
		Scope:           second,
		DeclaredEffects: []string{"tasks"},
	})
	if err == nil || !strings.Contains(err.Error(), "erased") {
		t.Fatalf("erased lifetime error = %v", err)
	}
}

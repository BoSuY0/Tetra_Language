package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	semanticspolicy "tetra_language/compiler/internal/semantics/policy"
)

func TestStructuredScopeHiddenLifetimeAndEffects(t *testing.T) {
	scope, err := NewStructuredScopeIdentityV1("$scope.1", "main", 7)
	if err != nil {
		t.Fatalf("NewStructuredScopeIdentityV1: %v", err)
	}
	task, err := NewStructuredTaskIdentityV1(scope, 11)
	if err != nil {
		t.Fatalf("NewStructuredTaskIdentityV1: %v", err)
	}
	if err := ValidateStructuredScopeUseV1(StructuredScopeUseV1{
		Operation: StructuredScopeJoinUntilV1,
		Scope:     scope, Task: &task, DeclaredEffects: []string{"runtime", "tasks"},
	}); err != nil {
		t.Fatalf("ValidateStructuredScopeUseV1: %v", err)
	}
	normalized, err := semanticspolicy.NormalizeEffects(
		[]string{"effects.concurrent"}, frontend.Position{}, nil,
	)
	if err != nil || len(normalized) != 2 || normalized[0] != "actors" || normalized[1] != "tasks" {
		t.Fatalf("effects.concurrent = %#v, %v", normalized, err)
	}

	scopeType := opaqueActorTaskTypeInfoV1("TaskScope", "TaskScope", nil)
	taskType := opaqueActorTaskTypeInfoV1("Task<E>", "Task", []string{"E"})
	if scopeType.HiddenLifetimeParams != 1 || scopeType.ScopeSubordinate ||
		taskType.HiddenLifetimeParams != 1 || !taskType.ScopeSubordinate ||
		!scopeType.Affine || !taskType.Affine || scopeType.ActorSendable || taskType.ActorSendable {
		t.Fatalf("structured type metadata = scope %#v task %#v", scopeType, taskType)
	}
}

func TestStructuredScopeRejectsEscapeReparentTLSAndCrossScopeTask(t *testing.T) {
	scope, _ := NewStructuredScopeIdentityV1("$scope.1", "owner", 1)
	other, _ := NewStructuredScopeIdentityV1("$scope.2", "owner", 2)
	task, _ := NewStructuredTaskIdentityV1(other, 3)
	cases := []struct {
		name string
		use  StructuredScopeUseV1
		want string
	}{
		{
			"escape",
			StructuredScopeUseV1{Operation: StructuredScopePollV1, Scope: scope, Escapes: true},
			"escapes",
		},
		{
			"detach",
			StructuredScopeUseV1{Operation: StructuredScopePollV1, Scope: scope, Detached: true},
			"detached",
		},
		{
			"tls",
			StructuredScopeUseV1{
				Operation: StructuredScopePollV1, Scope: scope, UsesCurrentTLS: true,
			},
			"TLS",
		},
		{
			"reparent",
			StructuredScopeUseV1{
				Operation: StructuredScopePollV1, Scope: scope, Reparented: true,
			},
			"reparenting",
		},
		{
			"cross-scope",
			StructuredScopeUseV1{
				Operation: StructuredScopePollV1,
				Scope:     scope, Task: &task, DeclaredEffects: []string{"tasks"},
			},
			"different scope",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateStructuredScopeUseV1(tc.use)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestStructuredScopeRejectsStaleAndMissingTaskEffect(t *testing.T) {
	scope, _ := NewStructuredScopeIdentityV1("$scope.1", "owner", 1)
	stale := scope
	stale.Active = false
	if err := ValidateStructuredScopeUseV1(StructuredScopeUseV1{
		Operation: StructuredScopeCheckpointV1, Scope: stale, DeclaredEffects: []string{"tasks"},
	}); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("stale error = %v", err)
	}
	if err := ValidateStructuredScopeUseV1(StructuredScopeUseV1{
		Operation: StructuredScopeFinishV1, Scope: scope, DeclaredEffects: []string{"runtime"},
	}); err == nil || !strings.Contains(err.Error(), "requires effect tasks") {
		t.Fatalf("effect error = %v", err)
	}
}

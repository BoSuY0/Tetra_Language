package semantics

import (
	"fmt"
	"sort"
)

const (
	StructuredScopeSourceAPISchemaV1 = "tetra.actor.language.source-api.v1"
	StructuredScopeSourceAPIDigestV1 = "fef7f0078340c658d53312ce1fbc96fe" +
		"48bfb09e9e1fc390f6ca85d04cf41301"
)

type StructuredScopeHandleKindV1 string

const (
	StructuredScopeHandleScopeV1 StructuredScopeHandleKindV1 = "TaskScope"
	StructuredScopeHandleTaskV1  StructuredScopeHandleKindV1 = "Task"
)

type StructuredScopeOperationV1 string

const (
	StructuredScopeOpenV1       StructuredScopeOperationV1 = "task_scope_open"
	StructuredScopeOpenUntilV1  StructuredScopeOperationV1 = "task_scope_open_until"
	StructuredScopeOpenChildV1  StructuredScopeOperationV1 = "task_scope_open_child"
	StructuredScopeCancelV1     StructuredScopeOperationV1 = "task_scope_cancel"
	StructuredScopeCheckpointV1 StructuredScopeOperationV1 = "task_scope_checkpoint"
	StructuredScopeFinishV1     StructuredScopeOperationV1 = "task_scope_finish"
	StructuredScopeSpawnV1      StructuredScopeOperationV1 = "task_spawn_with_payload"
	StructuredScopeJoinV1       StructuredScopeOperationV1 = "task_join"
	StructuredScopeJoinUntilV1  StructuredScopeOperationV1 = "task_join_until"
	StructuredScopePollV1       StructuredScopeOperationV1 = "task_poll"
	StructuredScopeTaskCancelV1 StructuredScopeOperationV1 = "task_cancel"
	StructuredScopeTaskDropV1   StructuredScopeOperationV1 = "generated_Task_drop"
)

// StructuredScopeHandleIdentityV1 is compiler metadata. Lifetime is a fresh,
// hidden identity, not a source type argument or a runtime TLS lookup.
type StructuredScopeHandleIdentityV1 struct {
	Kind           StructuredScopeHandleKindV1
	Lifetime       string
	Owner          string
	ScopeOwner     string
	FullGeneration uint64
	Active         bool
}

type StructuredScopeUseV1 struct {
	Operation       StructuredScopeOperationV1
	Scope           StructuredScopeHandleIdentityV1
	Task            *StructuredScopeHandleIdentityV1
	Parent          *StructuredScopeHandleIdentityV1
	DeclaredEffects []string
	Escapes         bool
	Detached        bool
	UsesCurrentTLS  bool
	Reparented      bool
}

func NewStructuredScopeIdentityV1(
	lifetime string,
	owner string,
	generation uint64,
) (StructuredScopeHandleIdentityV1, error) {
	identity := StructuredScopeHandleIdentityV1{
		Kind: StructuredScopeHandleScopeV1, Lifetime: lifetime, Owner: owner,
		ScopeOwner: owner, FullGeneration: generation, Active: true,
	}
	if err := validateStructuredScopeHandleV1(identity); err != nil {
		return StructuredScopeHandleIdentityV1{}, err
	}
	return identity, nil
}

func NewStructuredTaskIdentityV1(
	scope StructuredScopeHandleIdentityV1,
	generation uint64,
) (StructuredScopeHandleIdentityV1, error) {
	if err := validateStructuredScopeHandleV1(scope); err != nil {
		return StructuredScopeHandleIdentityV1{}, err
	}
	if scope.Kind != StructuredScopeHandleScopeV1 {
		return StructuredScopeHandleIdentityV1{}, fmt.Errorf(
			"structured scope: task parent is not a TaskScope",
		)
	}
	identity := StructuredScopeHandleIdentityV1{
		Kind: StructuredScopeHandleTaskV1, Lifetime: scope.Lifetime,
		Owner: scope.Owner, ScopeOwner: scope.Owner,
		FullGeneration: generation, Active: true,
	}
	if err := validateStructuredScopeHandleV1(identity); err != nil {
		return StructuredScopeHandleIdentityV1{}, err
	}
	return identity, nil
}

func ValidateStructuredScopeUseV1(use StructuredScopeUseV1) error {
	if use.UsesCurrentTLS {
		return fmt.Errorf("structured scope: ambient current-scope TLS is forbidden")
	}
	if use.Detached {
		return fmt.Errorf("structured scope: detached Task is forbidden")
	}
	if use.Escapes {
		return fmt.Errorf("structured scope: hidden lifetime escapes its lexical owner")
	}
	if use.Reparented {
		return fmt.Errorf("structured scope: Task or child scope reparenting is forbidden")
	}
	if err := validateStructuredScopeHandleV1(use.Scope); err != nil {
		return err
	}
	if use.Scope.Kind != StructuredScopeHandleScopeV1 {
		return fmt.Errorf("structured scope: operation scope is not a TaskScope")
	}
	if use.Parent != nil {
		if err := validateStructuredScopeHandleV1(*use.Parent); err != nil {
			return err
		}
		if use.Parent.Kind != StructuredScopeHandleScopeV1 ||
			use.Parent.Owner != use.Scope.Owner {
			return fmt.Errorf("structured scope: child scope has a foreign parent owner")
		}
		if use.Parent.Lifetime == use.Scope.Lifetime {
			return fmt.Errorf("structured scope: child lifetime is not fresh")
		}
	}
	if use.Task != nil {
		if err := validateStructuredScopeHandleV1(*use.Task); err != nil {
			return err
		}
		if use.Task.Kind != StructuredScopeHandleTaskV1 ||
			use.Task.Lifetime != use.Scope.Lifetime ||
			use.Task.ScopeOwner != use.Scope.Owner {
			return fmt.Errorf("structured scope: Task belongs to a different scope or owner")
		}
	}
	if err := ValidateStructuredScopeEffectsV1(use.Operation, use.DeclaredEffects); err != nil {
		return err
	}
	return nil
}

func validateStructuredScopeHandleV1(identity StructuredScopeHandleIdentityV1) error {
	if identity.Kind != StructuredScopeHandleScopeV1 &&
		identity.Kind != StructuredScopeHandleTaskV1 {
		return fmt.Errorf("structured scope: unknown handle kind %q", identity.Kind)
	}
	if identity.Lifetime == "" {
		return fmt.Errorf("structured scope: hidden lifetime is erased")
	}
	if identity.Owner == "" || identity.ScopeOwner == "" {
		return fmt.Errorf("structured scope: lexical owner is missing")
	}
	if identity.FullGeneration == 0 || !identity.Active {
		return fmt.Errorf("structured scope: stale handle generation")
	}
	return nil
}

func StructuredScopeEffectsV1(operation StructuredScopeOperationV1) ([]string, error) {
	var effects []string
	switch operation {
	case StructuredScopeOpenV1, StructuredScopeOpenUntilV1,
		StructuredScopeOpenChildV1, StructuredScopeCancelV1,
		StructuredScopeFinishV1, StructuredScopeJoinV1,
		StructuredScopeJoinUntilV1, StructuredScopeTaskCancelV1,
		StructuredScopeTaskDropV1:
		effects = []string{"runtime", "tasks"}
	case StructuredScopeSpawnV1:
		effects = []string{"alloc", "tasks"}
	case StructuredScopeCheckpointV1, StructuredScopePollV1:
		effects = []string{"tasks"}
	default:
		return nil, fmt.Errorf("structured scope: unknown operation %q", operation)
	}
	sort.Strings(effects)
	return effects, nil
}

func ValidateStructuredScopeEffectsV1(
	operation StructuredScopeOperationV1,
	declared []string,
) error {
	required, err := StructuredScopeEffectsV1(operation)
	if err != nil {
		return err
	}
	have := make(map[string]struct{}, len(declared))
	for _, effect := range declared {
		have[effect] = struct{}{}
	}
	for _, effect := range required {
		if _, ok := have[effect]; !ok {
			return fmt.Errorf(
				"structured scope: %s requires effect %s",
				operation,
				effect,
			)
		}
	}
	return nil
}

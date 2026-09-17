package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

type actorResultCaseV1 struct {
	name     string
	payloads []string
}

type actorResultDefinitionV1 struct {
	arity int
	cases []actorResultCaseV1
}

// This table is the source sum-type contract. Its logical enum ordinals and
// slots are not the frozen physical call/result headers in runtimeabi.
var actorResultDefinitionsV1 = map[string]actorResultDefinitionV1{
	"ActorSpawnFailure": {0, []actorResultCaseV1{
		{"actor_limit", nil}, {"state_too_large", nil}, {"invalid", nil},
		{"resource_exhausted", nil}, {"runtime_error", nil},
	}},
	"ActorSpawnResult": {2, []actorResultCaseV1{
		{"spawned", []string{"ActorRef<$1>"}},
		{"failed", []string{"ActorSpawnFailure", "i32", "$0"}},
	}},
	"ReceiveResult": {1, []actorResultCaseV1{
		{"received", []string{"$0"}}, {"canceled", nil}, {"shutdown", nil}, {"timed_out", nil},
	}},
	"SendFailure": {0, []actorResultCaseV1{
		{"mailbox_full", nil}, {"message_too_large", nil}, {"target_exited", nil},
		{"invalid", nil}, {"stale", nil}, {"protocol_mismatch", nil},
		{"resource_exhausted", nil}, {"runtime_error", nil}, {"canceled", nil}, {"shutdown", nil},
	}},
	"SendResult": {1, []actorResultCaseV1{
		{"sent", nil}, {"not_sent", []string{"SendFailure", "i32", "$0"}},
		{"delivery_indeterminate", []string{"$0"}},
	}},
	"TaskScopeOpenFailure": {0, []actorResultCaseV1{
		{"owner_scope_limit", nil}, {"scope_closed", nil}, {"tree_descendant_limit", nil},
		{"depth_limit", nil}, {"deadline_elapsed", nil},
	}},
	"TaskCancelCause": {0, []actorResultCaseV1{
		{"requested", nil}, {"deadline", nil}, {"handle_dropped", nil}, {"parent_unwind", nil},
		{"parent_canceled", nil}, {"parent_exit", nil}, {"runtime_shutdown", nil},
	}},
	"TaskCancelRequestResult": {0, []actorResultCaseV1{
		{"requested", nil}, {"already_requested", []string{"TaskCancelCause"}},
		{"already_drained", nil},
	}},
	"TaskCheckpoint": {0, []actorResultCaseV1{
		{"active", nil}, {"canceled", []string{"TaskCancelCause"}},
	}},
	"TaskScopeExit": {0, []actorResultCaseV1{
		{"drained", nil}, {"canceled", []string{"TaskCancelCause"}},
	}},
	"TaskSpawnFailure": {0, []actorResultCaseV1{
		{"task_limit", nil}, {"payload_too_large", nil}, {"result_too_large", nil},
		{"scope_closed", nil}, {"scope_child_limit", nil}, {"scope_tree_limit", nil},
		{"scope_depth_limit", nil}, {"resource_exhausted", nil}, {"runtime_error", nil},
	}},
	"TaskResult": {1, []actorResultCaseV1{
		{"success", []string{"i32"}}, {"error", []string{"i32", "$0"}},
		{"canceled", []string{"TaskCancelCause"}},
	}},
	"TaskTransferFailure": {0, []actorResultCaseV1{
		{"destination_budget", nil}, {"destination_busy", nil},
	}},
	// These names are reserved now, but cannot be instantiated without the
	// compiler's hidden scope lifetime. Do not substitute an unscoped handle.
	"TaskScopeOpenResult":    {-1, nil},
	"TaskPayloadSpawnResult": {-1, nil},
	"TaskJoinResult":         {-1, nil},
	"TaskJoinUntilResult":    {-1, nil},
	"TaskPollResult":         {-1, nil},
}

func buildActorResultTypeV1(
	name string, build func(string) (*TypeInfo, error),
) (*TypeInfo, bool, error) {
	base, args, ok := actorPreludeApplicationV1(name)
	definition, known := actorResultDefinitionsV1[base]
	if !ok || !known || definition.arity < 0 {
		return nil, false, nil
	}
	for _, arg := range args {
		if _, err := build(arg); err != nil {
			return nil, true, err
		}
	}
	info := &TypeInfo{
		Name: name, Kind: TypeEnum, Public: true, UserConstructible: true,
		ActorResultName: base, TypeArguments: args, CaseMap: map[string]EnumCaseInfo{},
	}
	maxPayload := 0
	for ordinal, declaration := range definition.cases {
		row := EnumCaseInfo{Name: declaration.name, Ordinal: int32(ordinal)}
		// The source contract explicitly assigns cancellation causes 1..7.
		// Zero is reserved and must not become a source cancellation cause.
		if base == "TaskCancelCause" {
			row.Ordinal++
		}
		for _, payload := range declaration.payloads {
			for i, arg := range args {
				payload = strings.ReplaceAll(payload, fmt.Sprintf("$%d", i), arg)
			}
			child, err := build(payload)
			if err != nil {
				return nil, true, err
			}
			row.PayloadTypes = append(row.PayloadTypes, payload)
			row.PayloadSlots = append(row.PayloadSlots, child.SlotCount)
			row.SlotCount += child.SlotCount
		}
		info.EnumCases = append(info.EnumCases, row)
		info.CaseMap[row.Name] = row
		if row.SlotCount > maxPayload {
			maxPayload = row.SlotCount
		}
	}
	info.SlotCount = 1 + maxPayload
	return info, true, nil
}

// A typed owner is explicit syntax. It must never disappear into a nongeneric
// enum, variable field, or function namespace during name resolution.
func resolveActorResultOwnerV1(
	owner *frontend.TypeRef, fallback frontend.TypeRef,
	types map[string]*TypeInfo, module string, imports map[string]string,
) (string, error) {
	ref := fallback
	if owner != nil {
		ref = *owner
		base := ref.Name
		if parsed, _, ok := actorPreludeApplicationV1(base); ok {
			base = parsed
		}
		if _, supported := actorResultDefinitionsV1[base]; !supported {
			return "", fmt.Errorf("%s: ACTV1004: '%s' is not a generic result enum owner",
				frontend.FormatPos(ref.At), ref.Name)
		}
	}
	name, err := resolveTypeName(&ref, module, imports)
	if err != nil {
		return "", err
	}
	base, _, ok := actorPreludeApplicationV1(name)
	if _, owned := actorResultDefinitionsV1[base]; ok && owned {
		if _, err := ensureTypeInfo(name, types); err != nil {
			return "", err
		}
	}
	return name, nil
}

func actorGenericOwnerV1(expr frontend.Expr) *frontend.TypeRef {
	switch e := expr.(type) {
	case *frontend.CallExpr:
		return e.TypeOwner
	case *frontend.FieldAccessExpr:
		return e.TypeOwner
	case *frontend.EnumCasePatternExpr:
		return e.TypeOwner
	}
	return nil
}

func cloneActorGenericOwnerV1(owner *frontend.TypeRef, subst map[string]string) *frontend.TypeRef {
	if owner == nil {
		return nil
	}
	clone := substituteTypeRef(*owner, subst)
	return &clone
}

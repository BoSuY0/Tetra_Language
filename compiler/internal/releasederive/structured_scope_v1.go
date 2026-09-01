package releasederive

import "fmt"

type StructuredScopeExitPathV1 string

const (
	StructuredScopeExitNormalV1          StructuredScopeExitPathV1 = "normal"
	StructuredScopeExitParentV1          StructuredScopeExitPathV1 = "parent_exit"
	StructuredScopeExitUnwindV1          StructuredScopeExitPathV1 = "unwind"
	StructuredScopeExitCancelV1          StructuredScopeExitPathV1 = "cancel"
	StructuredScopeExitRuntimeShutdownV1 StructuredScopeExitPathV1 = "runtime_shutdown"
	StructuredScopeExitHandleDropV1      StructuredScopeExitPathV1 = "handle_drop"
)

type StructuredScopeCleanupActionV1 string
type cleanupActionV1 = StructuredScopeCleanupActionV1

const (
	StructuredScopeCleanupRequestCancelV1 cleanupActionV1 = "request_cancel_first_cause_wins"
	StructuredScopeCleanupDrainChildrenV1 cleanupActionV1 = "drain_child_scopes_and_tasks"
	StructuredScopeCleanupDropResultsV1   cleanupActionV1 = "drop_unobserved_terminal_results"
	StructuredScopeCleanupFinishScopeV1   cleanupActionV1 = "finish_scope"
	StructuredScopeCleanupInvalidateV1    cleanupActionV1 = "invalidate_hidden_lifetime"
)

type StructuredScopeCleanupPlanV1 struct {
	ExitPath StructuredScopeExitPathV1
	Actions  []StructuredScopeCleanupActionV1
}

// DeriveStructuredScopeCleanupV1 produces the mandatory no-throw cleanup for
// every lexical scope exit. Abnormal paths request cancellation before drain;
// normal exit drains without inventing a cancellation cause.
func DeriveStructuredScopeCleanupV1(
	exit StructuredScopeExitPathV1,
) (StructuredScopeCleanupPlanV1, error) {
	actions := make([]StructuredScopeCleanupActionV1, 0, 5)
	switch exit {
	case StructuredScopeExitNormalV1:
	case StructuredScopeExitParentV1, StructuredScopeExitUnwindV1,
		StructuredScopeExitCancelV1, StructuredScopeExitRuntimeShutdownV1,
		StructuredScopeExitHandleDropV1:
		actions = append(actions, StructuredScopeCleanupRequestCancelV1)
	default:
		return StructuredScopeCleanupPlanV1{}, fmt.Errorf(
			"structured scope cleanup: unknown exit path %q",
			exit,
		)
	}
	actions = append(
		actions,
		StructuredScopeCleanupDrainChildrenV1,
		StructuredScopeCleanupDropResultsV1,
		StructuredScopeCleanupFinishScopeV1,
		StructuredScopeCleanupInvalidateV1,
	)
	plan := StructuredScopeCleanupPlanV1{ExitPath: exit, Actions: actions}
	if err := ValidateStructuredScopeCleanupV1(plan); err != nil {
		return StructuredScopeCleanupPlanV1{}, err
	}
	return plan, nil
}

func ValidateStructuredScopeCleanupV1(plan StructuredScopeCleanupPlanV1) error {
	want, err := expectedStructuredScopeCleanupActionsV1(plan.ExitPath)
	if err != nil {
		return err
	}
	if len(plan.Actions) != len(want) {
		return fmt.Errorf("structured scope cleanup: incomplete cleanup action set")
	}
	for index := range want {
		if plan.Actions[index] != want[index] {
			return fmt.Errorf(
				"structured scope cleanup: action %d is %q, want %q",
				index,
				plan.Actions[index],
				want[index],
			)
		}
	}
	return nil
}

func expectedStructuredScopeCleanupActionsV1(
	exit StructuredScopeExitPathV1,
) ([]StructuredScopeCleanupActionV1, error) {
	base := []StructuredScopeCleanupActionV1{
		StructuredScopeCleanupDrainChildrenV1,
		StructuredScopeCleanupDropResultsV1,
		StructuredScopeCleanupFinishScopeV1,
		StructuredScopeCleanupInvalidateV1,
	}
	switch exit {
	case StructuredScopeExitNormalV1:
		return base, nil
	case StructuredScopeExitParentV1, StructuredScopeExitUnwindV1,
		StructuredScopeExitCancelV1, StructuredScopeExitRuntimeShutdownV1,
		StructuredScopeExitHandleDropV1:
		return append([]StructuredScopeCleanupActionV1{
			StructuredScopeCleanupRequestCancelV1,
		}, base...), nil
	default:
		return nil, fmt.Errorf("structured scope cleanup: unknown exit path %q", exit)
	}
}

package actors

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func checkedProgramWithDroppedCall(name string) *semantics.CheckedProgram {
	return &semantics.CheckedProgram{
		MainName: "main",
		Funcs: []semantics.CheckedFunc{{
			Name: "main",
			Decl: &frontend.FuncDecl{Body: []frontend.Stmt{
				&frontend.DropStmt{Value: &frontend.CallExpr{
					At:   frontend.Position{Line: 3, Col: 5},
					Name: name,
					Args: []frontend.Expr{
						&frontend.StringLitExpr{Value: []byte("worker")},
					},
				}},
			}},
		}},
	}
}

func TestDropStmtTraversesActorAndTaskRuntimeCalls(t *testing.T) {
	tests := []struct {
		name    string
		call    string
		collect func(*semantics.CheckedProgram) bool
	}{
		{
			name: "actor entries",
			call: "core.spawn",
			collect: func(checked *semantics.CheckedProgram) bool {
				used, _, _, err := CollectActorEntries(checked)
				return err == nil && used
			},
		},
		{
			name: "actor runtime",
			call: "core.send",
			collect: func(checked *semantics.CheckedProgram) bool {
				used, _ := CollectActorRuntimeUsagePosition(checked)
				return used
			},
		},
		{
			name: "actor system receive",
			call: "core.actor_recv_system",
			collect: func(checked *semantics.CheckedProgram) bool {
				used, _ := CollectActorSystemReceiveRuntimeUsagePosition(checked)
				return used
			},
		},
		{
			name: "task runtime",
			call: "core.task_spawn_i32",
			collect: func(checked *semantics.CheckedProgram) bool {
				return CollectTaskRuntimeUsage(checked)
			},
		},
		{
			name: "task group runtime",
			call: "core.task_group_open",
			collect: func(checked *semantics.CheckedProgram) bool {
				return CollectTaskGroupRuntimeUsage(checked)
			},
		},
		{
			name: "typed task runtime",
			call: "core.task_spawn_i32_typed",
			collect: func(checked *semantics.CheckedProgram) bool {
				used, _ := CollectTypedTaskRuntimeUsage(checked)
				return used
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if !test.collect(checkedProgramWithDroppedCall(test.call)) {
				t.Fatalf("%s was not found inside drop", test.call)
			}
		})
	}
}

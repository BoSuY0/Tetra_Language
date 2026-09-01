package buildruntime

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func runtimeProgramWithDroppedCall(name string) *semantics.CheckedProgram {
	return &semantics.CheckedProgram{
		Funcs: []semantics.CheckedFunc{{
			Name: "main",
			Decl: &frontend.FuncDecl{Body: []frontend.Stmt{
				&frontend.DropStmt{Value: &frontend.CallExpr{
					At:   frontend.Position{Line: 4, Col: 7},
					Name: name,
				}},
			}},
		}},
	}
}

func TestDropStmtTraversesRuntimeUsageCalls(t *testing.T) {
	tests := []struct {
		name    string
		call    string
		collect func(*semantics.CheckedProgram) bool
	}{
		{
			name: "distributed actor",
			call: "core.actor_node_status",
			collect: func(checked *semantics.CheckedProgram) bool {
				used, _ := CollectDistributedActorRuntimeUsagePosition(checked)
				return used
			},
		},
		{
			name: "time",
			call: "core.time_now_ms",
			collect: func(checked *semantics.CheckedProgram) bool {
				return CollectTimeRuntimeUsage(checked)
			},
		},
		{
			name: "filesystem",
			call: "core.fs_exists",
			collect: func(checked *semantics.CheckedProgram) bool {
				return CollectFilesystemRuntimeUsage(checked)
			},
		},
		{
			name: "network",
			call: "core.net_close",
			collect: func(checked *semantics.CheckedProgram) bool {
				return CollectNetRuntimeUsage(checked)
			},
		},
		{
			name: "surface",
			call: "core.surface_open",
			collect: func(checked *semantics.CheckedProgram) bool {
				return CollectSurfaceRuntimeUsage(checked)
			},
		},
		{
			name: "persistent Surface Kernel",
			call: "core.exec_v1_submit",
			collect: func(checked *semantics.CheckedProgram) bool {
				used, _ := CollectSurfacePersistentKernelUsagePosition(checked)
				return used
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if !test.collect(runtimeProgramWithDroppedCall(test.call)) {
				t.Fatalf("%s was not found inside drop", test.call)
			}
		})
	}
}

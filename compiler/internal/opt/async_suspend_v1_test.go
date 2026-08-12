package opt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
)

func TestOptimizerPreservesAuthenticatedAsyncSuspendPoint(t *testing.T) {
	program := asyncOptimizerProgramV1(t)
	pass := p17ContractTestPass("async-proof-noop")
	report, err := NewManager().Run(program, pass)
	if err != nil {
		t.Fatalf("optimizer no-op: %v", err)
	}
	if len(report.Passes) != 1 || !report.Passes[0].VerifiedOutput ||
		!strings.Contains(report.Passes[0].AfterDump, "frame_stores_mem:false") ||
		!strings.Contains(report.Passes[0].AfterDump, "reacquire_mem:true") ||
		!strings.Contains(report.Passes[0].AfterDump, "requirements:0x4") {
		t.Fatalf("async optimizer proof report = %#v", report.Passes)
	}
}

func TestOptimizerRejectsAsyncSuspendProofMutationBeforeOutput(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ir.IRInstr)
	}{
		{
			name: "resume binding reacquisition removed",
			mutate: func(call *ir.IRInstr) {
				call.AsyncSuspendPoint.ResumeReacquiresMemoryBinding = false
			},
		},
		{
			name: "task result requirement removed",
			mutate: func(call *ir.IRInstr) {
				call.RequirementUses &^= ir.IRRequirementTaskResultV1
			},
		},
		{
			name: "physical call identity substituted",
			mutate: func(call *ir.IRInstr) {
				call.CallABIDigest = strings.Repeat("0", len(call.CallABIDigest))
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			program := asyncOptimizerProgramV1(t)
			pass := p17ContractTestPass("mutate-async-proof")
			pass.Run = func(ctx *PassContext) error {
				for function := range ctx.Program.Funcs {
					for index := range ctx.Program.Funcs[function].Instrs {
						call := &ctx.Program.Funcs[function].Instrs[index]
						if call.HasAsyncSuspendPoint {
							tc.mutate(call)
							return nil
						}
					}
				}
				return nil
			}
			_, err := NewManager().Run(program, pass)
			if err == nil || !strings.Contains(err.Error(), "async proof preservation failed") {
				t.Fatalf("optimizer mutation error = %v", err)
			}
		})
	}
}

func TestInlinePassRejectsAsyncSuspendPoint(t *testing.T) {
	program := asyncOptimizerProgramV1(t)
	report, err := NewManager().Run(program, InlineSmallPurePass())
	if err != nil {
		t.Fatalf("inline pass: %v", err)
	}
	for _, decision := range report.Passes[0].Decisions {
		if decision.Action == "not_inlined" && decision.Callee == "worker" &&
			decision.Reason == "async_suspend_point" {
			return
		}
	}
	t.Fatalf("inline decisions lack async proof rejection: %#v", report.Passes[0].Decisions)
}

func asyncOptimizerProgramV1(t *testing.T) *ir.IRProgram {
	t.Helper()
	parsed, err := frontend.Parse([]byte(`
async func worker(value: Int) -> Int
uses mem:
    return value

async func caller(value: Int) -> Int
uses mem:
    return await worker(value)

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("parse async optimizer fixture: %v", err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatalf("check async optimizer fixture: %v", err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{})
	if err != nil {
		t.Fatalf("plan async optimizer fixture: %v", err)
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		lower.Options{Target: "linux-x64"},
	)
	if err != nil {
		t.Fatalf("lower async optimizer fixture: %v", err)
	}
	return result.Program
}

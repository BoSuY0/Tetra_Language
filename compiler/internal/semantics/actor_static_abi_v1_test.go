package semantics

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorStaticABICompilerProjectionMatchesRuntimeContract(t *testing.T) {
	projection := ActorStaticABICompilerProjectionV1()
	if err := ValidateActorStaticABICompilerProjectionV1(projection); err != nil {
		t.Fatalf("validate canonical compiler projection: %v", err)
	}
	if projection.ActorRefSlots != 2 || projection.TaskHandleSlots != 2 ||
		projection.TaskScopeSlots != 2 {
		t.Fatalf("handle slots = %#v", projection)
	}
	if projection.TaskResultSuccessValueType != "i32" ||
		projection.TaskResultErrorValueType != "i32" {
		t.Fatalf("Task result projection = %#v", projection)
	}
	if len(projection.Entries) != 21 || len(projection.Diagnostics) != 13 {
		t.Fatalf(
			"entries=%d diagnostics=%d",
			len(projection.Entries),
			len(projection.Diagnostics),
		)
	}
	if projection.MemoryBindingSource != "authenticated-execution-context" ||
		!projection.HasExplicitMemorySemantics {
		t.Fatalf("Memory projection = %#v", projection)
	}
}

func TestActorStaticABICompilerDiagnosticsRejectBeforeLowering(t *testing.T) {
	tests := []struct {
		name   string
		code   string
		mutate func(*ActorStaticABICompilerProjection)
	}{
		{
			"one-slot ActorRef", DiagnosticCodeActorStaticABIHandle,
			func(p *ActorStaticABICompilerProjection) { p.ActorRefSlots = 1 },
		},
		{
			"one-slot Task", DiagnosticCodeActorStaticABIHandle,
			func(p *ActorStaticABICompilerProjection) { p.TaskHandleSlots = 1 },
		},
		{
			"i64 success", DiagnosticCodeActorStaticABITaskResult,
			func(p *ActorStaticABICompilerProjection) {
				p.TaskResultSuccessValueType = "i64"
			},
		},
		{
			"i64 error", DiagnosticCodeActorStaticABITaskResult,
			func(p *ActorStaticABICompilerProjection) {
				p.TaskResultErrorValueType = "i64"
			},
		},
		{
			"reserved entry ID", DiagnosticCodeActorStaticABIReservedEntry,
			func(p *ActorStaticABICompilerProjection) {
				p.ProgramEntryIDs = append(p.ProgramEntryIDs, 0x2000)
			},
		},
		{
			"source-order identity", DiagnosticCodeActorStaticABISourceOrder,
			func(p *ActorStaticABICompilerProjection) { p.SourceOrderIdentity = true },
		},
		{
			"default Memory", DiagnosticCodeActorStaticABIDefaultMemory,
			func(p *ActorStaticABICompilerProjection) {
				p.MemoryBindingSource = "WorkerLocal.default_domain"
			},
		},
		{
			"missing Memory", DiagnosticCodeActorStaticABIMissingMemory,
			func(p *ActorStaticABICompilerProjection) {
				p.HasExplicitMemorySemantics = false
			},
		},
		{
			"stale diagnostic", DiagnosticCodeActorStaticABIStale,
			func(p *ActorStaticABICompilerProjection) {
				p.Diagnostics[0].Code = "TETRA9999"
			},
		},
		{
			"r15 context", DiagnosticCodeActorStaticABIContext,
			func(p *ActorStaticABICompilerProjection) {
				p.ContextRegisters[0] = "r15"
			},
		},
		{
			"slot allocation", DiagnosticCodeActorStaticABISideEffect,
			func(p *ActorStaticABICompilerProjection) { p.AllocatesActorSlots = true },
		},
		{
			"program assignment", DiagnosticCodeActorStaticABISideEffect,
			func(p *ActorStaticABICompilerProjection) { p.AssignsFinalProgramIDs = true },
		},
		{
			"dispatch emission", DiagnosticCodeActorStaticABISideEffect,
			func(p *ActorStaticABICompilerProjection) { p.EmitsDispatchCode = true },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			projection := CloneActorStaticABICompilerProjectionV1(
				ActorStaticABICompilerProjectionV1(),
			)
			tc.mutate(&projection)
			err := ValidateActorStaticABICompilerProjectionV1(projection)
			if diagnosticCode(err) != tc.code {
				t.Fatalf("diagnostic = %q, %v; want %s", diagnosticCode(err), err, tc.code)
			}
		})
	}
}

func TestTaskResultStaticABIUsesExactI32PayloadAndHeader(t *testing.T) {
	projection := ActorStaticABICompilerProjectionV1()
	contract := runtimeabi.ActorStaticABIContractV1()
	if projection.TaskResultSuccessValueType != "i32" ||
		projection.TaskResultErrorValueType != "i32" ||
		contract.TaskResultHeader.SizeBytes != runtimeabi.TaskResultHeaderSizeV1 ||
		contract.TaskResultHeader.Fields[2].Type != "i32" {
		t.Fatalf("Task result static ABI is not the exact i32 contract")
	}
}

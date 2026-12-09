package memoryfacts_test

import (
	"testing"
	. "tetra_language/compiler/ir/memoryfacts"
	"tetra_language/compiler/ir/plir"
)

func TestMemoryIdealV2UnknownCallbackTargetDoesNotEmitTrustedBorrowFacts(t *testing.T) {
	prog := &plir.Program{Funcs: []plir.Function{{
		Name: "unknownCallback",
		Values: []plir.Value{{
			ID:     "view:callback.arg",
			Kind:   plir.ValueView,
			Type:   "[]u8",
			Source: "test.tetra:4:17",
			Region: "fn:unknownCallback",
			Provenance: plir.Provenance{
				Kind: plir.ProvenanceUnknown,
				Root: "callback_arg",
			},
			Lifetime: plir.Lifetime{
				Birth: "test.tetra:4:17",
				Death: "return",
				Owner: "callback_arg",
			},
			Borrow: plir.BorrowImm,
			Escape: plir.EscapeConservative,
		}},
		Ops: []plir.Operation{
			{
				ID:      "op_callback_arg",
				Kind:    plir.OpCall,
				Source:  "test.tetra:4:17",
				Inputs:  []string{"xs"},
				Outputs: []string{"view:callback.arg"},
				Note:    "unknown callback target contains borrowed view argument",
			},
		},
		Facts: []plir.Fact{
			{
				ID:      "f_unknown",
				Kind:    plir.FactProvenanceUnknown,
				ValueID: "view:callback.arg",
				Source:  "test.tetra:4:17",
				Reason:  "unknown callback target",
			},
			{
				ID:      "f_callback_arg_borrow",
				Kind:    plir.FactBorrowedImm,
				ValueID: "view:callback.arg",
				Source:  "test.tetra:4:17",
				Reason:  "borrow through unknown callback parameter",
			},
		},
	}}}

	graph, err := BuildGraphFromPLIRAndPlan("program", prog, nil)
	if err != nil {
		t.Fatalf("BuildGraphFromPLIRAndPlan: %v", err)
	}
	report := BuildReportFromGraph(graph)
	for _, claim := range []string{"function_value_contains_borrow", "callback_arg_contains_borrow"} {
		if reportHasClaim(report, claim) {
			t.Fatalf(
				"unsafe/unknown callback target emitted trusted claim %q:\n%+v",
				claim,
				report.Rows,
			)
		}
	}
}

func TestMemoryIdealV3ProjectsInterfaceProtocolFacts(t *testing.T) {
	prog := &plir.Program{Funcs: []plir.Function{{
		Name: "borrowCarrierV3",
		Values: []plir.Value{
			{
				ID:     "view:interface.value",
				Kind:   plir.ValueView,
				Type:   "[]u8",
				Source: "test.tetra:5:17",
				Region: "fn:borrowCarrierV3",
				Provenance: plir.Provenance{
					Kind: plir.ProvenanceParam,
					Root: "derived:xs.interface_value",
				},
				Lifetime: plir.Lifetime{
					Birth: "test.tetra:5:17",
					Death: "return",
					Owner: "xs.interface_value",
				},
				Borrow: plir.BorrowImm,
				Escape: plir.EscapeNoEscape,
			},
			{
				ID:     "view:protocol.dispatch",
				Kind:   plir.ValueView,
				Type:   "[]u8",
				Source: "test.tetra:9:17",
				Region: "fn:borrowCarrierV3",
				Provenance: plir.Provenance{
					Kind: plir.ProvenanceParam,
					Root: "derived:ys.protocol_dispatch",
				},
				Lifetime: plir.Lifetime{
					Birth: "test.tetra:9:17",
					Death: "return",
					Owner: "ys.protocol_dispatch",
				},
				Borrow: plir.BorrowImm,
				Escape: plir.EscapeConservative,
			},
			{
				ID:         "param:dst",
				Kind:       plir.ValueParam,
				Type:       "[]u8",
				Source:     "test.tetra:12:13",
				Region:     "fn:borrowCarrierV3",
				Provenance: plir.Provenance{Kind: plir.ProvenanceParam, Root: "dst"},
				Lifetime: plir.Lifetime{
					Birth: "entry",
					Death: "return",
					Owner: "dst",
				},
				Borrow: plir.BorrowMut,
				Escape: plir.EscapeNoEscape,
			},
		},
		Ops: []plir.Operation{
			{
				ID:      "op_interface_value",
				Kind:    plir.OpCall,
				Source:  "test.tetra:5:17",
				Inputs:  []string{"xs"},
				Outputs: []string{"view:interface.value"},
				Note:    "known static interface/protocol value contains borrowed view argument",
			},
			{
				ID:      "op_protocol_dispatch",
				Kind:    plir.OpCall,
				Source:  "test.tetra:9:17",
				Inputs:  []string{"ys"},
				Outputs: []string{"view:protocol.dispatch"},
				Note:    "unknown dynamic protocol dispatch borrow remains conservative",
			},
		},
		Facts: []plir.Fact{
			{
				ID:      "f_interface_borrow",
				Kind:    plir.FactBorrowedImm,
				ValueID: "view:interface.value",
				Source:  "test.tetra:5:17",
				Reason:  "borrow through interface/protocol value with statically known target",
			},
			{
				ID:      "f_protocol_dispatch_borrow",
				Kind:    plir.FactBorrowedImm,
				ValueID: "view:protocol.dispatch",
				Source:  "test.tetra:9:17",
				Reason:  "borrow through unknown dynamic protocol dispatch remains conservative",
			},
			{
				ID:      "f_protocol_dispatch_noalias",
				Kind:    plir.FactNoAlias,
				ValueID: "param:dst",
				Source:  "test.tetra:12:13",
				Reason:  "protocol/interface dispatch cannot produce broad noalias",
			},
		},
	}}}

	graph, err := BuildGraphFromPLIRAndPlan("program", prog, nil)
	if err != nil {
		t.Fatalf("BuildGraphFromPLIRAndPlan: %v", err)
	}
	report := BuildReportFromGraph(graph)
	for _, tc := range []struct {
		claim     string
		validator string
	}{
		{claim: "interface_value_contains_borrow", validator: "interface_borrow_escape_validator"},
		{claim: "protocol_dispatch_borrow_conservative", validator: "protocol_dispatch_borrow_validator"},
		{
			claim:     "protocol_dispatch_noalias_conservative",
			validator: "protocol_dispatch_alias_conservative_validator",
		},
	} {
		row, ok := reportRowByClaim(report, tc.claim)
		if !ok {
			t.Fatalf("memory report missing claim %q:\n%+v", tc.claim, report.Rows)
		}
		if row.ParentFactID == "" || row.OwnerID == "" ||
			row.ValidatorName != tc.validator {
			t.Fatalf(
				"%s row = %+v, want parent, owner, validator %q",
				tc.claim,
				row,
				tc.validator,
			)
		}
	}
	for _, claim := range []string{
		"protocol_dispatch_borrow_conservative",
		"protocol_dispatch_noalias_conservative",
	} {
		row, ok := reportRowByClaim(report, claim)
		if !ok {
			t.Fatalf("missing conservative protocol row %q", claim)
		}
		if row.CostClass != CostConservativeFallback ||
			row.ClaimLevel == ClaimValidated {
			t.Fatalf(
				"%s row = %+v, want conservative fallback and not validated",
				claim,
				row,
			)
		}
	}
}

func TestMemoryIdealV3UnknownDynamicDispatchDoesNotEmitTrustedInterfaceFacts(
	t *testing.T,
) {
	prog := &plir.Program{Funcs: []plir.Function{{
		Name: "unknownProtocolDispatch",
		Values: []plir.Value{{
			ID:     "view:protocol.dispatch",
			Kind:   plir.ValueView,
			Type:   "[]u8",
			Source: "test.tetra:4:17",
			Region: "fn:unknownProtocolDispatch",
			Provenance: plir.Provenance{
				Kind: plir.ProvenanceUnknown,
				Root: "protocol_dispatch",
			},
			Lifetime: plir.Lifetime{
				Birth: "test.tetra:4:17",
				Death: "return",
				Owner: "protocol_dispatch",
			},
			Borrow: plir.BorrowImm,
			Escape: plir.EscapeConservative,
		}},
		Ops: []plir.Operation{
			{
				ID:      "op_protocol_dispatch",
				Kind:    plir.OpCall,
				Source:  "test.tetra:4:17",
				Inputs:  []string{"xs"},
				Outputs: []string{"view:protocol.dispatch"},
				Note:    "unknown dynamic protocol dispatch contains borrowed view argument",
			},
		},
		Facts: []plir.Fact{
			{
				ID:      "f_unknown",
				Kind:    plir.FactProvenanceUnknown,
				ValueID: "view:protocol.dispatch",
				Source:  "test.tetra:4:17",
				Reason:  "unknown dynamic protocol dispatch",
			},
			{
				ID:      "f_protocol_dispatch_borrow",
				Kind:    plir.FactBorrowedImm,
				ValueID: "view:protocol.dispatch",
				Source:  "test.tetra:4:17",
				Reason:  "borrow through unknown dynamic protocol dispatch",
			},
		},
	}}}

	graph, err := BuildGraphFromPLIRAndPlan("program", prog, nil)
	if err != nil {
		t.Fatalf("BuildGraphFromPLIRAndPlan: %v", err)
	}
	report := BuildReportFromGraph(graph)
	if reportHasClaim(report, "interface_value_contains_borrow") {
		t.Fatalf(
			"unknown dynamic dispatch emitted trusted interface claim:\n%+v",
			report.Rows,
		)
	}
}

func TestMemoryIdealV4ProjectsAsyncTaskActorBoundaryFacts(t *testing.T) {
	prog := &plir.Program{Funcs: []plir.Function{{
		Name: "borrowCarrierV4",
		Values: []plir.Value{
			{
				ID:     "view:async.boundary",
				Kind:   plir.ValueView,
				Type:   "[]u8",
				Source: "test.tetra:5:17",
				Region: "fn:borrowCarrierV4",
				Provenance: plir.Provenance{
					Kind: plir.ProvenanceParam,
					Root: "derived:xs.async_boundary",
				},
				Lifetime: plir.Lifetime{
					Birth: "test.tetra:5:17",
					Death: "await",
					Owner: "xs.async_boundary",
				},
				Borrow: plir.BorrowImm,
				Escape: plir.EscapeConservative,
			},
			{
				ID:     "view:task.boundary",
				Kind:   plir.ValueView,
				Type:   "[]u8",
				Source: "test.tetra:9:17",
				Region: "fn:borrowCarrierV4",
				Provenance: plir.Provenance{
					Kind: plir.ProvenanceParam,
					Root: "derived:ys.task_boundary",
				},
				Lifetime: plir.Lifetime{
					Birth: "test.tetra:9:17",
					Death: "task_spawn",
					Owner: "ys.task_boundary",
				},
				Borrow: plir.BorrowImm,
				Escape: plir.EscapeTask,
			},
			{
				ID:     "view:actor.boundary",
				Kind:   plir.ValueView,
				Type:   "[]u8",
				Source: "test.tetra:13:17",
				Region: "fn:borrowCarrierV4",
				Provenance: plir.Provenance{
					Kind: plir.ProvenanceParam,
					Root: "derived:zs.actor_boundary",
				},
				Lifetime: plir.Lifetime{
					Birth: "test.tetra:13:17",
					Death: "send_typed",
					Owner: "zs.actor_boundary",
				},
				Borrow: plir.BorrowImm,
				Escape: plir.EscapeActor,
			},
			{
				ID:         "param:dst",
				Kind:       plir.ValueParam,
				Type:       "[]u8",
				Source:     "test.tetra:17:13",
				Region:     "fn:borrowCarrierV4",
				Provenance: plir.Provenance{Kind: plir.ProvenanceParam, Root: "dst"},
				Lifetime: plir.Lifetime{
					Birth: "entry",
					Death: "return",
					Owner: "dst",
				},
				Borrow: plir.BorrowMut,
				Escape: plir.EscapeNoEscape,
			},
		},
		Ops: []plir.Operation{
			{
				ID:      "op_async_boundary",
				Kind:    plir.OpCall,
				Source:  "test.tetra:5:17",
				Inputs:  []string{"xs"},
				Outputs: []string{"view:async.boundary"},
				Note:    "borrow crosses async/await suspension boundary and remains conservative",
			},
			{
				ID:      "op_task_boundary",
				Kind:    plir.OpCall,
				Source:  "test.tetra:9:17",
				Inputs:  []string{"ys"},
				Outputs: []string{"view:task.boundary"},
				Note:    "borrow crosses task boundary without explicit copy and is rejected",
			},
			{
				ID:      "op_actor_boundary",
				Kind:    plir.OpCall,
				Source:  "test.tetra:13:17",
				Inputs:  []string{"zs"},
				Outputs: []string{"view:actor.boundary"},
				Note:    "borrow crosses actor boundary without explicit copy and is rejected",
			},
		},
		Facts: []plir.Fact{
			{
				ID:      "f_async_boundary_borrow",
				Kind:    plir.FactBorrowedImm,
				ValueID: "view:async.boundary",
				Source:  "test.tetra:5:17",
				Reason:  "borrow crossing async/await suspension boundary",
			},
			{
				ID:      "f_task_boundary_borrow",
				Kind:    plir.FactBorrowedImm,
				ValueID: "view:task.boundary",
				Source:  "test.tetra:9:17",
				Reason:  "borrow crossing task boundary without explicit copy",
			},
			{
				ID:      "f_actor_boundary_borrow",
				Kind:    plir.FactBorrowedImm,
				ValueID: "view:actor.boundary",
				Source:  "test.tetra:13:17",
				Reason:  "borrow crossing actor boundary without explicit copy",
			},
			{
				ID:      "f_boundary_noalias",
				Kind:    plir.FactNoAlias,
				ValueID: "param:dst",
				Source:  "test.tetra:17:13",
				Reason:  "task/actor boundary cannot produce broad noalias",
			},
		},
	}}}

	graph, err := BuildGraphFromPLIRAndPlan("program", prog, nil)
	if err != nil {
		t.Fatalf("BuildGraphFromPLIRAndPlan: %v", err)
	}
	report := BuildReportFromGraph(graph)
	for _, tc := range []struct {
		claim     string
		validator string
	}{
		{claim: "async_boundary_borrow_conservative", validator: "async_boundary_borrow_validator"},
		{claim: "task_boundary_borrow_rejected", validator: "task_boundary_borrow_validator"},
		{claim: "actor_boundary_borrow_rejected", validator: "actor_boundary_borrow_validator"},
		{claim: "boundary_noalias_conservative", validator: "boundary_alias_conservative_validator"},
	} {
		row, ok := reportRowByClaim(report, tc.claim)
		if !ok {
			t.Fatalf("memory report missing claim %q:\n%+v", tc.claim, report.Rows)
		}
		if row.ParentFactID == "" || row.OwnerID == "" ||
			row.ValidatorName != tc.validator {
			t.Fatalf(
				"%s row = %+v, want parent, owner, validator %q",
				tc.claim,
				row,
				tc.validator,
			)
		}
	}
	asyncRow, _ := reportRowByClaim(report, "async_boundary_borrow_conservative")
	if asyncRow.CostClass != CostConservativeFallback ||
		asyncRow.ClaimLevel == ClaimValidated {
		t.Fatalf(
			"async_boundary_borrow_conservative row = %+v, want conservative fallback and not validated",
			asyncRow,
		)
	}
	for _, claim := range []string{"task_boundary_borrow_rejected", "actor_boundary_borrow_rejected"} {
		row, _ := reportRowByClaim(report, claim)
		if row.CostClass != CostUnsupportedRejected || row.ClaimLevel != ClaimRejected {
			t.Fatalf(
				"%s row = %+v, want rejected unsupported boundary fact",
				claim,
				row,
			)
		}
	}
	noalias, _ := reportRowByClaim(report, "boundary_noalias_conservative")
	if noalias.AliasState != AliasInvalidatedByCall ||
		noalias.CostClass != CostConservativeFallback ||
		noalias.ClaimLevel == ClaimValidated {
		t.Fatalf(
			("boundary_noalias_conservative row = %+v, want invalidated-by-" +
				"call conservative fallback and not validated"),
			noalias,
		)
	}
}

func TestMemoryIdealV4UnknownTaskActorTargetDoesNotEmitTrustedBoundaryFacts(
	t *testing.T,
) {
	prog := &plir.Program{Funcs: []plir.Function{{
		Name: "unknownTaskActorBoundary",
		Values: []plir.Value{{
			ID:     "view:task.boundary",
			Kind:   plir.ValueView,
			Type:   "[]u8",
			Source: "test.tetra:4:17",
			Region: "fn:unknownTaskActorBoundary",
			Provenance: plir.Provenance{
				Kind: plir.ProvenanceUnknown,
				Root: "task_boundary",
			},
			Lifetime: plir.Lifetime{
				Birth: "test.tetra:4:17",
				Death: "task_spawn",
				Owner: "task_boundary",
			},
			Borrow: plir.BorrowImm,
			Escape: plir.EscapeConservative,
		}},
		Ops: []plir.Operation{
			{
				ID:      "op_task_boundary",
				Kind:    plir.OpCall,
				Source:  "test.tetra:4:17",
				Inputs:  []string{"xs"},
				Outputs: []string{"view:task.boundary"},
				Note:    "unknown task target contains borrowed view argument",
			},
		},
		Facts: []plir.Fact{
			{
				ID:      "f_unknown",
				Kind:    plir.FactProvenanceUnknown,
				ValueID: "view:task.boundary",
				Source:  "test.tetra:4:17",
				Reason:  "unknown task target",
			},
			{
				ID:      "f_task_boundary_borrow",
				Kind:    plir.FactBorrowedImm,
				ValueID: "view:task.boundary",
				Source:  "test.tetra:4:17",
				Reason:  "borrow through unknown task target",
			},
		},
	}}}

	graph, err := BuildGraphFromPLIRAndPlan("program", prog, nil)
	if err != nil {
		t.Fatalf("BuildGraphFromPLIRAndPlan: %v", err)
	}
	report := BuildReportFromGraph(graph)
	for _, claim := range []string{
		"async_boundary_borrow_conservative",
		"task_boundary_borrow_rejected",
		"actor_boundary_borrow_rejected",
	} {
		if reportHasClaim(report, claim) {
			t.Fatalf(
				"unknown task/actor target emitted boundary claim %q:\n%+v",
				claim,
				report.Rows,
			)
		}
	}
}

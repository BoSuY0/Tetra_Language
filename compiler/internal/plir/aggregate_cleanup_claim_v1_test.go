package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestAggregateClaimRetiresSourceCleanupByBirth(t *testing.T) {
	b, _ := rawAggregateBuilderV1(t)
	if actions := b.cleanupPlan(); len(actions) != 0 {
		for _, op := range b.ops {
			t.Logf("%s kind=%s source=%q callee=%q transfers=%v",
				op.ID, op.Kind, op.Source, op.CallTarget, op.AggregateTransfers)
		}
		t.Fatalf("claimed source allocations retained cleanup: %+v", actions)
	}
}

func TestAggregateClaimCleanupPreservesOtherBirthsAndFrames(t *testing.T) {
	call := &frontend.CallExpr{Name: "dispose", At: frontend.Position{Line: 8, Col: 5}}
	for _, change := range []string{
		"valid", "other-call", "other-source", "not-adjacent", "other-binding", "missing-consume",
	} {
		t.Run(change, func(t *testing.T) {
			b := &builder{ops: []Operation{
				{Kind: OpAggregate, Source: "argument-position",
					ReleaseUses:        []ReleaseUseV1{{Role: ReleaseUseProduce, BindingID: "claim"}},
					AggregateTransfers: []ReleaseAggregateTransferV1{{SourceBindingID: "old"}}},
				{Kind: OpCall, Source: sourceString(call.At), CallTarget: "dispose",
					ReleaseUses: []ReleaseUseV1{{Role: ReleaseUseConsume, BindingID: "claim"}}},
			}}
			switch change {
			case "other-call":
				b.ops[1].CallTarget = "other"
			case "other-source":
				b.ops[1].Source = "other-position"
			case "not-adjacent":
				b.ops = []Operation{b.ops[0], {Kind: OpAssign}, b.ops[1]}
			case "other-binding":
				b.ops[1].ReleaseUses[0].BindingID = "unrelated"
			case "missing-consume":
				b.ops[1].ReleaseUses = nil
			}
			p := cleanupPlanBuilder{builder: b}
			state := cleanupPlanState{owners: []cleanupPlanItem{
				{kind: cleanupKindOwnedValue, ownerPath: "bytes", releaseBindingID: "old"},
				{kind: cleanupKindOwnedValue, ownerPath: "bytes", releaseBindingID: "new"},
			}}
			p.markAggregateClaimTransfersV1(call, &state)
			if len(state.owners) != 2 {
				t.Fatal("claim changed cleanup frame indexes")
			}
			clone := p.cloneState(state)
			clone.claimedBindings["new"] = true
			p.emitCleanupEdge("return", call.At, state, 0, 0, "")
			want := 2
			if change == "valid" {
				want = 1
			}
			if len(p.actions) != want || p.actions[0].ReleaseBindingID != "new" {
				t.Fatalf("claim lost exact birth or branch isolation: %+v", p.actions)
			}
		})
	}
}

func TestAggregateReturnClaimGroupsRetireOnlyAdjacentBirths(t *testing.T) {
	stmt := &frontend.ReturnStmt{At: frontend.Position{Line: 12, Col: 5}}
	pos := sourceString(stmt.At)
	for _, change := range []string{"valid", "interrupted", "different-return"} {
		t.Run(change, func(t *testing.T) {
			b := &builder{ops: []Operation{
				{Kind: OpAggregate, Source: pos,
					AggregateTransfers: []ReleaseAggregateTransferV1{{SourceBindingID: "first"}}},
				{Kind: OpAggregate, Source: pos,
					AggregateTransfers: []ReleaseAggregateTransferV1{{SourceBindingID: "second"}}},
				{Kind: OpReturn, Source: pos},
			}}
			switch change {
			case "interrupted":
				b.ops = []Operation{b.ops[0], b.ops[1], {Kind: OpAssign}, b.ops[2]}
			case "different-return":
				b.ops[2].Source = "other-position"
			}
			p := cleanupPlanBuilder{builder: b}
			state := cleanupPlanState{owners: []cleanupPlanItem{
				{kind: cleanupKindOwnedValue, ownerPath: "a", releaseBindingID: "first"},
				{kind: cleanupKindOwnedValue, ownerPath: "b", releaseBindingID: "second"},
				{kind: cleanupKindOwnedValue, ownerPath: "c", releaseBindingID: "sibling"},
			}}
			p.markAggregateReturnTransfersV1(stmt, &state)
			p.emitCleanupEdge("return", stmt.At, state, 0, 0, "")
			want := 3
			if change == "valid" {
				want = 1
			}
			if len(state.owners) != 3 || len(p.actions) != want ||
				p.actions[0].ReleaseBindingID != "sibling" {
				t.Fatalf("return claims changed unrelated cleanup: %+v", p.actions)
			}
		})
	}
}

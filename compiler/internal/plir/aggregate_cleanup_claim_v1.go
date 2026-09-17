package plir

import "tetra_language/compiler/internal/frontend"

type aggregateCleanupCallV1 struct {
	source string
	target string
}

// A delayed aggregate claim transfers the original leaf bindings immediately
// before its consuming call or return cleanup. Constructor syntax alone does
// not transfer them.
func (p *cleanupPlanBuilder) markAggregateClaimTransfersV1(
	call *frontend.CallExpr, state *cleanupPlanState,
) {
	if p.builder == nil || state == nil || call == nil {
		return
	}
	if state.claimedBindings == nil {
		state.claimedBindings = map[string]bool{}
	}
	if p.aggregateClaims == nil {
		p.indexAggregateClaimTransfersV1()
	}
	key := aggregateCleanupCallV1{sourceString(call.At), cleanupResolvedCallName(call)}
	for _, binding := range p.aggregateClaims[key] {
		state.claimedBindings[binding] = true
	}
	// Keep frame indexes stable. Cleanup skips only the exact claimed birth;
	// a later allocation under the same source name is still independently live.
}

func (p *cleanupPlanBuilder) indexAggregateClaimTransfersV1() {
	p.aggregateClaims = map[aggregateCleanupCallV1][]string{}
	p.aggregateReturns = map[string][]string{}
	p.aggregateDrops = map[string][]string{}
	for _, call := range p.builder.ops {
		for _, input := range call.InactiveInout {
			for _, origin := range p.builder.ops {
				if origin.ID != input.ConstructorID {
					continue
				}
				key := aggregateCleanupCallV1{call.Source, call.CallTarget}
				for _, row := range origin.AggregateConstructor {
					p.aggregateClaims[key] = append(p.aggregateClaims[key], row.SourceBindingID)
				}
			}
		}
	}
	nextOperation := make([]int, len(p.builder.ops))
	next := len(p.builder.ops)
	for i := len(p.builder.ops) - 1; i >= 0; i-- {
		nextOperation[i] = next
		if p.builder.ops[i].Kind != OpAggregate || len(p.builder.ops[i].AggregateTransfers) == 0 {
			next = i
		}
	}
	for i, op := range p.builder.ops {
		if op.Kind != OpAggregate || len(op.AggregateTransfers) == 0 ||
			i+1 >= len(p.builder.ops) {
			continue
		}
		j := nextOperation[i]
		if j >= len(p.builder.ops) {
			continue
		}
		next := p.builder.ops[j]
		if next.Kind == OpRelease && next.Source == op.Source && j == i+1 {
			for _, transfer := range op.AggregateTransfers {
				p.aggregateDrops[next.Source] = append(
					p.aggregateDrops[next.Source], transfer.SourceBindingID)
			}
			continue
		}
		if next.Kind == OpReturn && next.Source == op.Source {
			for _, transfer := range op.AggregateTransfers {
				p.aggregateReturns[next.Source] = append(
					p.aggregateReturns[next.Source], transfer.SourceBindingID)
			}
			continue
		}
		if next.Kind != OpCall || next.CallTarget == "" {
			continue
		}
		claimedByCall := false
		for _, produce := range op.ReleaseUses {
			for _, consume := range next.ReleaseUses {
				claimedByCall = claimedByCall || produce.Role == ReleaseUseProduce &&
					consume.Role == ReleaseUseConsume && produce.BindingID == consume.BindingID
			}
		}
		if !claimedByCall {
			continue
		}
		key := aggregateCleanupCallV1{next.Source, next.CallTarget}
		for _, transfer := range op.AggregateTransfers {
			if transfer.SourceBindingID != "" {
				p.aggregateClaims[key] = append(p.aggregateClaims[key], transfer.SourceBindingID)
			}
		}
	}
}

func (p *cleanupPlanBuilder) markAggregateDropTransfersV1(
	stmt *frontend.DropStmt, state *cleanupPlanState,
) {
	if p.builder == nil || stmt == nil || state == nil {
		return
	}
	if p.aggregateDrops == nil {
		p.indexAggregateClaimTransfersV1()
	}
	if state.claimedBindings == nil {
		state.claimedBindings = map[string]bool{}
	}
	for _, binding := range p.aggregateDrops[sourceString(stmt.At)] {
		state.claimedBindings[binding] = true
	}
}

func (p *cleanupPlanBuilder) markAggregateReturnTransfersV1(
	stmt *frontend.ReturnStmt, state *cleanupPlanState,
) {
	if p.builder == nil || stmt == nil || state == nil {
		return
	}
	if p.aggregateReturns == nil {
		p.indexAggregateClaimTransfersV1()
	}
	if state.claimedBindings == nil {
		state.claimedBindings = map[string]bool{}
	}
	for _, binding := range p.aggregateReturns[sourceString(stmt.At)] {
		state.claimedBindings[binding] = true
	}
}

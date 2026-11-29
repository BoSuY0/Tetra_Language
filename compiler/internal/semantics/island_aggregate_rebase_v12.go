package semantics

import "tetra_language/compiler/internal/frontend"

// consumeIslandAggregateSourceV12 records the exact source expression that a
// nested aggregate constructor moved. The Island leaves remain consumed at
// their old paths. The constructor's later whole-value availability check can
// then ignore that same retired spelling while it rebases the leaves onto the
// destination aggregate.
func consumeIslandAggregateSourceV12(
	expr frontend.Expr,
	typeName string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	state *regionState,
) bool {
	if state == nil || !state.canonicalAggregateReleaseV1 ||
		!state.explicitMemoryRuntimeV2 || expr == nil {
		return false
	}
	info := types[typeName]
	if info == nil || info.Kind != TypeStruct ||
		!typeContainsIslandReleaseV2(typeName, types, nil) {
		return false
	}
	if _, named := resourcePathForExpr(expr); !named ||
		!markConsumedResourceExpr(expr, typeName, locals, types, state) {
		return false
	}
	if state.aggregateRetiredSourcesV1 == nil {
		state.aggregateRetiredSourcesV1 = make(map[frontend.Expr]bool)
	}
	state.aggregateRetiredSourcesV1[expr] = true
	return true
}

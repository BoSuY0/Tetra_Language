package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// readNestedConsumedLengthV12 permits one scalar observation of a collection
// header after its release authority moved into another tracked collection.
// The sink chain must still end at a live local owner. Payload reads stay
// rejected because they would need authority that the source no longer has.
func (p *collectionNestedSourceV7) readNestedConsumedLengthV12(
	expr *frontend.FieldAccessExpr,
) bool {
	if p == nil || p.flow == nil || p.flow.state == nil ||
		!p.flow.state.explicitMemoryRuntimeV2 || expr == nil || expr.Field != "len" ||
		p.context != "" {
		return false
	}
	source, direct := expr.Base.(*frontend.IdentExpr)
	if !direct || source == nil || !p.consumed[source.Name] ||
		p.values[source.Name] == nil {
		return false
	}
	local, declared := p.flow.locals[source.Name]
	if !declared || !p.flow.collectionNestedValueOwnsV7(local.TypeName) {
		return false
	}

	current := source.Name
	seen := make(map[string]bool, len(p.scalarObservationSinksV12)+1)
	for p.consumed[current] {
		if seen[current] {
			return false
		}
		seen[current] = true
		sink, proved := p.scalarObservationSinksV12[current]
		if !proved || sink == "" {
			return false
		}
		current = sink
	}
	if p.values[current] == nil {
		return false
	}
	p.flow.state.nestedConsumedLengthExprsV12[expr] = true
	return true
}

func admittedNestedConsumedLengthV12(
	state *regionState,
	expr *frontend.FieldAccessExpr,
) bool {
	return state != nil && state.explicitMemoryRuntimeV2 && expr != nil &&
		expr.Field == "len" && state.nestedConsumedLengthExprsV12[expr]
}

func collectionNestedRootV12(expr frontend.Expr) string {
	path, named := resourcePathForExpr(expr)
	if !named {
		return ""
	}
	root, _, _ := strings.Cut(path, ".")
	return root
}

// invalidateNestedConsumedTargetV12 closes observations whose retained owner
// is moved, dropped, replaced, or has a slot changed.
func (p *collectionNestedSourceV7) invalidateNestedConsumedTargetV12(
	expr frontend.Expr,
) {
	if p == nil {
		return
	}
	root := collectionNestedRootV12(expr)
	if root == "" {
		return
	}
	for source, sink := range p.scalarObservationSinksV12 {
		if source == root || sink == root {
			delete(p.scalarObservationSinksV12, source)
		}
	}
}

func (p *collectionNestedSourceV7) recordNestedConsumedMoveV12(
	target frontend.Expr,
	value frontend.Expr,
) {
	if p == nil {
		return
	}
	source, direct := value.(*frontend.IdentExpr)
	sink := collectionNestedRootV12(target)
	if !direct || source == nil || sink == "" || sink == source.Name ||
		!p.consumed[source.Name] {
		return
	}
	if p.scalarObservationSinksV12 == nil {
		p.scalarObservationSinksV12 = map[string]string{}
	}
	p.scalarObservationSinksV12[source.Name] = sink
}

func (p *collectionNestedSourceV7) clearNestedConsumedMovesV12() {
	if p != nil {
		clear(p.scalarObservationSinksV12)
	}
}

func (p *collectionNestedSourceV7) mergeNestedConsumedMovesV12(
	other *collectionNestedSourceV7,
) {
	if p == nil || other == nil {
		return
	}
	for source, sink := range p.scalarObservationSinksV12 {
		if other.scalarObservationSinksV12[source] != sink {
			delete(p.scalarObservationSinksV12, source)
		}
	}
}

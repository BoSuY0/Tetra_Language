package validation

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/ir"
)

// A descriptor-derived guard is part of a release's physical authority.
// Lowering authenticates it against checked layout; translation preserves it.
// This is deliberately conservative: rewriting a guarded release needs a
// separate proof, even if a scalar transformation can establish equivalence.
func validateReleaseGuardPredicatesV1(before, after ir.IRFunc) error {
	if !reflect.DeepEqual(releaseGuardPredicatesV1(before), releaseGuardPredicatesV1(after)) {
		return fmt.Errorf("translation validation: %s release guard changed", before.Name)
	}
	return nil
}

type releaseGuardPredicateV1 struct {
	local    int
	kind     ir.IRInstrKind
	constant int32
}

// Event order anchors each predicate to its release without relying on label
// numbering. Only a contiguous prefix that skips this exact release qualifies.
func releaseGuardPredicatesV1(fn ir.IRFunc) [][]releaseGuardPredicateV1 {
	var events [][]releaseGuardPredicateV1
	for index, instr := range fn.Instrs {
		if !instr.HasReleaseAuthorityV1() {
			continue
		}
		loads, after := 1, index+2
		switch instr.Kind {
		case ir.IRDropOwned:
		case ir.IRMemoryRawDropV1:
			loads, after = 5, index+1
		default:
			continue
		}
		var predicates []releaseGuardPredicateV1
		if index >= loads && after < len(fn.Instrs) && fn.Instrs[after].Kind == ir.IRLabel {
			skip := fn.Instrs[after].Label
			unique := true
			for i, op := range fn.Instrs {
				if i != after && op.Kind == ir.IRLabel && op.Label == skip {
					unique = false
					break
				}
			}
			for end := index - loads; unique && end >= 2; {
				jump := fn.Instrs[end-1]
				if jump.Kind != ir.IRJmpIfZero || jump.Label != skip {
					break
				}
				last := fn.Instrs[end-2]
				predicate := releaseGuardPredicateV1{kind: last.Kind}
				width := 0
				switch {
				case last.Kind == ir.IRLoadLocal:
					width, predicate.local = 2, last.Local
				case last.Kind == ir.IRTestBitI64 && end >= 3 &&
					fn.Instrs[end-3].Kind == ir.IRLoadLocal:
					width, predicate.local = 3, fn.Instrs[end-3].Local
					predicate.constant = last.Imm
				case last.Kind == ir.IRCmpEqI32 && end >= 4 &&
					fn.Instrs[end-3].Kind == ir.IRConstI32 &&
					fn.Instrs[end-4].Kind == ir.IRLoadLocal:
					width, predicate.local = 4, fn.Instrs[end-4].Local
					predicate.constant = fn.Instrs[end-3].Imm
				default:
					break
				}
				if width == 0 {
					break
				}
				predicates = append(predicates, predicate)
				end -= width
			}
		}
		events = append(events, predicates)
	}
	return events
}

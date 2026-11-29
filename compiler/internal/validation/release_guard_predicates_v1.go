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
	var labelUses map[int]int
	for index := range fn.Instrs {
		instr := &fn.Instrs[index]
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
			if labelUses == nil {
				labelUses = releaseGuardLabelUsesV1(fn.Instrs)
			}
			// The label at after is one use; any other makes the skip ambiguous.
			unique := labelUses[skip] == 1
			for end := index - loads; unique && end >= 2; {
				jump := &fn.Instrs[end-1]
				if jump.Kind != ir.IRJmpIfZero || jump.Label != skip {
					break
				}
				last := &fn.Instrs[end-2]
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

// releaseGuardLabelUsesV1 counts, for each label number, the label
// instructions that carry it.
func releaseGuardLabelUsesV1(instrs []ir.IRInstr) map[int]int {
	uses := map[int]int{}
	for index := range instrs {
		if instrs[index].Kind == ir.IRLabel {
			uses[instrs[index].Label]++
		}
	}
	return uses
}

package lower

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

// A leaf-specific flag is consumed before its drop starts. A guard shared by
// several leaves remains set until the group ends, so clearing it cannot
// suppress sibling cleanup. This is local drop state, not an atomic API.
func (l *lowerer) emitCanonicalLeafStateConsumedV1(
	leaves []canonicalReleaseLeaf, index int, pos frontend.Position,
) error {
	if index < 0 || index >= len(leaves) {
		return fmt.Errorf("lower: invalid cleanup leaf index %d", index)
	}
	type bit struct {
		local int
		index uint8
	}
	seen := map[bit]bool{}
	for _, guard := range leaves[index].guards {
		key := bit{guard.stateLocal, guard.bitIndex}
		if guard.stateLocal < 0 || guard.bitIndex >= 64 {
			return fmt.Errorf("lower: invalid cleanup state bit")
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		shared := false
		for otherIndex, otherLeaf := range leaves {
			if otherIndex == index {
				continue
			}
			for _, other := range otherLeaf.guards {
				shared = shared || key == (bit{other.stateLocal, other.bitIndex})
			}
		}
		if shared {
			continue
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: guard.stateLocal, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRClearBitI64, Imm: int32(guard.bitIndex), Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: guard.stateLocal, Pos: pos})
	}
	return nil
}

// Shared and nested guards need unconditional retirement after the group:
// a skipped final leaf must not leave an ancestor's initialized bit set.
func (l *lowerer) emitCanonicalCleanupStateConsumedV1(
	leaves []canonicalReleaseLeaf, pos frontend.Position,
) {
	type bit struct {
		local int
		index uint8
	}
	counts := map[bit]int{}
	conditional := map[bit]bool{}
	for _, leaf := range leaves {
		for _, guard := range leaf.guards {
			key := bit{guard.stateLocal, guard.bitIndex}
			counts[key]++
			conditional[key] = conditional[key] || len(leaf.guards) > 1
		}
	}
	for _, leaf := range leaves {
		for _, guard := range leaf.guards {
			key := bit{guard.stateLocal, guard.bitIndex}
			if counts[key] > 1 || conditional[key] {
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: key.local, Pos: pos})
				l.emit(ir.IRInstr{Kind: ir.IRClearBitI64, Imm: int32(key.index), Pos: pos})
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: key.local, Pos: pos})
				counts[key], conditional[key] = 0, false
			}
		}
	}
}

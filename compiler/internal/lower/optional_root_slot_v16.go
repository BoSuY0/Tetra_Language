package lower

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

// optionalRootTokenPairV16 moves one payload allocation token into the slot
// token of the same leaf under "value".
type optionalRootTokenPairV16 struct {
	fromToken      int
	fromPath       string
	fromDescriptor string
	to             canonicalReleaseLeaf
}

// A guarded optional root slot is a composite binding with one token per
// payload leaf. A slice payload has the one three-slot "value" leaf; an enum
// payload keeps every leaf under "value/".
func optionalRootSlotStorageV16(binding canonicalReleaseBinding) bool {
	if !binding.composite || binding.slots <= 0 || len(binding.leaves) == 0 {
		return false
	}
	if len(binding.leaves) == 1 && binding.leaves[0].path == "value" {
		return binding.slots == 3 && binding.leaves[0].tokenLocal >= 0
	}
	seen := map[int]bool{}
	for _, leaf := range binding.leaves {
		if leaf.tokenLocal < 0 || seen[leaf.tokenLocal] || !strings.HasPrefix(leaf.path, "value/") {
			return false
		}
		seen[leaf.tokenLocal] = true
	}
	return true
}

func optionalRootSlotLeafPathV16(path string) string {
	if path == "" {
		return "value"
	}
	return "value/" + path
}

// Pair every payload token with its slot token, in descriptor leaf order. The
// payload's tokens stay distinct from the slot's tokens.
func (f *canonicalReleaseFunction) optionalRootTokenPairsV16(
	from, to canonicalReleaseBinding, memberPath string,
) ([]optionalRootTokenPairV16, bool) {
	if f == nil || !optionalRootSlotStorageV16(to) {
		return nil, false
	}
	targets := map[int]bool{}
	for _, leaf := range to.leaves {
		targets[leaf.tokenLocal] = true
	}
	if !from.composite {
		path := "value"
		if memberPath != "" {
			if from.binding.TypeName != "[]u8" || to.slots != 3 {
				return nil, false
			}
			path = memberPath
		}
		token, found := f.tokenLocals[from.tokenValueID]
		if !found || from.storage != canonicalReleaseStorageAllocation || len(to.leaves) != 1 ||
			to.leaves[0].path != path || from.binding.DescriptorID != to.leaves[0].descriptorID ||
			targets[token] {
			return nil, false
		}
		return []optionalRootTokenPairV16{{fromToken: token, to: to.leaves[0]}}, true
	}
	if memberPath != "" {
		return nil, false
	}
	if from.binding.TypeName+"?" != to.binding.TypeName || len(from.leaves) != len(to.leaves) {
		return nil, false
	}
	pairs := make([]optionalRootTokenPairV16, len(from.leaves))
	for index, source := range from.leaves {
		target := to.leaves[index]
		if source.tokenLocal < 0 || targets[source.tokenLocal] ||
			optionalRootSlotLeafPathV16(source.path) != target.path ||
			source.descriptorID != target.descriptorID {
			return nil, false
		}
		pairs[index] = optionalRootTokenPairV16{
			fromToken: source.tokenLocal, fromPath: source.path,
			fromDescriptor: source.descriptorID, to: target,
		}
	}
	return pairs, true
}

// An empty birth stores literal zero into every root slot, then into every
// later leaf token, and last into the first leaf token that names the birth.
func optionalRootEmptyBirthAtV16(fn ir.IRFunc, index int, binding canonicalReleaseBinding) bool {
	later := len(binding.leaves) - 1
	start := index - 1 - 2*later - 2*binding.slots
	previous := fn.Instrs[index-1]
	if start < 0 || previous.Kind != ir.IRConstI32 || previous.Imm != 0 ||
		previous.ReleaseTransferPlan.PlanID != "" {
		return false
	}
	zeroed := func(at, local int) bool {
		constant, write := fn.Instrs[at], fn.Instrs[at+1]
		return constant.Kind == ir.IRConstI32 && constant.Imm == 0 &&
			write.Kind == ir.IRStoreLocal && write.Local == local &&
			write.ReleaseProducePlan.PlanID == ""
	}
	for slot := 0; slot < binding.slots; slot++ {
		if !zeroed(start+2*slot, binding.local+slot) {
			return false
		}
	}
	for offset, leaf := range binding.leaves[1:] {
		if !zeroed(start+2*binding.slots+2*offset, leaf.tokenLocal) {
			return false
		}
	}
	return true
}

// A composite payload transfer into a guarded optional root slot is proved by
// the slot's own produce check, which covers every token pair and slot copy.
func (f *canonicalReleaseFunction) optionalRootCompositeTransferAtV16(
	fn ir.IRFunc, index int, from canonicalReleaseBinding,
) bool {
	if f == nil || !from.composite || index+1 >= len(fn.Instrs) {
		return false
	}
	ref := fn.Instrs[index+1].ReleaseProducePlan
	produce, found := f.expected[ref.PlanID]
	site, slot := f.optionalRootSlotsV2[ref.ActionID]
	return found && slot && produce.Role == plir.ReleaseUseProduce &&
		site.transfer == from.binding.ID &&
		f.optionalRootProduceAtV2(fn, index+1, f.bindings[produce.BindingID], ref)
}

func (l *lowerer) publishOptionalRootTokensV16(root string, binding canonicalReleaseBinding) {
	if len(binding.leaves) == 1 && binding.leaves[0].path == "value" {
		l.islandSliceOwnerTokens[root+".value"] = binding.leaves[0].tokenLocal
		return
	}
	for _, leaf := range binding.leaves {
		l.islandSliceOwnerTokens[root+"."+leaf.path] = leaf.tokenLocal
	}
}

// A String payload is born inline by its copy, so the canonical produce check
// needs its two payload slots stored as one adjacent pair: local+1, then local.
// Every other payload keeps the plain slot-order copy.
func optionalRootPairedSlotCopyV16(from, to canonicalReleaseBinding) bool {
	return !from.composite && from.binding.TypeName == "str" && from.local == to.local &&
		from.slots == 2 && to.slots == 3
}

// The staged optional value is copied into the root slots in this exact order.
func optionalRootSlotCopyV16(staged, local, slots int, paired bool) []ir.IRInstr {
	load := func(at int) ir.IRInstr { return ir.IRInstr{Kind: ir.IRLoadLocal, Local: at} }
	store := func(at int) ir.IRInstr { return ir.IRInstr{Kind: ir.IRStoreLocal, Local: at} }
	var out []ir.IRInstr
	first := 0
	if paired && slots >= 2 {
		out = append(out, load(staged), load(staged+1), store(local+1), store(local))
		first = 2
	}
	for slot := first; slot < slots; slot++ {
		out = append(out, load(staged+slot), store(local+slot))
	}
	return out
}

func (l *lowerer) emitOptionalRootSlotCopyV16(
	staged int, to canonicalReleaseBinding, paired bool, pos frontend.Position,
) {
	for _, instr := range optionalRootSlotCopyV16(staged, to.local, to.slots, paired) {
		instr.Pos = pos
		l.emit(instr)
	}
}

func optionalRootSlotCopyAtV16(
	fn ir.IRFunc, next, staged int, to canonicalReleaseBinding, paired bool,
) bool {
	want := optionalRootSlotCopyV16(staged, to.local, to.slots, paired)
	if next < 0 || next+len(want) > len(fn.Instrs) {
		return false
	}
	for offset, instr := range want {
		got := fn.Instrs[next+offset]
		if got.Kind != instr.Kind || got.Local != instr.Local ||
			got.ReleasePlan.PlanID != "" || got.ReleaseProducePlan.PlanID != "" ||
			got.ReleaseTransferPlan.PlanID != "" {
			return false
		}
	}
	return true
}

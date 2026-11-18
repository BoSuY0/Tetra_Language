package lower

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func canonicalIslandCollectionTakeBirthV12(
	checked semantics.CheckedFunc,
	op plir.Operation,
	binding releasecontract.ReleaseBindingV1,
) bool {
	fact := op.IslandCollectionTransportV12
	return checked.ExplicitMemoryRuntimeV2 && fact != nil && fact.Mode == "take" &&
		op.Kind == plir.OpIndexLoad && binding.TypeName == "island" &&
		binding.DescriptorID == fact.IslandDescriptorID && len(binding.Tokens) == 0 &&
		len(binding.DropFlags) == 0 && len(op.Outputs) == 1 &&
		op.Outputs[0] == binding.ValueID
}

// islandCollectionPlanAtV12 binds a PLIR-authenticated Island transport to
// the physical collection instruction that moves the same capability local.
// Island values have no heap owner-token sidecar.
func (f *canonicalReleaseFunction) islandCollectionPlanAtV12(
	fn ir.IRFunc,
	index int,
	binding canonicalReleaseBinding,
	ref ir.IRReleasePlanRefV1,
	role plir.ReleaseUseRole,
) bool {
	if f == nil || !fn.ExplicitMemoryRuntimeV2 || index < 0 || index >= len(fn.Instrs) ||
		binding.storage != canonicalReleaseStorageIsland || binding.local < 0 ||
		binding.binding.TypeName != "island" || ref.BindingID != binding.binding.ID {
		return false
	}
	instr := fn.Instrs[index]
	if len(instr.CollectionIslandLeavesV12) != 1 ||
		!instr.CollectionIslandLeavesV12[0] ||
		len(instr.CollectionTokenLocals) != 1 ||
		instr.CollectionTokenLocals[0] != binding.local ||
		instr.HasOwnerToken || instr.HasConsumeOwnerToken {
		return false
	}
	op, found := f.operations[ref.ActionID]
	if !found || op.IslandCollectionTransportV12 == nil ||
		op.IslandCollectionTransportV12.IslandDescriptorID != binding.binding.DescriptorID ||
		op.IslandCollectionTransportV12.Stride != instr.CollectionStride {
		return false
	}
	switch role {
	case plir.ReleaseUseProduce:
		return instr.Kind == ir.IRCollectionTakeV1 && op.Kind == plir.OpIndexLoad &&
			op.IslandCollectionTransportV12.Mode == "take" &&
			instr.ReleaseProducePlan == ref
	case plir.ReleaseUseTransfer:
		return instr.Kind == ir.IRCollectionPutV1 && instr.CollectionPutEmptyOnly &&
			op.Kind == plir.OpIndexStore && op.IslandCollectionTransportV12.Mode == "put" &&
			instr.ReleaseTransferPlan == ref
	default:
		return false
	}
}

func equalIslandCollectionLeavesV12(left, right []bool) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func (f *canonicalReleaseFunction) validateIslandCollectionIRV12(fn ir.IRFunc) error {
	if f == nil {
		return nil
	}
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRDropOwned || instr.CollectionStride == 0 {
			continue
		}
		binding, found := f.bindings[instr.ReleasePlan.BindingID]
		if !found {
			continue
		}
		layout, owned := collectionOwnedLayoutV1(binding.binding.TypeName, f.types)
		if !owned {
			continue
		}
		expected := []bool(nil)
		for _, leaf := range layout.OwnedLeaves {
			if leaf.IslandV12 {
				expected = make([]bool, len(layout.OwnedLeaves))
				for leafIndex, candidate := range layout.OwnedLeaves {
					expected[leafIndex] = candidate.IslandV12
				}
				break
			}
		}
		if !equalIslandCollectionLeavesV12(instr.CollectionIslandLeavesV12, expected) {
			return fmt.Errorf(
				"lower: canonical release lowering %s Island collection drop %d changed",
				fn.Name, index,
			)
		}
	}
	return nil
}

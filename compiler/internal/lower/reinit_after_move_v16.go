package lower

import (
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

// reinitAfterMoveSiteV16 is one checked reinit of a consumed String or []u8
// local: `let t = a; a = b`. The checker admits the store only when the target
// is definitely consumed on every path, and the PLIR dataflow verifier then
// plans no drop for it. The assignment moves the source token into the new
// target binding and releases nothing.
type reinitAfterMoveSiteV16 struct {
	transferRef ir.IRReleasePlanRefV1
	produceRef  ir.IRReleasePlanRefV1
	produceTok  int
}

// takeReinitAfterMoveReleaseV16 accepts the release shape of a reinit after a
// whole move: no drop, one transfer from a local source and one produce of a
// fresh binding of the target. It proves the target slot holds no live token
// before the store: every other binding named by the target already has its
// one terminal release as a move out (transfer or consume), never a drop.
func (f *canonicalReleaseFunction) takeReinitAfterMoveReleaseV16(
	targetOwner, sourceOwner, source string,
	drops, transfers, produces []allocplan.ReleasePlanV1,
) (canonicalAssignmentRelease, bool) {
	if f == nil || targetOwner == "" || strings.Contains(targetOwner, ".") ||
		sourceOwner == "" || strings.Contains(sourceOwner, ".") || sourceOwner == targetOwner ||
		len(drops) != 0 || len(transfers) != 1 || len(produces) != 1 {
		return canonicalAssignmentRelease{}, false
	}
	transfer, okTransfer := f.bindings[transfers[0].BindingID]
	produce, okProduce := f.bindings[produces[0].BindingID]
	if !okTransfer || !okProduce || transfers[0].BindingID == produces[0].BindingID ||
		transfer.storage != canonicalReleaseStorageAllocation ||
		produce.storage != canonicalReleaseStorageAllocation ||
		transfer.composite || produce.composite || transfer.entry || produce.entry ||
		!reinitAfterMoveLeafTypeLowerV16(produce.binding.TypeName) ||
		transfer.binding.TypeName != produce.binding.TypeName ||
		produce.localName != targetOwner ||
		transfer.localName != sourceOwner &&
			!f.aggregateAliasesBindingV1(sourceOwner, transfer.localName) {
		return canonicalAssignmentRelease{}, false
	}
	if !f.reinitTargetMovedOutV16(targetOwner, produce, produces[0].BindingID) {
		return canonicalAssignmentRelease{}, false
	}
	transferToken, okTransferToken := f.tokenLocals[transfer.tokenValueID]
	produceToken, okProduceToken := f.tokenLocals[produce.tokenValueID]
	if !okTransferToken || !okProduceToken || transferToken == produceToken {
		return canonicalAssignmentRelease{}, false
	}
	f.transferBySource[source] = transfers[1:]
	f.produceBySource[source] = produces[1:]
	release := canonicalAssignmentRelease{
		transferRef:        releasePlanIRRef(transfers[0]),
		produceRef:         releasePlanIRRef(produces[0]),
		transferTokenLocal: transferToken,
		produceTokenLocal:  produceToken,
		bindingLocal:       produce.local,
		reinitAfterMoveV16: true,
	}
	if f.reinitAfterMoveSitesV16 == nil {
		f.reinitAfterMoveSitesV16 = make(map[string]reinitAfterMoveSiteV16)
	}
	f.reinitAfterMoveSitesV16[release.produceRef.PlanID] = reinitAfterMoveSiteV16{
		transferRef: release.transferRef,
		produceRef:  release.produceRef,
		produceTok:  produceToken,
	}
	return release, true
}

// reinitTargetMovedOutV16 reports whether every earlier binding of the target
// local ends in a move out. A binding that ends in a drop or a cleanup would
// still own the slot, so the reinit would leak or double free it.
func (f *canonicalReleaseFunction) reinitTargetMovedOutV16(
	targetOwner string, produce canonicalReleaseBinding, produceID string,
) bool {
	previous := 0
	for id, binding := range f.bindings {
		if id == produceID || binding.localName != targetOwner {
			continue
		}
		if binding.local != produce.local || binding.storage != produce.storage ||
			binding.composite || binding.entry {
			return false
		}
		previous++
		terminals := 0
		for _, release := range f.expected {
			if release.BindingID != id || release.Role == plir.ReleaseUseProduce {
				continue
			}
			if release.Role != plir.ReleaseUseTransfer && release.Role != plir.ReleaseUseConsume {
				return false
			}
			terminals++
		}
		if terminals != 1 {
			return false
		}
	}
	return previous != 0
}

func reinitAfterMoveLeafTypeLowerV16(typeName string) bool {
	return typeName == "str" || typeName == "[]u8"
}

// validateReinitAfterMoveIRV16 checks each reinit site in the lowered IR: the
// source token load and the target token store are adjacent and carry the
// planned refs, and nothing at the site releases an allocation. Lowering that
// still emits the overwrite drop for a reinit is refused here.
func (f *canonicalReleaseFunction) validateReinitAfterMoveIRV16(fn ir.IRFunc) error {
	if f == nil || len(f.reinitAfterMoveSitesV16) == 0 {
		return nil
	}
	for _, site := range f.reinitAfterMoveSitesV16 {
		stores := 0
		for index, instr := range fn.Instrs {
			if instr.Kind != ir.IRStoreLocal ||
				instr.ReleaseProducePlan.PlanID != site.produceRef.PlanID {
				continue
			}
			stores++
			if index == 0 || instr.Local != site.produceTok {
				return canonicalReleaseUnsupported(f.name, "reinit after move produce store")
			}
			load := fn.Instrs[index-1]
			if load.Kind != ir.IRLoadLocal ||
				load.ReleaseTransferPlan.PlanID != site.transferRef.PlanID {
				return canonicalReleaseUnsupported(f.name, "reinit after move token move")
			}
			for back := index - 2; back >= 0 && fn.Instrs[back].Pos == instr.Pos; back-- {
				switch fn.Instrs[back].Kind {
				case ir.IRDropOwned, ir.IRReleaseAllocation:
					return canonicalReleaseUnsupported(
						f.name, "reinit after move releases the moved owner",
					)
				}
			}
		}
		if stores != 1 {
			return canonicalReleaseUnsupported(f.name, "reinit after move produce store")
		}
	}
	return nil
}

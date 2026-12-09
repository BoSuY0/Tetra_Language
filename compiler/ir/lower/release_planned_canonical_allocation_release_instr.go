package lower

import (
	"fmt"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
)

func (l *lowerer) canonicalAllocationReleaseInstr(
	kind ir.IRInstrKind,
	ref ir.IRReleasePlanRefV1,
	tokenLocal int,
	pos frontend.Position,
) ir.IRInstr {
	instr := ir.IRInstr{
		Kind:            kind,
		LayoutID:        "layout:owned-allocation:v2",
		OwnershipDomain: ir.IROwnershipDomainHeap,
		ReleaseKind:     ir.IRReleaseKindWorkerSpanHeapV2,
		ReleasePlan:     ref,
		OwnerTokenLocal: tokenLocal,
		HasOwnerToken:   true,
		Pos:             pos,
	}
	if l != nil && l.memoryDomainLocal >= 0 && l.allocatorAuthorityLocal >= 0 {
		instr.RequiresMemDomain = true
		instr.MemoryDomainLocal = l.memoryDomainLocal
		instr.AllocatorAuthorityLocal = l.allocatorAuthorityLocal
	}
	l.annotateCollectionDropV1(&instr, ref)
	return instr
}

func (l *lowerer) emitCanonicalRawReleaseDrop(
	binding canonicalReleaseBinding,
	ref ir.IRReleasePlanRefV1,
	owner string,
	pos frontend.Position,
) error {
	if l == nil || ref.PlanID == "" || ref.Role != string(plir.ReleaseUseDrop) {
		return fmt.Errorf("lower: invalid raw Memory release emission")
	}
	emitRange := func(base int, slots int) error {
		if base < 0 || slots <= 0 {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"raw Memory release local",
			)
		}
		for slot := 0; slot < slots; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: pos})
		}
		return nil
	}
	zeroRange := func(base int, slots int) {
		for slot := 0; slot < slots; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: 0, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: pos})
		}
	}

	switch binding.storage {
	case canonicalReleaseStorageRawAllocator:
		if err := emitRange(binding.local, 2); err != nil {
			return err
		}
		l.emit(ir.IRInstr{
			Kind:        ir.IRMemoryRawAllocatorDropV1,
			ReleasePlan: ref,
			Pos:         pos,
		})
		zeroRange(binding.local, 2)
	case canonicalReleaseStorageRawAllocation:
		if err := emitRange(binding.local, 5); err != nil {
			return err
		}
		l.emit(ir.IRInstr{
			Kind:        ir.IRMemoryRawDropV1,
			ReleasePlan: ref,
			Pos:         pos,
		})
		zeroRange(binding.local, 5)
	case canonicalReleaseStorageRawFreeResult:
		if len(binding.leaves) != 1 ||
			binding.leaves[0].storage != canonicalReleaseStorageRawAllocation ||
			binding.leaves[0].slots != 5 {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"raw owner-return release leaf",
			)
		}
		leaf := binding.leaves[0]
		skipLabel := l.newLabel()
		if err := l.emitCanonicalReleaseLeafGuards(leaf, skipLabel, pos); err != nil {
			return err
		}
		if err := emitRange(leaf.local, leaf.slots); err != nil {
			return err
		}
		l.emit(ir.IRInstr{
			Kind:                  ir.IRMemoryRawDropV1,
			ReleasePlan:           ref,
			ReleaseLeafPath:       leaf.path,
			ReleaseLeafDescriptor: leaf.descriptorID,
			Pos:                   pos,
		})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skipLabel, Pos: pos})
		zeroRange(binding.local, binding.slots)
		if owner != "" && owner != binding.localName {
			if alias, ok := l.locals[owner]; ok && alias.TypeName == "raw.Allocation" &&
				alias.SlotCount == 5 {
				zeroRange(alias.Base, alias.SlotCount)
			} else {
				return canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"raw owner-return alias local",
				)
			}
		}
	default:
		return canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"raw Memory release storage",
		)
	}
	return nil
}

func (l *lowerer) emitCanonicalCompositeAllocationDrop(
	binding canonicalReleaseBinding,
	ref ir.IRReleasePlanRefV1,
	pos frontend.Position,
) error {
	if l == nil || l.canonicalRelease == nil {
		return fmt.Errorf("lower: missing composite allocation release context")
	}
	if !binding.composite || len(binding.leaves) == 0 {
		return canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"composite allocation release leaves",
		)
	}
	for _, leaf := range binding.leaves {
		skipLabel := l.newLabel()
		if err := l.emitCanonicalReleaseLeafGuards(leaf, skipLabel, pos); err != nil {
			return err
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: leaf.local, Pos: pos})
		dropInstr := l.canonicalAllocationReleaseInstr(
			ir.IRDropOwned,
			ref,
			leaf.tokenLocal,
			pos,
		)
		dropInstr.ReleaseLeafPath = leaf.path
		dropInstr.ReleaseLeafDescriptor = leaf.descriptorID
		l.emit(dropInstr)
		releaseInstr := l.canonicalAllocationReleaseInstr(
			ir.IRReleaseAllocation,
			ref,
			leaf.tokenLocal,
			pos,
		)
		releaseInstr.ReleaseLeafPath = leaf.path
		releaseInstr.ReleaseLeafDescriptor = leaf.descriptorID
		l.emit(releaseInstr)
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skipLabel, Pos: pos})
	}
	return nil
}

func (l *lowerer) emitCanonicalReleaseCleanup(
	edge string,
	pos frontend.Position,
) error {
	if l == nil || l.canonicalRelease == nil {
		return nil
	}
	// Canonical cleanup is an ownership obligation, not user work that may be
	// skipped after budget exhaustion. Keep each planned drop/release pair
	// contiguous. The image String V12 path branches only on its proved token.
	budgetEnabled := l.budgetEnabled
	l.budgetEnabled = false
	defer func() {
		l.budgetEnabled = budgetEnabled
	}()
	releases := l.canonicalRelease.cleanup(edge, pos)
	if err := l.canonicalRelease.verifyConditionalDeferredCleanupOrderV1(releases); err != nil {
		return err
	}
	for _, release := range releases {
		if conditional, marked := l.canonicalRelease.conditionalCleanupByPlanV1[release.ID]; marked {
			if conditional.arm == "then" {
				if err := l.emitConditionalDeferredOwnedSliceCleanupV1(release, conditional, pos); err != nil {
					return err
				}
			}
			continue
		}
		binding, ok := l.canonicalRelease.bindings[release.BindingID]
		if !ok {
			return fmt.Errorf(
				"lower: canonical release lowering %s cleanup unknown binding %q",
				l.canonicalRelease.name,
				release.BindingID,
			)
		}
		ref := releasePlanIRRef(release)
		if canonicalReleaseStorageIsRawV1(binding.storage) {
			if err := l.emitCanonicalRawReleaseDrop(
				binding,
				ref,
				binding.localName,
				pos,
			); err != nil {
				return err
			}
			continue
		}
		if len(binding.leaves) != 0 {
			if err := l.emitCanonicalCompositeAllocationDrop(binding, ref, pos); err != nil {
				return err
			}
			continue
		}
		if binding.storage == canonicalReleaseStorageIsland {
			var err error
			binding, err = l.bindNestedIslandActiveEarlyCleanupV2(binding)
			if err != nil {
				return err
			}
			if binding.guardedParam != nil {
				if l.canonicalRelease.guardedViewV3 != nil {
					if err := l.emitGuardedConsumedViewIslandDropV3(binding, ref, pos); err != nil {
						return err
					}
					continue
				}
				if l.canonicalRelease.guardedView != nil {
					if err := l.emitGuardedConsumedViewIslandDropV2(binding, ref, pos); err != nil {
						return err
					}
					continue
				}
				// The closed consumed-parameter body cannot create a scoped
				// slice. A token-lane comparison here would read the Island
				// payload before its optional and enum guards.
				if !l.canonicalRelease.guardedParamClosedBody ||
					len(l.islandSliceLocals) != 0 {
					return canonicalReleaseUnsupported(l.canonicalRelease.name,
						"guarded entry has island-scoped slice cleanup")
				}
			} else {
				owner := canonicalReleaseOwnerExprV1(binding.localName, pos)
				if err := l.emitClearIslandSliceLocalsForFreeExpr(owner, pos); err != nil {
					return err
				}
			}
			if err := l.emitConditionalIslandDropV2(binding, ref, pos); err != nil {
				return err
			}
			continue
		}
		if len(binding.heapResultGuards) != 0 {
			token, found := l.canonicalRelease.tokenLocals[binding.tokenValueID]
			if !found {
				return canonicalReleaseUnsupported(l.canonicalRelease.name, "conditional heap token local")
			}
			if err := l.emitConditionalHeapDropV2(binding, ref, token, pos); err != nil {
				return err
			}
			continue
		}
		if handled, err := l.emitStructOptionalFieldDropV3(binding, ref, pos); handled {
			if err != nil {
				return err
			}
			continue
		}
		switch binding.storage {
		case canonicalReleaseStorageIsland:
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
			l.emit(canonicalIslandReleaseInstr(ir.IRDropOwned, ref, pos))
			l.emit(canonicalIslandReleaseInstr(ir.IRIslandFree, ref, pos))
		case canonicalReleaseStorageAllocation:
			tokenLocal, ok := l.canonicalRelease.tokenLocals[binding.tokenValueID]
			if !ok {
				return canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"cleanup token local",
				)
			}
			skip, guarded, err := l.beginGlobalOwnedImageStringReleaseV12(ref, tokenLocal, pos)
			if err != nil {
				return err
			}
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
			l.emit(l.canonicalAllocationReleaseInstr(
				ir.IRDropOwned,
				ref,
				tokenLocal,
				pos,
			))
			l.emit(l.canonicalAllocationReleaseInstr(
				ir.IRReleaseAllocation,
				ref,
				tokenLocal,
				pos,
			))
			l.endGlobalOwnedImageStringReleaseV12(skip, guarded, pos)
		default:
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"cleanup storage",
			)
		}
	}
	return nil
}

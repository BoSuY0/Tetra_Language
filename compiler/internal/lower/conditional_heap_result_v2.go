package lower

import (
	"slices"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// A heap leaf in a mixed result has its own checked predicate and token. The
// Island result annotations cannot authorize a heap release in another case.
func (l *lowerer) bindConditionalHeapResultV2(instr ir.IRInstr, plans []allocplan.ReleasePlanV1) {
	f := l.canonicalRelease
	if f == nil || instr.Kind != ir.IRCall || instr.ReleaseProducePlan.PlanID == "" {
		return
	}
	name := l.funcs[instr.Name].ReturnType
	if _, supported := semantics.OwnedReleaseSumLeavesV2(name, l.types); !supported {
		return
	}
	op := f.operations[instr.ReleaseProducePlan.ActionID]
	if len(op.Outputs) == 0 {
		return
	}
	root := releaseValuePathV2(op.Outputs[0])
	local, found := l.locals[root]
	if !found || local.TypeName != name {
		// A directly forwarded result has no local release in this frame.
		return
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(name, l.types)
	if !supported {
		return
	}
	refs := []ir.IRReleasePlanRefV1{instr.ReleaseProducePlan}
	for _, plan := range plans {
		refs = append(refs, releasePlanIRRef(plan))
	}
	for _, ref := range refs {
		binding, _, valid := f.bindingForRef(ref)
		if !valid || ref.Role != "produce" || binding.composite ||
			binding.storage != canonicalReleaseStorageAllocation {
			continue
		}
		for _, leaf := range leaves {
			if binding.localName != root+"."+leaf.Path || binding.binding.TypeName != leaf.TypeName {
				continue
			}
			binding.heapResultRoot = local.Base
			binding.heapResultGuards = nil
			for _, guard := range leaf.Guards {
				binding.heapResultGuards = append(binding.heapResultGuards, canonicalReleaseLeafGuard{
					kind:       releasecontract.ReleaseGuardKind(guard.Kind),
					valueLocal: local.Base + guard.Offset, expectedOrdinal: guard.ExpectedOrdinal,
				})
			}
			f.bindings[ref.BindingID] = binding
		}
	}
}

func (f *canonicalReleaseFunction) conditionalHeapResultProducedV2(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding,
) bool {
	if fn.Instrs[index].Kind == ir.IRStoreLocal && index > 0 {
		transfer := fn.Instrs[index-1].ReleaseTransferPlan
		from, found := f.bindings[transfer.BindingID]
		return found && binding.heapResultSource == transfer.BindingID &&
			binding.heapResultRoot == from.heapResultRoot &&
			slices.Equal(binding.heapResultGuards, from.heapResultGuards)
	}
	if fn.Instrs[index].Kind != ir.IRCall || binding.heapResultSource != "" {
		return false
	}
	statusSlot := 0
	for _, result := range fn.Instrs[index].IslandResultPlansV2 {
		if result.StatusSlot == 0 {
			continue
		}
		if statusSlot != 0 && statusSlot != result.StatusSlot {
			return false
		}
		statusSlot = result.StatusSlot
	}
	for _, guard := range binding.heapResultGuards {
		local := canonicalReleaseBinding{local: guard.valueLocal, slots: 1}
		slot := guard.valueLocal - binding.heapResultRoot
		if statusSlot != 0 {
			if !canonicalThrowingIslandResultStoredV2(fn, index, local,
				ir.IRIslandResultPlanV2{Slot: slot, StatusSlot: statusSlot}) {
				return false
			}
		} else if !canonicalIslandResultStoredAfterV2(fn, index, local, slot) {
			return false
		}
	}
	if binding.slots != 2 || binding.local < binding.heapResultRoot {
		return false
	}
	for offset := 0; offset < binding.slots; offset++ {
		local := canonicalReleaseBinding{local: binding.local + offset, slots: 1}
		slot := binding.local + offset - binding.heapResultRoot
		if statusSlot != 0 {
			if !canonicalThrowingIslandResultStoredV2(fn, index, local,
				ir.IRIslandResultPlanV2{Slot: slot, StatusSlot: statusSlot}) {
				return false
			}
		} else if !canonicalIslandResultStoredAfterV2(fn, index, local, slot) {
			return false
		}
	}
	return true
}

// Guarded heap terminals use the same pointer-only physical sequence for an
// explicit drop and cleanup. The private binding authenticates the token slot.
func (l *lowerer) emitConditionalHeapDropV2(
	binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1, token int, pos frontend.Position,
) error {
	skip := l.newLabel()
	if err := l.emitCanonicalReleaseLeafGuards(
		canonicalReleaseLeaf{guards: binding.heapResultGuards}, skip, pos); err != nil {
		return err
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
	l.emit(l.canonicalAllocationReleaseInstr(ir.IRDropOwned, ref, token, pos))
	l.emit(l.canonicalAllocationReleaseInstr(ir.IRReleaseAllocation, ref, token, pos))
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: pos})
	return nil
}

// An inactive descriptor leaf has no allocation token. Only a checked literal
// constructor can prove that here; unknown call and local results keep their
// existing token-transport obligations.
func (l *lowerer) conditionalHeapLeafInactiveV2(expr frontend.Expr, name, path string) bool {
	if l.collectionEnumInactiveReturnV10(expr, name, path) {
		return true
	}
	if l.erasedClosureInactiveResultV10(expr, name, path) {
		return true
	}
	info := l.types[name]
	if info == nil {
		return false
	}
	leaves, supported := semantics.OwnedReleaseSumLeavesV2(name, l.types)
	if !supported {
		return false
	}
	for _, leaf := range leaves {
		if leaf.Path != path {
			continue
		}
		// None has no active heap leaves, including owned String leaves.
		if _, none := expr.(*frontend.NoneLitExpr); none && info.Kind == semantics.TypeOptional {
			return canonicalOwnedAllocationStorageType(leaf.TypeName)
		}
		if !canonicalOwnedSliceType(leaf.TypeName) {
			continue
		}
		if info.Kind == semantics.TypeOptional {
			enum := l.types[info.ElemType]
			outer, nested, nestedPath := strings.Cut(path, ".")
			caseName, payload, payloadPath := strings.Cut(nested, ".")
			index, indexErr := strconv.Atoi(payload)
			if enum != nil && enum.Kind == semantics.TypeEnum && nestedPath &&
				outer == "value" && payloadPath && indexErr == nil &&
				!strings.Contains(payload, ".") {
				target, found := enum.CaseMap[caseName]
				if found && index >= 0 && index < len(target.PayloadTypes) &&
					index < len(target.PayloadSlots) && target.PayloadSlots[index] == 2 &&
					target.PayloadTypes[index] == leaf.TypeName {
					guarded, supported := semantics.OwnedReleaseGuardedLeavesV2(name, l.types)
					proved := false
					for _, candidate := range guarded {
						proved = proved || candidate.Path == path && len(candidate.Guards) == 2 &&
							candidate.Guards[0].Kind == releasecontract.ReleaseGuardOptionalPresent &&
							candidate.Guards[1].Kind == releasecontract.ReleaseGuardEnumTagEq &&
							candidate.Guards[1].ExpectedOrdinal == target.Ordinal
					}
					if supported && proved {
						switch value := expr.(type) {
						case *frontend.FieldAccessExpr:
							variant, found := enum.CaseMap[value.Field]
							if value.EnumType == info.ElemType && found &&
								value.EnumOrdinal == variant.Ordinal && len(variant.PayloadTypes) == 0 {
								return variant.Ordinal != target.Ordinal
							}
						case *frontend.CallExpr:
							typeName, variant, found := l.resolveEnumCaseConstructor(value)
							if found && typeName == info.ElemType &&
								len(value.Args) == len(variant.PayloadTypes) &&
								len(variant.PayloadSlots) == len(variant.PayloadTypes) {
								return variant.Ordinal != target.Ordinal
							}
						}
					}
				}
			}
		}
		switch value := expr.(type) {
		case *frontend.FieldAccessExpr:
			variant, found := info.CaseMap[value.Field]
			return info.Kind == semantics.TypeEnum && value.EnumType == name && found &&
				variant.Ordinal == value.EnumOrdinal && len(variant.PayloadTypes) == 0 &&
				leaf.Case != variant.Name
		case *frontend.CallExpr:
			typeName, variant, found := l.resolveEnumCaseConstructor(value)
			return found && typeName == name && leaf.Case != variant.Name
		}
	}
	return false
}

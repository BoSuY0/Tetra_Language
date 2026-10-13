package lower

import (
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// Keep the checked physical root independently of emitted result metadata.
// Aliases may name the same owner through a different aggregate local.
func (l *lowerer) bindIslandResultRootV2(instr ir.IRInstr, index int) {
	f := l.canonicalRelease
	if f == nil || len(instr.IslandResultPlansV2) == 0 {
		return
	}
	ref := instr.ReleaseTransferPlan
	name := l.returnType
	if instr.Kind == ir.IRCall {
		ref = instr.ReleaseProducePlan
		name = l.funcs[instr.Name].ReturnType
	}
	op := f.operations[ref.ActionID]
	values := op.Inputs
	if instr.Kind == ir.IRCall {
		values = op.Outputs
	}
	if len(values) == 0 {
		return
	}
	root := releaseValuePathV2(values[0])
	local, found := canonicalReleaseAggregateFieldStorage(
		semantics.CheckedFunc{Locals: l.locals}, l.types, root)
	if direct, ok := l.locals[root]; ok {
		local, found = direct, true
	}
	found = found && local.TypeName == name
	site := f.leafPlanSites[index]
	site.islandResultRootLocal, site.islandResultRootKnown = local.Base, found
	f.leafPlanSites[index] = site
	if instr.Kind == ir.IRCall && found {
		for _, result := range instr.IslandResultPlansV2 {
			binding := f.bindings[result.Plan.BindingID]
			binding.islandGuards = nil
			for _, guard := range result.Guards {
				binding.islandGuards = append(binding.islandGuards, canonicalReleaseLeafGuard{
					kind:       releasecontract.ReleaseGuardKind(guard.Kind),
					valueLocal: local.Base + guard.Slot, expectedOrdinal: guard.ExpectedOrdinal,
				})
			}
			f.bindings[result.Plan.BindingID] = binding
		}
	}
}

func (l *lowerer) emitConditionalIslandDropV2(
	binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1, pos frontend.Position,
) error {
	skip := -1
	if len(binding.islandGuards) != 0 {
		skip = l.newLabel()
		if err := l.emitCanonicalReleaseLeafGuards(
			canonicalReleaseLeaf{guards: binding.islandGuards}, skip, pos); err != nil {
			return err
		}
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
	l.emit(canonicalIslandReleaseInstr(ir.IRDropOwned, ref, pos))
	l.emit(canonicalIslandReleaseInstr(ir.IRIslandFree, ref, pos))
	if skip >= 0 {
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: pos})
	}
	return nil
}

func (f *canonicalReleaseFunction) islandResultGuardsMatchV2(
	fn ir.IRFunc, index int, result ir.IRIslandResultPlanV2,
) bool {
	site := f.leafPlanSites[index]
	for _, guard := range result.Guards {
		if site.islandResultRootKnown {
			local := site.islandResultRootLocal + guard.Slot
			if fn.Instrs[index].Kind == ir.IRCall {
				binding := canonicalReleaseBinding{local: local, slots: 1}
				if result.StatusSlot != 0 {
					guardResult := result
					guardResult.Slot = guard.Slot
					if !canonicalThrowingIslandResultStoredV2(fn, index, binding, guardResult) {
						return false
					}
				} else if !canonicalIslandResultStoredAfterV2(fn, index, binding, guard.Slot) {
					return false
				}
			} else if !canonicalIslandInputSlotLocalV2(fn, index, local, fn.ReturnSlots-1-guard.Slot) {
				return false
			}
			continue
		}
		if fn.Instrs[index].Kind == ir.IRCall {
			// Only a direct $return binding has no local guard storage. An
			// unresolved local result must not skip its discriminator proof.
			binding, found := f.bindings[result.Plan.BindingID]
			op, opFound := f.operations[result.Plan.ActionID]
			root, _, nested := strings.Cut(binding.localName, ".")
			if !found || !opFound || op.Kind != plir.OpCall || len(op.Outputs) == 0 ||
				binding.local != -1 || !nested || root != "$return" ||
				releaseValuePathV2(op.Outputs[0]) != root {
				return false
			}
			continue
		}
		value := guard.ExpectedOrdinal
		if guard.Kind == ir.IRIslandResultOptionalPresentV2 {
			value = 1
		}
		if canonicalIslandInputOriginV2(fn, index, -1, fn.ReturnSlots-1-guard.Slot, &value) {
			continue
		}
		if !f.islandForwardedGuardV2(fn, index, result, guard.Slot) {
			return false
		}
	}
	return true
}

func (f *canonicalReleaseFunction) islandForwardedGuardV2(
	fn ir.IRFunc, end int, result ir.IRIslandResultPlanV2, slot int,
) bool {
	for start := 0; start < end; start++ {
		call := fn.Instrs[start]
		if call.Kind != ir.IRCall || !f.islandResultPlansMatchV2(start, call) {
			continue
		}
		for _, produced := range call.IslandResultPlansV2 {
			if produced.Plan.BindingID != result.Plan.BindingID || produced.Slot != result.Slot ||
				produced.StatusSlot != result.StatusSlot || !slices.Equal(produced.Guards, result.Guards) {
				continue
			}
			if canonicalIslandResultReturnedV2(fn, start, end, slot) {
				return true
			}
		}
	}
	return false
}

// Trace one discriminator from the call output to the exact return operand.
// A branch or local store requires a separate proof and is refused here.
func canonicalIslandResultReturnedV2(fn ir.IRFunc, start, end, slot int) bool {
	above := fn.Instrs[start].RetSlots - 1 - slot
	if above < 0 {
		return false
	}
	for index := start + 1; index < end; index++ {
		if next, ok := canonicalIslandBudgetRestoreV2(fn, index, above); ok {
			index = next - 1
			continue
		}
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRLabel || instr.Kind == ir.IRJmp ||
			instr.Kind == ir.IRJmpIfZero || instr.Kind == ir.IRReturn {
			return false
		}
		pop, push, known := stackEffect(instr)
		if !known || pop < 0 || push < 0 || pop > above {
			return false
		}
		above += push - pop
	}
	return above == fn.ReturnSlots-1-slot
}

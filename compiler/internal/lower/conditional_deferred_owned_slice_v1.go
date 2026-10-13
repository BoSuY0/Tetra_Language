package lower

import (
	"fmt"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

type conditionalDeferredCleanupPlanV1 struct {
	shape semantics.ConditionalDeferredOwnedSliceV1
	arm   string
	other string
	guard string
}

func (f *canonicalReleaseFunction) bindConditionalDeferredCleanupPlansV1(
	checked semantics.CheckedFunc,
	prog plir.Function,
	planned allocplan.FunctionPlan,
) error {
	marked := plir.CheckedFunctionHasConditionalDeferredOwnedSliceV1(checked)
	for _, action := range prog.CleanupPlan {
		marked = marked || action.DeferredSource != "" || action.DeferredArm != "" ||
			action.DeferredConditionOp != ""
	}
	for _, op := range prog.Ops {
		marked = marked || op.DeferredExitOriginalV1 != "" || op.DeferredExitStagedV1 != "" ||
			op.DeferredExitStageOpV1 != ""
	}
	if !marked {
		return nil
	}
	// Derive required source copies before optional snapshot/orphan checks.
	var sources map[string]semantics.ConditionalDeferredOwnedSliceV1
	var err error
	if f.conditionalSourceContextV1 != nil {
		sources, err = plir.CheckedConditionalDeferredOwnedSliceSourcesV1(
			checked,
			prog,
			f.sourceCheckedProgramV1,
			f.conditionalSourceContextV1,
		)
	} else {
		sources, err = plir.CheckedConditionalDeferredOwnedSliceSourcesV1(
			checked,
			prog,
			f.sourceCheckedProgramV1,
		)
	}
	if err != nil {
		return err
	}
	f.conditionalDeferSourcesV1 = sources
	f.conditionalCleanupByPlanV1 = map[string]conditionalDeferredCleanupPlanV1{}
	type armPlan struct {
		action plir.CleanupAction
		plan   allocplan.ReleasePlanV1
		shape  semantics.ConditionalDeferredOwnedSliceV1
	}
	pairs := map[string][]armPlan{}
	for _, action := range prog.CleanupPlan {
		if action.DeferredSource == "" {
			continue
		}
		shape, known := sources[action.DeferredSource]
		binding, bound := f.bindings[action.ReleaseBindingID]
		if !known || !bound || binding.storage != canonicalReleaseStorageAllocation ||
			binding.localName != shape.Owner || len(binding.leaves) != 0 ||
			len(
				binding.binding.DropFlags,
			) != 0 || !plirOwnedSliceTypeForConditionalDeferV1(binding.binding.TypeName) {
			return canonicalReleaseUnsupported(f.name, "conditional deferred owner binding")
		}
		var release allocplan.ReleasePlanV1
		found := false
		for _, candidate := range planned.Releases {
			if candidate.ActionID != fmt.Sprintf("cleanup:%d", action.Order) {
				continue
			}
			if found || candidate.ID == "" || candidate.Role != plir.ReleaseUseDrop ||
				candidate.BindingID != action.ReleaseBindingID ||
				candidate.DescriptorID != action.ReleaseDescriptorID ||
				candidate.ActionSource != action.Source || len(candidate.GuardIDs) != 0 {
				return canonicalReleaseUnsupported(f.name, "conditional deferred arm plan")
			}
			release, found = candidate, true
		}
		if !found {
			return canonicalReleaseUnsupported(f.name, "missing conditional deferred arm plan")
		}
		pairs[action.DeferredConditionOp] = append(
			pairs[action.DeferredConditionOp],
			armPlan{action, release, shape},
		)
	}
	for guard, pair := range pairs {
		if len(pair) != 2 ||
			pair[0].action.DeferredArm != "then" ||
			pair[1].action.DeferredArm != "else" ||
			pair[0].plan.ID == pair[1].plan.ID ||
			pair[0].plan.BindingID != pair[1].plan.BindingID {
			return canonicalReleaseUnsupported(
				f.name,
				"conditional deferred plans are not distinct alternatives",
			)
		}
		f.conditionalCleanupByPlanV1[pair[0].plan.ID] = conditionalDeferredCleanupPlanV1{
			shape: pair[0].shape, arm: "then", other: pair[1].plan.ID, guard: guard,
		}
		f.conditionalCleanupByPlanV1[pair[1].plan.ID] = conditionalDeferredCleanupPlanV1{
			shape: pair[1].shape, arm: "else", other: pair[0].plan.ID, guard: guard,
		}
	}
	return nil
}

func plirOwnedSliceTypeForConditionalDeferV1(typeName string) bool {
	return len(typeName) > 2 && typeName[:2] == "[]"
}

func (f *canonicalReleaseFunction) verifyConditionalDeferredCleanupOrderV1(
	releases []allocplan.ReleasePlanV1,
) error {
	if f == nil {
		return nil
	}
	for index := 0; index < len(releases); index++ {
		arm, marked := f.conditionalCleanupByPlanV1[releases[index].ID]
		if !marked {
			continue
		}
		if arm.arm != "then" || index+1 >= len(releases) || releases[index+1].ID != arm.other {
			return canonicalReleaseUnsupported(f.name, "conditional deferred cleanup order")
		}
		other, found := f.conditionalCleanupByPlanV1[arm.other]
		if !found || other.arm != "else" || other.other != releases[index].ID ||
			other.guard != arm.guard {
			return canonicalReleaseUnsupported(f.name, "conditional deferred cleanup pair")
		}
		index++
	}
	return nil
}

func (l *lowerer) emitConditionalDeferredOwnedSliceCleanupV1(
	thenPlan allocplan.ReleasePlanV1,
	conditional conditionalDeferredCleanupPlanV1,
	pos frontend.Position,
) error {
	elsePlan, found := l.canonicalRelease.expected[conditional.other]
	thenBinding, thenFound := l.canonicalRelease.bindings[thenPlan.BindingID]
	elseBinding, elseFound := l.canonicalRelease.bindings[elsePlan.BindingID]
	if !found || !thenFound || !elseFound || thenPlan.BindingID != elsePlan.BindingID ||
		thenBinding.tokenValueID != elseBinding.tokenValueID ||
		thenBinding.local != elseBinding.local || conditional.arm != "then" {
		return canonicalReleaseUnsupported(l.canonicalRelease.name, "conditional deferred physical token")
	}
	tokenLocal, tokenFound := l.canonicalRelease.tokenLocals[thenBinding.tokenValueID]
	if !tokenFound {
		return canonicalReleaseUnsupported(l.canonicalRelease.name, "conditional deferred token local")
	}
	slots, err := l.lowerExpr(conditional.shape.Branch.Cond)
	if err != nil {
		return err
	}
	if slots != 1 {
		return canonicalReleaseUnsupported(l.canonicalRelease.name, "conditional deferred Bool condition")
	}
	elseLabel, joinLabel := l.newLabel(), l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: elseLabel, Pos: conditional.shape.Branch.At})
	emitArm := func(plan allocplan.ReleasePlanV1) {
		ref := releasePlanIRRef(plan)
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: thenBinding.local, Pos: pos})
		l.emit(l.canonicalAllocationReleaseInstr(ir.IRDropOwned, ref, tokenLocal, pos))
		l.emit(l.canonicalAllocationReleaseInstr(ir.IRReleaseAllocation, ref, tokenLocal, pos))
	}
	emitArm(thenPlan)
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: joinLabel, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: elseLabel, Pos: pos})
	emitArm(elsePlan)
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: joinLabel, Pos: pos})
	return nil
}

package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

type canonicalRawCallGroupV3 struct {
	instrs   []ir.IRInstr
	consumed []string
}

func (l *lowerer) lowerRawOwnerCallV3(call *frontend.CallExpr) (int, error) {
	f := l.canonicalRelease
	fail := func(reason string) (int, error) {
		return 0, fmt.Errorf("lower: raw owner call %s: %s", call.Name, reason)
	}
	if f == nil || !f.rawTryV1 || !l.inheritedMemoryCallABIV3 ||
		!semantics.IsMemoryRawOwnerCallV3(call, l.funcs) {
		return fail("missing source lifecycle or inherited memory boundary")
	}
	op := f.rawCallOpsV3[releaseSource(call.At)]
	sig := l.funcs[call.Name]
	summary, err := plir.FunctionSummaryFromFuncSig(call.Name, sig)
	if err != nil || op.RawCall == nil || op.CallTarget != call.Name ||
		!reflect.DeepEqual(summary, op.RawCall.Summary) {
		return fail("callee contract differs from the canonical call")
	}
	abi, err := deriveLinuxX64MemoryLoweringABI(
		call.Name, sig, l.types, l.releaseDescriptors, l.target,
		l.physicalOwnerTokenEnabled, l.inheritedMemoryCallABIV3Enabled,
	)
	if err != nil {
		return 0, err
	}
	if !abi.hasInheritedMemoryBinding() || len(abi.inheritedMemory.ParamTokenSlots) != 0 ||
		physicalResultSlots(0, abi) != 1 || abi.implicitSRetSlotsV2() != 0 {
		return fail("unsupported physical transport")
	}
	refs, produce, _, hasToken, err := f.takeCallPlans(call.At)
	if err != nil {
		return 0, err
	}
	if len(refs) == 0 || produce != (ir.IRReleasePlanRefV1{}) || hasToken {
		return fail("unexpected ownership plans")
	}
	group := canonicalRawCallGroupV3{}
	appendInstr := func(instr ir.IRInstr) { group.instrs = append(group.instrs, instr) }
	appendInstr(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0, Pos: call.At})
	appendInstr(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1, Pos: call.At})
	slots, consumed := 2, 0
	for index, arg := range call.Args {
		name := arg.(*frontend.IdentExpr).Name // The source predicate requires named inputs.
		local, ok := l.locals[name]
		if !ok || local.TypeName != sig.ParamTypes[index] || local.SlotCount < 1 || local.Base < 2 {
			return fail("argument storage differs from its parameter")
		}
		for offset := 0; offset < local.SlotCount; offset++ {
			appendInstr(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local.Base + offset, Pos: call.At})
		}
		slots += local.SlotCount
		if sig.ParamOwnership[index] != "consume" {
			continue
		}
		if !physicalabi.IsInheritedOwnedRawParamV3(sig, index, l.types) || consumed >= len(refs) {
			return fail("parameter lacks frozen raw authority")
		}
		binding, _, ok := f.bindingForRef(refs[consumed])
		if !ok || binding.localName != name || binding.local != local.Base ||
			binding.slots != local.SlotCount || binding.binding.TypeName != sig.ParamTypes[index] ||
			binding.binding.DescriptorID != sig.ParamReleaseDescriptors[index].DescriptorID {
			return fail("consumed record differs from its planned argument")
		}
		group.consumed = append(group.consumed, binding.binding.ID)
		consumed++
	}
	if consumed != len(refs) || slots != physicalParamSlots(0, abi) {
		return fail("argument or ownership coverage differs")
	}
	// The evaluation stack now carries the only transferable copies. Clear the
	// caller records before entering the callee, without creating scratch aliases.
	for _, id := range group.consumed {
		binding := f.bindings[id]
		for offset := 0; offset < binding.slots; offset++ {
			appendInstr(ir.IRInstr{Kind: ir.IRConstU64, Pos: call.At})
			appendInstr(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local + offset, Pos: call.At})
		}
	}
	instr := ir.IRInstr{Kind: ir.IRCall, Name: call.Name, ArgSlots: slots, RetSlots: 1, Pos: call.At}
	if len(refs) == 1 {
		instr.ReleaseConsumePlan = refs[0]
	} else {
		instr.ReleaseConsumePlans = append([]ir.IRReleasePlanRefV1(nil), refs...)
	}
	appendInstr(instr)
	if f.rawCallGroupsV3 == nil {
		f.rawCallGroupsV3 = map[string]canonicalRawCallGroupV3{}
	}
	for _, ref := range refs {
		if _, exists := f.rawCallGroupsV3[ref.PlanID]; exists {
			return fail("duplicate call plan")
		}
		f.rawCallGroupsV3[ref.PlanID] = group
	}
	for _, id := range group.consumed {
		if err := l.emitRawOwnerLoanCleanupV1(id, "call", call.At); err != nil {
			return 0, err
		}
	}
	for _, instr := range group.instrs {
		if instr.ReleaseConsumePlans != nil {
			instr.ReleaseConsumePlans = append([]ir.IRReleasePlanRefV1(nil), instr.ReleaseConsumePlans...)
		}
		l.emit(instr)
	}
	return 1, nil
}

func (f *canonicalReleaseFunction) canonicalRawCallGroupValidV3(
	fn ir.IRFunc, index int, planID string,
) bool {
	group, ok := f.rawCallGroupsV3[planID]
	if !ok || !fn.UsesInheritedMemoryBindingV3 || fn.ParamSlots < 2 ||
		len(group.instrs) == 0 || index >= len(fn.Instrs) || index+1 < len(group.instrs) {
		return false
	}
	return reflect.DeepEqual(fn.Instrs[index+1-len(group.instrs):index+1], group.instrs)
}

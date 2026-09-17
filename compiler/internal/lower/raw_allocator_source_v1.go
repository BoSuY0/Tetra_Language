package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

func (l *lowerer) lowerRawAllocatorV1(call *frontend.CallExpr) (int, error) {
	if !l.inheritedMemoryCallABIV3 || l.canonicalRelease == nil || len(call.Args) != 1 {
		return 0, fmt.Errorf("lower: raw allocator requires canonical inherited memory v3")
	}
	ref, err := l.canonicalRelease.takeProduce(call.At)
	if err != nil {
		return 0, err
	}
	binding, _, ok := l.canonicalRelease.bindingForRef(ref)
	if !ok || ref.PlanID == "" || binding.storage != canonicalReleaseStorageRawAllocator {
		return 0, fmt.Errorf("lower: raw allocator has no authenticated local birth")
	}
	slots, err := l.lowerExpr(call.Args[0])
	if err != nil {
		return 0, err
	}
	if slots != 1 {
		return 0, fmt.Errorf("lower: raw allocator requires one capability slot")
	}
	l.emit(ir.IRInstr{Kind: ir.IRRawAllocatorV1, ReleasePlan: ref, Pos: call.At})
	return 2, nil
}

func canonicalRawAllocatorBirthValidV1(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if !fn.UsesInheritedMemoryBindingV3 || index+2 >= len(fn.Instrs) || binding.slots != 2 {
		return false
	}
	instr := fn.Instrs[index]
	if !reflect.DeepEqual(instr, ir.IRInstr{
		Kind: ir.IRRawAllocatorV1, ReleasePlan: ref, Pos: instr.Pos,
	}) {
		return false
	}
	for offset := 0; offset < 2; offset++ {
		store := fn.Instrs[index+1+offset]
		if !reflect.DeepEqual(store, ir.IRInstr{
			Kind: ir.IRStoreLocal, Local: binding.local + 1 - offset, Pos: store.Pos,
		}) {
			return false
		}
	}
	return true
}

func (l *lowerer) emitCanonicalRawAllocatorDropV1(
	binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1, pos frontend.Position,
) error {
	if binding.storage != canonicalReleaseStorageRawAllocator || binding.slots != 2 ||
		len(l.canonicalRelease.cleanupGroupsV1[ref.PlanID]) != 0 {
		return fmt.Errorf("lower: invalid or repeated raw allocator cleanup")
	}
	start := len(l.instrs)
	for offset := 0; offset < 2; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + offset, Pos: pos})
	}
	l.emit(ir.IRInstr{Kind: ir.IRRawAllocatorDropV1, ReleasePlan: ref, Pos: pos})
	for offset := 0; offset < 2; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstU64, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local + offset, Pos: pos})
	}
	if l.canonicalRelease.cleanupGroupsV1 == nil {
		l.canonicalRelease.cleanupGroupsV1 = map[string][]ir.IRInstr{}
	}
	l.canonicalRelease.cleanupGroupsV1[ref.PlanID] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	return nil
}

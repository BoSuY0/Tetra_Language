package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) lowerRawFreedV1(expr *frontend.FieldAccessExpr) (int, error) {
	f := l.canonicalRelease
	if f == nil || !f.rawTryV1 || !l.inheritedMemoryCallABIV3Enabled ||
		!semantics.MemoryRawTypeMatchesV1("raw.FreeResult", l.types["raw.FreeResult"]) {
		return 0, fmt.Errorf("lower: inactive raw wrapper lacks its canonical lifecycle")
	}
	ref, err := f.takeProduce(expr.At)
	if err != nil {
		return 0, err
	}
	binding, _, ok := f.bindingForRef(ref)
	if !ok || binding.storage != canonicalReleaseStorageRawFreeResult || binding.slots != 7 {
		return 0, fmt.Errorf("lower: inactive raw wrapper has no exact local binding")
	}
	for i := 0; i < 7; i++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstU64, Pos: expr.At})
	}
	l.instrs[len(l.instrs)-1].ReleasePlan = ref
	return 7, nil
}

func canonicalRawFreedBirthValidV1(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if index < 6 || index+7 >= len(fn.Instrs) ||
		binding.storage != canonicalReleaseStorageRawFreeResult || binding.slots != 7 {
		return false
	}
	for offset := 0; offset < 7; offset++ {
		constant := fn.Instrs[index-6+offset]
		want := ir.IRInstr{Kind: ir.IRConstU64, Pos: constant.Pos}
		if offset == 6 {
			want.ReleasePlan = ref
		}
		if !reflect.DeepEqual(constant, want) {
			return false
		}
		store := fn.Instrs[index+1+offset]
		if !reflect.DeepEqual(store, ir.IRInstr{
			Kind: ir.IRStoreLocal, Local: binding.local + 6 - offset, Pos: store.Pos,
		}) {
			return false
		}
	}
	return true
}

func (l *lowerer) emitRawFreedCleanupV1(
	binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1, pos frontend.Position,
) {
	for offset := 0; offset < 7; offset++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstU64, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local + offset, Pos: pos})
	}
	l.instrs[len(l.instrs)-1].ReleasePlan = ref
}

func (f *canonicalReleaseFunction) canonicalRawFreedCleanupValidV1(fn ir.IRFunc, index int) bool {
	if index < 13 || index >= len(fn.Instrs) {
		return false
	}
	ref := fn.Instrs[index].ReleasePlan
	binding, _, ok := f.bindingForRef(ref)
	if !ok || !f.rawFreedBindingsV1[binding.binding.ID] || binding.slots != 7 ||
		binding.storage != canonicalReleaseStorageRawFreeResult {
		return false
	}
	for offset := 0; offset < 7; offset++ {
		constant, store := fn.Instrs[index-13+offset*2], fn.Instrs[index-12+offset*2]
		want := ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local + offset, Pos: store.Pos}
		if offset == 6 {
			want.ReleasePlan = ref
		}
		if !reflect.DeepEqual(constant, ir.IRInstr{Kind: ir.IRConstU64, Pos: constant.Pos}) ||
			!reflect.DeepEqual(store, want) {
			return false
		}
	}
	return true
}

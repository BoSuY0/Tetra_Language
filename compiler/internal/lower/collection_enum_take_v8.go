package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

func (l *lowerer) lowerCollectionEnumIndexV8(
	index *frontend.IndexExpr, elemType string,
) (bool, int, error) {
	baseType, err := l.inferExprType(index.Base)
	info := l.types[baseType]
	if err != nil || info == nil || info.CollectionElement == nil ||
		info.CollectionElement.EnumV7 == nil {
		return false, 0, err
	}
	layout := info.CollectionElement
	if layout.EnumV7.ElementType != elemType || l.canonicalRelease == nil {
		return true, 0, canonicalReleaseUnsupported(baseType, "enum index checked layout")
	}
	plans := l.takeCollectionProducePlansV1(index.At)
	instr := ir.IRInstr{Kind: ir.IRCollectionLoadV1, Pos: index.At}
	applyCollectionLayoutV1(&instr, layout)
	if len(plans) != 0 {
		if len(plans) != 1 {
			return true, 0, canonicalReleaseUnsupported(baseType, "enum take exact sum claim")
		}
		binding := l.canonicalRelease.bindings[plans[0].BindingID]
		tokens, proved := l.canonicalRelease.collectionEnumBindingV7(binding, layout)
		if !proved {
			return true, 0, canonicalReleaseUnsupported(baseType, "enum take guarded tokens")
		}
		instr.Kind, instr.CollectionTokenLocals = ir.IRCollectionTakeV1, tokens
		instr.ReleaseProducePlan = releasePlanIRRef(plans[0])
	}
	l.emit(instr)
	return true, int(layout.ValueBytes / 8), nil
}

func (f *canonicalReleaseFunction) collectionEnumTakeAtV8(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if f == nil || index < 0 || index >= len(fn.Instrs) {
		return false
	}
	instr := fn.Instrs[index]
	op, found := f.operations[ref.ActionID]
	plan, planned := f.expected[ref.PlanID]
	info := f.types[binding.binding.TypeName]
	if instr.Kind != ir.IRCollectionTakeV1 || instr.CollectionEnumV7 == nil ||
		!found || !planned || plan.Role != plir.ReleaseUseProduce || releasePlanIRRef(plan) != ref ||
		instr.ReleaseProducePlan != ref || op.Kind != plir.OpIndexLoad ||
		op.Source != releaseSource(instr.Pos) || len(op.Inputs) != 2 || len(op.Outputs) != 1 ||
		op.Outputs[0] != binding.binding.ValueID || info == nil || info.CollectionValue == nil ||
		op.Note != fmt.Sprintf("collection_enum_take_v8 stride:%d", info.CollectionValue.Stride) ||
		!canonicalReleaseBindingRangeStoredAfter(fn, index, binding) {
		return false
	}
	tokens, proved := f.collectionEnumBindingV7(binding, info.CollectionValue)
	if !proved || !reflect.DeepEqual(tokens, instr.CollectionTokenLocals) {
		return false
	}
	for _, token := range binding.binding.Tokens {
		if token.Allocation != (releasecontract.ReleaseAllocationRefV1{
			Kind: releasecontract.ReleaseAllocationInherited,
		}) {
			return false
		}
	}
	return f.collectionEnumTakeSourceV8(op, binding)
}

func (f *canonicalReleaseFunction) collectionEnumTakeSourceV8(
	op plir.Operation, binding canonicalReleaseBinding,
) bool {
	found := false
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				index, indexed := stmt.Value.(*frontend.IndexExpr)
				if !indexed || stmt.Name != binding.localName || releaseSource(index.At) != op.Source {
					continue
				}
				base, direct := index.Base.(*frontend.IdentExpr)
				baseType := f.collectionNestedPathTypeV7(collectionNestedSourcePathV7(index.Base))
				info := f.types[baseType]
				baseProved := direct && op.Inputs[0] == base.Name ||
					f.closureCollectionFieldBaseV12(
						semanticsCheckedFuncV12(f), index.Base, baseType, op.Inputs[0],
					)
				baseProved = baseProved || f.collectionEnumStructFieldBaseV14(
					semanticsCheckedFuncV12(f), index.Base, baseType, op.Inputs[0],
				)
				found = baseProved && info != nil && info.ElemType == binding.binding.TypeName &&
					info.CollectionElement != nil && info.CollectionElement.EnumV7 != nil &&
					op.Inputs[0] == collectionNestedSourcePathV7(index.Base)
			case *frontend.WhileStmt:
				walk(stmt.Body)
			case *frontend.IfStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			case *frontend.MatchStmt:
				for _, arm := range stmt.Cases {
					walk(arm.Body)
				}
			}
		}
	}
	walk(f.sourceBody)
	return found
}

// A multi-leaf birth has one final sum produce marker. Earlier transfers are
// admitted only inside its immutable, source-bound emitted sequence.
func (f *canonicalReleaseFunction) collectionEnumBirthTransferAtV8(
	fn ir.IRFunc, index int, ref ir.IRReleasePlanRefV1,
) bool {
	for i := index + 1; i < len(fn.Instrs); i++ {
		produce := fn.Instrs[i].ReleaseProducePlan
		if produce.ActionID != ref.ActionID || produce.ActionSource != ref.ActionSource {
			continue
		}
		proof, found := f.collectionEnumBirthsV7[produce.PlanID]
		if !found || index < i-proof.InstructionCount+1 ||
			!f.collectionEnumBirthAtV7(fn, i, f.bindings[produce.BindingID], produce) {
			return false
		}
		operation := f.operations[ref.ActionID]
		if operation.CollectionEnumBirthV8 == nil || index+1 >= i+1 ||
			fn.Instrs[index].ReleaseTransferPlan != ref ||
			fn.Instrs[index+1].Kind != ir.IRStoreLocal {
			return false
		}
		return true
	}
	return false
}

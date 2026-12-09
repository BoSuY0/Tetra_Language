package lower

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/sema/semantics"
)

func (f *canonicalReleaseFunction) collectionEnumActiveLeavesV12(
	stmt *frontend.LetStmt,
	info *semantics.TypeInfo,
	op plir.Operation,
) (map[string]bool, bool, error) {
	if op.CollectionEnumBirthV8 == nil || op.CollectionEnumBirthV8.ActiveLeavesV12 == nil {
		return nil, false, nil
	}
	var checked *semantics.CheckedFunc
	if f.sourceCheckedProgramV1 != nil {
		for i := range f.sourceCheckedProgramV1.Funcs {
			candidate := &f.sourceCheckedProgramV1.Funcs[i]
			if candidate.Name == f.name {
				checked = candidate
				break
			}
		}
	}
	if checked == nil || checked.Decl == nil || info == nil {
		return nil, true, canonicalReleaseUnsupported(
			f.name, "nested enum local source function",
		)
	}
	paths, exact := semantics.HeapEnumActiveLeafPathsV12(
		checked.Decl, info.Name, stmt.Value, f.types, checked.Module, checked.Imports,
	)
	want := *op.CollectionEnumBirthV8.ActiveLeavesV12
	if !exact || !slices.Equal(paths, want) {
		return nil, true, canonicalReleaseUnsupported(
			f.name, "nested enum local active leaves",
		)
	}
	active := make(map[string]bool, len(paths))
	for _, path := range paths {
		if active[path] {
			return nil, true, fmt.Errorf("duplicate nested enum active leaf %s", path)
		}
		active[path] = true
	}
	return active, true, nil
}

type collectionEnumBirthProofV7 struct {
	Source, Binding  string
	Encoded          []byte
	InstructionCount int
}

func (l *lowerer) emitCollectionEnumLocalV7(stmt *frontend.LetStmt) (bool, error) {
	f := l.canonicalRelease
	if f == nil || !f.collectionOptionalExplicitV4() {
		return false, nil
	}
	var operation plir.Operation
	for _, op := range f.operations {
		if plir.CollectionEnumBirthV7(op) && op.Source == releaseSource(stmt.At) &&
			len(op.Outputs) == 1 && op.Outputs[0] == stmt.Name {
			operation = op
			break
		}
	}
	if operation.ID == "" {
		return false, nil
	}
	plans := f.produceBySource[operation.Source]
	if len(plans) != 1 {
		return true, canonicalReleaseUnsupported(f.name, "enum exact local birth")
	}
	produce := plans[0]
	to := f.bindings[produce.BindingID]
	info := f.types[to.binding.TypeName]
	if info == nil || info.CollectionValue == nil || info.CollectionValue.EnumV7 == nil {
		return true, canonicalReleaseUnsupported(f.name, "enum local checked layout")
	}
	tokens, proved := f.collectionEnumBindingV7(to, info.CollectionValue)
	if !proved {
		return true, canonicalReleaseUnsupported(f.name, "enum local guarded claim")
	}
	caseName := ""
	switch value := stmt.Value.(type) {
	case *frontend.CallExpr:
		at := strings.LastIndex(value.Name, ".")
		if at >= 0 && value.Name[:at] == info.Name {
			caseName = value.Name[at+1:]
		}
	case *frontend.FieldAccessExpr:
		base, direct := value.Base.(*frontend.IdentExpr)
		if direct && base.Name == info.Name {
			caseName = value.Field
		}
	}
	variant, found := info.CaseMap[caseName]
	if !found || operation.Note != fmt.Sprintf(
		"collection enum guarded birth v7:%d", variant.Ordinal,
	) {
		return true, canonicalReleaseUnsupported(f.name, "enum local source case")
	}
	activeLeavesV12, nestedGuardsV12, err := f.collectionEnumActiveLeavesV12(
		stmt, info, operation,
	)
	if err != nil {
		return true, err
	}
	start := len(l.instrs)
	slots, err := l.lowerExprAs(stmt.Value, info.Name)
	if err != nil {
		return true, err
	}
	if slots != to.slots {
		return true, canonicalReleaseUnsupported(f.name, "enum local value slots")
	}
	for slot := slots - 1; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: to.local + slot, Pos: stmt.At})
	}
	transfers := f.transferBySource[operation.Source]
	used := make([]bool, len(transfers))
	for i, leaf := range info.CollectionValue.EnumV7.Leaves {
		active := leaf.Ordinal == variant.Ordinal
		if nestedGuardsV12 {
			active = activeLeavesV12[leaf.Path]
		}
		if active {
			matched := false
			for j, plan := range transfers {
				from := f.bindings[plan.BindingID]
				mapped := from.localName == stmt.Name+"."+leaf.Path
				if operation.CollectionEnumBirthV8 != nil {
					mapped = false
					for _, payload := range operation.CollectionEnumBirthV8.Payloads {
						mapped = mapped || payload.LeafPath == leaf.Path && payload.BindingID == plan.BindingID
					}
				}
				if used[j] || from.composite || !mapped {
					continue
				}
				fromToken, known := f.tokenLocals[from.tokenValueID]
				if !known || fromToken == tokens[i] {
					return true, canonicalReleaseUnsupported(f.name, "enum token origin")
				}
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: fromToken, Pos: stmt.At,
					ReleaseTransferPlan: releasePlanIRRef(plan), HasOwnerToken: true, OwnerTokenLocal: fromToken})
				used[j], matched = true, true
				break
			}
			if !matched {
				return true, canonicalReleaseUnsupported(f.name, "enum active payload transfer")
			}
		} else {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: stmt.At})
		}
		store := ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokens[i], Pos: stmt.At}
		if i == len(tokens)-1 {
			store.ReleaseProducePlan = releasePlanIRRef(produce)
		}
		l.emit(store)
		l.islandSliceOwnerTokens[stmt.Name+"."+leaf.Path] = tokens[i]
	}
	for _, transferred := range used {
		if !transferred {
			return true, canonicalReleaseUnsupported(f.name, "enum extraneous transfer")
		}
	}
	if f.collectionEnumBirthsV7 == nil {
		f.collectionEnumBirthsV7 = map[string]collectionEnumBirthProofV7{}
	}
	sequence, err := json.Marshal(l.instrs[start:])
	if err != nil {
		return true, err
	}
	f.collectionEnumBirthsV7[produce.ID] = collectionEnumBirthProofV7{
		Source: operation.Source, Binding: to.binding.ID,
		Encoded: sequence, InstructionCount: len(l.instrs) - start,
	}
	delete(f.produceBySource, operation.Source)
	delete(f.transferBySource, operation.Source)
	return true, nil
}

func (f *canonicalReleaseFunction) collectionEnumBirthAtV7(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	proof, found := f.collectionEnumBirthsV7[ref.PlanID]
	if !found || proof.InstructionCount < 1 || index < proof.InstructionCount-1 ||
		proof.Binding != binding.binding.ID ||
		proof.Source != releaseSource(fn.Instrs[index].Pos) ||
		fn.Instrs[index].ReleaseProducePlan != ref {
		return false
	}
	actual, err := json.Marshal(fn.Instrs[index-proof.InstructionCount+1 : index+1])
	if err != nil || !bytes.Equal(proof.Encoded, actual) {
		return false
	}
	op, found := f.operations[ref.ActionID]
	return found && plir.CollectionEnumBirthV7(op) && op.Source == proof.Source
}

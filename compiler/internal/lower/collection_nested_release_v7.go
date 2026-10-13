package lower

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

type collectionNestedSiteV7 struct {
	Kind   ir.IRInstrKind
	Source string
	Layout *semantics.CollectionElementLayoutV1
	Tree   *ir.CollectionNestedElementV7
}

func (f *canonicalReleaseFunction) shiftCollectionNestedSitesV7(start, offset int) {
	if f == nil || offset == 0 {
		return
	}
	shifted := map[int]collectionNestedSiteV7{}
	for index, proof := range f.collectionNestedSitesV7 {
		if index >= start {
			index += offset
		}
		shifted[index] = proof
	}
	f.collectionNestedSitesV7 = shifted
	enums := map[int]collectionEnumSiteV7{}
	for index, proof := range f.collectionEnumSitesV7 {
		if index >= start {
			index += offset
		}
		enums[index] = proof
	}
	f.collectionEnumSitesV7 = enums
}

// A literal moves a field's named owner without renaming its binding. Bind
// that alias to the checked literal and the exact transfer operation.
func (l *lowerer) collectionNestedLeafSourceV7(
	plan allocplan.ReleasePlanV1, leaf semantics.CollectionOwnedLeafLayoutV1,
	binding canonicalReleaseBinding,
) bool {
	f := l.canonicalRelease
	if f == nil || !f.collectionOptionalExplicitV4() {
		return false
	}
	declarations := map[string]frontend.Expr{}
	found := false
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				declarations[stmt.Name] = stmt.Value
			case *frontend.AssignStmt:
				index, indexed := stmt.Target.(*frontend.IndexExpr)
				source, named := stmt.Value.(*frontend.IdentExpr)
				if !indexed || !named || releaseSource(stmt.At) != plan.ActionSource {
					continue
				}
				info := f.types[f.collectionNestedPathTypeV7(collectionNestedSourcePathV7(index.Base))]
				if info == nil || info.CollectionElement == nil || info.CollectionElement.NestedV7 == nil {
					continue
				}
				value := declarations[source.Name]
				for _, field := range strings.Split(leaf.Path, ".") {
					literal, direct := value.(*frontend.StructLitExpr)
					value = nil
					if direct {
						for _, item := range literal.Fields {
							if item.Name == field {
								value = item.Value
							}
						}
					}
				}
				owner, direct := value.(*frontend.IdentExpr)
				found = direct && owner.Name == binding.localName &&
					binding.binding.TypeName == leaf.TypeName
			case *frontend.WhileStmt:
				walk(stmt.Body)
			case *frontend.IfStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			}
		}
	}
	walk(f.sourceBody)
	return found
}

func collectionNestedSourcePathV7(expr frontend.Expr) string {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return value.Name
	case *frontend.FieldAccessExpr:
		if base := collectionNestedSourcePathV7(value.Base); base != "" {
			return base + "." + value.Field
		}
	}
	return ""
}

func collectionNestedIRLayoutV7(
	layout *semantics.CollectionElementLayoutV1,
) *ir.CollectionNestedElementV7 {
	if layout == nil || layout.NestedV7 == nil {
		return nil
	}
	tree := &ir.CollectionNestedElementV7{
		Children: make([]*ir.CollectionNestedRecordV7, len(layout.OwnedLeaves)),
	}
	for i, child := range layout.NestedV7.Children {
		if child == nil {
			continue
		}
		record := &ir.CollectionNestedRecordV7{
			Stride: child.Stride, ValueBytes: child.ValueBytes, FrameLocal: -1,
			SlotOffsets: append([]uint32(nil), child.ValueSlotOffsets...),
			OptionalV4:  collectionOptionalIRLayoutV4(child.OptionalV4),
			EnumV7:      collectionEnumIRLayoutV7(child.EnumV7),
			NestedV7:    collectionNestedIRLayoutV7(child),
		}
		for _, leaf := range child.OwnedLeaves {
			record.ValueOffsets = append(record.ValueOffsets, leaf.ValueOffset)
			record.TokenOffsets = append(record.TokenOffsets, leaf.TokenOffset)
			record.LiveOffsets = append(record.LiveOffsets, leaf.LiveOffset)
		}
		tree.Children[i] = record
	}
	return tree
}

func (f *canonicalReleaseFunction) collectionNestedPathTypeV7(path string) string {
	if f.sourceCheckedProgramV1 == nil {
		return ""
	}
	parts := strings.Split(path, ".")
	for _, fn := range f.sourceCheckedProgramV1.Funcs {
		if fn.Name != f.name {
			continue
		}
		name := fn.Locals[parts[0]].TypeName
		for _, field := range parts[1:] {
			info := f.types[name]
			if info == nil || info.Kind != semantics.TypeStruct {
				return ""
			}
			name = info.FieldMap[field].TypeName
		}
		return name
	}
	return ""
}

func (f *canonicalReleaseFunction) collectionNestedSourceLayoutV7(
	instr ir.IRInstr,
) *semantics.CollectionElementLayoutV1 {
	if f == nil {
		return nil
	}
	if instr.Kind == ir.IRCollectionMakeV1 || instr.Kind == ir.IRDropOwned {
		if layout, _ := f.collectionNestedDropLeafLayoutV7(instr); layout != nil {
			return layout
		}
		binding, _, found := f.bindingForRef(instr.ReleasePlan)
		if !found {
			return nil
		}
		if info := f.types[binding.binding.TypeName]; info != nil {
			return info.CollectionElement
		}
		return nil
	}
	if instr.Kind != ir.IRCollectionLoadV1 && instr.Kind != ir.IRCollectionTakeV1 &&
		instr.Kind != ir.IRCollectionPutV1 {
		return nil
	}
	for _, op := range f.operations {
		if op.Source != releaseSource(instr.Pos) || len(op.Inputs) < 2 ||
			(op.Kind != plir.OpIndexLoad && op.Kind != plir.OpIndexStore) {
			continue
		}
		if info := f.types[f.collectionNestedPathTypeV7(op.Inputs[0])]; info != nil {
			return info.CollectionElement
		}
	}
	return nil
}

func (f *canonicalReleaseFunction) collectionNestedDropLeafLayoutV7(
	instr ir.IRInstr,
) (*semantics.CollectionElementLayoutV1, int) {
	if instr.Kind != ir.IRDropOwned || instr.ReleaseLeafPath == "" {
		return nil, -1
	}
	binding := f.bindings[instr.ReleasePlan.BindingID]
	if !binding.composite {
		return nil, -1
	}
	leaf, found := canonicalReleaseLeafForPath(binding.leaves, instr.ReleaseLeafPath)
	if !found || leaf.storage != canonicalReleaseStorageAllocation || leaf.slots != 2 ||
		leaf.descriptorID != instr.ReleaseLeafDescriptor {
		return nil, -1
	}
	name := collectionLeafTypeV8(binding.binding.TypeName, leaf.path, f.types)
	info := f.types[name]
	if info == nil || info.CollectionElement == nil {
		return nil, -1
	}
	return info.CollectionElement, leaf.local
}

// emitRaw calls this after the instruction has its verified release references.
// Proof state holds a deep copy. Mutating the emitted IR cannot restamp it.
func (l *lowerer) prepareCollectionNestedInstructionV7(instr *ir.IRInstr) {
	f := l.canonicalRelease
	if f == nil || !f.collectionOptionalExplicitV4() {
		return
	}
	layout := f.collectionNestedSourceLayoutV7(*instr)
	if layout == nil || layout.NestedV7 == nil {
		return
	}
	if leafLayout, local := f.collectionNestedDropLeafLayoutV7(*instr); leafLayout != nil {
		instr.CollectionLengthLocal = local + 1
		frame := l.allocScratchSlots(3)
		instr.CollectionBaseLocal, instr.CollectionIndexLocal = frame, frame+1
		instr.CollectionAddressLocal = frame + 2
	}
	instr.CollectionValueOffsets = nil
	instr.CollectionTokenOffsets = nil
	instr.CollectionLiveOffsets = nil
	applyCollectionLayoutV1(instr, layout)
	if instr.Kind == ir.IRDropOwned || instr.Kind == ir.IRCollectionMakeV1 {
		instr.ArgSlots = len(layout.ValueSlotOffsets)
	}
	instr.CollectionNestedV7 = collectionNestedIRLayoutV7(layout)
	if instr.Kind == ir.IRDropOwned || instr.Kind == ir.IRCollectionPutV1 {
		var frame func(*ir.CollectionNestedElementV7)
		frame = func(tree *ir.CollectionNestedElementV7) {
			if tree == nil {
				return
			}
			for _, child := range tree.Children {
				if child != nil {
					child.FrameLocal = l.allocScratchSlots(4)
					frame(child.NestedV7)
				}
			}
		}
		frame(instr.CollectionNestedV7)
	}
	if f.collectionNestedSitesV7 == nil {
		f.collectionNestedSitesV7 = map[int]collectionNestedSiteV7{}
	}
	f.collectionNestedSitesV7[len(l.instrs)] = collectionNestedSiteV7{
		Kind: instr.Kind, Source: releaseSource(instr.Pos), Layout: layout,
		Tree: ir.CloneCollectionNestedV7(instr.CollectionNestedV7),
	}
}

func (f *canonicalReleaseFunction) validateCollectionNestedIRV7(fn ir.IRFunc) error {
	seen := 0
	for index, instr := range fn.Instrs {
		proof, required := f.collectionNestedSitesV7[index]
		layout := f.collectionNestedSourceLayoutV7(instr)
		expected := layout != nil && layout.NestedV7 != nil
		if !required && instr.CollectionNestedV7 == nil && !expected {
			continue
		}
		if !f.collectionOptionalExplicitV4() || !required || !expected ||
			instr.Kind != proof.Kind || releaseSource(instr.Pos) != proof.Source ||
			!reflect.DeepEqual(layout, proof.Layout) ||
			!reflect.DeepEqual(instr.CollectionNestedV7, proof.Tree) {
			return canonicalReleaseUnsupported(f.name, fmt.Sprintf(
				"nested collection source walk changed at %d (kind %v, required %t, expected %t)",
				index, instr.Kind, required, expected))
		}
		physical := ir.IRInstr{}
		applyCollectionLayoutV1(&physical, layout)
		if instr.CollectionStride != physical.CollectionStride ||
			instr.ArgSlots != len(layout.ValueSlotOffsets) ||
			!reflect.DeepEqual(instr.CollectionSlotOffsets, physical.CollectionSlotOffsets) ||
			!reflect.DeepEqual(instr.CollectionValueOffsets, physical.CollectionValueOffsets) ||
			!reflect.DeepEqual(instr.CollectionTokenOffsets, physical.CollectionTokenOffsets) ||
			!reflect.DeepEqual(instr.CollectionLiveOffsets, physical.CollectionLiveOffsets) {
			return canonicalReleaseUnsupported(f.name, "nested collection root layout changed")
		}
		seen++
		if err := ir.ValidateCollectionNestedInstructionV7(instr, fn.LocalSlots); err != nil {
			return err
		}
		plain := ir.CloneCollectionNestedV7(instr.CollectionNestedV7)
		var strip func(*ir.CollectionNestedElementV7)
		strip = func(tree *ir.CollectionNestedElementV7) {
			if tree != nil {
				for _, child := range tree.Children {
					if child != nil {
						child.FrameLocal = -1
						strip(child.NestedV7)
					}
				}
			}
		}
		strip(plain)
		if !reflect.DeepEqual(plain, collectionNestedIRLayoutV7(layout)) {
			return fmt.Errorf("nested collection child walk differs from its checked type")
		}
	}
	if seen != len(f.collectionNestedSitesV7) {
		return canonicalReleaseUnsupported(f.name, "nested collection walk was removed")
	}
	return nil
}

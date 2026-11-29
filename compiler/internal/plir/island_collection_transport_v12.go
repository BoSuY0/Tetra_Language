package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const (
	islandCollectionPutV12  = "put"
	islandCollectionTakeV12 = "take"
)

// IslandCollectionTransportV12 authenticates the one Island leaf carried by
// a checked collection put or take. The element's private token word mirrors
// the capability while the slot is live; it is not allocation authority.
type IslandCollectionTransportV12 struct {
	Mode                   string `json:"mode"`
	CollectionType         string `json:"collection_type"`
	CollectionDescriptorID string `json:"collection_descriptor_id"`
	IslandDescriptorID     string `json:"island_descriptor_id"`
	Stride                 uint32 `json:"stride"`
	LeafPath               string `json:"leaf_path"`
}

func islandCollectionLiteralLeafV12(
	expr frontend.Expr,
	typeName string,
	leafPath string,
	types map[string]*semantics.TypeInfo,
) (frontend.Expr, bool) {
	current := expr
	currentType := typeName
	for _, segment := range strings.Split(leafPath, ".") {
		literal, ok := current.(*frontend.StructLitExpr)
		info := types[currentType]
		if !ok || literal == nil || info == nil || info.Kind != semantics.TypeStruct {
			return nil, false
		}
		field, found := info.FieldMap[segment]
		if !found {
			return nil, false
		}
		var next frontend.Expr
		for _, init := range literal.Fields {
			if init.Name == segment {
				next = init.Value
				break
			}
		}
		if next == nil {
			return nil, false
		}
		current = next
		currentType = field.TypeName
	}
	return current, currentType == "island"
}

func (b *builder) islandCollectionTransportFactV12(
	mode string,
	index *frontend.IndexExpr,
	layout *semantics.CollectionElementLayoutV1,
) (*IslandCollectionTransportV12, bool) {
	if b == nil || index == nil || layout == nil ||
		len(layout.OwnedLeaves) != 1 || !layout.OwnedLeaves[0].IslandV12 {
		return nil, false
	}
	collectionType := b.typeNameForValuePath(exprPath(index.Base))
	collectionDescriptorID, err := semantics.OwnedAllocationDescriptorIDV1(collectionType)
	if err != nil {
		return nil, false
	}
	islandDescriptorID, err := semantics.IslandReleaseDescriptorIDV12()
	if err != nil {
		return nil, false
	}
	return &IslandCollectionTransportV12{
		Mode:                   mode,
		CollectionType:         collectionType,
		CollectionDescriptorID: collectionDescriptorID,
		IslandDescriptorID:     islandDescriptorID,
		Stride:                 layout.Stride,
		LeafPath:               layout.OwnedLeaves[0].Path,
	}, true
}

func (b *builder) walkIslandCollectionPutV12(
	stmt *frontend.AssignStmt,
	index *frontend.IndexExpr,
	layout *semantics.CollectionElementLayoutV1,
) bool {
	if b == nil || stmt == nil || !b.fn.ExplicitMemoryRuntimeV2 ||
		!b.fn.IslandCollectionStoresV12[stmt] {
		return false
	}
	fact, ok := b.islandCollectionTransportFactV12(
		islandCollectionPutV12, index, layout,
	)
	if !ok {
		b.setReleaseError("plir: checked Island collection put has no exact layout")
		return true
	}
	elementType, _, layoutOK := b.collectionIndexLayoutV1(index)
	if !layoutOK {
		b.setReleaseError("plir: checked Island collection put lost its element layout")
		return true
	}
	sourceExpr, exact := islandCollectionLiteralLeafV12(
		stmt.Value, elementType, fact.LeafPath, b.types,
	)
	sourcePath := exprPath(sourceExpr)
	sourceBinding, found := b.releaseBindingForValue(sourcePath)
	if !exact || sourcePath == "" || !found || sourceBinding.TypeName != "island" ||
		sourceBinding.DescriptorID != fact.IslandDescriptorID {
		b.setReleaseError("plir: checked Island collection put lost source authority")
		return true
	}

	b.walkExpr(stmt.Value, "")
	b.walkExpr(index.Base, "")
	b.walkExpr(index.Index, "")
	use, transferred := b.terminalReleaseUseForValue(
		sourcePath, ReleaseUseTransfer, fact.IslandDescriptorID,
	)
	if !transferred {
		b.setReleaseError("plir: checked Island collection put has no live source binding")
		return true
	}
	op := b.addOperation(Operation{
		Kind:        OpIndexStore,
		Source:      sourceString(stmt.At),
		Inputs:      []string{exprPath(index.Base), exprPath(index.Index), sourceBinding.ValueID},
		ReleaseUses: []ReleaseUseV1{use},
		Note: fmt.Sprintf(
			"collection_put stride:%d leaves:1", layout.Stride,
		),
		IslandCollectionTransportV12: fact,
		CollectionElementStoreV2: &CollectionElementStoreV2{
			CollectionType: fact.CollectionType, DescriptorID: fact.CollectionDescriptorID,
			Stride: fact.Stride, LeafDescriptorIDs: []string{fact.IslandDescriptorID},
			IslandV12: true,
		},
	})
	if proof, found := b.activeProofForIndex(index); found &&
		proofUseAllowedForIndexStore(proof.ID) {
		b.proofUses = append(b.proofUses, ProofUse{
			ProofID: proof.ID, Block: op.Block, OpID: op.ID,
			UseKind: "bounds_check", Source: op.Source,
		})
	}
	return true
}

func (b *builder) walkIslandCollectionTakeV12(
	index *frontend.IndexExpr,
	targetName string,
	layout *semantics.CollectionElementLayoutV1,
) bool {
	if b == nil || index == nil || targetName == "" ||
		!b.fn.ExplicitMemoryRuntimeV2 || !b.fn.IslandCollectionTakesV12[index] {
		return false
	}
	fact, ok := b.islandCollectionTransportFactV12(
		islandCollectionTakeV12, index, layout,
	)
	if !ok {
		b.setReleaseError("plir: checked Island collection take has no exact layout")
		return true
	}
	b.walkExpr(index.Base, "")
	b.walkExpr(index.Index, "")
	path := targetName
	if fact.LeafPath != "" {
		path += "." + fact.LeafPath
	}
	output := valueID(ValueLocal, path)
	op := b.addOperation(Operation{
		Kind: OpIndexLoad, Source: sourceString(index.At),
		Inputs:  []string{exprPath(index.Base), exprPath(index.Index)},
		Outputs: []string{output},
		Note: fmt.Sprintf(
			"collection_take stride:%d leaves:1", layout.Stride,
		),
		IslandCollectionTransportV12: fact,
	})
	birthID := op.ID + ":output:0"
	b.addValue(Value{
		ID: output, Kind: ValueLocal, Type: "island", Source: op.Source,
		Region: "fn:" + b.fn.Name, Borrow: BorrowMove, Escape: EscapeNoEscape,
		Provenance: Provenance{Kind: ProvenanceIsland, Root: path},
		Lifetime:   Lifetime{Birth: birthID, Death: "release", Owner: path},
	})
	binding := releasecontract.ReleaseBindingV1{
		ID:         "binding:" + b.fn.Name + ":" + birthID,
		FunctionID: b.fn.Name, ValueID: output, BirthID: birthID,
		TypeName: "island", DescriptorID: fact.IslandDescriptorID,
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(finalized, path, op)
	}
	if err == nil {
		err = b.registerReleaseBinding(finalized, path)
	}
	if err != nil {
		b.setReleaseError("plir: Island collection take release binding: %v", err)
		return true
	}
	b.appendReleaseBirth(path, finalized.ID)
	b.ops[len(b.ops)-1].ReleaseUses = []ReleaseUseV1{{
		Role: ReleaseUseProduce, BindingID: finalized.ID,
		DescriptorID: finalized.DescriptorID,
	}}
	if b.collectionTakeExprs == nil {
		b.collectionTakeExprs = make(map[*frontend.IndexExpr]bool)
	}
	b.collectionTakeExprs[index] = true
	if proof, found := b.activeProofForIndex(index); found {
		b.proofUses = append(b.proofUses, ProofUse{
			ProofID: proof.ID, Block: op.Block, OpID: op.ID,
			UseKind: "bounds_check", Source: op.Source,
		})
	}
	return true
}

func islandCollectionTransportProofV12(fn Function, op Operation) bool {
	fact := op.IslandCollectionTransportV12
	if fact == nil || !fn.ExplicitMemoryRuntimeV2 || fact.Stride < 24 ||
		fact.Stride%8 != 0 || fact.LeafPath == "" ||
		!plirCanonicalCollectionTypeV1(fact.CollectionType) {
		return false
	}
	collectionID, collectionErr := semantics.OwnedAllocationDescriptorIDV1(fact.CollectionType)
	islandID, islandErr := semantics.IslandReleaseDescriptorIDV12()
	if collectionErr != nil || islandErr != nil ||
		fact.CollectionDescriptorID != collectionID || fact.IslandDescriptorID != islandID ||
		len(op.ReleaseUses) != 1 {
		return false
	}
	use := op.ReleaseUses[0]
	if use.DescriptorID != islandID || use.BindingID == "" {
		return false
	}
	var binding *ReleaseBindingV1
	for i := range fn.ReleaseBindings {
		candidate := &fn.ReleaseBindings[i]
		if candidate.ID == use.BindingID {
			binding = candidate
			break
		}
	}
	if binding == nil || binding.TypeName != "island" ||
		binding.DescriptorID != islandID || len(binding.Tokens) != 0 ||
		len(binding.DropFlags) != 0 {
		return false
	}
	var value *Value
	for i := range fn.Values {
		candidate := &fn.Values[i]
		if candidate.ID == binding.ValueID {
			value = candidate
			break
		}
	}
	if value == nil || value.Type != "island" {
		return false
	}
	switch fact.Mode {
	case islandCollectionPutV12:
		store := op.CollectionElementStoreV2
		return use.Role == ReleaseUseTransfer && op.Kind == OpIndexStore &&
			len(op.Inputs) == 3 && len(op.Outputs) == 0 &&
			releaseOperationValueMatches(binding.ValueID, op.Inputs[2]) &&
			store != nil && store.IslandV12 &&
			store.CollectionType == fact.CollectionType &&
			store.DescriptorID == collectionID && store.Stride == fact.Stride &&
			len(store.LeafDescriptorIDs) == 1 && store.LeafDescriptorIDs[0] == islandID
	case islandCollectionTakeV12:
		_, outputPath, local := strings.Cut(binding.ValueID, ":")
		return use.Role == ReleaseUseProduce && op.Kind == OpIndexLoad &&
			len(op.Inputs) == 2 && len(op.Outputs) == 1 &&
			op.Outputs[0] == binding.ValueID && local &&
			strings.HasSuffix(outputPath, "."+fact.LeafPath) &&
			value.Provenance.Kind == ProvenanceIsland &&
			binding.BirthID == op.ID+":output:0" &&
			op.CollectionElementStoreV2 == nil
	default:
		return false
	}
}

func verifyIslandCollectionTransportsV12(fn Function) error {
	bindings := make(map[string]ReleaseBindingV1, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	for position := range fn.Ops {
		op := &fn.Ops[position]
		requiresFact := false
		for _, use := range op.ReleaseUses {
			binding := bindings[use.BindingID]
			requiresFact = requiresFact || binding.TypeName == "island" &&
				(op.Kind == OpIndexStore && use.Role == ReleaseUseTransfer ||
					op.Kind == OpIndexLoad && use.Role == ReleaseUseProduce)
		}
		if requiresFact != (op.IslandCollectionTransportV12 != nil) ||
			op.IslandCollectionTransportV12 != nil &&
				!islandCollectionTransportProofV12(fn, *op) {
			return fmt.Errorf(
				"plir verifier: %s malformed Island collection transport at %s",
				fn.Name, op.ID,
			)
		}
	}
	return nil
}

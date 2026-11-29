package semantics

import (
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// InstantiatedInoutOwnedFieldReplaceProofV12 authenticates one unconditional
// replacement of an owned String field in a concrete generic instance.
type InstantiatedInoutOwnedFieldReplaceProofV12 struct {
	FunctionName            string
	DestinationName         string
	DestinationType         string
	DestinationIndex        int
	FieldPath               string
	FieldType               string
	SourceName              string
	SourceIndex             int
	DestinationDescriptorID string
	SourceDescriptorID      string
	AssignmentPosition      frontend.Position
	ReturnPosition          frontend.Position
}

type instantiatedInoutOwnedFieldReplaceV12 struct {
	destinationName string
	destinationType string
	fieldPath       string
	sourceName      string
	sourceType      string
	assignment      *frontend.AssignStmt
	ret             *frontend.ReturnStmt
}

// CheckedInstantiatedInoutOwnedFieldReplaceV12 replays the closed source
// shape against the final parameter provenance and concrete descriptors.
func CheckedInstantiatedInoutOwnedFieldReplaceV12(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
) (InstantiatedInoutOwnedFieldReplaceProofV12, bool) {
	proof := InstantiatedInoutOwnedFieldReplaceProofV12{}
	sig, found := funcs[fn.Name]
	if !found {
		return proof, false
	}
	candidate, exact := instantiatedInoutOwnedFieldReplaceSyntaxV12(fn, sig, types)
	if !exact || !instantiatedInoutOwnedFieldReplaceSummaryV12(sig, candidate) ||
		len(sig.ParamReleaseDescriptors) != 2 ||
		sig.ParamReleaseDescriptors[0] == nil || sig.ParamReleaseDescriptors[1] == nil {
		return proof, false
	}
	destinationRef := sig.ParamReleaseDescriptors[0]
	sourceRef := sig.ParamReleaseDescriptors[1]
	if destinationRef.Kind != releasecontract.DescriptorRefConcrete ||
		sourceRef.Kind != releasecontract.DescriptorRefConcrete ||
		destinationRef.DescriptorID == "" || sourceRef.DescriptorID == "" ||
		sig.ReturnReleaseDescriptor != nil {
		return proof, false
	}
	aggregateRoots, aggregateDescriptors, err := deriveSemanticAggregateDescriptorsV1(
		types,
		true,
	)
	if err != nil || aggregateRoots[candidate.destinationType] == nil ||
		aggregateRoots[candidate.destinationType].Kind !=
			releasecontract.DescriptorRefConcrete ||
		aggregateRoots[candidate.destinationType].DescriptorID !=
			destinationRef.DescriptorID {
		return proof, false
	}
	byID := semanticReleaseDescriptorsByIDV12(descriptors)
	derivedByID := semanticReleaseDescriptorsByIDV12(aggregateDescriptors)
	if !reflect.DeepEqual(
		byID[destinationRef.DescriptorID],
		derivedByID[destinationRef.DescriptorID],
	) {
		return proof, false
	}
	leafID, leafExact := semanticDescriptorLeafAtPathV12(
		destinationRef.DescriptorID,
		candidate.fieldPath,
		byID,
		map[string]bool{},
	)
	if !leafExact || leafID != sourceRef.DescriptorID {
		return proof, false
	}
	sourceDerived, err := deriveSemanticOwnedAllocationSliceDescriptor(candidate.sourceType)
	if err != nil || sourceDerived.Root == nil ||
		sourceDerived.Root.Kind != releasecontract.DescriptorRefConcrete ||
		sourceDerived.Root.DescriptorID != sourceRef.DescriptorID {
		return proof, false
	}
	for _, descriptor := range sourceDerived.Pool.Descriptors {
		if !reflect.DeepEqual(byID[descriptor.ID], descriptor) {
			return proof, false
		}
	}
	proof = InstantiatedInoutOwnedFieldReplaceProofV12{
		FunctionName:            fn.Name,
		DestinationName:         candidate.destinationName,
		DestinationType:         candidate.destinationType,
		DestinationIndex:        0,
		FieldPath:               candidate.fieldPath,
		FieldType:               candidate.sourceType,
		SourceName:              candidate.sourceName,
		SourceIndex:             1,
		DestinationDescriptorID: destinationRef.DescriptorID,
		SourceDescriptorID:      sourceRef.DescriptorID,
		AssignmentPosition:      candidate.assignment.At,
		ReturnPosition:          candidate.ret.At,
	}
	return proof, true
}

func instantiatedInoutOwnedFieldReplaceSyntaxV12(
	fn CheckedFunc,
	sig FuncSig,
	types map[string]*TypeInfo,
) (*instantiatedInoutOwnedFieldReplaceV12, bool) {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 ||
		fn.Name == "" || fn.Decl == nil || fn.Async || fn.Decl.Async ||
		fn.Decl.Closure || sig.Async || sig.Generic || !sig.ReleaseContractLocal ||
		len(fn.Decl.TypeParams) != 0 || fn.ThrowsType != "" || sig.ThrowsType != "" ||
		fn.ReturnType != sig.ReturnType || fn.ReturnOwnership != sig.ReturnOwnership ||
		fn.ReturnType != "i32" || sig.ReturnType != "i32" ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) ||
		len(fn.Effects) != 0 || len(sig.Effects) != 0 ||
		fn.TouchesMutableGlobals || sig.TouchesMutableGlobals ||
		len(fn.Decl.Params) != 2 || len(sig.ParamNames) != 2 ||
		len(sig.ParamTypes) != 2 || len(sig.ParamOwnership) != 2 ||
		len(fn.Decl.Body) != 2 ||
		(sig.ReleaseLifecycleUnsupported != "" &&
			sig.ReleaseLifecycleUnsupported !=
				ReleaseLifecycleUnsupportedAggregateTransferV1) {
		return nil, false
	}
	destinationParam, sourceParam := fn.Decl.Params[0], fn.Decl.Params[1]
	if destinationParam.Name == "" || sourceParam.Name == "" ||
		destinationParam.Name != sig.ParamNames[0] ||
		sourceParam.Name != sig.ParamNames[1] ||
		destinationParam.Ownership != "inout" || sourceParam.Ownership != "consume" ||
		semanticNormalizeOwnership(sig.ParamOwnership[0]) != "inout" ||
		semanticNormalizeOwnership(sig.ParamOwnership[1]) != "consume" {
		return nil, false
	}
	destinationType, err := resolveTypeName(
		&destinationParam.Type,
		fn.Module,
		fn.Imports,
	)
	if err != nil {
		return nil, false
	}
	sourceType, err := resolveTypeName(&sourceParam.Type, fn.Module, fn.Imports)
	if err != nil || destinationType != sig.ParamTypes[0] ||
		sourceType != sig.ParamTypes[1] || sourceType != "str" {
		return nil, false
	}
	destinationInfo, sourceInfo := types[destinationType], types[sourceType]
	if destinationInfo == nil || destinationInfo.Kind != TypeStruct ||
		destinationInfo.RuntimeOwned || len(destinationInfo.Fields) != 1 ||
		sourceInfo == nil || sourceInfo.SlotCount <= 0 ||
		!ownedAllocationValueTypeV1(sourceType, true) {
		return nil, false
	}
	field := destinationInfo.Fields[0]
	if field.Name == "" || field.TypeName != sourceType || field.Offset != 0 ||
		field.SlotCount != sourceInfo.SlotCount || !field.UserAssignable {
		return nil, false
	}
	leaves, supported := OwnedReleaseLeavesV2(destinationType, types)
	if !supported || len(leaves) != 1 || leaves[0].Path != field.Name ||
		leaves[0].TypeName != sourceType {
		return nil, false
	}
	destinationLocal, destinationFound := fn.Locals[destinationParam.Name]
	sourceLocal, sourceFound := fn.Locals[sourceParam.Name]
	if !destinationFound || !sourceFound || destinationLocal.Const || sourceLocal.Const ||
		destinationLocal.ActorField || sourceLocal.ActorField ||
		destinationLocal.TypeName != destinationType ||
		destinationLocal.SlotCount != destinationInfo.SlotCount ||
		destinationLocal.Base != 0 || sourceLocal.TypeName != sourceType ||
		sourceLocal.SlotCount != sourceInfo.SlotCount ||
		sourceLocal.Base != destinationInfo.SlotCount ||
		fn.ParamSlots != destinationInfo.SlotCount+sourceInfo.SlotCount {
		return nil, false
	}
	assignment, assigned := fn.Decl.Body[0].(*frontend.AssignStmt)
	ret, returned := fn.Decl.Body[1].(*frontend.ReturnStmt)
	if !assigned || assignment == nil || assignment.Op != frontend.TokenEOF ||
		assignment.CompoundValue != nil || !returned || ret == nil {
		return nil, false
	}
	target, directTarget := assignment.Target.(*frontend.FieldAccessExpr)
	base, directBase := (*frontend.IdentExpr)(nil), false
	if directTarget && target != nil {
		base, directBase = target.Base.(*frontend.IdentExpr)
	}
	source, directSource := assignment.Value.(*frontend.IdentExpr)
	zero, directReturn := ret.Value.(*frontend.NumberExpr)
	if !directTarget || target == nil || !directBase || base == nil ||
		base.Name != destinationParam.Name || target.Field != field.Name ||
		target.EnumType != "" || target.EnumOrdinal != 0 || !directSource || source == nil ||
		source.Name != sourceParam.Name || !directReturn || zero == nil ||
		!zero.IsUnsuffixedMagnitude(0) {
		return nil, false
	}
	return &instantiatedInoutOwnedFieldReplaceV12{
		destinationName: destinationParam.Name,
		destinationType: destinationType,
		fieldPath:       field.Name,
		sourceName:      sourceParam.Name,
		sourceType:      sourceType,
		assignment:      assignment,
		ret:             ret,
	}, true
}

func instantiatedInoutOwnedFieldReplaceSummaryCandidateV12(
	sig FuncSig,
	candidate *instantiatedInoutOwnedFieldReplaceV12,
) bool {
	if candidate == nil || len(sig.InoutSliceOwnerSummary) != 1 ||
		len(sig.InoutSliceOwnerSummary[0]) != 1 {
		return false
	}
	sources, found := sig.InoutSliceOwnerSummary[0][candidate.fieldPath]
	if !found || len(sources) == 0 || len(sources) > 2 {
		return false
	}
	fresh, seen := false, map[ResourceProvenance]bool{}
	for _, source := range sources {
		if seen[source] {
			return false
		}
		seen[source] = true
		switch {
		case source.ParamIndex == SummaryParamNone && source.ParamPath == "":
			fresh = true
		case source.ParamIndex == 0 && source.ParamPath == candidate.fieldPath:
		case source.ParamIndex == 1 && source.ParamPath == "":
			fresh = true
		default:
			return false
		}
	}
	return fresh
}

func instantiatedInoutOwnedFieldReplaceSummaryV12(
	sig FuncSig,
	candidate *instantiatedInoutOwnedFieldReplaceV12,
) bool {
	if candidate == nil || len(sig.InoutSliceOwnerSummary) != 1 ||
		len(sig.InoutSliceOwnerSummary[0]) != 1 {
		return false
	}
	sources, found := sig.InoutSliceOwnerSummary[0][candidate.fieldPath]
	return found && len(sources) == 1 && sources[0] == (ResourceProvenance{
		ParamIndex: 1,
		ParamPath:  "",
	}) && InoutOwnedReleaseWritebackV1(sig, 0)
}

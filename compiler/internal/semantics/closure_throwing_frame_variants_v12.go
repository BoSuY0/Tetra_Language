package semantics

import (
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// ThrowingClosureFrameCarrierV12 selects the one generated erased-closure
// field in a throwing frame. Extra fields are allowed only when they are
// inert one-slot scalars and carry no release authority.
func ThrowingClosureFrameCarrierV12(
	returnType string,
	types map[string]*TypeInfo,
) (FieldInfo, bool) {
	result := types[returnType]
	if result == nil || result.Kind != TypeStruct || len(result.Fields) == 0 {
		return FieldInfo{}, false
	}
	leaves, supported := ClosureAggregateLeavesV10(returnType, types)
	if !supported || len(leaves) == 0 {
		return FieldInfo{}, false
	}
	carrier := FieldInfo{}
	for _, field := range result.Fields {
		fieldType := types[field.TypeName]
		short := field.TypeName[strings.LastIndex(field.TypeName, ".")+1:]
		generated := fieldType != nil && fieldType.Kind == TypeEnum &&
			strings.HasPrefix(short, "__v7_closure_erased_")
		if generated {
			if carrier.Name != "" || field.Name == "" || field.FunctionTypeValue ||
				field.SlotCount <= 0 || field.Offset < 0 ||
				field.Offset+field.SlotCount > result.SlotCount {
				return FieldInfo{}, false
			}
			carrier = field
			continue
		}
		if field.Name == "" || field.FunctionTypeValue || field.SlotCount != 1 ||
			!throwingClosureFrameScalarFieldV12(fieldType) {
			return FieldInfo{}, false
		}
	}
	if carrier.Name == "" {
		return FieldInfo{}, false
	}
	prefix := carrier.Name + "."
	for _, leaf := range leaves {
		if !strings.HasPrefix(leaf.Path, prefix) || leaf.Path == prefix {
			return FieldInfo{}, false
		}
	}
	return carrier, true
}

func throwingClosureFrameScalarFieldV12(info *TypeInfo) bool {
	if info == nil || info.RuntimeOwned || info.SlotCount != 1 {
		return false
	}
	switch info.Kind {
	case TypeI32, TypeI64, TypeU8, TypeU16, TypeU32, TypeBool:
		return true
	default:
		return false
	}
}

// throwingClosureFrameProducerParamsV12 permits one consumed allocation input
// only when the checked return summary maps that exact input to the closure
// carrier's only owned leaf. Other parameters remain non-owning.
func throwingClosureFrameProducerParamsV12(
	sig FuncSig,
	types map[string]*TypeInfo,
	leaves []OwnedGuardedReleaseLeafV2,
) bool {
	ownerIndex := -1
	for index, typeName := range sig.ParamTypes {
		ownership := semanticStringAt(sig.ParamOwnership, index)
		var descriptor *releasecontract.ReleaseDescriptorRefV1
		if index < len(sig.ParamReleaseDescriptors) {
			descriptor = sig.ParamReleaseDescriptors[index]
		}
		needsRelease := semanticTypeNeedsReleaseLifecycleV1(typeName, types)
		if !needsRelease && descriptor == nil && ownership != "consume" && ownership != "inout" {
			continue
		}
		if ownerIndex >= 0 || ownership != "consume" || !needsRelease || descriptor == nil ||
			descriptor.Kind != releasecontract.DescriptorRefConcrete ||
			descriptor.DescriptorID == "" || descriptor.TypeParamIndex != nil {
			return false
		}
		ownerIndex = index
	}
	if ownerIndex < 0 {
		return true
	}
	if ownerIndex != 0 || len(sig.ParamTypes) != 2 ||
		sig.ParamTypes[1] != "bool" ||
		semanticStringAt(sig.ParamOwnership, 1) == "consume" ||
		semanticStringAt(sig.ParamOwnership, 1) == "inout" ||
		len(sig.ParamReleaseDescriptors) != 2 ||
		sig.ParamReleaseDescriptors[1] != nil ||
		len(leaves) != 1 || len(sig.ReturnRegionSummary) != 1 ||
		len(sig.ReturnOwnerSummary) != 0 || len(sig.ReturnResourceSummary) != 0 {
		return false
	}
	leaf := leaves[0].OwnedAllocationLeafV1
	resourceLeaf := leaf
	resourceLeaf.Path = leaves[0].ResourcePath
	source, exact := OwnedAllocationReturnSourceV1(sig, resourceLeaf, types)
	return exact && source.ParamIndex == ownerIndex && source.ParamPath == "" &&
		sig.ReturnRegionSummary[resourceLeaf.Path] == ownerIndex &&
		sig.ParamTypes[ownerIndex] == leaf.TypeName
}

// ThrowingClosureFrameOwnerInputV12 identifies the one checked owner-input
// producer shape. The caller and PLIR validators add the local-birth and
// success-only transport proofs.
func ThrowingClosureFrameOwnerInputV12(
	sig FuncSig,
	types map[string]*TypeInfo,
) bool {
	if !ThrowingClosureFrameProducerV12(sig, types) ||
		len(sig.ParamTypes) != 2 || len(sig.ParamOwnership) != 2 ||
		len(sig.ParamReleaseDescriptors) != 2 ||
		sig.ParamOwnership[0] != "consume" ||
		sig.ParamTypes[1] != "bool" || sig.ParamReleaseDescriptors[0] == nil {
		return false
	}
	return semanticTypeNeedsReleaseLifecycleV1(sig.ParamTypes[0], types) &&
		sig.ParamReleaseDescriptors[0].Kind == releasecontract.DescriptorRefConcrete &&
		sig.ParamReleaseDescriptors[0].DescriptorID != "" &&
		sig.ParamReleaseDescriptors[1] == nil
}

func throwingClosureFrameOwnerInputPreludeV12(
	prelude *frontend.LetStmt,
	call *frontend.CallExpr,
	producer FuncSig,
	caller CheckedFunc,
	checked *CheckedProgram,
) bool {
	if call == nil || checked == nil {
		return false
	}
	ownerIndex := -1
	for index, typeName := range producer.ParamTypes {
		if semanticTypeNeedsReleaseLifecycleV1(typeName, checked.Types) ||
			semanticStringAt(producer.ParamOwnership, index) == "consume" ||
			semanticStringAt(producer.ParamOwnership, index) == "inout" {
			if ownerIndex >= 0 {
				return false
			}
			ownerIndex = index
		}
	}
	if ownerIndex < 0 {
		return prelude == nil
	}
	if prelude == nil || prelude.Name == "" || prelude.Mutable ||
		ownerIndex >= len(call.Args) || ownerIndex >= len(producer.ParamTypes) {
		return false
	}
	argument, direct := call.Args[ownerIndex].(*frontend.IdentExpr)
	local, localFound := caller.Locals[prelude.Name]
	preludeType, typeErr := resolveTypeName(
		&prelude.Type,
		caller.Module,
		caller.Imports,
	)
	if !direct || argument == nil || argument.Name != prelude.Name ||
		!localFound || local.TypeName != producer.ParamTypes[ownerIndex] ||
		typeErr != nil || preludeType != producer.ParamTypes[ownerIndex] {
		return false
	}
	fresh, direct := prelude.Value.(*frontend.CallExpr)
	if !direct || fresh == nil {
		return false
	}
	name := fresh.Name
	if resolved, alias := ResolveBuiltinAlias(name); alias {
		name = resolved
	}
	if producer.ParamTypes[ownerIndex] == "str" {
		return name == "core.string_copy"
	}
	return ownedAllocationSliceBuiltin(name)
}

// throwingClosureFrameGenericTemplateV12 proves the one generic template that
// can be transformed before monomorphization. Its managed environment is fully
// concrete: no closure signature or captured field refers to a type parameter.
func (c *closureContextV7) throwingClosureFrameGenericTemplateV12(
	closure *frontend.ClosureExpr,
	signature frontend.TypeRef,
) bool {
	if c == nil || c.fn == nil || closure == nil || closure.Decl == nil ||
		c.fn.Async || !c.fn.HasThrows || len(c.fn.TypeParams) != 1 ||
		len(c.fn.Params) != 2 || len(c.fn.Body) != 5 ||
		c.fn.ReturnOwnership == "borrow" ||
		throwingClosureFrameTypeParamRefV12(c.fn.ReturnType, c.fn.TypeParams) ||
		throwingClosureFrameTypeParamRefV12(c.fn.Throws, c.fn.TypeParams) ||
		throwingClosureFrameTypeParamRefV12(signature, c.fn.TypeParams) {
		return false
	}
	if c.fn.Params[0].Type.Name != c.fn.TypeParams[0] ||
		(c.fn.Params[1].Type.Name != "bool" && c.fn.Params[1].Type.Name != "Bool") ||
		len(c.fn.Uses) != 2 || !slices.Contains(c.fn.Uses, "alloc") ||
		!slices.Contains(c.fn.Uses, "mem") {
		return false
	}
	allocation, allocationOK := c.fn.Body[0].(*frontend.LetStmt)
	callback, callbackOK := c.fn.Body[1].(*frontend.LetStmt)
	holder, holderOK := c.fn.Body[2].(*frontend.LetStmt)
	branch, branchOK := c.fn.Body[3].(*frontend.IfStmt)
	ret, returnOK := c.fn.Body[4].(*frontend.ReturnStmt)
	if !allocationOK || !callbackOK || !holderOK || !branchOK || !returnOK ||
		allocation == nil || callback == nil || holder == nil || branch == nil || ret == nil ||
		allocation.Name == "" || allocation.Mutable || allocation.Const ||
		callback.Name == "" || callback.Mutable || callback.Const || callback.Value != closure ||
		holder.Name == "" || holder.Mutable || holder.Const {
		return false
	}
	fresh, freshCall := allocation.Value.(*frontend.CallExpr)
	name := ""
	if freshCall && fresh != nil {
		name = fresh.Name
		if resolved, alias := ResolveBuiltinAlias(name); alias {
			name = resolved
		}
	}
	if !freshCall || !ownedAllocationSliceBuiltin(name) ||
		throwingClosureFrameTypeParamRefV12(allocation.Type, c.fn.TypeParams) ||
		throwingClosureFrameTypeParamRefV12(callback.Type, c.fn.TypeParams) ||
		throwingClosureFrameTypeParamRefV12(holder.Type, c.fn.TypeParams) {
		return false
	}
	value, structLiteral := holder.Value.(*frontend.StructLitExpr)
	if !structLiteral || value == nil || len(value.Fields) != 1 ||
		value.Type.Name != c.fn.ReturnType.Name || holder.Type.Name != c.fn.ReturnType.Name {
		return false
	}
	fieldValue, namedCallback := value.Fields[0].Value.(*frontend.IdentExpr)
	condition, namedCondition := branch.Cond.(*frontend.IdentExpr)
	returned, namedReturn := ret.Value.(*frontend.IdentExpr)
	if !namedCallback || fieldValue == nil || fieldValue.Name != callback.Name ||
		!namedCondition || condition == nil || condition.Name != c.fn.Params[1].Name ||
		len(branch.Then) != 1 || len(branch.Else) != 0 ||
		!namedReturn || returned == nil || returned.Name != holder.Name {
		return false
	}
	if thrown, ok := branch.Then[0].(*frontend.ThrowStmt); !ok ||
		thrown == nil || thrown.Value == nil {
		return false
	}
	positions := c.capturePositions(closure)
	if len(positions) != 1 {
		return false
	}
	_, captured := positions[allocation.Name]
	local, localFound := c.locals[allocation.Name]
	return captured && localFound && local.owned && !local.borrowed &&
		!throwingClosureFrameTypeParamRefV12(local.typ, c.fn.TypeParams)
}

func throwingClosureFrameTypeParamRefV12(
	ref frontend.TypeRef,
	params []string,
) bool {
	for _, param := range params {
		if ref.Name == param {
			return true
		}
	}
	for _, argument := range ref.TypeArgs {
		if throwingClosureFrameTypeParamRefV12(argument, params) {
			return true
		}
	}
	if ref.Elem != nil && throwingClosureFrameTypeParamRefV12(*ref.Elem, params) {
		return true
	}
	for _, parameter := range ref.Params {
		if throwingClosureFrameTypeParamRefV12(parameter, params) {
			return true
		}
	}
	return ref.Return != nil &&
		throwingClosureFrameTypeParamRefV12(*ref.Return, params) ||
		ref.Throws != nil && throwingClosureFrameTypeParamRefV12(*ref.Throws, params)
}

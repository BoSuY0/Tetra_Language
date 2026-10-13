package plir

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// A consumed sum entry has one possible binding for each owned
// payload leaf. This verifies the exact descriptor ancestry and every leaf
// identity. It does not prove that a caller supplied the active arm, or that
// lowering reads the physical guards before the payload.
func verifyNestedConsumedParamBindingsV2(
	fn Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if err := verifyIslandConsumedParamProofsV2(fn, descriptors); err != nil {
		return err
	}
	if fn.Summary == nil || fn.ReleaseUnsupported != nil {
		return nil
	}
	for index, root := range fn.Summary.ParamNames {
		if index >= len(fn.Summary.ParamTypes) ||
			index >= len(fn.Summary.ParamOwnership) ||
			index >= len(fn.Summary.ParamReleaseDescriptors) ||
			fn.Summary.ParamOwnership[index] != "consume" ||
			!fn.ExplicitMemoryRuntimeV2 && !strings.HasSuffix(fn.Summary.ParamTypes[index], "?") {
			continue
		}
		prefix := "param:" + root + "."
		ref := fn.Summary.ParamReleaseDescriptors[index]
		if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
			descriptors[ref.DescriptorID].Layout.Kind != releasecontract.ReleaseLayoutOptional &&
				(!fn.ExplicitMemoryRuntimeV2 ||
					descriptors[ref.DescriptorID].Layout.Kind != releasecontract.ReleaseLayoutEnum) {
			continue
		}
		leaves, ok := nestedConsumedParamDescriptorLeavesV2(ref.DescriptorID, descriptors)
		leafGrammar := "sum"
		if !fn.ExplicitMemoryRuntimeV2 {
			leaves, ok = nestedConsumedParamLegacyDescriptorLeavesV2(ref.DescriptorID, descriptors)
			leafGrammar = "optional-enum"
		}
		hasIsland, hasNestedBinding, hasIslandBinding := false, false, false
		for _, leaf := range leaves {
			hasIsland = hasIsland || leaf.typeName == "island"
		}
		for _, binding := range fn.ReleaseBindings {
			nested := strings.HasPrefix(binding.ValueID, prefix) &&
				strings.HasPrefix(binding.BirthID, "entry:param:")
			hasNestedBinding = hasNestedBinding || nested
			hasIslandBinding = hasIslandBinding || nested && binding.TypeName == "island"
		}
		if descriptors[ref.DescriptorID].Layout.Kind == releasecontract.ReleaseLayoutEnum &&
			!hasIsland && !hasIslandBinding {
			continue
		}
		if !hasIsland && !hasNestedBinding {
			continue
		}
		if root == "" {
			return fmt.Errorf("plir verifier: %s guarded consumed parameter %d has no root", fn.Name, index)
		}
		if !ok || !hasIsland || len(leaves) == 0 {
			return fmt.Errorf(
				"plir verifier: %s guarded consumed parameter %d has no exact %s leaves",
				fn.Name,
				index,
				leafGrammar,
			)
		}
		seen := make(map[string]bool, len(leaves))
		for _, binding := range fn.ReleaseBindings {
			if !strings.HasPrefix(binding.ValueID, prefix) ||
				!strings.HasPrefix(binding.BirthID, "entry:param:") {
				continue
			}
			path := strings.TrimPrefix(binding.ValueID, prefix)
			leaf, found := leaves[path]
			typeMatches := binding.TypeName == leaf.typeName ||
				leaf.typeName == "allocation" && strings.HasPrefix(binding.TypeName, "[]")
			if !found || seen[path] || binding.DescriptorID != leaf.descriptorID ||
				binding.BirthID != "entry:param:"+root+"."+path ||
				!typeMatches {
				return fmt.Errorf(
					"plir verifier: %s guarded consumed parameter %d leaf %q does not match its root",
					fn.Name,
					index,
					path,
				)
			}
			seen[path] = true
		}
		if len(seen) != len(leaves) {
			return fmt.Errorf(
				"plir verifier: %s guarded consumed parameter %d is missing a possible owner",
				fn.Name,
				index,
			)
		}
	}
	return nil
}

// The only inactive caller source admitted here is one immutable local made
// by a checked constructor and immediately consumed by a direct return call
// in the same unsafe block. Unknown aliases, assignments and branches cannot
// borrow this absence proof.
func (b *builder) nestedConsumedParamInactiveArgV2(
	call *frontend.CallExpr, arg frontend.Expr, rootType, claimPath string,
) bool {
	if b == nil || b.fn.Decl == nil || call == nil {
		return false
	}
	name, named := arg.(*frontend.IdentExpr)
	if !named || name.Name == "" || !strings.HasPrefix(claimPath, name.Name+".") {
		return false
	}
	info := b.types[rootType]
	if info == nil || info.Kind != semantics.TypeOptional && info.Kind != semantics.TypeEnum {
		return false
	}
	leafPath := strings.TrimPrefix(claimPath, name.Name+".")
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(rootType, b.types)
	if !supported {
		return false
	}
	var leaf semantics.OwnedGuardedReleaseLeafV2
	matches := 0
	for _, candidate := range leaves {
		if candidate.Path == leafPath &&
			semantics.IslandConsumedGuardChainV2(rootType, candidate, b.types) {
			leaf, matches = candidate, matches+1
		}
	}
	if matches != 1 {
		return false
	}
	stmts := b.fn.Decl.Body
	if len(stmts) == 1 {
		unsafe, ok := stmts[0].(*frontend.UnsafeStmt)
		if !ok {
			return false
		}
		stmts = unsafe.Body
	}
	if len(stmts) != 2 && len(stmts) != 3 {
		return false
	}
	let, letOK := stmts[0].(*frontend.LetStmt)
	ret, returnOK := stmts[len(stmts)-1].(*frontend.ReturnStmt)
	if !letOK || !returnOK || let.Name != name.Name ||
		let.Type.Name != rootType || let.Mutable || let.Const {
		return false
	}
	if len(stmts) == 2 {
		if ret.Value != call {
			return false
		}
	} else {
		result, ok := stmts[1].(*frontend.LetStmt)
		if !ok || result.Mutable || result.Const {
			return false
		}
		tried, ok := result.Value.(*frontend.TryExpr)
		if !ok || tried.X != call {
			return false
		}
		returned, ok := ret.Value.(*frontend.IdentExpr)
		if !ok || returned.Name != result.Name {
			return false
		}
		root, direct, _, valid := b.nestedConsumedScalarTrySourceV3(tried, result.Name)
		if !valid || root != let || direct != call {
			return false
		}
	}
	return semantics.IslandConsumedLeafInactiveV2(let.Value, rootType, leaf.Path, b.types)
}

// The scalar try path has one checked direct call. The source root is handed
// to that call before either its success or its propagated error continuation.
// No scalar result is an owned release binding.
func (b *builder) nestedConsumedScalarTrySourceV3(
	tried *frontend.TryExpr, targetName string,
) (*frontend.LetStmt, *frontend.CallExpr, semantics.FuncSig, bool) {
	if b == nil || b.fn.Decl == nil || tried == nil || targetName == "" ||
		!b.fn.CanonicalAggregateReleaseV1 {
		return nil, nil, semantics.FuncSig{}, false
	}
	call, ok := tried.X.(*frontend.CallExpr)
	if !ok || call == nil || len(call.Args) != 2 {
		return nil, nil, semantics.FuncSig{}, false
	}
	sig, found := b.funcs[call.Name]
	if !found || sig.Async || sig.ThrowsType == "" || sig.ThrowsType != b.fn.ThrowsType ||
		sig.ReturnType != "i32" || sig.ReturnReleaseDescriptor != nil ||
		!sig.ReleaseContractLocal || sig.ReleaseLifecycleUnsupported != "" ||
		len(sig.ParamTypes) != 2 || len(sig.ParamOwnership) != 2 ||
		len(sig.ParamReleaseDescriptors) != 2 || sig.ParamOwnership[0] != "consume" ||
		sig.ParamOwnership[1] == "consume" || sig.ParamOwnership[1] == "inout" ||
		sig.ParamTypes[1] != "bool" || sig.ParamReleaseDescriptors[0] == nil ||
		sig.ParamReleaseDescriptors[0].Kind != releasecontract.DescriptorRefConcrete ||
		sig.ParamReleaseDescriptors[0].DescriptorID == "" ||
		sig.ParamReleaseDescriptors[1] != nil {
		return nil, nil, semantics.FuncSig{}, false
	}
	if dispatch, target := b.callDispatch(
		call.Name,
		call.Name,
	); dispatch != CallDispatchDirect ||
		target != call.Name {
		return nil, nil, semantics.FuncSig{}, false
	}
	rootName, ok := call.Args[0].(*frontend.IdentExpr)
	if !ok || rootName.Name == "" {
		return nil, nil, semantics.FuncSig{}, false
	}
	switch flag := call.Args[1].(type) {
	case *frontend.BoolLitExpr:
	case *frontend.IdentExpr:
		formal := false
		for _, param := range b.fn.Decl.Params {
			if param.Name == flag.Name && param.Type.Name == "bool" {
				formal = true
			}
		}
		if !formal {
			return nil, nil, semantics.FuncSig{}, false
		}
	default:
		return nil, nil, semantics.FuncSig{}, false
	}
	stmts := b.fn.Decl.Body
	if len(stmts) == 1 {
		unsafe, ok := stmts[0].(*frontend.UnsafeStmt)
		if !ok {
			return nil, nil, semantics.FuncSig{}, false
		}
		stmts = unsafe.Body
	}
	if len(stmts) != 3 {
		return nil, nil, semantics.FuncSig{}, false
	}
	root, rootOK := stmts[0].(*frontend.LetStmt)
	result, resultOK := stmts[1].(*frontend.LetStmt)
	ret, returnOK := stmts[2].(*frontend.ReturnStmt)
	if !rootOK || !resultOK || !returnOK || root.Mutable || root.Const ||
		result.Mutable || result.Const || root.Name != rootName.Name ||
		root.Type.Name != sig.ParamTypes[0] || result.Name != targetName ||
		result.Type.Name != sig.ReturnType || result.Value != tried {
		return nil, nil, semantics.FuncSig{}, false
	}
	returned, ok := ret.Value.(*frontend.IdentExpr)
	if !ok || returned.Name != result.Name || result.Name == root.Name {
		return nil, nil, semantics.FuncSig{}, false
	}
	if b.nestedConsumedGeneralScalarTrySourceV2(root, sig) {
		return root, call, sig, true
	}
	optional := b.types[sig.ParamTypes[0]]
	if optional == nil || optional.Kind != semantics.TypeOptional {
		return nil, nil, semantics.FuncSig{}, false
	}
	inner := b.types[optional.ElemType]
	if inner == nil || inner.Kind != semantics.TypeEnum || len(inner.EnumCases) != 2 {
		return nil, nil, semantics.FuncSig{}, false
	}
	held, heldOK := inner.CaseMap["held"]
	empty, emptyOK := inner.CaseMap["empty"]
	if !heldOK || !emptyOK || held.Ordinal == empty.Ordinal ||
		len(held.PayloadTypes) != 2 || held.PayloadTypes[0] != "island" ||
		held.PayloadTypes[1] != "[]u8" || len(empty.PayloadTypes) != 0 {
		return nil, nil, semantics.FuncSig{}, false
	}
	switch value := root.Value.(type) {
	case *frontend.NoneLitExpr:
	case *frontend.FieldAccessExpr:
		if value.EnumType != optional.ElemType || value.Field != "empty" ||
			value.EnumOrdinal != empty.Ordinal {
			return nil, nil, semantics.FuncSig{}, false
		}
	case *frontend.CallExpr:
		if value.Name != optional.ElemType+".held" ||
			value.ResolvedType != optional.ElemType || len(value.Args) != 2 {
			return nil, nil, semantics.FuncSig{}, false
		}
		for index, builtin := range []string{"core.island_new", "core.make_u8"} {
			argument, ok := value.Args[index].(*frontend.CallExpr)
			if !ok || argument.Name != builtin || len(argument.Args) != 1 {
				return nil, nil, semantics.FuncSig{}, false
			}
			size, ok := argument.Args[0].(*frontend.NumberExpr)
			if !ok {
				return nil, nil, semantics.FuncSig{}, false
			}
			count, valid := size.Int32Value()
			if !valid || count <= 0 {
				return nil, nil, semantics.FuncSig{}, false
			}
		}
	default:
		return nil, nil, semantics.FuncSig{}, false
	}
	descriptors := make(map[string]releasecontract.ReleaseDescriptorV1, len(b.releasePool.Descriptors))
	for _, descriptor := range b.releasePool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	leaves, supported := nestedConsumedParamDescriptorLeavesV2(
		sig.ParamReleaseDescriptors[0].DescriptorID, descriptors)
	if !supported || len(leaves) != 2 ||
		leaves["value.held.0"].typeName != "island" ||
		leaves["value.held.1"].typeName != "allocation" {
		return nil, nil, semantics.FuncSig{}, false
	}
	errorType := b.types[sig.ThrowsType]
	if errorType == nil || errorType.Kind != semantics.TypeEnum {
		return nil, nil, semantics.FuncSig{}, false
	}
	for _, caseInfo := range errorType.EnumCases {
		if len(caseInfo.PayloadTypes) != 0 {
			return nil, nil, semantics.FuncSig{}, false
		}
	}
	return root, call, sig, true
}

type nestedConsumedParamLeafV2 struct {
	descriptorID string
	typeName     string
}

// GuardedConsumeIslandDescriptorV2 replays every child of a sum descriptor.
// Caller source rows use the same ordered ancestry proof as consumed entries.
// Physical offsets and checked births still require the lowering proof.
func GuardedConsumeIslandDescriptorV2(
	rootID string, descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	leaves, ok := nestedConsumedParamDescriptorLeavesV2(rootID, descriptors)
	if !ok {
		return false
	}
	for _, leaf := range leaves {
		if leaf.typeName == "island" {
			return true
		}
	}
	return false
}

func (b *builder) guardedConsumeCallExplicitV2(
	target string, dispatch CallDispatch, args []frontend.Expr,
) bool {
	return b != nil && b.fn.ExplicitMemoryRuntimeV2 &&
		len(b.guardedConsumeCallArgDirectLocalsV2(target, dispatch, args)) != 0
}

// Guards live on every descriptor child edge. Replay the full sum ancestry;
// do not merge leaves when enum cases reuse one physical payload slot.
func nestedConsumedParamDescriptorLeavesV2(
	rootID string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (map[string]nestedConsumedParamLeafV2, bool) {
	leaves := map[string]nestedConsumedParamLeafV2{}
	active := map[string]bool{}
	var walk func(string, string) bool
	walk = func(id, path string) bool {
		descriptor, found := descriptors[id]
		if !found || id == "" || descriptor.ID != id || active[id] || len(descriptor.Guards) != 0 {
			return false
		}
		active[id] = true
		defer delete(active, id)
		leafType := ""
		switch {
		case descriptor.Layout.Kind == releasecontract.ReleaseLayoutIsland &&
			descriptor.Action.Kind == releasecontract.ReleaseActionIsland:
			leafType = "island"
		case descriptor.Layout.Kind == releasecontract.ReleaseLayoutAllocation &&
			descriptor.Action.Kind == releasecontract.ReleaseActionAllocation:
			leafType = "allocation"
		}
		if leafType != "" {
			if path == "" || len(descriptor.Children) != 0 || leaves[path].descriptorID != "" {
				return false
			}
			leaves[path] = nestedConsumedParamLeafV2{descriptorID: id, typeName: leafType}
			return true
		}
		if descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
			len(descriptor.Children) == 0 {
			return false
		}
		optional := descriptor.Layout.Kind == releasecontract.ReleaseLayoutOptional
		if optional {
			if descriptor.Layout.Arity != 1 || len(descriptor.Children) != 1 {
				return false
			}
		} else if descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			descriptor.Layout.Arity < 1 {
			return false
		}
		for _, child := range descriptor.Children {
			if child.DescriptorID == "" || child.TypeParamIndex != nil || child.Repeat != nil ||
				len(child.Guards) != 1 {
				return false
			}
			guard := child.Guards[0]
			if optional {
				if child.Path != "value" || guard.Kind != releasecontract.ReleaseGuardOptionalPresent ||
					guard.ValuePath != "value" || guard.ExpectedOrdinal != nil {
					return false
				}
			} else {
				name, payload, split := strings.Cut(child.Path, ".")
				payloadIndex, err := strconv.Atoi(payload)
				if !split || name == "" || err != nil || payloadIndex < 0 ||
					strconv.Itoa(payloadIndex) != payload ||
					guard.Kind != releasecontract.ReleaseGuardEnumTagEq || guard.ValuePath != "tag" ||
					guard.ExpectedOrdinal == nil || *guard.ExpectedOrdinal < 0 ||
					uint32(*guard.ExpectedOrdinal) >= descriptor.Layout.Arity {
					return false
				}
			}
			childPath := child.Path
			if path != "" {
				childPath = path + "." + childPath
			}
			if !walk(child.DescriptorID, childPath) {
				return false
			}
		}
		return true
	}
	return leaves, walk(rootID, "") && len(leaves) != 0
}

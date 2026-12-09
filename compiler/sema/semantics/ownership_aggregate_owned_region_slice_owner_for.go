package semantics

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	semanticsflow "tetra_language/compiler/sema/semantics/flow"
	semanticsresources "tetra_language/compiler/sema/semantics/resources"
)

func aggregateOwnedRegionSliceOwnerForExpr(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) string {
	path, ok := resourcePathForExpr(expr)
	if !ok || state == nil {
		return ""
	}
	owners := []string{}
	for _, leaf := range regionLeafPaths(typeName, types, "") {
		owner, found := state.ownedRegionSliceOwner(joinResourcePath(path, leaf))
		if !found || owner == "" {
			continue
		}
		duplicate := false
		for _, existing := range owners {
			if state.resourcePathsAlias(existing, owner) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			owners = append(owners, owner)
		}
	}
	if len(owners) == 1 {
		return owners[0]
	}
	if len(owners) > 1 {
		return semanticsflow.AmbiguousOwnedRegionSliceOwner
	}
	return ""
}

func copyOwnedRegionSliceOwnerTreeFromPath(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if state == nil || dst == "" || src == "" {
		return
	}
	for _, leaf := range regionLeafPaths(typeName, types, "") {
		srcLeaf := joinResourcePath(src, leaf)
		if owner, ok := state.ownedRegionSliceOwner(srcLeaf); ok {
			state.bindOwnedRegionSliceOwner(joinResourcePath(dst, leaf), owner)
		}
	}
}

func ownedRegionSliceOwnerForExpr(expr frontend.Expr, state *regionState) string {
	return ownedRegionSliceOwnerForExprWithCalls(
		expr,
		state,
		nil,
		nil,
		nil,
		nil,
		"",
		nil,
	)
}

func ownedRegionSliceOwnerForBindingExpr(
	expr frontend.Expr,
	state *regionState,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, error) {
	call, ok := expr.(*frontend.CallExpr)
	if ok {
		owners, handled, unknown := functionTypedBorrowedSliceOwnerCandidates(
			call,
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if handled {
			if unknown || len(owners) > 1 {
				return "", ownershipDiagnosticf(
					call.At,
					("function-valued borrowed return has multiple possible " +
						"island owners; use a direct call with return provenance " +
						"or copy the result"),
				)
			}
			if len(owners) == 1 {
				return owners[0], nil
			}
			return "", nil
		}
	}
	return ownedRegionSliceOwnerForExprWithCalls(
		expr,
		state,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	), nil
}

func functionTypedBorrowedSliceOwnerCandidates(
	call *frontend.CallExpr,
	state *regionState,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) ([]string, bool, bool) {
	if call == nil {
		return nil, false, false
	}
	returnOwnership := ""
	paramOwnership := []string(nil)
	paramTypes := []string(nil)
	if local, ok := locals[call.Name]; ok && local.FunctionTypeValue {
		returnOwnership = local.FunctionReturnOwnership
		paramOwnership = local.FunctionParamOwnership
		paramTypes = local.FunctionParamTypes
	} else if global, ok := globals[call.Name]; ok && global.FunctionTypeValue {
		returnOwnership = global.FunctionReturnOwnership
		paramOwnership = global.FunctionParamOwnership
		paramTypes = global.FunctionParamTypes
	} else {
		return nil, false, false
	}
	if returnOwnership != "borrow" {
		return nil, true, false
	}
	owners := make([]string, 0, len(paramOwnership))
	unknown := false
	for index, ownership := range paramOwnership {
		if ownership != "borrow" || index >= len(call.Args) {
			continue
		}
		owner := ownedRegionSliceOwnerForExprWithCalls(
			call.Args[index],
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if owner == "" && index < len(paramTypes) {
			owner = aggregateOwnedRegionSliceOwnerForExpr(
				call.Args[index],
				paramTypes[index],
				types,
				state,
			)
		}
		if owner == "" {
			continue
		}
		if owner == semanticsflow.AmbiguousOwnedRegionSliceOwner {
			unknown = true
			continue
		}
		duplicate := false
		for _, existing := range owners {
			if state.resourcePathsAlias(existing, owner) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			owners = append(owners, owner)
		}
	}
	sort.Strings(owners)
	return owners, true, unknown
}

func ownedRegionSliceOwnerForExprWithCalls(
	expr frontend.Expr,
	state *regionState,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) string {
	if state == nil || expr == nil || isExplicitCopyExpr(expr) {
		return ""
	}
	if path, ok := resourcePathForExpr(expr); ok {
		if owner, found := state.ownedRegionSliceOwner(path); found {
			return owner
		}
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) == 0 {
		return ""
	}
	name := call.Name
	if target, ok := ResolveBuiltinAlias(name); ok {
		name = target
	}
	if name == managedSlicePrefixBuiltin || strings.HasPrefix(name, "core.slice_window_") ||
		strings.HasPrefix(name, "core.slice_prefix_") ||
		strings.HasPrefix(name, "core.slice_suffix_") ||
		strings.HasPrefix(name, "core.slice_borrow_") {
		return ownedRegionSliceOwnerForExprWithCalls(
			call.Args[0],
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
	}
	switch name {
	case "core.island_make_u8",
		"core.island_make_u16",
		"core.island_make_i32",
		"core.island_make_bool":
		if owner, ok := resourcePathForExpr(call.Args[0]); ok {
			return owner
		}
	}
	if owners, handled, unknown := functionTypedBorrowedSliceOwnerCandidates(
		call,
		state,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	); handled {
		if unknown || len(owners) > 1 {
			return semanticsflow.AmbiguousOwnedRegionSliceOwner
		}
		if len(owners) == 1 {
			return owners[0]
		}
		return ""
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		resolved = name
	}
	sig, ok := funcs[resolved]
	if !ok {
		sig, ok = funcs[name]
	}
	if !ok {
		return ""
	}
	paramIndex := sig.ReturnRegionParam
	if summaryIndex, found := sig.ReturnRegionSummary[""]; found {
		paramIndex = summaryIndex
	}
	if paramIndex < 0 || paramIndex >= len(call.Args) {
		return ""
	}
	return ownedRegionSliceOwnerForExprWithCalls(
		call.Args[paramIndex],
		state,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
}

func bindResourceTreeFromCallSummary(
	name string,
	typeName string,
	call *frontend.CallExpr,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (bool, error) {
	if len(sig.ReturnResourceSummary) == 0 {
		return freshIslandAggregateResultV2(name, typeName, sig, types, state), nil
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		dstLeaf := joinResourcePath(name, leaf)
		provenances := sig.ReturnResourceSummary[leaf]
		if len(provenances) == 0 {
			state.bindResource(dstLeaf, "", true)
			continue
		}
		if len(provenances) > 1 {
			state.bindUnknownResource(dstLeaf)
			continue
		}
		source, err := resourceSourceForCallProvenance(
			call.Args,
			sig,
			provenances[0],
			funcs,
			types,
			module,
			imports,
			state,
			call.At,
		)
		if err != nil {
			return true, err
		}
		if source.ambiguous || source.unknown || !source.known {
			state.bindUnknownResource(dstLeaf)
			continue
		}
		if _, consumed := state.consumedAt(source.name); consumed {
			state.bindTransferredResource(dstLeaf, source.name)
			continue
		}
		state.bindResource(dstLeaf, source.name, true)
	}
	return true, nil
}

func bindPatternResourceLocals(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" ||
		!typeContainsResourceHandle(scrutType, types) {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		bindResourceTreeFromPathOrUnknown(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return nil
		}
		bindResourceTreeFromPathOrUnknown(
			p.Name,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			bindResourceTreeFromPathOrUnknown(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				types,
				state,
			)
		}
	}
	return nil
}

func bindPatternOwnershipAliases(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		source := resourceElementPath(scrutineePath)
		state.bindOwnershipAlias(fallbackName, source)
		bindPatternOwnedAllocationAuthorityV1(
			fallbackName, info.ElemType, scrutineePath+".value", scrutineePath, types, state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == TypeOptional {
			source := resourceElementPath(scrutineePath)
			state.bindOwnershipAlias(p.Name, source)
			bindPatternOwnedAllocationAuthorityV1(
				p.Name, info.ElemType, scrutineePath+".value", scrutineePath, types, state,
			)
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			source := resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i)
			state.bindOwnershipAlias(binding, source)
			releaseSource := fmt.Sprintf("%s.%s.%d", scrutineePath, caseInfo.Name, i)
			bindPatternOwnedAllocationAuthorityV1(
				binding,
				caseInfo.PayloadTypes[i],
				releaseSource,
				scrutineePath,
				types,
				state,
			)
		}
	}
	return nil
}

func bindPatternOwnedAllocationAuthorityV1(
	binding string,
	typeName string,
	releaseSource string,
	scrutineePath string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if binding == "" || releaseSource == "" || state == nil ||
		!state.canonicalAggregateReleaseV1 {
		return
	}
	rootOwnsGuardedSum := state.ownedAllocationSlices[scrutineePath]
	if state.explicitMemoryRuntimeV2 {
		// A binder is a fresh scoped name: authority an earlier arm or match
		// gave the same spelling must not reach this one.
		delete(state.ownedAllocationSlices, binding)
		clearOwnedAllocationSliceFieldsV1(binding, state)
	}
	// On an explicit V2 build a sum local built with a statically known case
	// owns that case's leaves under their release paths. The binder names the
	// same allocation, so it takes the authority to move or drop it.
	leafOwned := func(path string) bool {
		return state.explicitMemoryRuntimeV2 && state.ownedAllocationSlices[path]
	}
	if ownedAllocationSliceType(typeName) {
		if rootOwnsGuardedSum || leafOwned(releaseSource) {
			state.ownedAllocationSlices[binding] = true
		}
		return
	}
	leaves, supported := OwnedAllocationLeavesV1(typeName, types)
	if !supported {
		return
	}
	for _, leaf := range leaves {
		if rootOwnsGuardedSum || leafOwned(joinResourcePath(releaseSource, leaf.Path)) {
			state.ownedAllocationSlices[joinResourcePath(binding, leaf.Path)] = true
		}
	}
}

// sumPayloadBinderOwnsV1 reports whether path is a match or if-let binder that
// holds owned allocation authority over an enum payload or an optional value
// on an explicit V2 build. Its ownership alias names the payload slot of the
// scrutinee, which has no storage spelling of its own.
func sumPayloadBinderOwnsV1(path string, state *regionState) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || !state.ownedAllocationSlices[path] {
		return false
	}
	source, ok := state.ownershipAliasSource(path)
	if !ok || source == "" {
		return false
	}
	parts := strings.Split(source, ".")
	last := parts[len(parts)-1]
	if last == "$elem" {
		return len(parts) > 1
	}
	return len(parts) > 2 && strings.HasPrefix(last, "payload") &&
		strings.HasPrefix(parts[len(parts)-2], "$case")
}

func bindPatternBorrowedPtrAliases(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		copyBorrowedPtrAliasesFromPath(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == TypeOptional {
			copyBorrowedPtrAliasesFromPath(
				p.Name,
				resourceElementPath(scrutineePath),
				info.ElemType,
				types,
				state,
			)
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			copyBorrowedPtrAliasesFromPath(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				types,
				state,
			)
		}
	}
	return nil
}

func copyBorrowedPtrAliasesFromPath(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if state == nil || dst == "" || src == "" || !typeMayContainPtr(typeName, types) {
		return
	}
	state.clearBorrowedPtrAliasTree(dst)
	for _, leaf := range ptrLeafPaths(typeName, types, "") {
		srcLeaf := joinResourcePath(src, leaf)
		if owner, borrowed := state.borrowedPtrAliasOwner(srcLeaf); borrowed {
			state.bindBorrowedPtrAlias(joinResourcePath(dst, leaf), owner)
		}
	}
}

func bindPatternOwnedRegionSliceLocals(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		copyOwnedRegionSliceOwnerTreeFromPath(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == TypeOptional {
			copyOwnedRegionSliceOwnerTreeFromPath(
				p.Name,
				resourceElementPath(scrutineePath),
				info.ElemType,
				types,
				state,
			)
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(
			p,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for index, binding := range p.Bindings {
			if index >= len(caseInfo.PayloadTypes) {
				break
			}
			copyOwnedRegionSliceOwnerTreeFromPath(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, index),
				caseInfo.PayloadTypes[index],
				types,
				state,
			)
		}
	}
	return nil
}

func bindPatternRegionLocals(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" || !typeMayContainRegion(scrutType, types) {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		copyRegionTreeFromPath(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return nil
		}
		copyRegionTreeFromPath(
			p.Name,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			copyRegionTreeFromPath(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				types,
				state,
			)
		}
	}
	return nil
}

func copyResourceTreeFromPath(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	knownSum := false
	if stateCanonicalReleaseV1(state) && typeContainsIslandReleaseV2(typeName, types, nil) {
		_, knownSum = OwnedReleaseSumLeavesV2(typeName, types)
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		dstLeaf := joinResourcePath(dst, leaf)
		srcLeaf := joinResourcePath(src, leaf)
		if id, ok := state.resourceID(srcLeaf); ok && !state.resourceUnknown(srcLeaf) {
			if _, consumed := state.consumedAt(srcLeaf); consumed {
				state.bindTransferredResource(dstLeaf, srcLeaf)
				continue
			}
			state.resourceVars[dstLeaf] = id
			continue
		}
		if _, exists := state.resourceID(srcLeaf); !exists && knownSum {
			// Checked local constructors omit inactive payloads. Preserve that
			// absence across a whole-sum copy; unknown payloads retain their IDs.
			continue
		}
		state.bindUnknownResource(dstLeaf)
	}
}

func resourceTreeHasPath(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) bool {
	if state == nil || prefix == "" {
		return false
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		if _, ok := state.resourceID(joinResourcePath(prefix, leaf)); ok {
			return true
		}
	}
	return false
}

func markResourceTreeUnknown(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		state.bindUnknownResource(joinResourcePath(prefix, leaf))
	}
}

func bindFreshResourceTree(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		state.bindResource(joinResourcePath(prefix, leaf), "", true)
	}
}

func resourceLeafPaths(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
) []string {
	return resourceLeafPathsVisiting(typeName, types, prefix, map[string]bool{})
}

func ptrLeafPaths(typeName string, types map[string]*TypeInfo, prefix string) []string {
	return ptrLeafPathsVisiting(typeName, types, prefix, map[string]bool{})
}

func resourceLeafPathsVisiting(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
	visiting map[string]bool,
) []string {
	if typeName == surfaceFrameTypeName {
		return nil
	}
	if isResourceHandleType(typeName) {
		return []string{prefix}
	}
	info, ok := types[typeName]
	if !ok {
		return nil
	}
	var out []string
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			out = append(
				out,
				resourceLeafPathsVisiting(
					field.TypeName,
					types,
					resourceFieldPath(prefix, field.Name),
					visiting,
				)...)
		}
	case TypeEnum:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, c := range info.EnumCases {
			for i, payload := range c.PayloadTypes {
				out = append(
					out,
					resourceLeafPathsVisiting(
						payload,
						types,
						resourceEnumPayloadPath(prefix, c.Ordinal, i),
						visiting,
					)...)
			}
		}
	case TypeArray, TypeOptional:
		out = append(
			out,
			resourceLeafPathsVisiting(
				info.ElemType,
				types,
				resourceElementPath(prefix),
				visiting,
			)...)
	}
	return out
}

func ptrLeafPathsVisiting(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
	visiting map[string]bool,
) []string {
	if typeName == "ptr" {
		return []string{prefix}
	}
	info, ok := types[typeName]
	if !ok {
		return nil
	}
	var out []string
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			out = append(
				out,
				ptrLeafPathsVisiting(
					field.TypeName,
					types,
					resourceFieldPath(prefix, field.Name),
					visiting,
				)...)
		}
	case TypeEnum:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, c := range info.EnumCases {
			for i, payload := range c.PayloadTypes {
				out = append(
					out,
					ptrLeafPathsVisiting(
						payload,
						types,
						resourceEnumPayloadPath(prefix, c.Ordinal, i),
						visiting,
					)...)
			}
		}
	case TypeArray, TypeOptional:
		out = append(
			out,
			ptrLeafPathsVisiting(
				info.ElemType,
				types,
				resourceElementPath(prefix),
				visiting,
			)...)
	}
	return out
}

func resourcePathForExpr(expr frontend.Expr) (string, bool) {
	return semanticsresources.PathForExpr(expr)
}

func resourceFieldPath(prefix string, field string) string {
	return semanticsresources.FieldPath(prefix, field)
}

func resourceEnumPayloadPath(prefix string, ordinal int32, index int) string {
	return semanticsresources.EnumPayloadPath(prefix, ordinal, index)
}

func resourceElementPath(prefix string) string {
	return semanticsresources.Path(prefix).Element().String()
}

func joinResourcePath(prefix string, leaf string) string {
	return semanticsresources.JoinPath(
		semanticsresources.Path(prefix),
		semanticsresources.Path(leaf),
	).String()
}

func resourcePathContains(prefix string, path string) bool {
	prefixPath := semanticsresources.Path(prefix)
	pathPath := semanticsresources.Path(path)
	return prefixPath == pathPath || prefixPath.IsAncestorOf(pathPath)
}

func resourcePathRelativeTo(path string, prefix string) (string, bool) {
	relative, ok := semanticsresources.Path(path).
		RelativeTo(semanticsresources.Path(prefix))
	return relative.String(), ok
}

func resourceSourceForPath(path string, state *regionState) resourceSourceResult {
	if state == nil || path == "" {
		return resourceSourceResult{}
	}
	if _, ok := state.resourceID(path); !ok {
		return resourceSourceResult{}
	}
	if state.resourceUnknown(path) {
		return resourceSourceResult{unknown: true}
	}
	return resourceSourceResult{name: path, known: true}
}

func returnResourceSummaryForExpr(
	expr frontend.Expr,
	typeName string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (ReturnResourceSummary, bool, error) {
	if state == nil || !typeContainsResourceHandle(typeName, types) {
		return nil, false, nil
	}
	summary := ReturnResourceSummary{}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		source, err := resourceSourceForExprLeaf(
			expr,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if err != nil {
			return nil, false, err
		}
		if source.ambiguous {
			return nil, false, ownershipDiagnosticf(
				expr.Pos(),
				"resource expression mixes resource provenance",
			)
		}
		if source.unknown {
			return nil, true, nil
		}
		if !source.known {
			continue
		}
		paramIndex, paramPath, ok := state.resourceParamOwner(source.name)
		if !ok {
			continue
		}
		summary[leaf] = appendResourceProvenance(summary[leaf], ResourceProvenance{
			ParamIndex: paramIndex,
			ParamPath:  paramPath,
		})
	}
	if len(summary) == 0 {
		return nil, false, nil
	}
	return summary, false, nil
}

func appendResourceProvenance(
	in []ResourceProvenance,
	provenance ResourceProvenance,
) []ResourceProvenance {
	for _, existing := range in {
		if existing == provenance {
			return in
		}
	}
	return append(in, provenance)
}

func bindCatchErrorResourceSummary(
	errorLocal string,
	call *frontend.CallExpr,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || errorLocal == "" || call == nil ||
		len(sig.ThrowResourceSummary) == 0 {
		return nil
	}
	state.clearResourceTree(errorLocal)
	for leaf, provenances := range sig.ThrowResourceSummary {
		var merged resourceSourceResult
		set := false
		for _, provenance := range provenances {
			source, err := resourceSourceForCallProvenance(
				call.Args,
				sig,
				provenance,
				funcs,
				types,
				module,
				imports,
				state,
				call.At,
			)
			if err != nil {
				return err
			}
			if !set {
				merged = source
				set = true
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		dst := joinResourcePath(errorLocal, leaf)
		if !set || merged.unknown {
			state.bindUnknownResource(dst)
			continue
		}
		if merged.ambiguous {
			return ownershipDiagnosticf(
				call.At,
				"resource expression mixes resource provenance",
			)
		}
		if !merged.known {
			continue
		}
		if _, consumed := state.consumedAt(merged.name); consumed {
			state.bindTransferredResource(dst, merged.name)
			continue
		}
		state.bindResource(dst, merged.name, true)
	}
	return nil
}

func recordTryCallThrowResourceSummary(
	call *frontend.CallExpr,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || call == nil || len(sig.ThrowResourceSummary) == 0 ||
		!typeContainsResourceHandle(sig.ThrowsType, types) {
		return nil
	}
	summary := ReturnResourceSummary{}
	for leaf, provenances := range sig.ThrowResourceSummary {
		for _, provenance := range provenances {
			source, err := resourceSourceForCallProvenance(
				call.Args,
				sig,
				provenance,
				funcs,
				types,
				module,
				imports,
				state,
				call.At,
			)
			if err != nil {
				return err
			}
			if source.ambiguous {
				return ownershipDiagnosticf(
					call.At,
					"resource expression mixes resource provenance",
				)
			}
			if source.unknown || !source.known {
				continue
			}
			paramIndex, paramPath, ok := state.resourceParamOwner(source.name)
			if !ok {
				continue
			}
			summary[leaf] = appendResourceProvenance(summary[leaf], ResourceProvenance{
				ParamIndex: paramIndex,
				ParamPath:  paramPath,
			})
		}
	}
	if len(summary) == 0 {
		return nil
	}
	return state.recordThrowResourceSummary(summary, call.At)
}

func resourceSourceForExprLeaf(
	expr frontend.Expr,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, error) {
	if islandEmptyCaseV2(expr, typeName, types) {
		return resourceSourceResult{}, nil
	}
	if leaf == "" {
		return resourceSourceForExpr(expr, funcs, module, imports, state)
	}
	if sourcePrefix, ok := resourcePathForExpr(expr); ok {
		source := resourceSourceForPath(joinResourcePath(sourcePrefix, leaf), state)
		if !source.known && !source.unknown {
			if wrapped, handled, err := resourceSourceForOptionalWrappedLeaf(
				expr,
				typeName,
				leaf,
				funcs,
				types,
				module,
				imports,
				state,
			); handled ||
				err != nil {
				return wrapped, err
			}
			if stateCanonicalReleaseV1(state) && islandSumResourceLeafV2(typeName, leaf, types) {
				return resourceSourceResult{}, nil
			}
			return resourceSourceResult{unknown: true}, nil
		}
		return source, nil
	}
	switch e := expr.(type) {
	case *frontend.TryExpr:
		return resourceSourceForExprLeaf(e.X, typeName, leaf, funcs, types, module, imports, state)
	case *frontend.AwaitExpr:
		return resourceSourceForExprLeaf(e.X, typeName, leaf, funcs, types, module, imports, state)
	case *frontend.StructLitExpr:
		return resourceSourceForStructFieldLeaf(
			e.Fields,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		)
	case *frontend.CallExpr:
		if info, ok := types[typeName]; ok && info.Kind == TypeStruct && e.Name == typeName {
			fields := make([]frontend.StructFieldInit, 0, len(info.Fields))
			for i, field := range info.Fields {
				if i >= len(e.Args) {
					break
				}
				fields = append(fields, frontend.StructFieldInit{Name: field.Name, Value: e.Args[i]})
			}
			return resourceSourceForStructFieldLeaf(
				fields,
				typeName,
				leaf,
				funcs,
				types,
				module,
				imports,
				state,
			)
		}
		if source, handled, err := resourceSourceForEnumConstructorLeaf(
			e,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		); handled || err != nil {
			return source, err
		}
		resolved, err := resolveCheckedCallName(e.Name, funcs, module, imports, e.At)
		if err != nil {
			return resourceSourceResult{}, err
		}
		sig, ok := funcs[resolved]
		if !ok {
			return resourceSourceResult{}, nil
		}
		if sig.ReturnResourceParam == regionUnknown && len(sig.ReturnResourceSummary) == 0 {
			return resourceSourceResult{unknown: true}, nil
		}
		provenances := sig.ReturnResourceSummary[leaf]
		if len(provenances) == 0 {
			return resourceSourceResult{}, nil
		}
		var merged resourceSourceResult
		for i, provenance := range provenances {
			source, err := resourceSourceForCallProvenance(
				e.Args,
				sig,
				provenance,
				funcs,
				types,
				module,
				imports,
				state,
				e.At,
			)
			if err != nil {
				return resourceSourceResult{}, err
			}
			if i == 0 {
				merged = source
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	case *frontend.MatchExpr:
		var merged resourceSourceResult
		set := false
		for _, c := range e.Cases {
			source, err := resourceSourceForExprLeaf(
				c.Value,
				typeName,
				leaf,
				funcs,
				types,
				module,
				imports,
				state,
			)
			if err != nil {
				return resourceSourceResult{}, err
			}
			if !set {
				merged = source
				set = true
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	case *frontend.CatchExpr:
		merged, err := resourceSourceForExprLeaf(
			e.Call,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if err != nil {
			return resourceSourceResult{}, err
		}
		caseScopes := state.catchExprScopes[e]
		for i, c := range e.Cases {
			caseScopeID := regionNone
			if i < len(caseScopes) {
				caseScopeID = caseScopes[i]
			}
			if caseScopeID == regionNone {
				caseScopeID = patternBindingScopeID(c.Pattern, state)
			}
			var source resourceSourceResult
			err := withActiveScope(state, caseScopeID, func() error {
				var err error
				source, err = resourceSourceForExprLeaf(
					c.Value,
					typeName,
					leaf,
					funcs,
					types,
					module,
					imports,
					state,
				)
				return err
			})
			if err != nil {
				return resourceSourceResult{}, err
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	default:
		return resourceSourceResult{}, nil
	}
}

func resourceSourceForOptionalWrappedLeaf(
	expr frontend.Expr,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, bool, error) {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeOptional {
		return resourceSourceResult{}, false, nil
	}
	tail, ok := resourceLeafTail(leaf, "$elem")
	if !ok {
		return resourceSourceResult{}, false, nil
	}
	source, err := resourceSourceForExprLeaf(
		expr,
		info.ElemType,
		tail,
		funcs,
		types,
		module,
		imports,
		state,
	)
	if err != nil {
		return resourceSourceResult{}, true, err
	}
	if source.known || source.unknown || source.ambiguous {
		return source, true, nil
	}
	return resourceSourceResult{}, false, nil
}

func resourceSourceForStructFieldLeaf(
	fields []frontend.StructFieldInit,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, error) {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeStruct {
		return resourceSourceResult{}, nil
	}
	byName := make(map[string]frontend.Expr, len(fields))
	for _, field := range fields {
		byName[field.Name] = field.Value
	}
	for _, field := range info.Fields {
		tail, ok := resourceLeafTail(leaf, field.Name)
		if !ok {
			continue
		}
		value := byName[field.Name]
		if value == nil {
			return resourceSourceResult{}, nil
		}
		return resourceSourceForExprLeaf(
			value,
			field.TypeName,
			tail,
			funcs,
			types,
			module,
			imports,
			state,
		)
	}
	return resourceSourceResult{}, nil
}

func resourceSourceForEnumConstructorLeaf(
	call *frontend.CallExpr,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, bool, error) {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeEnum {
		return resourceSourceResult{}, false, nil
	}
	caseType, caseInfo, found, err := resolveEnumCaseConstructorCall(
		call,
		types,
		module,
		imports,
	)
	if err != nil {
		return resourceSourceResult{}, true, err
	}
	if !found || caseType != typeName {
		return resourceSourceResult{}, false, nil
	}
	for i, payloadType := range caseInfo.PayloadTypes {
		if i >= len(call.Args) {
			break
		}
		tail, ok := resourceLeafTail(
			leaf,
			resourceEnumPayloadPath("", caseInfo.Ordinal, i),
		)
		if !ok {
			continue
		}
		source, err := resourceSourceForExprLeaf(
			call.Args[i],
			payloadType,
			tail,
			funcs,
			types,
			module,
			imports,
			state,
		)
		return source, true, err
	}
	return resourceSourceResult{}, true, nil
}

func resourceLeafTail(leaf string, head string) (string, bool) {
	return semanticsresources.LeafTail(leaf, head)
}

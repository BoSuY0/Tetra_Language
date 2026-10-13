package lower

import (
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// A flat erased closure parameter never changes its tag or capture storage.
// Its only source reads invoke the authenticated borrowing dispatcher. The
// ordinary composite release plan therefore owns the complete guarded root,
// with one physical token for each potential leaf and no partial-root flags.
func checkedErasedClosureConsumeEntryV8(
	checked semantics.CheckedFunc, binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1, source *semantics.CheckedProgram,
) bool {
	if source == nil || !checked.ExplicitMemoryRuntimeV2 || checked.Decl == nil ||
		checked.Async || checked.ThrowsType != "" || len(binding.DropFlags) != 0 ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		binding.FunctionID != checked.Name || descriptor.ID != binding.DescriptorID {
		return false
	}
	digest, err := releasecontract.ReleaseDescriptorDigestV1(descriptor)
	if err != nil || descriptor.ID != digest {
		return false
	}
	typ := source.Types[binding.TypeName]
	if typ == nil || typ.Kind != semantics.TypeEnum ||
		!strings.HasPrefix(typ.Name[strings.LastIndex(typ.Name, ".")+1:], "__v7_closure_erased_") ||
		len(typ.EnumCases) == 0 {
		return false
	}
	for _, variant := range typ.EnumCases {
		for _, payload := range variant.PayloadTypes {
			info := source.Types[payload]
			if info == nil || info.Kind == semantics.TypeStruct || info.Kind == semantics.TypeEnum ||
				info.Kind == semantics.TypeOptional || info.Kind == semantics.TypeArray ||
				info.Kind == semantics.TypeSlice && !canonicalOwnedSliceType(payload) {
				return false
			}
		}
	}
	leaves, supported := semantics.OwnedReleaseSumLeavesV2(binding.TypeName, source.Types)
	if !supported || len(leaves) == 0 || len(leaves) != len(binding.Tokens) {
		return false
	}
	paths := map[string]bool{}
	for _, leaf := range leaves {
		if !canonicalOwnedAllocationStorageType(leaf.TypeName) || paths[leaf.Path] {
			return false
		}
		paths[leaf.Path] = true
	}
	tokens := map[string]bool{}
	for _, token := range binding.Tokens {
		path := strings.ReplaceAll(token.LeafPath, "/", ".")
		if !paths[path] || token.TokenValueID == "" || tokens[token.TokenValueID] {
			return false
		}
		delete(paths, path)
		tokens[token.TokenValueID] = true
	}
	sig := source.FuncSigs[checked.Name]
	for i, param := range checked.Decl.Params {
		if param.Ownership != "consume" || binding.ValueID != "param:"+param.Name ||
			binding.BirthID != "entry:param:"+param.Name || i >= len(sig.ParamTypes) ||
			sig.ParamTypes[i] != binding.TypeName || i >= len(sig.ParamReleaseDescriptors) {
			continue
		}
		ref := sig.ParamReleaseDescriptors[i]
		if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
			ref.DescriptorID != descriptor.ID {
			return false
		}
		dispatchName := binding.TypeName + "_dispatch"
		dispatch, found := source.FuncSigs[dispatchName]
		if !found || len(dispatch.ParamTypes) == 0 || dispatch.ParamTypes[0] != binding.TypeName ||
			len(dispatch.ParamOwnership) == 0 || dispatch.ParamOwnership[0] != "borrow" {
			return false
		}
		generated := false
		for _, fn := range source.Funcs {
			if fn.Name == dispatchName && fn.Decl != nil && fn.Decl.Synthetic {
				generated = true
			}
		}
		return generated &&
			semantics.ErasedClosureReadOnlyBodyV8(checked.Decl.Body, param.Name, dispatchName)
	}
	return false
}

// An immutable, checked local constructor proves its other cases inactive.
// An unknown incoming carrier must provide every physical metadata lane.
func (l *lowerer) erasedClosureInactiveTokenV8(arg frontend.Expr, rootType, lanePath string) bool {
	if l == nil || l.canonicalRelease == nil || l.canonicalRelease.sourceCheckedProgramV1 == nil {
		return false
	}
	name, named := arg.(*frontend.IdentExpr)
	typ := l.types[rootType]
	if !named || typ == nil || typ.Kind != semantics.TypeEnum ||
		!strings.HasPrefix(rootType[strings.LastIndex(rootType, ".")+1:], "__v7_closure_erased_") {
		return false
	}
	provedCaller := false
	for _, fn := range l.canonicalRelease.sourceCheckedProgramV1.Funcs {
		if fn.Name == l.canonicalRelease.name && fn.ExplicitMemoryRuntimeV2 &&
			fn.Locals[name.Name].TypeName == rootType {
			provedCaller = true
		}
	}
	if !provedCaller {
		return false
	}
	leaves, supported := semantics.OwnedReleaseSumLeavesV2(rootType, l.types)
	if !supported {
		return false
	}
	path := strings.ReplaceAll(lanePath, "/", ".")
	wantCase := ""
	for _, leaf := range leaves {
		if leaf.Path == path && canonicalOwnedAllocationStorageType(leaf.TypeName) {
			wantCase = leaf.Case
		}
	}
	if wantCase == "" {
		return false
	}
	var birth *frontend.LetStmt
	count := 0
	var walk func([]frontend.Stmt)
	walk = func(stmts []frontend.Stmt) {
		for _, stmt := range stmts {
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				if s.Name == name.Name {
					birth, count = s, count+1
				}
			case *frontend.IfStmt:
				walk(s.Then)
				walk(s.Else)
			case *frontend.WhileStmt:
				walk(s.Body)
			case *frontend.ForRangeStmt:
				walk(s.Body)
			}
		}
	}
	walk(l.canonicalRelease.sourceBody)
	if count != 1 || birth.Mutable || birth.Type.Name != rootType {
		return false
	}
	switch value := birth.Value.(type) {
	case *frontend.CallExpr:
		typeName, variant, found := l.resolveEnumCaseConstructor(value)
		return found && typeName == rootType && len(value.Args) == len(variant.PayloadTypes) &&
			variant.Name != wantCase
	case *frontend.FieldAccessExpr:
		variant, found := typ.CaseMap[value.Field]
		return found && value.EnumType == rootType && value.EnumOrdinal == variant.Ordinal &&
			len(variant.PayloadTypes) == 0 && variant.Name != wantCase
	}
	return false
}

func (l *lowerer) erasedClosureCallTokenV8(
	arg frontend.Expr, rootType, lanePath string,
) (int, bool, bool) {
	if l.erasedClosureInactiveTokenV8(arg, rootType, lanePath) {
		return 0, true, true
	}
	if l == nil || l.canonicalRelease == nil || l.canonicalRelease.sourceCheckedProgramV1 == nil {
		return 0, false, false
	}
	name, named := arg.(*frontend.IdentExpr)
	if !named || !strings.HasPrefix(rootType[strings.LastIndex(rootType, ".")+1:],
		"__v7_closure_erased_") {
		return 0, false, false
	}
	provedCaller := false
	for _, fn := range l.canonicalRelease.sourceCheckedProgramV1.Funcs {
		if fn.Name == l.canonicalRelease.name && fn.ExplicitMemoryRuntimeV2 &&
			fn.Locals[name.Name].TypeName == rootType {
			provedCaller = true
		}
	}
	if !provedCaller {
		return 0, false, false
	}
	path := strings.ReplaceAll(lanePath, "/", ".")
	for _, binding := range l.canonicalRelease.bindings {
		if !binding.composite || binding.localName != name.Name || binding.binding.TypeName != rootType {
			continue
		}
		if leaf, found := canonicalReleaseLeafForPath(binding.leaves, path); found &&
			leaf.tokenLocal >= 0 {
			local, exists := l.canonicalRelease.tokenLocals[leaf.tokenValueID]
			if exists && local == leaf.tokenLocal {
				return local, true, false
			}
		}
	}
	// Local enum construction can retain a scalar source binding rather than
	// mint a composite one. Resolve that exact active payload's physical claim.
	caseName, payload, hasPath := strings.Cut(path, ".")
	index, err := strconv.Atoi(payload)
	if !hasPath || err != nil || strings.Contains(payload, ".") {
		return 0, false, false
	}
	var resolve func([]frontend.Stmt) (int, bool)
	resolve = func(stmts []frontend.Stmt) (int, bool) {
		for _, stmt := range stmts {
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				if s.Name != name.Name || s.Mutable || s.Type.Name != rootType {
					continue
				}
				ctor, called := s.Value.(*frontend.CallExpr)
				if !called {
					return 0, false
				}
				typeName, variant, found := l.resolveEnumCaseConstructor(ctor)
				if !found || typeName != rootType || variant.Name != caseName ||
					index < 0 || index >= len(ctor.Args) || len(ctor.Args) != len(variant.PayloadTypes) ||
					index >= len(variant.PayloadSlots) || variant.PayloadSlots[index] != 2 ||
					!canonicalOwnedAllocationStorageType(variant.PayloadTypes[index]) {
					return 0, false
				}
				return l.aggregateLeafOwnerTokenV1(ctor.Args[index], "")
			case *frontend.IfStmt:
				if local, found := resolve(s.Then); found {
					return local, true
				}
				if local, found := resolve(s.Else); found {
					return local, true
				}
			case *frontend.WhileStmt:
				if local, found := resolve(s.Body); found {
					return local, true
				}
			case *frontend.ForRangeStmt:
				if local, found := resolve(s.Body); found {
					return local, true
				}
			}
		}
		return 0, false
	}
	local, found := resolve(l.canonicalRelease.sourceBody)
	return local, found, false
}

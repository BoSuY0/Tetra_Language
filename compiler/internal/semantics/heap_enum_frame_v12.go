package semantics

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// HeapEnumConstructorLeafV12 identifies one statically active owner leaf and
// the checked expression or local path that supplies its authority.
type HeapEnumConstructorLeafV12 struct {
	Path       string
	TypeName   string
	SourcePath string
	Value      frontend.Expr
}

// HeapEnumConstructorSourceV12 is a whole source retired by a constructor.
// Expr is the exact source node, so the ordinary whole-value check does not
// reinterpret the move as a later read in the same statement.
type HeapEnumConstructorSourceV12 struct {
	Path     string
	TypeName string
	Expr     frontend.Expr
}

// HeapEnumConstructorProofV12 is source syntax only. It grants no authority.
// The checker must match every leaf to a live claim, and PLIR must transfer the
// same leaf set into the guarded root binding.
type HeapEnumConstructorProofV12 struct {
	Leaves  []HeapEnumConstructorLeafV12
	Sources []HeapEnumConstructorSourceV12
}

func heapEnumGuardedPayloadTypeV12(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if leaf.TypeName == "island" ||
			!(ownedAllocationSliceType(leaf.TypeName) ||
				ownedStringLeafV7(leaf.TypeName, types) ||
				ownedCollectionReleaseV7(leaf.TypeName, types)) ||
			len(leaf.Guards) == 0 {
			return false
		}
		if _, valid := heapEnumLeafGuardsV12(info, leaf); !valid {
			return false
		}
	}
	return true
}

func heapEnumRecursiveCollectionLeafV12(
	name string,
	types map[string]*TypeInfo,
) bool {
	info := types[name]
	if !ownedCollectionReleaseV7(name, types) || info == nil || info.Kind != TypeSlice {
		return false
	}
	element := types[info.ElemType]
	if element == nil || element.Kind != TypeEnum {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(element.Name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	extended := false
	for _, leaf := range leaves {
		if leaf.TypeName == "island" ||
			!(ownedAllocationSliceType(leaf.TypeName) ||
				ownedStringLeafV7(leaf.TypeName, types) ||
				ownedCollectionReleaseV7(leaf.TypeName, types)) ||
			len(leaf.Guards) == 0 {
			return false
		}
		guarded, valid := heapEnumLeafGuardsV12(element, leaf)
		if !valid {
			return false
		}
		extended = extended || guarded ||
			ownedCollectionReleaseV7(leaf.TypeName, types)
	}
	return extended
}

func heapEnumFrameTypeV12(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	extended := false
	for _, leaf := range leaves {
		recursiveCollection := heapEnumRecursiveCollectionLeafV12(leaf.TypeName, types)
		if leaf.TypeName == "island" ||
			!(ownedAllocationSliceType(leaf.TypeName) ||
				ownedStringLeafV7(leaf.TypeName, types) ||
				recursiveCollection) ||
			len(leaf.Guards) == 0 {
			return false
		}
		guarded, valid := heapEnumLeafGuardsV12(info, leaf)
		if !valid {
			return false
		}
		extended = extended || guarded
		if recursiveCollection {
			extended = true
		}
	}
	return extended
}

type heapEnumBirthIndexV12 struct {
	declarations map[string]*frontend.LetStmt
	invalid      map[string]bool
}

func heapEnumBirthIndexForV12(fn *frontend.FuncDecl) heapEnumBirthIndexV12 {
	index := heapEnumBirthIndexV12{
		declarations: map[string]*frontend.LetStmt{},
		invalid:      map[string]bool{},
	}
	if fn == nil {
		return index
	}
	_, _ = rewriteGlobalNodesV7(fn.Body, func(raw any) (any, error) {
		switch node := raw.(type) {
		case *frontend.LetStmt:
			if index.declarations[node.Name] != nil {
				index.invalid[node.Name] = true
			}
			index.declarations[node.Name] = node
		case *frontend.AssignStmt:
			if path, named := resourcePathForExpr(node.Target); named {
				root, _, _ := strings.Cut(path, ".")
				index.invalid[root] = true
			}
		}
		return raw, nil
	})
	return index
}

// HeapEnumConstructorProofForV12 resolves only immutable, direct aggregate
// births. Calls that produce a whole sum, borrowed roots, mutable nested sums,
// and cyclic aliases remain outside this construction.
func HeapEnumConstructorProofForV12(
	fn *frontend.FuncDecl,
	typeName string,
	value frontend.Expr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (HeapEnumConstructorProofV12, bool) {
	var proof HeapEnumConstructorProofV12
	if fn == nil || fn.Async || fn.HasThrows || fn.Closure || value == nil {
		return proof, false
	}
	index := heapEnumBirthIndexForV12(fn)
	active := map[string]bool{}
	sourceKeys := map[string]bool{}
	addSource := func(path, name string, expr frontend.Expr) {
		key := path + "\x00" + name
		if path == "" || sourceKeys[key] {
			return
		}
		sourceKeys[key] = true
		proof.Sources = append(proof.Sources, HeapEnumConstructorSourceV12{
			Path: path, TypeName: name, Expr: expr,
		})
	}
	var walk func(string, frontend.Expr, string, string, string) bool
	walk = func(
		name string,
		expr frontend.Expr,
		targetPath string,
		sourceRoot string,
		sourcePath string,
	) bool {
		if name == "island" || expr == nil {
			return false
		}
		if ownedAllocationSliceType(name) || ownedStringLeafV7(name, types) ||
			ownedCollectionReleaseV7(name, types) {
			from := ""
			if sourceRoot != "" {
				from = joinResourcePath(sourceRoot, sourcePath)
			} else if path, named := resourcePathForExpr(expr); named {
				from = path
				addSource(path, name, expr)
			}
			proof.Leaves = append(proof.Leaves, HeapEnumConstructorLeafV12{
				Path: targetPath, TypeName: name, SourcePath: from, Value: expr,
			})
			return true
		}
		info := types[name]
		if info == nil {
			return !typeContainsOwnedAllocationSlice(name, types, nil) &&
				!typeContainsIslandReleaseV2(name, types, nil)
		}
		if info.Kind == TypeOptional {
			if _, empty := expr.(*frontend.NoneLitExpr); empty {
				return true
			}
			if id, named := expr.(*frontend.IdentExpr); named {
				decl := index.declarations[id.Name]
				if decl == nil || decl.Mutable || index.invalid[id.Name] {
					return false
				}
				resolved, err := resolveTypeName(&decl.Type, module, imports)
				if err != nil {
					return false
				}
				if resolved == name {
					key := id.Name + "\x00" + name
					if active[key] {
						return false
					}
					active[key] = true
					defer delete(active, key)
					if sourceRoot != "" {
						return walk(name, decl.Value, targetPath, sourceRoot, sourcePath)
					}
					addSource(id.Name, name, expr)
					return walk(name, decl.Value, targetPath, id.Name, "")
				}
				if resolved != info.ElemType {
					return false
				}
			}
			return walk(info.ElemType, expr,
				joinResourcePath(targetPath, "value"), sourceRoot,
				joinResourcePath(sourcePath, "value"))
		}
		if id, named := expr.(*frontend.IdentExpr); named {
			decl := index.declarations[id.Name]
			if decl == nil || decl.Mutable || index.invalid[id.Name] {
				return false
			}
			resolved, err := resolveTypeName(&decl.Type, module, imports)
			if err != nil || resolved != name {
				return false
			}
			key := id.Name + "\x00" + name
			if active[key] {
				return false
			}
			active[key] = true
			defer delete(active, key)
			if sourceRoot != "" {
				return walk(name, decl.Value, targetPath, sourceRoot, sourcePath)
			}
			addSource(id.Name, name, expr)
			return walk(name, decl.Value, targetPath, id.Name, "")
		}
		switch info.Kind {
		case TypeStruct:
			literal, direct := expr.(*frontend.StructLitExpr)
			if !direct {
				return false
			}
			values := map[string]frontend.Expr{}
			for _, field := range literal.Fields {
				values[field.Name] = field.Value
			}
			for _, field := range info.Fields {
				child := values[field.Name]
				if child == nil || !walk(field.TypeName, child,
					joinResourcePath(targetPath, field.Name), sourceRoot,
					joinResourcePath(sourcePath, field.Name)) {
					return false
				}
			}
			return true
		case TypeEnum:
			variant, args, direct := heapEnumCaseBirthV12(
				name, expr, info, module, imports,
			)
			if !direct {
				return false
			}
			for i, child := range args {
				part := fmt.Sprintf("%s.%d", variant.Name, i)
				if !walk(variant.PayloadTypes[i], child,
					joinResourcePath(targetPath, part), sourceRoot,
					joinResourcePath(sourcePath, part)) {
					return false
				}
			}
			return true
		default:
			return !typeContainsOwnedAllocationSlice(name, types, nil) &&
				!typeContainsIslandReleaseV2(name, types, nil)
		}
	}
	if !walk(typeName, value, "", "", "") {
		return HeapEnumConstructorProofV12{}, false
	}
	sort.Slice(proof.Leaves, func(i, j int) bool {
		return proof.Leaves[i].Path < proof.Leaves[j].Path
	})
	sort.Slice(proof.Sources, func(i, j int) bool {
		return proof.Sources[i].Path < proof.Sources[j].Path
	})
	return proof, true
}

func heapEnumCaseBirthV12(
	name string,
	expr frontend.Expr,
	info *TypeInfo,
	module string,
	imports map[string]string,
) (EnumCaseInfo, []frontend.Expr, bool) {
	if call, direct := expr.(*frontend.CallExpr); direct && len(call.TypeArgs) == 0 {
		constructor := call.ResolvedType
		if constructor == "" {
			if dot := strings.LastIndex(call.Name, "."); dot > 0 {
				constructor, _ = resolveTypeName(
					&frontend.TypeRef{Name: call.Name[:dot]}, module, imports,
				)
			}
		}
		caseName := call.Name
		if dot := strings.LastIndex(caseName, "."); dot >= 0 {
			caseName = caseName[dot+1:]
		}
		variant, found := info.CaseMap[caseName]
		if constructor == name && found && len(call.Args) == len(variant.PayloadTypes) {
			return variant, call.Args, true
		}
	}
	field, constant := expr.(*frontend.FieldAccessExpr)
	if !constant {
		return EnumCaseInfo{}, nil, false
	}
	path, _ := resourcePathForExpr(field)
	dot := strings.LastIndex(path, ".")
	if dot < 1 {
		return EnumCaseInfo{}, nil, false
	}
	constructor, err := resolveTypeName(&frontend.TypeRef{Name: path[:dot]}, module, imports)
	variant, found := info.CaseMap[path[dot+1:]]
	return variant, nil, err == nil && constructor == name && found &&
		len(variant.PayloadTypes) == 0
}

func HeapEnumActiveLeafPathsV12(
	fn *frontend.FuncDecl,
	typeName string,
	value frontend.Expr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) ([]string, bool) {
	proof, exact := HeapEnumConstructorProofForV12(
		fn, typeName, value, types, module, imports,
	)
	if !exact {
		return nil, false
	}
	paths := make([]string, len(proof.Leaves))
	for i, leaf := range proof.Leaves {
		paths[i] = leaf.Path
	}
	return paths, true
}

func (s *regionState) finishHeapEnumFrameBirthV12(
	root string,
	name string,
	value frontend.Expr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) {
	if !heapEnumFrameTypeV12(name, types) {
		s.recordHeapEnumFrameBirthV10c(root, name, value, types)
		return
	}
	facts := s.heapEnumFrameFactsV10c
	if _, wholeMove := value.(*frontend.IdentExpr); wholeMove {
		return
	}
	if facts == nil || facts.fn == nil {
		return
	}
	proof, exact := HeapEnumConstructorProofForV12(
		facts.fn, name, value, types, module, imports,
	)
	if !exact {
		if facts.roots[root] && facts.err == nil {
			facts.err = ownershipDiagnosticf(value.Pos(),
				"guarded enum frame requires an exact nested constructor birth")
		}
		return
	}
	if err := s.bindHeapEnumConstructorAuthorityV12(
		root, proof, funcs, types, module, imports, value.Pos(),
	); err != nil {
		if facts.roots[root] && facts.err == nil {
			facts.err = err
		}
		return
	}
	if !facts.roots[root] || facts.err != nil {
		return
	}
	for _, leaf := range proof.Leaves {
		if !s.ownedAllocationSlices[joinResourcePath(root, leaf.Path)] {
			facts.err = ownershipDiagnosticf(value.Pos(),
				"guarded enum frame active leaf '%s' requires owned allocation authority",
				leaf.Path)
			return
		}
	}
}

func (s *regionState) bindHeapEnumConstructorAuthorityV12(
	root string,
	proof HeapEnumConstructorProofV12,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	pos frontend.Position,
) error {
	seen := map[string]bool{}
	for _, leaf := range proof.Leaves {
		key := leaf.SourcePath
		if key != "" {
			if !s.ownedAllocationSlices[key] {
				return ownershipDiagnosticf(pos,
					"guarded enum frame active leaf '%s' requires owned allocation authority",
					leaf.Path)
			}
			key = canonicalOwnedAllocationSliceOwnerV1(key, s)
		} else if !ownedAllocationSliceExprHasAuthority(
			leaf.Value, funcs, module, imports, s,
		) {
			return ownershipDiagnosticf(pos,
				"guarded enum frame active leaf '%s' requires owned allocation authority",
				leaf.Path)
		} else {
			at := leaf.Value.Pos()
			key = fmt.Sprintf("birth:%d:%d", at.Line, at.Col)
		}
		if seen[key] {
			return ownershipDiagnosticf(pos,
				"guarded enum frame active leaves require distinct owner authority")
		}
		seen[key] = true
	}
	prefix := root + "."
	clearOwnedAllocationSliceFieldsV1(root, s)
	delete(s.ownedAllocationSlices, root)
	for alias := range s.ownershipAliases {
		if alias == root || strings.HasPrefix(alias, prefix) {
			delete(s.ownershipAliases, alias)
		}
	}
	for _, source := range proof.Sources {
		markConsumedResourceValue(source.Path, source.TypeName, types, s, pos)
		for path := range s.ownedAllocationSlices {
			if path == source.Path || ownershipPathPrefix(source.Path, path) {
				delete(s.ownedAllocationSlices, path)
			}
		}
		if s.aggregateRetiredSourcesV1 == nil {
			s.aggregateRetiredSourcesV1 = map[frontend.Expr]bool{}
		}
		s.aggregateRetiredSourcesV1[source.Expr] = true
	}
	for _, leaf := range proof.Leaves {
		path := joinResourcePath(root, leaf.Path)
		s.clearConsumedTree(path)
		s.bindOwnershipAlias(path, "")
		s.ownedAllocationSlices[path] = true
	}
	return nil
}

func heapEnumFrameStagedMoveV12(
	target string,
	source string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || state.async || state.throwType != "" ||
		!strings.HasPrefix(source, "$enumFrameV10c_") || target == source ||
		!locals[target].Mutable || locals[target].TypeName == "" ||
		locals[target].TypeName != locals[source].TypeName {
		return false
	}
	return heapEnumFrameTypeV12(locals[target].TypeName, types)
}

func heapEnumFrameScopeTransferV12(
	target assignTargetInfo,
	targetType string,
	value frontend.Expr,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	state *regionState,
) bool {
	source, named := value.(*frontend.IdentExpr)
	return named && !target.Global && !target.ActorField && targetType != "" &&
		heapEnumFrameStagedMoveV12(target.Name, source.Name, locals, types, state)
}

func (p *collectionNestedSourceV7) heapEnumFrameMoveV12(
	stmt *frontend.AssignStmt,
) bool {
	target, namedTarget := stmt.Target.(*frontend.IdentExpr)
	source, namedSource := stmt.Value.(*frontend.IdentExpr)
	if !namedTarget || !namedSource || !heapEnumFrameStagedMoveV12(
		target.Name, source.Name, p.flow.locals, p.flow.types, p.flow.state,
	) {
		return false
	}
	p.values[target.Name] = cloneCollectionNestedValueV7(p.values[source.Name])
	p.consumed[source.Name] = true
	delete(p.consumed, target.Name)
	return true
}

func (p *collectionEnumSourceV8) heapEnumFrameMoveV12(
	stmt *frontend.AssignStmt,
) bool {
	target, namedTarget := stmt.Target.(*frontend.IdentExpr)
	source, namedSource := stmt.Value.(*frontend.IdentExpr)
	if !namedTarget || !namedSource || !heapEnumFrameStagedMoveV12(
		target.Name, source.Name, p.flow.locals, p.flow.types, p.flow.state,
	) || !p.values[source.Name] {
		return false
	}
	p.values[target.Name] = true
	p.owned[target.Name] = p.owned[source.Name]
	p.structs[target.Name] = p.structs[source.Name]
	p.consumed[source.Name] = true
	delete(p.consumed, target.Name)
	p.invalidateViews(target.Name)
	p.invalidateViews(source.Name)
	return true
}

func (p *collectionEnumSourceV8) guardedAggregateBirthV12(
	expr frontend.Expr,
	name string,
) bool {
	info := p.flow.types[name]
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, p.flow.types)
	facts := p.flow.state.heapEnumFrameFactsV10c
	if info == nil || info.Kind != TypeEnum || !heapEnumGuardedPayloadTypeV12(name, p.flow.types) ||
		!supported || len(leaves) == 0 || facts == nil || facts.fn == nil {
		return false
	}
	_, exact := HeapEnumConstructorProofForV12(
		facts.fn, name, expr, p.flow.types, p.flow.module, p.flow.imports,
	)
	return exact
}

func (p *collectionEnumSourceV8) guardedPayloadV12(
	expr frontend.Expr,
	name string,
) (bool, error) {
	info := p.flow.types[name]
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, p.flow.types)
	if info == nil || info.Kind != TypeEnum || !heapEnumGuardedPayloadTypeV12(name, p.flow.types) ||
		!supported || len(leaves) == 0 {
		return false, nil
	}
	if source, named := expr.(*frontend.IdentExpr); named && p.structs[source.Name] {
		if p.consumed[source.Name] {
			return true, ownershipDiagnosticf(expr.Pos(),
				"enum collection payload source '%s' is used after consume", source.Name)
		}
		p.consumed[source.Name] = true
		return true, nil
	}
	if p.guardedAggregateBirthV12(expr, name) {
		return true, nil
	}
	return true, ownershipDiagnosticf(expr.Pos(),
		"enum collection guarded payload requires an immutable direct case birth")
}

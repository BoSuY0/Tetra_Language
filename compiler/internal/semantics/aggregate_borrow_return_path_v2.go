package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// Region summaries identify a parameter, but cannot distinguish its sibling
// fields. Retain one checked, exact borrowed heap-leaf path through direct calls.
// A different return path, a local owner or an ownership-changing write keeps
// the original quarantine. This creates no release authority.
func refineAggregateBorrowReturnPathsV2(
	fn *frontend.FuncDecl, sig FuncSig, prior ReturnResourceSummary,
	locals map[string]LocalInfo, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, explicit bool,
) ReturnResourceSummary {
	if !explicit || fn == nil || sig.Async || sig.ThrowsType != "" {
		return prior
	}
	info := types[sig.ReturnType]
	leaves, supported := OwnedAllocationLeavesV1(sig.ReturnType, types)
	if info == nil || info.Kind != TypeStruct || !supported || len(leaves) != 1 {
		return prior
	}
	proof := aggregateBorrowReturnPathsV2{
		params: map[string]int{}, sig: sig, funcs: funcs, types: types,
		locals: locals, module: module, imports: imports, returns: map[string]ResourceProvenance{},
	}
	for index, param := range fn.Params {
		ownership := semanticStringAt(sig.ParamOwnership, index)
		name := semanticStringAt(sig.ParamTypes, index)
		if ownership == "consume" || semanticTypeNeedsReleaseLifecycleV1(name, types) &&
			ownership != "borrow" && ownership != "inout" {
			return prior
		}
		proof.params[param.Name] = index
	}
	if !proof.statements(fn.Body, leaves) || proof.returnCount == 0 {
		return prior
	}
	out := cloneReturnResourceSummary(prior)
	if out == nil {
		out = ReturnResourceSummary{}
	}
	seen := map[ResourceProvenance]bool{}
	for _, leaf := range leaves {
		source, found := proof.returns[leaf.Path]
		if !found || seen[source] {
			return prior
		}
		seen[source] = true
		if existing := out[leaf.Path]; len(existing) != 0 &&
			(len(existing) != 1 || existing[0] != source) {
			return prior
		}
		out[leaf.Path] = []ResourceProvenance{source}
	}
	return out
}

type aggregateBorrowReturnPathsV2 struct {
	params      map[string]int
	sig         FuncSig
	funcs       map[string]FuncSig
	types       map[string]*TypeInfo
	locals      map[string]LocalInfo
	module      string
	imports     map[string]string
	returns     map[string]ResourceProvenance
	returnCount int
}

func (p *aggregateBorrowReturnPathsV2) statements(
	stmts []frontend.Stmt, leaves []OwnedAllocationLeafV1,
) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.ReturnStmt:
			if !p.expression(value.Value) {
				return false
			}
			for _, leaf := range leaves {
				source, exact := p.source(value.Value, leaf.Path, leaf.TypeName)
				if !exact {
					return false
				}
				if before, found := p.returns[leaf.Path]; found && before != source {
					return false
				}
				p.returns[leaf.Path] = source
			}
			p.returnCount++
		case *frontend.LetStmt:
			if semanticTypeNeedsReleaseLifecycleV1(p.locals[value.Name].TypeName, p.types) ||
				!p.expression(value.Value) {
				return false
			}
		case *frontend.AssignStmt:
			_, targetType, err := resolveAssignTarget(value.Target, p.locals, nil, p.types)
			if err != nil || semanticTypeNeedsReleaseLifecycleV1(targetType, p.types) ||
				!p.expression(value.Target) || !p.expression(value.Value) ||
				!p.expression(value.CompoundValue) {
				return false
			}
		case *frontend.ExprStmt:
			if !p.expression(value.Expr) {
				return false
			}
		case *frontend.IfStmt:
			if !p.expression(value.Cond) || !p.statements(value.Then, leaves) ||
				!p.statements(value.Else, leaves) {
				return false
			}
		case *frontend.WhileStmt:
			if !p.expression(value.Cond) || !p.statements(value.Body, leaves) {
				return false
			}
		case *frontend.ForRangeStmt:
			if !p.expression(value.Start) || !p.expression(value.End) || !p.expression(value.Iterable) ||
				!p.statements(value.Body, leaves) {
				return false
			}
		case *frontend.BreakStmt, *frontend.ContinueStmt:
		default:
			return false
		}
	}
	return true
}

func (p *aggregateBorrowReturnPathsV2) source(
	expr frontend.Expr, leafPath string, leafType string,
) (ResourceProvenance, bool) {
	if literal, ok := expr.(*frontend.StructLitExpr); ok {
		field, rest, _ := strings.Cut(leafPath, ".")
		for _, item := range literal.Fields {
			if item.Name == field {
				return p.source(item.Value, rest, leafType)
			}
		}
		return ResourceProvenance{}, false
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		name, err := resolveCheckedCallName(call.Name, p.funcs, p.module, p.imports, call.At)
		callee, found := p.funcs[name]
		if err != nil || !found {
			return ResourceProvenance{}, false
		}
		source, exact := OwnedAllocationReturnSourceV1(callee,
			OwnedAllocationLeafV1{Path: leafPath, TypeName: leafType}, p.types)
		if !exact || source.ParamIndex < 0 || source.ParamIndex >= len(call.Args) ||
			semanticStringAt(callee.ParamOwnership, source.ParamIndex) != "borrow" &&
				semanticStringAt(callee.ParamOwnership, source.ParamIndex) != "inout" {
			return ResourceProvenance{}, false
		}
		return p.source(call.Args[source.ParamIndex], source.ParamPath, leafType)
	}
	path, direct := canonicalOwnershipAccessPath(expr)
	if !direct {
		return ResourceProvenance{}, false
	}
	if leafPath != "" {
		path += "." + leafPath
	}
	root, rest, _ := strings.Cut(path, ".")
	index, parameter := p.params[root]
	ownership := semanticStringAt(p.sig.ParamOwnership, index)
	if !parameter || ownership != "borrow" && ownership != "inout" ||
		!ownedAllocationSliceType(leafType) {
		return ResourceProvenance{}, false
	}
	boundary := releaseDataflowBoundaryV1{types: p.types}
	if boundary.pathTypeV1(
		path, map[string]string{root: semanticStringAt(p.sig.ParamTypes, index)},
	) != leafType {
		return ResourceProvenance{}, false
	}
	return ResourceProvenance{ParamIndex: index, ParamPath: rest}, true
}

func (p *aggregateBorrowReturnPathsV2) expression(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil, *frontend.IdentExpr, *frontend.NumberExpr, *frontend.BoolLitExpr,
		*frontend.StringLitExpr, *frontend.NoneLitExpr:
		return true
	case *frontend.FieldAccessExpr:
		return p.expression(value.Base)
	case *frontend.IndexExpr:
		return p.expression(value.Base) && p.expression(value.Index)
	case *frontend.BinaryExpr:
		return p.expression(value.Left) && p.expression(value.Right)
	case *frontend.UnaryExpr:
		return p.expression(value.X)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if !p.expression(field.Value) {
				return false
			}
		}
		return true
	case *frontend.CallExpr:
		if local, found := p.locals[value.Name]; found && local.FunctionTypeValue {
			return false
		}
		name, err := resolveCheckedCallName(value.Name, p.funcs, p.module, p.imports, value.At)
		callee, found := p.funcs[name]
		if err != nil || !found || callee.Async || callee.ThrowsType != "" ||
			!aggregateBorrowIdentityWritebackV2(callee) {
			return false
		}
		for _, ownership := range callee.ParamOwnership {
			if ownership == "consume" {
				return false
			}
		}
		if semanticTypeNeedsReleaseLifecycleV1(callee.ReturnType, p.types) {
			leaves, supported := OwnedAllocationLeavesV1(callee.ReturnType, p.types)
			if !supported || len(leaves) == 0 {
				return false
			}
			for _, leaf := range leaves {
				if _, exact := p.source(value, leaf.Path, leaf.TypeName); !exact {
					return false
				}
			}
		}
		for _, arg := range value.Args {
			if !p.expression(arg) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// The fixed point records identity entries for unchanged inout leaves too.
// Accept those exact identities; a new owner, another source or a union fails.
func aggregateBorrowIdentityWritebackV2(sig FuncSig) bool {
	for destination, leaves := range sig.InoutSliceOwnerSummary {
		if semanticStringAt(sig.ParamOwnership, destination) != "inout" {
			return false
		}
		for path, sources := range leaves {
			if len(sources) != 1 || sources[0].ParamIndex != destination || sources[0].ParamPath != path {
				return false
			}
		}
	}
	return true
}

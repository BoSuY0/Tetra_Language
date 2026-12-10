package semantics

import "tetra_language/compiler/frontend/syntax"

// A sparse edit borrows one backing for scoped swaps, relocations and drops.
// It cannot replace the backing or store or return an alias to it. Each
// operation checks liveness and bounds before touching the selected records.
func managedSparseEditFrame(
	fn *frontend.FuncDecl, sig FuncSig, types map[string]*TypeInfo, locals map[string]LocalInfo,
) (int, bool) {
	if !managedBackingScalarFrame(sig) || len(sig.Effects) != 1 || sig.Effects[0] != "mem" {
		return 0, false
	}
	index, moved, single := managedBackingParameters(sig, types)
	if !single || moved >= 0 || index >= len(fn.Params) ||
		fn.Params[index].Ownership != "inout" {
		return 0, false
	}
	if _, managed := CollectionRecordWidth(sig.ParamTypes[index], types); !managed {
		return 0, false
	}
	check := sparseEditCheck{backing: fn.Params[index].Name, locals: locals}
	return index, check.body(fn.Body, false) && check.changed
}

type sparseEditCheck struct {
	backing   string
	directory string
	metadata  func(string) bool
	scoped    func(*frontend.CallExpr) bool
	locals    map[string]LocalInfo
	changed   bool
}

func (c *sparseEditCheck) scalar(name string) bool {
	local, exists := c.locals[name]
	return exists && !local.ActorField && managedBackingScalar(local.TypeName)
}

func (c *sparseEditCheck) read(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case *frontend.BinaryExpr:
		if value.Op == frontend.TokenAmpAmp || value.Op == frontend.TokenPipePipe {
			return c.read(value.Left) && c.read(value.Right)
		}
	case *frontend.UnaryExpr:
		if value.Op == frontend.TokenBang {
			return c.read(value.X)
		}
	case *frontend.CallExpr:
		if value.Name == collectionSlotLiveBuiltin && c.operation(value, 2) ||
			c.scoped != nil && c.scoped(value) {
			return true
		}
	}
	return OwnedSliceBranchPlainReadV2(expr)
}

func (c *sparseEditCheck) body(stmts []frontend.Stmt, loop bool) bool {
	for _, stmt := range stmts {
		switch val := stmt.(type) {
		case *frontend.LetStmt:
			if !c.scalar(val.Name) || !c.read(val.Value) {
				return false
			}
		case *frontend.AssignStmt:
			if !c.target(val.Target) || !c.read(val.Value) || !c.read(val.CompoundValue) {
				return false
			}
		case *frontend.ExprStmt:
			if !c.edit(val.Expr) {
				return false
			}
		case *frontend.IfStmt:
			if !c.read(val.Cond) || !c.body(val.Then, loop) || !c.body(val.Else, loop) {
				return false
			}
		case *frontend.WhileStmt:
			if !c.read(val.Cond) || !c.body(val.Body, true) {
				return false
			}
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			if !loop {
				return false
			}
		case *frontend.ReturnStmt:
			if !c.read(val.Value) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (c *sparseEditCheck) target(expr frontend.Expr) bool {
	switch target := expr.(type) {
	case *frontend.IdentExpr:
		return c.scalar(target.Name)
	case *frontend.IndexExpr:
		return c.directory != "" && managedRingPathIs(target.Base, c.directory) &&
			c.read(target.Index)
	case *frontend.FieldAccessExpr:
		path, named := aggregateCollectionBirthPathV1(target)
		return named && c.metadata != nil && c.metadata(path)
	default:
		return false
	}
}

func (c *sparseEditCheck) edit(expr frontend.Expr) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return false
	}
	if c.scoped != nil && c.scoped(call) {
		return true
	}
	if !c.operation(call, 3) {
		return false
	}
	switch call.Name {
	case collectionSwapBuiltin:
		return true
	case collectionRelocateBuiltin, collectionDropSpanBuiltin:
		c.changed = true
		return true
	}
	return false
}

func (c *sparseEditCheck) operation(call *frontend.CallExpr, arity int) bool {
	return len(call.Args) == arity && len(call.TypeArgs) == 0 && len(call.ArgLabels) == 0 &&
		managedRingPathIs(call.Args[0], c.backing) && OwnedSliceBranchArmArgsPlainV2(call)
}

func bareManagedBackingIdentity(sig FuncSig, index int) bool {
	leaves := sig.InoutSliceOwnerSummary[index]
	sources := leaves[""]
	return len(leaves) == 1 && len(sources) == 1 &&
		sources[0] == (ResourceProvenance{ParamIndex: index})
}

package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1 identifies the one
// aggregate shape the canonical release lowering proves: a straight-line
// function that builds flat structs out of owned allocation slices it already
// holds in locals, reads their fields, and releases each allocation at most
// once through either the field or the local it came from.
//
// The aggregate transfer quarantine exists because moving an allocation into a
// field normally hides it from the release plan. It no longer does for this
// shape: the checker binds the field to the local as one ownership alias, so a
// release through either path retires the single cleanup owner the plan holds.
//
// The predicate is deliberately narrower than the quarantine it lifts. It
// rejects nested aggregates, any write to an aggregate after construction, and
// every field source other than an owned local or an allocation builtin called
// in place, because lowering has no proof for those and would fail an internal
// consistency check instead of reporting the documented quarantine.
func functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || sig.Async ||
		releaseLifecycleCrossesFunctionSignatureV1(sig, types) {
		return false
	}
	scan := aggregateReleaseScanV1{
		types:      types,
		module:     module,
		imports:    imports,
		sources:    map[string]bool{},
		aggregates: map[string]bool{},
	}
	for _, stmt := range fn.Body {
		if !scan.admits(stmt) {
			return false
		}
	}
	// A function that never built one of these aggregates cannot be the reason
	// the quarantine was raised, so it is not this proof's to lift.
	return len(scan.aggregates) != 0
}

// aggregateReleaseScanV1 walks the body once, in order, recording the owned
// allocation slice locals and the aggregates built from them so later
// statements can be judged against what is already in scope.
type aggregateReleaseScanV1 struct {
	types   map[string]*TypeInfo
	module  string
	imports map[string]string

	// sources holds locals of owned allocation slice type declared in this
	// body. Only these may supply an aggregate field.
	sources map[string]bool
	// aggregates holds locals whose type carries owned allocation slices in
	// its own fields.
	aggregates map[string]bool
}

func (s *aggregateReleaseScanV1) admits(stmt frontend.Stmt) bool {
	if !releaseQuarantineStmtIsStraightLineV1(stmt) {
		return false
	}
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return s.admitsLet(value)
	case *frontend.AssignStmt:
		// A write to an aggregate or to one of its sources would replace an
		// allocation the release plan already tracks under the old alias.
		return !s.namesTrackedLocal(value.Target) &&
			s.admitsReadOnlyExpr(value.Value)
	case *frontend.DropStmt:
		return s.admitsDrop(value)
	case *frontend.ExprStmt:
		return s.admitsReadOnlyExpr(value.Expr)
	case *frontend.PrintStmt:
		return s.admitsReadOnlyExpr(value.Value)
	case *frontend.ReturnStmt:
		return s.admitsReadOnlyExpr(value.Value)
	default:
		return false
	}
}

func (s *aggregateReleaseScanV1) admitsLet(stmt *frontend.LetStmt) bool {
	typeName, err := resolveTypeName(&stmt.Type, s.module, s.imports)
	if err != nil || typeName == "" {
		return false
	}
	if ownedAllocationSliceType(typeName) {
		if !s.admitsReadOnlyExpr(stmt.Value) {
			return false
		}
		s.sources[stmt.Name] = true
		return true
	}
	if !typeContainsOwnedAllocationSlice(typeName, s.types, nil) {
		return s.admitsReadOnlyExpr(stmt.Value)
	}
	if !s.admitsAggregateConstruction(typeName, stmt.Value) {
		return false
	}
	s.aggregates[stmt.Name] = true
	return true
}

// admitsAggregateConstruction reports whether one aggregate local is built the
// way the release plan can follow: a struct literal over a flat struct, whose
// every owned allocation slice field takes a local declared earlier in this
// same body.
func (s *aggregateReleaseScanV1) admitsAggregateConstruction(
	typeName string,
	expr frontend.Expr,
) bool {
	info := s.types[typeName]
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	owned := map[string]string{}
	for _, field := range info.Fields {
		if ownedAllocationSliceType(field.TypeName) {
			owned[field.Name] = field.TypeName
			continue
		}
		// A field that carries owned slices without being one is a nested
		// aggregate. Its leaves have no alias of their own, so a release
		// through them has no owner to retire.
		if typeContainsOwnedAllocationSlice(field.TypeName, s.types, nil) {
			return false
		}
	}
	literal, ok := expr.(*frontend.StructLitExpr)
	if !ok {
		return false
	}
	seen := map[string]bool{}
	births := 0
	for _, init := range literal.Fields {
		fieldType, isOwned := owned[init.Name]
		if !isOwned {
			if !s.admitsReadOnlyExpr(init.Value) {
				return false
			}
			continue
		}
		if !s.admitsOwnedFieldSource(fieldType, init.Value) {
			return false
		}
		if _, isCall := init.Value.(*frontend.CallExpr); isCall {
			births++
		}
		seen[init.Name] = true
	}
	// One literal can hold at most one allocation born in place. The release
	// plan proves a birth by finding the stores that put the new slice into the
	// binding's own storage, and it stops that search at the next birth. A
	// second allocation call in the same literal is evaluated before either
	// slice is stored, so the first binding's stores sit past a birth the
	// search will not cross and the plan rejects a function this scan admitted.
	// Declining here keeps the two in agreement: the shape stays behind the
	// documented quarantine instead of reaching lowering as an internal error.
	if births > 1 {
		return false
	}
	return len(seen) == len(owned)
}

// admitsOwnedFieldSource reports whether one owned allocation slice field is
// filled by something the release plan can anchor an owner on.
//
// Two shapes qualify. A local declared earlier in this body carries its own
// release binding, and construction aliases the field onto it. An allocation
// builtin called in place has no local, but it is still a birth the plan can
// bind: the field path names the storage the allocation lands in, so the
// binding is anchored there instead. Anything else - a user function, a
// borrowed view, an arbitrary expression - has no birth this proof can point
// at, so the aggregate transfer quarantine still covers it.
func (s *aggregateReleaseScanV1) admitsOwnedFieldSource(
	fieldType string,
	expr frontend.Expr,
) bool {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return s.sources[value.Name]
	case *frontend.CallExpr:
		return ownedAllocationSliceFieldBirthCallV1(value, fieldType) &&
			s.admitsReadOnlyCallArgs(value)
	default:
		return false
	}
}

func (s *aggregateReleaseScanV1) admitsReadOnlyCallArgs(
	call *frontend.CallExpr,
) bool {
	for _, arg := range call.Args {
		if !s.admitsReadOnlyExpr(arg) {
			return false
		}
	}
	return true
}

// ownedAllocationSliceFieldBirthCallV1 reports whether a call placed directly
// in an aggregate field is one of the allocation builtins whose result the
// release plan already knows how to bind, and whose element type is the one the
// field declares. A mismatch is not this proof's to lift.
func ownedAllocationSliceFieldBirthCallV1(
	call *frontend.CallExpr,
	fieldType string,
) bool {
	if call == nil || !ownedAllocationSliceType(fieldType) {
		return false
	}
	name := call.Name
	if resolved, ok := ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	returnType, ok := canonicalOwnedAllocationSliceBuiltinReturnType(name)
	return ok && returnType == fieldType
}

func (s *aggregateReleaseScanV1) admitsDrop(stmt *frontend.DropStmt) bool {
	switch target := stmt.Value.(type) {
	case *frontend.IdentExpr:
		// Either a plain owned local or a whole aggregate. The checker records
		// one owner per owned field for the latter, so lowering closes them
		// all; both are shapes the release plan can follow.
		return true
	case *frontend.FieldAccessExpr:
		base, named := target.Base.(*frontend.IdentExpr)
		return named && s.aggregates[base.Name]
	default:
		return false
	}
}

// admitsReadOnlyExpr reports whether an expression only reads what the scan
// tracks. It rejects any aggregate mentioned other than as the base of a field
// read, and any construction of a further release-bearing value, because such a
// construction is a second reason for the quarantine that this proof does not
// cover.
func (s *aggregateReleaseScanV1) admitsReadOnlyExpr(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return true
	case *frontend.IdentExpr:
		return !s.aggregates[value.Name]
	case *frontend.NumberExpr, *frontend.StringLitExpr, *frontend.BoolLitExpr:
		return true
	case *frontend.BinaryExpr:
		return s.admitsReadOnlyExpr(value.Left) &&
			s.admitsReadOnlyExpr(value.Right)
	case *frontend.UnaryExpr:
		return s.admitsReadOnlyExpr(value.X)
	case *frontend.IndexExpr:
		return s.admitsReadOnlyExpr(value.Base) &&
			s.admitsReadOnlyExpr(value.Index)
	case *frontend.FieldAccessExpr:
		if _, named := value.Base.(*frontend.IdentExpr); named {
			// Reading a field is the one mention of an aggregate that does not
			// move the aggregate itself.
			return true
		}
		return s.admitsReadOnlyExpr(value.Base)
	case *frontend.CallExpr:
		if value.ResolvedType != "" &&
			typeContainsOwnedAllocationSlice(value.ResolvedType, s.types, nil) &&
			!ownedAllocationSliceType(value.ResolvedType) {
			return false
		}
		for _, arg := range value.Args {
			if !s.admitsReadOnlyExpr(arg) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// namesTrackedLocal reports whether an assignment target names an aggregate or
// one of the locals that supplied an aggregate field, at any depth.
func (s *aggregateReleaseScanV1) namesTrackedLocal(expr frontend.Expr) bool {
	for {
		switch value := expr.(type) {
		case *frontend.IdentExpr:
			return s.aggregates[value.Name] || s.sources[value.Name]
		case *frontend.FieldAccessExpr:
			expr = value.Base
		case *frontend.IndexExpr:
			expr = value.Base
		default:
			return true
		}
	}
}

// CheckedFunctionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1 answers the
// same question for a checked function, so later stages can tell a proven
// aggregate release lifecycle apart from an unproven transfer.
func CheckedFunctionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
) bool {
	if fn.Decl == nil {
		return false
	}
	sig, ok := funcs[fn.Name]
	if !ok {
		return false
	}
	return functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
		fn.Decl,
		sig,
		types,
		fn.Module,
		fn.Imports,
	)
}

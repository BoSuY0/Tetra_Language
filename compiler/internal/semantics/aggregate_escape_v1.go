package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// functionHasCanonicalAggregateEscapeV1 identifies the aggregate transfer the
// sibling proof in aggregate_parameter_transfer_v1.go had to leave behind: a
// function that allocates in its own frame, fills the allocation, packs it
// into a flat struct and returns it.
//
// # Why it was behind the quarantine, and what changed
//
// The parameter transfer proof rests on the allocation having been born in
// the caller's frame, so that this frame never held a release for it. An
// allocation born *here* does have one, and the plan used to emit it at the
// very return that carries the allocation out: `exprPath` answers with one
// path and a struct literal has none, so `emitCleanupEdge` saw an empty
// transfer path, nothing recorded the struct as carrying anything, and the
// caller read freed memory. On linux-x64 that is a segmentation fault.
//
// `markAggregateEscape` in the PLIR cleanup plan closes that hole: a struct
// literal standing at an exit now retires every cleanup owner it names. So
// the frame emits no release for what it hands back, which is exactly the
// property this proof needs, and the two halves agree by construction.
//
// # What the shape is
//
// `lib.core.surface.begin_frame` is the corpus site and the whole shape:
//
//	let _: Int = core.surface_begin_frame(surface.handle)
//	let stride: Int = surface.width * 4
//	let pixels: []u8 = core.make_u8(stride * surface.height)
//	return Frame(surface: surface, ..., pixels: pixels)
//
// Every allocation the frame makes is bound to a local, and every one of
// those locals leaves inside the returned literal. Nothing is released here,
// nothing is left behind, and no path exits without the aggregate.
//
// # What is refused
//
//   - Any parameter carrying an owned allocation slice, owned or borrowed. An
//     owned one is the parameter transfer proof's shape; a borrowed one
//     cannot escape through an owned field, which the checker refuses outright
//     ("aggregate ... contains borrowed slice field ... that cannot escape
//     through owned return").
//   - An allocation the frame makes and does not hand out. Releasing it would
//     need a cleanup plan on a frame this proof claims has none.
//   - An allocation written straight into the field, with no local to name
//     it. See admitsReturn: the escape is recorded by retiring the owner the
//     field names, and there is none to retire.
//   - A local of aggregate type. The `let s = Struct(...); return s` spelling
//     stays quarantined: the escape is recorded at exits, and a literal bound
//     to a local moves its owners one statement earlier than that.
//   - A birth or an exit inside a branch or a loop. The accounting is
//     flow-insensitive, so it is only sound while both stand on the path that
//     always runs: two exits each handing out their own allocation balance
//     the books and leak on both paths at run time. Control flow that holds
//     neither a birth nor an exit is admitted; see admitsIf.
//   - A `drop`. A frame that releases and transfers the same allocation is
//     two claimants on one owner.
func functionHasCanonicalAggregateEscapeV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || sig.Async ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" {
		return false
	}
	if _, _, single := AggregateEscapeOwnedFieldV1(sig.ReturnType, types); !single {
		return false
	}
	ownedFields, ok := aggregateTransferOwnedFieldsV1(sig.ReturnType, types)
	if !ok || !aggregateEscapeParamsCarryNoClaimV1(fn, sig, types) {
		return false
	}
	scan := &aggregateEscapeScanV1{
		types:       types,
		funcs:       funcs,
		module:      module,
		imports:     imports,
		ownedFields: ownedFields,
		born:        map[string]string{},
		escaped:     map[string]bool{},
	}
	for _, stmt := range fn.Body {
		if !scan.admits(stmt) {
			return false
		}
	}
	// A frame that allocated nothing is not the reason the quarantine was
	// raised, and one holding an allocation the return did not carry out
	// would need the release plan this proof says it has none of.
	if len(scan.born) == 0 || len(scan.escaped) != len(scan.born) {
		return false
	}
	return scan.returned
}

// aggregateEscapeParamsCarryNoClaimV1 reports whether every parameter arrived
// without a release claim this frame would have to answer for.
//
// A borrowed slice is fine: the frame may read it, and the one place a claim
// could leave from -- an owned field of the returned literal -- takes only an
// allocation born here, so a borrow can never reach it. An owned slice
// parameter is the parameter transfer proof's shape, and leaving one unpacked
// would need a release this proof says the frame has none of. An aggregate
// carrying owned slices arrives whole and is a different proof again.
func aggregateEscapeParamsCarryNoClaimV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	types map[string]*TypeInfo,
) bool {
	for index := range fn.Params {
		typeName := semanticStringAt(sig.ParamTypes, index)
		if typeName == "" {
			return false
		}
		if ownedAllocationSliceType(typeName) {
			if semanticNormalizeOwnership(
				semanticStringAt(sig.ParamOwnership, index),
			) != "borrow" {
				return false
			}
			continue
		}
		if typeContainsOwnedAllocationSlice(typeName, types, nil) {
			return false
		}
	}
	return true
}

// functionClearsAggregateEscapeQuarantineV1 is what the checker asks, and it
// is deliberately one condition stricter than the proof.
//
// The proof is also what decides whether the signature carries a return
// release descriptor, and that decision is made once, before any body is
// checked, on an AST the checker has not yet rewritten. Asking the proof again
// afterwards can answer differently -- a method call spelled `__method.copy`
// has become `core.slice_copy_u8` by then -- and a frame admitted here whose
// signature advertises no claim is the one shape that must never exist: its
// callers cannot adopt what it hands out, so they stay quarantined and the
// build fails with no diagnostic that names the cause. Requiring the
// descriptor makes the seed the single decision and the two agree by
// construction.
func functionClearsAggregateEscapeQuarantineV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if sig.ReturnReleaseDescriptor == nil {
		return false
	}
	return functionHasCanonicalAggregateEscapeV1(
		fn,
		sig,
		funcs,
		types,
		module,
		imports,
	)
}

// aggregateEscapeScanV1 walks the body once, in order, recording the
// allocations the frame makes so the return can be held to carrying every one
// of them out.
type aggregateEscapeScanV1 struct {
	types   map[string]*TypeInfo
	funcs   map[string]FuncSig
	module  string
	imports map[string]string

	ownedFields map[string]string

	// born maps each local the frame allocated into to its slice type.
	born map[string]string
	// escaped records the born locals a returned literal took.
	escaped map[string]bool
	// returned records that a qualifying return has been seen.
	returned bool
	// nested records that the walk is inside a branch or a loop, where
	// neither a birth nor an exit may stand.
	nested bool
}

func (s *aggregateEscapeScanV1) admits(stmt frontend.Stmt) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return s.admitsLet(value)
	case *frontend.AssignStmt:
		return s.admitsAssign(value)
	case *frontend.ExprStmt:
		return s.isInert(value.Expr)
	case *frontend.PrintStmt:
		return s.isInert(value.Value)
	case *frontend.ReturnStmt:
		return s.admitsReturn(value)
	case *frontend.IfStmt:
		return s.admitsIf(value)
	case *frontend.WhileStmt:
		return s.admitsWhile(value)
	case *frontend.ForRangeStmt:
		return s.admitsForRange(value)
	default:
		return false
	}
}

// admitsIf, admitsWhile and admitsForRange let the frame decide how big the
// allocation should be, and fill it once it has one.
//
// `lib.core.block.tree_init` is the corpus site and the smaller half of the
// shape:
//
//	var safe_capacity: Int = capacity
//	if safe_capacity < 0:
//	    safe_capacity = 0
//	let storage: []i32 = core.make_i32(safe_capacity * tree_node_stride())
//	return BlockTree(storage: storage, ...)
//
// The accounting this proof does is flow-insensitive: it counts the births it
// saw against the births the return carried out, and both counts are read
// once, at the end. That is only sound while every birth and every exit
// stands on the path that always runs, so a nested block may hold neither.
// admitsLet and admitsReturn enforce that through `nested`, and the rest of
// the body is held to exactly the bar it is held to at the top: inert reads,
// scalar locals, and element stores into what the frame allocated.
//
// A loop filling the allocation is the other half, and needs nothing further:
// admitsAssign already requires the stored value and the index to name no
// allocation, so running the store any number of times moves nothing.
//
// The condition and the bounds are judged as inert. A loop counting over a
// born local -- `for word in storage:` -- is refused with them, because
// isInert refuses a born local everywhere; reading its elements would be
// sound, and admitting it is a separate rung.
func (s *aggregateEscapeScanV1) admitsIf(stmt *frontend.IfStmt) bool {
	if !s.isInert(stmt.Cond) {
		return false
	}
	return s.admitsNested(stmt.Then) && s.admitsNested(stmt.Else)
}

func (s *aggregateEscapeScanV1) admitsWhile(stmt *frontend.WhileStmt) bool {
	if !s.isInert(stmt.Cond) {
		return false
	}
	return s.admitsNested(stmt.Body)
}

func (s *aggregateEscapeScanV1) admitsForRange(
	stmt *frontend.ForRangeStmt,
) bool {
	if !s.isInert(stmt.Start) || !s.isInert(stmt.End) ||
		!s.isInert(stmt.Iterable) {
		return false
	}
	return s.admitsNested(stmt.Body)
}

// admitsNested walks a block that does not always run.
func (s *aggregateEscapeScanV1) admitsNested(body []frontend.Stmt) bool {
	outer := s.nested
	s.nested = true
	defer func() { s.nested = outer }()
	for _, inner := range body {
		if !s.admits(inner) {
			return false
		}
	}
	return true
}

// admitsLet records one allocation, or judges an ordinary local.
//
// The allocation has to be written in place. A local taking its slice from
// somewhere else -- a parameter, a field, another local -- is an alias rather
// than a birth, and the frame holding two names for one allocation is not
// what this proof counts.
func (s *aggregateEscapeScanV1) admitsLet(stmt *frontend.LetStmt) bool {
	typeName, err := resolveTypeName(&stmt.Type, s.module, s.imports)
	if err != nil || typeName == "" {
		return false
	}
	if ownedAllocationSliceType(typeName) {
		// The nested half of this guard is belt and braces, and stays
		// because it states locally what the frame is allowed to do.
		// Measured: a local born in an arm or a loop body is out of
		// scope after it ("identifier 'raw' is out of scope"), so it
		// can never fill a field of the top-level return, and the
		// born/escaped count at the end of the proof refuses every
		// shape this line alone would. Removing it flips no test.
		if s.nested || s.born[stmt.Name] != "" ||
			!s.allocatesInPlace(stmt.Value, typeName) {
			return false
		}
		s.born[stmt.Name] = typeName
		return true
	}
	if typeContainsOwnedAllocationSlice(typeName, s.types, nil) {
		return false
	}
	return s.isInert(stmt.Value)
}

// admitsAssign lets the frame fill what it allocated.
//
// An element store through a born local is the only write admitted, and it is
// the one the shape needs: an allocation handed out unfilled would be of no
// use to the caller. The stored value mentions no allocation, so no store can
// make a second name for one.
func (s *aggregateEscapeScanV1) admitsAssign(stmt *frontend.AssignStmt) bool {
	if !s.isInert(stmt.Value) || !s.isInert(stmt.CompoundValue) {
		return false
	}
	index, isIndex := stmt.Target.(*frontend.IndexExpr)
	if !isIndex {
		return s.isInert(stmt.Target)
	}
	base, named := index.Base.(*frontend.IdentExpr)
	if !named || s.born[base.Name] == "" {
		return s.isInert(stmt.Target)
	}
	return s.isInert(index.Index)
}

// admitsReturn judges the one exit: a struct literal that fills every owned
// field of the return type with an allocation this frame is handing over, and
// every other field with an expression that mentions no allocation at all.
//
// An owned field takes a born local, written as nothing but its own name and
// taken by exactly one field. An allocation written straight into the field
// is refused even though it is plainly a transfer: the cleanup plan records
// the escape by retiring the owner a field names, and a call standing there
// has no owner to retire. Measured, both spellings of it fail in lowering --
// a builtin with "unplanned release birth", a transferring helper with the
// aggregate transfer quarantine itself -- so admitting it here would put the
// checker ahead of what the lane can lower.
func (s *aggregateEscapeScanV1) admitsReturn(stmt *frontend.ReturnStmt) bool {
	literal, isLiteral := stmt.Value.(*frontend.StructLitExpr)
	if s.nested || !isLiteral {
		return false
	}
	filled := 0
	for _, init := range literal.Fields {
		fieldType, isOwned := s.ownedFields[init.Name]
		if !isOwned {
			if !s.isInert(init.Value) {
				return false
			}
			continue
		}
		ident, named := init.Value.(*frontend.IdentExpr)
		if !named || s.born[ident.Name] != fieldType ||
			s.escaped[ident.Name] {
			return false
		}
		s.escaped[ident.Name] = true
		filled++
	}
	if filled != len(s.ownedFields) {
		return false
	}
	s.returned = true
	return true
}

// allocatesInPlace reports whether an expression is an allocation of the
// given slice type made right here, with nothing but inert arguments. A
// builtin is read off the canonical list; a user call has to declare the type
// it returns, own it, and carry the release descriptor that says the caller
// receives the claim.
func (s *aggregateEscapeScanV1) allocatesInPlace(
	expr frontend.Expr,
	typeName string,
) bool {
	call, isCall := expr.(*frontend.CallExpr)
	if !isCall {
		return false
	}
	returnType, isBuiltin :=
		canonicalOwnedAllocationSliceBuiltinReturnType(call.Name)
	if !isBuiltin {
		name, err := resolveCheckedCallName(
			call.Name, s.funcs, s.module, s.imports, call.At,
		)
		sig, found := s.funcs[name]
		if err != nil || !found || sig.ReturnReleaseDescriptor == nil ||
			semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" {
			return false
		}
		returnType = sig.ReturnType
	}
	if returnType != typeName {
		return false
	}
	for _, arg := range call.Args {
		if !s.isInert(arg) {
			return false
		}
	}
	return true
}

// isInert reports whether an expression can stand anywhere in this body
// without touching what the escape rests on: it must name no allocation the
// frame holds and build no further one. That leaves every born local with
// exactly one use that moves it -- the field it fills.
func (s *aggregateEscapeScanV1) isInert(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return true
	case *frontend.IdentExpr:
		return s.born[value.Name] == ""
	case *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
		return true
	case *frontend.BinaryExpr:
		return s.isInert(value.Left) && s.isInert(value.Right)
	case *frontend.UnaryExpr:
		return s.isInert(value.X)
	case *frontend.IndexExpr:
		return s.isInert(value.Base) && s.isInert(value.Index)
	case *frontend.FieldAccessExpr:
		return s.isInert(value.Base)
	case *frontend.CallExpr:
		return s.isInertCall(value)
	default:
		return false
	}
}

// isInertCall refuses every call that could put a second release-bearing
// value in the frame, and judges the arguments of the rest. A callee this
// frame cannot resolve is judged on what the checker recorded for the call
// itself, so an unknown one producing a slice is refused rather than trusted.
func (s *aggregateEscapeScanV1) isInertCall(call *frontend.CallExpr) bool {
	if _, isBuiltin :=
		canonicalOwnedAllocationSliceBuiltinReturnType(call.Name); isBuiltin {
		return false
	}
	if call.ResolvedType != "" &&
		(ownedAllocationSliceType(call.ResolvedType) ||
			typeContainsOwnedAllocationSlice(call.ResolvedType, s.types, nil)) {
		return false
	}
	name, err := resolveCheckedCallName(
		call.Name, s.funcs, s.module, s.imports, call.At,
	)
	if sig, found := s.funcs[name]; err == nil && found {
		if ownedAllocationSliceType(sig.ReturnType) ||
			typeContainsOwnedAllocationSlice(sig.ReturnType, s.types, nil) {
			return false
		}
	}
	for _, arg := range call.Args {
		if !s.isInert(arg) {
			return false
		}
	}
	return true
}

// AggregateEscapeOwnedFieldV1 reports the one owned allocation slice field of a
// flat struct, by name and by type.
//
// The escape is proven for a struct carrying exactly one such field, and the
// release contract is why: a signature carries a single return release
// descriptor, so a frame handing back two allocations inside one value has
// nothing to name the second with. `lib.core.surface.Frame` carries one, and so
// does every escaping aggregate in the corpus.
func AggregateEscapeOwnedFieldV1(
	typeName string,
	types map[string]*TypeInfo,
) (string, string, bool) {
	owned, ok := aggregateTransferOwnedFieldsV1(typeName, types)
	if !ok || len(owned) != 1 {
		return "", "", false
	}
	info := types[typeName]
	for _, field := range info.Fields {
		if fieldType, isOwned := owned[field.Name]; isOwned {
			return field.Name, fieldType, true
		}
	}
	return "", "", false
}

// aggregateEscapeReturnFieldTypeV1 reports the slice type a frame hands back
// inside its returned aggregate, for a frame the escape proof admits.
//
// It is what decides whether the signature carries a return release
// descriptor, and that descriptor is the whole of what a caller reads to know
// the claim arrived. Tying it to the proof keeps the contract saying exactly
// what is true: a frame that does not transfer advertises nothing, and a
// caller adopts nothing from it.
func aggregateEscapeReturnFieldTypeV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, bool) {
	_, fieldType, ok := AggregateEscapeOwnedFieldV1(sig.ReturnType, types)
	if !ok {
		return "", false
	}
	if !functionHasCanonicalAggregateEscapeV1(
		fn,
		sig,
		funcs,
		types,
		module,
		imports,
	) {
		return "", false
	}
	return fieldType, true
}

// CheckedFunctionHasCanonicalAggregateEscapeV1 answers the same question for
// a checked function, so the PLIR builder can tell a frame that hands its one
// allocation out at a single exit apart from one that kept it across a branch
// without a quarantine to say so.
//
// It asks the proof rather than the wrapper the checker asks. By this point
// the AST has been rewritten, and the return release descriptor the wrapper
// insists on was decided before that on the original tree; reading it here
// would compare two different decisions. What the builder needs is the one
// this body supports now.
func CheckedFunctionHasCanonicalAggregateEscapeV1(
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
	return functionHasCanonicalAggregateEscapeV1(
		fn.Decl,
		sig,
		funcs,
		types,
		fn.Module,
		fn.Imports,
	)
}

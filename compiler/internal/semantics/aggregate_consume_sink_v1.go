package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// functionHasCanonicalAggregateConsumeSinkV1 identifies the other end of the
// aggregate escape: a function that is handed a struct by `consume`, reads it,
// and lets the allocation inside it go.
//
// `lib.core.surface.present` is the corpus site and the whole shape:
//
//	func present(frame: consume Frame) -> Int
//	uses mem, surface:
//	    let _0 = frame.surface.handle
//	    return core.surface_present_rgba(
//	        _0, frame.pixels, frame.width, frame.height, frame.stride,
//	    )
//
// # Why it was behind the quarantine
//
// functionSignatureNeedsAggregateReleaseQuarantine marks any by-value
// parameter carrying an owned allocation slice, on the signature alone, and
// the one proof that clears it -- functionHasCanonicalNonOwningAggregateFrameV1
// -- refuses a `consume` parameter by name, for a good reason: that parameter
// *is* transferred, so this frame owes it a release, and a frame that owes one
// is not the frame that owns nothing.
//
// So the release is this frame's to emit, and the question is only whether the
// cleanup plan emits it in the right place. It does, and by the same machinery
// the escape proof rests on: `consumeParamOwners` puts every `consume`
// parameter into the plan's owner list at entry, and `emitCleanupEdge` retires
// each owner at every edge that leaves its scope, which for a parameter is the
// function's own exits. What was missing was not the plan but the claim: the
// signature carried no release descriptor for an aggregate parameter, so PLIR
// minted no binding and the owner list was empty.
//
// # What the shape is
//
// One `consume` parameter of a flat struct type with exactly one owned
// allocation slice field -- one, because a signature carries one release
// descriptor per parameter, so a frame handed two allocations inside one value
// has nothing to name the second with. The frame reads fields, hands the owned
// field to calls that do not take it, and returns something that carries no
// allocation. It allocates nothing and releases nothing explicitly.
//
// # What is refused
//
//   - Any mention of the consumed parameter except as the base of a field
//     read. Returning it, assigning it or handing it whole to a callee would
//     each move the claim somewhere this proof does not follow.
//   - The owned field anywhere but as the base of an element read and as a
//     whole argument to a call that leaves it here. Binding it to a local or
//     returning it hands the allocation past the exits the plan covers.
//   - A callee that consumes the owned field. Then the release is retired
//     twice, once by the callee and once by this frame's exits.
//   - A `core.` builtin that PLIR rewrites into an operation of its own. The
//     surface and net families stay calls and are admitted; everything else
//     keeps the refusal, for the reasons coreBuiltinStaysACallV1 gives. The
//     two gates have to agree or the function fails in the verifier instead of
//     being quarantined.
//   - A second parameter carrying an owned allocation slice, owned or
//     borrowed, and a return type carrying one. Each would need its own
//     argument about a claim this proof does not track.
//   - An allocation of the frame's own, a `drop`, an assignment, and control
//     flow of any kind. The escape proof refuses the same list for the same
//     reason: every exit is judged on its own here, and a frame with two of
//     them is a coverage question this slice does not buy.
func functionHasCanonicalAggregateConsumeSinkV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || sig.Async || fn.HasThrows {
		return false
	}
	if typeContainsOwnedAllocationSlice(sig.ReturnType, types, nil) {
		return false
	}
	name, fieldName, _, ok := aggregateConsumeSinkParamV1(fn, sig, types)
	if !ok {
		return false
	}
	scan := &aggregateConsumeSinkScanV1{
		types:     types,
		funcs:     funcs,
		module:    module,
		imports:   imports,
		consumed:  name,
		ownedPath: name + "." + fieldName,
	}
	for _, stmt := range fn.Body {
		if !scan.admits(stmt) {
			return false
		}
	}
	return true
}

// aggregateConsumeSinkParamV1 names the single `consume` aggregate parameter
// and the owned allocation slice field inside it, and refuses every other way
// a claim could reach the frame.
//
// A borrowed or `inout` aggregate is not transferred, so it is not this
// frame's to release and not this proof's to speak for. A bare owned
// allocation slice parameter already has a release lifecycle of its own that
// the lane has always lowered, and admitting one here would mean reasoning
// about two claims at once.
func aggregateConsumeSinkParamV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	types map[string]*TypeInfo,
) (string, string, string, bool) {
	consumed, fieldName, fieldType := "", "", ""
	for index := range fn.Params {
		typeName := semanticStringAt(sig.ParamTypes, index)
		if typeName == "" {
			return "", "", "", false
		}
		ownership := semanticNormalizeOwnership(
			semanticStringAt(sig.ParamOwnership, index),
		)
		if ownedAllocationSliceType(typeName) {
			return "", "", "", false
		}
		if !typeContainsOwnedAllocationSlice(typeName, types, nil) {
			continue
		}
		if ownership != "consume" || consumed != "" {
			return "", "", "", false
		}
		field, slice, single := AggregateEscapeOwnedFieldV1(typeName, types)
		if !single {
			return "", "", "", false
		}
		consumed = fn.Params[index].Name
		fieldName, fieldType = field, slice
	}
	if consumed == "" {
		return "", "", "", false
	}
	return consumed, fieldName, fieldType, true
}

// aggregateConsumeSinkFieldTypeV1 reports the slice type a frame is handed
// inside its consumed aggregate, for a frame this proof admits.
//
// It is what decides whether the signature carries a release descriptor for
// that parameter, and the descriptor is the whole of what PLIR reads to mint
// the binding the exits retire. Tying it to the proof keeps the contract
// saying exactly what is true: a frame that does not release advertises
// nothing, and a caller hands nothing over to it.
func aggregateConsumeSinkFieldTypeV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (int, string, bool) {
	name, _, fieldType, ok := aggregateConsumeSinkParamV1(fn, sig, types)
	if !ok {
		return 0, "", false
	}
	if !functionHasCanonicalAggregateConsumeSinkV1(
		fn,
		sig,
		funcs,
		types,
		module,
		imports,
	) {
		return 0, "", false
	}
	for index := range fn.Params {
		if fn.Params[index].Name == name {
			return index, fieldType, true
		}
	}
	return 0, "", false
}

// aggregateConsumeSinkScanV1 walks the body once, in order, holding the
// consumed parameter to being read and nothing else.
type aggregateConsumeSinkScanV1 struct {
	types   map[string]*TypeInfo
	funcs   map[string]FuncSig
	module  string
	imports map[string]string

	// consumed is the parameter name the frame was handed.
	consumed string
	// ownedPath is the one field path inside it that carries an allocation.
	ownedPath string
}

func (s *aggregateConsumeSinkScanV1) admits(stmt frontend.Stmt) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return s.admitsLet(value)
	case *frontend.ExprStmt:
		return s.admitsExpr(value.Expr)
	case *frontend.PrintStmt:
		return s.admitsExpr(value.Value)
	case *frontend.ReturnStmt:
		return s.admitsExpr(stmt.(*frontend.ReturnStmt).Value)
	default:
		return false
	}
}

// admitsLet judges an ordinary local. A local whose type carries an owned
// allocation slice is refused whatever its value: either it aliases the field
// this frame must release, or it is an allocation of the frame's own, and this
// proof speaks for neither.
//
// A local with no written type is judged by its value alone, and that is not a
// weaker rule: admitsExpr refuses the owned field standing whole, refuses a
// bare mention of the consumed parameter, and refuses any call that returns
// something carrying an allocation -- which it reads from the builtin table
// and the callee's signature, not from an inferred type. `lib.core.surface
// .present` opens with `let _0 = frame.surface.handle`, and this proof is run
// once before inference has filled that local's type in, so refusing on the
// unresolved type would have left the corpus site quarantined by an accident
// of ordering.
func (s *aggregateConsumeSinkScanV1) admitsLet(
	stmt *frontend.LetStmt,
) bool {
	typeName, err := resolveTypeName(&stmt.Type, s.module, s.imports)
	if err != nil {
		typeName = ""
	}
	if typeName != "" &&
		(ownedAllocationSliceType(typeName) ||
			typeContainsOwnedAllocationSlice(typeName, s.types, nil)) {
		return false
	}
	return s.admitsExpr(stmt.Value)
}

// admitsExpr judges every expression position but a call argument, where the
// owned field is additionally allowed to stand whole.
func (s *aggregateConsumeSinkScanV1) admitsExpr(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return true
	case *frontend.IdentExpr:
		return value.Name != s.consumed
	case *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
		return true
	case *frontend.BinaryExpr:
		return s.admitsExpr(value.Left) && s.admitsExpr(value.Right)
	case *frontend.UnaryExpr:
		return s.admitsExpr(value.X)
	case *frontend.IndexExpr:
		if s.isFieldRead(value.Base) {
			return s.admitsExpr(value.Index)
		}
		return s.admitsExpr(value.Base) && s.admitsExpr(value.Index)
	case *frontend.FieldAccessExpr:
		if s.isFieldRead(value) {
			return s.fieldPath(value) != s.ownedPath
		}
		return s.admitsExpr(value.Base)
	case *frontend.CallExpr:
		return s.admitsCall(value)
	default:
		return false
	}
}

// admitsCall judges a call the frame makes, and is the one place the owned
// field may be written whole.
//
// The hand-off moves nothing: the cleanup plan retires an argument only when
// the callee's parameter says `consume`, so a field passed anywhere else is
// still this frame's and the release the exits emit is still the right one. A
// callee that does consume it is refused, because then there would be two.
//
// A call through a function value carries no target on the PLIR operation, so
// there is no parameter list to read the ownership from, and a callee this
// frame cannot name is refused rather than assumed harmless.
func (s *aggregateConsumeSinkScanV1) admitsCall(
	call *frontend.CallExpr,
) bool {
	if call == nil || call.Name == "" {
		return false
	}
	if s.callProducesAClaim(call) {
		return false
	}
	lowered, known := s.calleeRewritesItsArguments(call)
	if !known {
		return false
	}
	for index, arg := range call.Args {
		if s.isFieldRead(arg) && s.fieldPath(arg) == s.ownedPath {
			if lowered || !s.calleeKeepsArgument(call, index) {
				return false
			}
			continue
		}
		if !s.admitsExpr(arg) {
			return false
		}
	}
	return true
}

// callProducesAClaim refuses a callee whose result carries an allocation. The
// frame would then hold a second release, and this proof accounts for one.
func (s *aggregateConsumeSinkScanV1) callProducesAClaim(
	call *frontend.CallExpr,
) bool {
	if _, isBuiltin :=
		canonicalOwnedAllocationSliceBuiltinReturnType(call.Name); isBuiltin {
		return true
	}
	if call.ResolvedType != "" &&
		(ownedAllocationSliceType(call.ResolvedType) ||
			typeContainsOwnedAllocationSlice(call.ResolvedType, s.types, nil)) {
		return true
	}
	name, err := resolveCheckedCallName(
		call.Name, s.funcs, s.module, s.imports, call.At,
	)
	sig, found := s.funcs[name]
	if err != nil || !found {
		return false
	}
	return ownedAllocationSliceType(sig.ReturnType) ||
		typeContainsOwnedAllocationSlice(sig.ReturnType, s.types, nil)
}

// calleeRewritesItsArguments reports whether PLIR may turn this call into an
// operation of its own rather than into a `call`, and whether the question
// could be answered at all.
//
// It is the cleanup-only proof's rule read from here, and deliberately so: the
// other half of both carve-outs is one PLIR predicate, which admits an owner
// argument on an `OpCall` and on nothing else. Answering differently in the
// two places would put a function past the checker that the verifier then
// refuses.
func (s *aggregateConsumeSinkScanV1) calleeRewritesItsArguments(
	call *frontend.CallExpr,
) (bool, bool) {
	resolved, err := resolveCallName(call.Name, s.module, s.imports, call.At)
	if err != nil {
		return false, false
	}
	if !strings.HasPrefix(resolved, "core.") {
		return false, true
	}
	return !coreBuiltinStaysACallV1(resolved), true
}

// calleeKeepsArgument reports whether the callee's parameter at this position
// leaves the argument where it is. `consume` is the one ownership the cleanup
// plan reads as a transfer; every other one hands nothing over.
//
// A `core.` builtin is admitted without a lookup: the builtin table carries no
// `consume` parameter of an owned allocation slice, and the checker refuses a
// `drop` of one inside a builtin's frame because there is no frame to put it
// in. What matters for a builtin is only whether PLIR keeps it a call, which
// calleeRewritesItsArguments has already asked.
func (s *aggregateConsumeSinkScanV1) calleeKeepsArgument(
	call *frontend.CallExpr,
	index int,
) bool {
	if resolved, err := resolveCallName(
		call.Name, s.module, s.imports, call.At,
	); err == nil && strings.HasPrefix(resolved, "core.") {
		return true
	}
	name, err := resolveCheckedCallName(
		call.Name, s.funcs, s.module, s.imports, call.At,
	)
	if err != nil {
		return false
	}
	sig, found := s.funcs[name]
	if !found {
		return false
	}
	return semanticNormalizeOwnership(
		semanticStringAt(sig.ParamOwnership, index),
	) != "consume"
}

// isFieldRead reports whether an expression is a field path rooted at the
// consumed parameter -- `frame.pixels`, `frame.surface.handle`. Anything else
// rooted there is a bare mention, and bare mentions are refused.
func (s *aggregateConsumeSinkScanV1) isFieldRead(expr frontend.Expr) bool {
	access, isAccess := expr.(*frontend.FieldAccessExpr)
	if !isAccess {
		return false
	}
	for {
		switch base := access.Base.(type) {
		case *frontend.IdentExpr:
			return base.Name == s.consumed
		case *frontend.FieldAccessExpr:
			access = base
		default:
			return false
		}
	}
}

// fieldPath spells a field read the way the cleanup plan spells an owner path,
// so the owned field can be recognised by comparison.
func (s *aggregateConsumeSinkScanV1) fieldPath(expr frontend.Expr) string {
	access, isAccess := expr.(*frontend.FieldAccessExpr)
	if !isAccess {
		return ""
	}
	prefix := s.fieldPath(access.Base)
	if prefix == "" {
		ident, named := access.Base.(*frontend.IdentExpr)
		if !named {
			return ""
		}
		prefix = ident.Name
	}
	return prefix + "." + access.Field
}

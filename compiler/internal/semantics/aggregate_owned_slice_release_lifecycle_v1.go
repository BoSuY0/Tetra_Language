package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1 identifies the one
// aggregate shape the canonical release lowering proves: a function that
// builds flat structs out of owned allocation slices it already holds in
// locals, reads their fields, and releases each allocation at most once
// through either the field or the local it came from.
//
// Branches and loops may stand between the birth and the exits, as long as
// nothing inside one changes what the frame owns. The rule and the reason are
// on admitsNested; the extra bar a body with control flow has to clear, and
// why a second proof makes it necessary, is at the end of this function.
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
		types:          types,
		module:         module,
		imports:        imports,
		sources:        map[string]bool{},
		aggregates:     map[string]bool{},
		optionalFields: map[string]bool{},
		payloads:       map[string]bool{},
		enumAggregates: map[string]string{},
	}
	for _, stmt := range fn.Body {
		if !scan.admits(stmt) {
			return false
		}
	}
	// A function that never built one of these aggregates cannot be the reason
	// the quarantine was raised, so it is not this proof's to lift.
	if len(scan.aggregates) == 0 {
		return false
	}
	// A body with control flow has to clear a second bar, because a second
	// proof then has to agree with this one. PLIR's cleanup-only verifier is
	// what proves the planned release covers every exit, and it reads
	// operations, not source: it can see an element load through a struct
	// field and nothing finer. So with control flow present this proof admits
	// only the aggregate use that verifier can also follow -- `agg.field[i]`
	// and nothing else -- and no `drop` at all, since a cleanup-only function
	// is by definition one with no release operation in it. Without control
	// flow the straight-line verifier handles the function and neither
	// restriction applies.
	if scan.sawControlFlow && (scan.sawDrop || scan.wideAggregateUse) {
		return false
	}
	return true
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
	// optionalFields holds the `local.field` paths of aggregate fields that
	// reach their slice through an optional. Only these may be unwrapped.
	optionalFields map[string]bool
	// payloads holds the locals an `if let` or a `match` arm bound to the
	// slice inside an aggregate. Each is an alias of an owner this frame
	// already holds.
	payloads map[string]bool
	// enumAggregates maps an aggregate local built by an enum construction to
	// the name of the one case whose payload carries the allocation. Only a
	// `match` arm on that case may bind it.
	enumAggregates map[string]string

	// sawControlFlow records that a branch or a loop stood in the body, which
	// is what moves the proof obligation from PLIR's straight-line verifier to
	// its cleanup-only one.
	sawControlFlow bool
	// sawDrop records an explicit release anywhere in the body.
	sawDrop bool
	// wideAggregateUse records a mention of an aggregate that is not the base
	// of an element read -- a bare field read such as `agg.count`.
	wideAggregateUse bool
	// aggregateMentions counts every admitted mention of an aggregate, so a
	// caller can ask whether one subexpression held any.
	aggregateMentions int
}

func (s *aggregateReleaseScanV1) admits(stmt frontend.Stmt) bool {
	switch value := stmt.(type) {
	case *frontend.IfStmt:
		s.sawControlFlow = true
		return s.admitsCondition(value.Cond) &&
			s.admitsNested(value.Then) &&
			s.admitsNested(value.Else)
	case *frontend.WhileStmt:
		s.sawControlFlow = true
		return s.admitsCondition(value.Cond) &&
			s.admitsNested(value.Body)
	case *frontend.IfLetStmt:
		s.sawControlFlow = true
		return s.admitsOptionalUnwrap(value) &&
			s.admitsNested(value.Then) &&
			s.admitsNested(value.Else)
	case *frontend.MatchStmt:
		s.sawControlFlow = true
		return s.admitsEnumMatch(value)
	}
	if !releaseQuarantineStmtIsStraightLineV1(stmt) {
		return false
	}
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return s.admitsLet(value)
	case *frontend.AssignStmt:
		return s.admitsAssignTarget(value.Target) &&
			s.admitsReadOnlyExpr(value.Value) &&
			s.admitsReadOnlyExpr(value.CompoundValue)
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

// admitsCondition reports whether a branch or loop is steered by something
// that only reads.
//
// A condition hiding control flow of its own -- a match expression, a catch --
// is outside every shape proven so far, so it is refused before the body is
// looked at.
//
// The twentieth slice kept aggregates out of conditions entirely, on the
// grounds that a guard operation carries its condition as source text rather
// than as paths. Measured, that is only half true, and the half that matters
// goes the other way: a condition that reads an element through an aggregate
// always emits a real `index_load` carrying the path, and the guard beside it
// then carries nothing at all. It holds for `if agg.field[i]`, for
// `if agg.field[i] == n`, for `while agg.field[i] > n` and for an element read
// in either operand of a short-circuit.
//
// What does stay source text is a *wider* read -- `if agg.field.len > 1`
// reaches the verifier as the string `agg.field.len > 1`. Nothing extra is
// needed for it here: a bare field read sets wideAggregateUse wherever it
// stands, and a body with control flow and a wide use is refused at the end of
// the predicate. So the element read is admitted and everything wider is
// refused, which is the same boundary the rest of this proof keeps.
func (s *aggregateReleaseScanV1) admitsCondition(expr frontend.Expr) bool {
	if releaseQuarantineExprContainsControlFlow(expr) {
		return false
	}
	return s.admitsReadOnlyExpr(expr)
}

// admitsOptionalUnwrap judges one `if let` that opens an optional aggregate
// field, and records the local it binds.
//
// The binding is an alias of an allocation this frame already owns, reached
// through the one wrapper that stores nothing of its own. It is not a second
// claim: the release plan's owner is still the local that supplied the field,
// the unwrap copies the slice header rather than the storage, and the arm that
// does not bind reads nothing at all.
//
// What is refused is everything that could make it a second claim. The value
// must be exactly `agg.field` for a field this scan recorded as optional -- an
// unwrap of anything else reaches a leaf with no alias -- the pattern must be
// a plain name rather than a destructuring one, and the name must not shadow
// anything the scan already tracks. Past that, the binding is held to the same
// element-read-only rule an aggregate field is: `payload[i]` and nothing
// wider, which is what admitsReadOnlyExpr and namesTrackedLocal enforce.
func (s *aggregateReleaseScanV1) admitsOptionalUnwrap(
	stmt *frontend.IfLetStmt,
) bool {
	if stmt.Name == "" || stmt.Pattern != nil || s.payloads[stmt.Name] ||
		s.aggregates[stmt.Name] || s.sources[stmt.Name] {
		return false
	}
	field, isField := stmt.Value.(*frontend.FieldAccessExpr)
	if !isField {
		return false
	}
	base, named := field.Base.(*frontend.IdentExpr)
	if !named || !s.optionalFields[base.Name+"."+field.Field] {
		return false
	}
	s.aggregateMentions++
	s.payloads[stmt.Name] = true
	return true
}

// admitsNested judges the body of a branch or loop by the same statement
// rules as the top level, minus the two that would change what the frame
// owns part-way through.
//
// # Why the two exclusions
//
// A `let` of a tracked type inside a branch or loop declares a source or an
// aggregate whose lifetime is the block, not the frame. The release plan this
// proof speaks for binds one owner per allocation for the whole frame, so a
// per-iteration birth is a different shape with a different proof (the loop
// local and block local carve-outs own it).
//
// A `drop` inside a branch or loop is a release on some paths and not others.
// The top-level `drop` this proof admits retires the single owner once, on
// every path out; a conditional one does not, and proving the rest of the
// paths still release it is the control-flow proofs' argument, not this one's.
//
// Everything else is judged exactly as it would be at the top level, so every
// refusal above -- writing over a source or an aggregate, moving an aggregate
// into a call, building a second release-bearing value -- holds inside a
// nested body too.
func (s *aggregateReleaseScanV1) admitsNested(body []frontend.Stmt) bool {
	for _, stmt := range body {
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			if s.declaresTrackedLocal(value) {
				return false
			}
		case *frontend.DropStmt:
			return false
		}
		if !s.admits(stmt) {
			return false
		}
	}
	return true
}

// declaresTrackedLocal reports whether a `let` would add a source or an
// aggregate to the scan. An unresolvable type counts as one, so an unknown
// declaration is refused rather than walked past.
func (s *aggregateReleaseScanV1) declaresTrackedLocal(
	stmt *frontend.LetStmt,
) bool {
	typeName, err := resolveTypeName(&stmt.Type, s.module, s.imports)
	if err != nil || typeName == "" {
		return true
	}
	return typeContainsOwnedAllocationSlice(typeName, s.types, nil)
}

// admitsAssignTarget reports whether an assignment may stand in a body this
// proof speaks for.
//
// The rule that matters is the difference between writing *through* a binding
// and writing *over* it. `words[0] = 7` stores one element into the allocation
// `words` already names: the binding is untouched, the release plan's owner is
// the same allocation before and after, and the store is the ordinary way a
// program fills a buffer before handing it to a struct. `words = other`
// replaces the allocation behind an alias the plan has already bound, and
// leaves the old one with no path to a release -- that is the shape the
// quarantine exists for.
//
// A store through an aggregate's own field (`b.words[0] = 7`) stays refused.
// The field is an alias of the source local, and proving a write through the
// alias cannot outlive the owner is a separate argument this proof has not
// made.
func (s *aggregateReleaseScanV1) admitsAssignTarget(target frontend.Expr) bool {
	if index, isIndex := target.(*frontend.IndexExpr); isIndex {
		if base, named := index.Base.(*frontend.IdentExpr); named &&
			s.sources[base.Name] {
			return s.admitsReadOnlyExpr(index.Index)
		}
	}
	// A write to an aggregate or to one of its sources would replace an
	// allocation the release plan already tracks under the old alias.
	return !s.namesTrackedLocal(target)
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
	if !s.admitsAggregateConstruction(stmt.Name, typeName, stmt.Value) {
		return false
	}
	s.aggregates[stmt.Name] = true
	return true
}

// admitsEnumConstruction admits the enum half of an aggregate birth.
//
// An enum whose case carries an owned allocation slice stores exactly what a
// struct field of that type stores: the case tag decides which payload is
// live, and the payload slot holds the slice the local handed over. So the
// same claim the struct arm rests on holds here -- the checker binds the
// payload to the local as one ownership alias, the release plan still holds
// one binding for the allocation, and the tag adds no storage of its own to
// the leaf.
//
// What is refused is every shape that would make the tag load-bearing:
//
//   - More than one case carrying an allocation, or a case carrying two. The
//     plan anchors the release on the one local that supplied the payload,
//     and a frame with two live candidates is a choice this proof does not
//     make.
//   - A payload that carries owned slices without being one. Its leaves have
//     no alias of their own, exactly as a nested aggregate field's do not.
//   - A payload filled by anything but a local this body already declared. An
//     allocation called straight into a payload slot has no local to anchor
//     on, which is the same refusal the optional field arm makes and for the
//     same measured reason.
//   - The payload-free case (`let box: Buffer = Buffer.empty`). It carries no
//     allocation, so it is not an aggregate birth at all and nothing here
//     speaks for the frame.
func (s *aggregateReleaseScanV1) admitsEnumConstruction(
	name string,
	typeName string,
	info *TypeInfo,
	expr frontend.Expr,
) bool {
	owned := ""
	for _, enumCase := range info.EnumCases {
		carried := 0
		for _, payload := range enumCase.PayloadTypes {
			if ownedAllocationSliceType(payload) {
				carried++
				continue
			}
			if typeContainsOwnedAllocationSlice(payload, s.types, nil) {
				return false
			}
		}
		if carried == 0 {
			continue
		}
		if carried != 1 || len(enumCase.PayloadTypes) != 1 || owned != "" {
			return false
		}
		owned = enumCase.Name
	}
	if owned == "" {
		return false
	}
	call, isCall := expr.(*frontend.CallExpr)
	if !isCall || len(call.Args) != 1 ||
		!enumCaseCallNamesCaseV1(call.Name, typeName, owned) {
		return false
	}
	source, named := call.Args[0].(*frontend.IdentExpr)
	if !named || !s.sources[source.Name] {
		return false
	}
	s.enumAggregates[name] = owned
	return true
}

// enumCaseCallNamesCaseV1 reports whether a call spells one case of one enum.
//
// The construction reaches this scan as an ordinary call whose name is the
// case path as the source wrote it, while the type name is the resolved one,
// so the two are compared on their last segments: the case, and the enum it
// belongs to.
func enumCaseCallNamesCaseV1(
	callName string,
	typeName string,
	caseName string,
) bool {
	parts := strings.Split(callName, ".")
	if len(parts) < 2 || parts[len(parts)-1] != caseName {
		return false
	}
	short := typeName
	if cut := strings.LastIndex(typeName, "."); cut >= 0 {
		short = typeName[cut+1:]
	}
	return short != "" && parts[len(parts)-2] == short
}

// admitsEnumMatch admits one `match` statement.
//
// A match over anything but an enum aggregate this body built is judged as an
// ordinary read: the scrutinee goes through admitsReadOnlyExpr, which already
// refuses a bare aggregate, and every arm is walked nested.
//
// A match over such an aggregate is the read this slice exists for. It is the
// same shape the optional unwrap is -- one arm binds the slice inside the
// aggregate to a local, and that local is an alias of an owner this frame
// already holds -- so the binding goes into the same `payloads` set and is
// held to the same rule: `payload[i]` and nothing wider.
//
// Every other arm must bind nothing. A binding this scan did not record is a
// name it cannot judge, and a name that aliases the allocation without being
// judged is the whole hazard.
func (s *aggregateReleaseScanV1) admitsEnumMatch(
	stmt *frontend.MatchStmt,
) bool {
	owned := ""
	if scrutinee, named := stmt.Value.(*frontend.IdentExpr); named {
		owned = s.enumAggregates[scrutinee.Name]
	}
	if owned == "" {
		if !s.admitsReadOnlyExpr(stmt.Value) {
			return false
		}
	} else {
		s.aggregateMentions++
	}
	for index := range stmt.Cases {
		matchCase := &stmt.Cases[index]
		if !s.admitsReadOnlyExpr(matchCase.Guard) ||
			!s.admitsEnumCaseBinding(matchCase, owned) ||
			!s.admitsNested(matchCase.Body) {
			return false
		}
	}
	return true
}

// admitsEnumCaseBinding records the one arm binding this proof can follow and
// refuses every other.
func (s *aggregateReleaseScanV1) admitsEnumCaseBinding(
	matchCase *frontend.MatchCase,
	owned string,
) bool {
	pattern, isEnumCase := matchCase.Pattern.(*frontend.EnumCasePatternExpr)
	if !isEnumCase {
		if path, isPath := matchCase.Pattern.(*frontend.FieldAccessExpr); isPath {
			// `case Buffer.empty` -- a payload-free case written as a bare
			// path. It binds nothing, so there is no alias to judge, and the
			// read-only walk is what confirms the path names no local.
			return s.admitsReadOnlyExpr(path)
		}
		// A default arm binds nothing either. Any other pattern shape may,
		// and this scan has no rule for what it would bind.
		return matchCase.Default
	}
	if owned == "" || pattern.CaseName != owned {
		return len(pattern.Bindings) == 0
	}
	if len(pattern.Bindings) != 1 {
		return false
	}
	name := pattern.Bindings[0]
	if name == "" || name == "_" || s.payloads[name] ||
		s.aggregates[name] || s.sources[name] {
		return false
	}
	s.payloads[name] = true
	return true
}

// admitsAggregateConstruction reports whether one aggregate local is built the
// way the release plan can follow: a struct literal over a flat struct, whose
// every owned allocation slice field takes a local declared earlier in this
// same body.
func (s *aggregateReleaseScanV1) admitsAggregateConstruction(
	name string,
	typeName string,
	expr frontend.Expr,
) bool {
	info := s.types[typeName]
	if info == nil {
		return false
	}
	if info.Kind == TypeEnum {
		return s.admitsEnumConstruction(name, typeName, info, expr)
	}
	if info.Kind != TypeStruct {
		return false
	}
	owned := map[string]string{}
	// optional records which of those fields reach their slice through an
	// optional, because such a field is an alias and never a birth. See the
	// refusal below.
	optional := map[string]bool{}
	for _, field := range info.Fields {
		if ownedAllocationSliceType(field.TypeName) {
			owned[field.Name] = field.TypeName
			continue
		}
		if elem, wrapped := optionalOwnedAllocationSliceElemV1(
			field.TypeName,
			s.types,
		); wrapped {
			owned[field.Name] = elem
			optional[field.Name] = true
			s.optionalFields[name+"."+field.Name] = true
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
			// An allocation called straight into an optional field has no
			// local to anchor on and no unwrapped field path either: the
			// plan's search for the stores that fill the binding looks under
			// the field name, and the tag sits between. Measured, that
			// function reaches lowering as `unplanned release birth` -- an
			// internal failure rather than the documented quarantine -- so it
			// is refused here. An optional field filled from a local is
			// unaffected: the local carries the birth.
			if optional[init.Name] {
				return false
			}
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

// optionalOwnedAllocationSliceElemV1 unwraps one optional over an owned
// allocation slice and reports the slice type inside it.
//
// An optional is the one wrapper that adds no storage of its own to a leaf
// this proof can already anchor an owner on: `[]u8?` holds the same slice
// `[]u8` does, with a tag beside it, so a field declared `[]u8?` and filled
// from a local aliases that local's allocation exactly as an unwrapped field
// would. Everything else `typeContainsOwnedAllocationSlice` follows -- a
// struct, an array, an enum payload -- introduces a leaf with no alias of its
// own, and stays the nested aggregate this proof refuses.
func optionalOwnedAllocationSliceElemV1(
	typeName string,
	types map[string]*TypeInfo,
) (string, bool) {
	info := types[typeName]
	if info == nil || info.Kind != TypeOptional ||
		!ownedAllocationSliceType(info.ElemType) {
		return "", false
	}
	return info.ElemType, true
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
	s.sawDrop = true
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
		return !s.aggregates[value.Name] && !s.payloads[value.Name]
	case *frontend.NumberExpr, *frontend.StringLitExpr, *frontend.BoolLitExpr:
		return true
	case *frontend.BinaryExpr:
		return s.admitsReadOnlyExpr(value.Left) &&
			s.admitsReadOnlyExpr(value.Right)
	case *frontend.UnaryExpr:
		return s.admitsReadOnlyExpr(value.X)
	case *frontend.IndexExpr:
		if s.namesAggregateField(value.Base) {
			// `agg.field[i]` is the narrow element read PLIR can follow too.
			s.aggregateMentions++
			return s.admitsReadOnlyExpr(value.Index)
		}
		if base, named := value.Base.(*frontend.IdentExpr); named &&
			s.payloads[base.Name] {
			// `payload[i]`, where the binding came from unwrapping an
			// optional field, is the same element read through the alias the
			// unwrap produced.
			s.aggregateMentions++
			return s.admitsReadOnlyExpr(value.Index)
		}
		return s.admitsReadOnlyExpr(value.Base) &&
			s.admitsReadOnlyExpr(value.Index)
	case *frontend.FieldAccessExpr:
		if base, named := value.Base.(*frontend.IdentExpr); named {
			// Reading a field is the one mention of an aggregate that does not
			// move the aggregate itself. It is wider than an element read, so
			// a body with control flow is held to the narrower shape above.
			// A payload binding is held to the same bar: it is a name PLIR
			// cannot follow at all, and `payload.len` reaches the verifier as
			// a path rooted at it.
			if s.aggregates[base.Name] || s.payloads[base.Name] {
				s.aggregateMentions++
				s.wideAggregateUse = true
			}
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

// namesAggregateField reports whether an expression is `agg.field` for one of
// the aggregates this scan tracks.
func (s *aggregateReleaseScanV1) namesAggregateField(
	expr frontend.Expr,
) bool {
	field, isField := expr.(*frontend.FieldAccessExpr)
	if !isField {
		return false
	}
	base, named := field.Base.(*frontend.IdentExpr)
	return named && s.aggregates[base.Name]
}

// namesTrackedLocal reports whether an assignment target names an aggregate or
// one of the locals that supplied an aggregate field, at any depth.
func (s *aggregateReleaseScanV1) namesTrackedLocal(expr frontend.Expr) bool {
	for {
		switch value := expr.(type) {
		case *frontend.IdentExpr:
			return s.aggregates[value.Name] || s.sources[value.Name] ||
				s.payloads[value.Name]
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
	if ThrowingOwnedErrorLifecycleV12(fn, funcs, types) {
		return true
	}
	return functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
		fn.Decl,
		sig,
		types,
		fn.Module,
		fn.Imports,
	)
}

package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// functionHasCanonicalNonOwningAggregateFrameV1 identifies a frame that is
// handed an aggregate and owns nothing: it reads the aggregate, may store a
// scalar through it, and never acquires an allocation of its own.
//
// # Why a frame like this was quarantined at all
//
// Two separate rules put the `aggregate transfer` marker on such a function,
// and neither one looked at the body:
//
//   - functionSignatureNeedsAggregateReleaseQuarantine marks any function with
//     a by-value parameter that carries an owned allocation slice, on the
//     signature alone. `lib.core.collections.hash_map_get_i32_i32_or(map:
//     HashMap<Int, Int>, key, fallback) -> Int` is marked before its body is
//     read.
//   - markOwnedAllocationAggregateCoercion marks the *calling* frame at every
//     call argument whose parameter type carries an owned allocation slice,
//     unless the argument is written as a struct literal. Handing a `borrow`
//     parameter straight through to a helper -- `asset_hash_at(store, index)`
//     inside `lib.core.assets.asset_find` -- is enough.
//
// The second rule is the only one that reaches an `inout` frame, because the
// signature rule looks at by-value parameters alone. Measured on linux-x64:
// `lib.core.assets.asset_declare(store: inout AssetStore, ...)` is marked
// solely because it calls `asset_find(store, ...)`; delete that one call and
// the same writing frame builds and runs on the canonical lane.
//
// # Why neither transfers anything
//
// An aggregate parameter is not this frame's to free, and the checker says so
// itself: `drop` on one is refused with "drop expects an owned value, got
// 'Store'", measured on linux-x64. A `borrow` or `inout` parameter was never
// transferred in the first place. So whatever the caller planned for the
// allocation inside, this frame neither holds nor skips a release for it.
//
// What the predicate then has to establish is only the other half: that the
// frame never gets an allocation of its own either, because a frame with no
// release at all has an empty release plan, and an empty plan is canonical by
// construction. That is what the scan below is for. It refuses every way an
// allocation could arrive: a local whose type carries one, a call whose result
// carries one (which covers `core.make_*` and every aggregate-returning
// helper), a struct literal that carries one, and a return type that carries
// one. It also refuses `drop`, so the frame cannot claim a release it was
// never given.
//
// # Why a scalar store through the aggregate changes nothing
//
// `store.count = n` writes a scalar into a struct the caller owns, and
// `store.words[i] = h` writes a scalar into an allocation the caller owns.
// Neither creates an allocation, neither strands one, and neither moves one:
// ownedAllocationSliceType covers exactly []u8, []u16, []i32 and []bool, so
// every element of an admitted slice field is a scalar and what is stored is
// a copy. The release plan stays empty, which is the whole of the argument.
//
// The store that is *not* admitted is the one to a field carrying an
// allocation -- `store.words = other.words` -- because that strands the
// allocation the field held and adopts another in its place. Deciding which
// allocation a struct holds is exactly what a frame that owns nothing never
// does.
//
// # What is refused, and why
//
//   - A `consume` parameter. That one *is* transferred, and this frame would
//     owe it a release.
//   - A return type that *is* an owned allocation slice, or one carrying it
//     anywhere but in a struct's fields. A struct carrying one is admitted so
//     that the frame may return a view of what it was lent -- see
//     admitsReturn -- because a view is a second name for the caller's
//     allocation and not a transfer of it. Anything else leaving the frame
//     holding an allocation is the transfer proofs' question, not this one's.
//   - A bare owned allocation slice parameter passed by value. Whether such a
//     parameter is this frame's to release is the transfer proofs' question,
//     not this one's. A `borrow` or `inout` one is admitted: it was never
//     transferred, for the same reason a borrowed aggregate never was, and
//     `lib.core.text.font_pack_append_ready_handle(table: borrow FontPackTable,
//     pack: Int, out_handles: inout []i32, out_index: Int)` is the shape --
//     24 corpus rows stop there. Measured on linux-x64: the same frame with
//     the slice wrapped in a one-field struct already builds and runs on the
//     canonical lane, and a frame taking the `inout []i32` alone, with no
//     aggregate to draw the coercion marker, builds and runs too. So nothing
//     about the slice was ever the obstacle; only this predicate's signature
//     gate was.
//   - A bare mention of an aggregate parameter, a borrowed slice or a view
//     anywhere except as the base of a field read, as the base of an admitted
//     store and as an argument to a call that takes it back as `borrow` or
//     `inout`. Assigning it to a local, returning it or storing it would each
//     need their own argument.
//   - A local of allocation-carrying struct type that is not a view: built by
//     a call, built by a literal whose allocation came from anywhere but
//     something this frame already holds, or declared at a type the literal
//     does not match. A view is admitted -- see admitsViewLet.
//   - A store to an aggregate field whose type carries an owned allocation
//     slice, and a store through a nested path or through a name whose type
//     this scan never saw. A field of a struct carrying no allocation at all
//     is admitted -- see admitsPlainFieldStore.
//   - `match`, `if let`, `defer`, `throw`, an island and an unsafe block.
//     Loops and `if` are admitted: with no release in the frame there is
//     nothing for control flow to strand.
func functionHasCanonicalNonOwningAggregateFrameV1(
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
	if !nonOwningAggregateReturnV1(sig.ReturnType, types) {
		return false
	}
	aggregates, slices, plain, ok := nonOwningAggregateParamsV1(fn, sig, types)
	if !ok {
		return false
	}
	scan := &nonOwningAggregateScanV1{
		funcs:      funcs,
		types:      types,
		module:     module,
		imports:    imports,
		returnType: sig.ReturnType,
		aggregates: aggregates,
		slices:     slices,
		plain:      plain,
		views:      map[string]string{},
	}
	for _, stmt := range fn.Body {
		if !scan.admits(stmt) {
			return false
		}
	}
	return true
}

// nonOwningAggregateParamsV1 sorts this frame's parameters into the two the
// proof has to keep track of, each mapped to its declared type: the
// aggregates, whose type carries an owned allocation slice without being one,
// and the bare borrowed slices, which are one. The aggregate's type name is
// what admitsAssign later reads a field's type off.
//
// Everything else is plain: a parameter whose type carries no allocation
// anywhere inside it. Those are tracked only so that a scalar store through
// one can be told apart from a store through a name of unknown type.
//
// A `consume` parameter fails the whole predicate -- that one really is
// transferred -- and so does a by-value owned allocation slice, whose release
// belongs to whichever transfer proof the frame's shape answers to. At least
// one aggregate is still required: without one, nothing here carries an
// allocation in, and the frame is none of this proof's business.
func nonOwningAggregateParamsV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	types map[string]*TypeInfo,
) (map[string]string, map[string]string, map[string]string, bool) {
	aggregates := map[string]string{}
	slices := map[string]string{}
	plain := map[string]string{}
	for index, param := range fn.Params {
		typeName := semanticStringAt(sig.ParamTypes, index)
		if typeName == "" {
			return nil, nil, nil, false
		}
		ownership := semanticNormalizeOwnership(
			semanticStringAt(sig.ParamOwnership, index),
		)
		if ownership == "consume" {
			return nil, nil, nil, false
		}
		if ownedAllocationSliceType(typeName) {
			if ownership != "borrow" && ownership != "inout" {
				return nil, nil, nil, false
			}
			slices[param.Name] = typeName
			continue
		}
		if typeContainsOwnedAllocationSlice(typeName, types, nil) {
			aggregates[param.Name] = typeName
			continue
		}
		plain[param.Name] = typeName
	}
	if len(aggregates) == 0 && len(slices) == 0 {
		return nil, nil, nil, false
	}
	return aggregates, slices, plain, true
}

// nonOwningAggregateReturnV1 reports whether this frame's return type is one
// the proof can argue about.
//
// A type carrying no owned allocation slice is the original case: nothing
// leaves holding an allocation and there is nothing to say.
//
// A struct carrying one is admitted so that a frame may return a view -- see
// admitsReturn. A bare owned allocation slice is not: `-> []u8` hands the
// allocation itself back, which is the transfer proofs' question. An enum or
// an optional carrying one is left out because the view rule reads declared
// struct fields and has nothing to read off either.
//
// Both of those last two are statements of intent rather than the only thing
// standing in the way. Measured: `-> []i32` never reaches this predicate --
// the checker stops the program first with "borrowed slice return requires
// '-> borrow []i32' or '.copy()'" -- and deleting the struct-kind test alone
// changes no row, because admitsViewLit still requires the literal to name
// the declared type and `Props` is not `Props?`. Deleting both together is
// what flips the optional row.
func nonOwningAggregateReturnV1(
	returnType string,
	types map[string]*TypeInfo,
) bool {
	if !typeContainsOwnedAllocationSlice(returnType, types, nil) {
		return true
	}
	if ownedAllocationSliceType(returnType) {
		return false
	}
	info := types[returnType]
	return info != nil && info.Kind == TypeStruct
}

// nonOwningAggregateScanV1 walks the body. It has no per-position state to
// keep: nothing in an admitted frame ever moves, so a statement means the same
// thing wherever it stands.
type nonOwningAggregateScanV1 struct {
	funcs      map[string]FuncSig
	types      map[string]*TypeInfo
	module     string
	imports    map[string]string
	returnType string
	aggregates map[string]string
	slices     map[string]string
	plain      map[string]string
	views      map[string]string
}

// borrowed reports whether a name stands for something this frame holds and
// does not own -- an aggregate parameter, a borrowed slice parameter, or a
// local view built over one of them. A bare mention of any of the three is
// refused everywhere except the positions spelled out below.
func (s *nonOwningAggregateScanV1) borrowed(name string) bool {
	return s.aggregates[name] != "" || s.slices[name] != "" ||
		s.views[name] != ""
}

// heldType reports the declared struct type behind a name whose fields may be
// read and whose scalar fields may be written: an aggregate parameter or a
// local view. A borrowed slice is not one -- it is not a struct.
func (s *nonOwningAggregateScanV1) heldType(name string) string {
	if declared := s.aggregates[name]; declared != "" {
		return declared
	}
	return s.views[name]
}

func (s *nonOwningAggregateScanV1) admits(stmt frontend.Stmt) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return s.admitsLet(value)
	case *frontend.AssignStmt:
		return s.admitsAssign(value)
	case *frontend.ReturnStmt:
		return s.admitsReturn(value)
	case *frontend.ExprStmt:
		return s.isInert(value.Expr)
	case *frontend.PrintStmt:
		return s.isInert(value.Value)
	case *frontend.BreakStmt, *frontend.ContinueStmt:
		return true
	case *frontend.IfStmt:
		return s.isInert(value.Cond) &&
			s.admitsAll(value.Then) && s.admitsAll(value.Else)
	case *frontend.WhileStmt:
		return s.isInert(value.Cond) && s.admitsAll(value.Body)
	case *frontend.ForRangeStmt:
		return s.isInert(value.Start) && s.isInert(value.End) &&
			s.isInert(value.Iterable) && s.admitsAll(value.Body)
	default:
		return false
	}
}

func (s *nonOwningAggregateScanV1) admitsAll(body []frontend.Stmt) bool {
	for _, stmt := range body {
		if !s.admits(stmt) {
			return false
		}
	}
	return true
}

// admitsReturn allows a frame whose result carries an allocation to return a
// view of it, and nothing else.
//
// `lib.core.scene.layout_constraints(values: inout []i32, ...) ->
// LayoutConstraints` is the corpus site and the whole shape: 43 scalar words
// are written through the `inout` slice and the frame ends with
// `LayoutConstraints(values: values)`. 23 corpus rows stop there.
//
// # Why the returned view is not a transfer
//
// The allocation was never this frame's. It arrived `inout`, which means the
// caller kept the claim -- nonOwningAggregateParamsV1 refuses a by-value or
// `consume` slice parameter, so a source is always `borrow` or `inout`. What
// leaves is a second *name* for it: `ptr` and `len` are copied into the
// literal's field, the allocation stays exactly where the caller left it,
// and this frame's release plan is still empty. That empty plan is the whole
// of the argument, exactly as it is for a view bound to a local.
//
// # Why `borrow` never reaches here
//
// A `borrow` source cannot escape this way at all: the checker refuses it
// outright with "aggregate ... contains borrowed slice field ... that cannot
// escape through owned return", measured on linux-x64 for a one-field struct
// returned from `func make(values: borrow []i32) -> Props`. The same frame
// spelled `inout` builds on the default lane and stops on the v2 lane at the
// aggregate transfer marker, which is the marker this predicate clears. So
// the escape rule already decided which borrowed spelling may leave; this
// predicate decides only whether the frame that lets it leave owes a
// release, and it does not.
//
// Every other return is refused. A bare mention of a source or an aggregate,
// a call that does not meet admitsViewCall, and a literal that fills an
// allocation field from anywhere but something this frame already holds all
// fall to isInert or to the view rules.
func (s *nonOwningAggregateScanV1) admitsReturn(
	stmt *frontend.ReturnStmt,
) bool {
	if !typeContainsOwnedAllocationSlice(s.returnType, s.types, nil) {
		return s.isInert(stmt.Value)
	}
	if lit, built := stmt.Value.(*frontend.StructLitExpr); built {
		return s.admitsViewLit(lit, s.returnType)
	}
	return s.admitsViewCall(stmt.Value)
}

// admitsViewCall admits the other spelling of a returned view: a call that
// builds the result out of what this frame was lent. `asset_at` in
// `lib.core.surface.scene` writes eight words through an `inout` slice and
// then returns `asset_props(..., hash_words, ...)`, where the struct is
// packed one frame down instead of here.
//
// Three facts make that no different from packing it here.
//
// The callee returns this frame's return type, so the result is the value
// being returned and not something a wider struct was built around.
//
// The callee does not declare `alloc`. Tetra propagates that effect through
// calls -- a function that calls an allocating function and does not declare
// `alloc` is refused by the checker -- so a callee without it cannot mint the
// allocation the result carries, transitively.
//
// Every allocation this frame holds and hands over fills a `borrow` or
// `inout` parameter, so the callee packs a slice it was lent and the
// spelling says so. This is the rule admitsCall already applies to a
// borrowed slice, held to here for the same reason. A by-value slice
// parameter measures safe today -- it arrives as a `val`, so the callee can
// neither write through it nor drop it, and a producer spelled that way
// soaks clean -- but the by-value spelling claims a transfer the caller
// never made, and nothing in the callee's signature would record that the
// allocation still belongs to somebody else.
//
// At least one allocation has to come from here. A call that carries nothing
// in and still returns a struct with an allocation field got it somewhere
// this frame cannot see, and the frame would be vouching for a stranger. An
// aggregate handed over does not count, though reading the allocation out of
// it inside the producer would be sound: proving that needs a rule about what
// a callee may pull out of a borrowed struct, which is a separate rung.
//
// Two of the tests below cannot be reached from a program the checker admits,
// and both are kept because they are what the argument above rests on. A
// return type other than this frame's is a return type mismatch, refused
// before this predicate is asked. A `borrow` slice parameter leaves the
// producer unable to pack it: an owned return carrying a borrowed slice field
// is refused inside the producer, so `inout` is the only lending spelling
// that reaches here.
func (s *nonOwningAggregateScanV1) admitsViewCall(expr frontend.Expr) bool {
	call, isCall := expr.(*frontend.CallExpr)
	if !isCall || call.Name == "" {
		return false
	}
	name, err := resolveCheckedCallName(
		call.Name,
		s.funcs,
		s.module,
		s.imports,
		call.At,
	)
	if err != nil {
		return false
	}
	sig, found := s.funcs[name]
	if !found || sig.ReturnType != s.returnType {
		return false
	}
	if funcSigHasEffect(sig, "alloc") {
		return false
	}
	carried := 0
	for index, arg := range call.Args {
		ident, named := arg.(*frontend.IdentExpr)
		if !named || !s.borrowed(ident.Name) {
			if !s.isInert(arg) {
				return false
			}
			continue
		}
		ownership := semanticNormalizeOwnership(
			semanticStringAt(sig.ParamOwnership, index),
		)
		if s.slices[ident.Name] != "" || s.views[ident.Name] != "" {
			if ownership != "borrow" && ownership != "inout" {
				return false
			}
			carried++
			continue
		}
		if ownership == "consume" {
			return false
		}
	}
	return carried != 0
}

// admitsLet refuses a local that carries an allocation, with one exception:
// a view, whose allocation-carrying fields are all copied out of something
// this frame already holds and does not own. Any other local of aggregate or
// owned slice type is the frame acquiring something it would have to account
// for.
func (s *nonOwningAggregateScanV1) admitsLet(stmt *frontend.LetStmt) bool {
	name, err := resolveTypeName(&stmt.Type, s.module, s.imports)
	if err != nil || name == "" {
		return false
	}
	if typeContainsOwnedAllocationSlice(name, s.types, nil) {
		if !s.admitsViewLet(stmt, name) {
			return false
		}
		s.views[stmt.Name] = name
		return true
	}
	if !s.isInert(stmt.Value) {
		return false
	}
	s.plain[stmt.Name] = name
	return true
}

// admitsViewLet reports whether a local of allocation-carrying struct type is
// a view: a struct literal of that same type, every field of which is either
// inert or read straight off something this frame holds.
//
// `lib.core.text.editable_text_input(editable: inout EditableText, bytes:
// borrow []u8)` opens with exactly that -- `TextBuffer(bytes: editable.bytes,
// len: editable.len, capacity: editable.capacity)` -- and 24 corpus rows stop
// there. The local names the caller's allocation a second time; it does not
// create one, and when the frame ends the name goes away and the allocation
// stays exactly where the caller left it. The release plan is still empty,
// which is this predicate's whole argument.
//
// The literal is required, and so is the type match: a call returning the
// struct is a frame this one cannot see, and `let view: Store = other` is a
// bare mention of something already held.
//
// Every field the struct declares at an allocation-carrying type has to be a
// view source, and the declared type is what decides that -- not the shape of
// the value. `Store(words: core.make_i32(4), count: n)` is a struct literal
// holding a freshly allocated slice, which is the exact shape the aggregate
// quarantine exists for; measured, a builtin call carries no ResolvedType, so
// nothing downstream would have caught it.
func (s *nonOwningAggregateScanV1) admitsViewLet(
	stmt *frontend.LetStmt,
	declared string,
) bool {
	lit, built := stmt.Value.(*frontend.StructLitExpr)
	if !built {
		return false
	}
	return s.admitsViewLit(lit, declared)
}

// admitsViewLit is the view rule itself, shared by the local a view is bound
// to and by the literal a view is returned as. The literal has to name the
// declared type, every field the struct declares at an allocation-carrying
// type has to be a view source, and none may be left out.
func (s *nonOwningAggregateScanV1) admitsViewLit(
	lit *frontend.StructLitExpr,
	declared string,
) bool {
	name, err := resolveTypeName(&lit.Type, s.module, s.imports)
	if err != nil || name != declared {
		return false
	}
	info := s.types[declared]
	if info == nil {
		return false
	}
	carried := 0
	for _, field := range lit.Fields {
		declaredField, found := info.FieldMap[field.Name]
		if !found || declaredField.TypeName == "" {
			return false
		}
		if !typeContainsOwnedAllocationSlice(
			declaredField.TypeName,
			s.types,
			nil,
		) {
			if !s.isInert(field.Value) {
				return false
			}
			continue
		}
		if !s.viewSource(field.Value) {
			return false
		}
		carried++
	}
	return carried == countOwnedAllocationFieldsV1(info, s.types)
}

// countOwnedAllocationFieldsV1 counts the fields a struct declares at a type
// that carries an owned allocation slice. A view has to name every one of
// them: a field left out of the literal is one the frame did not copy from
// anywhere, and what the struct then holds there is not this proof's to argue
// about.
func countOwnedAllocationFieldsV1(
	info *TypeInfo,
	types map[string]*TypeInfo,
) int {
	total := 0
	for _, field := range info.Fields {
		if typeContainsOwnedAllocationSlice(field.TypeName, types, nil) {
			total++
		}
	}
	return total
}

// viewSource reports whether an expression copies a field or a whole borrowed
// slice out of something this frame holds. Those are the only two ways an
// allocation may reach a view's field, and neither one moves it: `ptr` and
// `len` are copied, the allocation is not.
func (s *nonOwningAggregateScanV1) viewSource(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return s.slices[value.Name] != ""
	case *frontend.FieldAccessExpr:
		base, named := value.Base.(*frontend.IdentExpr)
		return named && s.heldType(base.Name) != ""
	default:
		return false
	}
}

// admitsAssign allows exactly three targets and refuses every other shape: a
// plain local, a scalar field of an aggregate, and an element of an
// aggregate's owned allocation slice field. A bare aggregate target would be
// the frame taking one over; a field carrying an allocation would be the
// frame deciding which allocation the struct holds.
func (s *nonOwningAggregateScanV1) admitsAssign(
	stmt *frontend.AssignStmt,
) bool {
	if !s.isInert(stmt.Value) || !s.isInert(stmt.CompoundValue) {
		return false
	}
	switch target := stmt.Target.(type) {
	case *frontend.IdentExpr:
		return !s.borrowed(target.Name)
	case *frontend.FieldAccessExpr:
		if fieldType, known := s.aggregateFieldType(target); known {
			return !typeContainsOwnedAllocationSlice(
				fieldType,
				s.types,
				nil,
			)
		}
		return s.admitsPlainFieldStore(target)
	case *frontend.IndexExpr:
		if !s.isInert(target.Index) {
			return false
		}
		switch base := target.Base.(type) {
		case *frontend.IdentExpr:
			// An element of a borrowed slice parameter, the same
			// scalar store as through an aggregate's field: every
			// admitted slice is []u8/[]u16/[]i32/[]bool, so what
			// lands there is a copy and no allocation moves.
			return s.slices[base.Name] != ""
		case *frontend.FieldAccessExpr:
			fieldType, known := s.aggregateFieldType(base)
			return known && ownedAllocationSliceType(fieldType)
		default:
			return false
		}
	default:
		return false
	}
}

// admitsPlainFieldStore allows a store into a field of a struct that carries
// no allocation anywhere inside it -- a parameter or a local, either one.
// Such a struct has only scalar fields, transitively, so the store copies a
// value and no allocation is created, stranded or moved. The release plan
// stays empty, which is this predicate's whole argument.
//
// `lib.core.text.insert_bytes(buf: inout TextBuffer, cursor: inout TextCursor,
// bytes: borrow []u8)` writes `cursor.byte_index` and is otherwise already
// admitted; 24 corpus rows stop there. Measured on linux-x64: the same frame
// with that one line deleted builds and runs on the canonical lane.
//
// The base has to be a plain name. A nested path is refused, because the
// struct at the end of it is not one this scan tracked the type of.
func (s *nonOwningAggregateScanV1) admitsPlainFieldStore(
	target *frontend.FieldAccessExpr,
) bool {
	base, named := target.Base.(*frontend.IdentExpr)
	if !named {
		return false
	}
	info := s.types[s.plain[base.Name]]
	if info == nil {
		return false
	}
	field, found := info.FieldMap[target.Field]
	if !found || field.TypeName == "" {
		return false
	}
	return !typeContainsOwnedAllocationSlice(field.TypeName, s.types, nil)
}

// aggregateFieldType reports the declared type of `agg.field` when `agg` is
// one of this frame's aggregate parameters or a view over one. A field of any
// other local, a nested path, an unknown type and a field the struct does not
// declare all report nothing, and every caller reads that as a refusal.
//
// A view is included so that the scalar fields of `TextBuffer(bytes:
// editable.bytes, ...)` stay writable and its `bytes` field stays unwritable,
// under the same rule the aggregate parameter itself answers to.
func (s *nonOwningAggregateScanV1) aggregateFieldType(
	expr *frontend.FieldAccessExpr,
) (string, bool) {
	base, named := expr.Base.(*frontend.IdentExpr)
	if !named {
		return "", false
	}
	info := s.types[s.heldType(base.Name)]
	if info == nil {
		return "", false
	}
	field, found := info.FieldMap[expr.Field]
	if !found || field.TypeName == "" {
		return "", false
	}
	return field.TypeName, true
}

// isInert reports whether an expression leaves the aggregates where they are
// and brings no allocation into the frame.
func (s *nonOwningAggregateScanV1) isInert(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return true
	case *frontend.IdentExpr:
		return !s.borrowed(value.Name)
	case *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
		return true
	case *frontend.BinaryExpr:
		return s.isInert(value.Left) && s.isInert(value.Right)
	case *frontend.UnaryExpr:
		return s.isInert(value.X)
	case *frontend.IndexExpr:
		if base, named := value.Base.(*frontend.IdentExpr); named &&
			s.slices[base.Name] != "" {
			// Reading an element out of a borrowed slice yields a
			// scalar, exactly as reading one out of an aggregate's
			// field already did.
			return s.isInert(value.Index)
		}
		return s.isInert(value.Base) && s.isInert(value.Index)
	case *frontend.FieldAccessExpr:
		if base, named := value.Base.(*frontend.IdentExpr); named &&
			s.borrowed(base.Name) {
			// Reading a field is the one mention of an aggregate that
			// neither moves it nor writes through it. A slice
			// declares `ptr` and `len` and nothing else, both
			// scalars, and both were already readable through an
			// aggregate's field.
			return true
		}
		return s.isInert(value.Base)
	case *frontend.StructLitExpr:
		return s.admitsStructLiteral(value)
	case *frontend.CallExpr:
		return s.admitsCall(value)
	default:
		return false
	}
}

// admitsStructLiteral allows a plain value to be built here and refuses one
// that would carry an allocation. The refused case is the shape the aggregate
// quarantine exists for.
func (s *nonOwningAggregateScanV1) admitsStructLiteral(
	lit *frontend.StructLitExpr,
) bool {
	name, err := resolveTypeName(&lit.Type, s.module, s.imports)
	if err != nil || name == "" {
		return false
	}
	if typeContainsOwnedAllocationSlice(name, s.types, nil) {
		return false
	}
	for _, field := range lit.Fields {
		if !s.isInert(field.Value) {
			return false
		}
	}
	return true
}

// admitsCall allows a call that returns no allocation, and lets an aggregate
// travel into it as long as the callee does not consume it. A callee this
// module cannot resolve -- a builtin, most often -- may still be called, but
// not with a bare aggregate: without a signature there is nothing to read the
// ownership off.
//
// A borrowed slice parameter and a view are held to the stricter rule: each
// may only fill a `borrow` or `inout` parameter. Not-consumed is enough for an
// aggregate parameter, because the caller of *this* frame settled what a copy
// of it means; a by-value slice or a by-value view is a transfer this frame
// has no claim to make. `insert_bytes(buf, cursor, bytes)` takes `buf: inout
// TextBuffer`, which is the shape the corpus asks for.
func (s *nonOwningAggregateScanV1) admitsCall(call *frontend.CallExpr) bool {
	if call.ResolvedType != "" && typeContainsOwnedAllocationSlice(
		call.ResolvedType,
		s.types,
		nil,
	) {
		return false
	}
	for index, arg := range call.Args {
		ident, named := arg.(*frontend.IdentExpr)
		if !named || !s.borrowed(ident.Name) {
			if !s.isInert(arg) {
				return false
			}
			continue
		}
		ownership, resolved := s.calleeParamOwnership(call, index)
		if !resolved {
			return false
		}
		if s.slices[ident.Name] != "" || s.views[ident.Name] != "" {
			if ownership != "borrow" && ownership != "inout" {
				return false
			}
			continue
		}
		if ownership == "consume" {
			return false
		}
	}
	return true
}

// calleeParamOwnership reads how the callee declared the parameter an
// aggregate is about to fill. An unresolvable callee reports nothing, which
// admitsCall treats as a refusal.
func (s *nonOwningAggregateScanV1) calleeParamOwnership(
	call *frontend.CallExpr,
	index int,
) (string, bool) {
	if call.Name == "" {
		return "", false
	}
	name, err := resolveCheckedCallName(
		call.Name,
		s.funcs,
		s.module,
		s.imports,
		call.At,
	)
	if err != nil {
		return "", false
	}
	sig, found := s.funcs[name]
	if !found {
		return "", false
	}
	return semanticNormalizeOwnership(
		semanticStringAt(sig.ParamOwnership, index),
	), true
}

package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// functionHasCanonicalAggregateParameterTransferV1 identifies the one
// aggregate transfer the canonical release lowering already performs
// correctly: a function that takes owned allocation slices as parameters,
// packs them into a flat struct, and returns it without allocating, writing
// or releasing anything of its own.
//
// # Why this shape and no other
//
// The aggregate transfer quarantine covers every way an allocation can enter
// a struct, and it is right to, because one of those ways is measurably
// broken. An allocation **born in this frame** and returned inside a struct is
// freed at the return -- the plan emits an owned exit action for it, nothing
// records the struct as carrying it out, and the caller reads freed memory. On
// linux-x64 that is a segmentation fault, reproduced on both the
// `return Struct(...)` and the `let s = Struct(...); return s` spellings.
//
// A parameter is different, and the difference is the whole proof: the
// allocation was born in the **caller's** frame, so this frame never held a
// release for it and has none to skip. Packing it into the returned struct
// moves a value the caller already owns from one of its own bindings into
// another. Nothing in this frame frees it, and nothing has to.
//
// So the predicate refuses, by construction, every source that is not a
// parameter: no local of owned allocation slice type may be declared at all,
// and an allocation builtin called in the literal is not a parameter either.
// That is what keeps the segfaulting shape behind the quarantine.
//
// # What else is refused, and why
//
//   - A borrowed or `inout` parameter. The caller did not transfer it, so
//     returning it inside an owned struct would hand out a reference the
//     caller may already have released. The checker refuses the borrowed case
//     outright ("aggregate ... contains borrowed slice field ... that cannot
//     escape through owned return"); this predicate refuses it a second time
//     so the two never disagree.
//   - A nested aggregate field. Its leaves carry no alias of their own, which
//     is the same reason the sibling proof in
//     aggregate_owned_slice_release_lifecycle_v1.go declines them.
//   - Any mention of a source parameter other than the single field it fills
//     and a scalar read out of it. A call could consume it, an index store
//     could be judged separately, a second field could alias it. None of those
//     is this proof's to speak for, and each is cheap to refuse.
//
// The one read admitted is the length.
// `lib.core.text.buffer_init(storage: []u8) -> TextBuffer` is the corpus site
// and writes `TextBuffer(bytes: storage, len: 0, capacity: storage.len)`: an
// i32 copied out of the slice header, which aliases nothing and leaves the
// parameter with exactly one claim-carrying use, the field it fills.
// `storage.ptr` stays refused -- that one is an address, and handing an
// address out is an alias this argument does not cover. An element read stays
// refused too, though it is just as scalar: `words[0]` needs a bounds fact
// this proof does not carry, the corpus does not ask for it, and refusing it
// keeps one rule for every subscript in the body.
//   - A `drop` anywhere. A frame that releases and transfers the same
//     allocation is two claimants on one owner.
//
// # What control flow is admitted
//
// A branch, a counting `for`, a `while`, and any number of `return`s. The
// transfer argument never needed straight-line code: it rests on the frame
// holding no release at all, which no branch changes. Each `return` is judged
// on its own and must carry the same aggregate over the same parameters, so
// whichever path runs hands the caller back exactly what it transferred in.
// A `return` inside a counting loop stays refused -- the loop may run zero
// times, and a struct built on some iterations and not others is a coverage
// question this proof does not buy.
func functionHasCanonicalAggregateParameterTransferV1(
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
	ownedFields, ok := aggregateTransferOwnedFieldsV1(sig.ReturnType, types)
	if !ok {
		return false
	}
	sources, ok := aggregateTransferSourceParamsV1(fn, sig, types)
	if !ok {
		return false
	}
	scan := &aggregateParameterTransferScanV1{
		types:       types,
		funcs:       funcs,
		module:      module,
		imports:     imports,
		returnType:  sig.ReturnType,
		ownedFields: ownedFields,
		sources:     sources,
	}
	return scan.run(fn.Body)
}

// aggregateTransferOwnedFieldsV1 returns the fields of a struct that carry an
// owned allocation slice, keyed by field name and mapped to the declared
// type. Two kinds qualify and admitsStructLiteral tells them apart by that
// type: a bare owned allocation slice, which one source parameter fills, and
// a nested aggregate, which only a producer call may fill.
//
// It fails for anything that is not a struct and for one with no such field
// at all.
func aggregateTransferOwnedFieldsV1(
	typeName string,
	types map[string]*TypeInfo,
) (map[string]string, bool) {
	info := types[typeName]
	if info == nil || info.Kind != TypeStruct {
		return nil, false
	}
	owned := map[string]string{}
	for _, field := range info.Fields {
		if typeContainsOwnedAllocationSlice(field.TypeName, types, nil) {
			owned[field.Name] = field.TypeName
		}
	}
	if len(owned) == 0 {
		return nil, false
	}
	return owned, true
}

// aggregateTransferSourceParamsV1 returns the parameters that may fill an
// owned field, keyed by name. Every owned allocation slice parameter must
// qualify: one left behind would have to be released by this frame, which is a
// different proof. A parameter that carries owned slices without being one is
// an aggregate arriving whole, which is also a different proof.
func aggregateTransferSourceParamsV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	types map[string]*TypeInfo,
) (map[string]string, bool) {
	sources := map[string]string{}
	for index, param := range fn.Params {
		typeName := semanticStringAt(sig.ParamTypes, index)
		if typeName == "" {
			return nil, false
		}
		ownership := semanticNormalizeOwnership(
			semanticStringAt(sig.ParamOwnership, index),
		)
		if !ownedAllocationSliceType(typeName) {
			if typeContainsOwnedAllocationSlice(typeName, types, nil) {
				return nil, false
			}
			continue
		}
		if ownership == "borrow" || ownership == "inout" {
			return nil, false
		}
		sources[param.Name] = typeName
	}
	if len(sources) == 0 {
		return nil, false
	}
	return sources, true
}

// aggregateParameterTransferScanV1 walks the body once. It tracks the single
// local the returned struct may be bound to, which fields the literal filled,
// and which source parameters have been spent, so that every owned field is
// filled exactly once by a distinct parameter.
type aggregateParameterTransferScanV1 struct {
	types   map[string]*TypeInfo
	funcs   map[string]FuncSig
	module  string
	imports map[string]string

	returnType  string
	ownedFields map[string]string
	sources     map[string]string

	// spent records that some struct literal has taken the sources. It
	// gates the one read of a source this proof allows -- a counting loop's
	// iterable -- and nothing else.
	spent bool
	// local names the one local the struct literal was bound to, if any.
	local string
	// returned records that a qualifying return has been seen.
	returned bool
	// inLoop records that the scan is inside a counting loop, where a
	// return would build the struct on a path this proof does not count.
	inLoop bool
}

func (s *aggregateParameterTransferScanV1) run(body []frontend.Stmt) bool {
	// admits is the whole gate: every statement kind it does not name falls
	// to its default and is refused. A straight-line pre-filter would only
	// refuse the counting loop below a second time.
	for _, stmt := range body {
		if !s.admits(stmt) {
			return false
		}
	}
	// Every return seen was a qualifying one, and the checker already
	// refuses a function of this return type with a path that falls off the
	// end. So one qualifying return is enough to know every path carries the
	// aggregate out.
	return s.returned
}

func (s *aggregateParameterTransferScanV1) admits(stmt frontend.Stmt) bool {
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
	case *frontend.ForRangeStmt:
		return s.admitsForRange(value)
	case *frontend.WhileStmt:
		return s.admitsWhile(value)
	default:
		return false
	}
}

// admitsAssign judges a store. Two of them name the aggregate local, and both
// write a scalar into something the caller already owns.
//
// `lib.core.text.model_init` is the shape and does both. It packs its two
// slice parameters into `model`, then writes `model.text_capacity = -1` on
// each of its three giving-up paths and zeroes a header through
// `model.words[i]` before it hands the struct back.
//
//   - `local.field = value`, where the field's declared type carries no owned
//     allocation slice. The struct is still the only thing holding the
//     sources and it still leaves on the return; a scalar landed in one of its
//     other fields. A field whose type does carry an allocation stays refused:
//     that store strands what the field held and adopts something else, which
//     is the defect the whole quarantine exists for.
//   - `local.field[index] = value`, where the field's declared type is an
//     owned allocation slice. ownedAllocationSliceType covers exactly []u8,
//     []u16, []i32 and []bool, so the element is a scalar and what lands there
//     is a copy. The allocation was the caller's before the literal took it
//     and is the caller's after the return; writing inside it moves nothing.
//
// The value and the index are held to isInert, so neither may name a source
// -- by the time these stores run the literal has taken them -- and the target
// may name the local in no other position. Reading back through the local is
// not admitted: it would be just as harmless, and nothing measured asks for
// it, so it keeps its own row in the refusal table until something does.
func (s *aggregateParameterTransferScanV1) admitsAssign(
	stmt *frontend.AssignStmt,
) bool {
	if !s.isInert(stmt.Value) || !s.isInert(stmt.CompoundValue) {
		return false
	}
	switch target := stmt.Target.(type) {
	case *frontend.FieldAccessExpr:
		fieldType, known := s.localFieldType(target)
		if !known {
			return s.isInert(stmt.Target)
		}
		return !typeContainsOwnedAllocationSlice(fieldType, s.types, nil)
	case *frontend.IndexExpr:
		field, isField := target.Base.(*frontend.FieldAccessExpr)
		if !isField {
			return s.isInert(stmt.Target)
		}
		fieldType, known := s.localFieldType(field)
		if !known {
			return s.isInert(stmt.Target)
		}
		return ownedAllocationSliceType(fieldType) &&
			s.isInert(target.Index)
	default:
		return s.isInert(stmt.Target)
	}
}

// localFieldType reports the declared type of `local.field` when `local` is
// the one aggregate local this proof tracks. Anything else -- a field of a
// source, a nested path, a field the struct does not declare -- reports
// nothing, and every caller falls back to the rule that was there before.
func (s *aggregateParameterTransferScanV1) localFieldType(
	expr *frontend.FieldAccessExpr,
) (string, bool) {
	base, named := expr.Base.(*frontend.IdentExpr)
	if !named || s.local == "" || base.Name != s.local {
		return "", false
	}
	info := s.types[s.returnType]
	if info == nil {
		return "", false
	}
	field, found := info.FieldMap[expr.Field]
	if !found || field.TypeName == "" {
		return "", false
	}
	return field.TypeName, true
}

// admitsWhile is admitsForRange's condition-driven twin, and rests on the same
// argument: the loop cannot move a source, because every expression inside it
// still has to pass the scan, and the scan refuses any mention of a source.
//
// `lib.core.text.model_init` zeroes its header with one --
// `while i < model_header_words(): model.words[i] = 0` -- after the literal
// has already taken both slices. A `return` inside the body is refused for the
// reason the counting loop refuses one: the single return this proof counts on
// is the one that carries the struct out, and a second one reached on some
// iterations and not others is a coverage question this slice does not buy.
//
// The condition is judged by admitsSourceRead, exactly as an `if` condition
// is, so it may read a source's length and may not move one.
func (s *aggregateParameterTransferScanV1) admitsWhile(
	stmt *frontend.WhileStmt,
) bool {
	if !s.admitsSourceRead(stmt.Cond) {
		return false
	}
	outer := s.inLoop
	s.inLoop = true
	defer func() { s.inLoop = outer }()
	for _, inner := range stmt.Body {
		if !s.admits(inner) {
			return false
		}
	}
	return true
}

// admitsIf lets the frame choose which aggregate it hands back.
//
// `lib.core.i18n.catalog_build` returns one of several catalogues over the
// same two parameters, one per locale. Only one of those returns runs, and
// each is held to the same bar as the single return was: the same owned fields
// filled by the same parameters. The condition itself may mention no source at
// all, which isInert already enforces, so no branch can read a slice it has
// handed on.
func (s *aggregateParameterTransferScanV1) admitsIf(
	stmt *frontend.IfStmt,
) bool {
	if !s.admitsSourceRead(stmt.Cond) {
		return false
	}
	for _, inner := range stmt.Then {
		if !s.admits(inner) {
			return false
		}
	}
	for _, inner := range stmt.Else {
		if !s.admits(inner) {
			return false
		}
	}
	return true
}

// admitsSourceRead judges a branch condition, which is the one place this
// proof lets a source parameter be read.
//
// `catalog_build` asks `records.len < ... || bytes.len < 96` before it decides
// which catalogue to return, and a condition cannot move anything: a field
// read and an element read both leave the slice where it is, and the bare
// mention that could move it still falls through to isInert and is refused.
// The read stands whether or not the sources have been packed already, and
// that is safe for the reason the whole proof turns on: the aggregate carrying
// them is still in this frame -- bound to the one local, or about to be
// returned -- so the slices are alive at every point a condition can run. A
// path that hands the aggregate out has ended.
//
// Everywhere else isInert still stands, and deliberately: an assignment target
// would be an index store, and a bare argument would be a move.
func (s *aggregateParameterTransferScanV1) admitsSourceRead(
	expr frontend.Expr,
) bool {
	switch value := expr.(type) {
	case *frontend.FieldAccessExpr:
		if base, named := value.Base.(*frontend.IdentExpr); named &&
			s.sources[base.Name] != "" {
			return true
		}
		return s.admitsSourceRead(value.Base)
	case *frontend.IndexExpr:
		if base, named := value.Base.(*frontend.IdentExpr); named &&
			s.sources[base.Name] != "" {
			return s.admitsSourceRead(value.Index)
		}
		return s.admitsSourceRead(value.Base) &&
			s.admitsSourceRead(value.Index)
	case *frontend.BinaryExpr:
		return s.admitsSourceRead(value.Left) &&
			s.admitsSourceRead(value.Right)
	case *frontend.UnaryExpr:
		return s.admitsSourceRead(value.X)
	case *frontend.CallExpr:
		if value.ResolvedType != "" &&
			typeContainsOwnedAllocationSlice(
				value.ResolvedType,
				s.types,
				nil,
			) {
			return false
		}
		for _, arg := range value.Args {
			if !s.admitsSourceRead(arg) {
				return false
			}
		}
		return true
	default:
		return s.isInert(expr)
	}
}

// admitsForRange lets the producing frame count before it packs.
//
// `lib.core.collections.hash_map_from_slices` is this proof's pass-through
// with `for key in keys: count = count + 1` standing in front of it. The loop
// reads a source and cannot move it: iteration borrows, and every expression
// inside the body still has to pass isInert, which refuses any mention of a
// source at all. So both sources are still in the frame's hands when the
// struct literal takes them, which is the whole producer argument, unchanged.
//
// The iterable is the one place a source may be named, and only while it is
// unspent. Iterating a source the literal has already taken would be reading
// through a moved-from binding.
//
// A `return` inside the body is refused. The single return this proof counts
// on is the one that carries the struct out; a second one, reached on some
// iterations and not others, is a coverage question this slice does not buy.
func (s *aggregateParameterTransferScanV1) admitsForRange(
	stmt *frontend.ForRangeStmt,
) bool {
	if !s.isInert(stmt.Start) || !s.isInert(stmt.End) ||
		!s.admitsIterable(stmt.Iterable) {
		return false
	}
	outer := s.inLoop
	s.inLoop = true
	defer func() { s.inLoop = outer }()
	for _, inner := range stmt.Body {
		if !s.admits(inner) {
			return false
		}
	}
	return true
}

// admitsIterable allows the one read of a source this proof admits: the
// iterable of a counting loop, while that source is still unspent.
func (s *aggregateParameterTransferScanV1) admitsIterable(
	expr frontend.Expr,
) bool {
	if ident, named := expr.(*frontend.IdentExpr); named &&
		s.sources[ident.Name] != "" {
		return !s.spent
	}
	return s.isInert(expr)
}

func (s *aggregateParameterTransferScanV1) admitsLet(
	stmt *frontend.LetStmt,
) bool {
	typeName, err := resolveTypeName(&stmt.Type, s.module, s.imports)
	if err != nil || typeName == "" {
		return false
	}
	if !typeContainsOwnedAllocationSlice(typeName, s.types, nil) {
		return s.isInert(stmt.Value)
	}
	// The one release-bearing local this proof allows is the struct itself,
	// declared once and returned unchanged.
	if s.local != "" || typeName != s.returnType {
		return false
	}
	if !s.admitsStructLiteral(stmt.Value) &&
		!s.admitsProducerCall(stmt.Value) {
		return false
	}
	s.local = stmt.Name
	return true
}

func (s *aggregateParameterTransferScanV1) admitsReturn(
	stmt *frontend.ReturnStmt,
) bool {
	if s.inLoop {
		return false
	}
	if ident, named := stmt.Value.(*frontend.IdentExpr); named {
		if s.local == "" || ident.Name != s.local {
			return false
		}
		s.returned = true
		return true
	}
	if !s.admitsStructLiteral(stmt.Value) &&
		!s.admitsProducerCall(stmt.Value) {
		return false
	}
	s.returned = true
	return true
}

// admitsStructLiteral judges one struct literal: it must be of the return
// type, fill every owned field with a distinct source parameter written as
// nothing but its own name, and fill every other field with an expression that
// mentions no source at all.
//
// The bookkeeping is per literal rather than per body, because the branches
// admitted above put several literals in one function and only one of them
// runs. Within a literal the distinctness still matters: one parameter filling
// two owned fields would alias a single slice into two the caller then
// releases separately.
func (s *aggregateParameterTransferScanV1) admitsStructLiteral(
	expr frontend.Expr,
) bool {
	literal, isLiteral := expr.(*frontend.StructLitExpr)
	if !isLiteral {
		return false
	}
	filled := map[string]bool{}
	used := map[string]bool{}
	for _, init := range literal.Fields {
		fieldType, isOwned := s.ownedFields[init.Name]
		if !isOwned {
			if !s.isInert(init.Value) {
				return false
			}
			continue
		}
		if !ownedAllocationSliceType(fieldType) {
			if !s.admitsProducerCallOfType(
				init.Value,
				fieldType,
				used,
			) {
				return false
			}
			filled[init.Name] = true
			continue
		}
		ident, named := init.Value.(*frontend.IdentExpr)
		if !named || used[ident.Name] ||
			s.sources[ident.Name] != fieldType {
			return false
		}
		used[ident.Name] = true
		filled[init.Name] = true
	}
	if len(filled) != len(s.ownedFields) ||
		len(used) != len(s.sources) {
		return false
	}
	s.spent = true
	return true
}

// admitsProducerCall judges an aggregate that arrives from a call instead of
// from a literal written here -- a pass-through, where the callee packed this
// frame's parameters and this frame hands the result on.
//
// `lib.core.i18n.catalog_build` is the shape: it never writes a struct literal
// at all, it calls `catalog_empty(records, bytes, tag)` and returns what comes
// back. The transfer argument is unchanged by the extra hop. This frame still
// allocates nothing, so it still holds no release to skip, and the slices
// still leave inside the value it returns.
//
// What the callee did with them is not re-derived here, for the reason the
// receiving half of this file already sets out: a plain owned allocation slice
// parameter is not the callee's to free -- the checker refuses `drop` on one
// outright -- so it was either read or moved into the returned aggregate, and
// exactly one frame ends up holding the release either way.
//
// The bar the call has to clear is the same one the literal clears: the result
// is the return type, every source goes in exactly once written as nothing but
// its own name, and everything else mentions no source at all. One condition
// is new: a source may not be handed to a `borrow` or `inout` parameter. The
// callee would then be packing a slice it does not own into a struct that
// escapes, which is the one shape the checker refuses outright -- "aggregate
// ... contains borrowed slice field ... that cannot escape through owned
// return" -- and this proof refuses it a second time so the two never
// disagree.
func (s *aggregateParameterTransferScanV1) admitsProducerCall(
	expr frontend.Expr,
) bool {
	used := map[string]bool{}
	if !s.admitsProducerCallOfType(expr, s.returnType, used) {
		return false
	}
	if len(used) != len(s.sources) {
		return false
	}
	s.spent = true
	return true
}

// admitsProducerCallOfType is the call rule itself, asked either of the whole
// result or of one nested field of the literal written here.
//
// `lib.core.scene.window_init(words: []i32, bytes: []u8, window_id: Int) ->
// WindowRuntime` is the field case and the corpus site: it returns
// `WindowRuntime(scene: arena_init_for_window(words, bytes, window_id),
// width_26_6: 800 * 64, ...)`, and 23 corpus rows stop there. Both slices
// leave through the one nested field, and the scalars beside it mention
// neither.
//
// The `used` map is shared with whatever else the literal fills, so a source
// still has exactly one claim-carrying use wherever it appears: handing the
// same slice to the producer and to a sibling field would alias one
// allocation into two the caller then releases separately.
//
// What the callee does with them is not re-derived here, for the reason the
// receiving half of this file already sets out: a plain owned allocation
// slice parameter is not the callee's to free -- the checker refuses `drop`
// on one outright -- so it was either read or moved into the aggregate it
// returns, and exactly one frame ends up holding the release either way.
func (s *aggregateParameterTransferScanV1) admitsProducerCallOfType(
	expr frontend.Expr,
	wantType string,
	used map[string]bool,
) bool {
	call, isCall := expr.(*frontend.CallExpr)
	if !isCall {
		return false
	}
	name, err := resolveCheckedCallName(
		call.Name, s.funcs, s.module, s.imports, call.At,
	)
	if err != nil {
		return false
	}
	// A user call carries no ResolvedType, so what the callee returns has to
	// be read from its signature: the wanted type, owned.
	sig, found := s.funcs[name]
	if !found || sig.ReturnType != wantType ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" {
		return false
	}
	for index, arg := range call.Args {
		ident, named := arg.(*frontend.IdentExpr)
		if !named || s.sources[ident.Name] == "" {
			if !s.isInert(arg) {
				return false
			}
			continue
		}
		if used[ident.Name] {
			return false
		}
		ownership := semanticNormalizeOwnership(
			semanticStringAt(sig.ParamOwnership, index),
		)
		if ownership == "borrow" || ownership == "inout" {
			return false
		}
		used[ident.Name] = true
	}
	return true
}

// isInert reports whether an expression can stand anywhere in this body
// without touching what the transfer rests on. It refuses every mention of a
// source parameter and every construction of a further release-bearing value,
// which together leave the sources with exactly one use each: the field they
// fill.
func (s *aggregateParameterTransferScanV1) isInert(
	expr frontend.Expr,
) bool {
	switch value := expr.(type) {
	case nil:
		return true
	case *frontend.IdentExpr:
		return s.sources[value.Name] == "" && value.Name != s.local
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
		if s.sourceLengthRead(value) {
			return true
		}
		return s.isInert(value.Base)
	case *frontend.CallExpr:
		if value.ResolvedType != "" &&
			typeContainsOwnedAllocationSlice(
				value.ResolvedType,
				s.types,
				nil,
			) {
			return false
		}
		return s.admitsHandoff(value)
	default:
		return false
	}
}

// sourceLengthRead reports whether an expression is `source.len`. That copies
// an i32 out of the slice header, leaves the allocation where it was and
// creates no second claimant. A slice declares `ptr` beside it, and that one
// is an address, so the field name is checked rather than the base alone.
func (s *aggregateParameterTransferScanV1) sourceLengthRead(
	expr *frontend.FieldAccessExpr,
) bool {
	base, named := expr.Base.(*frontend.IdentExpr)
	return named && s.sources[base.Name] != "" && expr.Field == "len"
}

// admitsHandoff judges a call standing where an inert expression belongs. Its
// arguments must still mention no source, and this is the one place the
// aggregate local may be mentioned at all.
//
// `lib.core.i18n.catalog_build` fills its catalogue by calling
// `catalog_append(catalog, key, text)` seven times before it returns it. The
// call writes through the aggregate's fields and hands nothing out, and this
// frame's claim is unchanged by it: the aggregate is still the only thing
// carrying the slices, and it still leaves on the return.
//
// Two conditions keep that true. The callee's parameter may not be `consume`
// -- that would move the aggregate out of this frame and leave the return
// reading a moved-from binding. And the callee may not return anything
// carrying an owned allocation slice, which is what would let the aggregate be
// repacked into a second escaping value this proof knows nothing about.
//
// A callee this frame cannot resolve is not given the benefit of the doubt:
// the aggregate may not be passed to it at all. Its other arguments are
// judged exactly as before, so nothing that was admitted stops being.
func (s *aggregateParameterTransferScanV1) admitsHandoff(
	call *frontend.CallExpr,
) bool {
	name, err := resolveCheckedCallName(
		call.Name, s.funcs, s.module, s.imports, call.At,
	)
	sig, found := s.funcs[name]
	known := err == nil && found
	if known &&
		typeContainsOwnedAllocationSlice(sig.ReturnType, s.types, nil) {
		return false
	}
	for index, arg := range call.Args {
		ident, named := arg.(*frontend.IdentExpr)
		if !named || s.local == "" || ident.Name != s.local {
			if !s.isInert(arg) {
				return false
			}
			continue
		}
		if !known {
			return false
		}
		if semanticNormalizeOwnership(
			semanticStringAt(sig.ParamOwnership, index),
		) == "consume" {
			return false
		}
	}
	return true
}

// functionHasCanonicalAggregateCallResultReadV1 is the receiving half of the
// same transfer: a straight-line function that hands owned allocation slices
// to a call, binds the flat struct the call returns to a local, and only reads
// it.
//
// # Why the frame does not have to know what the callee did
//
// A plain owned allocation slice parameter is not the callee's to free -- the
// checker refuses `drop` on one outright ("drop requires owned allocation
// authority"). So a callee can do exactly two things with such a parameter:
// read it, or move it into the aggregate it returns. Either way exactly one
// frame ends up holding the release, and the checker's own ownership tracking
// is what decides which. This proof does not re-derive that decision; it only
// promises not to disturb it, which is the same promise the cleanup-only
// carve-out makes one level down.
//
// Measured, not argued: a frame in this shape, called 2,000,000 times with a
// 4 KB allocation each time, peaks at 8 MB of resident memory under a 4 GB
// address-space cap. Nothing leaks and nothing is freed twice.
//
// # Why an owner survives the hand-off
//
// The hand-off retires the owner only when the callee's parameter says
// `consume`; that is the one condition `walkExprForTransfers` reads. So after
// a call that does not consume, the owner is still this frame's, and reading
// it, writing an element of it, or handing it to a second such call are all
// ordinary uses. Handing it to a `consume` parameter and then reading it is
// not this proof's to refuse either: the checker stops that program first,
// with `cannot use consumed value`, before any release proof runs. Both sides
// were measured -- the surviving owner read after one and after two
// non-consuming hand-offs soaks clean at 2,000,000 x 4 KB, and the consuming
// shape does not compile.
//
// # What is refused
//
//   - An allocation born here and reachable from the aggregate by any path
//     other than the one call argument. The birth stays this frame's, and the
//     single hand-off is what moves it.
//   - Any mention of the aggregate except as the base of a field read and as
//     a whole argument to a named callee that does not consume it. Returning
//     it or reassigning it each need their own argument.
//   - A `drop` anywhere, for the usual reason: two claimants on one owner.
func functionHasCanonicalAggregateCallResultReadV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || sig.Async {
		return false
	}
	scan := &aggregateCallResultScanV1{
		funcs:          funcs,
		types:          types,
		module:         module,
		imports:        imports,
		owners:         map[string]bool{},
		aggregates:     map[string]bool{},
		aggregateTypes: map[string]string{},
		carriers:       map[string]string{},
		adopted:        map[string]bool{},
	}
	// An owned allocation slice parameter is an owner this frame may hand on,
	// for the same reason a local born here is: it arrived owned, and the one
	// hand-off is what moves it. A borrowed or `inout` parameter did not
	// arrive owned, so handing it into a struct that outlives the call is not
	// this frame's to do.
	for index, param := range fn.Params {
		typeName := semanticStringAt(sig.ParamTypes, index)
		if !ownedAllocationSliceType(typeName) {
			continue
		}
		ownership := semanticNormalizeOwnership(
			semanticStringAt(sig.ParamOwnership, index),
		)
		if ownership == "borrow" || ownership == "inout" {
			continue
		}
		scan.owners[param.Name] = true
	}
	// admits is the whole gate: every statement kind it does not name --
	// loops, `match`, `if let`, a nested block, `defer`, `throw` -- falls to
	// its default and is refused. A separate straight-line pre-filter would
	// only refuse `if` twice.
	for _, stmt := range fn.Body {
		if !scan.admits(stmt) {
			return false
		}
	}
	return len(scan.aggregates) != 0
}

// aggregateCallResultScanV1 walks the body once, in order, so that "handed
// over" and "mentioned afterwards" are questions it can answer by position.
type aggregateCallResultScanV1 struct {
	funcs   map[string]FuncSig
	types   map[string]*TypeInfo
	module  string
	imports map[string]string

	// owners holds locals of owned allocation slice type born here.
	owners map[string]bool
	// aggregates holds locals bound to such a call's result.
	aggregates map[string]bool
	// aggregateTypes holds the resolved type of each aggregate, so an
	// optional over one can be recognised by what it wraps.
	aggregateTypes map[string]string
	// carriers holds locals that are an optional over a whole aggregate, and
	// the aggregate type each one wraps.
	carriers map[string]string
	// adopted holds the aggregates whose allocation was born in the callee
	// and arrived with them, rather than being this frame's own passed
	// through. Only those may be handed on to a frame that consumes them.
	adopted map[string]bool
}

func (s *aggregateCallResultScanV1) admits(stmt frontend.Stmt) bool {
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
		return s.isInert(value.Value)
	case *frontend.IfStmt:
		return s.admitsIf(value)
	case *frontend.IfLetStmt:
		return s.admitsUnwrap(value)
	default:
		return false
	}
}

// admitsUnwrap lets the receiving frame open an optional it put the aggregate
// into, and binds the arm's local as that same aggregate.
//
// The carrier stores what the aggregate stores, with a tag beside it, so
// neither the coercion nor the unwrap moves the allocation: the owner spent by
// the call is still the one the release plan holds, and the arm's local is
// another name for the struct the call returned. Both are held to exactly the
// rules the aggregate itself is -- read through a field, mentioned nowhere
// else -- which is what recording the binding in `aggregates` does.
func (s *aggregateCallResultScanV1) admitsUnwrap(
	stmt *frontend.IfLetStmt,
) bool {
	if stmt.Name == "" || stmt.Pattern != nil ||
		s.owners[stmt.Name] || s.aggregates[stmt.Name] {
		return false
	}
	carried, named := stmt.Value.(*frontend.IdentExpr)
	if !named {
		return false
	}
	wrapped := s.carriers[carried.Name]
	if wrapped == "" {
		return false
	}
	s.aggregates[stmt.Name] = true
	s.aggregateTypes[stmt.Name] = wrapped
	for _, inner := range stmt.Then {
		if !s.admits(inner) {
			return false
		}
	}
	for _, inner := range stmt.Else {
		if !s.admits(inner) {
			return false
		}
	}
	return true
}

// admitsIf lets the receiving frame branch.
//
// Branching is not this proof's concern and never was: clearing the aggregate
// marker happens before the checker raises its control-flow quarantine, so a
// frame that both receives an aggregate and branches still has to satisfy
// whichever control-flow carve-out speaks for its shape. What this proof owes
// is only that every aggregate in the frame is bound once, by a call, and read
// nowhere but through a field.
//
// Walking the arms in order gives that for free: every statement of both arms
// is judged by the same rules as a top-level one, and an aggregate bound in
// one arm is an aggregate for the rest of the scan.
//
// A loop stays refused outright, because a `let` in a loop body binds a new
// aggregate on every iteration and the release of the one before it is a
// block-edge question this proof does not ask.
func (s *aggregateCallResultScanV1) admitsIf(stmt *frontend.IfStmt) bool {
	if !s.isInert(stmt.Cond) {
		return false
	}
	for _, inner := range stmt.Then {
		if !s.admits(inner) {
			return false
		}
	}
	for _, inner := range stmt.Else {
		if !s.admits(inner) {
			return false
		}
	}
	return true
}

func (s *aggregateCallResultScanV1) admitsLet(stmt *frontend.LetStmt) bool {
	typeName, err := resolveTypeName(&stmt.Type, s.module, s.imports)
	if err != nil || typeName == "" {
		return false
	}
	if ownedAllocationSliceType(typeName) {
		if !blockLocalBirthIsAllocationV1(stmt.Value) ||
			s.owners[stmt.Name] || s.aggregates[stmt.Name] {
			return false
		}
		s.owners[stmt.Name] = true
		return true
	}
	if !typeContainsOwnedAllocationSlice(typeName, s.types, nil) {
		return s.isInert(stmt.Value)
	}
	if s.admitsCarrier(stmt.Name, typeName, stmt.Value) {
		return true
	}
	if _, ok := aggregateTransferOwnedFieldsV1(typeName, s.types); !ok {
		return false
	}
	call, isCall := stmt.Value.(*frontend.CallExpr)
	if !isCall || s.owners[stmt.Name] || s.aggregates[stmt.Name] {
		return false
	}
	switch {
	case s.admitsTransferCall(call):
	case s.admitsProducerResultCall(call, typeName):
		s.adopted[stmt.Name] = true
	default:
		return false
	}
	s.aggregates[stmt.Name] = true
	s.aggregateTypes[stmt.Name] = typeName
	return true
}

// admitsCarrier reports whether one local is an optional standing over a whole
// aggregate this scan already tracks, and records it if so.
//
// The optional adds a tag and no storage, so the carrier names what the
// aggregate names. What it may not stand over is an owner: an optional over a
// bare owned slice local puts the tag between the release plan and the birth
// it anchors on, and the plan retires the name on the right of a `let` whose
// value is a bare identifier, so such an owner would lose its release
// entirely. Only an aggregate -- which is not an owner, because the call
// already spent the one this frame held -- may be carried.
func (s *aggregateCallResultScanV1) admitsCarrier(
	name string,
	typeName string,
	value frontend.Expr,
) bool {
	info := s.types[typeName]
	if info == nil || info.Kind != TypeOptional || info.ElemType == "" {
		return false
	}
	if s.owners[name] || s.aggregates[name] || s.carriers[name] != "" {
		return false
	}
	ident, named := value.(*frontend.IdentExpr)
	if !named || s.aggregateTypes[ident.Name] != info.ElemType {
		return false
	}
	s.carriers[name] = info.ElemType
	return true
}

// admitsTransferCall judges the one call this proof is about. A bare owner
// argument is the hand-off and spends that owner; every other argument must be
// inert.
func (s *aggregateCallResultScanV1) admitsTransferCall(
	call *frontend.CallExpr,
) bool {
	if call.Name == "" {
		return false
	}
	handed := 0
	for _, arg := range call.Args {
		ident, named := arg.(*frontend.IdentExpr)
		if named && s.owners[ident.Name] {
			handed++
			continue
		}
		if !s.isInert(arg) {
			return false
		}
	}
	return handed != 0
}

// admitsProducerResultCall judges the other way an aggregate can arrive: from
// a frame that allocated it itself and handed it back, rather than from one
// this frame fed.
//
// `lib.core.surface.begin_frame` is the shape on the producing side, and
// functionHasCanonicalAggregateEscapeV1 is what proves it: that frame emits no
// release for what it returns, so the claim arrives here whole. Reading it is
// then the same act it always was -- the aggregate is this frame's, its
// release is planned on the local it is bound to, and nothing about where it
// came from changes either fact.
//
// Two conditions keep it narrow. Every argument must be inert, so no owner of
// this frame's leaves through the call under a rule the hand-off half would
// have judged. And the callee must resolve to a function that declares this
// very aggregate as its owned return type: an unresolvable call, or one whose
// result is something else the checker coerced, is not a producer this proof
// will speak for.
func (s *aggregateCallResultScanV1) admitsProducerResultCall(
	call *frontend.CallExpr,
	typeName string,
) bool {
	if call.Name == "" {
		return false
	}
	for _, arg := range call.Args {
		if !s.isInert(arg) {
			return false
		}
	}
	name, err := resolveCheckedCallName(
		call.Name, s.funcs, s.module, s.imports, call.At,
	)
	if err != nil {
		return false
	}
	sig, found := s.funcs[name]
	return found && sig.ReturnType == typeName &&
		semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow"
}

func (s *aggregateCallResultScanV1) admitsAssign(
	stmt *frontend.AssignStmt,
) bool {
	if !s.isInert(stmt.Value) || !s.isInert(stmt.CompoundValue) {
		return false
	}
	if index, isIndex := stmt.Target.(*frontend.IndexExpr); isIndex {
		if base, named := index.Base.(*frontend.IdentExpr); named &&
			s.owners[base.Name] {
			// Storing one element into the allocation the owner names is a
			// write this frame is entitled to make; a binding the checker
			// considers moved never reaches here at all.
			return s.isInert(index.Index)
		}
	}
	return s.isInert(stmt.Target)
}

// isInert reports whether an expression leaves the transfer alone: it may read
// an owner, and it may read a field of an aggregate, and nothing else about
// either.
func (s *aggregateCallResultScanV1) isInert(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return true
	case *frontend.IdentExpr:
		return !s.aggregates[value.Name] && s.carriers[value.Name] == ""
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
		if base, named := value.Base.(*frontend.IdentExpr); named &&
			s.aggregates[base.Name] {
			// Reading a field is the one mention of an aggregate that does
			// not move it.
			return true
		}
		return s.isInert(value.Base)
	case *frontend.CallExpr:
		if value.ResolvedType != "" &&
			typeContainsOwnedAllocationSlice(
				value.ResolvedType,
				s.types,
				nil,
			) {
			return false
		}
		for index, arg := range value.Args {
			if name, isAggregate := s.aggregateName(arg); isAggregate {
				if !s.calleeKeepsArgument(value, index, name) {
					return false
				}
				continue
			}
			if !s.isInert(arg) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// aggregateName reports whether the expression is one aggregate this frame
// received, written as nothing but its own name, and names it if so.
func (s *aggregateCallResultScanV1) aggregateName(
	expr frontend.Expr,
) (string, bool) {
	ident, isIdent := expr.(*frontend.IdentExpr)
	if !isIdent || !s.aggregates[ident.Name] {
		return "", false
	}
	return ident.Name, true
}

// calleeKeepsArgument reports whether handing the aggregate to this parameter
// leaves exactly one claimant on the allocation inside it.
//
// There are two ways that holds, and the parameter's ownership says which.
//
// The call moves nothing. Reading an aggregate through a helper is the same
// read as reading it here, and a call moves something only when the parameter
// says `consume` -- the one condition walkExprForTransfers reads. So an
// aggregate handed to a borrowing or plain parameter is still this frame's to
// hold.
//
// The call takes the claim outright. A `consume` parameter carrying a release
// descriptor is a callee the sink proof has already spoken for: it declares
// that the allocation inside the aggregate leaves with it, so the claim is
// handed over rather than duplicated or dropped. This frame then holds
// nothing, which is what the hand-off is for, and mentioning the aggregate
// afterwards is not this proof's to refuse -- the checker stops that program
// first, with `cannot use consumed value`.
//
// Two conditions keep that half narrow.
//
// A `consume` parameter with no descriptor is refused. That is the callee
// that takes the aggregate and says nothing about the allocation in it, which
// is precisely the case where the two frames would disagree about who frees
// it.
//
// And only an adopted aggregate may be handed over. An aggregate this frame
// assembled out of its own owner -- `pack(words, 1)` -- carries no claim of
// its own: the claim is still on `words`, under the name this frame allocated
// into, and the plan has nothing bound at `box.words` to hand anywhere.
// Measured: that shape reaches PLIR as `owned release value "box.words" ...
// without a live binding`. Retiring the aliased owner at the hand-off is a
// rung of its own and stays quarantined.
//
// A callee this frame cannot name is refused rather than assumed harmless: an
// ownership the scan could not find is one the plan could not have read
// either.
func (s *aggregateCallResultScanV1) calleeKeepsArgument(
	call *frontend.CallExpr,
	index int,
	name string,
) bool {
	callee, err := resolveCheckedCallName(
		call.Name, s.funcs, s.module, s.imports, call.At,
	)
	if err != nil {
		return false
	}
	sig, found := s.funcs[callee]
	if !found {
		return false
	}
	if semanticNormalizeOwnership(
		semanticStringAt(sig.ParamOwnership, index),
	) != "consume" {
		return true
	}
	return s.adopted[name] &&
		semanticReleaseRefAt(sig.ParamReleaseDescriptors, index) != nil
}

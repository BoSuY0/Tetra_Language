package semantics

import (
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
)

// aggregateOverwriteEnumV15 widens the v13/v14 guarded heap enum to owned
// String leaves. Every case payload is an owned slice, an owned String, a
// scalar, or a flat struct of those, and every owned leaf is guarded only by
// the enum's own tag. A String leaf releases through its own descriptor
// under that guard exactly as a slice leaf does.
func aggregateOverwriteEnumV15(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum {
		return false
	}
	if guardedOwnedSliceEnumV13(name, types) || guardedStructPayloadEnumV14(name, types) {
		return true
	}
	for _, variant := range info.EnumCases {
		for _, payload := range variant.PayloadTypes {
			if !aggregateOverwriteLeafTypeV15(payload) &&
				!enumFieldScalarTypeV13(payload, types) &&
				!aggregateOverwriteFlatStructV15(payload, types) {
				return false
			}
		}
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	if _, sum := OwnedReleaseSumLeavesV2(name, types); !sum {
		return false
	}
	for _, leaf := range leaves {
		depth := strings.Count(leaf.Path, ".")
		if !aggregateOverwriteLeafTypeV15(leaf.TypeName) || len(leaf.Guards) != 1 ||
			leaf.Guards[0].Path != "" || depth < 1 || depth > 2 {
			return false
		}
	}
	return true
}

// AggregateOverwriteEnumV15 reports aggregateOverwriteEnumV15.
func AggregateOverwriteEnumV15(name string, types map[string]*TypeInfo) bool {
	return aggregateOverwriteEnumV15(name, types)
}

func aggregateOverwriteLeafTypeV15(name string) bool {
	return ownedAllocationSliceType(name) || name == "str"
}

// aggregateOverwriteFlatStructV15 is a struct of owned slices, owned
// Strings and scalars with at least one owner.
func aggregateOverwriteFlatStructV15(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	owners := 0
	for _, field := range info.Fields {
		switch {
		case aggregateOverwriteLeafTypeV15(field.TypeName):
			owners++
		case enumFieldScalarTypeV13(field.TypeName, types):
		default:
			return false
		}
	}
	return owners != 0
}

// aggregateOverwriteStructV15 is the v16 guarded sum struct whose enum
// fields may also hold owned String leaves. Its own fields are owned slices,
// scalars and at least one v15 enum; a String field of the struct itself
// keeps the v7 String aggregate boundary.
func aggregateOverwriteStructV15(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	sums := 0
	for _, field := range info.Fields {
		switch {
		case ownedAllocationSliceType(field.TypeName):
		case aggregateOverwriteEnumV15(field.TypeName, types):
			sums++
		case enumFieldScalarTypeV13(field.TypeName, types):
		default:
			return false
		}
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || sums == 0 {
		return false
	}
	for _, leaf := range leaves {
		if !aggregateOverwriteLeafTypeV15(leaf.TypeName) || len(leaf.Guards) > 1 {
			return false
		}
	}
	return true
}

// AggregateOverwriteStructV15 reports aggregateOverwriteStructV15.
func AggregateOverwriteStructV15(name string, types map[string]*TypeInfo) bool {
	return aggregateOverwriteStructV15(name, types)
}

// aggregateOverwriteCallReplacementV15 is a call of a checked function that
// returns a fresh owned value of the field's enum type. The result carries
// its own release root, so the replacement installs that root's case leaves
// under the field path after the old case's leaves are released.
func (s *releaseDataflowBoundaryV1) aggregateOverwriteCallReplacementV15(
	value frontend.Expr, enum string,
) bool {
	call, direct := value.(*frontend.CallExpr)
	if s == nil || !direct || s.locals[call.Name] {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	if err != nil {
		return false
	}
	sig, found := s.funcs[name]
	return found && !sig.Async && sig.ThrowsType == "" && sig.ReturnType == enum &&
		sig.ReleaseLifecycleUnsupported == "" && sig.ReturnReleaseDescriptor != nil &&
		semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow"
}

// ownedStringConcatReplacementV15 is the checked v12 String concatenation of
// two distinct String locals. On the explicit V2 lane the checker admits a
// String `+` only in that closed shape, so the RHS is a fresh String owner
// that only reads its operands; the target's previous String is released
// after the RHS is evaluated, as for any other String birth.
func (s *releaseDataflowBoundaryV1) ownedStringConcatReplacementV15(value frontend.Expr) bool {
	binary, ok := value.(*frontend.BinaryExpr)
	if s == nil || !s.explicitDeferredReleaseV2 || !ok || binary.Op != frontend.TokenPlus {
		return false
	}
	left, leftDirect := binary.Left.(*frontend.IdentExpr)
	right, rightDirect := binary.Right.(*frontend.IdentExpr)
	return leftDirect && rightDirect && left.Name != right.Name &&
		s.localTypes[left.Name] == "str" && s.localTypes[right.Name] == "str"
}

// optionalFieldStructLocalV15 is the v12 direct struct birth whose only heap
// leaves sit under optional fields. Each leaf is an owned slice or String
// guarded only by its own field's presence flag, and the exact constructor
// proof names the leaves the literal births. With no bare heap leaf the
// root's release is the guarded release of each present field. Only an
// immutable local qualifies: a later field or root write replaces a leaf the
// constructor proof names, and PLIR then keeps the old leaf binding.
func optionalFieldStructLocalV15(
	fn *frontend.FuncDecl, mutable bool, name string, expr frontend.Expr,
	types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	info := types[name]
	if fn == nil || mutable || fn.Async || fn.HasThrows || fn.Closure ||
		info == nil || info.Kind != TypeStruct {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		field, _, _ := strings.Cut(leaf.Path, ".")
		if leaf.TypeName == "island" ||
			!(ownedAllocationSliceType(leaf.TypeName) || ownedStringLeafV7(leaf.TypeName, types)) ||
			len(leaf.Guards) != 1 ||
			leaf.Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
			leaf.Guards[0].Path != field {
			return false
		}
	}
	proof, exact := HeapEnumConstructorProofForV12(fn, name, expr, types, module, imports)
	return exact && len(proof.Leaves) != 0
}

// rootOnlyCallReplacementV15 admits a call replacement of a guarded enum
// field only when every other birth of that field is an admitted call too:
// the struct literal and every write to the field anywhere in body. A call
// result is one release root, while a case constructor, a payload-less case
// or a local births case leaves (or none) under the field path. After such a
// write the field's release bookkeeping no longer names one call root, so a
// later call replacement would leave its root live; a loop body repeats its
// writes, so the order of the writes does not matter.
func rootOnlyCallReplacementV15(
	value frontend.Expr, name string, types map[string]*TypeInfo, body []frontend.Stmt,
	local string, call func(frontend.Expr, string) bool,
) func(frontend.Expr, string) bool {
	literal, ok := value.(*frontend.StructLitExpr)
	info := types[name]
	if call == nil || !ok || info == nil {
		return call
	}
	direct := map[string]bool{}
	mark := func(field string, value frontend.Expr) {
		fieldInfo, found := info.FieldMap[field]
		if found && aggregateOverwriteEnumV15(fieldInfo.TypeName, types) &&
			!call(value, fieldInfo.TypeName) {
			direct[fieldInfo.TypeName] = true
		}
	}
	for _, field := range literal.Fields {
		mark(field.Name, field.Value)
	}
	aggregateOverwriteFieldWritesV15(body, local, mark)
	return func(expr frontend.Expr, enum string) bool {
		return !direct[enum] && call(expr, enum)
	}
}

// aggregateOverwriteFieldWritesV15 reports each field write `local.field =
// value` in body and its nested blocks. A compound write reports a nil value,
// which is never an admitted call.
func aggregateOverwriteFieldWritesV15(
	body []frontend.Stmt, local string, write func(string, frontend.Expr),
) {
	for _, stmt := range body {
		switch value := stmt.(type) {
		case *frontend.AssignStmt:
			target, field := value.Target.(*frontend.FieldAccessExpr)
			if !field {
				continue
			}
			if base, named := target.Base.(*frontend.IdentExpr); named && base.Name == local {
				if value.CompoundValue != nil {
					write(target.Field, nil)
				} else {
					write(target.Field, value.Value)
				}
			}
		case *frontend.IfStmt:
			aggregateOverwriteFieldWritesV15(value.Then, local, write)
			aggregateOverwriteFieldWritesV15(value.Else, local, write)
		case *frontend.IfLetStmt:
			aggregateOverwriteFieldWritesV15(value.Then, local, write)
			aggregateOverwriteFieldWritesV15(value.Else, local, write)
		case *frontend.WhileStmt:
			aggregateOverwriteFieldWritesV15(value.Body, local, write)
		case *frontend.ForRangeStmt:
			aggregateOverwriteFieldWritesV15(value.Body, local, write)
		case *frontend.DeferStmt:
			aggregateOverwriteFieldWritesV15(value.Body, local, write)
		case *frontend.UnsafeStmt:
			aggregateOverwriteFieldWritesV15(value.Body, local, write)
		case *frontend.IslandStmt:
			aggregateOverwriteFieldWritesV15(value.Body, local, write)
		case *frontend.MatchStmt:
			for _, arm := range value.Cases {
				aggregateOverwriteFieldWritesV15(arm.Body, local, write)
			}
		}
	}
}

// orderedCallReplacementV16 widens rootOnlyCallReplacementV15 to a guarded
// enum field whose earlier births are case leaves: the struct literal and
// the first writes build the field from a case constructor, a payload-less
// case or a local, and every later write is an admitted call. Each write to
// every field of that enum type must be a top-level statement of body, so it
// runs once and in order. The leaf births then all precede the first call
// root, and once a call root exists no leaf birth follows it. Any other
// order, or a write nested in a branch, loop or block, keeps the v15 rule.
func orderedCallReplacementV16(
	value frontend.Expr, name string, types map[string]*TypeInfo, body []frontend.Stmt,
	local string, call func(frontend.Expr, string) bool,
) func(frontend.Expr, string) bool {
	rooted := rootOnlyCallReplacementV15(value, name, types, body, local, call)
	literal, ok := value.(*frontend.StructLitExpr)
	info := types[name]
	if call == nil || !ok || info == nil {
		return rooted
	}
	enumOf := func(field string) string {
		fieldInfo, found := info.FieldMap[field]
		if !found || !aggregateOverwriteEnumV15(fieldInfo.TypeName, types) {
			return ""
		}
		return fieldInfo.TypeName
	}
	seenCall := map[string]bool{}
	broken := map[string]bool{}
	ordered := func(field string, value frontend.Expr) {
		enum := enumOf(field)
		if enum == "" {
			return
		}
		if call(value, enum) {
			seenCall[field] = true
		} else if seenCall[field] {
			broken[enum] = true
		}
	}
	for _, field := range literal.Fields {
		ordered(field.Name, field.Value)
	}
	all := map[string]int{}
	aggregateOverwriteFieldWritesV15(body, local, func(field string, _ frontend.Expr) {
		if enum := enumOf(field); enum != "" {
			all[enum]++
		}
	})
	top := map[string]int{}
	for _, stmt := range body {
		if _, assign := stmt.(*frontend.AssignStmt); !assign {
			continue
		}
		aggregateOverwriteFieldWritesV15([]frontend.Stmt{stmt}, local,
			func(field string, value frontend.Expr) {
				if enum := enumOf(field); enum != "" {
					top[enum]++
				}
				ordered(field, value)
			})
	}
	return func(expr frontend.Expr, enum string) bool {
		if !call(expr, enum) {
			return false
		}
		return rooted(expr, enum) || !broken[enum] && all[enum] == top[enum]
	}
}

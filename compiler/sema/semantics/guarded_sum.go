package semantics

import (
	"strings"
	"tetra_language/compiler/frontend/syntax"
)

// guardedStructPayloadEnumV14 is an enum whose owners are owned slices held
// directly or by a flat struct payload, each guarded only by the enum's own
// tag. A struct payload may hold owned slices and scalars; nested structs,
// strings and Islands keep their boundary.
func guardedStructPayloadEnumV14(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum || stringAggregateContainsV7(name, types) {
		return false
	}
	for _, variant := range info.EnumCases {
		for _, payload := range variant.PayloadTypes {
			if !ownedAllocationSliceType(payload) && !enumFieldScalarTypeV13(payload, types) &&
				!guardedFlatSliceStructV14(payload, types) {
				return false
			}
		}
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		depth := strings.Count(leaf.Path, ".")
		if !ownedAllocationSliceType(leaf.TypeName) || len(leaf.Guards) != 1 ||
			leaf.Guards[0].Path != "" || depth < 1 || depth > 2 {
			return false
		}
	}
	return true
}

// GuardedStructPayloadEnumV14 reports guardedStructPayloadEnumV14.
func GuardedStructPayloadEnumV14(name string, types map[string]*TypeInfo) bool {
	return guardedStructPayloadEnumV14(name, types)
}

// guardedFlatSliceStructV14 is a struct of owned slices and scalars with at
// least one owned slice.
func guardedFlatSliceStructV14(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeStruct || stringAggregateContainsV7(name, types) {
		return false
	}
	owners := 0
	for _, field := range info.Fields {
		switch {
		case ownedAllocationSliceType(field.TypeName):
			owners++
		case enumFieldScalarTypeV13(field.TypeName, types):
		default:
			return false
		}
	}
	return owners != 0
}

// guardedEnumPayloadOwnsV14 reports whether a payload type holds an owner.
func guardedEnumPayloadOwnsV14(payload string, types map[string]*TypeInfo) bool {
	return ownedAllocationSliceType(payload) || guardedFlatSliceStructV14(payload, types)
}

// guardedStructMatchConsumeV15 is the match form of the v13 guarded struct
// consume callee: the whole body is one closed match on one guarded heap
// enum field of the consumed struct. Each arm has no guard and is one scalar
// return. Its payload binders are borrowed views of the consumed struct's
// guarded leaves, so an arm may read a binder only as a scalar or through a
// length, never as a whole value; the consumed struct itself is read only
// through a field length. Every arm therefore leaves the frame with the
// consumed struct whole, and the return drops each of its leaves once.
func guardedStructMatchConsumeV15(
	match *frontend.MatchStmt, param string, typeName string,
	types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	if match == nil || len(match.Cases) == 0 {
		return false
	}
	field, direct := match.Value.(*frontend.FieldAccessExpr)
	if !direct || field.EnumType != "" {
		return false
	}
	base, named := field.Base.(*frontend.IdentExpr)
	info := types[typeName]
	if !named || base.Name != param || info == nil {
		return false
	}
	fieldInfo, found := info.FieldMap[field.Field]
	if !found || !guardedOwnedSliceEnumV13(fieldInfo.TypeName, types) ||
		!MatchStatementIsClosedV1(match, types, module, imports) {
		return false
	}
	enumInfo := types[fieldInfo.TypeName]
	seen := map[string]bool{}
	for _, arm := range match.Cases {
		if arm.Guard != nil || arm.Default || len(arm.Body) != 1 {
			return false
		}
		caseName, binders, ok := guardedStructMatchArmV15(arm.Pattern)
		variant, known := enumInfo.CaseMap[caseName]
		if !ok || !known || seen[caseName] || len(binders) != len(variant.PayloadTypes) {
			return false
		}
		seen[caseName] = true
		names := map[string]bool{param: true}
		for _, binder := range binders {
			if binder == param {
				return false
			}
		}
		ret, terminal := arm.Body[0].(*frontend.ReturnStmt)
		if !terminal || !enumFieldScalarReadV13(ret.Value, names) {
			return false
		}
	}
	return true
}

// guardedStructMatchArmV15 reads one arm pattern of the guarded enum: a
// payload case with its binders, or a payload-less case. The checker has
// already matched the pattern against the scrutinee's enum type.
func guardedStructMatchArmV15(pattern frontend.Expr) (string, []string, bool) {
	switch value := pattern.(type) {
	case *frontend.EnumCasePatternExpr:
		return value.CaseName, value.Bindings, value.HasPayload
	case *frontend.FieldAccessExpr:
		return value.Field, nil, true
	}
	return "", nil, false
}

// guardedSumStructV16 is a struct whose owners are owned slices and guarded
// heap enum fields (v13 slice payloads or v14 flat struct payloads). The
// struct itself carries no guard; each enum field's own tag decides which of
// its payload leaves a drop or a field replacement releases.
func guardedSumStructV16(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeStruct || stringAggregateContainsV7(name, types) {
		return false
	}
	sums := 0
	for _, field := range info.Fields {
		switch {
		case ownedAllocationSliceType(field.TypeName):
		case guardedOwnedSliceEnumV13(field.TypeName, types) ||
			guardedStructPayloadEnumV14(field.TypeName, types):
			sums++
		case enumFieldScalarTypeV13(field.TypeName, types):
		default:
			return false
		}
	}
	_, supported := OwnedReleaseGuardedLeavesV2(name, types)
	return sums != 0 && supported
}

// GuardedSumStructV16 reports guardedSumStructV16.
func GuardedSumStructV16(name string, types map[string]*TypeInfo) bool {
	return guardedSumStructV16(name, types)
}

// guardedSumStructLocalV16 admits an explicit-v2 local of a
// guardedSumStructV16 type born from a direct struct literal, when every
// write to it in the function is a proved guarded field replacement.
// consumes reports whether the call takes its argument at index by consume;
// it reports true when the callee is unknown.
func guardedSumStructLocalV16(
	decl *frontend.FuncDecl, local string, name string, value frontend.Expr,
	types map[string]*TypeInfo, consumes func(*frontend.CallExpr, int) bool,
) bool {
	if _, literal := value.(*frontend.StructLitExpr); !literal || decl == nil {
		return false
	}
	use := guardedSumStructUseV16{local: local, name: name, types: types, consumes: consumes}
	return guardedSumStructV16(name, types) &&
		guardedSumStructWritesV16(decl.Body, local, name, types, true, use)
}

// guardedSumStructLocalV15 is guardedSumStructLocalV16 widened to the v15
// struct, whose guarded enum fields may hold owned String leaves, and to a
// replacement by a checked call that returns a fresh owned enum value.
func guardedSumStructLocalV15(
	decl *frontend.FuncDecl, local string, name string, value frontend.Expr,
	types map[string]*TypeInfo, consumes func(*frontend.CallExpr, int) bool,
	call func(frontend.Expr, string) bool,
) bool {
	if _, literal := value.(*frontend.StructLitExpr); !literal || decl == nil ||
		!aggregateOverwriteStructV15(name, types) {
		return false
	}
	use := guardedSumStructUseV16{
		local: local, name: name, types: types, consumes: consumes,
		call: orderedCallReplacementV16(value, name, types, decl.Body, local, call),
	}
	return guardedSumStructWritesV16(decl.Body, local, name, types, true, use)
}

// guardedSumStructUseV16 names the local whose reads the proof checks.
type guardedSumStructUseV16 struct {
	local    string
	name     string
	types    map[string]*TypeInfo
	consumes func(*frontend.CallExpr, int) bool
	// call admits a v15 replacement by a checked owned-result call.
	call func(frontend.Expr, string) bool
}

// guardedEnumFieldTypeV16 reports a guarded enum field type of the proof.
func (u guardedSumStructUseV16) guardedEnumFieldTypeV16(typeName string) bool {
	return guardedOwnedSliceEnumV13(typeName, u.types) ||
		guardedStructPayloadEnumV14(typeName, u.types) ||
		u.call != nil && aggregateOverwriteEnumV15(typeName, u.types)
}

// guardedFieldV16 reports a direct field access on the local whose field
// is a guarded enum. Moving such a field out (a consume argument, a struct
// literal field or an enum payload) is a transfer this proof does not cover.
func (u guardedSumStructUseV16) guardedFieldV16(expr frontend.Expr) bool {
	access, field := expr.(*frontend.FieldAccessExpr)
	if !field {
		return false
	}
	base, named := access.Base.(*frontend.IdentExpr)
	if !named || base.Name != u.local || u.types[u.name] == nil {
		return false
	}
	info, found := u.types[u.name].FieldMap[access.Field]
	return found && u.guardedEnumFieldTypeV16(info.TypeName)
}

// guardedSumStructWritesV16 proves the writes to a guarded sum struct local.
// The whole local is never reassigned. A guarded enum field is replaced only
// on the straight-line path of the body or of a loop body, never under a
// branch or a match arm, and only by a case constructor of the field's enum
// or by a local. Other field writes keep the ordinary owned-slice rules.
// The local is read only through its fields: a whole-value read, such as a
// call argument or a return, is a transfer that this proof does not cover.
func guardedSumStructWritesV16(
	body []frontend.Stmt, local string, name string, types map[string]*TypeInfo,
	straight bool, use guardedSumStructUseV16,
) bool {
	for _, stmt := range body {
		for _, read := range collectionStmtReadsV1(stmt) {
			if guardedSumStructWholeUseV16(read, use) {
				return false
			}
		}
		ok := true
		switch value := stmt.(type) {
		case *frontend.AssignStmt:
			ok = guardedSumStructAssignV16(value, local, name, types, straight, use)
		case *frontend.IfStmt:
			ok = guardedSumStructWritesV16(value.Then, local, name, types, false, use) &&
				guardedSumStructWritesV16(value.Else, local, name, types, false, use)
		case *frontend.IfLetStmt:
			ok = guardedSumStructWritesV16(value.Then, local, name, types, false, use) &&
				guardedSumStructWritesV16(value.Else, local, name, types, false, use)
		case *frontend.WhileStmt:
			ok = guardedSumStructWritesV16(value.Body, local, name, types, straight, use)
		case *frontend.ForRangeStmt:
			ok = guardedSumStructWritesV16(value.Body, local, name, types, false, use)
		case *frontend.DeferStmt:
			ok = guardedSumStructWritesV16(value.Body, local, name, types, false, use)
		case *frontend.UnsafeStmt:
			// An unsafe block runs once in order, so it keeps the path.
			ok = guardedSumStructWritesV16(value.Body, local, name, types, straight, use)
		case *frontend.IslandStmt:
			ok = guardedSumStructWritesV16(value.Body, local, name, types, false, use)
		case *frontend.MatchStmt:
			for _, arm := range value.Cases {
				ok = ok && guardedSumStructWritesV16(arm.Body, local, name, types, false, use)
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func guardedSumStructAssignV16(
	stmt *frontend.AssignStmt, local string, name string, types map[string]*TypeInfo,
	straight bool, use guardedSumStructUseV16,
) bool {
	switch target := stmt.Target.(type) {
	case *frontend.IdentExpr:
		return target.Name != local
	case *frontend.FieldAccessExpr:
		base, named := target.Base.(*frontend.IdentExpr)
		if !named || base.Name != local {
			return true
		}
		field, found := types[name].FieldMap[target.Field]
		if !found {
			return false
		}
		if !use.guardedEnumFieldTypeV16(field.TypeName) {
			return true
		}
		return straight && stmt.CompoundValue == nil &&
			(guardedSumStructReplacementV16(stmt.Value, field.TypeName, types) ||
				use.call != nil && use.call(stmt.Value, field.TypeName))
	}
	return true
}

// guardedSumStructReplacementV16 is a case constructor of the field's enum,
// a payload-less case, or a local value.
func guardedSumStructReplacementV16(
	value frontend.Expr, enum string, types map[string]*TypeInfo,
) bool {
	switch expr := value.(type) {
	case *frontend.IdentExpr:
		return true
	case *frontend.FieldAccessExpr:
		return expr.EnumType == enum
	case *frontend.CallExpr:
		_, found := enumCaseForConstructorV1(expr, types[enum])
		return found
	}
	return false
}

// guardedSumStructWholeUseV16 reports a read of the whole local in expr, or
// a move of one of its guarded enum fields. A field access on the local
// reads only that field; any other mention, or an expression form this walk
// does not know, counts as a whole-value read.
func guardedSumStructWholeUseV16(expr frontend.Expr, use guardedSumStructUseV16) bool {
	local := use.local
	whole := func(items ...frontend.Expr) bool {
		for _, item := range items {
			if guardedSumStructWholeUseV16(item, use) {
				return true
			}
		}
		return false
	}
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.IdentExpr:
		return value.Name == local
	case *frontend.FieldAccessExpr:
		if base, named := value.Base.(*frontend.IdentExpr); named && base.Name == local {
			return false
		}
		return whole(value.Base)
	case *frontend.IndexExpr:
		return whole(value.Base, value.Index)
	case *frontend.BinaryExpr:
		return whole(value.Left, value.Right)
	case *frontend.UnaryExpr:
		return whole(value.X)
	case *frontend.CallExpr:
		head, _, _ := strings.Cut(value.Name, ".")
		if head == local {
			return true
		}
		for index, arg := range value.Args {
			if use.guardedFieldV16(arg) && (use.consumes == nil || use.consumes(value, index)) {
				return true
			}
		}
		return whole(value.Args...)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if use.guardedFieldV16(field.Value) || whole(field.Value) {
				return true
			}
		}
		return false
	}
	return collectionExprMentionsV1(expr, map[string]bool{local: true})
}

// consumesArgumentV16 reports whether call takes the argument at index by
// consume. An unresolved callee, such as an enum case constructor or a
// closure local, counts as consuming.
func (s *releaseDataflowBoundaryV1) consumesArgumentV16(
	call *frontend.CallExpr, index int,
) bool {
	if s == nil || call == nil || s.locals[call.Name] {
		return true
	}
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	if err != nil {
		return true
	}
	sig, found := s.funcs[name]
	return !found || semanticStringAt(sig.ParamOwnership, index) == "consume"
}

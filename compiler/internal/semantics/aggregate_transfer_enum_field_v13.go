package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// The v13 enum-field transfer admits three exact explicit-v2 frame shapes to
// the canonical release dataflow. Each one is closed: every owner is born
// fresh in the frame or arrives through one parameter, and each owner has one
// exit. Anything else keeps the aggregate-transfer quarantine.
//
//   - An inout writeback callee: one inout parameter of a guarded heap enum
//     whose owners all sit in one case, straight-line fresh replacements in
//     that case, then a scalar return.
//   - A consume callee: one consumed struct with a guarded heap enum field,
//     read by one scalar return, or by one closed match on the field whose
//     arms each make one scalar return (the v15 proof in guarded_sum_v15.go).
//   - A caller frame: fresh enum and struct owners, then one scalar return
//     whose single call hands each owner to one of the callees above.

// enumFieldAggregateTransferV13 reports whether one explicit-v2 frame has
// one of the three exact shapes. decls resolves callees for a caller frame.
func enumFieldAggregateTransferV13(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
	decls map[string]semanticInterproceduralFunction,
) bool {
	if _, proved := inoutGuardedEnumCalleeV13(fn, sig, funcs, types, module, imports); proved {
		return true
	}
	if _, proved := guardedStructConsumeCalleeDeclV13(fn, sig, types, module, imports); proved {
		return true
	}
	return enumFieldTransferCallerV13(fn, sig, funcs, types, module, imports,
		func(name string) (semanticInterproceduralFunction, bool) {
			callee, declared := decls[name]
			return callee, declared
		})
}

// enumFieldDeclLookupV13 resolves the declaration of a callee by its full
// name for a caller frame.
type enumFieldDeclLookupV13 func(name string) (semanticInterproceduralFunction, bool)

// enumFieldProgramDeclsV13 is the declaration table of a checked program,
// built when a caller proof first asks for a callee. Most frames are refused
// before they reach their call, so most programs never build it. A program
// that repeats a function name declares nothing.
type enumFieldProgramDeclsV13 struct {
	program *CheckedProgram
	built   bool
	byName  map[string]semanticInterproceduralFunction
}

// unique reports whether every function name of the program is declared once.
func (d *enumFieldProgramDeclsV13) unique() bool {
	if !d.built {
		d.built = true
		byName := make(map[string]semanticInterproceduralFunction, len(d.program.Funcs))
		for index := range d.program.Funcs {
			fn := &d.program.Funcs[index]
			if _, duplicate := byName[fn.Name]; duplicate {
				return false
			}
			byName[fn.Name] = semanticInterproceduralFunction{
				fn: fn.Decl, module: fn.Module, imports: fn.Imports,
			}
		}
		d.byName = byName
	}
	return d.byName != nil
}

func (d *enumFieldProgramDeclsV13) lookup(name string) (semanticInterproceduralFunction, bool) {
	if !d.unique() {
		return semanticInterproceduralFunction{}, false
	}
	callee, declared := d.byName[name]
	return callee, declared
}

// GuardedStructConsumeCalleeV13 returns the consumed parameter of a checked
// explicit-v2 callee that holds a struct with a guarded heap enum field.
func GuardedStructConsumeCalleeV13(
	fn CheckedFunc, sig FuncSig, types map[string]*TypeInfo,
) (int, bool) {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 {
		return 0, false
	}
	return guardedStructConsumeCalleeDeclV13(fn.Decl, sig, types, fn.Module, fn.Imports)
}

// EnumFieldTransferCallerV13 reports whether a checked explicit-v2 frame is
// a proved v13 caller: fresh enum and struct owners handed to one callee.
func EnumFieldTransferCallerV13(program *CheckedProgram, name string) bool {
	if program == nil {
		return false
	}
	// With a repeated name any function of that name may stand for the
	// caller: the answer is false either way, through the table below.
	var caller *CheckedFunc
	for index := range program.Funcs {
		if program.Funcs[index].Name == name {
			caller = &program.Funcs[index]
			break
		}
	}
	if caller == nil || !caller.ExplicitMemoryRuntimeV2 || !caller.CanonicalAggregateReleaseV1 {
		return false
	}
	decls := enumFieldProgramDeclsV13{program: program}
	return enumFieldTransferCallerV13(caller.Decl, program.FuncSigs[name], program.FuncSigs,
		program.Types, caller.Module, caller.Imports, decls.lookup) && decls.unique()
}

// CheckedInoutGuardedEnumWritebackV13 returns the inout parameter through
// which a checked explicit-v2 callee writes back a guarded heap enum.
func CheckedInoutGuardedEnumWritebackV13(
	fn CheckedFunc, funcs map[string]FuncSig, types map[string]*TypeInfo,
) (int, bool) {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 {
		return 0, false
	}
	return inoutGuardedEnumCalleeV13(fn.Decl, funcs[fn.Name], funcs, types, fn.Module, fn.Imports)
}

// InoutGuardedEnumWritebackV13 reports whether a checked explicit-v2 callee
// writes back a guarded heap enum through parameter index.
func InoutGuardedEnumWritebackV13(program *CheckedProgram, name string, index int) bool {
	if program == nil {
		return false
	}
	for _, fn := range program.Funcs {
		if fn.Name != name || !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 {
			continue
		}
		got, proved := inoutGuardedEnumCalleeV13(fn.Decl, program.FuncSigs[name],
			program.FuncSigs, program.Types, fn.Module, fn.Imports)
		return proved && got == index
	}
	return false
}

// bindInoutGuardedEnumDescriptorsV13 gives each proved inout enum parameter
// the enum's own release root, so caller and callee name one writeback claim.
func bindInoutGuardedEnumDescriptorsV13(checked *CheckedProgram) error {
	if checked == nil {
		return nil
	}
	var roots map[string]*releasecontract.ReleaseDescriptorRefV1
	for _, fn := range checked.Funcs {
		if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 {
			continue
		}
		sig := checked.FuncSigs[fn.Name]
		index, proved := inoutGuardedEnumCalleeV13(
			fn.Decl, sig, checked.FuncSigs, checked.Types, fn.Module, fn.Imports,
		)
		if !proved {
			continue
		}
		if roots == nil {
			derived, _, err := deriveSemanticAggregateDescriptorsV1(
				checked.Types, checkedProgramUsesCanonicalReleaseV1(checked),
			)
			if err != nil {
				return err
			}
			roots = derived
		}
		root := roots[sig.ParamTypes[index]]
		if root == nil || root.Kind != releasecontract.DescriptorRefConcrete {
			continue
		}
		refs := cloneSemanticReleaseRefs(sig.ParamReleaseDescriptors, len(sig.ParamTypes))
		if refs[index] != nil {
			continue
		}
		refs[index] = cloneSemanticReleaseRef(root)
		sig.ParamReleaseDescriptors = refs
		checked.FuncSigs[fn.Name] = sig
	}
	return nil
}

func inoutGuardedEnumCalleeV13(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
) (int, bool) {
	if fn == nil || !enumFieldScalarFrameV13(sig, types) || len(fn.Params) != len(sig.ParamTypes) {
		return 0, false
	}
	index := -1
	for position, param := range fn.Params {
		switch {
		case param.Ownership == "inout" && index < 0 &&
			(guardedOwnedSliceEnumV13(sig.ParamTypes[position], types) ||
				guardedStructPayloadEnumV14(sig.ParamTypes[position], types)):
			index = position
		case param.Ownership == "" && enumFieldScalarTypeV13(sig.ParamTypes[position], types):
		default:
			return 0, false
		}
	}
	if index < 0 || !InoutOwnedReleaseWritebackV1(sig, index) || len(fn.Body) < 2 {
		return 0, false
	}
	// Every replacement builds the one case that holds all of the enum's
	// owners, so the caller's writeback lands on the exact leaves it lent.
	name, enumType := fn.Params[index].Name, sig.ParamTypes[index]
	written := inoutGuardedEnumOwnerCaseV13(enumType, types)
	for position, stmt := range fn.Body {
		if position == len(fn.Body)-1 {
			ret, terminal := stmt.(*frontend.ReturnStmt)
			return index, terminal && enumFieldScalarReadV13(ret.Value, map[string]bool{name: true})
		}
		assign, assignment := stmt.(*frontend.AssignStmt)
		if !assignment || assign.CompoundValue != nil || written == "" {
			return 0, false
		}
		target, direct := assign.Target.(*frontend.IdentExpr)
		call, constructed := assign.Value.(*frontend.CallExpr)
		if !direct || target.Name != name || !constructed ||
			call.Name[strings.LastIndex(call.Name, ".")+1:] != written ||
			!freshGuardedEnumConstructorV13(assign.Value, enumType, funcs, types, module, imports) {
			return 0, false
		}
	}
	return 0, false
}

// inoutGuardedEnumOwnerCaseV13 names the one case of a guarded heap enum that
// holds every owned payload, or "" when owners span cases or none exist.
func inoutGuardedEnumOwnerCaseV13(enumType string, types map[string]*TypeInfo) string {
	info := types[enumType]
	if info == nil {
		return ""
	}
	owner := ""
	for _, variant := range info.EnumCases {
		for _, payload := range variant.PayloadTypes {
			if !guardedEnumPayloadOwnsV14(payload, types) {
				continue
			}
			if owner != "" && owner != variant.Name {
				return ""
			}
			owner = variant.Name
		}
	}
	return owner
}

func guardedStructConsumeCalleeDeclV13(
	fn *frontend.FuncDecl, sig FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
) (int, bool) {
	if fn == nil || !enumFieldScalarFrameV13(sig, types) || len(fn.Params) != 1 ||
		len(sig.ParamTypes) != 1 || len(fn.Body) != 1 {
		return 0, false
	}
	param, typeName := fn.Params[0], sig.ParamTypes[0]
	if param.Ownership != "consume" || !guardedEnumStructV13(typeName, types) {
		return 0, false
	}
	if match, matched := fn.Body[0].(*frontend.MatchStmt); matched {
		return 0, guardedStructMatchConsumeV15(match, param.Name, typeName, types, module, imports)
	}
	ret, terminal := fn.Body[0].(*frontend.ReturnStmt)
	return 0, terminal && enumFieldScalarReadV13(ret.Value, map[string]bool{param.Name: true})
}

type enumFieldOwnerV13 struct {
	typeName string
	enum     bool
	mutable  bool
	used     bool
}

func enumFieldTransferCallerV13(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
	decls enumFieldDeclLookupV13,
) bool {
	if fn == nil || !enumFieldScalarFrameV13(sig, types) || len(fn.Params) != len(sig.ParamTypes) ||
		len(fn.Body) < 2 {
		return false
	}
	names := map[string]bool{}
	for index, param := range fn.Params {
		if param.Ownership != "" || !enumFieldScalarTypeV13(sig.ParamTypes[index], types) {
			return false
		}
		names[param.Name] = true
	}
	owners := map[string]*enumFieldOwnerV13{}
	for _, stmt := range fn.Body[:len(fn.Body)-1] {
		let, local := stmt.(*frontend.LetStmt)
		if !local || let.Const || let.Type.Name == "" || names[let.Name] {
			return false
		}
		names[let.Name] = true
		typeName, err := resolveTypeName(&let.Type, module, imports)
		if err != nil {
			return false
		}
		switch {
		case guardedOwnedSliceEnumV13(typeName, types):
			if !freshGuardedEnumConstructorV13(let.Value, typeName, funcs, types, module, imports) {
				return false
			}
			owners[let.Name] = &enumFieldOwnerV13{typeName, true, let.Mutable, false}
		case guardedEnumStructV13(typeName, types):
			if let.Mutable || !freshGuardedEnumStructV13(
				let.Value, typeName, owners, funcs, types, module, imports,
			) {
				return false
			}
			owners[let.Name] = &enumFieldOwnerV13{typeName, false, false, false}
		default:
			return false
		}
	}
	ret, terminal := fn.Body[len(fn.Body)-1].(*frontend.ReturnStmt)
	if !terminal || len(owners) == 0 {
		return false
	}
	call, exact := enumFieldReturnCallV13(ret.Value, owners)
	if !exact || !enumFieldCalleeHandoffV13(call, owners, funcs, types, module, imports, decls) {
		return false
	}
	for _, owner := range owners {
		if !owner.used {
			return false
		}
	}
	return true
}

// enumFieldReturnCallV13 finds the one call in a scalar return expression.
// Every other leaf is a literal or a scalar parameter; no owner is read.
func enumFieldReturnCallV13(
	expr frontend.Expr, owners map[string]*enumFieldOwnerV13,
) (*frontend.CallExpr, bool) {
	var found *frontend.CallExpr
	var walk func(frontend.Expr) bool
	walk = func(expr frontend.Expr) bool {
		switch value := expr.(type) {
		case *frontend.CallExpr:
			if found != nil {
				return false
			}
			found = value
			return true
		case *frontend.BinaryExpr:
			if value.Op != frontend.TokenPlus && value.Op != frontend.TokenMinus {
				return false
			}
			return walk(value.Left) && walk(value.Right)
		case *frontend.NumberExpr:
			return true
		case *frontend.IdentExpr:
			return owners[value.Name] == nil
		}
		return false
	}
	if !walk(expr) || found == nil {
		return nil, false
	}
	return found, true
}

func enumFieldCalleeHandoffV13(
	call *frontend.CallExpr, owners map[string]*enumFieldOwnerV13,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, decls enumFieldDeclLookupV13,
) bool {
	if call == nil || len(call.TypeArgs) != 0 {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[name]
	callee, declared := decls(name)
	if err != nil || !found || !declared || callee.fn == nil || callee.interfaceModule ||
		len(call.Args) != len(sig.ParamTypes) {
		return false
	}
	ownedIndex, proved := inoutGuardedEnumCalleeV13(
		callee.fn, sig, funcs, types, callee.module, callee.imports,
	)
	inout := proved
	if !proved {
		ownedIndex, proved = guardedStructConsumeCalleeDeclV13(
			callee.fn, sig, types, callee.module, callee.imports,
		)
	}
	if !proved {
		return false
	}
	for index, arg := range call.Args {
		ident, direct := arg.(*frontend.IdentExpr)
		if index != ownedIndex {
			if !enumFieldScalarReadV13(arg, enumFieldOwnerNamesV13(owners)) {
				return false
			}
			continue
		}
		if !direct {
			return false
		}
		owner := owners[ident.Name]
		if owner == nil || owner.used || owner.typeName != sig.ParamTypes[index] ||
			owner.enum != inout || inout && !owner.mutable {
			return false
		}
		owner.used = true
	}
	return true
}

func freshGuardedEnumStructV13(
	expr frontend.Expr, typeName string, owners map[string]*enumFieldOwnerV13,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string,
) bool {
	lit, direct := expr.(*frontend.StructLitExpr)
	info := types[typeName]
	if !direct || lit == nil || info == nil || len(lit.Fields) != len(info.Fields) {
		return false
	}
	resolved, err := resolveTypeName(&lit.Type, module, imports)
	if err != nil || resolved != typeName {
		return false
	}
	seen := map[string]bool{}
	for _, init := range lit.Fields {
		field, found := info.FieldMap[init.Name]
		if !found || seen[init.Name] {
			return false
		}
		seen[init.Name] = true
		switch {
		case ownedAllocationSliceType(field.TypeName):
			if !freshOwnedSliceV13(init.Value, field.TypeName, funcs, types, module, imports) {
				return false
			}
		case guardedOwnedSliceEnumV13(field.TypeName, types):
			ident, named := init.Value.(*frontend.IdentExpr)
			if !named {
				return false
			}
			owner := owners[ident.Name]
			if owner == nil || !owner.enum || owner.used || owner.mutable ||
				owner.typeName != field.TypeName {
				return false
			}
			owner.used = true
		default:
			if !enumFieldLiteralV13(init.Value) {
				return false
			}
		}
	}
	return true
}

func freshGuardedEnumConstructorV13(
	expr frontend.Expr, enumType string, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || !heapEnumCaseConstructorV10c(call, enumType, types, module, imports) {
		return false
	}
	variant := types[enumType].CaseMap[call.Name[strings.LastIndex(call.Name, ".")+1:]]
	for index, arg := range call.Args {
		payload := variant.PayloadTypes[index]
		if ownedAllocationSliceType(payload) {
			if !freshOwnedSliceV13(arg, payload, funcs, types, module, imports) {
				return false
			}
		} else if guardedFlatSliceStructV14(payload, types) {
			if !freshGuardedEnumStructV13(arg, payload, nil, funcs, types, module, imports) {
				return false
			}
		} else if !enumFieldLiteralV13(arg) {
			return false
		}
	}
	return true
}

// GuardedOwnedSliceEnumV13 reports whether name is an enum whose owners are
// only direct owned slice payloads, each guarded by the enum's own tag.
func GuardedOwnedSliceEnumV13(name string, types map[string]*TypeInfo) bool {
	return guardedOwnedSliceEnumV13(name, types)
}

// guardedOwnedSliceEnumV13 is an enum whose owners are only direct owned
// slice payloads, each guarded by the enum's own tag.
func guardedOwnedSliceEnumV13(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum || stringAggregateContainsV7(name, types) {
		return false
	}
	for _, variant := range info.EnumCases {
		for _, payload := range variant.PayloadTypes {
			if !ownedAllocationSliceType(payload) && !enumFieldScalarTypeV13(payload, types) {
				return false
			}
		}
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if !ownedAllocationSliceType(leaf.TypeName) || len(leaf.Guards) != 1 ||
			leaf.Guards[0].Path != "" || strings.Count(leaf.Path, ".") != 1 {
			return false
		}
	}
	return true
}

// guardedEnumStructV13 is a struct of owned slices, scalars and at least one
// guardedOwnedSliceEnumV13 field. Nested structs keep their boundary.
func guardedEnumStructV13(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeStruct || stringAggregateContainsV7(name, types) {
		return false
	}
	enumFields := 0
	for _, field := range info.Fields {
		switch {
		case ownedAllocationSliceType(field.TypeName):
		case guardedOwnedSliceEnumV13(field.TypeName, types):
			enumFields++
		case enumFieldScalarTypeV13(field.TypeName, types):
		default:
			return false
		}
	}
	_, supported := OwnedReleaseGuardedLeavesV2(name, types)
	return enumFields != 0 && supported
}

func enumFieldScalarFrameV13(sig FuncSig, types map[string]*TypeInfo) bool {
	if sig.Async || sig.Generic || sig.ThrowsType != "" || !sig.ReleaseContractLocal ||
		sig.ReturnOwnership == "borrow" || !enumFieldScalarTypeV13(sig.ReturnType, types) {
		return false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "borrow" {
			return false
		}
	}
	return true
}

func enumFieldScalarTypeV13(name string, types map[string]*TypeInfo) bool {
	if name == "" || name == "island" || name == "str" || ownedAllocationSliceType(name) {
		return false
	}
	if info := types[name]; info != nil {
		switch info.Kind {
		case TypeI32, TypeI64, TypeU8, TypeU16, TypeU32, TypeBool:
		default:
			return false
		}
	}
	return !semanticTypeNeedsReleaseLifecycleV1(name, types) &&
		!typeContainsOwnedAllocationSlice(name, types, nil) &&
		!typeMayContainRegion(name, types) && !typeMayContainPtr(name, types)
}

// enumFieldScalarReadV13 is a plain scalar read. Owner names may only be
// read through a field or a length, never as a whole value.
func enumFieldScalarReadV13(expr frontend.Expr, owners map[string]bool) bool {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return !owners[value.Name]
	case *frontend.NumberExpr, *frontend.BoolLitExpr:
		return true
	case *frontend.BinaryExpr:
		return value.Op != frontend.TokenAmpAmp && value.Op != frontend.TokenPipePipe &&
			enumFieldScalarReadV13(value.Left, owners) &&
			enumFieldScalarReadV13(value.Right, owners)
	case *frontend.FieldAccessExpr:
		return value.Field == "len" && enumFieldPathV13(value.Base)
	}
	return false
}

func enumFieldPathV13(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return true
	case *frontend.FieldAccessExpr:
		return value.EnumType == "" && enumFieldPathV13(value.Base)
	}
	return false
}

// freshOwnedSliceV13 is a fresh non-throwing owned slice: a core.make_*
// birth with scalar length arguments, or a checked fresh producer call.
func freshOwnedSliceV13(
	expr frontend.Expr, typeName string, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || call == nil {
		return false
	}
	name := call.Name
	if resolved, ok := ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	if strings.HasPrefix(name, "core.make_") {
		if !ownedAllocationSliceFieldBirthCallV1(call, typeName) || len(call.TypeArgs) != 0 {
			return false
		}
		for _, arg := range call.Args {
			if !enumFieldScalarReadV13(arg, nil) {
				return false
			}
		}
		return true
	}
	return borrowArgProducerV2(expr, typeName, funcs, types, module, imports)
}

func enumFieldLiteralV13(expr frontend.Expr) bool {
	switch expr.(type) {
	case *frontend.NumberExpr, *frontend.BoolLitExpr:
		return true
	}
	return false
}

func enumFieldOwnerNamesV13(owners map[string]*enumFieldOwnerV13) map[string]bool {
	names := make(map[string]bool, len(owners))
	for name := range owners {
		names[name] = true
	}
	return names
}

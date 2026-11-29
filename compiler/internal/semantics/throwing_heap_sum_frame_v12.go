package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// Stage flat heap-sum leaves before a later throwing leaf. Each generated
// local uses the ordinary owner checker and cleanup plan. The sum commits only
// after every required leaf exists, so a throw keeps the old frame and releases
// each staged owner through its normal lexical error edge.
func prepareThrowingHeapSumFramesV12(
	world *module.World, types map[string]*TypeInfo, opt *CheckOptions,
) (*module.World, error) {
	if world == nil || !opt.ExplicitMemoryRuntimeV2 ||
		!opt.CanonicalAggregateReleaseV1 {
		return world, nil
	}
	functions := map[string]*frontend.FuncDecl{}
	signatures := map[string]FuncSig{}
	parameters := map[string][]throwingHeapSumParamV12{}
	contexts := map[string]throwingHeapSumFunctionContextV12{}
	for _, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		for _, fn := range file.Funcs {
			name := checkedFuncFullName(file.Module, fn)
			result, _ := resolveTypeName(&fn.ReturnType, file.Module, imports)
			throws, _ := resolveTypeName(&fn.Throws, file.Module, imports)
			sig, err := buildDeclaredFuncSig(name, funcSigSpec{
				ReturnType: result, ReturnOwnership: fn.ReturnOwnership,
				ThrowsType:        throws,
				ReturnRegionParam: regionNone, ReturnResourceParam: regionNone,
			}, types)
			if err != nil {
				return nil, err
			}
			params := make([]throwingHeapSumParamV12, 0, len(fn.Params))
			for index := range fn.Params {
				param := &fn.Params[index]
				typeName, err := resolveTypeName(&param.Type, file.Module, imports)
				if err != nil {
					return nil, err
				}
				params = append(params, throwingHeapSumParamV12{
					typeName: typeName, ownership: param.Ownership,
				})
			}
			functions[name], signatures[name], parameters[name] = fn, sig, params
			contexts[name] = throwingHeapSumFunctionContextV12{
				module: file.Module, imports: imports,
			}
		}
	}

	result := *world
	result.Files = append([]*frontend.FileAST(nil), world.Files...)
	result.ByModule = make(map[string]*frontend.FileAST, len(world.ByModule))
	for name, file := range world.ByModule {
		result.ByModule[name] = file
	}
	changed := false
	frames := map[string]bool{}
	for fileIndex, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		fileCopy := *file
		fileCopy.Funcs = append([]*frontend.FuncDecl(nil), file.Funcs...)
		for functionIndex, fn := range file.Funcs {
			stage := throwingHeapSumStageV12{
				types: types, module: file.Module, imports: imports,
				functions: functions, signatures: signatures, parameters: parameters,
				contexts: contexts,
				locals:   map[string]string{},
			}
			for _, param := range fn.Params {
				stage.locals[param.Name], _ = resolveTypeName(
					&param.Type, file.Module, imports,
				)
			}
			body, err := stage.block(fn.Body)
			if err != nil {
				return nil, err
			}
			if stage.sequence == 0 {
				continue
			}
			if fn.Async || fn.Closure || fn.Public || fn.ExportName != "" ||
				len(fn.TypeParams) != 0 || fn.ExtensionOf != "" {
				return nil, throwingHeapSumErrorV12(fn.Pos,
					"requires a private synchronous non-generic frame")
			}
			clone := *fn
			clone.Body = body
			fileCopy.Funcs[functionIndex] = &clone
			changed = true
			frames[checkedFuncFullName(file.Module, fn)] = true
		}
		result.Files[fileIndex] = &fileCopy
		result.ByModule[file.Module] = &fileCopy
	}
	if !changed {
		return world, nil
	}
	opt.CachedFunctions, opt.CachedFuncSigs = nil, nil
	opt.throwingHeapSumFramesV12 = frames
	return &result, nil
}

type throwingHeapSumParamV12 struct {
	typeName  string
	ownership string
}

type throwingHeapSumFunctionContextV12 struct {
	module  string
	imports map[string]string
}

type throwingHeapSumStageV12 struct {
	types      map[string]*TypeInfo
	module     string
	imports    map[string]string
	functions  map[string]*frontend.FuncDecl
	signatures map[string]FuncSig
	parameters map[string][]throwingHeapSumParamV12
	contexts   map[string]throwingHeapSumFunctionContextV12
	locals     map[string]string
	sequence   int
}

func throwingHeapSumErrorV12(at frontend.Position, message string) error {
	return ownershipDiagnosticf(at, "throwing heap sum frame V12: %s", message)
}

func (s *throwingHeapSumStageV12) block(
	body []frontend.Stmt,
) ([]frontend.Stmt, error) {
	out := make([]frontend.Stmt, 0, len(body))
	for _, raw := range body {
		var prefix []frontend.Stmt
		var err error
		staged := raw
		switch stmt := raw.(type) {
		case *frontend.LetStmt:
			clone := *stmt
			name, _ := resolveTypeName(&stmt.Type, s.module, s.imports)
			clone.Value, prefix, err = s.frame(stmt.Value, name, false)
			s.locals[stmt.Name] = name
			staged = &clone
		case *frontend.AssignStmt:
			clone := *stmt
			if target, named := stmt.Target.(*frontend.IdentExpr); named {
				clone.Value, prefix, err = s.frame(
					stmt.Value, s.locals[target.Name], true,
				)
			}
			staged = &clone
		case *frontend.IfStmt:
			clone := *stmt
			clone.Then, err = s.scopedBlock(stmt.Then, nil)
			if err == nil {
				clone.Else, err = s.scopedBlock(stmt.Else, nil)
			}
			staged = &clone
		case *frontend.IfLetStmt:
			clone := *stmt
			binding := map[string]string{}
			if name := s.expressionType(stmt.Value); name != "" {
				if elem, optional := optionalElemName(name); optional {
					binding[stmt.Name] = elem
				}
			}
			clone.Then, err = s.scopedBlock(stmt.Then, binding)
			if err == nil {
				clone.Else, err = s.scopedBlock(stmt.Else, nil)
			}
			staged = &clone
		case *frontend.WhileStmt:
			clone := *stmt
			clone.Body, err = s.scopedBlock(stmt.Body, nil)
			staged = &clone
		case *frontend.ForRangeStmt:
			clone := *stmt
			clone.Body, err = s.scopedBlock(stmt.Body, nil)
			staged = &clone
		case *frontend.UnsafeStmt:
			clone := *stmt
			clone.Body, err = s.scopedBlock(stmt.Body, nil)
			staged = &clone
		case *frontend.IslandStmt:
			clone := *stmt
			clone.Body, err = s.scopedBlock(stmt.Body, nil)
			staged = &clone
		case *frontend.MatchStmt:
			clone := *stmt
			clone.Cases = append([]frontend.MatchCase(nil), stmt.Cases...)
			for index, arm := range stmt.Cases {
				clone.Cases[index].Body, err = s.scopedBlock(arm.Body, nil)
				if err != nil {
					break
				}
			}
			staged = &clone
		case *frontend.ReturnStmt:
			clone := *stmt
			if !s.consumeArgTemporaryRouteV13(stmt.Value) {
				clone.Value, _, err = s.anchorConsumeExpr(stmt.Value, &prefix)
			}
			staged = &clone
		}
		if err != nil {
			return nil, err
		}
		out = append(out, prefix...)
		out = append(out, staged)
	}
	return out, nil
}

func (s *throwingHeapSumStageV12) scopedBlock(
	body []frontend.Stmt, bindings map[string]string,
) ([]frontend.Stmt, error) {
	outer := s.locals
	s.locals = make(map[string]string, len(outer)+len(bindings))
	for name, typeName := range outer {
		s.locals[name] = typeName
	}
	for name, typeName := range bindings {
		s.locals[name] = typeName
	}
	result, err := s.block(body)
	s.locals = outer
	return result, err
}

func (s *throwingHeapSumStageV12) frame(
	expr frontend.Expr, targetType string, replacement bool,
) (frontend.Expr, []frontend.Stmt, error) {
	if call, direct := expr.(*frontend.CallExpr); direct {
		return s.enumFrame(call, targetType, replacement)
	}
	if literal, direct := expr.(*frontend.StructLitExpr); direct {
		return s.optionalFrame(literal, targetType, replacement)
	}
	if catch, direct := expr.(*frontend.CatchExpr); direct && targetType == "str" {
		value, changed, err := s.ownedStringCatch(catch)
		if changed || err != nil {
			return value, nil, err
		}
	}
	return expr, nil, nil
}

func (s *throwingHeapSumStageV12) enumFrame(
	call *frontend.CallExpr, targetType string, replacement bool,
) (frontend.Expr, []frontend.Stmt, error) {
	name, variant, found, err := resolveEnumCaseConstructorCall(
		call, s.types, s.module, s.imports,
	)
	if err != nil || !found || name != targetType ||
		!heapEnumFrameTypeV10c(name, s.types) || len(call.Args) != len(variant.PayloadTypes) {
		return call, nil, nil
	}
	trigger, err := s.hasMidwayThrow(call.Args, variant.PayloadTypes)
	if err != nil || !trigger {
		return call, nil, err
	}
	if !throwingHeapSumEnumDirectV12(name, s.types) {
		return nil, nil, throwingHeapSumErrorV12(call.Pos(),
			"requires direct owner leaves or direct nested structs")
	}
	clone := *call
	clone.Args = append([]frontend.Expr(nil), call.Args...)
	var prefix []frontend.Stmt
	for index, arg := range call.Args {
		clone.Args[index], err = s.component(arg, variant.PayloadTypes[index], &prefix)
		if err != nil {
			return nil, nil, err
		}
	}
	if replacement {
		value, err := s.named(&clone, name, &prefix)
		return value, prefix, err
	}
	return &clone, prefix, nil
}

func throwingHeapSumEnumDirectV12(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum {
		return false
	}
	for _, variant := range info.EnumCases {
		for _, payload := range variant.PayloadTypes {
			if throwingHeapSumLeafV12(payload, types) ||
				throwingHeapSumNestedStructV12(payload, types, nil) {
				continue
			}
			if semanticTypeNeedsReleaseLifecycleV1(payload, types) {
				return false
			}
		}
	}
	return true
}

func (s *throwingHeapSumStageV12) optionalFrame(
	literal *frontend.StructLitExpr, targetType string, replacement bool,
) (frontend.Expr, []frontend.Stmt, error) {
	elem, optional := optionalElemName(targetType)
	name, err := resolveTypeName(&literal.Type, s.module, s.imports)
	info := s.types[name]
	if err != nil || !optional || elem != name || info == nil || info.Kind != TypeStruct ||
		!throwingHeapSumStructV12(info, s.types) {
		return literal, nil, nil
	}
	types := make([]string, 0, len(literal.Fields))
	values := make([]frontend.Expr, 0, len(literal.Fields))
	for _, field := range literal.Fields {
		declared, found := info.FieldMap[field.Name]
		if !found {
			return literal, nil, nil
		}
		types = append(types, declared.TypeName)
		values = append(values, field.Value)
	}
	trigger, err := s.hasMidwayThrow(values, types)
	if err != nil || !trigger {
		return literal, nil, err
	}
	clone := *literal
	clone.Fields = append([]frontend.StructFieldInit(nil), literal.Fields...)
	var prefix []frontend.Stmt
	for index, field := range literal.Fields {
		clone.Fields[index].Value, err = s.component(field.Value, types[index], &prefix)
		if err != nil {
			return nil, nil, err
		}
	}
	stagedType := name
	if replacement {
		// A replacement moves one complete optional root. The old root stays
		// live while the element is assembled in separate lexical owners.
		stagedType = targetType
	}
	value, err := s.named(&clone, stagedType, &prefix)
	return value, prefix, err
}

func throwingHeapSumStructV12(info *TypeInfo, types map[string]*TypeInfo) bool {
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	owners := 0
	for _, field := range info.Fields {
		if throwingHeapSumLeafV12(field.TypeName, types) {
			owners++
			continue
		}
		if semanticTypeNeedsReleaseLifecycleV1(field.TypeName, types) {
			return false
		}
	}
	return owners >= 2
}

func throwingHeapSumLeafV12(name string, types map[string]*TypeInfo) bool {
	return ownedAllocationSliceType(name) || ownedStringLeafV7(name, types)
}

func (s *throwingHeapSumStageV12) hasMidwayThrow(
	values []frontend.Expr, types []string,
) (bool, error) {
	if len(values) != len(types) {
		return false, nil
	}
	priorOwner := false
	trigger := false
	for index, value := range values {
		if !throwingHeapSumLeafV12(types[index], s.types) &&
			!throwingHeapSumNestedStructV12(types[index], s.types, nil) {
			continue
		}
		if _, tried := value.(*frontend.TryExpr); tried && priorOwner {
			if !s.ownedProducer(value, types[index]) {
				if s.releaseBearingErrorProducer(value) {
					return false, throwingHeapSumErrorV12(value.Pos(),
						"release-bearing errors require catch-path owner transport")
				}
				return false, throwingHeapSumErrorV12(value.Pos(),
					"requires a checked synchronous owned producer with read-only arguments")
			}
			trigger = true
		}
		if _, literal := value.(*frontend.StringLitExpr); !literal {
			priorOwner = true
		}
	}
	return trigger, nil
}

func (s *throwingHeapSumStageV12) component(
	expr frontend.Expr, name string, prefix *[]frontend.Stmt,
) (frontend.Expr, error) {
	if !throwingHeapSumLeafV12(name, s.types) {
		if throwingHeapSumNestedStructV12(name, s.types, nil) {
			literal, direct := expr.(*frontend.StructLitExpr)
			info := s.types[name]
			resolved, resolveErr := "", error(nil)
			if direct {
				resolved, resolveErr = resolveTypeName(&literal.Type, s.module, s.imports)
			}
			if !direct || resolveErr != nil || resolved != name || info == nil ||
				len(literal.Fields) != len(info.Fields) {
				return nil, throwingHeapSumErrorV12(expr.Pos(),
					"nested owners require an exact direct struct constructor")
			}
			clone := *literal
			clone.Fields = append([]frontend.StructFieldInit(nil), literal.Fields...)
			seen := map[string]bool{}
			for index, field := range literal.Fields {
				declared, found := info.FieldMap[field.Name]
				if !found || seen[field.Name] {
					return nil, throwingHeapSumErrorV12(expr.Pos(),
						"nested owners require every direct struct field exactly once")
				}
				seen[field.Name] = true
				clone.Fields[index].Value, resolveErr = s.component(
					field.Value, declared.TypeName, prefix,
				)
				if resolveErr != nil {
					return nil, resolveErr
				}
			}
			return s.named(&clone, name, prefix)
		}
		if semanticTypeNeedsReleaseLifecycleV1(name, s.types) {
			return nil, throwingHeapSumErrorV12(expr.Pos(),
				"requires direct owner leaves or direct nested structs")
		}
		if !OwnedSliceBranchPlainReadV2(expr) {
			return nil, throwingHeapSumErrorV12(expr.Pos(),
				"requires read-only scalar siblings")
		}
		return expr, nil
	}
	if _, named := expr.(*frontend.IdentExpr); named {
		return expr, nil
	}
	if _, literal := expr.(*frontend.StringLitExpr); literal &&
		ownedStringLeafV7(name, s.types) {
		return expr, nil
	}
	if !s.ownedProducer(expr, name) {
		return nil, throwingHeapSumErrorV12(expr.Pos(),
			"requires checked owned leaf producers")
	}
	return s.named(expr, name, prefix)
}

func throwingHeapSumNestedStructV12(
	name string, types map[string]*TypeInfo, active map[string]bool,
) bool {
	if active == nil {
		active = map[string]bool{}
	}
	info := types[name]
	if info == nil || info.Kind != TypeStruct || info.RuntimeOwned || active[name] {
		return false
	}
	active[name] = true
	defer delete(active, name)
	hasOwner := false
	for _, field := range info.Fields {
		if throwingHeapSumLeafV12(field.TypeName, types) {
			hasOwner = true
			continue
		}
		if throwingHeapSumNestedStructV12(field.TypeName, types, active) {
			hasOwner = true
			continue
		}
		if semanticTypeNeedsReleaseLifecycleV1(field.TypeName, types) {
			return false
		}
	}
	return hasOwner
}

// Hoist one direct throwing owner argument before a synchronous consume call.
// All siblings are reads, so the generated local preserves evaluation order.
func (s *throwingHeapSumStageV12) anchorConsumeExpr(
	expr frontend.Expr, prefix *[]frontend.Stmt,
) (frontend.Expr, bool, error) {
	switch value := expr.(type) {
	case *frontend.BinaryExpr:
		left, changed, err := s.anchorConsumeExpr(value.Left, prefix)
		if err != nil {
			return nil, false, err
		}
		if changed {
			if !OwnedSliceBranchPlainReadV2(value.Right) {
				return nil, false, throwingHeapSumErrorV12(value.Right.Pos(),
					"consume-anchor siblings must be read-only")
			}
			clone := *value
			clone.Left = left
			return &clone, true, nil
		}
		if !OwnedSliceBranchPlainReadV2(value.Left) {
			return expr, false, nil
		}
		right, changed, err := s.anchorConsumeExpr(value.Right, prefix)
		if err != nil || !changed {
			return expr, false, err
		}
		clone := *value
		clone.Right = right
		return &clone, true, nil
	case *frontend.UnaryExpr:
		child, changed, err := s.anchorConsumeExpr(value.X, prefix)
		if err != nil || !changed {
			return expr, false, err
		}
		clone := *value
		clone.X = child
		return &clone, true, nil
	case *frontend.CallExpr:
		return s.anchorConsumeCall(value, prefix)
	}
	return expr, false, nil
}

// consumeArgTemporaryRouteV13 keeps a returned direct call such as
// `return take(try make())` on the consume argument temporary route, as at
// wave 10c, when that route releases every throwing consume argument type.
// Nested calls such as `count(try make()) - 1` and String consume arguments
// still need the V12 anchor.
func (s *throwingHeapSumStageV12) consumeArgTemporaryRouteV13(expr frontend.Expr) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return false
	}
	name, err := resolveCheckedCallName(
		call.Name, s.signatures, s.module, s.imports, call.At,
	)
	params := s.parameters[name]
	if err != nil || len(params) != len(call.Args) {
		return false
	}
	found := false
	for index, arg := range call.Args {
		if _, tried := arg.(*frontend.TryExpr); !tried ||
			params[index].ownership != "consume" {
			continue
		}
		if !consumeTemporaryReleaseTypeV2(params[index].typeName, s.types, map[string]bool{}) {
			return false
		}
		found = true
	}
	return found
}

func (s *throwingHeapSumStageV12) anchorConsumeCall(
	call *frontend.CallExpr, prefix *[]frontend.Stmt,
) (frontend.Expr, bool, error) {
	name, err := resolveCheckedCallName(
		call.Name, s.signatures, s.module, s.imports, call.At,
	)
	decl, sig := s.functions[name], s.signatures[name]
	params := s.parameters[name]
	if err != nil || decl == nil || decl.Async || decl.Closure || decl.HasThrows ||
		decl.Public || decl.ExportName != "" || decl.ExtensionOf != "" ||
		len(decl.TypeParams) != 0 || len(call.Args) != len(params) ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, s.types) {
		return call, false, nil
	}
	selected := -1
	for index, arg := range call.Args {
		tried, direct := arg.(*frontend.TryExpr)
		mode := params[index].ownership
		if !direct || mode != "consume" ||
			!throwingHeapSumLeafV12(params[index].typeName, s.types) ||
			!s.ownedProducer(tried, params[index].typeName) {
			if !OwnedSliceBranchPlainReadV2(arg) {
				return call, false, nil
			}
			continue
		}
		if selected >= 0 {
			return nil, false, throwingHeapSumErrorV12(call.Pos(),
				"consume anchor requires exactly one throwing owner argument")
		}
		selected = index
	}
	if selected < 0 {
		return call, false, nil
	}
	clone := *call
	clone.Args = append([]frontend.Expr(nil), call.Args...)
	clone.Args[selected], err = s.named(call.Args[selected], params[selected].typeName, prefix)
	if err != nil {
		return nil, false, err
	}
	return &clone, true, nil
}

func (s *throwingHeapSumStageV12) ownedProducer(
	expr frontend.Expr, name string,
) bool {
	if ownedAllocationSliceType(name) {
		if call, direct := expr.(*frontend.CallExpr); direct {
			builtin := call.Name
			if target, aliased := ResolveBuiltinAlias(builtin); aliased {
				builtin = target
			}
			result, found := canonicalOwnedAllocationSliceBuiltinReturnType(builtin)
			if found {
				return result == name && OwnedSliceBranchArmArgsPlainV2(call)
			}
		}
		return s.declaredOwnedProducer(expr, name)
	}
	if ownedStringLeafV7(name, s.types) {
		if borrowStringProducerV8(
			expr, name, s.signatures, s.types, s.module, s.imports,
		) || s.stringCopyBirth(expr) {
			return true
		}
		// This pre-pass builds signatures without release contracts, so the
		// borrow-temporary test cannot see a declared String producer. Use the
		// same declaration check as owned slices.
		return s.declaredOwnedProducer(expr, name)
	}
	return false
}

// stringCopyBirth admits the unrewritten `receiver.copy()` spellings only for a
// String literal or a String local receiver. Both copy into a fresh owner. A
// local receiver is spelled `name.copy` with no arguments.
func (s *throwingHeapSumStageV12) stringCopyBirth(expr frontend.Expr) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || len(call.TypeArgs) != 0 {
		return false
	}
	if call.Name != "__method.copy" {
		receiver, method, found := strings.Cut(call.Name, ".")
		return found && method == "copy" && len(call.Args) == 0 &&
			s.locals[receiver] == "str"
	}
	if len(call.Args) != 1 {
		return false
	}
	switch receiver := call.Args[0].(type) {
	case *frontend.StringLitExpr:
		return true
	case *frontend.IdentExpr:
		return s.locals[receiver.Name] == "str"
	}
	return false
}

func (s *throwingHeapSumStageV12) declaredOwnedProducer(
	expr frontend.Expr, typeName string,
) bool {
	throwing := false
	if tried, direct := expr.(*frontend.TryExpr); direct {
		expr, throwing = tried.X, true
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	name, err := resolveCheckedCallName(
		call.Name, s.signatures, s.module, s.imports, call.At,
	)
	decl, sig := s.functions[name], s.signatures[name]
	if err != nil || decl == nil || decl.Async || decl.Closure ||
		len(decl.TypeParams) != 0 || decl.HasThrows != throwing ||
		sig.ReturnType != typeName ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" {
		return false
	}
	for _, param := range decl.Params {
		if param.Ownership == "consume" || param.Ownership == "inout" {
			return false
		}
	}
	if !throwing {
		return true
	}
	if sig.ThrowsType != "" &&
		!semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, s.types) &&
		!typeMayContainRegion(sig.ThrowsType, s.types) &&
		!typeMayContainPtr(sig.ThrowsType, s.types) {
		return true
	}
	return s.ownedErrorProducer(name, decl, sig)
}

func (s *throwingHeapSumStageV12) releaseBearingErrorProducer(expr frontend.Expr) bool {
	tried, direct := expr.(*frontend.TryExpr)
	if !direct || tried == nil {
		return false
	}
	call, direct := tried.X.(*frontend.CallExpr)
	if !direct || call == nil {
		return false
	}
	name, err := resolveCheckedCallName(
		call.Name, s.signatures, s.module, s.imports, call.At,
	)
	if err != nil {
		return false
	}
	return semanticTypeNeedsReleaseLifecycleV1(
		s.signatures[name].ThrowsType, s.types,
	)
}

func (s *throwingHeapSumStageV12) named(
	expr frontend.Expr, name string, prefix *[]frontend.Stmt,
) (frontend.Expr, error) {
	info := s.types[name]
	validType := info != nil && info.SlotCount > 0
	if elem, optional := optionalElemName(name); optional {
		element := s.types[elem]
		validType = element != nil && element.SlotCount > 0
	}
	if !validType {
		return nil, throwingHeapSumErrorV12(expr.Pos(), "requires a checked value type")
	}
	s.sequence++
	temporary := fmt.Sprintf(
		"$throwing_sum_v12_%d_%d_%d", expr.Pos().Line, expr.Pos().Col, s.sequence,
	)
	*prefix = append(*prefix, &frontend.LetStmt{
		At: expr.Pos(), Name: temporary,
		Type: typeRefFromGenericTypeName(expr.Pos(), name), Value: expr,
	})
	s.locals[temporary] = name
	return &frontend.IdentExpr{At: expr.Pos(), Name: temporary}, nil
}

func (s *throwingHeapSumStageV12) expressionType(expr frontend.Expr) string {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return s.locals[value.Name]
	case *frontend.StructLitExpr:
		name, _ := resolveTypeName(&value.Type, s.module, s.imports)
		return name
	case *frontend.CallExpr:
		name, variant, found, err := resolveEnumCaseConstructorCall(
			value, s.types, s.module, s.imports,
		)
		if found && err == nil && len(value.Args) == len(variant.PayloadTypes) {
			return name
		}
		resolved, _ := resolveCheckedCallName(
			value.Name, s.signatures, s.module, s.imports, value.At,
		)
		return s.signatures[resolved].ReturnType
	}
	return ""
}

func validateThrowingHeapSumFrameContractsV12(
	program *CheckedProgram, frames map[string]bool,
) error {
	refineThrowingOwnedErrorFramesV12(program, frames)
	if err := rejectUnprovedLegacyOptionalOwnerCatchesV12(program); err != nil {
		return err
	}
	for _, fn := range program.Funcs {
		if !frames[fn.Name] || !fn.ExplicitMemoryRuntimeV2 {
			continue
		}
		if reason := program.FuncSigs[fn.Name].ReleaseLifecycleUnsupported; reason != "" {
			return throwingHeapSumErrorV12(fn.Decl.Pos,
				"frame release proof is unavailable: "+reason)
		}
	}
	return nil
}

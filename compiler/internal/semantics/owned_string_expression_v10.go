package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// Eager expression staging preserves source evaluation order. Each generated
// owner is an ordinary named frame value; no type or staging name grants a token.
// Branch expressions and suspension keep their existing separate proof boundary.
func prepareOwnedStringExpressionsV10(
	world *module.World, types map[string]*TypeInfo, opt *CheckOptions,
) (*module.World, error) {
	if !opt.ExplicitMemoryRuntimeV2 || !opt.CanonicalAggregateReleaseV1 {
		return world, nil
	}
	functions := map[string]*frontend.FuncDecl{}
	signatures := map[string]FuncSig{}
	for _, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		for _, fn := range file.Funcs {
			name := checkedFuncFullName(file.Module, fn)
			result, _ := resolveTypeName(&fn.ReturnType, file.Module, imports)
			throws, _ := resolveTypeName(&fn.Throws, file.Module, imports)
			functions[name] = fn
			sig, err := buildDeclaredFuncSig(name, funcSigSpec{
				ReturnType: result, ThrowsType: throws,
				ReturnRegionParam: regionNone, ReturnResourceParam: regionNone,
			}, types)
			if err != nil {
				return nil, err
			}
			signatures[name] = sig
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
	for i, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		copy := *file
		copy.Funcs = append([]*frontend.FuncDecl(nil), file.Funcs...)
		for j, fn := range file.Funcs {
			if fn.Async || fn.Closure {
				continue // This pass cannot create a new suspension or capture lifetime.
			}
			stage := stringExpressionStageV10{
				types: types, module: file.Module, imports: imports,
				functions: functions, signatures: signatures, locals: map[string]string{},
			}
			for _, param := range fn.Params {
				stage.locals[param.Name], _ = resolveTypeName(&param.Type, file.Module, imports)
				stage.stringInout = stage.stringInout || param.Ownership == "inout" &&
					stringAggregateContainsV7(stage.locals[param.Name], types)
			}
			body, err := stage.block(fn.Body)
			if err != nil {
				return nil, err
			}
			if stage.sequence == 0 {
				continue
			}
			clone := *fn
			clone.Body = body
			copy.Funcs[j] = &clone
			changed = true
			frames[checkedFuncFullName(file.Module, fn)] = true
		}
		result.Files[i], result.ByModule[file.Module] = &copy, &copy
	}
	if !changed {
		return world, nil
	}
	opt.CachedFunctions, opt.CachedFuncSigs = nil, nil
	opt.ownedStringExpressionFramesV10 = frames
	return &result, nil
}

type stringExpressionStageV10 struct {
	types       map[string]*TypeInfo
	module      string
	imports     map[string]string
	functions   map[string]*frontend.FuncDecl
	signatures  map[string]FuncSig
	locals      map[string]string
	sequence    int
	stringInout bool
}

func (s *stringExpressionStageV10) callName(call *frontend.CallExpr) string {
	name, _ := resolveCheckedCallName(call.Name, s.signatures, s.module, s.imports, call.At)
	return name
}

func (s *stringExpressionStageV10) typeOf(expr frontend.Expr) string {
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		return s.locals[e.Name]
	case *frontend.StringLitExpr:
		return "str"
	case *frontend.NumberExpr:
		return "i32"
	case *frontend.BoolLitExpr:
		return "bool"
	case *frontend.NoneLitExpr:
		return "none"
	case *frontend.TryExpr:
		return s.typeOf(e.X)
	case *frontend.AwaitExpr:
		return s.typeOf(e.X)
	case *frontend.StructLitExpr:
		name, _ := resolveTypeName(&e.Type, s.module, s.imports)
		return name
	case *frontend.CallExpr:
		if (e.Name == "__method.copy" || e.Name == "__method.borrow") &&
			len(e.Args) != 0 && s.typeOf(e.Args[0]) == "str" {
			return "str"
		}
		if canonicalOwnedStringBirthV1(e.Name) || e.Name == "core.string_borrow" {
			return "str"
		}
		if receiver, method, found := strings.Cut(e.Name, "."); found &&
			method == "copy" && s.locals[receiver] == "str" {
			return "str"
		}
		if name, _, found, err := resolveEnumCaseConstructorCall(
			e, s.types, s.module, s.imports,
		); found && err == nil {
			return name
		}
		return s.signatures[s.callName(e)].ReturnType
	case *frontend.FieldAccessExpr:
		info := s.types[s.typeOf(e.Base)]
		if info != nil {
			if e.Field == "len" && (info.Kind == TypeStr || info.Kind == TypeSlice ||
				info.Kind == TypeArray) {
				return "i32"
			}
			return info.FieldMap[e.Field].TypeName
		}
	case *frontend.IndexExpr:
		if info := s.types[s.typeOf(e.Base)]; info != nil {
			return info.ElemType
		}
	case *frontend.UnaryExpr:
		if e.Op == frontend.TokenBang {
			return "bool"
		}
		return s.typeOf(e.X)
	case *frontend.BinaryExpr:
		switch e.Op {
		case frontend.TokenEqEq, frontend.TokenBangEq, frontend.TokenLess,
			frontend.TokenLessEq, frontend.TokenGreater, frontend.TokenGreaterEq,
			frontend.TokenAmpAmp, frontend.TokenPipePipe:
			return "bool"
		}
		return s.typeOf(e.Left)
	}
	return ""
}

func (s *stringExpressionStageV10) hasTry(expr frontend.Expr) bool {
	found := false
	_, _ = rewriteGlobalNodesV7(expr, func(node any) (any, error) {
		if tried, direct := node.(*frontend.TryExpr); direct {
			found = found || stringAggregateContainsV7(s.typeOf(tried), s.types)
		}
		return node, nil
	})
	return found
}

func stringExpressionErrorV10(at frontend.Position, text string) error {
	return ownershipDiagnosticf(at, "nested String expression V10: %s", text)
}

func (s *stringExpressionStageV10) named(
	expr frontend.Expr, borrow bool, prefix *[]frontend.Stmt,
) (frontend.Expr, error) {
	name := s.typeOf(expr)
	info := s.types[name]
	if info == nil || info.SlotCount <= 0 {
		return nil, stringExpressionErrorV10(expr.Pos(), "requires a checked value type")
	}
	if tried, direct := expr.(*frontend.TryExpr); direct {
		if call, direct := tried.X.(*frontend.CallExpr); direct &&
			semanticTypeNeedsReleaseLifecycleV1(s.signatures[s.callName(call)].ThrowsType, s.types) {
			return nil, stringExpressionErrorV10(expr.Pos(),
				"staged producer errors require their error release ABI proof")
		}
	}
	if borrow && name == "str" {
		if _, direct := resourcePathForExpr(expr); direct {
			expr = &frontend.CallExpr{At: expr.Pos(), Name: "core.string_borrow",
				Args: []frontend.Expr{expr}}
		}
	}
	s.sequence++
	temporary := fmt.Sprintf("$string_expr_v10_%d_%d_%d",
		expr.Pos().Line, expr.Pos().Col, s.sequence)
	*prefix = append(*prefix, &frontend.LetStmt{
		At: expr.Pos(), Name: temporary,
		Type: typeRefFromGenericTypeName(expr.Pos(), name), Value: expr,
	})
	s.locals[temporary] = name
	return &frontend.IdentExpr{At: expr.Pos(), Name: temporary}, nil
}

func (s *stringExpressionStageV10) expression(
	expr frontend.Expr, nested bool, prefix *[]frontend.Stmt,
) (frontend.Expr, error) {
	if !s.hasTry(expr) {
		return expr, nil
	}
	if tried, direct := expr.(*frontend.TryExpr); direct && !nested {
		if call, direct := tried.X.(*frontend.CallExpr); direct && ownedStringArgumentsReadV8(call) {
			return expr, nil // The predecessor already owns this statement's error edge.
		}
	}
	if s.stringInout {
		return nil, stringExpressionErrorV10(expr.Pos(),
			"String inout storage requires a paired value/token transaction proof")
	}
	switch e := expr.(type) {
	case *frontend.TryExpr:
		call, direct := e.X.(*frontend.CallExpr)
		if !direct {
			return nil, stringExpressionErrorV10(e.At,
				"requires a direct synchronous try producer; suspension has a separate proof")
		}
		name := s.callName(call)
		sig := s.signatures[name]
		decl := s.functions[name]
		if decl == nil || decl.Async || decl.Closure || sig.ThrowsType == "" ||
			semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, s.types) {
			return nil, stringExpressionErrorV10(e.At,
				"requires a checked synchronous producer and an error without release authority")
		}
		value, err := s.call(call, prefix)
		if err != nil {
			return nil, err
		}
		clone := *e
		clone.X = value
		if nested {
			return s.named(&clone, false, prefix)
		}
		return &clone, nil
	case *frontend.CallExpr:
		// Keep one fresh String argument attached to its scalar borrow call.
		// A new scalar let gives the existing statement cleanup machinery its
		// exact context even when the original call was inside arithmetic.
		if s.borrowStatement(e) {
			if nested {
				return s.named(e, false, prefix)
			}
			return expr, nil
		}
		value, err := s.call(e, prefix)
		if err != nil {
			return nil, err
		}
		if nested {
			return s.named(value, false, prefix)
		}
		return value, nil
	case *frontend.StructLitExpr:
		clone := *e
		clone.Fields = append([]frontend.StructFieldInit(nil), e.Fields...)
		for i, field := range e.Fields {
			value, err := s.expression(field.Value, false, prefix)
			if err == nil {
				value, err = s.named(value, false, prefix)
			}
			if err != nil {
				return nil, err
			}
			clone.Fields[i].Value = value
		}
		if nested {
			return s.named(&clone, false, prefix)
		}
		return &clone, nil
	case *frontend.BinaryExpr:
		if e.Op == frontend.TokenAmpAmp || e.Op == frontend.TokenPipePipe {
			return nil, stringExpressionErrorV10(e.At,
				"short-circuit operands require branch-local birth and cleanup proof")
		}
		clone := *e
		left, err := s.expression(e.Left, true, prefix)
		if err == nil {
			left, err = s.named(left, true, prefix)
		}
		if err != nil {
			return nil, err
		}
		clone.Left = left
		clone.Right, err = s.expression(e.Right, true, prefix)
		return &clone, err
	case *frontend.UnaryExpr:
		clone := *e
		value, err := s.expression(e.X, true, prefix)
		clone.X = value
		return &clone, err
	case *frontend.FieldAccessExpr:
		clone := *e
		value, err := s.expression(e.Base, true, prefix)
		clone.Base = value
		return &clone, err
	case *frontend.IndexExpr:
		if s.typeOf(e.Base) != "str" {
			return nil, stringExpressionErrorV10(e.At,
				"indexing requires a preserved collection-header evaluation proof")
		}
		clone := *e
		base, err := s.expression(e.Base, true, prefix)
		if err == nil {
			base, err = s.named(base, true, prefix)
		}
		if err != nil {
			return nil, err
		}
		clone.Base = base
		clone.Index, err = s.expression(e.Index, true, prefix)
		return &clone, err
	case *frontend.CatchExpr, *frontend.MatchExpr:
		return nil, stringExpressionErrorV10(expr.Pos(),
			"catch or match expressions require branch-local birth and cleanup proof")
	}
	return nil, stringExpressionErrorV10(expr.Pos(), "requires an eager typed expression")
}

func (s *stringExpressionStageV10) call(
	call *frontend.CallExpr, prefix *[]frontend.Stmt,
) (frontend.Expr, error) {
	clone := *call
	clone.Args = append([]frontend.Expr(nil), call.Args...)
	decl := s.functions[s.callName(call)]
	for i, arg := range call.Args {
		mode := ""
		if index := fixedArrayParamIndexV8(call, decl, i); index >= 0 {
			mode = decl.Params[index].Ownership
			if mode == "inout" {
				if stringAggregateContainsV7(s.typeOf(arg), s.types) ||
					!ownedStringPlainReadV8(arg) {
					return nil, stringExpressionErrorV10(arg.Pos(),
						"inout arguments require a paired value/token transaction proof")
				}
				continue
			}
		}
		value, err := s.expression(arg, false, prefix)
		if err == nil {
			value, err = s.named(value, mode != "consume", prefix)
		}
		if err != nil {
			return nil, err
		}
		clone.Args[i] = value
	}
	return &clone, nil
}

func (s *stringExpressionStageV10) borrowStatement(call *frontend.CallExpr) bool {
	decl := s.functions[s.callName(call)]
	info := s.types[s.typeOf(call)]
	if decl == nil || decl.Async || decl.Closure || info == nil || info.SlotCount != 1 ||
		semanticTypeNeedsReleaseLifecycleV1(info.Name, s.types) ||
		typeMayContainRegion(info.Name, s.types) || typeMayContainPtr(info.Name, s.types) {
		return false
	}
	owners := 0
	for i, arg := range call.Args {
		index := fixedArrayParamIndexV8(call, decl, i)
		if index < 0 || decl.Params[index].Ownership == "consume" ||
			decl.Params[index].Ownership == "inout" {
			return false
		}
		if s.hasTry(arg) {
			if decl.Params[index].Ownership != "borrow" || s.typeOf(arg) != "str" {
				return false
			}
			tried, direct := arg.(*frontend.TryExpr)
			if !direct {
				return false
			}
			producer, direct := tried.X.(*frontend.CallExpr)
			if !direct || !ownedStringArgumentsReadV8(producer) {
				return false
			}
			owners++
		} else if !ownedStringPlainReadV8(arg) {
			return false
		}
	}
	return owners == 1
}

func (s *stringExpressionStageV10) block(stmts []frontend.Stmt) ([]frontend.Stmt, error) {
	out := make([]frontend.Stmt, 0, len(stmts))
	for _, stmt := range stmts {
		var prefix []frontend.Stmt
		var err error
		staged := stmt
		switch v := stmt.(type) {
		case *frontend.LetStmt:
			clone := *v
			name, _ := resolveTypeName(&v.Type, s.module, s.imports)
			if s.hasTry(v.Value) {
				clone.Value, err = s.expression(v.Value, false, &prefix)
				if err == nil && name != s.typeOf(clone.Value) && s.types[name] != nil &&
					s.types[name].Kind == TypeOptional && s.types[name].ElemType == s.typeOf(clone.Value) {
					clone.Value, err = s.named(clone.Value, false, &prefix)
				}
			}
			if name == "" {
				name = s.typeOf(v.Value)
			}
			s.locals[v.Name] = name
			staged = &clone
		case *frontend.AssignStmt:
			clone := *v
			clone.Value, err = s.expression(v.Value, false, &prefix)
			if err == nil && len(prefix) != 0 {
				clone.Value, err = s.named(clone.Value, false, &prefix)
			}
			staged = &clone
		case *frontend.ReturnStmt:
			clone := *v
			clone.Value, err = s.expression(v.Value, false, &prefix)
			staged = &clone
		case *frontend.ExprStmt:
			clone := *v
			clone.Expr, err = s.expression(v.Expr, false, &prefix)
			staged = &clone
		case *frontend.PrintStmt:
			clone := *v
			clone.Value, err = s.expression(v.Value, false, &prefix)
			staged = &clone
		case *frontend.IfStmt:
			clone := *v
			clone.Cond, err = s.expression(v.Cond, false, &prefix)
			if err == nil {
				clone.Then, err = s.block(v.Then)
			}
			if err == nil {
				clone.Else, err = s.block(v.Else)
			}
			staged = &clone
		case *frontend.IfLetStmt:
			clone := *v
			clone.Value, err = s.expression(v.Value, false, &prefix)
			if elem, optional := optionalElemName(s.typeOf(v.Value)); optional {
				s.locals[v.Name] = elem
			}
			if err == nil {
				clone.Then, err = s.block(v.Then)
			}
			if err == nil {
				clone.Else, err = s.block(v.Else)
			}
			staged = &clone
		case *frontend.WhileStmt:
			if s.hasTry(v.Cond) {
				return nil, stringExpressionErrorV10(v.At,
					"loop conditions require an iteration-local birth and cleanup proof")
			}
			clone := *v
			clone.Body, err = s.block(v.Body)
			staged = &clone
		case *frontend.ForRangeStmt:
			if s.hasTry(v.Start) || s.hasTry(v.End) || s.hasTry(v.Iterable) {
				return nil, stringExpressionErrorV10(v.At,
					"range expressions require an iteration-lifetime evaluation proof")
			}
			clone := *v
			clone.Body, err = s.block(v.Body)
			staged = &clone
		case *frontend.UnsafeStmt:
			clone := *v
			clone.Body, err = s.block(v.Body)
			staged = &clone
		case *frontend.MatchStmt:
			if s.hasTry(v.Value) {
				return nil, stringExpressionErrorV10(v.At,
					"match scrutinees require branch-local cleanup proof")
			}
			clone := *v
			clone.Cases = append([]frontend.MatchCase(nil), v.Cases...)
			for i, arm := range v.Cases {
				if s.hasTry(arm.Guard) {
					return nil, stringExpressionErrorV10(arm.At,
						"match guards require branch-local birth and cleanup proof")
				}
				clone.Cases[i].Body, err = s.block(arm.Body)
				if err != nil {
					break
				}
			}
			staged = &clone
		default:
			_, err = rewriteGlobalNodesV7(stmt, func(node any) (any, error) {
				if expr, direct := node.(frontend.Expr); direct && s.hasTry(expr) {
					return nil, stringExpressionErrorV10(expr.Pos(),
						"this statement requires a separate local birth and cleanup proof")
				}
				return node, nil
			})
		}
		if err != nil {
			return nil, err
		}
		out = append(out, prefix...)
		out = append(out, staged)
	}
	return out, nil
}

func validateOwnedStringExpressionContractsV10(
	program *CheckedProgram, frames map[string]bool,
) error {
	for _, fn := range program.Funcs {
		if !frames[fn.Name] || !fn.ExplicitMemoryRuntimeV2 {
			continue
		}
		if reason := program.FuncSigs[fn.Name].ReleaseLifecycleUnsupported; reason != "" {
			return stringExpressionErrorV10(fn.Decl.Pos,
				"frame release proof is unavailable: "+reason)
		}
	}
	return nil
}

func (s *releaseDataflowBoundaryV1) borrowedStringTryStatementV10(stmt frontend.Stmt) bool {
	if s.throwingOwnedStringCatchStatementV12(stmt) {
		return true
	}
	value, declared := stmt.(*frontend.LetStmt)
	if !declared || !s.explicitDeferredReleaseV2 {
		return false
	}
	tried, direct := value.Value.(*frontend.TryExpr)
	if !direct {
		return false
	}
	call, direct := tried.X.(*frontend.CallExpr)
	if !direct || !ownedStringArgumentsReadV8(call) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	sig, found := s.funcs[name]
	if err != nil || !found || sig.Async || sig.ThrowsType == "" ||
		sig.ReturnReleaseDescriptor != nil || sig.ReleaseLifecycleUnsupported != "" ||
		!sig.ReleaseContractLocal || sig.ReturnType != "str" && sig.ReturnType != "str?" {
		return false
	}
	contract, err := ProjectFunctionContractV1(name, sig)
	if err != nil || contract.Result.Ownership != "borrow" {
		return false
	}
	if semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, s.types) {
		return false
	}
	for _, mode := range sig.ParamOwnership {
		if mode == "consume" || mode == "inout" {
			return false
		}
	}
	typeName, err := resolveTypeName(&value.Type, s.module, s.imports)
	if err != nil || typeName != sig.ReturnType {
		return false
	}
	s.locals[value.Name], s.localTypes[value.Name], s.owners[value.Name] = true, typeName, false
	return true
}

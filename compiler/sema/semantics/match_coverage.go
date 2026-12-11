package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	semanticsstatements "tetra_language/compiler/sema/semantics/statements"
)

func stmtListEndsWithReturnTyped(
	stmts []frontend.Stmt,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	return stmtListExitsTyped(stmts, locals, globals, funcs, types, module, imports, false)
}

func stmtListExitsTyped(
	stmts []frontend.Stmt,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	loopExit bool,
) bool {
	if len(stmts) == 0 {
		return false
	}
	exits := func(body []frontend.Stmt) bool {
		return stmtListExitsTyped(body, locals, globals, funcs, types, module, imports, loopExit)
	}
	switch s := stmts[len(stmts)-1].(type) {
	case *frontend.ReturnStmt, *frontend.ThrowStmt:
		return true
	case *frontend.BreakStmt, *frontend.ContinueStmt:
		return loopExit
	case *frontend.IfStmt:
		return exits(s.Then) && exits(s.Else)
	case *frontend.IfLetStmt:
		return exits(s.Then) && exits(s.Else)
	case *frontend.MatchStmt:
		for _, c := range s.Cases {
			if !exits(c.Body) {
				return false
			}
		}
		if matchHasDefault(s) || matchHasCompleteOptionalPatterns(s) {
			return true
		}
		return matchHasCompleteEnumPatterns(s, locals, globals, funcs, types, module, imports)
	case *frontend.UnsafeStmt:
		return exits(s.Body)
	default:
		return false
	}
}

// matchHasDefault, matchHasCompleteOptionalPatterns and
// matchExprHasCompleteOptionalPatterns delegate to the arm-based helpers in
// match_closedness_v1.go so the exhaustiveness the checker enforces and the
// closedness the release proofs read are one answer. Two transcriptions of
// the same rule could drift, and a drift here would let the PLIR builder
// draw a fall-through edge the checker had already ruled out, or withhold
// one it had not.
func matchHasDefault(s *frontend.MatchStmt) bool {
	return matchArmsHaveDefaultV1(matchStatementArmsV1(s))
}

func matchHasCompleteOptionalPatterns(s *frontend.MatchStmt) bool {
	return matchArmsCoverOptionalV1(matchStatementArmsV1(s))
}

func matchHasCompleteEnumPatterns(
	s *frontend.MatchStmt,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	scrutType, err := inferExprTypeForDecl(
		s.Value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return false
	}
	info, ok := types[scrutType]
	if !ok || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(info.EnumCases))
	for i := range s.Cases {
		c := &s.Cases[i]
		if c.Guard != nil {
			continue
		}
		if c.Default {
			return true
		}
		switch pat := c.Pattern.(type) {
		case *frontend.FieldAccessExpr:
			caseType, caseName, ok := bareEnumPatternTypeAndCase(pat, module, imports)
			if !ok || caseType != scrutType {
				return false
			}
			caseInfo, ok := info.CaseMap[caseName]
			if !ok || len(caseInfo.PayloadTypes) != 0 {
				return false
			}
			pat.EnumType = scrutType
			pat.EnumOrdinal = caseInfo.Ordinal
			seen[caseName] = struct{}{}
		case *frontend.EnumCasePatternExpr:
			caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
			if err != nil || !found || caseType != scrutType {
				return false
			}
			if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
				return false
			}
			seen[pat.CaseName] = struct{}{}
		default:
			return false
		}
	}
	for _, enumCase := range info.EnumCases {
		if _, ok := seen[enumCase.Name]; !ok {
			return false
		}
	}
	return true
}

func matchExprHasCompleteOptionalPatterns(e *frontend.MatchExpr) bool {
	return matchArmsCoverOptionalV1(matchExpressionArmsV1(e))
}

func matchExprHasCompleteEnumPatterns(
	e *frontend.MatchExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	scrutType, err := inferExprTypeForDecl(
		e.Value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return false
	}
	info, ok := types[scrutType]
	if !ok || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(info.EnumCases))
	for i := range e.Cases {
		c := &e.Cases[i]
		if c.Guard != nil {
			continue
		}
		if c.Default {
			return true
		}
		switch pat := c.Pattern.(type) {
		case *frontend.FieldAccessExpr:
			caseType, caseName, ok := bareEnumPatternTypeAndCase(pat, module, imports)
			if !ok || caseType != scrutType {
				return false
			}
			caseInfo, ok := info.CaseMap[caseName]
			if !ok || len(caseInfo.PayloadTypes) != 0 {
				return false
			}
			pat.EnumType = scrutType
			pat.EnumOrdinal = caseInfo.Ordinal
			seen[caseName] = struct{}{}
		case *frontend.EnumCasePatternExpr:
			caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
			if err != nil || !found || caseType != scrutType {
				return false
			}
			if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
				return false
			}
			seen[pat.CaseName] = struct{}{}
		default:
			return false
		}
	}
	for _, enumCase := range info.EnumCases {
		if _, ok := seen[enumCase.Name]; !ok {
			return false
		}
	}
	return true
}

func inferMatchExprType(
	e *frontend.MatchExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, error) {
	scrutType, err := inferExprTypeForDecl(
		e.Value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return "", err
	}
	optionalOp := e.OptionalOperator()
	if optionalOp != 0 {
		if _, optional := optionalElemName(scrutType); !optional {
			return "", fmt.Errorf("'%s' requires an optional value, got '%s'",
				frontend.TokenName(optionalOp), scrutType)
		}
	}
	resultType := ""
	for _, c := range e.Cases {
		armLocals := cloneLocalMap(locals)
		if !c.Default {
			if err := bindMatchPatternLocalsForInference(
				c.Pattern,
				scrutType,
				armLocals,
				types,
				module,
				imports,
			); err != nil {
				return "", err
			}
		}
		if optionalOp == frontend.TokenCoalesce && resultType != "" {
			applyTypeExpectation(c.Value, resultType)
		}
		armType := "none"
		if _, absent := c.Value.(*frontend.NoneLitExpr); optionalOp == 0 || !absent {
			var err error
			armType, err = inferExprTypeForDecl(
				c.Value, armLocals, globals, funcs, types, module, imports,
			)
			if err != nil {
				return "", err
			}
		}
		if resultType == "" {
			resultType = armType
			if optionalOp == frontend.TokenOptionalDot {
				if _, alreadyOptional := optionalElemName(armType); !alreadyOptional {
					resultType = frontend.OptionalTypeName(armType)
				}
			}
			continue
		}
		if optionalOp == frontend.TokenCoalesce {
			if elem, ok := optionalElemName(armType); ok && typesCompatible(elem, resultType) {
				resultType = armType
			} else if armType == "none" {
				resultType = scrutType
			}
		}
		if !typesCompatibleWithNullPtr(resultType, armType, c.Value) {
			return "", fmt.Errorf(
				"match expression case type mismatch: expected '%s', got '%s'",
				resultType,
				armType,
			)
		}
	}
	if resultType == "" {
		return "", fmt.Errorf("match expression requires at least one case")
	}
	if optionalOp != 0 {
		if _, err := ensureTypeInfo(resultType, types); err != nil {
			return "", err
		}
	}
	e.ResultType = resultType
	return resultType, nil
}

func inferCatchExprType(
	e *frontend.CatchExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, error) {
	call, ok := e.Call.(*frontend.CallExpr)
	if !ok {
		return "", fmt.Errorf("catch expects a throwing function call")
	}
	if builtin, ok := ResolveBuiltinAlias(call.Name); ok &&
		(builtin == "core.task_join_i32_typed" || builtin == "core.task_join_group_i32_typed") {
		if len(call.TypeArgs) != 1 {
			return "", fmt.Errorf(
				"task_join_i32_typed expects one explicit error type argument",
			)
		}
		errorType, err := resolveTypeName(&call.TypeArgs[0], module, imports)
		if err != nil {
			return "", err
		}
		if err := validateTypedTaskErrorType(errorType, types, call.TypeArgs[0].At); err != nil {
			return "", err
		}
		call.TypeArgs[0].Name = errorType
		e.ErrorType = errorType
		e.ResultType = "i32"
		for _, c := range e.Cases {
			armLocals := cloneLocalMap(locals)
			if !c.Default {
				if err := bindMatchPatternLocalsForInference(
					c.Pattern,
					errorType,
					armLocals,
					types,
					module,
					imports,
				); err != nil {
					return "", err
				}
			}
			armType, err := inferExprTypeForDecl(
				c.Value,
				armLocals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return "", err
			}
			if !typesCompatibleWithNullPtr("i32", armType, c.Value) {
				return "", fmt.Errorf(
					"catch expression case type mismatch: expected 'i32', got '%s'",
					armType,
				)
			}
		}
		return "i32", nil
	}
	sig, err := resolveCallSigForInference(call, funcs, module, imports)
	if err != nil {
		return "", err
	}
	if sig.ThrowsType == "" {
		return "", fmt.Errorf("catch expects a throwing function call")
	}
	e.ErrorType = sig.ThrowsType
	e.ResultType = sig.ReturnType
	for _, c := range e.Cases {
		armLocals := cloneLocalMap(locals)
		if !c.Default {
			if err := bindMatchPatternLocalsForInference(
				c.Pattern,
				sig.ThrowsType,
				armLocals,
				types,
				module,
				imports,
			); err != nil {
				return "", err
			}
		}
		armType, err := inferCatchArmTypeV12(
			c.Value, sig.ReturnType, armLocals, globals, funcs, types, module, imports,
		)
		if err != nil {
			return "", err
		}
		if !typesCompatibleWithNullPtr(sig.ReturnType, armType, c.Value) {
			return "", fmt.Errorf(
				"catch expression case type mismatch: expected '%s', got '%s'",
				sig.ReturnType,
				armType,
			)
		}
	}
	return sig.ReturnType, nil
}

func resolveCallSigForInference(
	call *frontend.CallExpr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) (FuncSig, error) {
	var zero FuncSig
	resolved := ""
	if builtin, ok := ResolveBuiltinAlias(call.Name); ok {
		resolved = builtin
	} else if _, ok := funcs[call.Name]; ok {
		resolved = call.Name
	} else {
		name, err := resolveKnownCallName(call.Name, funcs, module, imports, call.At)
		if err != nil {
			return zero, err
		}
		resolved = name
	}
	sig, ok := funcs[resolved]
	if !ok {
		return zero, fmt.Errorf("unknown function '%s'", resolved)
	}
	if sig.Generic {
		return zero, fmt.Errorf(
			"generic function '%s' could not be monomorphized; use inferable value arguments",
			call.Name,
		)
	}
	return sig, nil
}

func catchPatternType(
	pattern frontend.Expr,
	errorType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) (string, error) {
	info, ok := types[errorType]
	if !ok {
		return "", fmt.Errorf("unknown type '%s'", errorType)
	}
	switch pat := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return "", fmt.Errorf(
				"%s: some pattern requires optional catch value",
				frontend.FormatPos(pat.At),
			)
		}
		return optionalSomePatternType, nil
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
		if err != nil {
			return "", err
		}
		if !found {
			return "", fmt.Errorf(
				"%s: unknown enum pattern '%s.%s'",
				frontend.FormatPos(pat.At),
				pat.TypeName,
				pat.CaseName,
			)
		}
		if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
			return "", err
		}
		return caseType, nil
	default:
		patType, _, err := checkExprWithEffects(
			pattern,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		)
		return patType, err
	}
}

func catchExprHasCompleteOptionalPatterns(
	e *frontend.CatchExpr,
	errorType string,
	types map[string]*TypeInfo,
) bool {
	info, ok := types[errorType]
	if !ok || info.Kind != TypeOptional {
		return false
	}
	seenSome := false
	seenNone := false
	for _, c := range e.Cases {
		if c.Guard != nil {
			continue
		}
		if c.Default {
			return true
		}
		if _, ok := c.Pattern.(*frontend.SomePatternExpr); ok {
			seenSome = true
			continue
		}
		if _, ok := c.Pattern.(*frontend.NoneLitExpr); ok {
			seenNone = true
			continue
		}
		return false
	}
	return seenSome && seenNone
}

func catchExprHasCompleteEnumPatterns(
	e *frontend.CatchExpr,
	errorType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	info, ok := types[errorType]
	if !ok || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(info.EnumCases))
	for i := range e.Cases {
		c := &e.Cases[i]
		if c.Guard != nil {
			continue
		}
		if c.Default {
			return true
		}
		switch pat := c.Pattern.(type) {
		case *frontend.FieldAccessExpr:
			caseType, caseName, ok := bareEnumPatternTypeAndCase(pat, module, imports)
			if !ok || caseType != errorType {
				return false
			}
			caseInfo, ok := info.CaseMap[caseName]
			if !ok || len(caseInfo.PayloadTypes) != 0 {
				return false
			}
			pat.EnumType = errorType
			pat.EnumOrdinal = caseInfo.Ordinal
			seen[caseName] = struct{}{}
		case *frontend.EnumCasePatternExpr:
			caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
			if err != nil || !found || caseType != errorType {
				return false
			}
			if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
				return false
			}
			seen[pat.CaseName] = struct{}{}
		default:
			return false
		}
	}
	for _, enumCase := range info.EnumCases {
		if _, ok := seen[enumCase.Name]; !ok {
			return false
		}
	}
	return true
}

func cloneLocalMap(locals map[string]LocalInfo) map[string]LocalInfo {
	out := make(map[string]LocalInfo, len(locals))
	for name, info := range locals {
		out[name] = info
	}
	return out
}

func bindMatchPatternLocalsForInference(
	pattern frontend.Expr,
	scrutType string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) error {
	if frontend.RichPattern(pattern) {
		bindings, err := richPatternBindings(pattern, scrutType, types, module, imports)
		if err != nil {
			return err
		}
		for name, typ := range bindings {
			locals[name] = LocalInfo{SlotCount: types[typ].SlotCount, TypeName: typ}
		}
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return fmt.Errorf("unknown type '%s'", scrutType)
	}
	switch pat := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return fmt.Errorf("%s: some pattern requires optional match value", frontend.FormatPos(pat.At))
		}
		elemInfo, err := ensureTypeInfo(info.ElemType, types)
		if err != nil {
			return err
		}
		locals[pat.Name] = LocalInfo{SlotCount: elemInfo.SlotCount, TypeName: info.ElemType}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return fmt.Errorf("%s: enum pattern type mismatch", frontend.FormatPos(pat.At))
		}
		if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
			return err
		}
		for i, binding := range pat.Bindings {
			locals[binding] = LocalInfo{
				SlotCount: caseInfo.PayloadSlots[i],
				TypeName:  caseInfo.PayloadTypes[i],
			}
		}
	}
	return nil
}

func validateEnumCasePatternPayload(
	pattern *frontend.EnumCasePatternExpr,
	caseType string,
	caseInfo EnumCaseInfo,
	module string,
) error {
	want := len(caseInfo.PayloadTypes)
	got := len(pattern.Bindings)
	if got > 0 && !pattern.HasPayload {
		pattern.HasPayload = true
	}
	if want == 0 {
		if pattern.HasPayload {
			return fmt.Errorf(
				"%s: enum case '%s.%s' has no payload; use '%s.%s'",
				frontend.FormatPos(pattern.At),
				displayTypeName(caseType, module),
				pattern.CaseName,
				displayTypeName(caseType, module),
				pattern.CaseName,
			)
		}
		if got != 0 {
			return fmt.Errorf(
				"%s: enum case '%s.%s' pattern expects 0 binding(s), got %d",
				frontend.FormatPos(pattern.At),
				displayTypeName(caseType, module),
				pattern.CaseName,
				got,
			)
		}
		return nil
	}
	if !pattern.HasPayload {
		return fmt.Errorf(
			"%s: enum case '%s.%s' carries %d payload value(s); use '%s.%s(%s)'",
			frontend.FormatPos(pattern.At),
			displayTypeName(caseType, module),
			pattern.CaseName,
			want,
			displayTypeName(caseType, module),
			pattern.CaseName,
			placeholderBindingList(want),
		)
	}
	if got != want {
		return fmt.Errorf(
			"%s: enum case '%s.%s' pattern expects %d binding(s), got %d",
			frontend.FormatPos(pattern.At),
			displayTypeName(caseType, module),
			pattern.CaseName,
			want,
			got,
		)
	}
	return nil
}

func placeholderBindingList(n int) string {
	if n <= 0 {
		return ""
	}
	bindings := make([]string, n)
	for i := range bindings {
		bindings[i] = fmt.Sprintf("value%d", i+1)
	}
	return strings.Join(bindings, ", ")
}

func stmtEndsWithReturn(stmt frontend.Stmt) bool {
	return semanticsstatements.EndsWithReturn(stmt)
}

func clearMatchPayloadExhaustivenessMarkers(world *module.World) {
	if world == nil {
		return
	}
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		for _, fn := range file.Funcs {
			clearStmtListMatchPayloadMarkers(fn.Body)
		}
		for _, test := range file.Tests {
			clearStmtListMatchPayloadMarkers(test.Body)
		}
	}
}

func clearStmtListMatchPayloadMarkers(stmts []frontend.Stmt) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.IfStmt:
			clearStmtListMatchPayloadMarkers(s.Then)
			clearStmtListMatchPayloadMarkers(s.Else)
		case *frontend.IfLetStmt:
			clearStmtListMatchPayloadMarkers(s.Then)
			clearStmtListMatchPayloadMarkers(s.Else)
		case *frontend.WhileStmt:
			clearStmtListMatchPayloadMarkers(s.Body)
		case *frontend.ForRangeStmt:
			clearStmtListMatchPayloadMarkers(s.Body)
		case *frontend.MatchStmt:
			for i := range s.Cases {
				s.Cases[i].RequiresPayload = false
				s.Cases[i].PayloadArity = 0
				clearStmtListMatchPayloadMarkers(s.Cases[i].Body)
			}
		case *frontend.UnsafeStmt:
			clearStmtListMatchPayloadMarkers(s.Body)
		case *frontend.DeferStmt:
			clearStmtListMatchPayloadMarkers(s.Body)
		}
		clearExprMatchPayloadMarkers(stmtExpr(stmt))
	}
}

func stmtExpr(stmt frontend.Stmt) frontend.Expr {
	switch s := stmt.(type) {
	case *frontend.LetStmt:
		return s.Value
	case *frontend.AssignStmt:
		return s.Value
	case *frontend.ExprStmt:
		return s.Expr
	case *frontend.ReturnStmt:
		return s.Value
	case *frontend.ThrowStmt:
		return s.Value
	case *frontend.PrintStmt:
		return s.Value
	case *frontend.FreeStmt:
		return s.Value
	case *frontend.DropStmt:
		return s.Value
	}
	return nil
}

func reportStmtListMatchPayloadDiagnostics(stmts []frontend.Stmt, module string) error {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.IfStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Then, module); err != nil {
				return err
			}
			if err := reportStmtListMatchPayloadDiagnostics(s.Else, module); err != nil {
				return err
			}
		case *frontend.IfLetStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Then, module); err != nil {
				return err
			}
			if err := reportStmtListMatchPayloadDiagnostics(s.Else, module); err != nil {
				return err
			}
		case *frontend.WhileStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Body, module); err != nil {
				return err
			}
		case *frontend.ForRangeStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Body, module); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			for i := range s.Cases {
				c := &s.Cases[i]
				if c.RequiresPayload {
					return payloadRequiredDiagnostic(c.At, c.Pattern, c.PayloadArity, module)
				}
				if err := reportStmtListMatchPayloadDiagnostics(c.Body, module); err != nil {
					return err
				}
			}
		case *frontend.UnsafeStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Body, module); err != nil {
				return err
			}
		case *frontend.DeferStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Body, module); err != nil {
				return err
			}
		}
		if err := reportExprMatchPayloadDiagnostics(stmtExpr(stmt), module); err != nil {
			return err
		}
	}
	return nil
}

func reportExprMatchPayloadDiagnostics(expr frontend.Expr, module string) error {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		for i := range e.Cases {
			c := &e.Cases[i]
			if c.RequiresPayload {
				return payloadRequiredDiagnostic(c.At, c.Pattern, c.PayloadArity, module)
			}
			if err := reportExprMatchPayloadDiagnostics(c.Guard, module); err != nil {
				return err
			}
			if err := reportExprMatchPayloadDiagnostics(c.Value, module); err != nil {
				return err
			}
		}
		return reportExprMatchPayloadDiagnostics(e.Value, module)
	case *frontend.CatchExpr:
		for i := range e.Cases {
			c := &e.Cases[i]
			if c.RequiresPayload {
				return payloadRequiredDiagnostic(c.At, c.Pattern, c.PayloadArity, module)
			}
			if err := reportExprMatchPayloadDiagnostics(c.Guard, module); err != nil {
				return err
			}
			if err := reportExprMatchPayloadDiagnostics(c.Value, module); err != nil {
				return err
			}
		}
		return reportExprMatchPayloadDiagnostics(e.Call, module)
	case *frontend.CallExpr:
		for _, arg := range e.Args {
			if err := reportExprMatchPayloadDiagnostics(arg, module); err != nil {
				return err
			}
		}
	case *frontend.UnaryExpr:
		return reportExprMatchPayloadDiagnostics(e.X, module)
	case *frontend.BinaryExpr:
		if err := reportExprMatchPayloadDiagnostics(e.Left, module); err != nil {
			return err
		}
		return reportExprMatchPayloadDiagnostics(e.Right, module)
	case *frontend.FieldAccessExpr:
		return reportExprMatchPayloadDiagnostics(e.Base, module)
	case *frontend.IndexExpr:
		if err := reportExprMatchPayloadDiagnostics(e.Base, module); err != nil {
			return err
		}
		return reportExprMatchPayloadDiagnostics(e.Index, module)
	case *frontend.TryExpr:
		return reportExprMatchPayloadDiagnostics(e.X, module)
	case *frontend.AwaitExpr:
		return reportExprMatchPayloadDiagnostics(e.X, module)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if err := reportExprMatchPayloadDiagnostics(field.Value, module); err != nil {
				return err
			}
		}
	case *frontend.ClosureExpr:
		if e.Decl != nil {
			return reportStmtListMatchPayloadDiagnostics(e.Decl.Body, module)
		}
	}
	return nil
}

func payloadRequiredDiagnostic(
	pos frontend.Position,
	pattern frontend.Expr,
	arity int,
	module string,
) error {
	if field, ok := pattern.(*frontend.FieldAccessExpr); ok {
		if arity <= 0 {
			arity = 1
		}
		return fmt.Errorf(
			"%s: enum case '%s.%s' carries %d payload value(s); use '%s.%s(%s)'",
			frontend.FormatPos(pos),
			displayTypeName(field.EnumType, module),
			field.Field,
			arity,
			displayTypeName(field.EnumType, module),
			field.Field,
			placeholderBindingList(arity),
		)
	}
	return fmt.Errorf(
		"%s: enum payload pattern requires destructuring",
		frontend.FormatPos(pos),
	)
}

func clearExprMatchPayloadMarkers(expr frontend.Expr) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		for i := range e.Cases {
			e.Cases[i].RequiresPayload = false
			e.Cases[i].PayloadArity = 0
			clearExprMatchPayloadMarkers(e.Cases[i].Guard)
			clearExprMatchPayloadMarkers(e.Cases[i].Value)
		}
		clearExprMatchPayloadMarkers(e.Value)
	case *frontend.CatchExpr:
		for i := range e.Cases {
			e.Cases[i].RequiresPayload = false
			e.Cases[i].PayloadArity = 0
			clearExprMatchPayloadMarkers(e.Cases[i].Guard)
			clearExprMatchPayloadMarkers(e.Cases[i].Value)
		}
		clearExprMatchPayloadMarkers(e.Call)
	case *frontend.CallExpr:
		for _, arg := range e.Args {
			clearExprMatchPayloadMarkers(arg)
		}
	case *frontend.UnaryExpr:
		clearExprMatchPayloadMarkers(e.X)
	case *frontend.BinaryExpr:
		clearExprMatchPayloadMarkers(e.Left)
		clearExprMatchPayloadMarkers(e.Right)
	case *frontend.FieldAccessExpr:
		clearExprMatchPayloadMarkers(e.Base)
	case *frontend.IndexExpr:
		clearExprMatchPayloadMarkers(e.Base)
		clearExprMatchPayloadMarkers(e.Index)
	case *frontend.TryExpr:
		clearExprMatchPayloadMarkers(e.X)
	case *frontend.AwaitExpr:
		clearExprMatchPayloadMarkers(e.X)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			clearExprMatchPayloadMarkers(field.Value)
		}
	case *frontend.ClosureExpr:
		if e.Decl != nil {
			clearStmtListMatchPayloadMarkers(e.Decl.Body)
		}
	}
}

func matchPatternCompatible(
	scrutType, patternType string,
	types map[string]*TypeInfo,
) bool {
	if scrutType == patternType {
		return true
	}
	if patternType == optionalSomePatternType {
		if scrutInfo, ok := types[scrutType]; ok && scrutInfo.Kind == TypeOptional {
			return true
		}
	}
	if patternType == "none" {
		if scrutInfo, ok := types[scrutType]; ok && scrutInfo.Kind == TypeOptional {
			return true
		}
	}
	if isInt32Like(scrutType) && isInt32Like(patternType) {
		return true
	}
	scrutInfo, scrutOK := types[scrutType]
	patternInfo, patternOK := types[patternType]
	if scrutOK && patternOK &&
		(scrutInfo.Kind == TypeEnum || patternInfo.Kind == TypeEnum) {
		return false
	}
	return false
}

func validateIfLetPattern(
	pattern frontend.Expr,
	valueType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) error {
	valueInfo, ok := types[valueType]
	if !ok {
		return fmt.Errorf("unknown type '%s'", valueType)
	}
	patType := ""
	if some, ok := pattern.(*frontend.SomePatternExpr); ok {
		if valueInfo.Kind != TypeOptional {
			return fmt.Errorf(
				"%s: some pattern requires optional match value",
				frontend.FormatPos(some.At),
			)
		}
		patType = optionalSomePatternType
	} else if enumPat, ok := pattern.(*frontend.EnumCasePatternExpr); ok {
		caseType, caseInfo, found, err := resolveEnumCasePattern(enumPat, types, module, imports)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf(
				"%s: unknown enum pattern '%s.%s'",
				frontend.FormatPos(enumPat.At),
				enumPat.TypeName,
				enumPat.CaseName,
			)
		}
		if err := validateEnumCasePatternPayload(enumPat, caseType, caseInfo, module); err != nil {
			return err
		}
		patType = caseType
	} else {
		var err error
		patType, _, err = checkExprWithEffects(
			pattern,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		)
		if err != nil {
			return err
		}
	}
	if valueInfo.Kind == TypeOptional && patType != "none" &&
		patType != optionalSomePatternType {
		return fmt.Errorf(
			"%s: optional if let supports only 'none', 'some(name)', and '_' patterns",
			frontend.FormatPos(pattern.Pos()),
		)
	}
	if !matchPatternCompatible(valueType, patType, types) {
		return fmt.Errorf(
			"%s: if let pattern type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pattern.Pos()),
			valueType,
			patType,
		)
	}
	return nil
}

const optionalSomePatternType = "__optional_some_pattern"

func matchPatternKey(pattern frontend.Expr, patternType string) string {
	switch p := pattern.(type) {
	case *frontend.NumberExpr:
		identity := p.Literal.SemanticIdentity()
		return fmt.Sprintf("integer:%d:%s", identity.MagnitudeU64, identity.Suffix.String())
	case *frontend.NoneLitExpr:
		return "optional:none"
	case *frontend.SomePatternExpr:
		return "optional:some"
	case *frontend.EnumCasePatternExpr:
		if p.EnumType != "" {
			return "enum:" + p.EnumType + "." + p.CaseName
		}
		return "enum:" + p.TypeName + "." + p.CaseName
	case *frontend.FieldAccessExpr:
		if p.EnumType != "" {
			return "enum:" + p.EnumType + "." + p.Field
		}
		return patternType + ":" + p.Field
	default:
		return ""
	}
}

func uniqueHiddenLocal(
	prefix string,
	pos frontend.Position,
	locals map[string]LocalInfo,
) string {
	base := fmt.Sprintf("%s_%d_%d", prefix, pos.Line, pos.Col)
	name := base
	for i := 1; ; i++ {
		if _, exists := locals[name]; !exists {
			return name
		}
		name = fmt.Sprintf("%s_%d", base, i)
	}
}

func collectScopedLocal(
	name string,
	info LocalInfo,
	pos frontend.Position,
	locals map[string]LocalInfo,
	slotIndex *int,
	scopes *scopeInfo,
) error {
	if existing, exists := locals[name]; exists {
		if scopes == nil {
			return fmt.Errorf("%s: duplicate local '%s'", frontend.FormatPos(pos), name)
		}
		currentScope := scopes.currentScopeID()
		existingScope := scopes.localScopes[name]
		if currentScope == regionNone || existingScope == regionNone ||
			currentScope == existingScope ||
			!localInfosShareScopedStorage(existing, info) {
			return fmt.Errorf("%s: duplicate local '%s'", frontend.FormatPos(pos), name)
		}
		ids := scopes.localScopeSets[name]
		if ids == nil {
			ids = make(map[int]struct{}, 2)
			scopes.localScopeSets[name] = ids
		}
		ids[existingScope] = struct{}{}
		ids[currentScope] = struct{}{}
		scopes.localScopes[name] = currentScope
		return nil
	}
	locals[name] = info
	if scopes != nil {
		scopes.localScopes[name] = scopes.currentScopeID()
	}
	*slotIndex += info.SlotCount
	return nil
}

func localInfosShareScopedStorage(left, right LocalInfo) bool {
	return left.SlotCount == right.SlotCount &&
		left.TypeName == right.TypeName &&
		left.FunctionTypeValue == right.FunctionTypeValue &&
		left.FunctionReturnType == right.FunctionReturnType &&
		left.FunctionReturnOwnership == right.FunctionReturnOwnership &&
		strings.Join(
			left.FunctionParamTypes,
			"\x00",
		) == strings.Join(
			right.FunctionParamTypes,
			"\x00",
		)
}

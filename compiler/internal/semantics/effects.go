package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	semanticspolicy "tetra_language/compiler/internal/semantics/policy"
)

func firstForbiddenEffect(have map[string]struct{}, forbidden []string) string {
	return semanticspolicy.FirstForbiddenEffect(have, forbidden)
}

func validateSemanticClauses(fn *frontend.FuncDecl) error {
	return semanticspolicy.ValidateSemanticClauses(
		fn,
		constI32,
		privacyDiagnosticf,
		budgetDiagnosticf,
	)
}

func validateBudgetContexts(world *module.World, funcs map[string]FuncSig) error {
	if world == nil {
		return nil
	}
	for _, file := range world.Files {
		if file == nil || world.InterfaceModules[file.Module] {
			continue
		}
		imports, err := collectImportAliases(file)
		if err != nil {
			return err
		}
		for _, fn := range file.Funcs {
			if fn == nil || len(fn.TypeParams) > 0 {
				continue
			}
			callerName := checkedFuncFullName(file.Module, fn)
			callerSig, ok := funcs[callerName]
			if !ok {
				continue
			}
			if err := validateBudgetContextsInStmts(
				fn.Body,
				callerName,
				callerSig,
				funcs,
				file.Module,
				imports,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateBudgetContextsInStmts(
	stmts []frontend.Stmt,
	callerName string,
	callerSig FuncSig,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) error {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.AssignStmt:
			if err := validateBudgetContextsInExpr(
				s.Target,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.ExprStmt:
			if err := validateBudgetContextsInExpr(
				s.Expr,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.ReturnStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.ThrowStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.PrintStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.ExpectStmt:
			if err := validateBudgetContextsInExpr(
				s.Cond,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.FreeStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.DropStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.IfStmt:
			if err := validateBudgetContextsInExpr(
				s.Cond,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Then,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Else,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.IfLetStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Then,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Else,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.WhileStmt:
			if err := validateBudgetContextsInExpr(
				s.Cond,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Body,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.ForRangeStmt:
			if s.Iterable != nil {
				if err := validateBudgetContextsInExpr(
					s.Iterable,
					callerName,
					callerSig,
					funcs,
					module,
					imports,
				); err != nil {
					return err
				}
			} else {
				if err := validateBudgetContextsInExpr(
					s.Start,
					callerName,
					callerSig,
					funcs,
					module,
					imports,
				); err != nil {
					return err
				}
				if err := validateBudgetContextsInExpr(
					s.End,
					callerName,
					callerSig,
					funcs,
					module,
					imports,
				); err != nil {
					return err
				}
			}
			if err := validateBudgetContextsInStmts(
				s.Body,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			for _, c := range s.Cases {
				if !c.Default {
					if err := validateBudgetContextsInExpr(
						c.Pattern,
						callerName,
						callerSig,
						funcs,
						module,
						imports,
					); err != nil {
						return err
					}
				}
				if err := validateBudgetContextsInExpr(
					c.Guard,
					callerName,
					callerSig,
					funcs,
					module,
					imports,
				); err != nil {
					return err
				}
				if err := validateBudgetContextsInStmts(
					c.Body,
					callerName,
					callerSig,
					funcs,
					module,
					imports,
				); err != nil {
					return err
				}
			}
		case *frontend.UnsafeStmt:
			if err := validateBudgetContextsInStmts(
				s.Body,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.DeferStmt:
			if err := validateBudgetContextsInStmts(
				s.Body,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.IslandStmt:
			if err := validateBudgetContextsInExpr(
				s.Size,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Body,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateBudgetContextsInExpr(
	expr frontend.Expr,
	callerName string,
	callerSig FuncSig,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) error {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *frontend.CallExpr:
		resolved := e.Name
		if builtin, ok := ResolveBuiltinAlias(resolved); ok {
			resolved = builtin
		}
		if err := validateBudgetSpawnContext(
			e,
			resolved,
			callerName,
			callerSig,
			funcs,
			module,
			imports,
		); err != nil {
			return err
		}
		if targetSig, ok := funcs[resolved]; ok {
			if err := validateBudgetContextEdge(
				e.At,
				callerName,
				callerSig,
				"call to '"+resolved+"'",
				targetSig,
			); err != nil {
				return err
			}
		}
		for _, arg := range e.Args {
			if err := validateBudgetContextsInExpr(
				arg,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		}
	case *frontend.FieldAccessExpr:
		return validateBudgetContextsInExpr(e.Base, callerName, callerSig, funcs, module, imports)
	case *frontend.IndexExpr:
		if err := validateBudgetContextsInExpr(
			e.Base,
			callerName,
			callerSig,
			funcs,
			module,
			imports,
		); err != nil {
			return err
		}
		return validateBudgetContextsInExpr(e.Index, callerName, callerSig, funcs, module, imports)
	case *frontend.BinaryExpr:
		if err := validateBudgetContextsInExpr(
			e.Left,
			callerName,
			callerSig,
			funcs,
			module,
			imports,
		); err != nil {
			return err
		}
		return validateBudgetContextsInExpr(e.Right, callerName, callerSig, funcs, module, imports)
	case *frontend.UnaryExpr:
		return validateBudgetContextsInExpr(e.X, callerName, callerSig, funcs, module, imports)
	case *frontend.TryExpr:
		return validateBudgetContextsInExpr(e.X, callerName, callerSig, funcs, module, imports)
	case *frontend.AwaitExpr:
		return validateBudgetContextsInExpr(e.X, callerName, callerSig, funcs, module, imports)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if err := validateBudgetContextsInExpr(
				field.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		}
	case *frontend.MatchExpr:
		if err := validateBudgetContextsInExpr(
			e.Value,
			callerName,
			callerSig,
			funcs,
			module,
			imports,
		); err != nil {
			return err
		}
		for _, c := range e.Cases {
			if err := validateBudgetContextsInExpr(
				c.Pattern,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInExpr(
				c.Guard,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInExpr(
				c.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		}
	case *frontend.CatchExpr:
		if err := validateBudgetContextsInExpr(
			e.Call,
			callerName,
			callerSig,
			funcs,
			module,
			imports,
		); err != nil {
			return err
		}
		for _, c := range e.Cases {
			if err := validateBudgetContextsInExpr(
				c.Pattern,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInExpr(
				c.Guard,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInExpr(
				c.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		}
	case *frontend.ClosureExpr:
		// Closure declarations are validated as synthetic functions in file.Funcs.
		// Re-validating here under the outer caller budget creates false positives
		// for closures that declare their own budget context.
		return nil
	}
	return nil
}

func validateBudgetSpawnContext(
	call *frontend.CallExpr,
	resolved string,
	callerName string,
	callerSig FuncSig,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) error {
	workerArg := -1
	contextName := ""
	switch resolved {
	case "core.spawn", "core.actor_export":
		workerArg = 0
		contextName = "spawn target"
	case "core.spawn_remote":
		workerArg = 1
		contextName = "spawn_remote target"
	case "core.task_spawn_i32", "core.task_spawn_i32_typed":
		workerArg = 0
		contextName = strings.TrimPrefix(resolved, "core.") + " target"
	case "core.task_spawn_group_i32", "core.task_spawn_group_i32_typed":
		workerArg = 1
		contextName = strings.TrimPrefix(resolved, "core.") + " target"
	}
	if workerArg < 0 || workerArg >= len(call.Args) {
		return nil
	}
	lit, ok := call.Args[workerArg].(*frontend.StringLitExpr)
	if !ok || len(lit.Value) == 0 {
		return nil
	}
	target, err := resolveKnownCallName(
		string(lit.Value),
		funcs,
		module,
		imports,
		call.At,
	)
	if err != nil {
		return err
	}
	targetSig, ok := funcs[target]
	if !ok {
		return nil
	}
	return validateBudgetContextEdge(
		call.At,
		callerName,
		callerSig,
		contextName+" '"+target+"'",
		targetSig,
	)
}

func validateBudgetContextEdge(
	pos frontend.Position,
	callerName string,
	callerSig FuncSig,
	context string,
	targetSig FuncSig,
) error {
	if !targetSig.HasBudget {
		return nil
	}
	required := targetSig.Budget
	if !callerSig.HasBudget {
		return budgetDiagnosticf(
			pos,
			"budget context for %s requires caller '%s' to declare budget at least %d",
			context,
			callerName,
			required,
		)
	}
	if callerSig.Budget < required {
		return budgetDiagnosticf(
			pos,
			"budget context for %s requires caller budget at least %d, got %d",
			context,
			required,
			callerSig.Budget,
		)
	}
	return nil
}

type functionClausePolicy struct {
	hasNoAlloc   bool
	hasNoBlock   bool
	hasRealtime  bool
	hasBudget    bool
	budget       int32
	hasPrivacy   bool
	consentParam string
}

func parseFunctionClausePolicy(fn *frontend.FuncDecl) (functionClausePolicy, error) {
	policy, err := semanticspolicy.ParseFunctionClausePolicy(
		fn,
		constI32,
		privacyDiagnosticf,
	)
	if err != nil {
		return functionClausePolicy{}, err
	}
	return functionClausePolicy{
		hasNoAlloc:   policy.HasNoAlloc,
		hasNoBlock:   policy.HasNoBlock,
		hasRealtime:  policy.HasRealtime,
		hasBudget:    policy.HasBudget,
		budget:       policy.Budget,
		hasPrivacy:   policy.HasPrivacy,
		consentParam: policy.ConsentParam,
	}, nil
}

func validateFunctionPolicyClauses(
	fn *frontend.FuncDecl,
	effects []string,
	paramTypes map[string]string,
	returnType string,
	throwsType string,
	types map[string]*TypeInfo,
) error {
	policy, err := parseFunctionClausePolicy(fn)
	if err != nil {
		return err
	}
	declaredEffects := effectSet(effects)
	if fn.Driver.Interrupt {
		// An interrupt handler may use the checked, single-access device
		// intrinsics. Its declaration still carries the MMIO effect.
		delete(declaredEffects, "mmio")
	}
	hasEffect := func(name string) bool {
		_, ok := declaredEffects[name]
		return ok
	}

	if hasEffect("budget") && !policy.hasBudget {
		return budgetDiagnosticf(
			fn.Pos,
			"uses effect 'budget' requires semantic clause 'budget'",
		)
	}
	if policy.hasBudget && !hasEffect("budget") {
		return budgetDiagnosticf(
			fn.Pos,
			"semantic clause 'budget' requires function '%s' to declare uses effect 'budget'",
			fn.Name,
		)
	}
	if policy.hasNoAlloc && hasEffect("alloc") {
		return effectDiagnosticf(
			fn.Pos,
			"semantic clause 'noalloc' conflicts with declared effect 'alloc'",
		)
	}
	if policy.hasNoBlock {
		if blocked := firstForbiddenEffect(
			declaredEffects,
			[]string{"actors", "control", "io", "link", "mmio", "runtime"},
		); blocked != "" {
			return effectDiagnosticf(
				fn.Pos,
				"semantic clause 'noblock' conflicts with declared effect '%s'",
				blocked,
			)
		}
	}
	if policy.hasRealtime {
		if !policy.hasNoAlloc {
			return effectDiagnosticf(
				fn.Pos,
				"semantic clause 'realtime' requires semantic clause 'noalloc'",
			)
		}
		if !policy.hasNoBlock {
			return effectDiagnosticf(
				fn.Pos,
				"semantic clause 'realtime' requires semantic clause 'noblock'",
			)
		}
		if blocked := firstForbiddenEffect(
			declaredEffects,
			[]string{"actors", "alloc", "control", "io", "link", "mmio", "runtime"},
		); blocked != "" {
			return effectDiagnosticf(
				fn.Pos,
				"semantic clause 'realtime' conflicts with declared effect '%s'",
				blocked,
			)
		}
	}
	if policy.hasPrivacy && !hasEffect("privacy") {
		return privacyDiagnosticf(
			fn.Pos,
			"semantic clause 'privacy' requires function '%s' to declare uses effect 'privacy'",
			fn.Name,
		)
	}
	if hasEffect("privacy") && !policy.hasPrivacy {
		return privacyDiagnosticf(
			fn.Pos,
			"uses effect 'privacy' requires semantic clause 'privacy'",
		)
	}

	signatureHasSecret := typeUsesSecret(returnType, types) ||
		typeUsesSecret(throwsType, types)
	for _, paramType := range paramTypes {
		if typeUsesSecret(paramType, types) {
			signatureHasSecret = true
		}
	}
	if functionDeclSignatureUsesSecret(fn, types) {
		signatureHasSecret = true
	}
	if signatureHasSecret && !policy.hasPrivacy {
		return privacyDiagnosticf(
			fn.Pos,
			"secret types in function signature require semantic clause 'privacy'",
		)
	}
	if signatureHasSecret && policy.consentParam == "" {
		return privacyDiagnosticf(
			fn.Pos,
			"secret types in function signature require semantic clause consent(<token>)",
		)
	}
	if policy.consentParam != "" {
		if !policy.hasPrivacy {
			return privacyDiagnosticf(
				fn.Pos,
				"semantic clause 'consent' requires semantic clause 'privacy'",
			)
		}
		paramType, ok := paramTypes[policy.consentParam]
		if !ok {
			return privacyDiagnosticf(
				fn.Pos,
				"semantic clause 'consent' references unknown parameter '%s'",
				policy.consentParam,
			)
		}
		if paramType != "consent.token" {
			return privacyDiagnosticf(
				fn.Pos,
				"semantic clause 'consent' parameter '%s' must have type consent.token",
				policy.consentParam,
			)
		}
	}
	return nil
}

// ownershipArgRef records canonical call-argument access paths in source order.

var noblockForbiddenCallEffects = semanticspolicy.NoblockForbiddenCallEffects

var realtimeForbiddenCallEffects = semanticspolicy.RealtimeForbiddenCallEffects

func currentCallerSignature(
	effects *effectContext,
	funcs map[string]FuncSig,
) (FuncSig, bool) {
	var zero FuncSig
	if effects == nil || effects.funcName == "" {
		return zero, false
	}
	sig, ok := funcs[effects.funcName]
	if !ok {
		return zero, false
	}
	return sig, true
}

func validateCallAgainstSemanticClauses(
	callerSig FuncSig,
	calleeSig FuncSig,
	calleeName string,
	pos frontend.Position,
) error {
	return validateCallAgainstSemanticClauseTarget(
		callerSig,
		calleeSig,
		fmt.Sprintf("call to '%s'", calleeName),
		pos,
	)
}

func validateCallAgainstSemanticClauseTarget(
	callerSig FuncSig,
	calleeSig FuncSig,
	calleePhrase string,
	pos frontend.Position,
) error {
	if err := validateBudgetedSemanticCallTarget(callerSig, calleeSig, calleePhrase, pos); err != nil {
		return err
	}
	return validateSemanticTargetEffects(callerSig, calleeSig.Effects, calleePhrase, pos)
}

func validateImplicitAllocation(caller FuncSig, operation string, pos frontend.Position) error {
	return validateSemanticTargetEffects(caller, []string{"alloc"}, operation, pos)
}

func validateSemanticTargetEffects(
	callerSig FuncSig,
	effects []string,
	calleePhrase string,
	pos frontend.Position,
) error {
	if !callerSig.HasRealtime && !callerSig.HasNoAlloc && !callerSig.HasNoBlock {
		return nil
	}
	effectSet := semanticspolicy.EffectSet(effects)
	if callerSig.HasRealtime {
		if blocked := semanticspolicy.FirstForbiddenEffect(
			effectSet,
			realtimeForbiddenCallEffects,
		); blocked != "" {
			return fmt.Errorf(
				"%s: semantic clause 'realtime' forbids %s because it is not realtime-safe (effect '%s')",
				frontend.FormatPos(pos),
				calleePhrase,
				blocked,
			)
		}
	}
	if _, allocates := effectSet["alloc"]; callerSig.HasNoAlloc && allocates {
		return fmt.Errorf(
			"%s: semantic clause 'noalloc' forbids %s because it may allocate",
			frontend.FormatPos(pos),
			calleePhrase,
		)
	}
	if callerSig.HasNoBlock {
		blocked := semanticspolicy.FirstForbiddenEffect(effectSet, noblockForbiddenCallEffects)
		if blocked != "" {
			return fmt.Errorf(
				"%s: semantic clause 'noblock' forbids %s because it may block (effect '%s')",
				frontend.FormatPos(pos),
				calleePhrase,
				blocked,
			)
		}
	}
	return nil
}

func validateBudgetedSemanticCallTarget(
	callerSig FuncSig,
	calleeSig FuncSig,
	calleePhrase string,
	pos frontend.Position,
) error {
	if !calleeSig.HasBudget {
		return nil
	}
	required := calleeSig.Budget
	if !callerSig.HasBudget {
		return budgetDiagnosticf(
			pos,
			"budget context for %s requires caller budget at least %d",
			calleePhrase,
			required,
		)
	}
	if callerSig.Budget < required {
		return budgetDiagnosticf(
			pos,
			"budget context for %s requires caller budget at least %d, got %d",
			calleePhrase,
			required,
			callerSig.Budget,
		)
	}
	return nil
}

func validateCallbackClauseCompatibility(
	callbackSig FuncSig,
	calleeSig FuncSig,
	calleeName string,
	pos frontend.Position,
	callbackName string,
) error {
	if err := validateBudgetedSemanticCallTarget(
		calleeSig,
		callbackSig,
		fmt.Sprintf("callback function symbol '%s' for callee '%s'", callbackName, calleeName),
		pos,
	); err != nil {
		return err
	}
	if calleeSig.HasRealtime {
		if blocked := firstFuncSigForbiddenEffect(
			callbackSig,
			realtimeForbiddenCallEffects,
		); blocked != "" {
			return fmt.Errorf(
				"%s: callback function symbol '%s' is not realtime-safe (effect '%s') for callee '%s'",
				frontend.FormatPos(pos),
				callbackName,
				blocked,
				calleeName,
			)
		}
	}
	if calleeSig.HasNoAlloc && funcSigHasEffect(callbackSig, "alloc") {
		return fmt.Errorf(
			"%s: callback function symbol '%s' may allocate but callee '%s' has semantic clause 'noalloc'",
			frontend.FormatPos(pos),
			callbackName,
			calleeName,
		)
	}
	if calleeSig.HasNoBlock {
		if blocked := firstFuncSigForbiddenEffect(
			callbackSig,
			noblockForbiddenCallEffects,
		); blocked != "" {
			return fmt.Errorf(
				("%s: callback function symbol '%s' may block (effect '%s') " +
					"but callee '%s' has semantic clause 'noblock'"),
				frontend.FormatPos(pos),
				callbackName,
				blocked,
				calleeName,
			)
		}
	}
	return nil
}

func funcSigHasEffect(sig FuncSig, effect string) bool {
	return semanticspolicy.FuncSigHasEffect(sig, effect)
}

func actorTaskWorkerBoundaryEffect(sig FuncSig) string {
	return semanticspolicy.ActorTaskWorkerBoundaryEffect(sig)
}

func firstFuncSigForbiddenEffect(sig FuncSig, forbidden []string) string {
	return semanticspolicy.FirstFuncSigForbiddenEffect(sig, forbidden)
}

func hasStrictSemanticCallClauses(sig FuncSig) bool {
	return semanticspolicy.HasStrictSemanticCallClauses(sig)
}

func firstStrictSemanticCallClause(sig FuncSig) string {
	return semanticspolicy.FirstStrictSemanticCallClause(sig)
}

package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// functionHasCanonicalLoopLocalAllocationDropLifecycleV1 identifies the one
// bounded-loop CFG the canonical release lowering proves: a function whose only
// control flow is a single `while`, whose release-bearing locals are all born
// and dropped inside that loop body, and which owns nothing across a signature
// edge. The PLIR verifier re-proves the shape on the CFG itself; this predicate
// only decides whether the function may reach it instead of the quarantine.
//
// It is deliberately narrower than the quarantine it lifts. A function outside
// this shape keeps the old marker, so no existing release lifecycle changes
// route.
func functionHasCanonicalLoopLocalAllocationDropLifecycleV1(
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
	var loop *frontend.WhileStmt
	for _, stmt := range fn.Body {
		while, isWhile := stmt.(*frontend.WhileStmt)
		if !isWhile {
			owns, ok := loopLocalStmtOwnsReleaseV1(stmt, types, module, imports)
			if releaseQuarantineStmtIsStraightLineV1(stmt) && ok && !owns {
				continue
			}
			return false
		}
		if loop != nil {
			return false
		}
		loop = while
	}
	if loop == nil || releaseQuarantineExprContainsControlFlow(loop.Cond) {
		return false
	}
	return loopLocalBodyClosesEveryOwnerV1(loop.Body, types, module, imports)
}

// loopLocalBodyClosesEveryOwnerV1 reports whether the loop body is straight
// line and every release-bearing local it declares is dropped by name later in
// the same body, is mentioned only through an element or field path between its
// declaration and that drop, and is not mentioned at all after it.
//
// The window between birth and drop is deliberately not closed: reading and
// writing the buffer is the reason the allocation exists. It is narrowed to
// element and field paths because those are exactly the mentions the PLIR
// proof can confine to one operation. A bare mention of the name hands the
// owner itself to a call, an aggregate, another local or the runtime, any of
// which can hold it past the drop, and the PLIR proof rejects every one of
// them. Admitting such a shape here would lift the quarantine from a function
// the verifier then refuses, which surfaces as an internal consistency error
// rather than as a diagnostic.
//
// No scan runs before the birth: the checker rejects a redeclaration of a name
// already in scope, so no statement earlier in this body can mention the local
// this one declares.
func loopLocalBodyClosesEveryOwnerV1(
	stmts []frontend.Stmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	owners := map[string]int{}
	dropped := map[string]int{}
	for index, stmt := range stmts {
		if !releaseQuarantineStmtIsStraightLineV1(stmt) {
			return false
		}
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			owns, ok := loopLocalTypeNeedsReleaseV1(value.Type, types, module, imports)
			if !ok {
				return false
			}
			if !owns {
				continue
			}
			// The owner must be born by an allocation here. An initialiser
			// that only receives storage created elsewhere -- a call to a user
			// function returning an owned slice -- is a transfer, and the PLIR
			// proof rejects it as an escaping or borrowed binding. Admitting
			// it here would lift the quarantine from a function the verifier
			// then refuses, which surfaces as an internal consistency error
			// rather than as a diagnostic.
			if !blockLocalBirthIsAllocationV1(value.Value) {
				return false
			}
			if _, exists := owners[value.Name]; exists {
				return false
			}
			owners[value.Name] = index
		case *frontend.DropStmt:
			name, ok := value.Value.(*frontend.IdentExpr)
			if !ok {
				return false
			}
			// The checker resolves the owner of a `drop` to a path. Only a
			// whole local counts here; a field or element path means the drop
			// closes part of an aggregate, which the loop proof does not cover.
			if value.OwnerPath != "" && value.OwnerPath != name.Name {
				return false
			}
			if _, exists := dropped[name.Name]; exists {
				return false
			}
			dropped[name.Name] = index
		}
	}
	if len(owners) == 0 || len(owners) != len(dropped) {
		return false
	}
	for name, birth := range owners {
		death, exists := dropped[name]
		if !exists || death <= birth {
			return false
		}
		for index := birth + 1; index < death; index++ {
			if loopLocalStmtMentionsNameOutsideElementPathV1(stmts[index], name) {
				return false
			}
		}
		for index := death + 1; index < len(stmts); index++ {
			if loopLocalStmtMentionsNameV1(stmts[index], name) {
				return false
			}
		}
	}
	return true
}

// loopLocalStmtMentionsNameOutsideElementPathV1 reports whether a statement
// mentions the named local anywhere other than as the base of an element or
// field path. It is the statement-level half of the birth-to-drop window rule;
// a statement shape this walker does not decompose counts as such a mention, so
// an unhandled node makes the predicate reject rather than admit.
func loopLocalStmtMentionsNameOutsideElementPathV1(
	stmt frontend.Stmt,
	name string,
) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		// Redeclaring the name inside the window would give the drop a second
		// birth to close, which this proof does not cover.
		return value.Name == name ||
			loopLocalExprMentionsNameOutsideElementPathV1(value.Value, name)
	case *frontend.AssignStmt:
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Target, name) ||
			loopLocalExprMentionsNameOutsideElementPathV1(value.Value, name)
	case *frontend.ExprStmt:
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Expr, name)
	case *frontend.PrintStmt:
		// `print(a)` hands the buffer itself to the runtime, and `print(a[0])`
		// hands it an element. The expression walker separates the two.
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Value, name)
	case *frontend.DropStmt:
		// A second drop inside the window is a double free, and dropping any
		// path rooted at the owner closes part of a lifecycle this proof
		// already resolved.
		return loopLocalExprMentionsNameV1(value.Value, name)
	case *frontend.ReturnStmt:
		// Returning anything rooted at the owner moves it across the function
		// signature, which the loop proof cannot speak for.
		return loopLocalExprMentionsNameV1(value.Value, name)
	default:
		return true
	}
}

// loopLocalExprMentionsNameOutsideElementPathV1 reports whether an expression
// mentions the named local in a position that can yield the local itself
// rather than one of its elements or fields.
//
// `a[i]` and `a.len` read through the owner and produce something else, so the
// base position of an index or field access is not such a mention. Every other
// appearance of the bare name is: as a call argument, an aggregate field, an
// assigned value or an index operand it passes the owner on unchanged. Any
// expression shape this walker does not decompose counts as a mention, so an
// unhandled node makes the predicate reject rather than admit.
func loopLocalExprMentionsNameOutsideElementPathV1(
	expr frontend.Expr,
	name string,
) bool {
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.IdentExpr:
		return value.Name == name
	case *frontend.NumberExpr, *frontend.StringLitExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr:
		return false
	case *frontend.BinaryExpr:
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Left, name) ||
			loopLocalExprMentionsNameOutsideElementPathV1(value.Right, name)
	case *frontend.UnaryExpr:
		return loopLocalExprMentionsNameOutsideElementPathV1(value.X, name)
	case *frontend.IndexExpr:
		// The index operand is a separate value; only the base reads through
		// the owner, and only when it names the owner directly. A base that is
		// some larger expression, such as a call that takes the owner, is still
		// walked.
		if !loopLocalExprIsNameV1(value.Base, name) &&
			loopLocalExprMentionsNameOutsideElementPathV1(value.Base, name) {
			return true
		}
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Index, name)
	case *frontend.FieldAccessExpr:
		if loopLocalExprIsNameV1(value.Base, name) {
			return false
		}
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Base, name)
	case *frontend.CallExpr:
		if value.Name == name {
			return true
		}
		for _, arg := range value.Args {
			if loopLocalExprMentionsNameOutsideElementPathV1(arg, name) {
				return true
			}
		}
		return false
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if loopLocalExprMentionsNameOutsideElementPathV1(field.Value, name) {
				return true
			}
		}
		return false
	case *frontend.CatchExpr:
		// A catch reads its call, then the guard and the value of whichever
		// arm accepts the error. The two locals it names -- the success result
		// and the bound error -- are read the same way the match walker reads
		// its scrutinee and result.
		if value.ErrorLocal == name || value.ResultLocal == name ||
			loopLocalExprMentionsNameOutsideElementPathV1(value.Call, name) {
			return true
		}
		for index := range value.Cases {
			catchCase := &value.Cases[index]
			if loopLocalExprMentionsNameOutsideElementPathV1(
				catchCase.Guard,
				name,
			) ||
				loopLocalExprMentionsNameOutsideElementPathV1(
					catchCase.Value,
					name,
				) {
				return true
			}
		}
		return false
	case *frontend.MatchExpr:
		// The scrutinee, then one arm's guard and value: that is everything a
		// match expression reads. Each is put to the same element-path
		// question, so `a[i]` inside an arm stays a read through the owner and
		// a bare `a` there stays a mention of the owner itself.
		if value.ScrutineeLocal == name || value.ResultLocal == name ||
			loopLocalExprMentionsNameOutsideElementPathV1(value.Value, name) {
			return true
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if loopLocalExprMentionsNameOutsideElementPathV1(
				matchCase.Guard,
				name,
			) ||
				loopLocalExprMentionsNameOutsideElementPathV1(
					matchCase.Value,
					name,
				) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func loopLocalExprIsNameV1(expr frontend.Expr, name string) bool {
	ident, isIdent := expr.(*frontend.IdentExpr)
	return isIdent && ident.Name == name
}

// releaseQuarantineStmtIsStraightLineV1 reports whether one statement adds no
// control flow of its own. Every release lifecycle shape proven so far is built
// out of straight-line statements, so a nested branch, loop, match or early
// return leaves the proven shape.
func releaseQuarantineStmtIsStraightLineV1(stmt frontend.Stmt) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return !releaseQuarantineExprContainsControlFlow(value.Value)
	case *frontend.AssignStmt:
		// The target is an expression too, and a compound assignment keeps its
		// original right-hand side in a second field. Both can hide control
		// flow, so neither may go unjudged.
		return !releaseQuarantineExprContainsControlFlow(value.Target) &&
			!releaseQuarantineExprContainsControlFlow(value.Value) &&
			!releaseQuarantineExprContainsControlFlow(value.CompoundValue)
	case *frontend.ExprStmt:
		return !releaseQuarantineExprContainsControlFlow(value.Expr)
	case *frontend.PrintStmt:
		return !releaseQuarantineExprContainsControlFlow(value.Value)
	case *frontend.DropStmt:
		return !releaseQuarantineExprContainsControlFlow(value.Value)
	case *frontend.ReturnStmt:
		return !releaseQuarantineExprContainsControlFlow(value.Value)
	default:
		return false
	}
}

// loopLocalStmtOwnsReleaseV1 reports whether a statement outside the loop
// declares a release-bearing local. Such a local lives across the loop and is
// not the shape the loop proof covers.
func loopLocalStmtOwnsReleaseV1(
	stmt frontend.Stmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, bool) {
	let, isLet := stmt.(*frontend.LetStmt)
	if !isLet {
		return false, true
	}
	return loopLocalTypeNeedsReleaseV1(let.Type, types, module, imports)
}

// loopLocalTypeNeedsReleaseV1 reports whether a declared type carries a release
// lifecycle, and whether the declaration could be resolved at all. An
// unresolved or inferred local type is not assumed harmless: the caller rejects
// the function instead.
func loopLocalTypeNeedsReleaseV1(
	ref frontend.TypeRef,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, bool) {
	name, err := resolveTypeName(&ref, module, imports)
	if err != nil || name == "" {
		return false, false
	}
	return semanticTypeNeedsReleaseLifecycleV1(name, types), true
}

func loopLocalStmtMentionsNameV1(stmt frontend.Stmt, name string) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return value.Name == name || loopLocalExprMentionsNameV1(value.Value, name)
	case *frontend.AssignStmt:
		return loopLocalExprMentionsNameV1(value.Target, name) ||
			loopLocalExprMentionsNameV1(value.Value, name)
	case *frontend.ExprStmt:
		return loopLocalExprMentionsNameV1(value.Expr, name)
	case *frontend.PrintStmt:
		return loopLocalExprMentionsNameV1(value.Value, name)
	case *frontend.DropStmt:
		return loopLocalExprMentionsNameV1(value.Value, name)
	case *frontend.ReturnStmt:
		return loopLocalExprMentionsNameV1(value.Value, name)
	default:
		return true
	}
}

// loopLocalExprMentionsNameV1 reports whether an expression can read the named
// local. Any expression shape this walker does not decompose counts as a
// mention, so an unhandled node makes the predicate reject rather than admit.
func loopLocalExprMentionsNameV1(expr frontend.Expr, name string) bool {
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.IdentExpr:
		return value.Name == name
	case *frontend.NumberExpr, *frontend.StringLitExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr:
		return false
	case *frontend.BinaryExpr:
		return loopLocalExprMentionsNameV1(value.Left, name) ||
			loopLocalExprMentionsNameV1(value.Right, name)
	case *frontend.UnaryExpr:
		return loopLocalExprMentionsNameV1(value.X, name)
	case *frontend.IndexExpr:
		return loopLocalExprMentionsNameV1(value.Base, name) ||
			loopLocalExprMentionsNameV1(value.Index, name)
	case *frontend.FieldAccessExpr:
		return loopLocalExprMentionsNameV1(value.Base, name)
	case *frontend.CallExpr:
		if value.Name == name {
			return true
		}
		for _, arg := range value.Args {
			if loopLocalExprMentionsNameV1(arg, name) {
				return true
			}
		}
		return false
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if loopLocalExprMentionsNameV1(field.Value, name) {
				return true
			}
		}
		return false
	case *frontend.CatchExpr:
		// The same decomposition as the match arm below, over a catch's call
		// and arms. A payload pattern can shadow the name inside one arm's
		// value; counting a read there as a mention anyway only ever refuses
		// more, which is the safe direction.
		if value.ErrorLocal == name || value.ResultLocal == name ||
			loopLocalExprMentionsNameV1(value.Call, name) {
			return true
		}
		for index := range value.Cases {
			catchCase := &value.Cases[index]
			if loopLocalExprMentionsNameV1(catchCase.Guard, name) ||
				loopLocalExprMentionsNameV1(catchCase.Value, name) {
				return true
			}
		}
		return false
	case *frontend.MatchExpr:
		// A match expression reads its scrutinee, then the guard and the value
		// of whichever arm accepts. Those are all of it, so decomposing them is
		// complete. A pattern that binds a payload name equal to the one asked
		// about shadows it inside that arm's value, and a read there names a
		// different value; counting it as a mention anyway only ever refuses
		// more, which is the safe direction.
		if value.ScrutineeLocal == name || value.ResultLocal == name ||
			loopLocalExprMentionsNameV1(value.Value, name) {
			return true
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if loopLocalExprMentionsNameV1(matchCase.Guard, name) ||
				loopLocalExprMentionsNameV1(matchCase.Value, name) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

// CheckedFunctionHasCanonicalLoopLocalAllocationDropLifecycleV1 answers the
// same question for a checked function, so the PLIR builder can tell a
// canonical loop apart from an unproven control-flow release lifecycle.
func CheckedFunctionHasCanonicalLoopLocalAllocationDropLifecycleV1(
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
	return functionHasCanonicalLoopLocalAllocationDropLifecycleV1(
		fn.Decl,
		sig,
		types,
		fn.Module,
		fn.Imports,
	)
}

// releaseLifecycleCrossesFunctionSignatureV1 reports whether the function moves
// a release-bearing value across its own signature: a consumed or inout
// parameter, an owned return, or a thrown payload. A proof that reasons only
// about locals cannot speak for such a function.
func releaseLifecycleCrossesFunctionSignatureV1(
	sig FuncSig,
	types map[string]*TypeInfo,
) bool {
	for index, typeName := range sig.ParamTypes {
		ownership := semanticNormalizeOwnership(
			semanticStringAt(sig.ParamOwnership, index),
		)
		if ownership != "consume" && ownership != "inout" {
			continue
		}
		if semanticTypeNeedsReleaseLifecycleV1(typeName, types) {
			return true
		}
	}
	if semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
		semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) {
		return true
	}
	return semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, types)
}

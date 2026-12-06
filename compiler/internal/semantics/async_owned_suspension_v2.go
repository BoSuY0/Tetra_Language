package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

const asyncOwnedNativeProofBoundaryV2 = "missing proof: protected P68 continuation leaf, " +
	"authenticated WorkerLocal Task owner, native suspension frame with " +
	"completion, failure and cancellation cleanup, native terminal join, and final-image permit"

// validateAsyncOwnedSuspensionBoundaryV2 runs after the existing semantic
// checks. Their type, effect and borrow diagnostics remain authoritative.
// Compiler frame metadata cannot authorize the missing native Task route.
func validateAsyncOwnedSuspensionBoundaryV2(checked *CheckedProgram, stackful bool) error {
	for _, fn := range checked.Funcs {
		if !fn.ExplicitMemoryRuntimeV2 || !fn.Async || fn.Decl == nil {
			continue
		}
		if stackful && canSuspendPlainStack(fn, checked.FuncSigs[fn.Name]) {
			continue
		}
		if err := checkAsyncSuspensionStmtsV2(fn.Name, fn.Decl.Body); err != nil {
			return err
		}
	}
	return nil
}

// Plain continuations keep their existing stack and worker. Moving or
// unwinding an owned value at a Task boundary still requires a checked
// terminal cleanup and release plan.
func canSuspendPlainStack(fn CheckedFunc, sig FuncSig) bool {
	if len(fn.ReleaseBindings) != 0 || sig.ReturnReleaseDescriptor != nil ||
		sig.ThrowReleaseDescriptor != nil {
		return false
	}
	for _, descriptor := range sig.ParamReleaseDescriptors {
		if descriptor != nil {
			return false
		}
	}
	for _, effect := range fn.Effects {
		if effect == "alloc" || effect == "mem" || effect == "island" || effect == "islands" {
			return false
		}
	}
	return true
}

func checkAsyncSuspensionStmtsV2(name string, stmts []frontend.Stmt) error {
	for _, stmt := range stmts {
		var exprs []frontend.Expr
		var bodies [][]frontend.Stmt
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			exprs = []frontend.Expr{s.Value}
		case *frontend.AssignStmt:
			exprs = []frontend.Expr{s.Target, s.Value, s.CompoundValue}
		case *frontend.ReturnStmt:
			exprs = []frontend.Expr{s.Value}
		case *frontend.ThrowStmt:
			exprs = []frontend.Expr{s.Value}
		case *frontend.PrintStmt:
			exprs = []frontend.Expr{s.Value}
		case *frontend.ExprStmt:
			exprs = []frontend.Expr{s.Expr}
		case *frontend.ExpectStmt:
			exprs = []frontend.Expr{s.Cond}
		case *frontend.DropStmt:
			exprs = []frontend.Expr{s.Value}
		case *frontend.FreeStmt:
			exprs = []frontend.Expr{s.Value}
		case *frontend.IfStmt:
			exprs = []frontend.Expr{s.Cond}
			bodies = [][]frontend.Stmt{s.Then, s.Else}
		case *frontend.IfLetStmt:
			exprs = []frontend.Expr{s.Value, s.Pattern}
			bodies = [][]frontend.Stmt{s.Then, s.Else}
		case *frontend.WhileStmt:
			exprs = []frontend.Expr{s.Cond}
			bodies = [][]frontend.Stmt{s.Body}
		case *frontend.ForRangeStmt:
			exprs = []frontend.Expr{s.Start, s.End, s.Iterable}
			bodies = [][]frontend.Stmt{s.Body}
		case *frontend.MatchStmt:
			exprs = []frontend.Expr{s.Value}
			for _, arm := range s.Cases {
				exprs = append(exprs, arm.Pattern, arm.Guard)
				bodies = append(bodies, arm.Body)
			}
		case *frontend.DeferStmt:
			bodies = [][]frontend.Stmt{s.Body}
		case *frontend.UnsafeStmt:
			bodies = [][]frontend.Stmt{s.Body}
		case *frontend.IslandStmt:
			exprs = []frontend.Expr{s.Size}
			bodies = [][]frontend.Stmt{s.Body}
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			continue
		default:
			return fmt.Errorf(
				"ASYNCV2002 async function %q has an unproved suspension statement %T",
				name, stmt,
			)
		}
		if err := checkAsyncSuspensionExprsV2(name, exprs); err != nil {
			return err
		}
		for _, body := range bodies {
			if err := checkAsyncSuspensionStmtsV2(name, body); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkAsyncSuspensionExprsV2(name string, exprs []frontend.Expr) error {
	for _, expr := range exprs {
		if err := checkAsyncSuspensionExprV2(name, expr); err != nil {
			return err
		}
	}
	return nil
}

func checkAsyncSuspensionExprV2(name string, expr frontend.Expr) error {
	var children []frontend.Expr
	switch e := expr.(type) {
	case nil, *frontend.IdentExpr, *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr, *frontend.SomePatternExpr,
		*frontend.EnumCasePatternExpr:
		return nil
	case *frontend.ClosureExpr:
		// Its checked function owns its body and its async marker. This
		// does not grant a capture or function-type release ABI exception.
		return nil
	case *frontend.AwaitExpr:
		return asyncOwnedBoundaryError(name, e.At)
	case *frontend.TryExpr:
		children = []frontend.Expr{e.X}
	case *frontend.UnaryExpr:
		children = []frontend.Expr{e.X}
	case *frontend.BinaryExpr:
		children = []frontend.Expr{e.Left, e.Right}
	case *frontend.CallExpr:
		if IsFutureCombinator(e.Name) {
			return asyncOwnedBoundaryError(name, e.At)
		}
		children = e.Args
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			children = append(children, field.Value)
		}
	case *frontend.FieldAccessExpr:
		children = []frontend.Expr{e.Base}
	case *frontend.IndexExpr:
		children = []frontend.Expr{e.Base, e.Index}
	case *frontend.MatchExpr:
		children = []frontend.Expr{e.Value}
		for _, arm := range e.Cases {
			children = append(children, arm.Pattern, arm.Guard, arm.Value)
		}
	case *frontend.CatchExpr:
		children = []frontend.Expr{e.Call}
		for _, arm := range e.Cases {
			children = append(children, arm.Pattern, arm.Guard, arm.Value)
		}
	default:
		return fmt.Errorf(
			"ASYNCV2002 async function %q has an unproved suspension expression %T",
			name, expr,
		)
	}
	return checkAsyncSuspensionExprsV2(name, children)
}

func asyncOwnedBoundaryError(name string, pos frontend.Position) error {
	return fmt.Errorf("%s: ASYNCV2001 async suspension in %q on explicit --memory-runtime-v2: %s",
		frontend.FormatPos(pos), name, asyncOwnedNativeProofBoundaryV2)
}

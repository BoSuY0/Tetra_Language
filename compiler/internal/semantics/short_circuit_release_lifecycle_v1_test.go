package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// `&&` and `||` were never behind an opaque PLIR boundary the way a match or a
// catch was. They were worse: the builder described them, and described them
// wrongly, walking both operands into one block as if the right one always
// ran. The quarantine's blanket refusal of every function containing one was
// what stood in for the missing edges.
//
// Now that walkShortCircuitBinaryV1 draws them, these pin where the refusal
// narrowed and, just as carefully, where it did not.

func shortCircuit(op frontend.TokenType, left, right frontend.Expr) frontend.Expr {
	return &frontend.BinaryExpr{Left: left, Op: op, Right: right}
}

func boolIdent(name string) frontend.Expr {
	return &frontend.IdentExpr{Name: name}
}

// closedMatchValue is a match expression with an unguarded default, which is
// the cheapest shape that answers true to MatchExpressionIsClosedV1 without a
// type table. It stands for "control flow that rejoins" inside an operand.
func closedMatchValue() frontend.Expr {
	return &frontend.MatchExpr{
		Value: boolIdent("k"),
		Cases: []frontend.MatchExprCase{
			{Default: true, Value: &frontend.NumberExpr{}},
		},
	}
}

// The entry gate is deliberately untouched. Widening it would lift the
// quarantine off every function containing a short circuit anywhere, including
// the ones whose operands the carve-outs below still refuse -- so a short
// circuit still answers "this function has control flow", and the narrowing
// happens only where a shape has been proven.
func TestShortCircuitIsStillControlFlowAtTheQuarantineGate(t *testing.T) {
	for _, test := range []struct {
		name string
		op   frontend.TokenType
	}{
		{name: "and", op: frontend.TokenAmpAmp},
		{name: "or", op: frontend.TokenPipePipe},
	} {
		t.Run(test.name, func(t *testing.T) {
			expr := shortCircuit(test.op, boolIdent("p"), boolIdent("q"))
			if !releaseQuarantineExprContainsControlFlow(expr) {
				t.Fatalf("%s no longer counts as control flow at the gate", test.name)
			}
			if !releaseQuarantineStmtsContainControlFlow(
				[]frontend.Stmt{&frontend.LetStmt{Name: "b", Value: expr}},
			) {
				t.Fatalf("%s no longer trips the statement gate", test.name)
			}
		})
	}
}

// What did narrow: a short circuit whose operands carry nothing now answers
// that its control flow comes back. The rows that answer false are the ones
// whose operands can leave the expression by a path the join does not draw.
func TestShortCircuitControlFlowRejoins(t *testing.T) {
	for _, test := range []struct {
		name string
		expr frontend.Expr
		want bool
	}{
		{
			name: "and over two plain operands",
			expr: shortCircuit(frontend.TokenAmpAmp, boolIdent("p"), boolIdent("q")),
			want: true,
		},
		{
			name: "or over two plain operands",
			expr: shortCircuit(frontend.TokenPipePipe, boolIdent("p"), boolIdent("q")),
			want: true,
		},
		{
			name: "nested short circuits on both sides",
			expr: shortCircuit(
				frontend.TokenAmpAmp,
				shortCircuit(frontend.TokenAmpAmp, boolIdent("p"), boolIdent("q")),
				shortCircuit(frontend.TokenPipePipe, boolIdent("r"), boolIdent("s")),
			),
			want: true,
		},
		{
			// An operand is put to this same question, not to the gate's, so
			// a construct that rejoins is admitted inside one.
			name: "a closed match as the right operand",
			expr: shortCircuit(frontend.TokenAmpAmp, boolIdent("p"), closedMatchValue()),
			want: true,
		},
		{
			// A closure carries a whole function body this walker never
			// enters, so it is refused wherever it appears.
			name: "a closure as the right operand",
			expr: shortCircuit(
				frontend.TokenAmpAmp,
				boolIdent("p"),
				&frontend.ClosureExpr{},
			),
			want: false,
		},
		{
			name: "a closure as the left operand",
			expr: shortCircuit(
				frontend.TokenPipePipe,
				&frontend.ClosureExpr{},
				boolIdent("q"),
			),
			want: false,
		},
		{
			// Every other operator evaluates both sides unconditionally, so
			// it carries whatever its operands carry and nothing is widened
			// for it.
			name: "a non-short-circuit operator over a closure",
			expr: shortCircuit(
				frontend.TokenPlus,
				boolIdent("p"),
				&frontend.ClosureExpr{},
			),
			want: false,
		},
		{
			name: "a non-short-circuit operator over plain operands",
			expr: shortCircuit(frontend.TokenPlus, boolIdent("p"), boolIdent("q")),
			want: true,
		},
		{
			name: "an expression kind the walker does not name",
			expr: shortCircuit(
				frontend.TokenAmpAmp,
				boolIdent("p"),
				newFailClosedUnknownExpr(),
			),
			want: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := releaseQuarantineExprControlFlowRejoinsV1(
				test.expr,
				nil,
				"app.main",
				nil,
			)
			if got != test.want {
				t.Fatalf("rejoins = %t, want %t", got, test.want)
			}
		})
	}
}

// The statement gate is what turns a rejoining expression into a barrier in
// the block-local scan, so each statement kind that carries an expression has
// to route a short circuit to the same answer.
func TestShortCircuitStatementGate(t *testing.T) {
	and := func() frontend.Expr {
		return shortCircuit(frontend.TokenAmpAmp, boolIdent("p"), boolIdent("q"))
	}
	closureAnd := func() frontend.Expr {
		return shortCircuit(frontend.TokenAmpAmp, boolIdent("p"), &frontend.ClosureExpr{})
	}
	for _, test := range []struct {
		name string
		stmt frontend.Stmt
		want bool
	}{
		{
			name: "let over a short circuit",
			stmt: &frontend.LetStmt{Name: "b", Value: and()},
			want: true,
		},
		{
			name: "assignment over a short circuit",
			stmt: &frontend.AssignStmt{Target: boolIdent("b"), Value: and()},
			want: true,
		},
		{
			name: "return of a short circuit",
			stmt: &frontend.ReturnStmt{Value: and()},
			want: true,
		},
		{
			name: "print of a short circuit",
			stmt: &frontend.PrintStmt{Value: and()},
			want: true,
		},
		{
			name: "expression statement of a short circuit",
			stmt: &frontend.ExprStmt{Expr: and()},
			want: true,
		},
		{
			name: "let over a short circuit holding a closure",
			stmt: &frontend.LetStmt{Name: "b", Value: closureAnd()},
			want: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := releaseQuarantineStmtControlFlowRejoinsV1(
				test.stmt,
				nil,
				"app.main",
				nil,
			)
			if got != test.want {
				t.Fatalf("gate = %t, want %t", got, test.want)
			}
		})
	}
}

// Inertness is the other half, and it is a different question: rejoining says
// control comes back, inertness says nothing in the window can leave the frame
// at all. A call satisfies the first and not the second, which is why a call
// written into a short-circuit operand is still refused between a birth and a
// release.
func TestShortCircuitInertness(t *testing.T) {
	for _, test := range []struct {
		name string
		expr frontend.Expr
		want bool
	}{
		{
			name: "and over two plain operands",
			expr: shortCircuit(frontend.TokenAmpAmp, boolIdent("p"), boolIdent("q")),
			want: true,
		},
		{
			name: "or over an index read",
			expr: shortCircuit(
				frontend.TokenPipePipe,
				boolIdent("p"),
				&frontend.IndexExpr{Base: boolIdent("a"), Index: &frontend.NumberExpr{}},
			),
			want: true,
		},
		{
			name: "a call in the right operand",
			expr: shortCircuit(
				frontend.TokenAmpAmp,
				boolIdent("p"),
				&frontend.CallExpr{Name: "side"},
			),
			want: false,
		},
		{
			name: "a call in the left operand",
			expr: shortCircuit(
				frontend.TokenPipePipe,
				&frontend.CallExpr{Name: "side"},
				boolIdent("q"),
			),
			want: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := blockLocalExprIsInertV1(test.expr)
			if got != test.want {
				t.Fatalf("blockLocalExprIsInertV1 = %t, want %t", got, test.want)
			}
		})
	}
}

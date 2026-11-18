package semantics

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// borrowArgStatementCleanupReferenceV2 is the lookup
// BorrowArgStatementCleanupV2 did before it read the functions in place: each
// checked function is copied out of the program first.
func borrowArgStatementCleanupReferenceV2(
	program *CheckedProgram, function string, stmt frontend.Stmt,
) bool {
	if program == nil {
		return false
	}
	for _, fn := range program.Funcs {
		if fn.Name != function || !fn.ExplicitMemoryRuntimeV2 {
			continue
		}
		for _, fact := range fn.BorrowArgTemporariesV2 {
			if fact.Statement == stmt {
				_, terminal := stmt.(*frontend.ReturnStmt)
				return !terminal
			}
		}
	}
	return false
}

func borrowArgFactsForTestV2(stmts ...frontend.Stmt) map[frontend.Expr]BorrowArgTemporaryV2 {
	facts := map[frontend.Expr]BorrowArgTemporaryV2{}
	for index, stmt := range stmts {
		facts[&frontend.IdentExpr{Name: fmt.Sprintf("arg%d", index)}] = BorrowArgTemporaryV2{
			Name:      fmt.Sprintf("tmp%d", index),
			Statement: stmt,
		}
	}
	return facts
}

// Reading the checked functions in place answers like the copying lookup. The
// program below puts the deciding function first, in the middle and last,
// repeats a name with and without the fact, and holds a function that is not
// on the explicit memory runtime, so a lookup that skips, repeats or stops
// early at a position answers differently.
func TestBorrowArgStatementCleanupV2ReadsInPlaceLikeTheCopyingLookup(t *testing.T) {
	plain := &frontend.ExprStmt{}
	let := &frontend.LetStmt{Name: "x"}
	ret := &frontend.ReturnStmt{}
	second := &frontend.ExprStmt{}
	inLegacy := &frontend.ExprStmt{}
	inLater := &frontend.ExprStmt{}
	absent := &frontend.ExprStmt{}
	withNil := &frontend.ExprStmt{}

	program := &CheckedProgram{Funcs: []CheckedFunc{
		{
			Name:                    "first",
			ExplicitMemoryRuntimeV2: true,
			BorrowArgTemporariesV2:  borrowArgFactsForTestV2(plain, ret),
		},
		{
			Name:                   "legacy",
			BorrowArgTemporariesV2: borrowArgFactsForTestV2(inLegacy),
		},
		{
			Name:                    "twice",
			ExplicitMemoryRuntimeV2: true,
			BorrowArgTemporariesV2:  borrowArgFactsForTestV2(second),
		},
		{Name: "bare", ExplicitMemoryRuntimeV2: true},
		{
			Name:                    "middle",
			ExplicitMemoryRuntimeV2: true,
			BorrowArgTemporariesV2:  borrowArgFactsForTestV2(let, second),
		},
		{
			Name:                   "mixed",
			BorrowArgTemporariesV2: borrowArgFactsForTestV2(plain),
		},
		{
			Name:                    "twice",
			ExplicitMemoryRuntimeV2: true,
			BorrowArgTemporariesV2:  borrowArgFactsForTestV2(inLater, ret),
		},
		{
			Name:                    "mixed",
			ExplicitMemoryRuntimeV2: true,
			BorrowArgTemporariesV2:  borrowArgFactsForTestV2(let),
		},
		{
			Name:                    "last",
			ExplicitMemoryRuntimeV2: true,
			BorrowArgTemporariesV2:  borrowArgFactsForTestV2(withNil, nil, inLater),
		},
	}}

	stmts := map[string]frontend.Stmt{
		"plain": plain, "let": let, "return": ret, "second": second,
		"in legacy": inLegacy, "in later": inLater, "absent": absent,
		"beside nil": withNil, "nil": nil,
	}
	names := []string{"first", "legacy", "twice", "bare", "middle", "mixed", "last", "none", ""}
	cleanups := map[string]bool{}
	for _, name := range names {
		for label, stmt := range stmts {
			want := borrowArgStatementCleanupReferenceV2(program, name, stmt)
			if got := BorrowArgStatementCleanupV2(program, name, stmt); got != want {
				t.Fatalf("function %q, statement %s: cleanup = %v, the copying lookup gives %v",
					name, label, got, want)
			}
			if want {
				cleanups[name+"/"+label] = true
			}
		}
	}

	// The answers the program was built to give.
	wantCleanups := []string{
		"first/plain",     // first function
		"twice/second",    // first of two functions of one name
		"twice/in later",  // second of two functions of one name
		"middle/let",      // middle function
		"middle/second",   // a fact that also sits in another function
		"mixed/let",       // the function of that name on the explicit runtime
		"last/beside nil", // last function
		"last/in later",
		"last/nil", // a fact with no statement matches a nil statement
	}
	if len(cleanups) != len(wantCleanups) {
		t.Fatalf("cleanups = %v, want exactly %v", cleanups, wantCleanups)
	}
	for _, key := range wantCleanups {
		if !cleanups[key] {
			t.Fatalf("cleanup %s is missing from %v", key, cleanups)
		}
	}

	// No program, and a program with no functions, have nothing to clean up.
	for name, empty := range map[string]*CheckedProgram{
		"nil program": nil, "no functions": {}, "empty functions": {Funcs: []CheckedFunc{}},
	} {
		if BorrowArgStatementCleanupV2(empty, "first", plain) ||
			borrowArgStatementCleanupReferenceV2(empty, "first", plain) {
			t.Fatalf("%s: a cleanup is reported", name)
		}
	}

	// The lookup reads the program and leaves it as it was.
	if len(program.Funcs) != 9 || program.Funcs[0].Name != "first" ||
		program.Funcs[8].Name != "last" || len(program.Funcs[8].BorrowArgTemporariesV2) != 3 ||
		program.Funcs[1].ExplicitMemoryRuntimeV2 || !program.Funcs[6].ExplicitMemoryRuntimeV2 {
		t.Fatal("the lookup changed the program")
	}
}

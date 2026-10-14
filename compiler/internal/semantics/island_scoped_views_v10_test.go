package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestIslandScopedViewsV10GuardMutations(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*releaseDataflowBoundaryV1, *[]frontend.Stmt)
		want   bool
	}{
		{name: "checked borrowed view", want: true},
		{name: "heap owner result", mutate: func(s *releaseDataflowBoundaryV1, _ *[]frontend.Stmt) {
			sig := s.funcs["view"]
			sig.ReturnOwnership = ""
			s.funcs["view"] = sig
		}},
		{name: "consumed owner", mutate: func(s *releaseDataflowBoundaryV1, _ *[]frontend.Stmt) {
			sig := s.funcs["view"]
			sig.ParamOwnership = []string{"consume"}
			s.funcs["view"] = sig
		}},
		{name: "mutable owner", mutate: func(s *releaseDataflowBoundaryV1, _ *[]frontend.Stmt) {
			sig := s.funcs["view"]
			sig.ParamOwnership = []string{"inout"}
			s.funcs["view"] = sig
		}},
		{name: "async call", mutate: func(s *releaseDataflowBoundaryV1, _ *[]frontend.Stmt) {
			sig := s.funcs["view"]
			sig.Async = true
			s.funcs["view"] = sig
		}},
		{name: "throwing call", mutate: func(s *releaseDataflowBoundaryV1, _ *[]frontend.Stmt) {
			sig := s.funcs["view"]
			sig.ThrowsType = "Int"
			s.funcs["view"] = sig
		}},
		{name: "unknown call", mutate: func(s *releaseDataflowBoundaryV1, _ *[]frontend.Stmt) {
			delete(s.funcs, "view")
		}},
		{name: "direct Island operation", mutate: func(
			s *releaseDataflowBoundaryV1, body *[]frontend.Stmt,
		) {
			s.funcs["core.island_make_u8"] = s.funcs["view"]
			(*body)[0].(*frontend.LetStmt).Value.(*frontend.CallExpr).Name = "core.island_make_u8"
		}},
		{name: "owner release statement", mutate: func(
			_ *releaseDataflowBoundaryV1, body *[]frontend.Stmt,
		) {
			*body = append(*body, &frontend.ExprStmt{Expr: &frontend.CallExpr{
				Name: "drop", Args: []frontend.Expr{&frontend.IdentExpr{Name: "owner"}},
			}})
		}},
		{name: "unproved loop", mutate: func(
			_ *releaseDataflowBoundaryV1, body *[]frontend.Stmt,
		) {
			*body = append(*body, &frontend.WhileStmt{})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			scan := releaseDataflowBoundaryV1{funcs: map[string]FuncSig{
				"view": {
					ReturnType: "[]u8", ReturnOwnership: "borrow",
					ParamTypes: []string{"island"}, ParamOwnership: []string{"borrow"},
				},
			}}
			body := []frontend.Stmt{&frontend.LetStmt{
				Name: "bytes", Value: &frontend.CallExpr{
					Name: "view", Args: []frontend.Expr{&frontend.IdentExpr{Name: "owner"}},
				},
			}}
			if test.mutate != nil {
				test.mutate(&scan, &body)
			}
			if got := scan.islandViewOnlyStmtsV10(body); got != test.want {
				t.Fatalf("scoped view proof = %t, want %t", got, test.want)
			}
		})
	}
	for _, test := range []struct {
		name      string
		canonical bool
		explicit  bool
	}{
		{name: "legacy"},
		{name: "previous Auto", canonical: true},
		{name: "v2 without canonical proof", explicit: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			scan := releaseDataflowBoundaryV1{
				canonicalAggregates: test.canonical, explicitDeferredReleaseV2: test.explicit,
			}
			handled, proved := scan.islandScopedViewsStatementV10(&frontend.IslandStmt{})
			if handled || proved {
				t.Fatal("unselected lane acquired scoped view authority")
			}
		})
	}
}

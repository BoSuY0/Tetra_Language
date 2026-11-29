package semantics

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

type closureObservationStageV12 struct {
	context *closureContextV7
	locals  map[string]frontend.TypeRef
	seq     int
}

func (c *closureContextV7) normalizeClosureObservationsV12(
	body []frontend.Stmt,
) ([]frontend.Stmt, error) {
	stage := &closureObservationStageV12{context: c,
		locals: make(map[string]frontend.TypeRef, len(c.locals))}
	for name, local := range c.locals {
		stage.locals[name] = local.typ
	}
	return stage.block(body)
}

func (s *closureObservationStageV12) branch() *closureObservationStageV12 {
	copy := &closureObservationStageV12{context: s.context, seq: s.seq,
		locals: make(map[string]frontend.TypeRef, len(s.locals))}
	for name, ref := range s.locals {
		copy.locals[name] = ref
	}
	return copy
}

func (s *closureObservationStageV12) infer(expr frontend.Expr) frontend.TypeRef {
	if id, ok := expr.(*frontend.IdentExpr); ok {
		return s.locals[id.Name]
	}
	return s.context.inferType(expr)
}

func (s *closureObservationStageV12) indexedClosureFieldV12(
	call *frontend.CallExpr,
) (*frontend.IndexExpr, frontend.TypeRef, string, *closureEnvironmentV7, bool) {
	if call == nil || len(call.Args) != 1 || len(call.TypeArgs) != 0 ||
		!strings.HasPrefix(call.Name, "__method.") {
		return nil, frontend.TypeRef{}, "", nil, false
	}
	index, ok := call.Args[0].(*frontend.IndexExpr)
	if !ok {
		return nil, frontend.TypeRef{}, "", nil, false
	}
	base := s.infer(index.Base)
	if (base.Kind != frontend.TypeRefSlice && base.Kind != frontend.TypeRefArray) || base.Elem == nil {
		return nil, frontend.TypeRef{}, "", nil, false
	}
	element := *base.Elem
	field := strings.TrimPrefix(call.Name, "__method.")
	signature := s.context.erasedStructFieldsV8(element)[field]
	group := s.context.erasedGroupV8(signature)
	if group == nil {
		return nil, frontend.TypeRef{}, "", nil, false
	}
	return index, element, field, group.env, true
}

func (c *closureContextV7) closureObservationDispatchV12(call *frontend.CallExpr) bool {
	if c == nil || c.program == nil || c.program.erased == nil || call == nil ||
		len(call.Args) != 1 || len(call.TypeArgs) != 0 {
		return false
	}
	field, ok := call.Args[0].(*frontend.FieldAccessExpr)
	if !ok {
		return false
	}
	base, ok := field.Base.(*frontend.IdentExpr)
	if !ok || !strings.HasPrefix(base.Name, closureNamespaceV7+"observe_") {
		return false
	}
	for _, group := range c.program.erased.groups {
		if group != nil && !group.blocked && call.Name == closureEnvironmentInvokeV8(group.env) {
			return true
		}
	}
	return false
}

func (s *closureObservationStageV12) expression(
	expr frontend.Expr,
) (frontend.Expr, []frontend.Stmt, error) {
	var prefix []frontend.Stmt
	var rewrite func(frontend.Expr) (frontend.Expr, error)
	rewrite = func(value frontend.Expr) (frontend.Expr, error) {
		if call, ok := value.(*frontend.CallExpr); ok {
			if index, element, field, env, selected := s.indexedClosureFieldV12(call); selected {
				s.seq++
				name := fmt.Sprintf("%sobserve_%d_%d_%d", closureNamespaceV7,
					call.At.Line, call.At.Col, s.seq)
				prefix = append(prefix, &frontend.LetStmt{At: index.At, Name: name,
					Type: element, Value: index})
				s.locals[name] = element
				call.Name = closureEnvironmentInvokeV8(env)
				call.Args[0] = &frontend.FieldAccessExpr{At: call.At,
					Base: &frontend.IdentExpr{At: index.At, Name: name}, Field: field}
				s.context.markClosureStorageUsedV10(element)
				s.context.markClosureStorageSignatureV12(env.signature)
			}
		}
		return value, visitClosureExprsV7(reflect.ValueOf(value), rewrite)
	}
	if err := visitClosureExprsV7(reflect.ValueOf(&expr).Elem(), rewrite); err != nil {
		return nil, nil, err
	}
	return expr, prefix, nil
}

func (s *closureObservationStageV12) block(
	body []frontend.Stmt,
) ([]frontend.Stmt, error) {
	out := make([]frontend.Stmt, 0, len(body))
	for _, raw := range body {
		var prefix []frontend.Stmt
		var err error
		rewrite := func(expr frontend.Expr) frontend.Expr {
			if err != nil || expr == nil {
				return expr
			}
			var added []frontend.Stmt
			expr, added, err = s.expression(expr)
			prefix = append(prefix, added...)
			return expr
		}
		switch stmt := raw.(type) {
		case *frontend.LetStmt:
			stmt.Value = rewrite(stmt.Value)
		case *frontend.ReturnStmt:
			stmt.Value = rewrite(stmt.Value)
		case *frontend.AssignStmt:
			stmt.Target, stmt.Value = rewrite(stmt.Target), rewrite(stmt.Value)
		case *frontend.DropStmt:
			stmt.Value = rewrite(stmt.Value)
		case *frontend.ExprStmt:
			stmt.Expr = rewrite(stmt.Expr)
		case *frontend.PrintStmt:
			stmt.Value = rewrite(stmt.Value)
		case *frontend.ThrowStmt:
			stmt.Value = rewrite(stmt.Value)
		case *frontend.IfStmt:
			stmt.Cond = rewrite(stmt.Cond)
			if err == nil {
				stmt.Then, err = s.branch().block(stmt.Then)
			}
			if err == nil {
				stmt.Else, err = s.branch().block(stmt.Else)
			}
		case *frontend.WhileStmt:
			stmt.Cond = rewrite(stmt.Cond)
			if err == nil {
				stmt.Body, err = s.branch().block(stmt.Body)
			}
		case *frontend.ForRangeStmt:
			stmt.Start, stmt.End = rewrite(stmt.Start), rewrite(stmt.End)
			stmt.Iterable = rewrite(stmt.Iterable)
			if err == nil {
				branch := s.branch()
				branch.locals[stmt.Name] = frontend.TypeRef{Name: "i32"}
				stmt.Body, err = branch.block(stmt.Body)
			}
		case *frontend.MatchStmt:
			stmt.Value = rewrite(stmt.Value)
			for index := range stmt.Cases {
				stmt.Cases[index].Guard = rewrite(stmt.Cases[index].Guard)
				if err == nil {
					stmt.Cases[index].Body, err = s.branch().block(stmt.Cases[index].Body)
				}
			}
		case *frontend.UnsafeStmt:
			stmt.Body, err = s.branch().block(stmt.Body)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, prefix...)
		out = append(out, raw)
		if stmt, ok := raw.(*frontend.LetStmt); ok {
			ref := stmt.Type
			if ref.Kind == frontend.TypeRefNamed && ref.Name == "" {
				ref = s.infer(stmt.Value)
			}
			s.locals[stmt.Name] = ref
		}
	}
	return out, nil
}

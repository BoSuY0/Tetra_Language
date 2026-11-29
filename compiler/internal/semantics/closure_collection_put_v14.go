package semantics

import (
	"reflect"
	"strconv"

	"tetra_language/compiler/internal/frontend"
)

// A direct record literal put into closure collection storage has the same
// ownership meaning as a named record local followed by its put. The closure
// pass has already consumed every captured function value in the literal, so
// the put is split into that checked named form. Only a local collection root
// with a literal or local index qualifies, so no evaluation order changes.
func (p *closureProgramV7) splitClosureRecordPutsV14() {
	if p == nil || p.erased == nil {
		return
	}
	records := map[string]bool{}
	for _, file := range p.world.Files {
		for _, decl := range file.Structs {
			for _, field := range decl.Fields {
				if field.Type.Kind == frontend.TypeRefNamed &&
					closureCarrierTypeV12(field.Type.Name) {
					records[qualifyName(file.Module, decl.Name)] = true
				}
			}
		}
	}
	if len(records) == 0 {
		return
	}
	for _, file := range p.world.Files {
		for _, fn := range file.Funcs {
			split := &closureRecordPutSplitV14{file: file, records: records}
			split.visit(reflect.ValueOf(fn).Elem())
		}
	}
}

type closureRecordPutSplitV14 struct {
	file    *frontend.FileAST
	records map[string]bool
	next    int
}

var closureStmtListTypeV14 = reflect.TypeOf([]frontend.Stmt(nil))

func (s *closureRecordPutSplitV14) visit(value reflect.Value) {
	switch value.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !value.IsNil() {
			s.visit(value.Elem())
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if value.Type().Field(i).IsExported() {
				s.visit(value.Field(i))
			}
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			s.visit(value.Index(i))
		}
		if value.Type() == closureStmtListTypeV14 && value.CanSet() {
			value.Set(reflect.ValueOf(s.split(value.Interface().([]frontend.Stmt))))
		}
	}
}

func (s *closureRecordPutSplitV14) split(body []frontend.Stmt) []frontend.Stmt {
	var out []frontend.Stmt
	for index, raw := range body {
		assign, ok := raw.(*frontend.AssignStmt)
		literal, record := s.recordPut(assign, ok)
		if !record {
			if out != nil {
				out = append(out, raw)
			}
			continue
		}
		if out == nil {
			out = append(make([]frontend.Stmt, 0, len(body)+1), body[:index]...)
		}
		name := closureNamespaceV7 + "put_v14_" + strconv.Itoa(s.next)
		s.next++
		// Release plans are keyed by source position. The record birth takes
		// the literal position so it never shares the put's authority site.
		out = append(out, &frontend.LetStmt{
			At: literal.At, Name: name, Type: literal.Type, Value: literal,
		})
		assign.Value = &frontend.IdentExpr{At: literal.At, Name: name}
		out = append(out, assign)
	}
	if out == nil {
		return body
	}
	return out
}

func (s *closureRecordPutSplitV14) recordPut(
	assign *frontend.AssignStmt, ok bool,
) (*frontend.StructLitExpr, bool) {
	if !ok || assign == nil || assign.CompoundValue != nil {
		return nil, false
	}
	index, indexed := assign.Target.(*frontend.IndexExpr)
	literal, isLiteral := assign.Value.(*frontend.StructLitExpr)
	if !indexed || !isLiteral || literal.Type.Kind != frontend.TypeRefNamed {
		return nil, false
	}
	if _, root := index.Base.(*frontend.IdentExpr); !root {
		return nil, false
	}
	switch index.Index.(type) {
	case *frontend.IdentExpr, *frontend.NumberExpr:
	default:
		return nil, false
	}
	if literal.At == assign.At {
		return nil, false
	}
	ref := literal.Type
	name, err := resolveTypeName(&ref, s.file.Module, closureImportsV7(s.file))
	return literal, err == nil && s.records[name]
}

package tsir

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	f "tetra_language/compiler/frontend/syntax"
)

// Reconstruct the semantic checker's input from an ordered, single-use graph.
// There is no parsing, text interpolation or path resolution of guest data.
// Re-emitting the graph catches ignored operands and non-canonical field values.
func (u Unit) bind(path string) (*f.FileAST, error) {
	if !validName(u.Name) || len(u.Code) == 0 || len(u.Code) > maxWireNodes {
		return nil, fmt.Errorf("TSIR: invalid unit %q", u.Name)
	}
	values := make([]any, len(u.Code)+1)
	depth := make([]int, len(values))
	for i, v := range u.Code {
		if len(v.Args) > maxUnitArgs || len(v.Labels) > maxUnitArgs {
			return nil, fmt.Errorf("TSIR: too many operands in %s", u.Name)
		}
		at := f.Position{File: path, Line: i + 1, Col: 1}
		args := make([]any, len(v.Args))
		for n, id := range v.Args {
			if id == 0 {
				continue
			}
			if id > Ref(i) || values[id] == nil || depth[id] >= maxUnitDepth {
				return nil, fmt.Errorf("TSIR: invalid operand %d at %s:%d", id, u.Name, i+1)
			}
			depth[i+1] = max(depth[i+1], depth[id]+1)
			args[n], values[id] = values[id], nil
		}
		value, err := bindDefinition(at, v, args)
		if err != nil {
			return nil, fmt.Errorf("TSIR: %s:%d %s: %w", u.Name, i+1, v.Op, err)
		}
		values[i+1] = value
	}
	file, ok := values[len(u.Code)].(*f.FileAST)
	if !ok {
		return nil, fmt.Errorf("TSIR: missing module root")
	}
	file.Module = u.Name
	again, err := CompileUnit(file)
	if err != nil {
		return nil, err
	}
	equal := func(x, y Definition) bool {
		return x.Op == y.Op && x.Name == y.Name && x.Type == y.Type && x.Bits == y.Bits &&
			slices.Equal(x.Labels, y.Labels) && slices.Equal(x.Args, y.Args)
	}
	if !slices.EqualFunc(again.Code, u.Code, equal) {
		return nil, fmt.Errorf("TSIR: non-canonical unit %q", u.Name)
	}
	return file, nil
}

func named(at f.Position, name string) f.TypeRef {
	return f.TypeRef{At: at, Kind: f.TypeRefNamed, Name: name}
}

func bindType(at f.Position, typ string) (f.TypeRef, error) {
	if typ == "" {
		return f.TypeRef{}, nil
	}
	t := f.TypeRef{At: at}
	switch {
	case strings.HasPrefix(typ, "[]"):
		typ, t.Kind = typ[2:], f.TypeRefSlice
	case strings.HasPrefix(typ, "?"):
		typ, t.Kind = typ[1:], f.TypeRefOptional
	}
	if !validName(typ) {
		return t, fmt.Errorf("invalid type %q", typ)
	}
	elem := named(at, typ)
	if t.Kind == f.TypeRefNamed {
		return elem, nil
	}
	t.Elem = &elem
	return t, nil
}

func operator(name string, unary bool) f.TokenType {
	ops := []f.TokenType{
		f.TokenPlus, f.TokenMinus, f.TokenStar, f.TokenSlash, f.TokenPercent,
		f.TokenGreater, f.TokenGreaterEq, f.TokenLess, f.TokenLessEq, f.TokenBangEq,
		f.TokenEqEq, f.TokenAmpAmp, f.TokenPipePipe, f.TokenAmp, f.TokenPipe, f.TokenCaret,
		f.TokenShiftLeft, f.TokenShiftRight,
	}
	if unary {
		ops = []f.TokenType{f.TokenMinus, f.TokenBang, f.TokenTilde}
	}
	for _, op := range ops {
		if f.TokenName(op) == name {
			return op
		}
	}
	return 0
}

func identifier(s string) bool { return validName(s) && !strings.Contains(s, ".") }

func bindDefinition(at f.Position, v Definition, args []any) (any, error) {
	invalid := errors.New("invalid operands")
	n := len(args)
	var bad bool
	expr := func(i int) f.Expr {
		if i < n {
			if value, ok := args[i].(f.Expr); ok {
				return value
			}
		}
		bad = true
		return nil
	}
	region := func(i int) []f.Stmt {
		if i < n {
			if body, ok := args[i].([]f.Stmt); ok {
				return body
			}
		}
		bad = true
		return nil
	}
	var result any
	name := v.Name
	typ := func() f.TypeRef {
		t, err := bindType(at, v.Type)
		if err != nil {
			bad = true
		}
		return t
	}
	switch v.Op {
	case "bound":
		switch name {
		case "<", ">", "<=", ">=", "==":
			result = f.IntegerBound{Op: name, Negative: v.Type == "true", Magnitude: v.Bits}
		default:
			return nil, invalid
		}
	case "clause":
		if !identifier(name) || n != 1 {
			return nil, invalid
		}
		clause := f.SemanticClause{At: at, Name: name}
		if args[0] != nil {
			clause.Value = expr(0)
		}
		result = clause
	case "load":
		if !identifier(name) {
			return nil, invalid
		}
		result = &f.IdentExpr{At: at, Name: name}
	case "member":
		if !identifier(name) {
			return nil, invalid
		}
		result = &f.FieldAccessExpr{At: at, Base: expr(0), Field: name}
	case "index":
		result = &f.IndexExpr{At: at, Base: expr(0), Index: expr(1)}
	case "bytes":
		result = &f.StringLitExpr{At: at, Value: []byte(name)}
	case "integer":
		x := f.NewDecimalNumberExpr(at, v.Bits)
		for s := f.IntegerLiteralSuffixNone; s <= f.IntegerLiteralSuffixUSize; s++ {
			if s.String() == v.Type {
				x.Literal.Suffix = s
				break
			}
		}
		result = x
	case "float":
		result = &f.FloatExpr{At: at, Bits: v.Bits, F32: v.Type == "f32", Explicit: v.Type != ""}
	case "bool":
		result = &f.BoolLitExpr{At: at, Value: v.Bits == 1}
	case "void":
		result = &f.UnitExpr{At: at}
	case "binary", "unary":
		op := operator(name, v.Op == "unary")
		if op == 0 {
			return nil, invalid
		}
		if v.Op == "binary" {
			result = &f.BinaryExpr{At: at, Op: op, Left: expr(0), Right: expr(1)}
		} else {
			result = &f.UnaryExpr{At: at, Op: op, X: expr(0)}
		}
	case "invoke":
		if strings.HasPrefix(name, "core.") && name != "core.make_u8" {
			return nil, fmt.Errorf("unsupported Surface intrinsic %q", name)
		}
		if len(v.Labels) != 0 && len(v.Labels) != n {
			return nil, invalid
		}
		call := &f.CallExpr{At: at, Name: name, ArgLabels: slices.Clone(v.Labels)}
		if name == f.CastCall {
			if n != 1 || v.Type == "" {
				return nil, invalid
			}
			call.TypeArgs = []f.TypeRef{typ()}
		} else if !validName(name) {
			return nil, invalid
		}
		for i := range args {
			call.Args = append(call.Args, expr(i))
		}
		result = call
	case "construct":
		if len(v.Labels) != n || !validName(v.Type) {
			return nil, invalid
		}
		x := &f.StructLitExpr{At: at, Type: typ()}
		for i, label := range v.Labels {
			if !identifier(label) {
				return nil, invalid
			}
			x.Fields = append(x.Fields, f.StructFieldInit{At: at, Name: label, Value: expr(i)})
		}
		result = x
	case "select":
		if n < 3 || n%2 == 0 {
			return nil, invalid
		}
		x := &f.MatchExpr{At: at, Value: expr(0)}
		for i := 1; i < n; i += 2 {
			arm := f.MatchExprCase{At: at, Default: args[i] == nil, Value: expr(i + 1)}
			if !arm.Default {
				arm.Pattern = expr(i)
			}
			x.Cases = append(x.Cases, arm)
		}
		result = x
	case "local":
		if !identifier(name) {
			return nil, invalid
		}
		result = &f.LetStmt{At: at, Name: name, Type: typ(), Value: expr(0),
			Mutable: v.Bits&1 != 0, Const: v.Bits&2 != 0}
	case "store":
		result = &f.AssignStmt{At: at, Target: expr(0), Value: expr(1)}
	case "print":
		result = &f.PrintStmt{At: at, Value: expr(0)}
	case "return":
		result = &f.ReturnStmt{At: at, Value: expr(0)}
	case "eval":
		result = &f.ExprStmt{At: at, Expr: expr(0)}
	case "if":
		result = &f.IfStmt{At: at, Cond: expr(0), Then: region(1), Else: region(2)}
	case "bind":
		if !identifier(name) {
			return nil, invalid
		}
		x := &f.IfLetStmt{At: at, Name: name, Value: expr(0), Then: region(1), Else: region(2)}
		if v.Bits == 1 {
			x.ValueLocal = f.GuardLocal
		}
		result = x
	case "loop":
		result = &f.WhileStmt{At: at, Cond: expr(0), Body: region(1)}
	case "range":
		if !identifier(name) {
			return nil, invalid
		}
		result = &f.ForRangeStmt{At: at, Name: name, Start: expr(0), End: expr(1), Body: region(2)}
	case "break":
		result = &f.BreakStmt{At: at}
	case "continue":
		result = &f.ContinueStmt{At: at}
	case "region":
		var body []f.Stmt
		for _, a := range args {
			s, ok := a.(f.Stmt)
			if !ok {
				return nil, invalid
			}
			body = append(body, s)
		}
		result = body
	default:
		return bindDeclaration(at, v, args)
	}
	if bad {
		return nil, invalid
	}
	return result, nil
}

func bindDeclaration(at f.Position, v Definition, args []any) (any, error) {
	invalid := fmt.Errorf("invalid declaration %q", v.Name)
	if v.Op == "import" {
		if !validName(v.Name) || v.Type != "" && !identifier(v.Type) {
			return nil, invalid
		}
		return f.ImportDecl{At: at, Path: v.Name, Alias: v.Type}, nil
	}
	if v.Op == "module" {
		file := &f.FileAST{Path: at.File}
		for _, a := range args {
			switch d := a.(type) {
			case f.ImportDecl:
				file.Imports = append(file.Imports, d)
			case *f.StructDecl:
				file.Structs = append(file.Structs, d)
			case *f.GlobalDecl:
				file.Globals = append(file.Globals, d)
			case *f.FuncDecl:
				file.Funcs = append(file.Funcs, d)
			default:
				return nil, invalid
			}
		}
		return file, nil
	}
	if !identifier(v.Name) {
		return nil, invalid
	}
	t, err := bindType(at, v.Type)
	if err != nil {
		return nil, err
	}
	pub := v.Bits == 1
	switch v.Op {
	case "field":
		if v.Type == "" {
			return nil, invalid
		}
		return f.FieldDecl{At: at, Name: v.Name, Type: t, Public: pub}, nil
	case "record":
		s := &f.StructDecl{At: at, Name: v.Name, Public: pub, Repr: f.StructReprDefault}
		for _, arg := range args {
			field, ok := arg.(f.FieldDecl)
			if !ok {
				return nil, invalid
			}
			s.Fields = append(s.Fields, field)
		}
		return s, nil
	case "constant":
		if len(args) != 1 {
			return nil, invalid
		}
		x, ok := args[0].(f.Expr)
		if !ok {
			return nil, invalid
		}
		return &f.GlobalDecl{At: at, Name: v.Name, Type: t, Const: true, Public: pub, Init: x}, nil
	case "param":
		if len(args) == 0 || len(v.Labels) != 1 || v.Type == "" {
			return nil, invalid
		}
		for _, arg := range args[1:] {
			b, ok := arg.(f.IntegerBound)
			if !ok {
				return nil, invalid
			}
			t.Where = append(t.Where, b)
		}
		switch v.Labels[0] {
		case "", "inout", "borrow", "consume":
		default:
			return nil, invalid
		}
		x, ok := args[0].(f.Expr)
		if !ok && args[0] != nil {
			return nil, invalid
		}
		return f.ParamDecl{At: at, Name: v.Name, Type: t, Ownership: v.Labels[0], Default: x}, nil
	case "fn":
		if len(args) == 0 || v.Type == "" {
			return nil, invalid
		}
		body, ok := args[len(args)-1].([]f.Stmt)
		if !ok {
			return nil, invalid
		}
		fn := &f.FuncDecl{Pos: at, Name: v.Name, ReturnType: t, Public: pub, Body: body}
		for _, label := range v.Labels {
			if name, ok := strings.CutPrefix(label, "service:"); ok {
				if !pub || !identifier(name) || v.Name == "main" {
					return nil, invalid
				}
				fn.Service = name
			} else if name, ok := strings.CutPrefix(label, "throws:"); ok {
				fn.Throws, err = bindType(at, name)
				if err != nil || name == "" {
					return nil, invalid
				}
				fn.HasThrows = true
			} else {
				fn.Uses = append(fn.Uses, label)
			}
		}
		for _, arg := range args[:len(args)-1] {
			if clause, ok := arg.(f.SemanticClause); ok {
				fn.SemanticClauses = append(fn.SemanticClauses, clause)
				continue
			}
			param, ok := arg.(f.ParamDecl)
			if !ok {
				return nil, invalid
			}
			fn.Params = append(fn.Params, param)
		}
		return fn, nil
	}
	return nil, invalid
}

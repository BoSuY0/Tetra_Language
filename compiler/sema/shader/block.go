package shader

import (
	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/renderir"
)

type operand struct {
	id  ir.Value
	typ ir.Type
}

type code struct {
	*checker
	block *ir.Block
	env   *scope
}

func (c code) emit(op ir.Op, typ ir.Type, imm uint32, args ...operand) operand {
	i := ir.Instruction{Op: op, Type: typ, Imm: imm}
	if typ != ir.Void {
		c.lastID++
		i.ID = c.lastID
	}
	for _, arg := range args {
		i.Args = append(i.Args, arg.id)
	}
	c.block.Instructions = append(c.block.Instructions, i)
	return operand{id: i.ID, typ: typ}
}

func (c code) operation(
	pos frontend.Position, op ir.Op, shape ir.Type, args ...operand,
) (operand, error) {
	types := make([]ir.Type, len(args))
	for i, arg := range args {
		types[i] = arg.typ
	}
	result, err := ir.Infer(op, types, shape)
	if err != nil {
		return operand{}, errorAt(pos, "%v", err)
	}
	return c.emit(op, result, 0, args...), nil
}

func (c code) child(block *ir.Block) code {
	return code{checker: c.checker, block: block, env: &scope{
		parent: c.env, names: make(map[string]symbol),
	}}
}

func (c code) statements(body []frontend.Stmt) (bool, error) {
	done := false
	for _, stmt := range body {
		if done {
			return false, errorAt(stmt.Pos(), "unreachable shader statement")
		}
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			if err := c.local(s); err != nil {
				return false, err
			}
		case *frontend.ReturnStmt:
			returned, err := c.results(s)
			if err != nil {
				return false, err
			}
			c.block.Return, done = returned, true
		case *frontend.IfStmt:
			var err error
			done, err = c.selection(s)
			if err != nil {
				return false, err
			}
		case *frontend.AssignStmt:
			if err := c.store(s); err != nil {
				return false, err
			}
		default:
			return false, errorAt(stmt.Pos(), "statement %T is not allowed in a pure shader", stmt)
		}
	}
	return done, nil
}

func (c code) local(s *frontend.LetStmt) error {
	if _, exists := c.env.names[s.Name]; exists || s.Name == "TargetCaps" {
		return errorAt(s.At, "duplicate or reserved shader local %q", s.Name)
	}
	if s.Mutable {
		return errorAt(s.At, "shader locals must be immutable")
	}
	t := ir.Void
	if s.Type.Name != "" || s.Type.Kind != frontend.TypeRefNamed {
		var err error
		t, err = valueType(s.Type)
		if err != nil {
			return err
		}
	}
	value, err := c.expect(s.Value, t)
	if err != nil {
		return err
	}
	c.env.names[s.Name] = symbol{result: value}
	return nil
}

func (c code) results(s *frontend.ReturnStmt) (*ir.Return, error) {
	exprs := []frontend.Expr{s.Value}
	switch e := s.Value.(type) {
	case nil, *frontend.UnitExpr:
		exprs = nil
	case *frontend.CallExpr:
		if e.Name == frontend.TupleLiteralCall {
			exprs = e.Args
		}
	}
	if len(exprs) != len(c.kernel.Outputs) {
		return nil, errorAt(s.At, "shader must return %d values", len(c.kernel.Outputs))
	}
	r := new(ir.Return)
	for n, expr := range exprs {
		v, err := c.expect(expr, c.kernel.Outputs[n])
		if err != nil {
			return nil, err
		}
		r.Values = append(r.Values, v.id)
	}
	return r, nil
}

func (c code) selection(s *frontend.IfStmt) (bool, error) {
	if s.Comptime {
		test, err := capabilityExpr(s.Cond, c.caps)
		if err != nil {
			return false, err
		}
		active := s.Else
		if test {
			active = s.Then
		}
		return c.child(c.block).statements(active)
	}
	cond, err := c.expect(s.Cond, ir.Bool)
	if err != nil {
		return false, err
	}
	var branch ir.Selection
	a, err := c.child(&branch.Then).statements(s.Then)
	if err != nil {
		return false, err
	}
	b, err := c.child(&branch.Else).statements(s.Else)
	if err != nil {
		return false, err
	}
	c.block.Instructions = append(c.block.Instructions, ir.Instruction{
		Op: ir.If, Args: []ir.Value{cond.id}, Selection: &branch,
	})
	return a && b, nil
}

func (c code) store(s *frontend.AssignStmt) error {
	index, ok := s.Target.(*frontend.IndexExpr)
	if !ok || c.kernel.Stage != ir.Compute || s.Op != 0 {
		return errorAt(s.At, "only indexed storage writes are allowed in a compute shader")
	}
	buffer, ok := c.storage(index.Base)
	if !ok {
		return errorAt(s.At, "shader writes require a storage binding")
	}
	i, err := c.expect(index.Index, ir.U32)
	if err != nil {
		return err
	}
	value, err := c.expect(s.Value, buffer.result.typ)
	if err != nil {
		return err
	}
	c.emit(ir.Store, ir.Void, buffer.slot, i, value)
	return nil
}

func (c code) storage(expr frontend.Expr) (symbol, bool) {
	if id, ok := expr.(*frontend.IdentExpr); ok {
		if s, ok := c.env.lookup(id.Name); ok && s.kind == ir.Storage {
			return s, true
		}
	}
	return symbol{}, false
}

package spirv

import ir "tetra_language/compiler/ir/renderir"

// block returns true if no path from the block reaches its successor.
func (m *emitter) block(b ir.Block) bool {
	for _, i := range b.Instructions {
		if i.Op == ir.If {
			if m.selection(i) {
				return true
			}
			continue
		}
		m.instruction(i)
	}
	if b.Return != nil {
		for i, v := range b.Return.Values {
			m.body.add(opStore, m.outputs[i], m.values[v].id)
		}
		m.body.add(opReturn)
		return true
	}
	return false
}

func (m *emitter) selection(i ir.Instruction) bool {
	a, b, merge := m.id(), m.id(), m.id()
	m.body.add(opSelectionMerge, merge, 0)
	m.body.add(opBranchConditional, m.values[i.Args[0]].id, a, b)
	m.label(a)
	thenReturn := m.block(i.Selection.Then)
	if !thenReturn {
		m.body.add(opBranch, merge)
	}
	m.label(b)
	elseReturn := m.block(i.Selection.Else)
	if !elseReturn {
		m.body.add(opBranch, merge)
	}
	m.label(merge)
	if thenReturn && elseReturn {
		m.body.add(opUnreachable)
		return true
	}
	return false
}

func (m *emitter) instruction(i ir.Instruction) {
	typ := m.typ(i.Type)
	var id uint32
	switch i.Op {
	case ir.Const:
		id = m.literal(i.Type, i.Imm)
	case ir.InputOp:
		id = m.result(opLoad, typ, m.inputs[i.Imm])
	case ir.Push:
		p := m.access(m.push, typ, m.literal(ir.U32, i.Imm))
		id = m.result(opLoad, typ, p)
	case ir.Load:
		r := m.resources[i.Imm]
		switch m.kernel.Bindings[i.Imm].Kind {
		case ir.Uniform:
			p := m.access(r, typ, m.literal(ir.U32, 0))
			id = m.result(opLoad, typ, p)
		case ir.Storage:
			id = m.storage(i, m.values[i.Args[0]].id)
		default:
			id = m.result(opLoad, typ, r.id)
		}
	case ir.Store:
		m.storage(i, m.values[i.Args[0]].id)
		return
	default:
		id = m.operation(i, typ)
	}
	m.values[i.ID] = value{id: id, typ: i.Type}
}

func (m *emitter) access(r resource, t uint32, indices ...uint32) uint32 {
	return m.result(opAccessChain, m.ptr(r.class, t), append([]uint32{r.id}, indices...)...)
}

// An out-of-range read returns zero. An out-of-range write has no effect.
func (m *emitter) storage(i ir.Instruction, index uint32) uint32 {
	r := m.resources[i.Imm]
	t := m.kernel.Bindings[i.Imm].Type
	typ := m.typ(t)
	length := m.result(opArrayLength, m.typ(ir.U32), r.id, 0)
	inRange := m.result(opULessThan, m.typ(ir.Bool), index, length)
	start, inside, merge := m.current, m.id(), m.id()
	m.body.add(opSelectionMerge, merge, 0)
	m.body.add(opBranchConditional, inRange, inside, merge)
	m.label(inside)
	ptr := m.access(r, typ, m.literal(ir.U32, 0), index)
	var loaded uint32
	if i.Op == ir.Load {
		loaded = m.result(opLoad, typ, ptr)
	} else {
		m.body.add(opStore, ptr, m.values[i.Args[1]].id)
	}
	m.body.add(opBranch, merge)
	m.label(merge)
	if i.Op == ir.Load {
		return m.result(opPhi, typ, loaded, inside, m.zero(t), start)
	}
	return 0
}

func (m *emitter) operation(i ir.Instruction, typ uint32) uint32 {
	args := make([]uint32, len(i.Args))
	for n, id := range i.Args {
		args[n] = m.values[id].id
	}
	t := m.values[i.Args[0]].typ
	switch i.Op {
	case ir.Compose:
		return m.result(opCompositeConstruct, typ, args...)
	case ir.Extract:
		return m.result(opCompositeExtract, typ, args[0], i.Imm)
	case ir.Cast:
		return m.cast(args[0], t, i.Type)
	case ir.Mul:
		switch {
		case t == ir.Mat4 && i.Type == ir.Mat4:
			return m.result(opMatrixTimesMatrix, typ, args...)
		case t == ir.Mat4:
			return m.result(opMatrixTimesVector, typ, args...)
		case m.values[i.Args[1]].typ == ir.Mat4:
			return m.result(opVectorTimesMatrix, typ, args...)
		}
	case ir.Fwidth:
		if !m.derivatives {
			m.capabilities.add(opCapability, capDerivativeControl)
			m.derivatives = true
		}
		return m.result(opFwidthFine, typ, args[0])
	case ir.Sample:
		if m.sampledImage == 0 {
			m.sampledImage = m.id()
			m.declarations.add(opTypeSampledImage, m.sampledImage, m.typ(ir.Texture2D))
		}
		sampled := m.result(opSampledImage, m.sampledImage, args[0], args[1])
		return m.result(opImageSampleExplicitLOD, typ, sampled, args[2],
			imageOperandsLOD, m.literal(ir.F32, 0))
	case ir.Div, ir.Rem:
		if t.IsInt() {
			return m.integerDivision(i.Op, t, args[0], args[1])
		}
	case ir.Abs:
		if t == ir.I32 {
			negative := m.result(opSLessThan, m.typ(ir.Bool), args[0], m.zero(t))
			return m.result(opSelect, typ, negative, m.result(opSNegate, typ, args[0]), args[0])
		}
	}
	if ext := extendedOp(i.Op, t); ext != 0 {
		if m.glsl == 0 {
			m.glsl = m.id()
			m.imports.add(opExtInstImport, withString([]uint32{m.glsl}, "GLSL.std.450")...)
		}
		return m.result(opExtInst, typ, append([]uint32{m.glsl, ext}, args...)...)
	}
	return m.result(coreOp(i.Op, t), typ, args...)
}

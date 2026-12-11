package spirv

import ir "tetra_language/compiler/ir/renderir"

func (m *emitter) entryPoint(fn uint32) {
	var model uint32
	switch m.kernel.Stage {
	case ir.Vertex:
		model = modelVertex
	case ir.Fragment:
		model = modelFragment
		m.modes.add(opExecutionMode, fn, modeOriginUpperLeft)
	case ir.Compute:
		model = modelCompute
		w := m.kernel.WorkgroupSize
		m.modes.add(opExecutionMode, fn, modeLocalSize, w[0], w[1], w[2])
	}
	args := withString([]uint32{model, fn}, m.kernel.Name)
	args = append(args, m.inputs...)
	args = append(args, m.outputs...)
	m.entry.add(opEntryPoint, args...)
}

func (m *emitter) signature() {
	for _, in := range m.kernel.Inputs {
		id := m.global(classInput, m.typ(in.Type))
		m.inputs = append(m.inputs, id)
		switch in.Builtin {
		case ir.FragCoord:
			m.annotations.add(opDecorate, id, decBuiltin, builtinFragCoord)
		case ir.VertexIndex:
			m.annotations.add(opDecorate, id, decBuiltin, builtinVertexIndex)
		case ir.InstanceIndex:
			m.annotations.add(opDecorate, id, decBuiltin, builtinInstanceIndex)
		case ir.GlobalID:
			m.annotations.add(opDecorate, id, decBuiltin, builtinGlobalID)
		default:
			m.annotations.add(opDecorate, id, decLocation, in.Location)
			if m.kernel.Stage == ir.Fragment && in.Type.IsInt() {
				m.annotations.add(opDecorate, id, decFlat)
			}
		}
	}
	for i, t := range m.kernel.Outputs {
		id := m.global(classOutput, m.typ(t))
		m.outputs = append(m.outputs, id)
		switch {
		case m.kernel.Stage == ir.Fragment:
			m.annotations.add(opDecorate, id, decLocation, 0)
		case i == 0:
			m.annotations.add(opDecorate, id, decBuiltin, builtinPosition)
		default:
			m.annotations.add(opDecorate, id, decLocation, uint32(i-1))
		}
	}
	for _, b := range m.kernel.Bindings {
		r := m.binding(b)
		m.resources = append(m.resources, r)
		m.annotations.add(opDecorate, r.id, decDescriptorSet, b.Set)
		m.annotations.add(opDecorate, r.id, decBinding, b.Slot)
	}
	if len(m.kernel.PushConstants) != 0 {
		block := m.id()
		m.annotations.add(opDecorate, block, decBlock)
		members := []uint32{block}
		for i, p := range m.kernel.PushConstants {
			m.blockMember(block, uint32(i), p.Offset, p.Type)
			members = append(members, m.typ(p.Type))
		}
		m.declarations.add(opTypeStruct, members...)
		m.push = resource{m.global(classPushConstant, block), classPushConstant}
	}
}

func (m *emitter) binding(b ir.Binding) resource {
	t := m.typ(b.Type)
	if b.Kind == ir.Texture || b.Kind == ir.Filter {
		return resource{m.global(classUniformConstant, t), classUniformConstant}
	}
	class := uint32(classUniform)
	block := m.id()
	m.annotations.add(opDecorate, block, decBlock)
	m.blockMember(block, 0, 0, b.Type)
	if b.Kind == ir.Storage {
		class = classStorageBuffer
		t = m.array(b.Type)
		if m.kernel.Stage != ir.Compute {
			m.annotations.add(opMemberDecorate, block, 0, decNonWritable)
		}
	}
	m.declarations.add(opTypeStruct, block, t)
	return resource{m.global(class, block), class}
}

func (m *emitter) blockMember(block, member, offset uint32, t ir.Type) {
	m.annotations.add(opMemberDecorate, block, member, decOffset, offset)
	if t == ir.Mat4 {
		m.annotations.add(opMemberDecorate, block, member, decColMajor)
		m.annotations.add(opMemberDecorate, block, member, decMatrixStride, 16)
	}
}

func (m *emitter) array(t ir.Type) uint32 {
	if id := m.arrays[t]; id != 0 {
		return id
	}
	id := m.id()
	m.declarations.add(opTypeRuntimeArray, id, m.typ(t))
	m.annotations.add(opDecorate, id, decArrayStride, t.Stride())
	m.arrays[t] = id
	return id
}

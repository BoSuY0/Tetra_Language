// Package spirv emits SPIR-V directly from checked RenderIR.
package spirv

import (
	"encoding/binary"
	"fmt"

	ir "tetra_language/compiler/ir/renderir"
)

// Materializer produces one SPIR-V 1.3 shader module per kernel.
type Materializer struct{}

var _ ir.Materializer = Materializer{}

func (Materializer) Materialize(k ir.Kernel) ([]byte, error) { return Emit(k) }

func Emit(k ir.Kernel) ([]byte, error) {
	if err := ir.ValidateKernel(k); err != nil {
		return nil, err
	}
	m := &emitter{
		next: 1, kernel: k, values: make(map[ir.Value]value),
		types: make(map[ir.Type]uint32), pointers: make(map[pointer]uint32),
		constants: make(map[constant]uint32), nulls: make(map[ir.Type]uint32),
		ones: make(map[ir.Type]uint32), arrays: make(map[ir.Type]uint32),
	}
	m.capabilities.add(opCapability, capShader)
	m.memory.add(opMemoryModel, 0, 1) // Logical, GLSL450.
	m.signature()
	fn := m.id()
	m.entryPoint(fn)
	void := m.typ(ir.Void)
	fnType := m.id()
	m.declarations.add(opTypeFunction, fnType, void)
	m.body.add(opFunction, void, fn, 0, fnType)
	m.label(m.id())
	m.block(k.Body)
	m.body.add(opFunctionEnd)

	words := []uint32{magic, version, 0, m.next, 0}
	for _, section := range []section{
		m.capabilities, m.imports, m.memory, m.entry, m.modes, m.annotations, m.declarations, m.body,
	} {
		words = append(words, section...)
	}
	bin := make([]byte, 4*len(words))
	for i, word := range words {
		binary.LittleEndian.PutUint32(bin[4*i:], word)
	}
	if err := Verify(bin); err != nil {
		return nil, fmt.Errorf("emitting SPIR-V for %q: %w", k.Name, err)
	}
	return bin, nil
}

type section []uint32

func (s *section) add(op uint16, args ...uint32) {
	*s = append(*s, uint32(len(args)+1)<<16|uint32(op))
	*s = append(*s, args...)
}

func withString(args []uint32, s string) []uint32 {
	for len(s) >= 4 {
		args = append(args, binary.LittleEndian.Uint32([]byte(s[:4])))
		s = s[4:]
	}
	var last uint32
	for i := range len(s) {
		last |= uint32(s[i]) << (8 * i)
	}
	return append(args, last)
}

type value struct {
	id  uint32
	typ ir.Type
}

type constant struct {
	typ  ir.Type
	bits uint32
}

type pointer struct{ class, target uint32 }

type resource struct {
	id, class uint32
}

type emitter struct {
	next, current, glsl, sampledImage, boolVec3 uint32
	derivatives                                 bool
	kernel                                      ir.Kernel
	values                                      map[ir.Value]value
	types                                       map[ir.Type]uint32
	pointers                                    map[pointer]uint32
	constants                                   map[constant]uint32
	nulls, ones, arrays                         map[ir.Type]uint32
	inputs, outputs                             []uint32
	resources                                   []resource
	push                                        resource

	capabilities, imports, memory, entry, modes, annotations, declarations, body section
}

func (m *emitter) id() uint32 {
	id := m.next
	m.next++
	return id
}

func (m *emitter) label(id uint32) {
	m.current = id
	m.body.add(opLabel, id)
}

func (m *emitter) result(op uint16, typ uint32, args ...uint32) uint32 {
	id := m.id()
	m.body.add(op, append([]uint32{typ, id}, args...)...)
	return id
}

func (m *emitter) typ(t ir.Type) uint32 {
	if id := m.types[t]; id != 0 {
		return id
	}
	id := m.id()
	switch t {
	case ir.Void:
		m.declarations.add(opTypeVoid, id)
	case ir.Bool:
		m.declarations.add(opTypeBool, id)
	case ir.I32:
		m.declarations.add(opTypeInt, id, 32, 1)
	case ir.U32:
		m.declarations.add(opTypeInt, id, 32, 0)
	case ir.F32:
		m.declarations.add(opTypeFloat, id, 32)
	case ir.Vec2, ir.Vec3, ir.Vec4, ir.UVec3:
		m.declarations.add(opTypeVector, id, m.typ(t.Element()), uint32(t.Lanes()))
	case ir.Mat4:
		m.declarations.add(opTypeMatrix, id, m.typ(ir.Vec4), 4)
	case ir.Texture2D:
		m.declarations.add(opTypeImage, id, m.typ(ir.F32), 1, 0, 0, 0, 1, 0)
	case ir.Sampler:
		m.declarations.add(opTypeSampler, id)
	}
	m.types[t] = id
	return id
}

func (m *emitter) ptr(class, target uint32) uint32 {
	key := pointer{class, target}
	if id := m.pointers[key]; id != 0 {
		return id
	}
	id := m.id()
	m.declarations.add(opTypePointer, id, class, target)
	m.pointers[key] = id
	return id
}

func (m *emitter) global(class, target uint32) uint32 {
	id := m.id()
	m.declarations.add(opVariable, m.ptr(class, target), id, class)
	return id
}

func (m *emitter) literal(t ir.Type, bits uint32) uint32 {
	key := constant{t, bits}
	if id := m.constants[key]; id != 0 {
		return id
	}
	id, typ := m.id(), m.typ(t)
	switch {
	case t != ir.Bool:
		m.declarations.add(opConstant, typ, id, bits)
	case bits == 0:
		m.declarations.add(opConstantFalse, typ, id)
	default:
		m.declarations.add(opConstantTrue, typ, id)
	}
	m.constants[key] = id
	return id
}

func (m *emitter) zero(t ir.Type) uint32 {
	if id := m.nulls[t]; id != 0 {
		return id
	}
	id := m.id()
	m.declarations.add(opConstantNull, m.typ(t), id)
	m.nulls[t] = id
	return id
}

func (m *emitter) one(t ir.Type) uint32 {
	if t != ir.UVec3 {
		return m.literal(t, 1)
	}
	if id := m.ones[t]; id != 0 {
		return id
	}
	id, scalar := m.id(), m.literal(ir.U32, 1)
	m.declarations.add(opConstantComposite, m.typ(t), id, scalar, scalar, scalar)
	m.ones[t] = id
	return id
}

func (m *emitter) booleanType(operand ir.Type) uint32 {
	if operand != ir.UVec3 {
		return m.typ(ir.Bool)
	}
	if m.boolVec3 == 0 {
		m.boolVec3 = m.id()
		m.declarations.add(opTypeVector, m.boolVec3, m.typ(ir.Bool), 3)
	}
	return m.boolVec3
}

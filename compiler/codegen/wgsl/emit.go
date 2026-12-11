// Package wgsl materializes checked RenderIR directly as WebGPU shaders.
package wgsl

import (
	"fmt"
	"sort"
	"strings"

	ir "tetra_language/compiler/ir/renderir"
)

const EntryPoint = "tetra_entry"

type Binding struct {
	ir.BindingKey
	Kind     ir.BindingKind
	Type     ir.Type
	Size     uint32 // Minimum binding size, in bytes.
	Writable bool   `json:",omitempty"`
}

type SamplePair struct {
	Texture ir.BindingKey
	Sampler ir.BindingKey
}

type Shader struct {
	Name, Source string
	Stage        ir.Stage
	Bindings     []Binding    `json:",omitempty"`
	Inputs       []ir.Input   `json:",omitempty"`
	Push         *Binding     `json:",omitempty"`
	PushBytes    uint32       `json:",omitempty"`
	Samples      []SamplePair `json:",omitempty"`
}

type Materializer struct{}

var _ ir.Materializer = Materializer{}

func (Materializer) Materialize(k ir.Kernel) ([]byte, error) {
	shaders, err := Compile(ir.Module{Kernels: []ir.Kernel{k}})
	if err != nil {
		return nil, err
	}
	return []byte(shaders[0].Source), nil
}

// Compile assigns push uniforms distinct locations so any compatible vertex and fragment
// entries can share a pipeline. Each entry retains its original RenderIR buffer layout.
func Compile(m ir.Module) ([]Shader, error) {
	if err := ir.Validate(m); err != nil {
		return nil, err
	}
	used := make(map[ir.BindingKey]bool)
	for _, k := range m.Kernels {
		for _, b := range k.Bindings {
			if b.Set >= 4 || b.Slot >= 1000 {
				return nil, fmt.Errorf("shader %q: binding %d:%d exceeds WebGPU core limits",
					k.Name, b.Set, b.Slot)
			}
			used[b.BindingKey] = true
		}
	}
	push := make(map[ir.Stage]ir.BindingKey)
	for _, stage := range []ir.Stage{ir.Vertex, ir.Fragment, ir.Compute} {
		for _, k := range m.Kernels {
			if k.Stage != stage || len(k.PushConstants) == 0 {
				continue
			}
			key, ok := freeBinding(used)
			if !ok {
				return nil, fmt.Errorf("shader %q: no WebGPU binding for push constants", k.Name)
			}
			push[stage], used[key] = key, true
			break
		}
	}
	shaders := make([]Shader, 0, len(m.Kernels))
	for _, k := range m.Kernels {
		e := emitter{
			kernel: k, values: make(map[ir.Value]string), handles: make(map[ir.Value]ir.BindingKey),
			types:  make(map[ir.Value]ir.Type),
			shader: Shader{Name: k.Name, Stage: k.Stage, Inputs: k.Inputs},
		}
		e.emit(push[k.Stage])
		shaders = append(shaders, e.shader)
	}
	sort.Slice(shaders, func(i, j int) bool { return shaders[i].Name < shaders[j].Name })
	return shaders, nil
}

func freeBinding(used map[ir.BindingKey]bool) (ir.BindingKey, bool) {
	for set := 3; set >= 0; set-- {
		for slot := 0; slot < 1000; slot++ {
			key := ir.BindingKey{Set: uint32(set), Slot: uint32(slot)}
			if !used[key] {
				return key, true
			}
		}
	}
	return ir.BindingKey{}, false
}

type emitter struct {
	kernel  ir.Kernel
	shader  Shader
	source  strings.Builder
	values  map[ir.Value]string
	types   map[ir.Value]ir.Type
	handles map[ir.Value]ir.BindingKey
	depth   int
}

func (e *emitter) line(format string, args ...any) {
	e.source.WriteString(strings.Repeat("  ", e.depth))
	fmt.Fprintf(&e.source, format, args...)
	e.source.WriteByte('\n')
}

func typeName(t ir.Type) string {
	switch t {
	case ir.Vec2, ir.Vec3, ir.Vec4:
		return string(t) + "<f32>"
	case ir.Mat4:
		return "mat4x4<f32>"
	default:
		return string(t)
	}
}

func interpolation(t ir.Type) string {
	if t.IsInt() {
		return "@interpolate(flat) "
	}
	return ""
}

func builtin(b ir.Builtin) string {
	switch b {
	case ir.FragCoord:
		return "position"
	case ir.GlobalID:
		return "global_invocation_id"
	default:
		return string(b)
	}
}

func (e *emitter) emit(push ir.BindingKey) {
	k := e.kernel
	e.resources(push)
	if k.Stage == ir.Vertex {
		e.line("struct TetraOutput {")
		e.depth++
		e.line("@builtin(position) position: vec4<f32>,")
		for i, t := range k.Outputs[1:] {
			e.line("@location(%d) %sv%d: %s,", i, interpolation(t), i, typeName(t))
		}
		e.depth--
		e.line("}")
	}
	var params []string
	for i, in := range k.Inputs {
		at := fmt.Sprintf("@location(%d) ", in.Location)
		if in.Builtin != "" {
			at = fmt.Sprintf("@builtin(%s) ", builtin(in.Builtin))
		} else if k.Stage == ir.Fragment {
			at += interpolation(in.Type)
		}
		params = append(params, fmt.Sprintf("%sa%d: %s", at, i, typeName(in.Type)))
	}
	result := ""
	e.line("@%s", k.Stage)
	switch k.Stage {
	case ir.Vertex:
		result = " -> TetraOutput"
	case ir.Fragment:
		result = " -> @location(0) vec4<f32>"
	case ir.Compute:
		s := k.WorkgroupSize
		e.line("@workgroup_size(%d, %d, %d)", s[0], s[1], s[2])
	}
	e.line("fn %s(%s)%s {", EntryPoint, strings.Join(params, ", "), result)
	e.block(k.Body)
	e.line("}")
	e.shader.Source = e.source.String()
}

func writes(block ir.Block, used map[uint32]bool) {
	for _, i := range block.Instructions {
		if i.Op == ir.Store {
			used[i.Imm] = true
		}
		if i.Selection != nil {
			writes(i.Selection.Then, used)
			writes(i.Selection.Else, used)
		}
	}
}

func (e *emitter) resources(push ir.BindingKey) {
	written := make(map[uint32]bool)
	writes(e.kernel.Body, written)
	for i, b := range e.kernel.Bindings {
		meta := Binding{BindingKey: b.BindingKey, Kind: b.Kind, Type: b.Type}
		decl, typ := "var", typeName(b.Type)
		switch b.Kind {
		case ir.Uniform:
			decl = "var<uniform>"
			_, meta.Size = b.Type.Layout()
		case ir.Storage:
			decl = "var<storage, read>"
			if written[uint32(i)] {
				decl, meta.Writable = "var<storage, read_write>", true
			}
			typ, meta.Size = "array<"+typ+">", b.Type.Stride()
		case ir.Texture:
			typ = "texture_2d<f32>"
		}
		e.line("@group(%d) @binding(%d) %s b%d: %s;", b.Set, b.Slot, decl, i, typ)
		e.shader.Bindings = append(e.shader.Bindings, meta)
	}
	if len(e.kernel.PushConstants) == 0 {
		return
	}
	e.line("struct TetraPush {")
	e.depth++
	var maxAlign, end uint32
	for i, c := range e.kernel.PushConstants {
		align, size := c.Type.Layout()
		maxAlign, end = max(maxAlign, align), c.Offset+size
		e.line("p%d: %s,", i, typeName(c.Type))
	}
	e.depth--
	e.line("}")
	e.line("@group(%d) @binding(%d) var<uniform> pc: TetraPush;", push.Set, push.Slot)
	e.shader.PushBytes = end
	e.shader.Push = &Binding{
		BindingKey: push, Kind: ir.Uniform, Size: ir.Align(end, maxAlign),
	}
}

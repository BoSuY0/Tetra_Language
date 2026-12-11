package tsir

import (
	"fmt"

	"tetra_language/compiler/ir/renderir"
)

func pixelFormat(s string) renderir.PixelFormat { return renderir.PixelFormat(s) }

func (e *encoder) render(m renderir.Module) {
	putList(e, m.Kernels, func(k renderir.Kernel) {
		e.text(k.Name)
		e.text(string(k.Stage))
		putList(e, k.Inputs, func(i renderir.Input) {
			e.text(i.Name)
			e.text(string(i.Type))
			e.put(i.Location)
			e.text(string(i.Builtin))
		})
		putList(e, k.Outputs, func(t renderir.Type) { e.text(string(t)) })
		putList(e, k.Bindings, func(b renderir.Binding) {
			e.text(b.Name)
			e.text(string(b.Kind))
			e.text(string(b.Type))
			e.put(b.Set)
			e.put(b.Slot)
		})
		putList(e, k.PushConstants, func(p renderir.PushConstant) {
			e.text(p.Name)
			e.text(string(p.Type))
			e.put(p.Offset)
		})
		for _, dim := range k.WorkgroupSize {
			e.put(dim)
		}
		e.renderBlock(k.Body, 0)
	})
	putList(e, m.Passes, func(p renderir.PassSignature) {
		e.text(p.Name)
		e.text(p.Vertex)
		e.text(p.Fragment)
		e.text(p.Compute)
		e.text(string(p.Color))
	})
}

func (e *encoder) renderBlock(b renderir.Block, depth int) {
	if depth >= maxRenderDepth {
		e.err = fmt.Errorf("TSIR: render blocks exceed nesting limit")
		return
	}
	values := func(rs []renderir.Value) {
		putList(e, rs, func(r renderir.Value) { e.put(uint32(r)) })
	}
	putList(e, b.Instructions, func(i renderir.Instruction) {
		e.text(string(i.Op))
		e.put(uint32(i.ID))
		e.text(string(i.Type))
		values(i.Args)
		e.put(i.Imm)
		e.present(i.Selection != nil)
		if i.Selection != nil {
			e.renderBlock(i.Selection.Then, depth+1)
			e.renderBlock(i.Selection.Else, depth+1)
		}
	})
	e.present(b.Return != nil)
	if b.Return != nil {
		values(b.Return.Values)
	}
}

func (d *decoder) render() renderir.Module {
	return renderir.Module{
		Kernels: getList(d, maxRenderItems, d.kernel),
		Passes: getList(d, maxRenderItems, func() renderir.PassSignature {
			return renderir.PassSignature{
				Name: d.text(512), Vertex: d.text(512), Fragment: d.text(512),
				Compute: d.text(512), Color: pixelFormat(d.text(32)),
			}
		}),
	}
}

func (d *decoder) kernel() renderir.Kernel {
	typ := func() renderir.Type { return renderir.Type(d.text(32)) }
	k := renderir.Kernel{
		Name: d.text(512), Stage: renderir.Stage(d.text(32)),
		Inputs: getList(d, maxRenderItems, func() renderir.Input {
			return renderir.Input{
				Name: d.text(512), Type: typ(), Location: d.get(),
				Builtin: renderir.Builtin(d.text(32)),
			}
		}),
		Outputs: getList(d, maxRenderItems, typ),
		Bindings: getList(d, maxRenderItems, func() renderir.Binding {
			return renderir.Binding{
				Name: d.text(512), Kind: renderir.BindingKind(d.text(32)), Type: typ(),
				BindingKey: renderir.BindingKey{Set: d.get(), Slot: d.get()},
			}
		}),
		PushConstants: getList(d, maxRenderItems, func() renderir.PushConstant {
			return renderir.PushConstant{Name: d.text(512), Type: typ(), Offset: d.get()}
		}),
	}
	for i := range k.WorkgroupSize {
		k.WorkgroupSize[i] = d.get()
	}
	k.Body = d.renderBlock(0)
	return k
}

func (d *decoder) renderBlock(depth int) renderir.Block {
	if depth >= maxRenderDepth {
		d.fail("render blocks exceed nesting limit")
		return renderir.Block{}
	}
	values := func() []renderir.Value {
		return getList(d, maxRenderItems, func() renderir.Value { return renderir.Value(d.get()) })
	}
	b := renderir.Block{
		Instructions: getList(d, maxRenderItems, func() renderir.Instruction {
			i := renderir.Instruction{
				Op: renderir.Op(d.text(64)), ID: renderir.Value(d.get()),
				Type: renderir.Type(d.text(32)), Args: values(), Imm: d.get(),
			}
			if d.present() {
				i.Selection = &renderir.Selection{
					Then: d.renderBlock(depth + 1), Else: d.renderBlock(depth + 1),
				}
			}
			return i
		}),
	}
	if d.present() {
		b.Return = &renderir.Return{Values: values()}
	}
	return b
}

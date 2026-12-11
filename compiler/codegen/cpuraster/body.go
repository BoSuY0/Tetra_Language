package cpuraster

import (
	"fmt"
	"math"
	"strconv"

	ir "tetra_language/compiler/ir/renderir"
)

func (e *generator) block(b ir.Block, mask string) error {
	for _, i := range b.Instructions {
		if i.Op == ir.If {
			if err := e.selection(i, mask); err != nil {
				return err
			}
			continue
		}
		if i.ID != 0 {
			e.types[i.ID] = i.Type
			e.line("%s v%d[%d];", cType(i.Type), i.ID, e.lanes)
		}
		e.loop(mask)
		err := e.instruction(i)
		e.close()
		if err != nil {
			return err
		}
	}
	if b.Return != nil {
		e.result(b.Return.Values, mask)
	}
	return nil
}

func (e *generator) loop(mask string) {
	e.open("for (unsigned q = 0; q < %du; ++q)", e.lanes)
	e.line("if (!(%s & (1u << q))) continue;", mask)
}

func (e *generator) selection(i ir.Instruction, mask string) error {
	serial := e.branchCount
	e.branchCount++
	a, b := fmt.Sprintf("then_%d", serial), fmt.Sprintf("else_%d", serial)
	e.line("unsigned %s = 0u;", a)
	e.loop(mask)
	e.line("if (v%d[q]) %s |= 1u << q;", i.Args[0], a)
	e.close()
	e.line("unsigned %s = %s & ~%s;", b, mask, a)
	e.open("if (%s)", a)
	if err := e.block(i.Selection.Then, a); err != nil {
		return err
	}
	e.close()
	e.open("if (%s)", b)
	if err := e.block(i.Selection.Else, b); err != nil {
		return err
	}
	e.close()
	e.line("%s = %s | %s;", mask, a, b)
	return nil
}

func (e *generator) result(results []ir.Value, mask string) {
	switch e.k.Stage {
	case ir.Fragment:
		e.loop(mask)
		e.line("size_t px = (size_t)(x + (q & 1u)), py = (size_t)(y + (q >> 1));")
		e.line("if (px >= frame->width || py >= frame->height) continue;")
		e.line("memcpy(frame->pixels + py * frame->stride + px * 4, v%d[q].lane,", results[0])
		e.line("       4 * sizeof(float));")
		e.close()
	case ir.Vertex:
		e.open("if (%s)", mask)
		var offset uint32
		for i, result := range results {
			_, size := e.k.Outputs[i].Layout()
			e.line("memcpy((unsigned char *)output + %du, &v%d[0], %du);", offset, result, size)
			offset += size
		}
		e.close()
	}
	e.line("%s = 0u;", mask)
}

func (e *generator) instruction(i ir.Instruction) error {
	out := varName(i.ID)
	switch i.Op {
	case ir.Const:
		e.line("%s = %s;", out, literal(i.Type, i.Imm))
	case ir.InputOp:
		e.input(out, i.Imm)
	case ir.Push:
		p := e.k.PushConstants[i.Imm]
		_, size := p.Type.Layout()
		e.line("memcpy(&%s, (const unsigned char *)r->push + %du, %du);",
			out, p.Offset, size)
	case ir.Load:
		b := e.k.Bindings[i.Imm]
		switch b.Kind {
		case ir.Uniform:
			_, size := b.Type.Layout()
			e.line("memcpy(&%s, r->bindings[%d].data, %du);", out, i.Imm, size)
		case ir.Storage:
			e.storage(i, out)
		default:
			e.line("%s = &r->bindings[%d];", out, i.Imm)
		}
	case ir.Store:
		e.storage(i, out)
	default:
		return e.operation(i, out)
	}
	return nil
}

func (e *generator) input(out string, index uint32) {
	in := e.k.Inputs[index]
	switch in.Builtin {
	case ir.FragCoord:
		e.line("%s = (tetra_shader_vec4){{(float)(x + (q & 1u)) + 0.5f,", out)
		e.line("    (float)(y + (q >> 1)) + 0.5f, 0.0f, 1.0f}};")
	case ir.VertexIndex:
		e.line("%s = vertex;", out)
	case ir.InstanceIndex:
		e.line("%s = instance;", out)
	case ir.GlobalID:
		e.line("%s = (tetra_shader_uvec3){{x, y, z}};", out)
	default:
		_, size := in.Type.Layout()
		if e.k.Stage == ir.Fragment {
			e.line("size_t px = (size_t)(x + (q & 1u)), py = (size_t)(y + (q >> 1));")
			e.line("if (px >= frame->width) px = frame->width - 1;")
			e.line("if (py >= frame->height) py = frame->height - 1;")
			e.line("memcpy(&%s, (const unsigned char *)varyings->data + py * varyings->stride", out)
			e.line("       + px * %du + %du, %du);", e.inputSize, e.offsets[index], size)
		} else {
			e.line("memcpy(&%s, (const unsigned char *)input + %du, %du);",
				out, e.offsets[index], size)
		}
	}
}

func (e *generator) storage(i ir.Instruction, out string) {
	t := e.k.Bindings[i.Imm].Type
	_, size := t.Layout()
	idx, stride := varName(i.Args[0]), t.Stride()
	e.line("const tetra_shader_binding *b = &r->bindings[%d];", i.Imm)
	if i.Op == ir.Load {
		e.line("%s = (%s){0};", out, cType(t))
	}
	e.open("if (%s < b->size / %du)", idx, stride)
	e.line("unsigned char *element = (unsigned char *)b->data + (size_t)%s * %du;", idx, stride)
	if i.Op == ir.Load {
		e.line("memcpy(&%s, element, %du);", out, size)
	} else {
		e.line("memcpy(element, &%s, %du);", varName(i.Args[1]), size)
	}
	e.close()
}

func varName(v ir.Value) string { return fmt.Sprintf("v%d[q]", v) }

func literal(t ir.Type, bits uint32) string {
	switch t {
	case ir.Bool:
		return strconv.FormatBool(bits == 1)
	case ir.I32:
		return fmt.Sprintf("((int32_t)%d)", int32(bits))
	case ir.U32:
		return fmt.Sprintf("UINT32_C(%d)", bits)
	default:
		return strconv.FormatFloat(float64(math.Float32frombits(bits)), 'x', -1, 32) + "f"
	}
}

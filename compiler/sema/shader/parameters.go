package shader

import (
	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/renderir"
)

func (c *checker) parameters(params []frontend.ParamDecl, env *scope) error {
	bindings := make(map[ir.BindingKey]bool)
	locations := make(map[uint32]bool)
	for _, p := range params {
		a := p.Shader
		switch a.Kind {
		case "binding":
			bindings[ir.BindingKey{Set: a.Set, Slot: a.Slot}] = true
		case "location":
			locations[a.Slot] = true
		}
	}
	var nextBinding, nextLocation, pushEnd uint32
	for _, p := range params {
		if _, seen := env.names[p.Name]; seen || p.Name == "TargetCaps" {
			return errorAt(p.At, "duplicate or reserved shader parameter %q", p.Name)
		}
		if p.Ownership != "" || p.Default != nil {
			return errorAt(p.At, "shader parameters cannot have ownership or default values")
		}
		kind, typ, err := parameterType(p.Type)
		if err != nil {
			return err
		}
		s := symbol{result: operand{typ: typ}, kind: kind}
		a := p.Shader
		switch {
		case kind == pushKind:
			if a.Kind != "" {
				return errorAt(p.At, "push constants cannot have a parameter attribute")
			}
			align, size := typ.Layout()
			if align == 0 {
				return errorAt(p.At, "invalid push constant type %s", typ)
			}
			offset := ir.Align(pushEnd, align)
			pushEnd = offset + size
			s.read, s.slot = ir.Push, uint32(len(c.kernel.PushConstants))
			c.kernel.PushConstants = append(c.kernel.PushConstants, ir.PushConstant{
				Name: p.Name, Type: typ, Offset: offset,
			})
		case kind != "":
			key := ir.BindingKey{Set: a.Set, Slot: a.Slot}
			if a.Kind == "" {
				for bindings[ir.BindingKey{Slot: nextBinding}] {
					nextBinding++
				}
				key.Slot = nextBinding
				nextBinding++
			} else if a.Kind != "binding" {
				return errorAt(p.At, "resource parameters require @binding or no attribute")
			}
			s.read, s.slot = ir.Load, uint32(len(c.kernel.Bindings))
			c.kernel.Bindings = append(c.kernel.Bindings,
				ir.Binding{Name: p.Name, Kind: kind, Type: typ, BindingKey: key})
		default:
			input := ir.Input{Name: p.Name, Type: typ}
			switch a.Kind {
			case "builtin":
				input.Builtin = ir.Builtin(a.Builtin)
			case "location":
				input.Location = a.Slot
			case "":
				for locations[nextLocation] {
					nextLocation++
				}
				input.Location = nextLocation
				nextLocation++
			default:
				return errorAt(p.At, "value parameters require @location, @builtin, or no attribute")
			}
			s.read, s.slot = ir.InputOp, uint32(len(c.kernel.Inputs))
			c.kernel.Inputs = append(c.kernel.Inputs, input)
		}
		env.names[p.Name] = s
	}
	return nil
}

const pushKind ir.BindingKind = "push"

func parameterType(ref frontend.TypeRef) (ir.BindingKind, ir.Type, error) {
	if ref.Kind == frontend.TypeRefNamed {
		switch ref.Name {
		case "uniform", "storage", "push":
			if len(ref.TypeArgs) != 1 {
				return "", ir.Void, errorAt(ref.At, "%s requires one value type", ref.Name)
			}
			typ, err := valueType(ref.TypeArgs[0])
			return ir.BindingKind(ref.Name), typ, err
		case "texture2d", "sampler":
			if len(ref.TypeArgs) != 0 {
				return "", ir.Void, errorAt(ref.At, "%s does not take a type argument", ref.Name)
			}
			if ref.Name == "texture2d" {
				return ir.Texture, ir.Texture2D, nil
			}
			return ir.Filter, ir.Sampler, nil
		}
	}
	typ, err := valueType(ref)
	return "", typ, err
}

package renderir

import (
	"fmt"
	"math"
	"strings"
)

const MaxPushBytes = 128

func Validate(module Module) error {
	kernels := make(map[string]*Kernel, len(module.Kernels))
	for i := range module.Kernels {
		k := &module.Kernels[i]
		if kernels[k.Name] != nil {
			return fmt.Errorf("duplicate shader %q", k.Name)
		}
		if err := ValidateKernel(*k); err != nil {
			return err
		}
		kernels[k.Name] = k
	}
	passes := make(map[string]bool, len(module.Passes))
	for _, pass := range module.Passes {
		if !validName(pass.Name) || passes[pass.Name] {
			return fmt.Errorf("invalid or duplicate render pass %q", pass.Name)
		}
		passes[pass.Name] = true
		if err := validatePass(pass, kernels); err != nil {
			return fmt.Errorf("render pass %q: %w", pass.Name, err)
		}
	}
	return nil
}

func validatePass(p PassSignature, kernels map[string]*Kernel) error {
	if p.Compute != "" {
		k := kernels[p.Compute]
		if p.Vertex != "" || p.Fragment != "" || p.Color != "" || k == nil || k.Stage != Compute {
			return fmt.Errorf("expected a compute entry and no graphics or color entries")
		}
		return nil
	}
	v, f := kernels[p.Vertex], kernels[p.Fragment]
	if v == nil || f == nil || v.Stage != Vertex || f.Stage != Fragment || !p.Color.Valid() {
		return fmt.Errorf("expected a vertex entry, fragment entry, and color format")
	}
	for _, in := range f.Inputs {
		if in.Builtin != "" {
			continue
		}
		slot := uint64(in.Location) + 1 // The first vertex output is the position.
		if slot >= uint64(len(v.Outputs)) || v.Outputs[slot] != in.Type {
			return fmt.Errorf("fragment input %q does not match vertex location %d", in.Name,
				in.Location)
		}
	}
	bindings := make(map[BindingKey]Binding)
	for _, b := range v.Bindings {
		bindings[b.BindingKey] = b
	}
	for _, b := range f.Bindings {
		if other, ok := bindings[b.BindingKey]; ok && (other.Kind != b.Kind || other.Type != b.Type) {
			return fmt.Errorf("incompatible binding at set %d slot %d", b.Set, b.Slot)
		}
	}
	for _, a := range v.PushConstants {
		_, as := a.Type.Layout()
		for _, b := range f.PushConstants {
			_, bs := b.Type.Layout()
			if a.Offset < b.Offset+bs && b.Offset < a.Offset+as &&
				(a.Offset != b.Offset || a.Type != b.Type) {
				return fmt.Errorf("incompatible push constants at bytes %d and %d", a.Offset, b.Offset)
			}
		}
	}
	return nil
}

func ValidateKernel(k Kernel) error {
	err := validateSignature(k)
	if err == nil {
		v := validator{k: k, visible: make(map[Value]Type), seen: make(map[Value]bool)}
		var flow blockFlow
		flow, err = v.block(k.Body, 0, false)
		if err == nil && flow.fallsThrough {
			err = fmt.Errorf("a path reaches the end without a return")
		}
	}
	if err != nil {
		return fmt.Errorf("shader %q: %w", k.Name, err)
	}
	return nil
}

func validateSignature(k Kernel) error {
	if !validName(k.Name) {
		return fmt.Errorf("invalid entry name")
	}
	switch k.Stage {
	case Vertex:
		if len(k.Outputs) == 0 || k.Outputs[0] != Vec4 {
			return fmt.Errorf("a vertex shader must output a vec4 position first")
		}
	case Fragment:
		if len(k.Outputs) != 1 || k.Outputs[0] != Vec4 {
			return fmt.Errorf("a fragment shader must output one vec4 color")
		}
	case Compute:
		if len(k.Outputs) != 0 {
			return fmt.Errorf("a compute shader cannot return a value")
		}
		x, y, z := k.WorkgroupSize[0], k.WorkgroupSize[1], k.WorkgroupSize[2]
		if x == 0 || y == 0 || z == 0 || z > 64 || x > 128/y/z {
			return fmt.Errorf("invalid workgroup size %v", k.WorkgroupSize)
		}
	default:
		return fmt.Errorf("unknown stage %q", k.Stage)
	}
	if k.Stage != Compute && k.WorkgroupSize != [3]uint32{} {
		return fmt.Errorf("only a compute shader can specify a workgroup size")
	}
	for _, t := range k.Outputs {
		if !isLocationType(t) {
			return fmt.Errorf("invalid output type %q", t)
		}
	}
	names := make(map[string]bool)
	addName := func(name string) bool {
		if !validName(name) || strings.Contains(name, ".") || names[name] {
			return false
		}
		names[name] = true
		return true
	}
	locations := make(map[uint32]bool)
	builtins := make(map[Builtin]bool)
	for _, in := range k.Inputs {
		if !addName(in.Name) {
			return fmt.Errorf("invalid or duplicate parameter name %q", in.Name)
		}
		if in.Builtin == "" {
			if k.Stage == Compute || !isLocationType(in.Type) || locations[in.Location] {
				return fmt.Errorf("invalid or duplicate input location %d", in.Location)
			}
			locations[in.Location] = true
			continue
		}
		if in.Location != 0 || builtins[in.Builtin] || !validBuiltin(k.Stage, in) {
			return fmt.Errorf("invalid or duplicate %s builtin %q with type %s", k.Stage,
				in.Builtin, in.Type)
		}
		builtins[in.Builtin] = true
	}
	keys := make(map[BindingKey]bool)
	for _, b := range k.Bindings {
		if !addName(b.Name) || keys[b.BindingKey] || !validBinding(b) {
			return fmt.Errorf("invalid or duplicate %s binding %q at set %d slot %d", b.Kind,
				b.Name, b.Set, b.Slot)
		}
		keys[b.BindingKey] = true
	}
	var end uint32
	for _, p := range k.PushConstants {
		align, size := p.Type.Layout()
		if !addName(p.Name) || align == 0 || p.Offset != Align(end, align) ||
			p.Offset+size > MaxPushBytes {
			return fmt.Errorf("invalid push constant %q at byte %d", p.Name, p.Offset)
		}
		end = p.Offset + size
	}
	return nil
}

func validName(name string) bool {
	for _, part := range strings.Split(name, ".") {
		if part == "" {
			return false
		}
		for i, c := range part {
			if c != '_' && !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') &&
				!(i != 0 && c >= '0' && c <= '9') {
				return false
			}
		}
	}
	return true
}

func isLocationType(t Type) bool { return t.IsFloat() || t.IsInt() }

func validBuiltin(stage Stage, in Input) bool {
	switch in.Builtin {
	case FragCoord:
		return stage == Fragment && in.Type == Vec4
	case VertexIndex, InstanceIndex:
		return stage == Vertex && in.Type == U32
	case GlobalID:
		return stage == Compute && in.Type == UVec3
	default:
		return false
	}
}

func validBinding(b Binding) bool {
	switch b.Kind {
	case Uniform, Storage:
		align, _ := b.Type.Layout()
		return align != 0
	case Texture:
		return b.Type == Texture2D
	case Filter:
		return b.Type == Sampler
	default:
		return false
	}
}

type validator struct {
	k       Kernel
	visible map[Value]Type
	seen    map[Value]bool
}

type blockFlow struct{ fallsThrough, mayReturn bool }

func (v validator) block(b Block, depth int, divergent bool) (blockFlow, error) {
	flow := blockFlow{fallsThrough: true}
	if depth > 64 {
		return flow, fmt.Errorf("selection nesting exceeds 64")
	}
	defer func() {
		for _, inst := range b.Instructions {
			delete(v.visible, inst.ID)
		}
	}()
	for i, inst := range b.Instructions {
		if !flow.fallsThrough {
			return flow, fmt.Errorf("instruction after a terminating selection")
		}
		if inst.Op == If {
			thenFlow, elseFlow, err := v.selection(inst, depth)
			if err != nil {
				return flow, err
			}
			flow.fallsThrough = thenFlow.fallsThrough || elseFlow.fallsThrough
			flow.mayReturn = flow.mayReturn || thenFlow.mayReturn || elseFlow.mayReturn
			divergent = divergent || flow.mayReturn
			continue
		}
		err := v.instruction(inst, depth != 0 || divergent)
		if err != nil {
			return flow, fmt.Errorf("instruction %d (%s): %w", i, inst.Op, err)
		}
	}
	if b.Return != nil {
		if !flow.fallsThrough || len(b.Return.Values) != len(v.k.Outputs) {
			return flow, fmt.Errorf("invalid return")
		}
		for i, result := range b.Return.Values {
			if v.visible[result] != v.k.Outputs[i] {
				return flow, fmt.Errorf("return value %d must be %s", i, v.k.Outputs[i])
			}
		}
		return blockFlow{mayReturn: true}, nil
	}
	return flow, nil
}

func (v validator) selection(i Instruction, depth int) (blockFlow, blockFlow, error) {
	if i.ID != 0 || i.Type != Void || i.Imm != 0 || i.Selection == nil ||
		len(i.Args) != 1 || v.visible[i.Args[0]] != Bool {
		return blockFlow{}, blockFlow{}, fmt.Errorf("invalid selection")
	}
	a, err := v.block(i.Selection.Then, depth+1, true)
	if err != nil {
		return a, blockFlow{}, err
	}
	b, err := v.block(i.Selection.Else, depth+1, true)
	return a, b, err
}

func (v validator) instruction(i Instruction, divergent bool) error {
	if i.Selection != nil {
		return fmt.Errorf("unexpected branches")
	}
	args := make([]Type, len(i.Args))
	for n, id := range i.Args {
		t, ok := v.visible[id]
		if !ok {
			return fmt.Errorf("value %d is not defined in scope", id)
		}
		args[n] = t
	}
	result, err := v.instructionType(i, args, divergent)
	if err != nil {
		return err
	}
	if i.Type != result {
		return fmt.Errorf("result type %q must be %q", i.Type, result)
	}
	if result == Void {
		if i.ID != 0 {
			return fmt.Errorf("effect instruction defines a value")
		}
		return nil
	}
	if i.ID == 0 || v.seen[i.ID] {
		return fmt.Errorf("invalid or duplicate result id %d", i.ID)
	}
	v.seen[i.ID], v.visible[i.ID] = true, result
	return nil
}

func (v validator) instructionType(i Instruction, args []Type, divergent bool) (Type, error) {
	switch i.Op {
	case Const:
		if len(args) == 0 {
			switch i.Type {
			case Bool:
				if i.Imm <= 1 {
					return Bool, nil
				}
			case F32:
				f := float64(math.Float32frombits(i.Imm))
				if !math.IsNaN(f) && !math.IsInf(f, 0) {
					return F32, nil
				}
			case I32, U32:
				return i.Type, nil
			}
		}
		return Void, fmt.Errorf("invalid constant")
	case InputOp:
		if len(args) == 0 && uint64(i.Imm) < uint64(len(v.k.Inputs)) {
			return v.k.Inputs[i.Imm].Type, nil
		}
		return Void, fmt.Errorf("invalid input reference")
	case Push:
		if len(args) == 0 && uint64(i.Imm) < uint64(len(v.k.PushConstants)) {
			return v.k.PushConstants[i.Imm].Type, nil
		}
		return Void, fmt.Errorf("invalid push constant reference")
	case Load, Store:
		return v.bindingAccess(i, args)
	case Extract:
		count := 0
		if len(args) == 1 {
			count = args[0].Lanes()
			if args[0] == Mat4 {
				count = 4
			}
		}
		if i.Imm >= uint32(count) {
			return Void, fmt.Errorf("component index %d is out of range", i.Imm)
		}
	case Fwidth:
		if v.k.Stage != Fragment || divergent {
			return Void, fmt.Errorf("fwidth requires uniform fragment control flow")
		}
		fallthrough
	default:
		if i.Imm != 0 {
			return Void, fmt.Errorf("unexpected immediate operand")
		}
	}
	return Infer(i.Op, args, i.Type)
}

func (v validator) bindingAccess(i Instruction, args []Type) (Type, error) {
	if uint64(i.Imm) < uint64(len(v.k.Bindings)) {
		b := v.k.Bindings[i.Imm]
		if i.Op == Load {
			if b.Kind == Storage && len(args) == 1 && args[0] == U32 ||
				b.Kind != Storage && len(args) == 0 {
				return b.Type, nil
			}
		} else if v.k.Stage == Compute && b.Kind == Storage &&
			len(args) == 2 && args[0] == U32 && args[1] == b.Type {
			return Void, nil
		}
	}
	return Void, fmt.Errorf("invalid binding access")
}

package wgsl

import (
	"fmt"
	"strings"

	ir "tetra_language/compiler/ir/renderir"
)

func (e *emitter) block(block ir.Block) {
	e.depth++
	for _, i := range block.Instructions {
		e.instruction(i)
	}
	if block.Return != nil {
		values := e.arguments(block.Return.Values)
		switch e.kernel.Stage {
		case ir.Vertex:
			// The shared graph maps negative clip Y to the top of the target.
			// WebGPU maps positive clip Y to the top instead.
			pos := values[0]
			values[0] = fmt.Sprintf("vec4<f32>(%s.x, -%s.y, %s.zw)", pos, pos, pos)
			e.line("return TetraOutput(%s);", strings.Join(values, ", "))
		case ir.Fragment:
			e.line("return %s;", values[0])
		case ir.Compute:
			e.line("return;")
		}
	}
	e.depth--
}

func (e *emitter) arguments(ids []ir.Value) []string {
	args := make([]string, len(ids))
	for i, id := range ids {
		args[i] = e.values[id]
	}
	return args
}

func (e *emitter) instruction(i ir.Instruction) {
	args := e.arguments(i.Args)
	name := fmt.Sprintf("v%d", i.ID)
	e.types[i.ID] = i.Type
	switch i.Op {
	case ir.If:
		e.line("if (%s) {", args[0])
		e.block(i.Selection.Then)
		e.line("} else {")
		e.block(i.Selection.Else)
		e.line("}")
		return
	case ir.Store:
		e.line("if (%s < arrayLength(&b%d)) {", args[0], i.Imm)
		e.line("  b%d[%s] = %s;", i.Imm, args[0], args[1])
		e.line("}")
		return
	case ir.Load:
		b := e.kernel.Bindings[i.Imm]
		buffer := fmt.Sprintf("b%d", i.Imm)
		switch b.Kind {
		case ir.Texture, ir.Filter:
			e.values[i.ID] = buffer
			e.handles[i.ID] = b.BindingKey
			return
		case ir.Uniform:
			e.let(name, buffer)
		case ir.Storage:
			e.line("var %s: %s;", name, typeName(i.Type))
			e.line("if (%s < arrayLength(&%s)) {", args[0], buffer)
			e.line("  %s = %s[%s];", name, buffer, args[0])
			e.line("}")
		}
	case ir.InputOp:
		e.let(name, fmt.Sprintf("a%d", i.Imm))
	case ir.Push:
		e.let(name, fmt.Sprintf("pc.p%d", i.Imm))
	case ir.Const:
		e.let(name, e.literal(i))
	case ir.Cast:
		e.let(name, cast(e.types[i.Args[0]], i.Type, args[0]))
	case ir.Sample:
		pair := SamplePair{Texture: e.handles[i.Args[0]], Sampler: e.handles[i.Args[1]]}
		e.shader.Samples = append(e.shader.Samples, pair)
		e.let(name, fmt.Sprintf("textureSampleLevel(%s, 0.0)", strings.Join(args, ", ")))
	default:
		e.let(name, expression(i, args))
	}
	e.values[i.ID] = name
}

func (e *emitter) let(name, value string) {
	e.line("let %s = %s;", name, value)
}

func (e *emitter) literal(i ir.Instruction) string {
	switch i.Type {
	case ir.Bool:
		if i.Imm == 0 {
			return "false"
		}
		return "true"
	case ir.U32:
		return fmt.Sprintf("%du", i.Imm)
	case ir.I32:
		return fmt.Sprintf("bitcast<i32>(0x%08xu)", i.Imm)
	default:
		bits := fmt.Sprintf("0x%08xu", i.Imm)
		if i.Imm&0x7f800000 == 0x7f800000 {
			// A WGSL constant expression cannot produce a non-finite value.
			e.let(fmt.Sprintf("bits%d", i.ID), bits)
			bits = fmt.Sprintf("bits%d", i.ID)
		}
		return "bitcast<f32>(" + bits + ")"
	}
}

var binaryOperator = map[ir.Op]string{
	ir.Add: "+", ir.Sub: "-", ir.Mul: "*", ir.Div: "/", ir.Rem: "%",
	ir.Eq: "==", ir.Ne: "!=", ir.Lt: "<", ir.Le: "<=", ir.Gt: ">", ir.Ge: ">=",
	ir.And: "&&", ir.Or: "||",
}

func expression(i ir.Instruction, a []string) string {
	switch i.Op {
	case ir.Compose:
		return typeName(i.Type) + "(" + strings.Join(a, ", ") + ")"
	case ir.Extract:
		return fmt.Sprintf("%s[%du]", a[0], i.Imm)
	case ir.Neg:
		return "-" + a[0]
	case ir.Not:
		return "!" + a[0]
	case ir.Div, ir.Rem:
		if i.Type.IsInt() {
			return integerDivision(i, a[0], a[1])
		}
	case ir.Fwidth:
		return "fwidthFine(" + a[0] + ")"
	}
	if op := binaryOperator[i.Op]; op != "" {
		return a[0] + " " + op + " " + a[1]
	}
	return string(i.Op) + "(" + strings.Join(a, ", ") + ")"
}

func integerDivision(i ir.Instruction, a, b string) string {
	t := typeName(i.Type)
	one := t + "(1)"
	zero := t + "()"
	isZero := b + " == " + zero
	guard := isZero
	if i.Type == ir.I32 {
		guard += " || (" + a + " == bitcast<i32>(0x80000000u) && " + b + " == -1i)"
	}
	return fmt.Sprintf("select(%s %s select(%s, %s, %s), %s, %s)",
		a, binaryOperator[i.Op], b, one, guard, zero, isZero)
}

func cast(from, to ir.Type, value string) string {
	switch {
	case from == to:
		return value
	case from.IsInt() && to.IsInt():
		return "bitcast<" + typeName(to) + ">(" + value + ")"
	case from == ir.F32:
		// Match the RenderIR materializers: an unrepresentable input casts to zero.
		low, high := "0.0", "4294967296.0"
		if to == ir.I32 {
			low, high = "-2147483648.0", "2147483648.0"
		}
		value = fmt.Sprintf("select(0.0, %s, %s >= %s && %s < %s)", value, value, low, value, high)
	}
	return typeName(to) + "(" + value + ")"
}

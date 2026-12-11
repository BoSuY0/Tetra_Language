package cpuraster

import (
	"fmt"
	"strings"

	ir "tetra_language/compiler/ir/renderir"
)

func (e *generator) operation(i ir.Instruction, out string) error {
	a := varName(i.Args[0])
	t := e.types[i.Args[0]]
	switch i.Op {
	case ir.Compose:
		for n, arg := range i.Args {
			if i.Type == ir.Mat4 {
				e.line("memcpy(%s.lane + %d, %s.lane, 4 * sizeof(float));", out, 4*n, varName(arg))
			} else {
				e.line("%s.lane[%d] = %s;", out, n, varName(arg))
			}
		}
	case ir.Extract:
		if t == ir.Mat4 {
			e.line("memcpy(%s.lane, %s.lane + %d, 4 * sizeof(float));", out, a, 4*i.Imm)
		} else {
			e.line("%s = %s.lane[%d];", out, a, i.Imm)
		}
	case ir.Cast:
		e.line("%s = %s;", out, cast(a, t, i.Type))
	case ir.Dot, ir.Length, ir.Norm:
		e.vectorMath(i, out, a, t)
	case ir.Fwidth:
		for n := range t.Lanes() {
			ref := fmt.Sprintf("v%d[", i.Args[0])
			x := component(ref+"q ^ 1u]", t, n)
			y := component(ref+"q ^ 2u]", t, n)
			z := component(a, t, n)
			e.line("%s = fabsf(%s - %s) + fabsf(%s - %s);", component(out, t, n), x, z, y, z)
		}
	case ir.Sample:
		e.line("%s = tetra_shader_sample(%s, %s, %s);", out, a,
			varName(i.Args[1]), varName(i.Args[2]))
	default:
		if i.Op == ir.Mul && (t == ir.Mat4 || e.types[i.Args[1]] == ir.Mat4) {
			e.matrixProduct(out, a, varName(i.Args[1]), t, e.types[i.Args[1]])
			return nil
		}
		for lane := range i.Type.Lanes() {
			args := make([]string, len(i.Args))
			for n, arg := range i.Args {
				args[n] = component(varName(arg), e.types[arg], lane)
			}
			expr, err := scalarExpr(i.Op, t.Element(), args)
			if err != nil {
				return err
			}
			e.line("%s = %s;", component(out, i.Type, lane), expr)
		}
	}
	return nil
}

func component(v string, t ir.Type, lane int) string {
	if t.Lanes() > 1 {
		return fmt.Sprintf("%s.lane[%d]", v, lane)
	}
	return v
}

func (e *generator) vectorMath(i ir.Instruction, out, a string, t ir.Type) {
	b := a
	if i.Op == ir.Dot {
		b = varName(i.Args[1])
	}
	var terms []string
	for lane := range t.Lanes() {
		terms = append(terms, component(a, t, lane)+" * "+component(b, t, lane))
	}
	dot := strings.Join(terms, " + ")
	switch i.Op {
	case ir.Dot:
		e.line("%s = %s;", out, dot)
	case ir.Length:
		e.line("%s = sqrtf(%s);", out, dot)
	case ir.Norm:
		e.line("float length = sqrtf(%s);", dot)
		for lane := range t.Lanes() {
			e.line("%s = %s / length;", component(out, t, lane), component(a, t, lane))
		}
	}
}

func (e *generator) matrixProduct(out, a, b string, at, bt ir.Type) {
	for col := 0; col < 4; col++ {
		for row := 0; row < 4; row++ {
			var terms []string
			for k := 0; k < 4; k++ {
				left, right := k, k
				if at == ir.Mat4 {
					left = 4*k + row
				}
				if bt == ir.Mat4 {
					right = 4*col + k
				}
				terms = append(terms, fmt.Sprintf("%s.lane[%d] * %s.lane[%d]", a, left, b, right))
			}
			slot := 4*col + row
			switch {
			case at == ir.Vec4:
				slot = col
			case bt == ir.Vec4:
				slot = row
			}
			e.line("%s.lane[%d] = %s;", out, slot, strings.Join(terms, " + "))
			if at == ir.Vec4 {
				break
			}
		}
		if bt == ir.Vec4 {
			break
		}
	}
}

func cast(a string, from, to ir.Type) string {
	switch {
	case from == ir.F32 && to == ir.I32:
		return fmt.Sprintf("%s >= -0x1p31f && %s < 0x1p31f ? (int32_t)%s : 0", a, a, a)
	case from == ir.F32 && to == ir.U32:
		return fmt.Sprintf("%s >= 0.0f && %s < 0x1p32f ? (uint32_t)%s : 0u", a, a, a)
	case from == ir.U32 && to == ir.I32:
		return "tetra_shader_signed(" + a + ")"
	default:
		return "(" + cType(to) + ")" + a
	}
}

var binary = map[ir.Op]string{
	ir.Add: "+", ir.Sub: "-", ir.Mul: "*", ir.Div: "/", ir.Rem: "%",
	ir.Eq: "==", ir.Ne: "!=", ir.Lt: "<", ir.Le: "<=", ir.Gt: ">", ir.Ge: ">=",
	ir.And: "&&", ir.Or: "||",
}

var mathFunction = map[ir.Op]string{
	ir.Abs: "fabsf", ir.Pow: "powf", ir.Sin: "sinf", ir.Cos: "cosf",
	ir.Sqrt: "sqrtf", ir.Exp: "expf", ir.Mix: "tetra_shader_mix", ir.Smooth: "tetra_shader_smooth",
}

func scalarExpr(op ir.Op, t ir.Type, args []string) (string, error) {
	a := args[0]
	switch op {
	case ir.Min, ir.Max:
		return minmax(op, t, a, args[1]), nil
	case ir.Clamp:
		return minmax(ir.Min, t, minmax(ir.Max, t, a, args[1]), args[2]), nil
	case ir.Neg, ir.Abs:
		if t == ir.I32 {
			neg := "tetra_shader_signed(0u - (uint32_t)" + a + ")"
			if op == ir.Abs {
				return a + " < 0 ? " + neg + " : " + a, nil
			}
			return neg, nil
		}
		if op == ir.Neg {
			return "-" + a, nil
		}
	case ir.Not:
		return "!" + a, nil
	case ir.Add, ir.Sub, ir.Mul:
		if t == ir.I32 {
			return fmt.Sprintf("tetra_shader_signed((uint32_t)%s %s (uint32_t)%s)",
				a, binary[op], args[1]), nil
		}
	case ir.Div, ir.Rem:
		b := args[1]
		switch t {
		case ir.I32:
			fn := "tetra_shader_idiv"
			if op == ir.Rem {
				fn = "tetra_shader_irem"
			}
			return fmt.Sprintf("%s(%s, %s)", fn, a, b), nil
		case ir.U32:
			return fmt.Sprintf("%s ? %s %s %s : 0u", b, a, binary[op], b), nil
		}
	}
	if fn, ok := mathFunction[op]; ok {
		return fn + "(" + strings.Join(args, ", ") + ")", nil
	}
	if symbol, ok := binary[op]; ok {
		return strings.Join(args, " "+symbol+" "), nil
	}
	return "", fmt.Errorf("CPU shader cannot materialize %s", op)
}

func minmax(op ir.Op, t ir.Type, a, b string) string {
	if t == ir.F32 {
		if op == ir.Min {
			return "fminf(" + a + ", " + b + ")"
		}
		return "fmaxf(" + a + ", " + b + ")"
	}
	if op == ir.Min {
		return fmt.Sprintf("(%s < %s ? %s : %s)", a, b, a, b)
	}
	return fmt.Sprintf("(%s > %s ? %s : %s)", a, b, a, b)
}

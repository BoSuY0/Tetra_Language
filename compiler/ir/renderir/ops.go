package renderir

import "fmt"

type Op string

const (
	Const   Op = "const"
	InputOp Op = "input"
	Load    Op = "load"
	Store   Op = "store"
	Push    Op = "push"
	If      Op = "if"
	Compose Op = "compose"
	Extract Op = "extract"
	Cast    Op = "cast"
	Add     Op = "add"
	Sub     Op = "sub"
	Mul     Op = "mul"
	Div     Op = "div"
	Rem     Op = "rem"
	Neg     Op = "neg"
	Eq      Op = "eq"
	Ne      Op = "ne"
	Lt      Op = "lt"
	Le      Op = "le"
	Gt      Op = "gt"
	Ge      Op = "ge"
	And     Op = "and"
	Or      Op = "or"
	Not     Op = "not"
	Dot     Op = "dot"
	Length  Op = "length"
	Norm    Op = "normalize"
	Mix     Op = "mix"
	Clamp   Op = "clamp"
	Smooth  Op = "smoothstep"
	Min     Op = "min"
	Max     Op = "max"
	Abs     Op = "abs"
	Pow     Op = "pow"
	Sin     Op = "sin"
	Cos     Op = "cos"
	Sqrt    Op = "sqrt"
	Exp     Op = "exp"
	Fwidth  Op = "fwidth"
	Sample  Op = "sample"
)

// Infer checks the operand types of a pure value operation. shape is the destination
// type for a constructor or cast. Resource accesses and control flow need a kernel.
func Infer(op Op, args []Type, shape Type) (Type, error) {
	t := Void
	if len(args) != 0 {
		t = args[0]
	}
	same := func(count int) bool {
		if len(args) != count {
			return false
		}
		for _, arg := range args {
			if arg != t {
				return false
			}
		}
		return true
	}
	numeric := t.IsFloat() || t.IsInt()
	switch op {
	case Compose:
		count := shape.Lanes()
		if shape == Mat4 {
			count = 4
		}
		if count > 1 && t == shape.Element() && same(count) {
			return shape, nil
		}
	case Extract:
		if len(args) == 1 && t.Lanes() > 1 {
			return t.Element(), nil
		}
	case Cast:
		if len(args) == 1 && numeric && t.Lanes() == 1 &&
			(shape == F32 || shape == I32 || shape == U32) {
			return shape, nil
		}
	case Mul:
		if len(args) == 2 {
			switch {
			case t == Mat4 && (args[1] == Mat4 || args[1] == Vec4):
				return args[1], nil
			case t == Vec4 && args[1] == Mat4:
				return Vec4, nil
			case same(2) && numeric:
				return t, nil
			}
		}
	case Add, Sub, Div, Min, Max:
		if same(2) && numeric {
			return t, nil
		}
	case Rem:
		if same(2) && t.IsInt() {
			return t, nil
		}
	case Neg, Abs:
		if same(1) && (t.IsFloat() || t == I32) {
			return t, nil
		}
	case Eq, Ne:
		if same(2) && t.Lanes() == 1 && (numeric || t == Bool) {
			return Bool, nil
		}
	case Lt, Le, Gt, Ge:
		if same(2) && t.Lanes() == 1 && numeric {
			return Bool, nil
		}
	case And, Or:
		if same(2) && t == Bool {
			return Bool, nil
		}
	case Not:
		if same(1) && t == Bool {
			return Bool, nil
		}
	case Dot:
		if same(2) && t.IsFloat() && t.Lanes() > 1 {
			return F32, nil
		}
	case Length, Norm:
		if same(1) && t.IsFloat() && t.Lanes() > 1 {
			if op == Length {
				return F32, nil
			}
			return t, nil
		}
	case Mix, Smooth:
		if same(3) && t.IsFloat() {
			return t, nil
		}
	case Clamp:
		if same(3) && numeric {
			return t, nil
		}
	case Pow:
		if same(2) && t.IsFloat() {
			return t, nil
		}
	case Sin, Cos, Sqrt, Exp, Fwidth:
		if same(1) && t.IsFloat() {
			return t, nil
		}
	case Sample:
		if len(args) == 3 && t == Texture2D && args[1] == Sampler && args[2] == Vec2 {
			return Vec4, nil
		}
	}
	return Void, fmt.Errorf("%s does not accept operand types %v", op, args)
}

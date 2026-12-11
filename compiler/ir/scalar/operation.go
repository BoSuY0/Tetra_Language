package scalar

// Op identifies a scalar operation in executable IR. These IDs are stable in Todex.
type Op int32

const (
	Add Op = iota + 1
	Sub
	Mul
	Div
	Rem
	Eq
	Ne
	Lt
	Le
	Gt
	Ge
	And
	Or
	Xor
	Shl
	Shr
	Rotl
	Rotr
	Neg
	Not
	Clz
	Ctz
	Popcnt
	Bswap
	Cast
)

func (op Op) Comparison() bool { return op >= Eq && op <= Ge }
func (op Op) Shift() bool      { return op >= Shl && op <= Rotr }

type Signature struct {
	Operands [2]Kind
	Arity    int
	Result   Kind
}

// Check gives the types required by an operation. The auxiliary type is used
// only for a shift count or a cast result.
func (op Op) Check(kind, other Kind) (Signature, bool) {
	invalid := Signature{}
	if kind.Bits() == 0 || op != Cast && !op.Shift() && other != Invalid {
		return invalid, false
	}
	s := Signature{Operands: [2]Kind{kind, kind}, Arity: 2, Result: kind}
	ints := kind.Integer()
	switch {
	case op >= Add && op <= Div:
		return s, ints || kind.Float()
	case op == Rem || op >= And && op <= Xor:
		return s, ints
	case op.Comparison():
		s.Result = I32
		return s, true
	case op.Shift():
		s.Operands[1] = other
		return s, ints && other.Integer()
	case op == Neg:
		s.Arity = 1
		return s, kind.Signed() || kind.Float()
	case op >= Not && op <= Popcnt:
		s.Arity = 1
		return s, ints
	case op == Bswap:
		s.Arity = 1
		return s, ints && kind.Bits() >= 16
	case op == Cast:
		s.Arity, s.Result = 1, other
		return s, other.Bits() != 0 && !(kind == Char && other.Float()) &&
			!(kind.Float() && other == Char)
	}
	return invalid, false
}

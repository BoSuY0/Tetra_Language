// Package scalar describes the machine representation of source scalars.
package scalar

// Kind identifies a scalar representation. These IDs are stable in Todex.
type Kind uint8

const (
	Invalid Kind = iota
	I8
	I16
	I32
	I64
	U8
	U16
	U32
	U64
	F32
	F64
	Char
)

var names = [...]string{
	"", "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "f32", "f64", "char",
}

func Lookup(name string) Kind {
	for k := I8; k <= Char; k++ {
		if names[k] == name {
			return k
		}
	}
	return Invalid
}

func (k Kind) String() string {
	if k > Char {
		return ""
	}
	return names[k]
}

func (k Kind) Signed() bool  { return k >= I8 && k <= I64 }
func (k Kind) Integer() bool { return k >= I8 && k <= U64 }
func (k Kind) Float() bool   { return k == F32 || k == F64 }

func (k Kind) Bits() int {
	switch k {
	case I8, U8:
		return 8
	case I16, U16:
		return 16
	case I32, U32, F32, Char:
		return 32
	case I64, U64, F64:
		return 64
	default:
		return 0
	}
}

func (k Kind) MinSignedMagnitude() uint64 {
	if k.Signed() {
		return uint64(1) << (k.Bits() - 1)
	}
	return 0
}

func (k Kind) MaxInteger() uint64 {
	if !k.Integer() {
		return 0
	}
	if k.Signed() {
		return k.MinSignedMagnitude() - 1
	}
	return (uint64(1) << k.Bits()) - 1
}

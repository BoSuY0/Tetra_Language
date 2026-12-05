package ir

import "fmt"

// CValue bridges the slots of a checked Tetra value and an addressable C value.
// Leaves are ordered by Tetra slot. Offset and size describe the C layout.
type CValue struct {
	Size, Align int
	Scalar      string
	Leaves      []CLeaf
}

type CLeaf struct {
	Type         string
	Offset, Size int
}

func CScalarValue(name string, size int) CValue {
	return CValue{Size: size, Align: size, Scalar: name, Leaves: []CLeaf{{Type: name, Size: size}}}
}

// CCallABI applies only at a foreign boundary. Internally, Tetra keeps its
// normal calling convention and ownership metadata.
type CCallABI struct {
	Params   []CValue
	Return   CValue
	Variadic bool
	Fixed    int
	Indirect bool
}

func UsesCABI(fn IRFunc) bool {
	for _, instr := range fn.Instrs {
		if instr.CABI != nil || instr.CAddress {
			return true
		}
	}
	return false
}

func (abi *CCallABI) CheckSlots(args, result int) error {
	if abi.Fixed < 0 || abi.Fixed > len(abi.Params) ||
		!abi.Variadic && abi.Fixed != len(abi.Params) {
		return fmt.Errorf("invalid C ABI fixed argument count")
	}
	inputs := 0
	if abi.Indirect {
		inputs++
	}
	for _, param := range abi.Params {
		if err := param.validate(false); err != nil {
			return err
		}
		inputs += len(param.Leaves)
	}
	if err := abi.Return.validate(true); err != nil {
		return err
	}
	if args != inputs || result != len(abi.Return.Leaves) {
		return fmt.Errorf("C ABI slot counts do not match operand stack")
	}
	return nil
}

func (value CValue) validate(canBeVoid bool) error {
	if canBeVoid && value.Size == 0 && len(value.Leaves) == 0 {
		return nil
	}
	if value.Size <= 0 || value.Size > 1<<20 || value.Align < 1 ||
		value.Align > 16 || value.Align&(value.Align-1) != 0 || len(value.Leaves) == 0 {
		return fmt.Errorf("unsupported C ABI value layout")
	}
	if value.Scalar != "" && (len(value.Leaves) != 1 ||
		value.Leaves[0] != (CLeaf{Type: value.Scalar, Size: value.Size})) {
		return fmt.Errorf("C ABI scalar layout does not match its leaf")
	}
	for _, leaf := range value.Leaves {
		switch leaf.Size {
		case 1, 2, 4, 8:
		default:
			return fmt.Errorf("invalid C ABI leaf width")
		}
		if leaf.Type == "" || leaf.Offset < 0 || leaf.Offset > value.Size-leaf.Size {
			return fmt.Errorf("C ABI leaf outside value layout")
		}
	}
	return nil
}

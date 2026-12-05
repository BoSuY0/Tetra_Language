package lower

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) lowerDeviceCall(e *frontend.CallExpr, spec semantics.DeviceSpec) (int, error) {
	for _, arg := range e.Args {
		slots, err := l.lowerExpr(arg)
		if err != nil {
			return 0, err
		}
		if slots != 1 {
			return 0, fmt.Errorf("%s: %s requires scalar arguments", frontend.FormatPos(e.At), e.Name)
		}
	}
	name := spec.Scalar
	if name == "" && len(e.TypeArgs) == 1 {
		name = e.TypeArgs[0].Name
	}
	value := semantics.AssemblyScalar(name, l.types)
	instr := ir.IRInstr{
		Kind: ir.IRDeviceOperation, Volatile: true, Imm: int32(value.Bits() / 8),
		Imm64: uint64(spec.Op), Pos: e.At,
	}
	switch spec.Op {
	case ir.DeviceVolatileRead:
		instr.Kind, instr.Imm64 = ir.IRRawLoad, 0
		if value.Signed() && instr.Imm < 4 {
			instr.Imm = -instr.Imm
		}
	case ir.DeviceVolatileWrite:
		instr.Kind, instr.Imm64 = ir.IRRawStore, 0
	}
	l.emit(instr)
	_, results, _ := ir.DeviceOperation(spec.Op)
	return results, nil
}

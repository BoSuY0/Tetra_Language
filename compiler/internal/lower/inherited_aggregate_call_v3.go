package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

// Bind hidden authority and all source values to the same call as the token
// lanes. A correct token sequence cannot authenticate a changed slice header.
func (l *lowerer) sealInheritedAggregateCallValuesV3(
	call *frontend.CallExpr, abi *linuxX64OwnerTokenLoweringABI,
) ([]ir.IRInstr, error) {
	sig := l.funcs[call.Name]
	if !l.inheritedMemoryCallABIV3 || !abi.hasInheritedMemoryBinding() ||
		len(call.Args) != len(sig.ParamTypes) {
		return nil, fmt.Errorf("inherited aggregate call has no complete source signature")
	}
	expected := []ir.IRInstr{
		{Kind: ir.IRLoadLocal, Local: 0, Pos: call.At},
		{Kind: ir.IRLoadLocal, Local: 1, Pos: call.At},
	}
	for index, arg := range call.Args {
		name, named := arg.(*frontend.IdentExpr)
		if !named {
			return nil, fmt.Errorf("inherited aggregate argument is not a named local")
		}
		local, exists := l.locals[name.Name]
		info := l.types[sig.ParamTypes[index]]
		if !exists || local.Base < 2 || local.TypeName != sig.ParamTypes[index] ||
			info == nil || local.SlotCount != info.SlotCount {
			return nil, fmt.Errorf("inherited aggregate argument changes checked storage")
		}
		for offset := 0; offset < local.SlotCount; offset++ {
			expected = append(expected, ir.IRInstr{
				Kind: ir.IRLoadLocal, Local: local.Base + offset, Pos: arg.Pos(),
			})
		}
	}
	if len(expected)+len(abi.paramTokenSlots()) != physicalParamSlots(0, abi) {
		return nil, fmt.Errorf("inherited aggregate argument width differs from physical ABI")
	}
	start := len(l.instrs) - len(expected)
	if start < 0 || !reflect.DeepEqual(l.instrs[start:], expected) {
		return nil, fmt.Errorf("inherited aggregate call changed source value loads")
	}
	if err := l.recordCompositeLifecycleGroupV1(
		"inherited-call-input:"+releaseSource(call.At), start,
	); err != nil {
		return nil, err
	}
	return append([]ir.IRInstr(nil), l.instrs[start:]...), nil
}

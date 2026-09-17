package lower

import "tetra_language/compiler/internal/semantics"

func (l *lowerer) throwingCallPhysicalLayoutV3(
	name string, sig semantics.FuncSig, compact bool, resultSlots int,
) (bool, int, error) {
	if !l.inheritedMemoryCallABIV3Enabled {
		return compact, resultSlots, nil
	}
	abi, err := deriveLinuxX64MemoryLoweringABI(name, sig, l.types, l.releaseDescriptors,
		l.target, l.physicalOwnerTokenEnabled, true)
	if err != nil {
		return false, 0, err
	}
	if abi.hasInheritedMemoryBinding() {
		return false, physicalResultSlots(resultSlots, abi), nil
	}
	return compact, resultSlots, nil
}

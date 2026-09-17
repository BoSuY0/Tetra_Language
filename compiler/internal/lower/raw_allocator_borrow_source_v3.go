package lower

import (
	"fmt"

	"tetra_language/compiler/internal/physicalabi"
)

func (f *canonicalReleaseFunction) installBorrowedRawLocalsV3(l *lowerer) error {
	if !l.inheritedMemoryCallABIV3 {
		return nil
	}
	sig := l.funcs[f.name]
	for id, binding := range f.bindings {
		if !binding.entry || (binding.storage != canonicalReleaseStorageRawAllocator &&
			binding.storage != canonicalReleaseStorageRawAllocation) {
			continue
		}
		index := -1
		for i, name := range sig.ParamNames {
			if name == binding.localName {
				index = i
			}
		}
		local, ok := l.locals[binding.localName]
		if !ok || !physicalabi.IsInheritedOwnedRawParamV3(sig, index, l.types) ||
			local.TypeName != binding.binding.TypeName || local.SlotCount != binding.slots ||
			local.Base != binding.local+2 {
			return fmt.Errorf("lower: raw entry does not match its shifted source parameter")
		}
		binding.local = local.Base
		f.bindings[id] = binding
	}
	for i := range sig.ParamTypes {
		if !physicalabi.IsInheritedBorrowedAllocatorParamV3(sig, i, l.types) {
			continue
		}
		if i >= len(sig.ParamNames) {
			return fmt.Errorf("lower: missing borrowed raw allocator parameter name")
		}
		local, ok := l.locals[sig.ParamNames[i]]
		if !ok || local.TypeName != "raw.Allocator" || local.SlotCount != 2 || local.Base < 2 {
			return fmt.Errorf("lower: invalid borrowed raw allocator parameter storage")
		}
		if f.rawBorrowedLocalsV3 == nil {
			f.rawBorrowedLocalsV3 = map[int]bool{}
		}
		f.rawBorrowedLocalsV3[local.Base] = true
		f.rawBorrowedLocalsV3[local.Base+1] = true
	}
	return nil
}

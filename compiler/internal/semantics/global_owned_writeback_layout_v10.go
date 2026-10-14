package semantics

import "tetra_language/compiler/internal/releasecontract"

// Enumerating allocation paths must not hide an opaque resource or a guarded
// child. Require the complete derived descriptor to contain exactly those
// allocation leaves before a whole-root writeback reaches PLIR.
func globalOwnedWritebackLayoutV10(program *CheckedProgram, sig FuncSig, index int) bool {
	if index < 0 || index >= len(sig.ParamReleaseDescriptors) ||
		sig.ParamReleaseDescriptors[index] == nil {
		return false
	}
	ref := sig.ParamReleaseDescriptors[index]
	if ref.Kind != releasecontract.DescriptorRefConcrete {
		return false
	}
	leaves, supported := OwnedAllocationLeavesV1(sig.ParamTypes[index], program.Types)
	if !supported || len(leaves) == 0 {
		return false
	}
	pool := map[string]releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range program.ReleaseDescriptors {
		pool[descriptor.ID] = descriptor
	}
	active := map[string]bool{}
	var walk func(string) (int, bool)
	walk = func(id string) (int, bool) {
		descriptor, found := pool[id]
		if !found || active[id] || len(descriptor.Guards) != 0 {
			return 0, false
		}
		active[id] = true
		defer delete(active, id)
		switch descriptor.Action.Kind {
		case releasecontract.ReleaseActionAllocation:
			return 1, descriptor.EarlyReleaseSafe && len(descriptor.Children) == 0
		case releasecontract.ReleaseActionChildren:
			count := 0
			for _, child := range descriptor.Children {
				n, supported := walk(child.DescriptorID)
				if !supported {
					return 0, false
				}
				count += n
			}
			return count, count != 0
		}
		return 0, false
	}
	count, supported := walk(ref.DescriptorID)
	return supported && count == len(leaves)
}

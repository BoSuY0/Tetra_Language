package callabi

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
)

// IRFunctionSourceValueBaseV3 authenticates the closed Memory CallABI v3
// function metadata and returns the first source-visible parameter/local slot.
// Functions without a memory domain have no hidden prefix.
func IRFunctionSourceValueBaseV3(fn ir.IRFunc) (int, error) {
	if fn.ParamSlots < 0 {
		return 0, fmt.Errorf("callabi v3: function %q has negative parameter slots", fn.Name)
	}
	if !fn.RequiresMemDomain {
		if fn.SourceValueBaseLocal != 0 {
			return 0, fmt.Errorf(
				"callabi v3: function %q injects a hidden source prefix without memory",
				fn.Name,
			)
		}
		return 0, nil
	}
	if !fn.RequiresCallABIDigest ||
		!validCallABIV3SHA256Digest(fn.CallABIDigest) ||
		!validCallABIV3SHA256Digest(fn.LogicalCallABIDigest) {
		return 0, fmt.Errorf(
			"callabi v3: function %q memory identity is incomplete",
			fn.Name,
		)
	}
	if fn.CallABIDigest == fn.LogicalCallABIDigest {
		return 0, fmt.Errorf(
			"callabi v3: function %q physical/logical digest substitution",
			fn.Name,
		)
	}
	if fn.MemoryDomainLocal != 0 || fn.AllocatorAuthorityLocal != 1 ||
		fn.ParamSlots < LinuxX64MemoryBindingSlotCountV3 {
		return 0, fmt.Errorf(
			("callabi v3: function %q hidden memory binding is not the " +
				"canonical domain/authority pair"),
			fn.Name,
		)
	}
	if fn.SourceValueBaseLocal < LinuxX64MemoryBindingSlotCountV3 ||
		fn.SourceValueBaseLocal > fn.ParamSlots ||
		(fn.SourceValueBaseLocal-LinuxX64MemoryBindingSlotCountV3)%2 != 0 {
		return 0, fmt.Errorf(
			"callabi v3: function %q hidden source prefix is not canonical",
			fn.Name,
		)
	}
	return fn.SourceValueBaseLocal, nil
}

// ValidateIRCallMemoryBindingV3 proves that a physical call consumes the
// enclosing function's authenticated hidden memory-domain pair.
func ValidateIRCallMemoryBindingV3(fn ir.IRFunc, call ir.IRInstr) error {
	base, err := IRFunctionSourceValueBaseV3(fn)
	if err != nil {
		return err
	}
	if base == 0 {
		if call.RequiresMemDomain {
			return fmt.Errorf(
				"callabi v3: call %q injects a memory binding into a non-memory caller",
				call.Name,
			)
		}
		return nil
	}
	if !call.RequiresMemDomain ||
		call.MemoryDomainLocal != fn.MemoryDomainLocal ||
		call.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal ||
		!validCallABIV3SHA256Digest(call.CallABIDigest) ||
		!validCallABIV3SHA256Digest(call.LogicalCallABIDigest) ||
		call.CallABIDigest == call.LogicalCallABIDigest {
		return fmt.Errorf(
			"callabi v3: call %q does not preserve an authenticated memory binding",
			call.Name,
		)
	}
	return nil
}

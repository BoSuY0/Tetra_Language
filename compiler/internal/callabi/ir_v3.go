package callabi

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
)

// IRFunctionSourceValueBaseV3 authenticates the closed Memory CallABI v3
// function metadata and returns the first source-visible parameter/local slot.
// Functions without Memory or privacy have no hidden prefix.
func IRFunctionSourceValueBaseV3(fn ir.IRFunc) (int, error) {
	if fn.ParamSlots < 0 {
		return 0, fmt.Errorf("callabi v3: function %q has negative parameter slots", fn.Name)
	}
	if !fn.RequiresMemDomain && !fn.RequiresPrivacyContext {
		if fn.SourceValueBaseLocal != 0 {
			return 0, fmt.Errorf(
				"callabi v3: function %q injects a hidden source prefix without authority",
				fn.Name,
			)
		}
		return 0, nil
	}
	if !fn.RequiresCallABIDigest ||
		!validCallABIV3SHA256Digest(fn.CallABIDigest) ||
		!validCallABIV3SHA256Digest(fn.LogicalCallABIDigest) {
		return 0, fmt.Errorf(
			"callabi v3: function %q hidden authority identity is incomplete",
			fn.Name,
		)
	}
	if fn.CallABIDigest == fn.LogicalCallABIDigest {
		return 0, fmt.Errorf(
			"callabi v3: function %q physical/logical digest substitution",
			fn.Name,
		)
	}
	prefix := 0
	if fn.RequiresMemDomain {
		if fn.MemoryDomainLocal != 0 || fn.AllocatorAuthorityLocal != 1 ||
			fn.ParamSlots < LinuxX64MemoryBindingSlotCountV3 {
			return 0, fmt.Errorf(
				("callabi v3: function %q hidden memory binding is not the " +
					"canonical domain/authority pair"),
				fn.Name,
			)
		}
		prefix = LinuxX64MemoryBindingSlotCountV3
	} else if fn.MemoryDomainLocal != -1 || fn.AllocatorAuthorityLocal != -1 {
		return 0, fmt.Errorf(
			"callabi v3: function %q has Memory locals without Memory authority",
			fn.Name,
		)
	}
	if fn.RequiresPrivacyContext {
		if fn.PrivacyContextDigest != PrivacyCallABIContractDigestV1 ||
			fn.PrivacyContextBaseLocal < prefix ||
			(fn.PrivacyContextBaseLocal-prefix)%2 != 0 ||
			fn.SourceValueBaseLocal != fn.PrivacyContextBaseLocal+
				LinuxX64PrivacyContextSlotCountV3 {
			return 0, fmt.Errorf(
				"callabi v3: function %q privacy context prefix is not canonical",
				fn.Name,
			)
		}
	} else if fn.PrivacyContextBaseLocal != 0 || fn.PrivacyContextDigest != "" {
		return 0, fmt.Errorf(
			"callabi v3: function %q has privacy metadata without privacy authority",
			fn.Name,
		)
	}
	if fn.SourceValueBaseLocal < prefix || fn.SourceValueBaseLocal > fn.ParamSlots ||
		!fn.RequiresPrivacyContext && (fn.SourceValueBaseLocal-prefix)%2 != 0 {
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
		if call.RequiresMemDomain || call.RequiresPrivacyContext {
			return fmt.Errorf(
				"callabi v3: call %q injects hidden authority into an ordinary caller",
				call.Name,
			)
		}
		return nil
	}
	if (call.RequiresMemDomain || call.RequiresPrivacyContext) &&
		(!validCallABIV3SHA256Digest(call.CallABIDigest) ||
			!validCallABIV3SHA256Digest(call.LogicalCallABIDigest) ||
			call.CallABIDigest == call.LogicalCallABIDigest) {
		return fmt.Errorf(
			"callabi v3: call %q has incomplete hidden authority identity",
			call.Name,
		)
	}
	if call.RequiresMemDomain &&
		(!fn.RequiresMemDomain ||
			call.MemoryDomainLocal != fn.MemoryDomainLocal ||
			call.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal) {
		return fmt.Errorf(
			"callabi v3: call %q does not preserve an authenticated memory binding",
			call.Name,
		)
	}
	if call.RequiresPrivacyContext &&
		(!fn.RequiresPrivacyContext ||
			call.PrivacyContextBaseLocal != fn.PrivacyContextBaseLocal ||
			call.PrivacyContextDigest != PrivacyCallABIContractDigestV1) {
		return fmt.Errorf(
			"callabi v3: call %q does not preserve an authenticated privacy context",
			call.Name,
		)
	}
	return nil
}

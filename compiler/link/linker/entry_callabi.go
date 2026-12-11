package linker

import (
	"fmt"

	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

type linuxX64EntryCallABIV3 struct {
	paramSlots      int
	binding         *callabi.MemoryDomainBindingV1
	requiresPrivacy bool
}

// BrokerEntrySlots validates both identities before a standalone broker
// adapter forwards the hidden context to a privacy-aware entry.
func BrokerEntrySlots(objects []*tobj.Object, name string) (int, error) {
	abi, err := resolveLinuxX64EntryCallABIV3(objects, name)
	if err != nil || !abi.requiresPrivacy {
		return 0, err
	}
	return abi.paramSlots, nil
}

func resolveLinuxX64EntryCallABIV3(
	objects []*tobj.Object,
	mainName string,
) (linuxX64EntryCallABIV3, error) {
	var entry *tobj.Symbol
	for _, object := range objects {
		if object == nil {
			continue
		}
		for index := range object.Symbols {
			symbol := &object.Symbols[index]
			if symbol.Name != mainName {
				continue
			}
			if entry != nil {
				return linuxX64EntryCallABIV3{}, fmt.Errorf(
					"duplicate symbol %q",
					mainName,
				)
			}
			entry = symbol
		}
	}
	if entry == nil || !entry.HasSignature || entry.ParamSlots == 0 {
		return linuxX64EntryCallABIV3{}, nil
	}
	requiresMemDomain := entry.ParamSlots == callabi.LinuxX64MemoryBindingSlotCountV3 ||
		entry.ParamSlots == callabi.LinuxX64MemoryBindingSlotCountV3+
			callabi.LinuxX64PrivacyContextSlotCountV3
	requiresPrivacy := entry.ParamSlots == callabi.LinuxX64PrivacyContextSlotCountV3 ||
		entry.ParamSlots == callabi.LinuxX64MemoryBindingSlotCountV3+
			callabi.LinuxX64PrivacyContextSlotCountV3
	if (!requiresMemDomain && !requiresPrivacy) || entry.ReturnSlots != 1 {
		return linuxX64EntryCallABIV3{}, fmt.Errorf(
			"entry symbol %q has incompatible signature params=%d returns=%d",
			mainName,
			entry.ParamSlots,
			entry.ReturnSlots,
		)
	}
	if !entry.HasContractDigest {
		return linuxX64EntryCallABIV3{}, fmt.Errorf(
			"entry CallABI v3 %q is missing semantic function identity",
			mainName,
		)
	}
	if !entry.HasCallABIDigest {
		return linuxX64EntryCallABIV3{}, fmt.Errorf(
			"entry CallABI v3 %q is missing physical identity",
			mainName,
		)
	}
	owners, err := callabi.NewOwnerTokenABIContractV1(nil)
	if err != nil {
		return linuxX64EntryCallABIV3{}, fmt.Errorf(
			"entry CallABI v3 owner-token identity: %w",
			err,
		)
	}
	expected, err := callabi.DeriveLinuxX64CallABIV3(
		callabi.LinuxX64CallABIRequestV3{
			ResultValueSlots:              1,
			OwnerTokens:                   owners,
			RequiresMemDomain:             requiresMemDomain,
			RequiresPrivacyContext:        requiresPrivacy,
			LogicalFunctionContractDigest: entry.ContractDigestString(),
		},
	)
	if err != nil {
		return linuxX64EntryCallABIV3{}, fmt.Errorf(
			"entry CallABI v3 %q derivation failed: %w",
			mainName,
			err,
		)
	}
	if entry.CallABIDigestString() != expected.PhysicalDigest {
		return linuxX64EntryCallABIV3{}, fmt.Errorf(
			"entry CallABI v3 %q physical identity mismatch",
			mainName,
		)
	}
	var binding *callabi.MemoryDomainBindingV1
	if requiresMemDomain {
		binding = &callabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		}
	}
	return linuxX64EntryCallABIV3{
		paramSlots:      entry.ParamSlots,
		binding:         binding,
		requiresPrivacy: requiresPrivacy,
	}, nil
}

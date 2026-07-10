package physicalabi

import (
	"fmt"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/semantics"
)

func DeriveLinuxX64Function(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
) (*callabi.LinuxX64CallABIV2, error) {
	lanes := make([]callabi.OwnerTokenLaneV1, 0, len(sig.ParamTypes)+1)
	for index, typeName := range sig.ParamTypes {
		if !isExactOwnedSlice(typeName) ||
			index >= len(sig.ParamReleaseDescriptors) ||
			sig.ParamReleaseDescriptors[index] == nil {
			continue
		}
		ownership := ""
		if index < len(sig.ParamOwnership) {
			ownership = sig.ParamOwnership[index]
		}
		site := callabi.OwnerTokenLaneSiteParamV1
		switch ownership {
		case "consume":
		case "inout":
			site = callabi.OwnerTokenLaneSiteInoutV1
		default:
			return nil, fmt.Errorf(
				"physical ABI: function %q owned slice parameter %d has unsupported mode %q",
				name,
				index,
				ownership,
			)
		}
		lanes = append(lanes, callabi.OwnerTokenLaneV1{
			Site:       site,
			ParamIndex: index,
			LeafPath:   "",
			Kind:       callabi.OwnerTokenLaneAuthorityV1,
		})
	}
	if isExactOwnedSlice(sig.ReturnType) && sig.ReturnReleaseDescriptor != nil &&
		sig.ReturnOwnership != "borrow" {
		lanes = append(lanes, callabi.OwnerTokenLaneV1{
			Site:       callabi.OwnerTokenLaneSiteResultV1,
			ParamIndex: callabi.OwnerTokenNoParamV1,
			LeafPath:   "",
			Kind:       callabi.OwnerTokenLaneAuthorityV1,
		})
	}
	if len(lanes) == 0 {
		return nil, nil
	}
	if sig.ThrowsType != "" {
		return nil, fmt.Errorf(
			"physical ABI: function %q owner-token ABI with throws is not yet supported",
			name,
		)
	}
	ownerTokens, err := callabi.NewOwnerTokenABIContractV1(lanes)
	if err != nil {
		return nil, fmt.Errorf("physical ABI: function %q owner-token contract: %w", name, err)
	}
	paramLayouts := make([]callabi.LinuxX64ParamLayoutV2, len(sig.ParamTypes))
	paramValueSlots := 0
	inoutValueSlots := 0
	for index, typeName := range sig.ParamTypes {
		info, ok := types[typeName]
		if !ok || info == nil || info.SlotCount < 0 {
			return nil, fmt.Errorf(
				"physical ABI: function %q cannot resolve parameter %d type %q",
				name,
				index,
				typeName,
			)
		}
		layout := callabi.LinuxX64ParamLayoutV2{
			Mode:            callabi.LinuxX64ParamInputV2,
			InputValueSlots: info.SlotCount,
		}
		if index < len(sig.ParamOwnership) && sig.ParamOwnership[index] == "inout" {
			layout.Mode = callabi.LinuxX64ParamInoutV2
			layout.InoutValueSlots = info.SlotCount
			inoutValueSlots += info.SlotCount
		}
		paramLayouts[index] = layout
		paramValueSlots += info.SlotCount
	}
	abi, err := callabi.DeriveLinuxX64CallABIV2(callabi.LinuxX64CallABIRequestV2{
		ParamLayouts:     paramLayouts,
		ParamValueSlots:  paramValueSlots,
		ResultValueSlots: sig.ReturnSlots,
		InoutValueSlots:  inoutValueSlots,
		OwnerTokens:      ownerTokens,
	})
	if err != nil {
		return nil, fmt.Errorf("physical ABI: function %q linux-x64 layout: %w", name, err)
	}
	return &abi, nil
}

func isExactOwnedSlice(typeName string) bool {
	switch typeName {
	case "[]u8", "[]u16", "[]i32":
		return true
	default:
		return false
	}
}

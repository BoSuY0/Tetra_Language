package physicalabi

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func DeriveLinuxX64Function(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
) (*callabi.LinuxX64CallABIV2, error) {
	return DeriveLinuxX64FunctionWithReleaseDescriptors(
		name,
		sig,
		types,
		nil,
	)
}

func DeriveLinuxX64FunctionWithReleaseDescriptors(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
) (*callabi.LinuxX64CallABIV2, error) {
	if !functionHasPhysicalReleaseMetadata(sig) {
		return nil, nil
	}
	inputs, err := deriveLinuxX64FunctionABIInputs(
		name,
		sig,
		types,
		descriptors,
	)
	if err != nil {
		return nil, err
	}
	if len(inputs.ownerTokens.Lanes) == 0 {
		return nil, nil
	}
	if sig.ThrowsType != "" {
		return nil, fmt.Errorf(
			"physical ABI: function %q owner-token ABI with throws is not yet supported",
			name,
		)
	}
	abi, err := callabi.DeriveLinuxX64CallABIV2(callabi.LinuxX64CallABIRequestV2{
		ParamLayouts:     inputs.paramLayouts,
		ParamValueSlots:  inputs.paramValueSlots,
		ResultValueSlots: sig.ReturnSlots,
		InoutValueSlots:  inputs.inoutValueSlots,
		OwnerTokens:      inputs.ownerTokens,
	})
	if err != nil {
		return nil, fmt.Errorf("physical ABI: function %q linux-x64 layout: %w", name, err)
	}
	return &abi, nil
}

// DeriveLinuxX64FunctionV3 derives the active full-v1 physical call contract.
// Unlike the legacy owner-token-only v2 helper, a normalized `uses mem`
// function has a contract even when it carries no ownership lanes.
func DeriveLinuxX64FunctionV3(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
) (*callabi.LinuxX64CallABIV3, error) {
	return DeriveLinuxX64FunctionV3WithReleaseDescriptors(name, sig, types, nil)
}

func DeriveLinuxX64FunctionV3WithReleaseDescriptors(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
) (*callabi.LinuxX64CallABIV3, error) {
	return DeriveLinuxX64FunctionV3WithOwnerTokenMode(
		name,
		sig,
		types,
		descriptors,
		true,
	)
}

// DeriveLinuxX64FunctionV3WithOwnerTokenMode keeps the logical function
// identity unchanged while selecting whether this physical build declares the
// release-metadata suffix. The hidden Memory binding is independent and is
// always present for normalized `uses mem`.
func DeriveLinuxX64FunctionV3WithOwnerTokenMode(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
	includeOwnerTokens bool,
) (*callabi.LinuxX64CallABIV3, error) {
	requiresMemDomain := functionRequiresMemoryDomainV3(sig) ||
		includeOwnerTokens && functionHasAllocationMetadataV1(sig, types, descriptors)
	requiresPrivacyContext := functionRequiresPrivacyContextV1(sig)
	if !requiresMemDomain &&
		!requiresPrivacyContext &&
		(!includeOwnerTokens || !functionHasPhysicalReleaseMetadata(sig)) {
		return nil, nil
	}
	physicalSig := sig
	if !includeOwnerTokens {
		physicalSig.ParamReleaseDescriptors = nil
		physicalSig.ReturnReleaseDescriptor = nil
		physicalSig.ThrowReleaseDescriptor = nil
		descriptors = nil
	}
	inputs, err := deriveLinuxX64FunctionABIInputs(
		name,
		physicalSig,
		types,
		descriptors,
	)
	if err != nil {
		return nil, err
	}
	if !requiresMemDomain && !requiresPrivacyContext && len(inputs.ownerTokens.Lanes) == 0 {
		return nil, nil
	}
	resultValueSlots := sig.ReturnSlots
	errorValueSlots := 0
	throws := sig.ThrowsType != ""
	if throws {
		resultInfo, ok := types[sig.ReturnType]
		if !ok || resultInfo == nil || resultInfo.SlotCount < 0 {
			return nil, fmt.Errorf(
				"physical ABI: function %q cannot resolve result type %q",
				name,
				sig.ReturnType,
			)
		}
		errorInfo, ok := types[sig.ThrowsType]
		if !ok || errorInfo == nil || errorInfo.SlotCount < 0 {
			return nil, fmt.Errorf(
				"physical ABI: function %q cannot resolve error type %q",
				name,
				sig.ThrowsType,
			)
		}
		resultValueSlots = resultInfo.SlotCount
		errorValueSlots = errorInfo.SlotCount
	}
	functionContractDigest, err := semantics.FunctionContractDigest(name, sig)
	if err != nil {
		return nil, fmt.Errorf(
			"physical ABI: function %q semantic contract: %w",
			name,
			err,
		)
	}
	abi, err := callabi.DeriveLinuxX64CallABIV3(callabi.LinuxX64CallABIRequestV3{
		ParamLayouts:                  inputs.paramLayouts,
		ParamValueSlots:               inputs.paramValueSlots,
		ResultValueSlots:              resultValueSlots,
		InoutValueSlots:               inputs.inoutValueSlots,
		ErrorValueSlots:               errorValueSlots,
		Throws:                        throws,
		OwnerTokens:                   inputs.ownerTokens,
		RequiresMemDomain:             requiresMemDomain,
		RequiresPrivacyContext:        requiresPrivacyContext,
		RawPointerBoundsLeaves:        rawPointerBoundsParamsV3(sig, types, requiresMemDomain),
		LogicalFunctionContractDigest: functionContractDigest,
	})
	if err != nil {
		return nil, fmt.Errorf("physical ABI: function %q linux-x64 v3 layout: %w", name, err)
	}
	return &abi, nil
}

func rawPointerBoundsParamsV3(
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	requiresMemDomain bool,
) []callabi.LinuxX64RawPointerParamV3 {
	if !requiresMemDomain {
		return nil
	}
	params := make([]callabi.LinuxX64RawPointerParamV3, 0)
	for index, typeName := range sig.ParamTypes {
		if index >= len(sig.ParamOwnership) || sig.ParamOwnership[index] != "borrow" {
			continue
		}
		for _, valueSlot := range rawPointerValueSlotsV3(
			typeName,
			types,
			map[string]bool{},
		) {
			params = append(params, callabi.LinuxX64RawPointerParamV3{
				ParamIndex: index,
				ValueSlot:  valueSlot,
			})
		}
	}
	return params
}

func rawPointerValueSlotsV3(
	typeName string,
	types map[string]*semantics.TypeInfo,
	active map[string]bool,
) []int {
	if typeName == "ptr" {
		return []int{0}
	}
	info := types[typeName]
	if info == nil || active[typeName] {
		return nil
	}
	active[typeName] = true
	defer delete(active, typeName)
	slots := make([]int, 0)
	appendSlots := func(base int, child []int) {
		for _, slot := range child {
			slots = append(slots, base+slot)
		}
	}
	switch info.Kind {
	case semantics.TypeStruct:
		for _, field := range info.Fields {
			appendSlots(
				field.Offset,
				rawPointerValueSlotsV3(field.TypeName, types, active),
			)
		}
	case semantics.TypeArray:
		elem := types[info.ElemType]
		if elem == nil || elem.SlotCount <= 0 {
			break
		}
		child := rawPointerValueSlotsV3(info.ElemType, types, active)
		for index := 0; index < info.ArrayLen; index++ {
			appendSlots(index*elem.SlotCount, child)
		}
	case semantics.TypeOptional:
		appendSlots(0, rawPointerValueSlotsV3(info.ElemType, types, active))
	case semantics.TypeEnum:
		for _, enumCase := range info.EnumCases {
			offset := 1
			for index, payloadType := range enumCase.PayloadTypes {
				appendSlots(
					offset,
					rawPointerValueSlotsV3(payloadType, types, active),
				)
				if index < len(enumCase.PayloadSlots) {
					offset += enumCase.PayloadSlots[index]
				}
			}
		}
	}
	sort.Ints(slots)
	out := slots[:0]
	for _, slot := range slots {
		if len(out) == 0 || out[len(out)-1] != slot {
			out = append(out, slot)
		}
	}
	return out
}

type linuxX64FunctionABIInputs struct {
	ownerTokens     callabi.OwnerTokenABIContractV1
	paramLayouts    []callabi.LinuxX64ParamLayoutV2
	paramValueSlots int
	inoutValueSlots int
}

func deriveLinuxX64FunctionABIInputs(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
) (linuxX64FunctionABIInputs, error) {
	if len(descriptors) != 0 {
		pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(descriptors)
		if err != nil {
			return linuxX64FunctionABIInputs{}, fmt.Errorf(
				"physical ABI: function %q release descriptor pool: %w",
				name,
				err,
			)
		}
		descriptors = pool.Descriptors
	}
	descriptorIndex := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(descriptors),
	)
	for _, descriptor := range descriptors {
		descriptorIndex[descriptor.ID] = descriptor
	}
	lanes := make([]callabi.OwnerTokenLaneV1, 0, len(sig.ParamTypes)+2)
	for index, typeName := range sig.ParamTypes {
		if index >= len(sig.ParamReleaseDescriptors) ||
			sig.ParamReleaseDescriptors[index] == nil {
			continue
		}
		ownership := ""
		if index < len(sig.ParamOwnership) {
			ownership = sig.ParamOwnership[index]
		}
		site := callabi.OwnerTokenLaneSiteParamV1
		switch ownership {
		case "consume", "", "owned":
		case "inout":
			site = callabi.OwnerTokenLaneSiteInoutV1
		default:
			return linuxX64FunctionABIInputs{}, fmt.Errorf(
				"physical ABI: function %q owned slice parameter %d has unsupported mode %q",
				name,
				index,
				ownership,
			)
		}
		metadata, err := physicalReleaseMetadataLanes(
			sig.ParamReleaseDescriptors[index],
			descriptorIndex,
			isExactOwnedSlice(typeName),
			site,
			index,
		)
		if err != nil {
			return linuxX64FunctionABIInputs{}, fmt.Errorf(
				"physical ABI: function %q parameter %d: %w",
				name,
				index,
				err,
			)
		}
		lanes = append(lanes, metadata...)
	}
	if sig.ReturnReleaseDescriptor != nil && sig.ReturnOwnership != "borrow" {
		metadata, err := physicalReleaseMetadataLanes(
			sig.ReturnReleaseDescriptor,
			descriptorIndex,
			isExactOwnedSlice(sig.ReturnType),
			callabi.OwnerTokenLaneSiteResultV1,
			callabi.OwnerTokenNoParamV1,
		)
		if err != nil {
			return linuxX64FunctionABIInputs{}, fmt.Errorf(
				"physical ABI: function %q result: %w",
				name,
				err,
			)
		}
		lanes = append(lanes, metadata...)
	}
	if sig.ThrowReleaseDescriptor != nil {
		metadata, err := physicalReleaseMetadataLanes(
			sig.ThrowReleaseDescriptor,
			descriptorIndex,
			isExactOwnedSlice(sig.ThrowsType),
			callabi.OwnerTokenLaneSiteErrorV1,
			callabi.OwnerTokenNoParamV1,
		)
		if err != nil {
			return linuxX64FunctionABIInputs{}, fmt.Errorf(
				"physical ABI: function %q error: %w",
				name,
				err,
			)
		}
		lanes = append(lanes, metadata...)
	}
	ownerTokens, err := callabi.NewOwnerTokenABIContractV1(lanes)
	if err != nil {
		return linuxX64FunctionABIInputs{}, fmt.Errorf(
			"physical ABI: function %q owner-token contract: %w",
			name,
			err,
		)
	}
	paramLayouts := make([]callabi.LinuxX64ParamLayoutV2, len(sig.ParamTypes))
	paramValueSlots := 0
	inoutValueSlots := 0
	for index, typeName := range sig.ParamTypes {
		info, ok := types[typeName]
		if !ok || info == nil || info.SlotCount < 0 {
			return linuxX64FunctionABIInputs{}, fmt.Errorf(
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
	if paramValueSlots != sig.ParamSlots {
		return linuxX64FunctionABIInputs{}, fmt.Errorf(
			"physical ABI: function %q parameter slots %d do not match semantic slots %d",
			name,
			paramValueSlots,
			sig.ParamSlots,
		)
	}
	return linuxX64FunctionABIInputs{
		ownerTokens:     ownerTokens,
		paramLayouts:    paramLayouts,
		paramValueSlots: paramValueSlots,
		inoutValueSlots: inoutValueSlots,
	}, nil
}

func functionRequiresMemoryDomainV3(sig semantics.FuncSig) bool {
	for _, effect := range sig.Effects {
		if effect == "mem" {
			return true
		}
	}
	return false
}

func functionRequiresPrivacyContextV1(sig semantics.FuncSig) bool {
	for _, effect := range sig.Effects {
		if effect == "privacy" {
			return true
		}
	}
	return false
}

func functionHasAllocationMetadataV1(
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
) bool {
	pool := map[string]releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range descriptors {
		pool[descriptor.ID] = descriptor
	}
	seen := map[string]bool{}
	var allocation func(string) bool
	allocation = func(id string) bool {
		if seen[id] {
			return false
		}
		seen[id] = true
		descriptor := pool[id]
		if descriptor.Action.Kind == releasecontract.ReleaseActionAllocation {
			return true
		}
		for _, child := range descriptor.Children {
			if allocation(child.DescriptorID) {
				return true
			}
		}
		return false
	}
	for index, ref := range sig.ParamReleaseDescriptors {
		if ref == nil {
			continue
		}
		ownership := ""
		if index < len(sig.ParamOwnership) {
			ownership = sig.ParamOwnership[index]
		}
		composite := pool[ref.DescriptorID].Action.Kind == releasecontract.ReleaseActionChildren
		collection := false
		if index < len(sig.ParamTypes) {
			info := types[sig.ParamTypes[index]]
			collection = info != nil && info.Kind == semantics.TypeSlice &&
				info.CollectionElement != nil &&
				len(info.CollectionElement.OwnedLeaves) != 0
		}
		if (composite || collection || ownership == "" || ownership == "owned" ||
			ownership == "consume") &&
			allocation(ref.DescriptorID) {
			return true
		}
	}
	for _, ref := range []*releasecontract.ReleaseDescriptorRefV1{
		sig.ReturnReleaseDescriptor, sig.ThrowReleaseDescriptor,
	} {
		if ref != nil && pool[ref.DescriptorID].Action.Kind ==
			releasecontract.ReleaseActionChildren && allocation(ref.DescriptorID) {
			return true
		}
	}
	return false
}

func functionHasPhysicalReleaseMetadata(sig semantics.FuncSig) bool {
	for _, descriptor := range sig.ParamReleaseDescriptors {
		if descriptor != nil {
			return true
		}
	}
	return sig.ReturnReleaseDescriptor != nil && sig.ReturnOwnership != "borrow" ||
		sig.ThrowReleaseDescriptor != nil
}

type physicalReleaseShape struct {
	allocationPaths []string
	dropFlagCount   int
}

func physicalReleaseMetadataLanes(
	ref *releasecontract.ReleaseDescriptorRefV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	exactOwnedSlice bool,
	site callabi.OwnerTokenLaneSiteV1,
	paramIndex int,
) ([]callabi.OwnerTokenLaneV1, error) {
	if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
		ref.DescriptorID == "" {
		return nil, fmt.Errorf("release root is not concrete")
	}
	shape, err := physicalReleaseDescriptorShape(ref.DescriptorID, descriptors)
	if err != nil {
		if !exactOwnedSlice || len(descriptors) != 0 {
			return nil, err
		}
		shape.allocationPaths = []string{""}
	}
	lanes := make(
		[]callabi.OwnerTokenLaneV1,
		0,
		len(shape.allocationPaths)+(shape.dropFlagCount+63)/64,
	)
	for _, path := range shape.allocationPaths {
		lanes = append(lanes, callabi.OwnerTokenLaneV1{
			Site:       site,
			ParamIndex: paramIndex,
			LeafPath:   path,
			Kind:       callabi.OwnerTokenLaneAuthorityV1,
		})
	}
	for word := 0; word < (shape.dropFlagCount+63)/64; word++ {
		lanes = append(lanes, callabi.OwnerTokenLaneV1{
			Site:       site,
			ParamIndex: paramIndex,
			Kind:       callabi.OwnerTokenLaneDropStateV1,
			StateWord:  uint32(word),
		})
	}
	return lanes, nil
}

func physicalReleaseDescriptorShape(
	rootID string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (physicalReleaseShape, error) {
	shape := physicalReleaseShape{}
	flags := map[string]struct{}{}
	active := map[string]bool{}
	var appendFlags func(string, []releasecontract.ReleaseGuardV1)
	appendFlags = func(path string, guards []releasecontract.ReleaseGuardV1) {
		for _, guard := range guards {
			if guard.Kind != releasecontract.ReleaseGuardDropFlagSet {
				continue
			}
			flags[path+"\x00"+guard.FlagID] = struct{}{}
		}
	}
	var walk func(string, string) error
	walk = func(id string, base string) error {
		descriptor, ok := descriptors[id]
		if !ok {
			return fmt.Errorf("unknown release descriptor %q", id)
		}
		if active[id] {
			return fmt.Errorf("cyclic release descriptor %q", id)
		}
		active[id] = true
		defer delete(active, id)
		appendFlags(base, descriptor.Guards)
		if descriptor.Action.Kind == releasecontract.ReleaseActionAllocation {
			shape.allocationPaths = append(shape.allocationPaths, base)
			return nil
		}
		for _, child := range descriptor.Children {
			if child.TypeParamIndex != nil {
				return fmt.Errorf(
					"unresolved release type parameter at %q",
					child.Path,
				)
			}
			childBase := releasecontract.AppendReleasePathSegmentV1(base, child.Path)
			if child.Repeat == nil {
				appendFlags(childBase, child.Guards)
				if err := walk(child.DescriptorID, childBase); err != nil {
					return err
				}
				continue
			}
			for index := int(child.Repeat.Count) - 1; index >= 0; index-- {
				path := releasecontract.AppendReleasePathIndexV1(
					childBase,
					uint32(index),
				)
				appendFlags(path, child.Guards)
				if err := walk(child.DescriptorID, path); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(rootID, ""); err != nil {
		return physicalReleaseShape{}, err
	}
	sort.Strings(shape.allocationPaths)
	shape.dropFlagCount = len(flags)
	return shape, nil
}

func isExactOwnedSlice(typeName string) bool {
	switch typeName {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	default:
		return false
	}
}

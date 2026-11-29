package execkernel

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func BuildLinuxX64ObjectsV1(programRegistry []byte) ([]*tobj.Object, error) {
	registry, err := NormalizeProgramDispatchRegistryV1(programRegistry)
	if err != nil {
		return nil, err
	}
	registryProfile, err := ParseProgramDispatchRegistryV1(registry)
	if err != nil {
		return nil, err
	}
	core, err := buildLinuxX64CoreObjectV1(registry, registryProfile)
	if err != nil {
		return nil, err
	}
	nativeIO, err := buildLinuxX64NativeIOObjectV1(registry)
	if err != nil {
		return nil, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle1V1,
	)
	if err != nil {
		return nil, fmt.Errorf("EXECOBJ1001 requirement profile: %w", err)
	}
	coreProfile := tobj.CloneObjectRequirementProfileV1(profile)
	nativeProfile := tobj.CloneObjectRequirementProfileV1(profile)
	core.RequirementProfile = &coreProfile
	nativeIO.RequirementProfile = &nativeProfile
	objects := []*tobj.Object{core, nativeIO}
	if registryProfile.HasSurfaceV1() {
		surface, err := buildLinuxX64SurfaceObjectV1(registry)
		if err != nil {
			return nil, err
		}
		objects = append(objects, surface)
	}
	if err := ValidateLinuxX64ObjectsV1(objects); err != nil {
		return nil, err
	}
	return objects, nil
}

func ValidateLinuxX64ObjectsV1(objects []*tobj.Object) error {
	if (len(objects) != 2 && len(objects) != 3) || objects[0] == nil || objects[1] == nil {
		return fmt.Errorf("EXECOBJ1002 exact core and native-I/O objects are required")
	}
	if err := validateProviderObjectV1(
		objects[0], ExecutionKernelCoreModuleV1, CoreProviderContractsV1(),
		ExecutionKernelNoteSymbolV1,
	); err != nil {
		return err
	}
	if err := validateProviderObjectV1(
		objects[1], ExecutionKernelNativeIOModuleV1, NativeIOProviderContractsV1(),
		ExecutionKernelNativeIONoteSymbolV1,
	); err != nil {
		return err
	}
	if !bytes.Equal(
		objects[0].RData[:ExecutionKernelNoteBytesV1],
		objects[1].RData[:ExecutionKernelNoteBytesV1],
	) {
		return fmt.Errorf("EXECOBJ1003 provider note disagreement")
	}
	hasSurfaceRegistry := false
	for _, symbol := range objects[0].Symbols {
		if symbol.Name == ExecutionKernelSurfaceRegistrySymbolV1 {
			hasSurfaceRegistry = true
			break
		}
	}
	if hasSurfaceRegistry != (len(objects) == 3) {
		return fmt.Errorf("EXECOBJ1030 Surface registry and companion object set disagree")
	}
	if len(objects) == 3 {
		if objects[2] == nil {
			return fmt.Errorf("EXECOBJ1031 persistent Surface companion is missing")
		}
		if err := validateLinuxX64SurfaceObjectV1(objects[2], objects[0].RData[:ExecutionKernelNoteBytesV1]); err != nil {
			return err
		}
	}
	if err := validateRuntimeGlobalBindingV1(objects[0], objects[1]); err != nil {
		return err
	}
	for _, object := range objects {
		if err := tobj.ValidateObject(object); err != nil {
			return fmt.Errorf("EXECOBJ1004 invalid TOBJ v9 provider: %w", err)
		}
	}
	return nil
}

func validateRuntimeGlobalBindingV1(core, nativeIO *tobj.Object) error {
	if len(core.Data) != executionKernelMutableBytesV1 || len(nativeIO.Data) != 0 {
		return fmt.Errorf("EXECOBJ1021 execution-kernel mutable layout mismatch")
	}
	if err := validateRuntimeGlobalInitialImageV1(core.Data); err != nil {
		return err
	}
	foundGlobal := false
	for _, symbol := range core.Symbols {
		if symbol.Name != executionKernelRuntimeGlobalSymbolV1 {
			continue
		}
		if foundGlobal || symbol.Section != tobj.SymbolSectionDataV1 || symbol.Offset != 0 ||
			symbol.HasSignature || symbol.HasContractDigest || symbol.HasCallABIDigest {
			return fmt.Errorf("EXECOBJ1022 invalid RuntimeGlobal data symbol")
		}
		foundGlobal = true
	}
	if !foundGlobal {
		return fmt.Errorf("EXECOBJ1022 missing RuntimeGlobal data symbol")
	}
	for _, symbol := range nativeIO.Symbols {
		if symbol.Name == executionKernelRuntimeGlobalSymbolV1 {
			return fmt.Errorf("EXECOBJ1023 native-I/O companion duplicated RuntimeGlobal")
		}
	}
	coreBindingCount := 3
	for _, symbol := range core.Symbols {
		if symbol.Name == ExecutionKernelSurfaceRegistrySymbolV1 {
			coreBindingCount = 4
			break
		}
	}
	bindings := []struct {
		object *tobj.Object
		want   int
	}{
		{object: core, want: coreBindingCount},
		{object: nativeIO, want: 6},
	}
	for _, binding := range bindings {
		count := 0
		for _, relocation := range binding.object.Relocs {
			if relocation.Name != executionKernelRuntimeGlobalSymbolV1 {
				continue
			}
			if relocation.Kind != tobj.RelocDataDisp32 || relocation.Addend != 0 {
				return fmt.Errorf("EXECOBJ1024 invalid RuntimeGlobal relocation")
			}
			count++
		}
		if count != binding.want {
			return fmt.Errorf(
				"EXECOBJ1025 RuntimeGlobal relocation count = %d, want %d",
				count,
				binding.want,
			)
		}
	}
	return nil
}

func validateRuntimeGlobalInitialImageV1(data []byte) error {
	if len(data) != executionKernelMutableBytesV1 ||
		!allZeroV1(data[:executionKernelRuntimeHeaderBytesV1]) {
		return fmt.Errorf("EXECOBJ1026 RuntimeGlobal header initial image mismatch")
	}
	freeDescriptor, _ := runtimeabi.PackNativeDescriptorControlV1(
		uint8(runtimeabi.ReactorDescriptorFreeV1),
		1,
	)
	freeCompletion, _ := runtimeabi.PackNativeCompletionControlV1(
		runtimeabi.NativeCompletionFreeV1,
		1,
	)
	cancelWord, _ := runtimeabi.PackCancelWordV1(1, 0)
	for slot := uint32(0); slot < runtimeabi.ReactorCapacityV1; slot++ {
		descriptorAt := executionKernelReactorArenaOffsetV1 + slot*runtimeabi.KernelReactorDescriptorBytesV1
		completionAt := executionKernelReactorCompletionOffsetV1 + slot*runtimeabi.KernelReactorCompletionBytesV1
		descriptor := data[descriptorAt : descriptorAt+runtimeabi.KernelReactorDescriptorBytesV1]
		completion := data[completionAt : completionAt+runtimeabi.KernelReactorCompletionBytesV1]
		if binary.LittleEndian.Uint64(descriptor[:8]) != freeDescriptor ||
			!allZeroV1(descriptor[8:184]) ||
			binary.LittleEndian.Uint64(descriptor[184:192]) != cancelWord ||
			!allZeroV1(descriptor[192:]) ||
			binary.LittleEndian.Uint64(completion[:8]) != freeCompletion ||
			!allZeroV1(completion[8:]) {
			return fmt.Errorf("EXECOBJ1027 reactor arena initial image mismatch at slot %d", slot)
		}
	}
	for slot := uint32(0); slot < runtimeabi.BlockingQueueCapacityV1; slot++ {
		descriptorAt := executionKernelBlockingArenaOffsetV1 + slot*runtimeabi.KernelBlockingDescriptorBytesV1
		completionAt := executionKernelBlockingCompletionOffsetV1 + slot*runtimeabi.KernelBlockingCompletionBytesV1
		descriptor := data[descriptorAt : descriptorAt+runtimeabi.KernelBlockingDescriptorBytesV1]
		completion := data[completionAt : completionAt+runtimeabi.KernelBlockingCompletionBytesV1]
		if binary.LittleEndian.Uint64(descriptor[:8]) != freeDescriptor ||
			!allZeroV1(descriptor[8:216]) ||
			binary.LittleEndian.Uint64(descriptor[216:224]) != cancelWord ||
			!allZeroV1(descriptor[224:]) ||
			binary.LittleEndian.Uint64(completion[:8]) != freeCompletion ||
			!allZeroV1(completion[8:]) {
			return fmt.Errorf("EXECOBJ1028 blocking arena initial image mismatch at slot %d", slot)
		}
	}
	if !allZeroV1(
		data[executionKernelWorkerBindingArenaOffsetV1:executionKernelWorkerLocalArenaOffsetV1],
	) ||
		!allZeroV1(data[executionKernelWorkerLocalArenaOffsetV1:]) {
		return fmt.Errorf("EXECOBJ1029 worker identity arenas initial image mismatch")
	}
	return nil
}

// zeroBlockV1 is what allZeroV1 compares against, one block at a time.
var zeroBlockV1 [4096]byte

// allZeroV1 reports whether every byte of value is zero. The initial image of
// the runtime global is megabytes of zeros and is checked on every build, so
// the check compares whole blocks instead of single bytes.
func allZeroV1(value []byte) bool {
	for len(value) > len(zeroBlockV1) {
		if !bytes.Equal(value[:len(zeroBlockV1)], zeroBlockV1[:]) {
			return false
		}
		value = value[len(zeroBlockV1):]
	}
	return bytes.Equal(value, zeroBlockV1[:len(value)])
}

func validateProviderObjectV1(
	object *tobj.Object,
	module string,
	contracts []ProviderSymbolContractV1,
	noteSymbol string,
) error {
	if object.Target != "linux-x64" || object.Module != module || len(object.Code) == 0 ||
		len(object.RData) < ExecutionKernelNoteBytesV1 {
		return fmt.Errorf("EXECOBJ1005 provider target, module, code or note mismatch")
	}
	if object.RequirementProfile == nil ||
		!object.RequirementProfile.HasRequirement(tobj.ObjectRequirementRuntimeHandle1V1) ||
		!object.RequirementProfile.HasRow(tobj.ObjectContractRuntimeOwnerLayoutV1) ||
		!object.RequirementProfile.HasRow(tobj.ObjectContractMemrtKernelExtensionProviderV1) ||
		!object.RequirementProfile.HasRow(tobj.ObjectContractMemrtTypedOwnerBindPhysicalV1) ||
		!object.RequirementProfile.HasRow(tobj.ObjectContractRegistrySchemaV1) ||
		!object.RequirementProfile.HasRow(tobj.ObjectContractKernelCombinedV1) {
		return fmt.Errorf("EXECOBJ1006 incomplete RuntimeHandle1 requirement closure")
	}
	expectedProfile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle1V1,
	)
	if err != nil {
		return fmt.Errorf("EXECOBJ1007 cannot derive exact requirement profile: %w", err)
	}
	wantRequirementBytes, err := tobj.ObjectContractTableBytesV1(expectedProfile)
	if err != nil {
		return fmt.Errorf("EXECOBJ1007 cannot encode exact requirement profile: %w", err)
	}
	gotRequirementBytes, err := tobj.ObjectContractTableBytesV1(*object.RequirementProfile)
	if err != nil || object.RequirementProfile.Requirements != expectedProfile.Requirements ||
		!bytes.Equal(gotRequirementBytes, wantRequirementBytes) {
		return fmt.Errorf("EXECOBJ1007 missing or extra RuntimeHandle1 requirement")
	}
	providerSymbols := providerSymbolNamesV1(object)
	if len(providerSymbols) != len(contracts) {
		return fmt.Errorf("EXECOBJ1008 partial execution-kernel provider")
	}
	byName := make(map[string]tobj.Symbol, len(object.Symbols))
	for _, symbol := range object.Symbols {
		if _, duplicate := byName[symbol.Name]; duplicate {
			return fmt.Errorf("EXECOBJ1009 duplicate symbol %q", symbol.Name)
		}
		byName[symbol.Name] = symbol
	}
	for index, contract := range contracts {
		if providerSymbols[index] != contract.Name {
			return fmt.Errorf("EXECOBJ1010 reordered or mixed provider")
		}
		symbol := byName[contract.Name]
		if symbol.Section != tobj.SymbolSectionCodeV1 ||
			!symbol.HasSignature || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots ||
			!symbol.HasContractDigest || symbol.ContractDigest != contract.Digest ||
			!symbol.HasCallABIDigest || symbol.CallABIDigest != contract.CallABI ||
			int(symbol.Offset) >= len(object.Code) {
			return fmt.Errorf("EXECOBJ1011 provider contract mismatch for %q", contract.Name)
		}
	}
	note, ok := byName[noteSymbol]
	if !ok || note.Section != tobj.SymbolSectionRDataV1 || note.Offset != 0 {
		return fmt.Errorf("EXECOBJ1012 missing execution-kernel note")
	}
	if err := validateExecutionKernelNoteV1(object.RData[:ExecutionKernelNoteBytesV1]); err != nil {
		return err
	}
	wantRelocations := map[string]bool{}
	for _, kind := range []tobj.ObjectContractKindV1{
		tobj.ObjectContractRuntimeOwnerLayoutV1,
		tobj.ObjectContractMemrtKernelExtensionProviderV1,
		tobj.ObjectContractMemrtTypedOwnerBindPhysicalV1,
		tobj.ObjectContractRegistrySchemaV1,
		tobj.ObjectContractKernelCombinedV1,
	} {
		wantRelocations[tobj.ObjectContractKindSymbolV1(kind)] = false
	}
	for _, relocation := range object.Relocs {
		if _, reservedKind := tobj.ParseObjectContractKindSymbolV1(relocation.Name); reservedKind {
			_, required := wantRelocations[relocation.Name]
			if !required {
				return fmt.Errorf("EXECOBJ1013 extra reserved-kind relocation %q", relocation.Name)
			}
			if relocation.Kind != tobj.RelocRDataDisp32 || relocation.Addend != 0 ||
				wantRelocations[relocation.Name] {
				return fmt.Errorf("EXECOBJ1013 invalid reserved-kind relocation")
			}
			wantRelocations[relocation.Name] = true
		}
	}
	for name, found := range wantRelocations {
		if !found {
			return fmt.Errorf("EXECOBJ1014 missing reserved-kind relocation %q", name)
		}
	}
	return nil
}

func validateExecutionKernelNoteV1(note []byte) error {
	if len(note) != ExecutionKernelNoteBytesV1 ||
		read32V1(note[0:4]) != runtimeabi.ExecutionKernelABIVersionV1 ||
		read32V1(note[4:8]) != ExecutionKernelNoteBytesV1 ||
		read32V1(note[8:12]) != ExecutionKernelTargetLinuxX64V1 ||
		read32V1(note[12:16]) != ExecutionKernelEndianMarkerV1 {
		return fmt.Errorf("EXECOBJ1015 execution-kernel note header mismatch")
	}
	for offset, digest := range map[int][32]byte{
		16:  mustDigestV1(runtimeabi.ExecutionKernelProviderSHA256V1),
		48:  mustDigestV1(runtimeabi.ExecutionKernelLayoutSHA256V1),
		80:  mustDigestV1(runtimeabi.ExecutionKernelDispatchConsumerSHA256V1),
		112: mustDigestV1(runtimeabi.ExecutionKernelPhysicalABISHA256V1),
		144: mustDigestV1(runtimeabi.ExecutionKernelCombinedSHA256V1),
	} {
		if !bytes.Equal(note[offset:offset+32], digest[:]) {
			return fmt.Errorf("EXECOBJ1016 execution-kernel note digest mismatch at %d", offset)
		}
	}
	grammarDigest := mustDigestV1(
		"cec57cc71f8110cc60edb2f96cc19b948ea53be01706beac80c2c2b8411dfa89",
	)
	if bytes.Equal(note[176:208], make([]byte, 32)) ||
		bytes.Equal(note[176:208], grammarDigest[:]) {
		return fmt.Errorf("EXECOBJ1017 note contains nonconcrete registry digest")
	}
	return nil
}

func SelectProviderV1(
	target string,
	objects []*tobj.Object,
	programRegistry []byte,
) ([]*tobj.Object, error) {
	required := false
	providerObjects := make(map[*tobj.Object]struct{})
	for _, object := range objects {
		if object == nil {
			continue
		}
		if object.RequirementProfile != nil &&
			object.RequirementProfile.HasRequirement(tobj.ObjectRequirementRuntimeHandle1V1) {
			required = true
		}
		for _, relocation := range object.Relocs {
			if isExecutionKernelProviderNameV1(relocation.Name) {
				required = true
			}
		}
		for _, symbol := range object.Symbols {
			if isExecutionKernelProviderNameV1(symbol.Name) {
				providerObjects[object] = struct{}{}
			}
		}
	}
	if !required && len(providerObjects) == 0 {
		return append([]*tobj.Object(nil), objects...), nil
	}
	if target != "linux-x64" {
		return nil, fmt.Errorf("EXECOBJ1018 execution kernel requires linux-x64, got %q", target)
	}
	if len(providerObjects) != 0 {
		if len(providerObjects) != 2 {
			return nil, fmt.Errorf("EXECOBJ1019 partial or split provider set")
		}
		providers := make([]*tobj.Object, 0, 2)
		for _, object := range objects {
			if _, ok := providerObjects[object]; ok {
				providers = append(providers, object)
			}
		}
		kernelObjects := append([]*tobj.Object(nil), providers...)
		for _, object := range objects {
			if object != nil && object.Module == ExecutionKernelSurfaceModuleV1 {
				kernelObjects = append(kernelObjects, object)
			}
		}
		if err := ValidateLinuxX64ObjectsV1(kernelObjects); err != nil {
			return nil, err
		}
		registryDigest, err := ProgramDispatchRegistryDigestV1(programRegistry)
		if err != nil {
			return nil, err
		}
		for _, provider := range kernelObjects {
			if len(provider.RData) < ExecutionKernelNoteBytesV1 ||
				!bytes.Equal(provider.RData[176:208], registryDigest[:]) {
				return nil, fmt.Errorf("EXECOBJ1020 stale or substituted concrete program registry")
			}
		}
		return append([]*tobj.Object(nil), objects...), nil
	}
	providers, err := BuildLinuxX64ObjectsV1(programRegistry)
	if err != nil {
		return nil, err
	}
	selected := append([]*tobj.Object(nil), objects...)
	return append(selected, providers...), nil
}

func providerSymbolNamesV1(object *tobj.Object) []string {
	if object == nil {
		return nil
	}
	out := make([]string, 0, len(object.Symbols))
	for _, symbol := range object.Symbols {
		if isExecutionKernelProviderNameV1(symbol.Name) {
			out = append(out, symbol.Name)
		}
	}
	return out
}

func isExecutionKernelProviderNameV1(name string) bool {
	if name == ExecutionKernelDispatchConsumerSymbolV1 {
		return false
	}
	if strings.HasPrefix(name, "__tetra_exec_native_io_v1_") {
		for _, known := range runtimeabi.ExecutionKernelNativeIOSymbolsV1() {
			if name == known {
				return true
			}
		}
		return true
	}
	if strings.HasPrefix(name, "__tetra_exec_v1_") {
		for _, known := range runtimeabi.ExecutionKernelProviderSymbolsV1() {
			if name == known {
				return true
			}
		}
		return true
	}
	return false
}

func cloneObjectsV1(objects []*tobj.Object) []*tobj.Object {
	out := make([]*tobj.Object, len(objects))
	for index, object := range objects {
		if object == nil {
			continue
		}
		clone := *object
		clone.Code = append([]byte(nil), object.Code...)
		clone.RData = append([]byte(nil), object.RData...)
		clone.Data = append([]byte(nil), object.Data...)
		clone.Symbols = append([]tobj.Symbol(nil), object.Symbols...)
		clone.Relocs = append([]tobj.Reloc(nil), object.Relocs...)
		if object.RequirementProfile != nil {
			profile := tobj.CloneObjectRequirementProfileV1(*object.RequirementProfile)
			clone.RequirementProfile = &profile
		}
		out[index] = &clone
	}
	return out
}

func read32V1(raw []byte) uint32 {
	return uint32(raw[0]) | uint32(raw[1])<<8 | uint32(raw[2])<<16 | uint32(raw[3])<<24
}

package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/surfacebundle"
)

func TestExecutionKernelObjectHasExactProvidersNotesAndRelocations(t *testing.T) {
	objects, err := BuildLinuxX64ObjectsV1(nil)
	if err != nil {
		t.Fatalf("BuildLinuxX64ObjectsV1: %v", err)
	}
	if len(objects) != 2 {
		t.Fatalf("object count = %d", len(objects))
	}
	if err := ValidateLinuxX64ObjectsV1(objects); err != nil {
		t.Fatalf("ValidateLinuxX64ObjectsV1: %v", err)
	}
	if got := providerSymbolNamesV1(objects[0]); len(got) != 10 ||
		strings.Join(got, ",") != strings.Join(runtimeabi.ExecutionKernelProviderSymbolsV1(), ",") {
		t.Fatalf("core provider symbols = %v", got)
	}
	if got := providerSymbolNamesV1(objects[1]); len(got) != 6 ||
		strings.Join(got, ",") != strings.Join(runtimeabi.ExecutionKernelNativeIOSymbolsV1(), ",") {
		t.Fatalf("native I/O provider symbols = %v", got)
	}
	for _, object := range objects {
		if object.RequirementProfile == nil ||
			!object.RequirementProfile.HasRequirement(tobj.ObjectRequirementRuntimeHandle1V1) ||
			!object.RequirementProfile.HasRow(tobj.ObjectContractKernelCombinedV1) ||
			!object.RequirementProfile.HasRow(tobj.ObjectContractRegistrySchemaV1) {
			t.Fatalf("object requirement profile = %#v", object.RequirementProfile)
		}
	}
}

func TestExecutionKernelObjectEmitsRawLinuxReactorSyscallsWithoutLibc(t *testing.T) {
	objects, err := BuildLinuxX64ObjectsV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	nativeIO := objects[1]
	byName := make(map[string]tobj.Symbol, len(nativeIO.Symbols))
	for _, symbol := range nativeIO.Symbols {
		byName[symbol.Name] = symbol
	}
	for _, rawSyscall := range rawKernelSyscallsV1 {
		symbol, ok := byName[rawSyscall.Name]
		if !ok || symbol.Section != tobj.SymbolSectionCodeV1 ||
			!symbol.HasSignature || symbol.ParamSlots != rawSyscall.ParamSlots ||
			symbol.ReturnSlots != 1 {
			t.Fatalf("raw syscall symbol %q = %#v", rawSyscall.Name, symbol)
		}
		offset := int(symbol.Offset)
		if rawSyscall.ParamSlots >= 4 {
			if offset+11 > len(nativeIO.Code) ||
				string(nativeIO.Code[offset:offset+3]) != string([]byte{0x49, 0x89, 0xca}) {
				t.Fatalf("%s does not move SysV arg4 into r10", rawSyscall.Name)
			}
			offset += 3
		}
		if offset+8 > len(nativeIO.Code) || nativeIO.Code[offset] != 0xb8 ||
			binary.LittleEndian.Uint32(nativeIO.Code[offset+1:offset+5]) != rawSyscall.Number ||
			string(nativeIO.Code[offset+5:offset+8]) != string([]byte{0x0f, 0x05, 0xc3}) {
			t.Fatalf("raw syscall body %q is not mov-eax/syscall/ret", rawSyscall.Name)
		}
	}
}

func TestExecutionKernelObjectRejectsPartialProviderAndContractDrift(t *testing.T) {
	objects, err := BuildLinuxX64ObjectsV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	partial := cloneObjectsV1(objects)
	partial[0].Symbols = partial[0].Symbols[1:]
	if err := ValidateLinuxX64ObjectsV1(partial); err == nil {
		t.Fatal("partial provider accepted")
	}
	mutated := cloneObjectsV1(objects)
	for index := range mutated[0].Symbols {
		if mutated[0].Symbols[index].Name == runtimeabi.ExecutionKernelProviderSymbolsV1()[0] {
			mutated[0].Symbols[index].ContractDigest[0] ^= 1
			break
		}
	}
	if err := ValidateLinuxX64ObjectsV1(mutated); err == nil {
		t.Fatal("provider contract drift accepted")
	}
}

func TestExecutionKernelObjectRejectsRuntimeGlobalBindingDrift(t *testing.T) {
	objects, err := BuildLinuxX64ObjectsV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	missingSymbol := cloneObjectsV1(objects)
	for index, symbol := range missingSymbol[0].Symbols {
		if symbol.Name == executionKernelRuntimeGlobalSymbolV1 {
			missingSymbol[0].Symbols = append(
				missingSymbol[0].Symbols[:index],
				missingSymbol[0].Symbols[index+1:]...,
			)
			break
		}
	}
	if err := ValidateLinuxX64ObjectsV1(missingSymbol); err == nil {
		t.Fatal("missing RuntimeGlobal data symbol accepted")
	}

	missingRelocation := cloneObjectsV1(objects)
	for index, relocation := range missingRelocation[1].Relocs {
		if relocation.Name == executionKernelRuntimeGlobalSymbolV1 {
			missingRelocation[1].Relocs = append(
				missingRelocation[1].Relocs[:index],
				missingRelocation[1].Relocs[index+1:]...,
			)
			break
		}
	}
	if err := ValidateLinuxX64ObjectsV1(missingRelocation); err == nil {
		t.Fatal("missing RuntimeGlobal relocation accepted")
	}

	mutableLayoutDrift := cloneObjectsV1(objects)
	mutableLayoutDrift[0].Data = append(mutableLayoutDrift[0].Data, 0)
	if err := ValidateLinuxX64ObjectsV1(mutableLayoutDrift); err == nil {
		t.Fatal("RuntimeGlobal mutable layout drift accepted")
	}

	duplicateOwner := cloneObjectsV1(objects)
	duplicateOwner[1].Symbols = append(duplicateOwner[1].Symbols, tobj.Symbol{
		Name:    executionKernelRuntimeGlobalSymbolV1,
		Section: tobj.SymbolSectionDataV1,
	})
	if err := ValidateLinuxX64ObjectsV1(duplicateOwner); err == nil {
		t.Fatal("duplicate RuntimeGlobal owner accepted")
	}

	controlDrift := cloneObjectsV1(objects)
	controlDrift[0].Data[executionKernelReactorArenaOffsetV1] ^= 1
	if err := ValidateLinuxX64ObjectsV1(controlDrift); err == nil {
		t.Fatal("reactor packed-control initial image drift accepted")
	}
	cancelDrift := cloneObjectsV1(objects)
	cancelDrift[0].Data[executionKernelBlockingArenaOffsetV1+216] ^= 1
	if err := ValidateLinuxX64ObjectsV1(cancelDrift); err == nil {
		t.Fatal("blocking cancel-word initial image drift accepted")
	}
	completionDrift := cloneObjectsV1(objects)
	completionDrift[0].Data[executionKernelReactorCompletionOffsetV1+8] = 1
	if err := ValidateLinuxX64ObjectsV1(completionDrift); err == nil {
		t.Fatal("reactor completion initial image drift accepted")
	}
}

func TestExecutionKernelObjectBindsConcreteRegistryNotGrammarDigest(t *testing.T) {
	registry := []byte("tetra.exec.program-dispatch-registry.v1\n" +
		"entry_count|1\n" +
		"entry|00000001|1|1111111111111111111111111111111111111111111111111111111111111111|lanes=1\n")
	objects, err := BuildLinuxX64ObjectsV1(registry)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(registry)
	for _, object := range objects {
		if len(object.RData) < ExecutionKernelNoteBytesV1 ||
			string(object.RData[176:208]) != string(want[:]) {
			t.Fatal("provider note does not bind the concrete program registry")
		}
	}
	if _, err := SelectProviderV1("linux-x64", objects, registry); err != nil {
		t.Fatalf("same concrete registry rejected: %v", err)
	}
	if _, err := SelectProviderV1("linux-x64", objects, nil); err == nil {
		t.Fatal("stale provider object table accepted for another concrete registry")
	}
}

func TestSurfacePersistentDispatchRegistrySelectsNativeSurfaceProvider(t *testing.T) {
	registry := []byte("tetra.exec.program-dispatch-registry.v1\n" +
		"entry_count|3\n" +
		"entry|00000001|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n" +
		"entry|00000002|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n" +
		"entry|00000003|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n")
	const wantRegistrySHA256 = "e8117d2143d1ce4f18ea1d796c1dd4997cb5e8820b0e0222c5534350a03cfc53"
	if got := fmt.Sprintf("%x", sha256.Sum256(registry)); got != wantRegistrySHA256 {
		t.Fatalf("Surface registry SHA-256 = %s, want %s", got, wantRegistrySHA256)
	}
	objects, err := BuildLinuxX64ObjectsV1(registry)
	if err != nil {
		t.Fatalf("BuildLinuxX64ObjectsV1: %v", err)
	}
	core := objects[0]
	capabilities := core.RData[executionKernelCapabilitiesOffsetV1 : executionKernelCapabilitiesOffsetV1+runtimeabi.ExecCapabilitiesBytesV1]
	flags := runtimeabi.ExecCapabilityFlagV1(binary.LittleEndian.Uint64(capabilities[104:112]))
	if flags&runtimeabi.ExecCapabilitySurfaceV1 == 0 {
		t.Fatalf("Surface registry capabilities = %#x, missing Surface", flags)
	}
	if binary.LittleEndian.Uint32(capabilities[84:88]) != runtimeabi.MaximumSurfaceLanesV1 {
		t.Fatalf("Surface registry max lanes = %d", binary.LittleEndian.Uint32(capabilities[84:88]))
	}
	wantCalls := map[string]bool{
		"__tetra_exec_surface_v1_init":          false,
		"__tetra_exec_surface_v1_domain_open":   false,
		"__tetra_exec_surface_v1_prepare_batch": false,
		"__tetra_exec_surface_v1_submit":        false,
		"__tetra_exec_surface_v1_join":          false,
		"__tetra_exec_surface_v1_cancel":        false,
		"__tetra_exec_surface_v1_domain_close":  false,
		"__tetra_exec_surface_v1_shutdown":      false,
	}
	for _, relocation := range core.Relocs {
		if _, ok := wantCalls[relocation.Name]; ok {
			if relocation.Kind != tobj.RelocCallRel32 {
				t.Fatalf(
					"Surface provider relocation %q kind = %d",
					relocation.Name,
					relocation.Kind,
				)
			}
			requireSysVAlignedNamedCallV1(t, core, relocation)
			wantCalls[relocation.Name] = true
		}
	}
	for name, found := range wantCalls {
		if !found {
			t.Fatalf("Surface registry did not route %q", name)
		}
	}
	foundRegistry := false
	for _, symbol := range core.Symbols {
		if symbol.Name == "__tetra_exec_surface_registry_v1" &&
			symbol.Section == tobj.SymbolSectionRDataV1 {
			foundRegistry = true
		}
	}
	if !foundRegistry || !bytes.Contains(core.RData, registry) {
		t.Fatal("Surface registry bytes are not linked as immutable Kernel input")
	}
	if len(objects) != 3 {
		t.Fatalf(
			"Surface provider object count = %d, want core, native I/O, and persistent Surface companion",
			len(objects),
		)
	}
	companion := objects[2]
	if companion.Module != "__tetra_exec_surface_v1" || companion.RequirementProfile == nil ||
		!companion.RequirementProfile.HasRequirement(tobj.ObjectRequirementRuntimeHandle2V1) ||
		!companion.RequirementProfile.HasRequirement(tobj.ObjectRequirementOwnerSurfaceRenderV1) ||
		!companion.RequirementProfile.HasRequirement(tobj.ObjectRequirementOwnerSurfaceTextV1) {
		t.Fatal("persistent Surface companion lacks its exact module or owner/runtime closure")
	}
	defined := make(map[string]bool, len(companion.Symbols))
	for _, symbol := range companion.Symbols {
		defined[symbol.Name] = true
	}
	for name := range wantCalls {
		if !defined[name] {
			t.Fatalf("persistent Surface companion does not define %q", name)
		}
	}
	for _, name := range []string{
		"__tetra_kernel_thread_entry_v1",
		"__tetra_exec_surface_first_child_v1",
	} {
		if !defined[name] && name != "__tetra_exec_surface_first_child_v1" {
			t.Fatalf("persistent Surface companion does not define %q", name)
		}
		if name == "__tetra_exec_surface_first_child_v1" {
			found := false
			for _, symbol := range core.Symbols {
				found = found || symbol.Name == name
			}
			if !found {
				t.Fatalf("execution-kernel core does not define %q", name)
			}
		}
	}
	if _, err := tobj.MarshalObject(companion); err != nil {
		t.Fatalf("marshal persistent Surface companion: %v", err)
	}
}

func TestSurfaceKernelInitRequiresSurfaceBeforeCompanionInit(t *testing.T) {
	objects, err := BuildLinuxX64ObjectsV1(canonicalSurfaceProgramRegistryForTestV1())
	if err != nil {
		t.Fatalf("BuildLinuxX64ObjectsV1: %v", err)
	}
	core := objects[0]
	start, end := executionKernelProviderBodyForTestV1(
		t,
		core,
		"__tetra_exec_v1_init",
	)
	body := core.Code[start:end]
	check := []byte{
		0xf7, 0x47, 0x0c, byte(runtimeabi.ExecDomainSurfaceV1), 0, 0, 0,
		0x0f, 0x84,
	}
	checkAt := bytes.Index(body, check)
	if checkAt < 0 || checkAt+len(check)+4 > len(body) {
		t.Fatal("Surface Kernel init lacks its required-domain flag check")
	}
	target := checkAt + len(check) + 4 + int(int32(binary.LittleEndian.Uint32(
		body[checkAt+len(check):checkAt+len(check)+4],
	)))
	want := []byte{0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3}
	if target < 0 || target+len(want) > len(body) ||
		!bytes.Equal(body[target:target+len(want)], want) {
		t.Fatal("missing Surface flag bypasses companion initialization")
	}
}

func TestSurfaceKernelShutdownRejectsBusyCoreBeforeCompanionMutation(t *testing.T) {
	objects, err := BuildLinuxX64ObjectsV1(canonicalSurfaceProgramRegistryForTestV1())
	if err != nil {
		t.Fatalf("BuildLinuxX64ObjectsV1: %v", err)
	}
	core := objects[0]
	start, end := executionKernelProviderBodyForTestV1(
		t,
		core,
		"__tetra_exec_v1_shutdown",
	)
	body := core.Code[start:end]
	busyCheck := []byte{0x83, 0x7a, byte(executionKernelDomainLiveOffsetV1), 0}
	busyAt := bytes.Index(body, busyCheck)
	callAt := -1
	for _, relocation := range core.Relocs {
		if relocation.Name == executionKernelSurfaceShutdownSymbolV1 &&
			int(relocation.At) > start && int(relocation.At) < end {
			callAt = int(relocation.At) - start - 1
			break
		}
	}
	if busyAt < 0 || callAt < 0 || busyAt >= callAt {
		t.Fatal("Surface companion shutdown can mutate before the core busy check")
	}
}

func executionKernelProviderBodyForTestV1(
	t *testing.T,
	object *tobj.Object,
	name string,
) (int, int) {
	t.Helper()
	start := -1
	end := len(object.Code)
	for _, symbol := range object.Symbols {
		if symbol.Section != tobj.SymbolSectionCodeV1 {
			continue
		}
		if symbol.Name == name {
			start = int(symbol.Offset)
		}
	}
	if start < 0 {
		t.Fatalf("missing Execution Kernel provider %q", name)
	}
	for _, symbol := range object.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 && int(symbol.Offset) > start &&
			int(symbol.Offset) < end {
			end = int(symbol.Offset)
		}
	}
	return start, end
}

func TestSurfacePersistentProgramDispatchRegistryLanePolicyIsClosed(t *testing.T) {
	const digest = "58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2"
	for lanes := uint32(1); lanes <= runtimeabi.MaximumSurfaceLanesV1; lanes++ {
		raw := []byte(fmt.Sprintf(
			("tetra.exec.program-dispatch-registry.v1\n" +
				"entry_count|1\n" +
				"entry|00000001|1|%s|lanes=%d\n"),
			digest,
			lanes,
		))
		profile, err := ParseProgramDispatchRegistryV1(raw)
		if err != nil {
			t.Fatalf("Surface lanes=%d rejected: %v", lanes, err)
		}
		if len(profile.Entries) != 1 || profile.Entries[0].MaximumLanes != lanes ||
			profile.MaximumSurfaceLanes != lanes || profile.SurfaceEntryCount != 1 {
			t.Fatalf("Surface lanes=%d profile = %#v", lanes, profile)
		}
	}
	for name, raw := range map[string][]byte{
		"range token": []byte("tetra.exec.program-dispatch-registry.v1\n" +
			"entry_count|1\n" +
			"entry|00000001|1|" + digest + "|lanes=1..4\n"),
		"Actor lanes two": []byte("tetra.exec.program-dispatch-registry.v1\n" +
			"entry_count|1\n" +
			"entry|00000001|2|" + digest + "|lanes=2\n"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseProgramDispatchRegistryV1(raw); err == nil {
				t.Fatal("noncanonical registry lane policy accepted")
			}
		})
	}
}

func TestSurfacePersistentCompanionStartsPhysicalWorkersBeforeReadyOnly(t *testing.T) {
	raw, err := surfacebundle.Read(
		"native/surface_companion_linux_x64.c", executionKernelSurfaceV1SourceSHA256,
	)
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	const spawnLoop = `surface_state.started_workers = 1;
    for (u32 slot = 1; slot < surface_state.cpu_cap; ++slot) {
        if (!spawn_worker(slot)) {
            fatal70();
        }
        ++surface_state.started_workers;
    }`
	spawnAt := strings.Index(source, spawnLoop)
	readyAt := strings.Index(source, "store32(&surface_state.state, 2);")
	if spawnAt < 0 || readyAt < 0 || spawnAt >= readyAt {
		t.Fatal("persistent physical workers are not all started before READY publication")
	}
	if strings.Count(source, "clone3_launch(") != 2 {
		t.Fatal(
			"Surface companion has a clone launch outside its definition and one bootstrap call",
		)
	}
	submitAt := strings.Index(source, "PUBLIC u32 __tetra_exec_surface_v1_submit")
	shutdownAt := strings.Index(source, "PUBLIC u32 __tetra_exec_surface_v1_shutdown")
	if submitAt < 0 || shutdownAt <= submitAt ||
		strings.Contains(source[submitAt:shutdownAt], "spawn_worker(") ||
		strings.Contains(source[submitAt:shutdownAt], "clone3_launch(") {
		t.Fatal("per-frame Surface submit path can create a physical worker")
	}
}

func TestExecutionKernelObjectRejectsExtraRequirementAndReservedRelocation(t *testing.T) {
	objects, err := BuildLinuxX64ObjectsV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	extraRequirement := cloneObjectsV1(objects)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle2V1,
	)
	if err != nil {
		t.Fatal(err)
	}
	extraRequirement[0].RequirementProfile = &profile
	if err := ValidateLinuxX64ObjectsV1(extraRequirement); err == nil {
		t.Fatal("extra owner/runtime requirement accepted")
	}
	extraRelocation := cloneObjectsV1(objects)
	extraRelocation[0].Relocs = append(extraRelocation[0].Relocs, tobj.Reloc{
		Kind: tobj.RelocRDataDisp32,
		At:   extraRelocation[0].Relocs[0].At,
		Name: tobj.ObjectContractKindSymbolV1(tobj.ObjectContractSurfaceExecutionV1),
	})
	if err := ValidateLinuxX64ObjectsV1(extraRelocation); err == nil {
		t.Fatal("extra reserved-kind relocation accepted")
	}
}

func TestExecutionKernelLinkedProviderExecutesValidatedP1Lifecycle(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native execution-kernel evidence requires linux-x64")
	}
	providers, err := BuildLinuxX64ObjectsV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	objects := append([]*tobj.Object{executionKernelNativeMainObjectForTest()}, providers...)
	image, err := linker.LinkLinuxX64(objects, "main")
	if err != nil {
		t.Fatalf("LinkLinuxX64: %v", err)
	}
	path := filepath.Join(t.TempDir(), "execution-kernel-native")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatalf("WriteELF64LinuxX64: %v", err)
	}
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("native execution-kernel lifecycle failed: %v; output=%q", err, output)
	}
}

const (
	kernelNativeCapabilitiesOffset = 0
	kernelNativeBadConfigOffset    = 160
	kernelNativeConfigOffset       = 224
	kernelNativeDomainConfigOffset = 288
	kernelNativeDomainHandleOffset = 368
	kernelNativeTimespecOffset     = 384
	kernelNativeDescriptorOffset   = 512
	kernelNativeValidReactorOffset = 768
	kernelNativeIOHandleOffset     = 1024
	kernelNativeResultOffset       = 1088
	kernelNativeInvalidBlockOffset = 1152
)

func executionKernelNativeMainObjectForTest() *tobj.Object {
	data := make([]byte, 1472)
	encodeExecConfigForNativeTest(data[kernelNativeConfigOffset : kernelNativeConfigOffset+64])
	encodeBlockingDomainConfigForNativeTest(
		data[kernelNativeDomainConfigOffset : kernelNativeDomainConfigOffset+80],
	)
	binary.LittleEndian.PutUint32(data[kernelNativeDescriptorOffset+8:], 1)
	binary.LittleEndian.PutUint64(data[kernelNativeDescriptorOffset+16:], 0x0000000100000001)
	encodeShadowReactorDescriptorForNativeTest(
		data[kernelNativeValidReactorOffset : kernelNativeValidReactorOffset+runtimeabi.KernelReactorDescriptorBytesV1],
	)
	encodeAuthoritylessBlockingDescriptorForNativeTest(
		data[kernelNativeInvalidBlockOffset : kernelNativeInvalidBlockOffset+runtimeabi.KernelBlockingDescriptorBytesV1],
	)
	e := &x64.Emitter{}
	relocations := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 24)
	e.PushR12()

	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_abi_version")
	emitKernelStatusCheckForNativeTest(e, 1, 31, &doneJumps)

	emitDataAddressForNativeTest(
		e,
		&relocations,
		0x48,
		0x8d,
		0x3d,
		kernelNativeCapabilitiesOffset+1,
	)
	e.MovEsiImm32(runtimeabi.ExecCapabilitiesBytesV1)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_capabilities")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidArgumentV1),
		32,
		&doneJumps,
	)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x3d, kernelNativeCapabilitiesOffset)
	e.MovEsiImm32(runtimeabi.ExecCapabilitiesBytesV1 - 1)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_capabilities")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidArgumentV1),
		54,
		&doneJumps,
	)

	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x3d, kernelNativeCapabilitiesOffset)
	e.MovEsiImm32(runtimeabi.ExecCapabilitiesBytesV1)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_capabilities")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusOKV1), 33, &doneJumps)
	emitDataLoad32CompareForNativeTest(
		e,
		&relocations,
		kernelNativeCapabilitiesOffset,
		1,
		34,
		&doneJumps,
	)
	emitDataLoad32CompareForNativeTest(
		e,
		&relocations,
		kernelNativeCapabilitiesOffset+4,
		runtimeabi.ExecCapabilitiesBytesV1,
		35,
		&doneJumps,
	)

	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x3d, kernelNativeBadConfigOffset)
	e.MovEsiImm32(runtimeabi.ExecConfigBytesV1)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_init")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidArgumentV1),
		36,
		&doneJumps,
	)

	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x3d, kernelNativeConfigOffset)
	e.MovEsiImm32(runtimeabi.ExecConfigBytesV1)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_init")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusOKV1), 37, &doneJumps)

	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x3d, kernelNativeConfigOffset)
	e.MovEsiImm32(runtimeabi.ExecConfigBytesV1)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_init")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidStateV1),
		38,
		&doneJumps,
	)

	e.MovEdiImm32(uint32(runtimeabi.ExecDomainKindSurfaceV1))
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x35, kernelNativeDomainConfigOffset)
	e.MovEdxImm32(runtimeabi.ExecDomainConfigBytesV1)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x0d, kernelNativeDomainHandleOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_domain_open")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusUnsupportedV1), 55, &doneJumps)

	e.MovEdiImm32(uint32(runtimeabi.ExecDomainKindBlockingIOV1))
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x35, kernelNativeDomainConfigOffset)
	e.MovEdxImm32(runtimeabi.ExecDomainConfigBytesV1)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x0d, kernelNativeDomainHandleOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_domain_open")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusOKV1), 39, &doneJumps)
	emitDataLoad64CompareForNativeTest(
		e,
		&relocations,
		kernelNativeDomainHandleOffset,
		0x0000000100000001,
		40,
		&doneJumps,
	)

	emitDataLoad64ForNativeTest(e, &relocations, 0x48, 0x8b, 0x3d, kernelNativeDomainHandleOffset)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x35, kernelNativeDescriptorOffset)
	e.MovEdxImm32(runtimeabi.ExecJobHeaderBytesV1)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x0d, kernelNativeIOHandleOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_prepare_batch")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusUnsupportedV1), 56, &doneJumps)

	emitDataLoad64ForNativeTest(e, &relocations, 0x48, 0x8b, 0x3d, kernelNativeDomainHandleOffset)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x35, kernelNativeDescriptorOffset)
	e.MovEdxImm32(runtimeabi.KernelReactorDescriptorBytesV1)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x0d, kernelNativeIOHandleOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_native_io_v1_prepare_reactor")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidArgumentV1),
		57,
		&doneJumps,
	)

	emitDataLoad64ForNativeTest(e, &relocations, 0x48, 0x8b, 0x3d, kernelNativeDomainHandleOffset)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x35, kernelNativeDescriptorOffset)
	e.MovEdxImm32(runtimeabi.KernelBlockingDescriptorBytesV1)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x0d, kernelNativeIOHandleOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_native_io_v1_prepare_blocking")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidArgumentV1),
		41,
		&doneJumps,
	)
	emitDataLoad64ForNativeTest(e, &relocations, 0x48, 0x8b, 0x3d, kernelNativeDomainHandleOffset)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x35, kernelNativeInvalidBlockOffset)
	e.MovEdxImm32(runtimeabi.KernelBlockingDescriptorBytesV1)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x0d, kernelNativeIOHandleOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_native_io_v1_prepare_blocking")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidArgumentV1),
		68,
		&doneJumps,
	)

	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x05, kernelNativeResultOffset)
	emitDataStoreRAXForNativeTest(e, &relocations, kernelNativeValidReactorOffset+88)
	emitDataLoad64ForNativeTest(e, &relocations, 0x48, 0x8b, 0x3d, kernelNativeDomainHandleOffset)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x35, kernelNativeValidReactorOffset)
	e.MovEdxImm32(runtimeabi.KernelReactorDescriptorBytesV1)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x0d, kernelNativeIOHandleOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_native_io_v1_prepare_reactor")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusOKV1), 65, &doneJumps)
	emitDataLoad64ForNativeTest(e, &relocations, 0x48, 0x8b, 0x3d, kernelNativeIOHandleOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_native_io_v1_submit_reactor")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusOKV1), 67, &doneJumps)
	emitDataLoad64ForNativeTest(e, &relocations, 0x48, 0x8b, 0x3d, kernelNativeIOHandleOffset)
	e.MovEsiImm32(uint32(runtimeabi.CancelReasonUserV1))
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_native_io_v1_cancel_reactor")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusOKV1), 66, &doneJumps)

	for _, call := range []struct {
		name string
		code uint32
	}{
		{"__tetra_exec_v1_submit", 42},
		{"__tetra_exec_v1_domain_close", 43},
		{"__tetra_exec_native_io_v1_submit_reactor", 44},
		{"__tetra_exec_native_io_v1_submit_blocking", 45},
	} {
		e.Emit(0x31, 0xff) // xor edi, edi
		emitKernelCallForNativeTest(e, &relocations, call.name)
		emitKernelStatusCheckForNativeTest(
			e,
			int32(runtimeabi.ExecStatusInvalidArgumentV1),
			call.code,
			&doneJumps,
		)
	}
	for _, call := range []struct {
		name string
		code uint32
	}{
		{"__tetra_exec_v1_submit", 58},
		{"__tetra_exec_native_io_v1_submit_reactor", 59},
		{"__tetra_exec_native_io_v1_submit_blocking", 60},
	} {
		e.MovRaxImm64(0x0000000200000001)
		e.Emit(0x48, 0x89, 0xc7) // mov rdi, rax
		emitKernelCallForNativeTest(e, &relocations, call.name)
		emitKernelStatusCheckForNativeTest(
			e,
			int32(runtimeabi.ExecStatusStaleHandleV1),
			call.code,
			&doneJumps,
		)
	}

	e.Emit(0x31, 0xff) // xor edi, edi
	e.MovEsiImm32(uint32(runtimeabi.CancelReasonUserV1))
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_cancel")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidArgumentV1),
		46,
		&doneJumps,
	)
	e.Emit(0x31, 0xff) // xor edi, edi
	e.MovEsiImm32(uint32(runtimeabi.CancelReasonUserV1))
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_native_io_v1_cancel_reactor")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidArgumentV1),
		47,
		&doneJumps,
	)
	e.Emit(0x31, 0xff) // xor edi, edi
	e.MovEsiImm32(uint32(runtimeabi.CancelReasonUserV1))
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_native_io_v1_cancel_blocking")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidArgumentV1),
		48,
		&doneJumps,
	)
	for _, call := range []struct {
		name string
		code uint32
	}{
		{"__tetra_exec_v1_cancel", 61},
		{"__tetra_exec_native_io_v1_cancel_reactor", 62},
		{"__tetra_exec_native_io_v1_cancel_blocking", 63},
	} {
		e.MovRaxImm64(0x0000000200000001)
		e.Emit(0x48, 0x89, 0xc7) // mov rdi, rax
		e.MovEsiImm32(uint32(runtimeabi.CancelReasonUserV1))
		emitKernelCallForNativeTest(e, &relocations, call.name)
		emitKernelStatusCheckForNativeTest(
			e,
			int32(runtimeabi.ExecStatusStaleHandleV1),
			call.code,
			&doneJumps,
		)
	}

	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0x31, 0xf6) // xor esi, esi
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x15, kernelNativeCapabilitiesOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_join")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidArgumentV1),
		49,
		&doneJumps,
	)
	emitDataLoad64ForNativeTest(e, &relocations, 0x48, 0x8b, 0x3d, kernelNativeDomainHandleOffset)
	e.Emit(0x31, 0xf6) // xor esi, esi
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x15, kernelNativeCapabilitiesOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_join")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusStaleHandleV1), 64, &doneJumps)

	emitDataLoad64ForNativeTest(e, &relocations, 0x48, 0x8b, 0x3d, kernelNativeDomainHandleOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_domain_close")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusOKV1), 50, &doneJumps)

	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_shutdown")
	emitKernelStatusCheckForNativeTest(e, int32(runtimeabi.ExecStatusOKV1), 51, &doneJumps)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_exec_v1_shutdown")
	emitKernelStatusCheckForNativeTest(
		e,
		int32(runtimeabi.ExecStatusInvalidStateV1),
		52,
		&doneJumps,
	)

	e.MovEdiImm32(1)
	emitDataAddressForNativeTest(e, &relocations, 0x48, 0x8d, 0x35, kernelNativeTimespecOffset)
	emitKernelCallForNativeTest(e, &relocations, "__tetra_kernel_internal_v1_clock_gettime")
	emitKernelStatusCheckForNativeTest(e, 0, 53, &doneJumps)
	e.XorEaxEax()
	done := len(e.Buf)
	for _, jump := range doneJumps {
		if err := x64.PatchRel32(e.Buf, jump, done); err != nil {
			panic(err)
		}
	}
	e.PopR12()
	e.Ret()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle1V1,
	)
	if err != nil {
		panic(err)
	}
	return &tobj.Object{
		Target: "linux-x64",
		Module: "execution.kernel.native.test",
		Code:   e.Buf,
		Data:   data,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			Offset: 0, HasSignature: true, ReturnSlots: 1,
		}},
		Relocs:             relocations,
		RequirementProfile: &profile,
	}
}

func encodeExecConfigForNativeTest(out []byte) {
	binary.LittleEndian.PutUint32(out[0:4], 1)
	binary.LittleEndian.PutUint32(out[4:8], runtimeabi.ExecConfigBytesV1)
	binary.LittleEndian.PutUint32(out[8:12], 1)
	binary.LittleEndian.PutUint32(out[12:16], uint32(runtimeabi.ExecDomainBlockingIOV1))
	binary.LittleEndian.PutUint32(out[16:20], runtimeabi.MaximumTicketsV1)
	binary.LittleEndian.PutUint32(out[20:24], runtimeabi.BlockingQueueCapacityV1)
	binary.LittleEndian.PutUint32(out[24:28], runtimeabi.ReactorCapacityV1)
	binary.LittleEndian.PutUint32(out[28:32], runtimeabi.ActorDequeCapacityV1)
	binary.LittleEndian.PutUint32(out[32:36], runtimeabi.ActorInjectionCapacityV1)
	binary.LittleEndian.PutUint32(out[36:40], runtimeabi.MaximumSurfaceLanesV1)
}

func encodeBlockingDomainConfigForNativeTest(out []byte) {
	binary.LittleEndian.PutUint32(out[0:4], 1)
	binary.LittleEndian.PutUint32(out[4:8], runtimeabi.ExecDomainConfigBytesV1)
	binary.LittleEndian.PutUint32(out[8:12], uint32(runtimeabi.ExecDomainKindBlockingIOV1))
	binary.LittleEndian.PutUint32(out[12:16], 7)
	binary.LittleEndian.PutUint32(out[16:20], runtimeabi.BlockingQueueCapacityV1)
	binary.LittleEndian.PutUint32(out[20:24], runtimeabi.MaximumBlockingWorkersV1)
	binary.LittleEndian.PutUint64(out[24:32], 268435456)
	binary.LittleEndian.PutUint64(out[32:40], 1)
	digest := runtimeabi.KernelBlockingContractDigestBytesV1()
	copy(out[40:72], digest[:])
}

func encodeShadowReactorDescriptorForNativeTest(out []byte) {
	binary.LittleEndian.PutUint32(out[8:12], uint32(runtimeabi.ReactorOperationShadowUnmapV1))
	binary.LittleEndian.PutUint64(out[16:24], 0x0000000100000001)
	binary.LittleEndian.PutUint64(out[24:32], 64)
	binary.LittleEndian.PutUint64(out[32:40], 1)
	binary.LittleEndian.PutUint64(out[40:48], 1)
	binary.LittleEndian.PutUint64(out[64:72], 0x0000000100000001)
	binary.LittleEndian.PutUint64(out[96:104], 32)
	binary.LittleEndian.PutUint64(out[104:112], 1)
	digest := runtimeabi.KernelReactorContractDigestBytesV1()
	copy(out[120:152], digest[:])
}

func encodeAuthoritylessBlockingDescriptorForNativeTest(out []byte) {
	binary.LittleEndian.PutUint32(out[8:12], uint32(runtimeabi.BlockingOperationFsyncV1))
	binary.LittleEndian.PutUint64(out[16:24], 0x0000000100000001)
	digest := runtimeabi.KernelBlockingContractDigestBytesV1()
	copy(out[152:184], digest[:])
}

func emitKernelCallForNativeTest(e *x64.Emitter, relocations *[]tobj.Reloc, name string) {
	at := e.CallRel32()
	*relocations = append(
		*relocations,
		tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(at), Name: name},
	)
}

func emitDataAddressForNativeTest(
	e *x64.Emitter,
	relocations *[]tobj.Reloc,
	rex, opcode, modrm byte,
	offset uint32,
) {
	e.Emit(rex, opcode, modrm, 0, 0, 0, 0)
	*relocations = append(*relocations, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(e.Buf) - 4), Addend: offset,
	})
}

func emitDataLoad64ForNativeTest(
	e *x64.Emitter,
	relocations *[]tobj.Reloc,
	rex, opcode, modrm byte,
	offset uint32,
) {
	emitDataAddressForNativeTest(e, relocations, rex, opcode, modrm, offset)
}

func emitDataStoreRAXForNativeTest(
	e *x64.Emitter,
	relocations *[]tobj.Reloc,
	offset uint32,
) {
	e.Emit(0x48, 0x89, 0x05, 0, 0, 0, 0)
	*relocations = append(*relocations, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(e.Buf) - 4), Addend: offset,
	})
}

func emitKernelStatusCheckForNativeTest(
	e *x64.Emitter,
	want int32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.CmpEaxImm32(want)
	ok := e.JzRel32()
	e.MovEaxImm32(failureCode)
	*doneJumps = append(*doneJumps, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, ok, len(e.Buf)); err != nil {
		panic(err)
	}
}

func emitDataLoad32CompareForNativeTest(
	e *x64.Emitter,
	relocations *[]tobj.Reloc,
	offset uint32,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitDataLoad64ForNativeTest(e, relocations, 0x40, 0x8b, 0x05, offset)
	e.CmpEaxImm32(int32(want))
	ok := e.JzRel32()
	e.MovEaxImm32(failureCode)
	*doneJumps = append(*doneJumps, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, ok, len(e.Buf)); err != nil {
		panic(err)
	}
}

func emitDataLoad64CompareForNativeTest(
	e *x64.Emitter,
	relocations *[]tobj.Reloc,
	offset uint32,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitDataLoad64ForNativeTest(e, relocations, 0x48, 0x8b, 0x05, offset)
	e.Emit(0x48, 0xb9)
	var encoded [8]byte
	binary.LittleEndian.PutUint64(encoded[:], want)
	e.Emit(encoded[:]...)
	e.Emit(0x48, 0x39, 0xc8)
	ok := e.JzRel32()
	e.MovEaxImm32(failureCode)
	*doneJumps = append(*doneJumps, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, ok, len(e.Buf)); err != nil {
		panic(err)
	}
}

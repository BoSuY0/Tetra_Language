package runtimeabi_test

import (
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

const privateMemrtProcessRootRelocationV1 = "__tetra_memrt_private_process_root_v2"

func TestKernelMemrtARCHGETFSWorkerLocalBinding(t *testing.T) {
	const priorFS = uint64(0x0000_7fff_0000_2000)
	captureCalls := 0
	captured, err := runtimeabi.CaptureKernelMemrtMainFSV1(func() (uint64, error) {
		captureCalls++
		return priorFS, nil
	})
	if err != nil || captured != priorFS || captureCalls != 1 {
		t.Fatalf("CaptureKernelMemrtMainFSV1 = (%x,%v), calls=%d", captured, err, captureCalls)
	}
	captureCalls = 0
	zeroCaptured, err := runtimeabi.CaptureKernelMemrtMainFSV1(func() (uint64, error) {
		captureCalls++
		return 0, nil
	})
	if err != nil || zeroCaptured != 0 || captureCalls != 1 {
		t.Fatalf("zero ARCH_GET_FS capture = (%x,%v), calls=%d", zeroCaptured, err, captureCalls)
	}
	if _, err := runtimeabi.CaptureKernelMemrtMainFSV1(func() (uint64, error) {
		return 0, errors.New("ARCH_GET_FS failed")
	}); err == nil || !strings.Contains(err.Error(), "ARCH_GET_FS") {
		t.Fatalf("ARCH_GET_FS failure = %v", err)
	}

	worker := runtimeabi.KernelMemrtWorkerBindingV1{
		PhysicalID:     1,
		PriorFS:        priorFS,
		TLSBase:        0x0000_7fff_1000_0000,
		WorkerLocal:    0x0000_7fff_2000_0000,
		TLSWorkerLocal: 0x0000_7fff_2000_0000,
		R15:            0x0000_7fff_2000_0000,
		WorkerSelf:     0x0000_7fff_2000_0000,
		MemrtAttached:  true,
	}
	if err := runtimeabi.ValidateKernelMemrtWorkerBindingV1(worker); err != nil {
		t.Fatalf("valid CPU worker binding: %v", err)
	}
	for name, mutate := range map[string]func(*runtimeabi.KernelMemrtWorkerBindingV1){
		"fs32 mismatch": func(value *runtimeabi.KernelMemrtWorkerBindingV1) { value.TLSWorkerLocal++ },
		"r15 mismatch":  func(value *runtimeabi.KernelMemrtWorkerBindingV1) { value.R15++ },
		"self mismatch": func(value *runtimeabi.KernelMemrtWorkerBindingV1) { value.WorkerSelf++ },
	} {
		candidate := worker
		mutate(&candidate)
		if err := runtimeabi.ValidateKernelMemrtWorkerBindingV1(candidate); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	worker.PriorFS = 0
	if err := runtimeabi.ValidateKernelMemrtWorkerBindingV1(worker); err != nil {
		t.Fatalf("CPU worker rejected captured zero prior FS: %v", err)
	}
	auxiliary := runtimeabi.KernelMemrtWorkerBindingV1{Auxiliary: true}
	if err := runtimeabi.ValidateKernelMemrtWorkerBindingV1(auxiliary); err != nil {
		t.Fatalf("zero auxiliary binding: %v", err)
	}
	auxiliary.R15 = 1
	if err := runtimeabi.ValidateKernelMemrtWorkerBindingV1(auxiliary); err == nil {
		t.Fatal("auxiliary thread accepted nonzero r15")
	}
}

func TestMemrtBindingSelectsExactSeparatedProviders(t *testing.T) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementRuntimeHandle1V1,
	)
	if err != nil {
		t.Fatal(err)
	}
	caller := &tobj.Object{
		Target: "linux-x64",
		Module: "kernel-memrt-caller",
		Code:   []byte{0xe8, 0, 0, 0, 0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32, At: 1,
			Name: runtimeabi.MemoryRuntimeAllocateV2Symbol,
		}},
		RequirementProfile: &profile,
	}
	selected, err := buildruntime.SelectKernelMemrtBindingV1(
		"linux-x64",
		[]*tobj.Object{caller},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 5 || selected[0] != caller {
		t.Fatalf("selected objects = %d, want caller plus four providers", len(selected))
	}
	full := selected[1]
	maintenance := selected[2]
	if profile, err := buildruntime.ValidateMemoryRuntimeProviderObject(full); err != nil ||
		profile != buildruntime.MemoryRuntimeProviderProfileV2Full {
		t.Fatalf("full provider = (%d,%v)", profile, err)
	}
	// The successor provider publishes the eighteen contract symbols plus its
	// own hidden coordinators. The coordinators are memrt private: they carry
	// the __tetra_memrt_ prefix and no contract names them, so the contract
	// surface is exactly what the ordered registry froze.
	contractSymbols := 0
	for _, symbol := range full.Symbols {
		if strings.HasPrefix(symbol.Name, "__tetra_memrt_") {
			continue
		}
		if !strings.HasPrefix(symbol.Name, "__tetra_memory_") {
			t.Fatalf("full Memory provider exports foreign symbol %q", symbol.Name)
		}
		contractSymbols++
	}
	if contractSymbols != runtimeabi.MemrtSuccessorFullProviderSymbolCountV3 {
		t.Fatalf(
			"full Memory provider contract symbols = %d, want %d",
			contractSymbols,
			runtimeabi.MemrtSuccessorFullProviderSymbolCountV3,
		)
	}
	if err := buildruntime.ValidateMemoryRuntimeMaintenanceProviderObject(maintenance); err != nil {
		t.Fatalf("maintenance provider: %v", err)
	}
	err = buildruntime.ValidateMemoryRuntimeMaintenanceSeparationV1(full, maintenance)
	if err != nil {
		t.Fatalf("provider separation: %v", err)
	}
	if err := buildruntime.ValidateExecutionKernelV1Objects(selected[3:]); err != nil {
		t.Fatalf("execution-kernel providers: %v", err)
	}
}

func TestKernelMemrtMaintenanceRelocatesOnlyToAuthenticatedFullProviderRoot(t *testing.T) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementRuntimeHandle1V1,
	)
	if err != nil {
		t.Fatal(err)
	}
	caller := &tobj.Object{
		Target: "linux-x64", Module: "kernel-memrt-private-root-caller",
		Code: []byte{0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		RequirementProfile: &profile,
	}
	selected, err := buildruntime.SelectKernelMemrtBindingV1(
		"linux-x64",
		[]*tobj.Object{caller},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	var maintenance *tobj.Object
	var provider *tobj.Object
	for _, object := range selected {
		if buildruntime.ValidateMemoryRuntimeMaintenanceProviderObject(object) == nil {
			maintenance = object
		}
		profile, validateErr := buildruntime.ValidateMemoryRuntimeProviderObject(object)
		if validateErr == nil && profile == buildruntime.MemoryRuntimeProviderProfileV2Full {
			provider = object
		}
	}
	if maintenance == nil {
		t.Fatal("selected binding has no maintenance provider")
	}
	if provider == nil {
		t.Fatal("selected binding has no full Memory provider")
	}
	rootRelocations := make([]tobj.Reloc, 0, 2)
	for _, relocation := range maintenance.Relocs {
		if relocation.Kind == tobj.RelocDataDisp32 &&
			relocation.Name == privateMemrtProcessRootRelocationV1 {
			rootRelocations = append(rootRelocations, relocation)
		}
	}
	if len(rootRelocations) != 2 {
		t.Fatalf("maintenance private root relocations = %d, want 2", len(rootRelocations))
	}
	for index, relocation := range rootRelocations {
		if relocation.Kind != tobj.RelocDataDisp32 ||
			relocation.Name != privateMemrtProcessRootRelocationV1 ||
			relocation.Addend != 0 {
			t.Fatalf("maintenance relocation %d = %#v", index, relocation)
		}
	}

	plan, err := linkcore.PrepareRuntimeTrustPlanV1(
		runtimeobjecttrust.ProfileKernelCombined,
		provider,
	)
	if err != nil {
		t.Fatalf("prepare runtime trust plan: %v", err)
	}
	ordinary, err := linkcore.LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan,
		selected,
		"main",
		[]byte{0xe8, 0, 0, 0, 0, 0xc3},
		1,
		0,
		0,
	)
	if err != nil {
		t.Fatalf("link selected Kernel/memrt binding: %v", err)
	}
	maintenanceTextBase := ordinary.Symbols[maintenance.Symbols[0].Name] -
		int(maintenance.Symbols[0].Offset)
	const codeVAddr = uint64(0x4000_1000)
	const dataVAddr = uint64(0x4000_6000)
	linked, err := plan.LinkV1(linkcore.RuntimeTrustLinkInputV1{
		Code: ordinary.Text, RData: ordinary.RData, Data: ordinary.Data,
		ProfileBytes: make([]byte, 256), ConfigurationBytes: make([]byte, 512),
		CodeVAddr: codeVAddr, RDataVAddr: 0x4000_4000, DataVAddr: dataVAddr,
		ControlVAddr: 0x4000_8000, EvidenceVAddr: 0x4000_9000,
		PlanVAddr:             0x4000_a000,
		CapabilityUnionDigest: ordinary.CapabilityUnionDigest,
		OrdinaryResult:        ordinary,
	})
	if err != nil {
		t.Fatalf("finalize runtime trust plan: %v", err)
	}
	for index, relocation := range rootRelocations {
		patchAt := maintenanceTextBase + int(relocation.At)
		displacement := int32(binary.LittleEndian.Uint32(linked.Code[patchAt : patchAt+4]))
		target := codeVAddr + uint64(patchAt+4)
		if displacement >= 0 {
			target += uint64(displacement)
		} else {
			target -= uint64(-int64(displacement))
		}
		want := dataVAddr + uint64(linked.Layout.ProviderDataOffset)
		if target != want || linked.Layout.ProviderDataOffset < len(ordinary.Data) {
			t.Fatalf(
				"maintenance relocation %d root target = %#x at data offset %d, "+
					"want authenticated provider %#x after ordinary data bytes %d",
				index,
				target,
				linked.Layout.ProviderDataOffset,
				want,
				len(ordinary.Data),
			)
		}
	}
}

func TestKernelMemrtPrivateRootRejectsForgedFullProviderBytes(t *testing.T) {
	selected := kernelMemrtPrivateRootFixture(t)
	for index, object := range selected {
		profile, err := buildruntime.ValidateMemoryRuntimeProviderObject(object)
		if err != nil || profile != buildruntime.MemoryRuntimeProviderProfileV2Full {
			continue
		}
		forged := *object
		forged.Code = append([]byte(nil), object.Code...)
		forged.Code[len(forged.Code)-1] ^= 0x01
		selected[index] = &forged
		stub := []byte{0xe8, 0, 0, 0, 0, 0xc3}
		if _, err := linkcore.LinkX64Objects(selected, "main", stub, 1, 0); err == nil ||
			!strings.Contains(err.Error(), "exact full Memory provider") {
			t.Fatalf("forged full-provider bytes = %v", err)
		}
		return
	}
	t.Fatal("private-root fixture has no full Memory provider")
}

func TestKernelMemrtPrivateRootRejectsMissingFullProvider(t *testing.T) {
	selected := kernelMemrtPrivateRootFixture(t)
	withoutFull := make([]*tobj.Object, 0, len(selected)-1)
	for _, object := range selected {
		profile, err := buildruntime.ValidateMemoryRuntimeProviderObject(object)
		if err == nil && profile == buildruntime.MemoryRuntimeProviderProfileV2Full {
			continue
		}
		withoutFull = append(withoutFull, object)
	}
	stub := []byte{0xe8, 0, 0, 0, 0, 0xc3}
	if _, err := linkcore.LinkX64Objects(withoutFull, "main", stub, 1, 0); err == nil ||
		!strings.Contains(err.Error(), "lacks the exact full Memory provider") {
		t.Fatalf("maintenance without full provider = %v", err)
	}
}

func TestKernelMemrtPrivateRootRejectsUnauthenticatedRelocationOrigin(t *testing.T) {
	selected := kernelMemrtPrivateRootFixture(t)
	caller := selected[0]
	caller.Code = []byte{0x48, 0x8d, 0x3d, 0, 0, 0, 0, 0xc3}
	caller.Relocs = []tobj.Reloc{{
		Kind: tobj.RelocDataDisp32,
		At:   3,
		Name: privateMemrtProcessRootRelocationV1,
	}}
	stub := []byte{0xe8, 0, 0, 0, 0, 0xc3}
	if _, err := linkcore.LinkX64Objects(selected, "main", stub, 1, 0); err == nil ||
		!strings.Contains(err.Error(), "unauthenticated origin") {
		t.Fatalf("unauthenticated private-root relocation = %v", err)
	}
}

func kernelMemrtPrivateRootFixture(t *testing.T) []*tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementRuntimeHandle1V1,
	)
	if err != nil {
		t.Fatal(err)
	}
	caller := &tobj.Object{
		Target: "linux-x64", Module: "kernel-memrt-private-root-negative",
		Code: []byte{0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		RequirementProfile: &profile,
	}
	selected, err := buildruntime.SelectKernelMemrtBindingV1(
		"linux-x64",
		[]*tobj.Object{caller},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	return selected
}

func TestPrivilegedRelocMemrtBindingNeverLeaksLifecycleTargetsToTOBJ(t *testing.T) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementRuntimeHandle1V1,
	)
	if err != nil {
		t.Fatal(err)
	}
	objects, err := buildruntime.SelectKernelMemrtBindingV1("linux-x64", []*tobj.Object{{
		Target: "linux-x64", Module: "binding", Code: []byte{0xc3},
		RequirementProfile: &profile,
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, object := range objects {
		for _, relocation := range object.Relocs {
			if strings.HasPrefix(relocation.Name, "__tetra_memrt_lifecycle_") ||
				relocation.Name == "__tetra_memrt_teardown_plan_v5" {
				t.Fatalf("ordinary TOBJ relocation exposes %q", relocation.Name)
			}
		}
	}
}

func TestKernelMemrtSelectionUsesIndependentBaseAndCapabilityAxes(t *testing.T) {
	tests := []struct {
		name                string
		relocation          string
		requirements        tobj.ObjectRequirementV1
		wantObjects         int
		wantMemoryProfile   buildruntime.MemoryRuntimeProviderProfile
		wantMaintenance     bool
		wantExecutionKernel bool
	}{
		{
			name:        "no memory",
			wantObjects: 1,
		},
		{
			name:              "memrt-only v1",
			relocation:        runtimeabi.MemoryBackendReserveSymbol,
			requirements:      tobj.ObjectRequirementUsesMemoryV1,
			wantObjects:       2,
			wantMemoryProfile: buildruntime.MemoryRuntimeProviderProfileV1,
		},
		{
			name:              "memrt-only v2",
			relocation:        runtimeabi.MemoryRuntimeAllocateV2Symbol,
			requirements:      tobj.ObjectRequirementUsesMemoryV1,
			wantObjects:       2,
			wantMemoryProfile: buildruntime.MemoryRuntimeProviderProfileV2Full,
		},
		{
			name:                "kernel without allocations",
			relocation:          runtimeabi.ExecutionKernelProviderSymbolsV1()[0],
			wantObjects:         3,
			wantExecutionKernel: true,
		},
		{
			name:                "kernel plus memrt",
			relocation:          runtimeabi.MemoryRuntimeAllocateV2Symbol,
			requirements:        tobj.ObjectRequirementKernelMemrtV1,
			wantObjects:         5,
			wantMemoryProfile:   buildruntime.MemoryRuntimeProviderProfileV2Full,
			wantMaintenance:     true,
			wantExecutionKernel: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			profile, err := tobj.NewObjectRequirementProfileV1(
				"linux-x64",
				test.requirements,
			)
			if err != nil {
				t.Fatal(err)
			}
			caller := &tobj.Object{
				Target: "linux-x64", Module: "selection-" + test.name,
				Code: []byte{0xc3}, RequirementProfile: &profile,
			}
			if test.relocation != "" {
				caller.Relocs = []tobj.Reloc{{
					Kind: tobj.RelocCallRel32,
					Name: test.relocation,
				}}
			}
			selected, err := buildruntime.SelectKernelMemrtBindingV1(
				"linux-x64",
				[]*tobj.Object{caller},
				nil,
			)
			if err != nil {
				t.Fatal(err)
			}
			if len(selected) != test.wantObjects || selected[0] != caller {
				t.Fatalf(
					"selected objects = %d, want %d with caller first",
					len(selected),
					test.wantObjects,
				)
			}
			memoryProfile := buildruntime.MemoryRuntimeProviderProfileNone
			maintenance := false
			executionProviders := make([]*tobj.Object, 0, 2)
			for _, object := range selected[1:] {
				profile, profileErr := buildruntime.ValidateMemoryRuntimeProviderObject(object)
				if profileErr == nil {
					memoryProfile = profile
				}
				if buildruntime.ValidateMemoryRuntimeMaintenanceProviderObject(object) == nil {
					maintenance = true
				}
				for _, symbol := range object.Symbols {
					for _, kernelSymbol := range runtimeabi.ExecutionKernelProviderSymbolsV1() {
						if symbol.Name == kernelSymbol {
							executionProviders = append(executionProviders, object)
						}
					}
				}
			}
			if memoryProfile != test.wantMemoryProfile {
				t.Fatalf("memory profile = %d, want %d", memoryProfile, test.wantMemoryProfile)
			}
			if maintenance != test.wantMaintenance {
				t.Fatalf("maintenance selected = %t, want %t", maintenance, test.wantMaintenance)
			}
			if got := len(executionProviders) != 0; got != test.wantExecutionKernel {
				t.Fatalf("execution kernel selected = %t, want %t", got, test.wantExecutionKernel)
			}
		})
	}
}

func TestKernelMemrtSelectionRejectsV1BaseForKernelCapabilityWithoutMutation(t *testing.T) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	caller := &tobj.Object{
		Target: "linux-x64", Module: "kernel-v1-invalid", Code: []byte{0xc3},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32,
			Name: runtimeabi.MemoryBackendReserveSymbol,
		}},
		RequirementProfile: &profile,
	}
	original := []*tobj.Object{caller}
	selected, err := buildruntime.SelectKernelMemrtBindingV1("linux-x64", original, nil)
	if err == nil || !strings.Contains(err.Error(), "memory_kernel_extension_v1_required_rebuild") {
		t.Fatalf("V1 base plus Kernel capability = (%v, %v)", selected, err)
	}
	if len(original) != 1 || original[0] != caller {
		t.Fatal("failed selection mutated the caller-owned object slice")
	}
}

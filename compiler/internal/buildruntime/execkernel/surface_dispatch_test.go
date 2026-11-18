package execkernel

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func canonicalSurfaceProgramRegistryForTestV1() []byte {
	return []byte("tetra.exec.program-dispatch-registry.v1\n" +
		"entry_count|3\n" +
		"entry|00000001|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n" +
		"entry|00000002|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n" +
		"entry|00000003|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n")
}

func TestSurfaceDispatchConsumerIsNotAProviderName(t *testing.T) {
	if isExecutionKernelProviderNameV1("__tetra_exec_v1_dispatch") {
		t.Fatal("compiler dispatch consumer was classified as an Execution Kernel provider")
	}
}

func TestSurfaceDispatchObjectHasClosedSwitchAndWorkerIdentityGate(t *testing.T) {
	object, err := BuildSurfaceDispatchObjectV1(
		"linux-x64",
		canonicalSurfaceProgramRegistryForTestV1(),
	)
	if err != nil {
		t.Fatalf("BuildSurfaceDispatchObjectV1: %v", err)
	}
	if object.Module != ExecutionKernelSurfaceDispatchModuleV1 ||
		object.RequirementProfile == nil ||
		!object.RequirementProfile.HasRequirement(tobj.ObjectRequirementRuntimeHandle2V1) ||
		!object.RequirementProfile.HasRequirement(tobj.ObjectRequirementOwnerSurfaceRenderV1) ||
		!object.RequirementProfile.HasRequirement(tobj.ObjectRequirementOwnerSurfaceTextV1) {
		t.Fatal("Surface dispatch object lacks its exact module or owner/runtime closure")
	}
	dispatchFound := false
	for _, symbol := range object.Symbols {
		if symbol.Name == ExecutionKernelDispatchConsumerSymbolV1 {
			dispatchFound = symbol.Section == tobj.SymbolSectionCodeV1 &&
				symbol.HasSignature && symbol.ParamSlots == 5 && symbol.ReturnSlots == 1
		}
	}
	if !dispatchFound {
		t.Fatal("Surface dispatch consumer symbol or signature is missing")
	}
	wantTargets := map[string]bool{
		"tetra_surface_raster_tile_v1":    false,
		"tetra_surface_effect_tile_v1":    false,
		"tetra_surface_composite_tile_v1": false,
	}
	for _, relocation := range object.Relocs {
		if _, ok := wantTargets[relocation.Name]; !ok {
			t.Fatalf("Surface dispatch has open or substituted target %q", relocation.Name)
		}
		if relocation.Kind != tobj.RelocCallRel32 {
			t.Fatalf(
				"Surface dispatch target %q kind = %d, want static call",
				relocation.Name,
				relocation.Kind,
			)
		}
		requireSurfaceProgramBoundaryV1(t, object, relocation)
		wantTargets[relocation.Name] = true
	}
	for name, found := range wantTargets {
		if !found {
			t.Fatalf("Surface dispatch closed switch lacks %q", name)
		}
	}
	if !bytes.Contains(object.Code, []byte{0x64, 0x48, 0x8b, 0x04, 0x25, 0x20, 0, 0, 0}) {
		t.Fatal("Surface dispatch does not authenticate the FS offset 32 before descriptor access")
	}
	if !bytes.Contains(object.Code, []byte{0xb8, 0xe7, 0, 0, 0, 0x0f, 0x05, 0x0f, 0x0b}) {
		t.Fatal("Surface dispatch identity mismatch lacks fatal exit_group path")
	}
}

func TestSurfaceDispatchAcceptsAuthenticatedPrivacyRegistrySuffix(t *testing.T) {
	registry := append([]byte(nil), canonicalSurfaceProgramRegistryForTestV1()...)
	registry = append(
		registry,
		[]byte("privacy_count|1\n"+
			"privacy|00|00|6e340b9cffb37a989ca544e6bb780a2c"+
			"78901d3fb33738768511a30617afa01d\n")...,
	)
	object, err := BuildSurfaceDispatchObjectV1("linux-x64", registry)
	if err != nil {
		t.Fatalf("BuildSurfaceDispatchObjectV1 with privacy registry: %v", err)
	}
	if object.Module != ExecutionKernelSurfaceDispatchModuleV1 {
		t.Fatalf("Surface dispatch module = %q", object.Module)
	}
}

func requireSurfaceProgramBoundaryV1(t *testing.T, object *tobj.Object, relocation tobj.Reloc) {
	t.Helper()
	at := int(relocation.At)
	wantBefore := []byte{
		0x53,       // push rbx
		0x55,       // push rbp
		0x41, 0x54, // push r12
		0x41, 0x55, // push r13
		0x41, 0x56, // push r14
		0xe8, // call rel32; five pushes align the call site
	}
	wantAfter := []byte{
		0x41, 0x5e, // pop r14
		0x41, 0x5d, // pop r13
		0x41, 0x5c, // pop r12
		0x5d, // pop rbp
		0x5b, // pop rbx
	}
	if at < len(wantBefore) || at+4+len(wantAfter) > len(object.Code) ||
		!bytes.Equal(object.Code[at-len(wantBefore):at], wantBefore) ||
		!bytes.Equal(object.Code[at+4:at+4+len(wantAfter)], wantAfter) {
		t.Fatalf(
			"call to %q does not preserve the SysV callee-saved Surface boundary",
			relocation.Name,
		)
	}
}

func requireSysVAlignedNamedCallV1(t *testing.T, object *tobj.Object, relocation tobj.Reloc) {
	t.Helper()
	at := int(relocation.At)
	wantBefore := []byte{0x48, 0x83, 0xec, 0x08, 0xe8} // sub rsp,8; call rel32
	wantAfter := []byte{0x48, 0x83, 0xc4, 0x08}        // add rsp,8
	if at < len(wantBefore) || at+4+len(wantAfter) > len(object.Code) ||
		!bytes.Equal(object.Code[at-len(wantBefore):at], wantBefore) ||
		!bytes.Equal(object.Code[at+4:at+4+len(wantAfter)], wantAfter) {
		t.Fatalf("call to %q does not preserve SysV stack alignment", relocation.Name)
	}
}

func TestSurfaceDispatchRejectsNonCanonicalRegistry(t *testing.T) {
	registry := bytes.Replace(
		canonicalSurfaceProgramRegistryForTestV1(),
		[]byte("entry|00000003"),
		[]byte("entry|00000004"),
		1,
	)
	if _, err := BuildSurfaceDispatchObjectV1("linux-x64", registry); err == nil {
		t.Fatal("Surface dispatch accepted a registry outside the exact three-entry closure")
	}
}

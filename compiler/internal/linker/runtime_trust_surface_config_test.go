package linker

import (
	"testing"

	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestKernelMemrtEntryConfigurationProjectsSurfaceRegistry(t *testing.T) {
	providers, err := execkernel.BuildLinuxX64ObjectsV1(
		[]byte("tetra.exec.program-dispatch-registry.v1\n" +
			"entry_count|3\n" +
			"entry|00000001|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n" +
			"entry|00000002|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n" +
			"entry|00000003|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n"),
	)
	if err != nil {
		t.Fatalf("BuildLinuxX64ObjectsV1: %v", err)
	}
	config, err := kernelMemrtEntryConfigForObjectsV1(providers)
	if err != nil {
		t.Fatalf("kernelMemrtEntryConfigForObjectsV1: %v", err)
	}
	if config.CPUCap != runtimeabi.MaximumSurfaceLanesV1 {
		t.Fatalf("Surface CPU cap = %d, want %d", config.CPUCap, runtimeabi.MaximumSurfaceLanesV1)
	}
	wantFlags := uint32(runtimeabi.ExecDomainSurfaceV1 | runtimeabi.ExecDomainBlockingIOV1)
	if config.DomainFlags != wantFlags {
		t.Fatalf("Surface domain flags = %#x, want %#x", config.DomainFlags, wantFlags)
	}
}

func TestKernelMemrtEntryConfigurationRejectsSurfaceRegistryWithoutCompanion(t *testing.T) {
	providers, err := execkernel.BuildLinuxX64ObjectsV1(
		[]byte("tetra.exec.program-dispatch-registry.v1\n" +
			"entry_count|3\n" +
			"entry|00000001|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n" +
			"entry|00000002|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n" +
			"entry|00000003|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n"),
	)
	if err != nil {
		t.Fatalf("BuildLinuxX64ObjectsV1: %v", err)
	}
	if _, err := kernelMemrtEntryConfigForObjectsV1(providers[:2]); err == nil {
		t.Fatal("linker accepted a Surface registry without its native companion")
	}
}

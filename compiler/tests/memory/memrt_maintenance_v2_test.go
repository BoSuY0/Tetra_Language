package memory_test

import (
	"encoding/hex"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestMemrtMaintenanceCompanionIsExactAndOutsideFullProvider(t *testing.T) {
	t.Parallel()
	contracts := runtimeabi.MemoryRuntimeMaintenanceSymbolContractsV1()
	if len(contracts) != 2 {
		t.Fatalf("maintenance symbol count = %d, want 2", len(contracts))
	}
	want := []string{
		runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
		runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol,
	}
	got := make([]string, len(contracts))
	for index, contract := range contracts {
		got[index] = contract.Name
		if contract.Module != runtimeabi.MemoryRuntimeMaintenanceModuleV1 ||
			contract.Target != "linux-x64" || !contract.HasExactABI() {
			t.Fatalf("maintenance contract[%d] = %#v", index, contract)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("maintenance order = %v, want %v", got, want)
	}
	if digest := runtimeabi.MemoryRuntimeMaintenanceProviderDigestV1(); hex.EncodeToString(
		digest[:],
	) != runtimeabi.MemoryRuntimeMaintenanceProviderDigestV1Hex {
		t.Fatalf("maintenance provider digest = %x", digest)
	}
	full := runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols()
	for _, companion := range want {
		for _, symbol := range full {
			if symbol == companion {
				t.Fatalf("full Memory provider appended companion %q", companion)
			}
		}
	}
}

func TestMemrtMaintenanceProviderObjectUsesSeparateSelector(t *testing.T) {
	t.Parallel()
	object, err := buildruntime.BuildEmbeddedMemoryRuntimeMaintenanceObject("linux-x64")
	if err != nil {
		t.Fatalf("BuildEmbeddedMemoryRuntimeMaintenanceObject: %v", err)
	}
	if err := buildruntime.ValidateMemoryRuntimeMaintenanceProviderObject(object); err != nil {
		t.Fatalf("ValidateMemoryRuntimeMaintenanceProviderObject: %v", err)
	}
	if len(object.Symbols) != 2 {
		t.Fatalf("maintenance object symbols = %d, want 2", len(object.Symbols))
	}
	full, err := buildruntime.BuildEmbeddedMemoryRuntimeV2FullObject("linux-x64")
	if err != nil {
		t.Fatalf("BuildEmbeddedMemoryRuntimeV2FullObject: %v", err)
	}
	if err := buildruntime.ValidateMemoryRuntimeMaintenanceSeparationV1(full, object); err != nil {
		t.Fatalf("ValidateMemoryRuntimeMaintenanceSeparationV1: %v", err)
	}
}

func TestMemrtMaintenanceStaticTeardownConfigurationIsStandaloneBound(t *testing.T) {
	t.Parallel()
	configuration, err := runtimeabi.BuildStandaloneMemrtTeardownConfigurationV3()
	if err != nil {
		t.Fatalf("BuildStandaloneMemrtTeardownConfigurationV3: %v", err)
	}
	if len(configuration) != runtimeabi.MemrtTeardownConfigurationBytesV3 {
		t.Fatalf("standalone teardown configuration bytes = %d", len(configuration))
	}
	if err := runtimeabi.ValidateStandaloneMemrtTeardownConfigurationV3(configuration); err != nil {
		t.Fatalf("ValidateStandaloneMemrtTeardownConfigurationV3: %v", err)
	}
	if runtimeabi.MemrtTeardownConfigurationClaimsKernelV3(configuration) {
		t.Fatal("standalone teardown configuration claims Kernel execution")
	}
}

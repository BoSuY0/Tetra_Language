package t4iface

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestSupervisorFactoryMetadataRoundTripsV1(t *testing.T) {
	report := sampleInterfaceContractReport("lib.supervisor", "worker")
	BindSupervisorFactoryMetadataV1(&report)
	raw, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.SupervisorFactoryRegistry != runtimeabi.SupervisorFactoryRegistryPhysicalSHA256V1 ||
		got.SupervisorFactoryRuntimeOwner != runtimeabi.SupervisorFactoryRuntimeOwnerSHA256V1 {
		t.Fatalf("Supervisor factory metadata = %#v", got)
	}
}

func TestSupervisorFactoryMetadataRejectsDigestSubstitutionV1(t *testing.T) {
	report := sampleInterfaceContractReport("lib.supervisor", "worker")
	report.SupervisorFactoryRegistry = runtimeabi.SupervisorFactoryRegistryPhysicalSHA256V1
	report.SupervisorFactoryRuntimeOwner = runtimeabi.SupervisorFactoryRuntimeOwnerSHA256V1
	report.SupervisorFactoryRegistry =
		"b09a3bf59ada83c5637203ffdf2ce57c7a6a7e95720850d156d4269d7541e137"
	if err := ValidateInterfaceContractBlock(report); err == nil {
		t.Fatal("substituted Supervisor factory digest accepted")
	}
}

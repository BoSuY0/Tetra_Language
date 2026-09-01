package t4iface

import (
	"strings"
	"testing"
)

func TestStructuredScopeInterfaceIdentityRoundTrip(t *testing.T) {
	report := sampleInterfaceContractReport("lib.structured", "runtime")
	BindStructuredScopeInterfaceIdentityV1(&report)
	raw, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock: %v", err)
	}
	decoded, err := DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if decoded.StructuredScope == nil ||
		*decoded.StructuredScope != CurrentStructuredScopeInterfaceIdentityV1() {
		t.Fatalf("structured-scope identity = %#v", decoded.StructuredScope)
	}
}

func TestStructuredScopeInterfaceRejectsStalePhysicalDigest(t *testing.T) {
	report := sampleInterfaceContractReport("lib.structured", "runtime")
	BindStructuredScopeInterfaceIdentityV1(&report)
	report.StructuredScope.PhysicalABIDigest = strings.Repeat("0", 64)
	if _, err := EncodeInterfaceContractBlock(report); err == nil ||
		!strings.Contains(err.Error(), "stale") {
		t.Fatalf("stale structured identity error = %v", err)
	}
}

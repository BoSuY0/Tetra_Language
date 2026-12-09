//go:build amd64

package x64

import "testing"

func TestCaptureHostIntelCPUIDSnapshotIsUsableEvidence(t *testing.T) {
	snapshot, err := captureHostIntelCPUIDSnapshot()
	if err != nil {
		t.Fatalf("captureHostIntelCPUIDSnapshot: %v", err)
	}
	if len(snapshot.VendorID) != 12 {
		t.Fatalf("CPUID vendor ID length = %d, want 12", len(snapshot.VendorID))
	}
	if snapshot.MaxBasicLeaf < 1 {
		t.Fatalf("maximum basic CPUID leaf = %d, want at least 1", snapshot.MaxBasicLeaf)
	}
	t.Logf("host Intel CPUID snapshot: %#v", snapshot)

	profile, err := ResolveIntelTargetProfile(snapshot)
	if snapshot.VendorID != IntelCPUIDVendorID {
		if err == nil {
			t.Fatalf("non-Intel host vendor %q resolved as Intel", snapshot.VendorID)
		}
		return
	}
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile(host): %v", err)
	}
	t.Logf("host Intel target profile: %#v", profile)
	if !profile.TargetFeatures.Has(TargetFeatureSSE2) {
		t.Fatalf("Intel host profile lacks the x64 SSE2 baseline: %#v", profile)
	}
}

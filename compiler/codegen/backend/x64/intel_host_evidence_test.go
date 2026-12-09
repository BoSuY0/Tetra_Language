package x64

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

func TestCaptureHostIntelTargetEvidenceReturnsCanonicalIndependentCopies(t *testing.T) {
	evidence, err := CaptureHostIntelTargetEvidence()
	if err != nil {
		t.Skipf("current host has no validated Intel evidence: %v", err)
	}
	if err := evidence.Validate(); err != nil {
		t.Fatalf("CapturedIntelHostEvidence.Validate: %v", err)
	}
	snapshot, err := evidence.Snapshot()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.Snapshot: %v", err)
	}
	profile, err := evidence.Profile()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.Profile: %v", err)
	}
	canonical, err := evidence.CanonicalSnapshot()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshot: %v", err)
	}
	parsed, err := ParseIntelCPUIDSnapshot(canonical)
	if err != nil {
		t.Fatalf("ParseIntelCPUIDSnapshot(captured): %v", err)
	}
	if parsed != snapshot {
		t.Fatalf("captured snapshot round trip = %#v, want %#v", parsed, snapshot)
	}
	fingerprint, err := evidence.CanonicalSnapshotSHA256()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshotSHA256: %v", err)
	}
	wantFingerprint := fmt.Sprintf("sha256:%x", sha256.Sum256(canonical))
	if fingerprint != wantFingerprint {
		t.Fatalf("captured snapshot fingerprint = %q, want %q", fingerprint, wantFingerprint)
	}
	if supported, err := profile.SupportsISATier(profile.ISATier); err != nil || !supported {
		t.Fatalf("captured profile tier = %v, %v", supported, err)
	}

	snapshot.VendorID = "MutatedVendor"
	profile.Model++
	profile.TargetFeatures.Features[0] = TargetFeature("mutated")
	secondSnapshot, err := evidence.Snapshot()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.Snapshot(second): %v", err)
	}
	secondProfile, err := evidence.Profile()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.Profile(second): %v", err)
	}
	secondCanonical, err := evidence.CanonicalSnapshot()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshot(second): %v", err)
	}
	if secondSnapshot.VendorID != IntelCPUIDVendorID ||
		secondProfile.Model == profile.Model ||
		secondProfile.TargetFeatures.Features[0] == TargetFeature("mutated") ||
		!bytes.Equal(secondCanonical, canonical) {
		t.Fatalf("caller mutation changed captured evidence receipt")
	}
}

func TestCaptureHostIntelCPUIDSnapshotReturnsDurableValidatedEvidence(t *testing.T) {
	snapshot, err := CaptureHostIntelCPUIDSnapshot()
	if err != nil {
		t.Skipf("current host has no validated Intel snapshot: %v", err)
	}
	raw, err := MarshalIntelCPUIDSnapshot(snapshot)
	if err != nil {
		t.Fatalf("MarshalIntelCPUIDSnapshot(captured): %v", err)
	}
	parsed, err := ParseIntelCPUIDSnapshot(raw)
	if err != nil {
		t.Fatalf("ParseIntelCPUIDSnapshot(captured): %v", err)
	}
	if parsed != snapshot {
		t.Fatalf("captured durable snapshot = %#v, want %#v", parsed, snapshot)
	}
}

func TestParseIntelHostEvidenceSnapshotRehydratesExactSealedReceipt(t *testing.T) {
	snapshot := IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	}
	raw, err := MarshalIntelCPUIDSnapshot(snapshot)
	if err != nil {
		t.Fatalf("MarshalIntelCPUIDSnapshot: %v", err)
	}
	evidence, err := ParseIntelHostEvidenceSnapshot(raw)
	if err != nil {
		t.Fatalf("ParseIntelHostEvidenceSnapshot: %v", err)
	}
	gotSnapshot, err := evidence.Snapshot()
	if err != nil || gotSnapshot != snapshot {
		t.Fatalf("rehydrated snapshot = %#v, %v", gotSnapshot, err)
	}
	fingerprint, err := evidence.CanonicalSnapshotSHA256()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshotSHA256: %v", err)
	}
	want := fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
	if fingerprint != want {
		t.Fatalf("rehydrated receipt fingerprint = %q, want %q", fingerprint, want)
	}
	if _, err := ParseIntelHostEvidenceSnapshot(append([]byte(" "), raw...)); err == nil {
		t.Fatal("ParseIntelHostEvidenceSnapshot accepted non-canonical bytes")
	}
}

func TestZeroCapturedIntelHostEvidenceFailsClosed(t *testing.T) {
	var evidence CapturedIntelHostEvidence
	if err := evidence.Validate(); err == nil {
		t.Fatal("zero captured Intel host evidence validated")
	}
	if _, err := evidence.Snapshot(); err == nil {
		t.Fatal("zero captured Intel host evidence returned a snapshot")
	}
	if _, err := evidence.Profile(); err == nil {
		t.Fatal("zero captured Intel host evidence returned a profile")
	}
	if _, err := evidence.CanonicalSnapshot(); err == nil {
		t.Fatal("zero captured Intel host evidence returned canonical bytes")
	}
	if _, err := evidence.CanonicalSnapshotSHA256(); err == nil {
		t.Fatal("zero captured Intel host evidence returned a fingerprint")
	}
}

func TestCapturedIntelHostEvidenceRejectsInternalSnapshotOrProfileDrift(t *testing.T) {
	evidence, err := CaptureHostIntelTargetEvidence()
	if err != nil {
		t.Skipf("current host has no validated Intel evidence: %v", err)
	}
	mutatedSnapshot := evidence
	mutatedSnapshot.snapshot.MaxBasicLeaf++
	if err := mutatedSnapshot.Validate(); err == nil {
		t.Fatal("captured Intel host evidence accepted snapshot drift")
	}
	mutatedProfile := evidence
	mutatedProfile.profile.Model++
	if err := mutatedProfile.Validate(); err == nil {
		t.Fatal("captured Intel host evidence accepted profile drift")
	}
}

func TestCapturedIntelHostEvidenceSealsRawBitsOutsideDerivedProfile(t *testing.T) {
	evidence, err := ResolveIntelHostEvidence(IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX: cpuidLeaf1SSE41 | cpuidLeaf1XSAVE |
			cpuidLeaf1OSXSAVE | cpuidLeaf1AVX,
		Leaf1EDX: cpuidLeaf1SSE2,
		Leaf7EBX: cpuidLeaf7AVX2,
		XCR0:     xcr0AVXState,
	})
	if err != nil {
		t.Fatalf("ResolveIntelHostEvidence: %v", err)
	}

	mutatedRawBit := evidence
	mutatedRawBit.snapshot.Leaf1ECX ^= 1 << 0
	if err := mutatedRawBit.Validate(); err == nil ||
		!strings.Contains(err.Error(), "exact raw snapshot fingerprint") {
		t.Fatalf("ignored raw CPUID bit drift error = %v", err)
	}

	mutatedFingerprint := evidence
	mutatedFingerprint.snapshotSHA256 = "sha256:mutated"
	if err := mutatedFingerprint.Validate(); err == nil ||
		!strings.Contains(err.Error(), "exact raw snapshot fingerprint") {
		t.Fatalf("raw snapshot fingerprint drift error = %v", err)
	}
}

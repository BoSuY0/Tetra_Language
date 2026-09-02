package buildnative

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildapi"
)

func TestLoadAndValidateIntelArtifactCompatibilitySealsExactThreeFiles(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	artifact := []byte("sealed-three-file-intel-handoff")
	if err := os.WriteFile(artifactPath, artifact, 0o755); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	if _, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		"linux-x64",
		testIntelAVX2CodegenVariant,
	); err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}
	evidence := mustArtifactManifestIntelAVX2Evidence(t)
	resolved, err := LoadAndResolveIntelNativeArtifactForCapturedHost(
		artifactPath,
		evidence,
	)
	if err != nil {
		t.Fatalf("LoadAndResolveIntelNativeArtifactForCapturedHost: %v", err)
	}
	receiptPath, err := WriteIntelArtifactCompatibilityReceiptForResolvedArtifact(
		artifactPath,
		resolved,
	)
	if err != nil {
		t.Fatalf("WriteIntelArtifactCompatibilityReceiptForResolvedArtifact: %v", err)
	}
	handoff, err := LoadAndValidateIntelArtifactCompatibilityForCapturedHost(
		artifactPath,
		evidence,
	)
	if err != nil {
		t.Fatalf("LoadAndValidateIntelArtifactCompatibilityForCapturedHost: %v", err)
	}
	if err := handoff.Validate(); err != nil {
		t.Fatalf("ValidatedIntelArtifactCompatibility.Validate: %v", err)
	}
	if handoff.ArtifactPath() != resolved.ArtifactPath() ||
		handoff.ManifestPath() != resolved.ManifestPath() ||
		handoff.ReceiptPath() != receiptPath {
		t.Fatalf(
			"three-file handoff paths = %q, %q, %q",
			handoff.ArtifactPath(),
			handoff.ManifestPath(),
			handoff.ReceiptPath(),
		)
	}
	got, err := handoff.ArtifactBytes()
	if err != nil || !bytes.Equal(got, artifact) {
		t.Fatalf("three-file handoff bytes = %q, %v", got, err)
	}
	got[0] ^= 0xff
	second, err := handoff.ArtifactBytes()
	if err != nil || !bytes.Equal(second, artifact) {
		t.Fatalf("three-file handoff copied bytes = %q, %v", second, err)
	}
	receipt, err := handoff.Receipt()
	if err != nil {
		t.Fatalf("ValidatedIntelArtifactCompatibility.Receipt: %v", err)
	}
	resolvedFromHandoff, err := handoff.ResolvedArtifact()
	if err != nil {
		t.Fatalf("ValidatedIntelArtifactCompatibility.ResolvedArtifact: %v", err)
	}
	if err := receipt.ValidateResolvedArtifact(resolvedFromHandoff); err != nil {
		t.Fatalf("three-file handoff receipt validation: %v", err)
	}
	receiptRaw, err := handoff.ReceiptBytes()
	if err != nil {
		t.Fatalf("ValidatedIntelArtifactCompatibility.ReceiptBytes: %v", err)
	}
	wantReceiptRaw, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatalf("read compatibility receipt: %v", err)
	}
	if !bytes.Equal(receiptRaw, wantReceiptRaw) {
		t.Fatalf("sealed receipt bytes differ from persisted canonical bytes")
	}
	wantReceiptDigest := canonicalPrefixedSHA256(wantReceiptRaw)
	receiptDigest, err := handoff.ReceiptSHA256()
	if err != nil || receiptDigest != wantReceiptDigest {
		t.Fatalf("sealed receipt digest = %q, %v; want %q", receiptDigest, err, wantReceiptDigest)
	}
	receiptRaw[0] ^= 0xff
	secondReceiptRaw, err := handoff.ReceiptBytes()
	if err != nil || !bytes.Equal(secondReceiptRaw, wantReceiptRaw) {
		t.Fatalf("three-file handoff copied receipt bytes = %q, %v", secondReceiptRaw, err)
	}
	if err := os.WriteFile(receiptPath, []byte("{}"), 0o644); err != nil {
		t.Fatalf("replace compatibility receipt path: %v", err)
	}
	if err := handoff.Validate(); err != nil {
		t.Fatalf("mutable receipt path changed sealed handoff: %v", err)
	}
	if got, err := handoff.ReceiptSHA256(); err != nil || got != wantReceiptDigest {
		t.Fatalf("sealed receipt digest after path mutation = %q, %v", got, err)
	}
	if _, err := LoadAndValidateIntelArtifactCompatibilityForCapturedHost(
		artifactPath,
		evidence,
	); err == nil {
		t.Fatalf("reloaded changed receipt unexpectedly validated")
	}
	if err := os.WriteFile(receiptPath, wantReceiptRaw, 0o644); err != nil {
		t.Fatalf("restore compatibility receipt path: %v", err)
	}

	if err := os.WriteFile(artifactPath, []byte("later-path-content"), 0o755); err != nil {
		t.Fatalf("replace artifact path: %v", err)
	}
	if err := handoff.Validate(); err != nil {
		t.Fatalf("mutable diagnostic path changed sealed handoff: %v", err)
	}
	if _, err := LoadAndValidateIntelArtifactCompatibilityForCapturedHost(
		artifactPath,
		evidence,
	); err == nil || !strings.Contains(err.Error(), "does not match manifest") {
		t.Fatalf("reloaded changed artifact error = %v", err)
	}
}

func TestLoadAndValidateIntelArtifactCompatibilityRejectsReceiptDrift(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	artifact := []byte("receipt-drift-intel-handoff")
	if err := os.WriteFile(artifactPath, artifact, 0o755); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	if _, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		"linux-x64",
		testIntelAVX2CodegenVariant,
	); err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}
	evidence := mustArtifactManifestIntelAVX2Evidence(t)
	resolved, err := LoadAndResolveIntelNativeArtifactForCapturedHost(
		artifactPath,
		evidence,
	)
	if err != nil {
		t.Fatalf("LoadAndResolveIntelNativeArtifactForCapturedHost: %v", err)
	}
	receipt, err := NewIntelArtifactCompatibilityReceipt(resolved)
	if err != nil {
		t.Fatalf("NewIntelArtifactCompatibilityReceipt: %v", err)
	}
	receipt.HostCPUIDSnapshotSHA256 = receipt.ArtifactSHA256
	raw, err := MarshalIntelArtifactCompatibilityReceipt(receipt)
	if err != nil {
		t.Fatalf("MarshalIntelArtifactCompatibilityReceipt(drift): %v", err)
	}
	receiptPath := IntelArtifactCompatibilityReceiptPath(resolved.ArtifactPath())
	if err := os.WriteFile(receiptPath, raw, 0o644); err != nil {
		t.Fatalf("write drifted receipt: %v", err)
	}
	if _, err := LoadAndValidateIntelArtifactCompatibilityForCapturedHost(
		artifactPath,
		evidence,
	); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("drifted receipt handoff error = %v", err)
	}
}

func TestValidatedIntelArtifactCompatibilityRejectsBuildStatsDrift(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	if err := os.WriteFile(artifactPath, []byte("stats-bound-intel-handoff"), 0o755); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	if _, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		"linux-x64",
		testIntelAVX2CodegenVariant,
	); err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}
	evidence := mustArtifactManifestIntelAVX2Evidence(t)
	resolved, err := LoadAndResolveIntelNativeArtifactForCapturedHost(
		artifactPath,
		evidence,
	)
	if err != nil {
		t.Fatalf("LoadAndResolveIntelNativeArtifactForCapturedHost: %v", err)
	}
	if _, err := WriteIntelArtifactCompatibilityReceiptForResolvedArtifact(
		artifactPath,
		resolved,
	); err != nil {
		t.Fatalf("WriteIntelArtifactCompatibilityReceiptForResolvedArtifact: %v", err)
	}
	handoff, err := LoadAndValidateIntelArtifactCompatibilityForCapturedHost(
		artifactPath,
		evidence,
	)
	if err != nil {
		t.Fatalf("LoadAndValidateIntelArtifactCompatibilityForCapturedHost: %v", err)
	}
	receipt, err := handoff.Receipt()
	if err != nil {
		t.Fatalf("ValidatedIntelArtifactCompatibility.Receipt: %v", err)
	}
	receiptDigest, err := handoff.ReceiptSHA256()
	if err != nil {
		t.Fatalf("ValidatedIntelArtifactCompatibility.ReceiptSHA256: %v", err)
	}
	valid := buildapi.BuildStats{
		CodegenCacheVariant:                     receipt.CodegenCacheVariant,
		NativeArtifactISARequirement:            receipt.ArtifactISARequirement,
		IntelArtifactCompatibilityReceiptPath:   handoff.ReceiptPath(),
		IntelArtifactCompatibilityReceiptSHA256: receiptDigest,
		IntelHostCPUIDSnapshotSHA256:            receipt.HostCPUIDSnapshotSHA256,
		NativeArtifactSHA256:                    receipt.ArtifactSHA256,
		NativeArtifactCodegenManifestPath:       handoff.ManifestPath(),
		CompilerVersion:                         receipt.CompilerVersion,
	}
	if err := handoff.ValidateBuildStats(&valid); err != nil {
		t.Fatalf("ValidatedIntelArtifactCompatibility.ValidateBuildStats: %v", err)
	}
	if err := handoff.ValidateBuildStats(nil); err == nil ||
		!strings.Contains(err.Error(), "nil") {
		t.Fatalf("nil BuildStats error = %v", err)
	}
	if err := handoff.ValidateBuildStats(&buildapi.BuildStats{}); err == nil {
		t.Fatalf("portable empty BuildStats unexpectedly matched Intel handoff")
	}

	tests := []struct {
		name   string
		mutate func(*buildapi.BuildStats)
	}{
		{"variant", func(stats *buildapi.BuildStats) { stats.CodegenCacheVariant = "drift" }},
		{"artifact ISA", func(stats *buildapi.BuildStats) {
			stats.NativeArtifactISARequirement = "drift"
		}},
		{"receipt path", func(stats *buildapi.BuildStats) {
			stats.IntelArtifactCompatibilityReceiptPath += ".drift"
		}},
		{"receipt digest", func(stats *buildapi.BuildStats) {
			stats.IntelArtifactCompatibilityReceiptSHA256 = receipt.ArtifactSHA256
		}},
		{"host digest", func(stats *buildapi.BuildStats) {
			stats.IntelHostCPUIDSnapshotSHA256 = receipt.ArtifactSHA256
		}},
		{"artifact digest", func(stats *buildapi.BuildStats) {
			stats.NativeArtifactSHA256 = receipt.HostCPUIDSnapshotSHA256
		}},
		{"manifest path", func(stats *buildapi.BuildStats) {
			stats.NativeArtifactCodegenManifestPath += ".drift"
		}},
		{"compiler version", func(stats *buildapi.BuildStats) { stats.CompilerVersion += "-drift" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			drifted := valid
			test.mutate(&drifted)
			if err := handoff.ValidateBuildStats(&drifted); err == nil ||
				!strings.Contains(err.Error(), "BuildStats") {
				t.Fatalf("drifted BuildStats error = %v", err)
			}
		})
	}
}

func TestCurrentHostIntelArtifactCompatibilityUsesOneFreshReceipt(t *testing.T) {
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		t.Skipf("current host has no validated Intel receipt: %v", err)
	}
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	artifact := []byte("current-host-three-file-intel-handoff")
	if err := os.WriteFile(artifactPath, artifact, 0o755); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	if _, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		"linux-x64",
		"x64-target-features-v1|intel_cpuid|sse2",
	); err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}
	resolved, err := LoadAndResolveIntelNativeArtifactForCapturedHost(
		artifactPath,
		evidence,
	)
	if err != nil {
		t.Fatalf("LoadAndResolveIntelNativeArtifactForCapturedHost: %v", err)
	}
	if _, err := WriteIntelArtifactCompatibilityReceiptForResolvedArtifact(
		artifactPath,
		resolved,
	); err != nil {
		t.Fatalf("WriteIntelArtifactCompatibilityReceiptForResolvedArtifact: %v", err)
	}
	handoff, err := LoadAndValidateIntelArtifactCompatibilityForCurrentHost(
		artifactPath,
	)
	if err != nil {
		t.Fatalf("LoadAndValidateIntelArtifactCompatibilityForCurrentHost: %v", err)
	}
	gotEvidence, err := handoff.HostEvidence()
	if err != nil {
		t.Fatalf("ValidatedIntelArtifactCompatibility.HostEvidence: %v", err)
	}
	wantFingerprint, err := gotEvidence.CanonicalSnapshotSHA256()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshotSHA256: %v", err)
	}
	gotFingerprint, err := handoff.HostSnapshotSHA256()
	if err != nil || gotFingerprint != wantFingerprint {
		t.Fatalf("current-host three-file receipt = %q, %v", gotFingerprint, err)
	}
}

func TestIntelArtifactCompatibilityRehydratesDurableHostSnapshot(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	artifact := []byte("durable-host-snapshot-intel-handoff")
	if err := os.WriteFile(artifactPath, artifact, 0o755); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	if _, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		"linux-x64",
		testIntelAVX2CodegenVariant,
	); err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}
	evidence := mustArtifactManifestIntelAVX2Evidence(t)
	hostSnapshot, err := evidence.CanonicalSnapshot()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshot: %v", err)
	}
	resolved, err := LoadAndResolveIntelNativeArtifactForCapturedHost(
		artifactPath,
		evidence,
	)
	if err != nil {
		t.Fatalf("LoadAndResolveIntelNativeArtifactForCapturedHost: %v", err)
	}
	if _, err := WriteIntelArtifactCompatibilityReceiptForResolvedArtifact(
		artifactPath,
		resolved,
	); err != nil {
		t.Fatalf("WriteIntelArtifactCompatibilityReceiptForResolvedArtifact: %v", err)
	}
	handoff, err := LoadAndValidateIntelArtifactCompatibilityForHostSnapshot(
		artifactPath,
		hostSnapshot,
	)
	if err != nil {
		t.Fatalf("LoadAndValidateIntelArtifactCompatibilityForHostSnapshot: %v", err)
	}
	manifest, err := handoff.Manifest()
	if err != nil {
		t.Fatalf("ValidatedIntelArtifactCompatibility.Manifest: %v", err)
	}
	receipt, err := handoff.Receipt()
	if err != nil {
		t.Fatalf("ValidatedIntelArtifactCompatibility.Receipt: %v", err)
	}
	memoryHandoff, err := ValidateIntelArtifactCompatibilityForHostSnapshot(
		receipt,
		manifest,
		artifact,
		hostSnapshot,
	)
	if err != nil {
		t.Fatalf("ValidateIntelArtifactCompatibilityForHostSnapshot: %v", err)
	}
	if memoryHandoff.ReceiptPath() != "" {
		t.Fatalf("in-memory receipt path = %q", memoryHandoff.ReceiptPath())
	}

	snapshotPath := filepath.Join(dir, "host.tcpuid.json")
	if err := os.WriteFile(snapshotPath, hostSnapshot, 0o600); err != nil {
		t.Fatalf("write host snapshot: %v", err)
	}
	if _, err := LoadAndValidateIntelArtifactCompatibilityForHostSnapshotFile(
		artifactPath,
		snapshotPath,
	); err != nil {
		t.Fatalf("LoadAndValidateIntelArtifactCompatibilityForHostSnapshotFile: %v", err)
	}

	otherSnapshot := x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906eb,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	}
	otherRaw, err := x64.MarshalIntelCPUIDSnapshot(otherSnapshot)
	if err != nil {
		t.Fatalf("MarshalIntelCPUIDSnapshot(other): %v", err)
	}
	if _, err := LoadAndValidateIntelArtifactCompatibilityForHostSnapshot(
		artifactPath,
		otherRaw,
	); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("different durable snapshot compatibility error = %v", err)
	}
	if _, err := LoadAndValidateIntelArtifactCompatibilityForHostSnapshot(
		artifactPath,
		append([]byte(" "), hostSnapshot...),
	); err == nil || !strings.Contains(err.Error(), "not canonical") {
		t.Fatalf("non-canonical durable snapshot error = %v", err)
	}

	symlinkPath := filepath.Join(dir, "host-link.tcpuid.json")
	if err := os.Symlink(snapshotPath, symlinkPath); err == nil {
		if _, err := LoadAndValidateIntelArtifactCompatibilityForHostSnapshotFile(
			artifactPath,
			symlinkPath,
		); err == nil || !strings.Contains(err.Error(), "symbolic link") {
			t.Fatalf("symlink durable snapshot error = %v", err)
		}
	}
}

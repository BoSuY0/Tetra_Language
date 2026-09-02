package buildnative

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
)

const testIntelAVX2CodegenVariant = "x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1"

const testIntelAVX512FCodegenVariant = "x64-target-features-v1|intel_cpuid|avx2,avx512f,sse2,sse4.1"

func TestResolveIntelNativeArtifactForCapturedHostIsSelfDescribing(t *testing.T) {
	artifact := []byte("self-describing-intel-artifact")
	manifest, err := NewNativeArtifactCodegenManifest(
		"linux-x64",
		testIntelAVX2CodegenVariant,
		artifact,
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifest: %v", err)
	}
	evidence := mustArtifactManifestIntelAVX2Evidence(t)
	resolved, err := ResolveIntelNativeArtifactForCapturedHost(
		manifest,
		artifact,
		evidence,
	)
	if err != nil {
		t.Fatalf("ResolveIntelNativeArtifactForCapturedHost: %v", err)
	}
	if err := resolved.Validate(); err != nil {
		t.Fatalf("ResolvedIntelNativeArtifact.Validate: %v", err)
	}
	requiredTier, err := nativeArtifactRequiredIntelISATier(manifest)
	if err != nil || requiredTier != x64.IntelISATierAVX2 {
		t.Fatalf("resolved required tier = %q, %v", requiredTier, err)
	}
	wantFingerprint, err := evidence.CanonicalSnapshotSHA256()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshotSHA256: %v", err)
	}
	gotFingerprint, err := resolved.HostSnapshotSHA256()
	if err != nil || gotFingerprint != wantFingerprint {
		t.Fatalf("resolved receipt fingerprint = %q, %v", gotFingerprint, err)
	}
	gotArtifact, err := resolved.ArtifactBytes()
	if err != nil {
		t.Fatalf("ResolvedIntelNativeArtifact.ArtifactBytes: %v", err)
	}
	gotArtifact[0] ^= 0xff
	secondArtifact, err := resolved.ArtifactBytes()
	if err != nil || !bytes.Equal(secondArtifact, artifact) {
		t.Fatalf("resolved artifact copy = %q, %v", secondArtifact, err)
	}
	gotManifest, err := resolved.Manifest()
	if err != nil || gotManifest != manifest {
		t.Fatalf("resolved manifest = %#v, %v", gotManifest, err)
	}

	mutated := resolved.(*resolvedIntelNativeArtifact)
	mutated.artifact[0] ^= 0xff
	if err := mutated.Validate(); err == nil ||
		!strings.Contains(err.Error(), "does not match manifest") {
		t.Fatalf("mutated resolved artifact validation error = %v", err)
	}
}

func TestResolveIntelNativeArtifactForCapturedHostRejectsUnsafeRequirements(t *testing.T) {
	artifact := []byte("persisted-intel-artifact")
	avx2Manifest, err := NewNativeArtifactCodegenManifest(
		"linux-x64",
		testIntelAVX2CodegenVariant,
		artifact,
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifest(AVX2): %v", err)
	}
	tampered := append([]byte(nil), artifact...)
	tampered[0] ^= 0xff
	if _, err := ResolveIntelNativeArtifactForCapturedHost(
		avx2Manifest,
		tampered,
		mustArtifactManifestIntelAVX2Evidence(t),
	); err == nil || !strings.Contains(err.Error(), "does not match manifest") {
		t.Fatalf("tampered self-describing artifact error = %v", err)
	}

	portableManifest, err := NewNativeArtifactCodegenManifest(
		"linux-x64",
		"x64-target-features-v1|portable_baseline|sse2",
		artifact,
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifest(portable): %v", err)
	}
	if _, err := ResolveIntelNativeArtifactForCapturedHost(
		portableManifest,
		artifact,
		mustArtifactManifestIntelAVX2Evidence(t),
	); err == nil || !strings.Contains(err.Error(), "canonical supported ISA tier") {
		t.Fatalf("portable variant Intel resolver error = %v", err)
	}

	baselineEvidence, err := x64.ResolveIntelHostEvidence(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 1,
		Leaf1EAX:     0x000506e3,
		Leaf1EDX:     1 << 26,
	})
	if err != nil {
		t.Fatalf("ResolveIntelHostEvidence(baseline): %v", err)
	}
	if _, err := ResolveIntelNativeArtifactForCapturedHost(
		avx2Manifest,
		artifact,
		baselineEvidence,
	); err == nil || !strings.Contains(err.Error(), "exceeds host tier") {
		t.Fatalf("under-tier self-describing artifact error = %v", err)
	}
}

func TestResolveIntelNativeArtifactRejectsCrossTargetIntelVariantClaims(t *testing.T) {
	artifact := []byte("cross-target-intel-artifact")
	if _, err := NewNativeArtifactCodegenManifest(
		"linux-x86",
		testIntelAVX2CodegenVariant,
		artifact,
	); err == nil || !strings.Contains(
		err.Error(),
		"requires a 64-bit x64 register target",
	) {
		t.Fatalf("cross-target Intel manifest construction error = %v", err)
	}
	manifest, err := NewNativeArtifactCodegenManifest(
		"linux-x64",
		testIntelAVX2CodegenVariant,
		artifact,
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifest: %v", err)
	}
	manifest.TargetTriple = "linux-x86"
	if _, err := ResolveIntelNativeArtifactForCapturedHost(
		manifest,
		artifact,
		mustArtifactManifestIntelAVX2Evidence(t),
	); err == nil || !strings.Contains(
		err.Error(),
		"requires a 64-bit x64 register target",
	) {
		t.Fatalf("cross-target Intel artifact error = %v", err)
	}
}

func TestResolveIntelNativeArtifactForCapturedHostRequiresExactAVX512FTier(t *testing.T) {
	artifact := []byte("self-describing-intel-avx512f-artifact")
	manifest, err := NewNativeArtifactCodegenManifest(
		"linux-x64",
		testIntelAVX512FCodegenVariant,
		artifact,
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifest(AVX-512F): %v", err)
	}
	resolved, err := ResolveIntelNativeArtifactForCapturedHost(
		manifest,
		artifact,
		mustArtifactManifestIntelAVX512FEvidence(t),
	)
	if err != nil {
		t.Fatalf("ResolveIntelNativeArtifactForCapturedHost(AVX-512F): %v", err)
	}
	if err := resolved.Validate(); err != nil {
		t.Fatalf("resolved AVX-512F artifact validation: %v", err)
	}
	requiredTier, err := nativeArtifactRequiredIntelISATier(manifest)
	if err != nil || requiredTier != x64.IntelISATierAVX512F {
		t.Fatalf("resolved AVX-512F required tier = %q, %v", requiredTier, err)
	}
	if _, err := ResolveIntelNativeArtifactForCapturedHost(
		manifest,
		artifact,
		mustArtifactManifestIntelAVX2Evidence(t),
	); err == nil || !strings.Contains(err.Error(), "exceeds host tier") {
		t.Fatalf("AVX2 host accepted AVX-512F artifact: %v", err)
	}
}

func TestResolveIntelNativeArtifactUsesExactRequirementAndOpaqueFallback(t *testing.T) {
	artifact := []byte("exact-requirement-resolved-artifact")
	exactAVX2, err := NewNativeArtifactCodegenManifestWithISARequirement(
		"linux-x64",
		testIntelAVX512FCodegenVariant,
		"intel_avx2",
		artifact,
	)
	if err != nil {
		t.Fatalf("exact AVX2 manifest under AVX-512F variant: %v", err)
	}
	avx2Evidence := mustArtifactManifestIntelAVX2Evidence(t)
	resolved, err := ResolveIntelNativeArtifactForCapturedHost(
		exactAVX2,
		artifact,
		avx2Evidence,
	)
	if err != nil {
		t.Fatalf("AVX2 host rejected exact AVX2 resolved artifact: %v", err)
	}
	if err := resolved.Validate(); err != nil {
		t.Fatalf("exact AVX2 resolved artifact validation: %v", err)
	}
	gotEvidence, err := resolved.HostEvidence()
	if err != nil {
		t.Fatalf("ResolvedIntelNativeArtifact.HostEvidence: %v", err)
	}
	wantFingerprint, err := avx2Evidence.CanonicalSnapshotSHA256()
	if err != nil {
		t.Fatalf("AVX2 evidence fingerprint: %v", err)
	}
	gotFingerprint, err := gotEvidence.CanonicalSnapshotSHA256()
	if err != nil || gotFingerprint != wantFingerprint {
		t.Fatalf("resolved exact-host fingerprint = %q, %v", gotFingerprint, err)
	}

	opaque, err := NewNativeArtifactCodegenManifest(
		"linux-x64",
		testIntelAVX512FCodegenVariant,
		artifact,
	)
	if err != nil {
		t.Fatalf("opaque AVX-512F manifest: %v", err)
	}
	if _, err := ResolveIntelNativeArtifactForCapturedHost(
		opaque,
		artifact,
		avx2Evidence,
	); err == nil || !strings.Contains(err.Error(), "exceeds host tier") {
		t.Fatalf("AVX2 host accepted opaque AVX-512F resolved artifact: %v", err)
	}
}

func TestLoadAndResolveIntelNativeArtifactForCapturedHostUsesExactSibling(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	artifact := []byte("file-backed-self-describing-intel-artifact")
	if err := os.WriteFile(artifactPath, artifact, 0o755); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	manifestPath, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		"linux-x64",
		testIntelAVX2CodegenVariant,
	)
	if err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}
	resolved, err := LoadAndResolveIntelNativeArtifactForCapturedHost(
		artifactPath,
		mustArtifactManifestIntelAVX2Evidence(t),
	)
	if err != nil {
		t.Fatalf("LoadAndResolveIntelNativeArtifactForCapturedHost: %v", err)
	}
	absoluteArtifactPath, err := filepath.Abs(artifactPath)
	if err != nil {
		t.Fatalf("filepath.Abs: %v", err)
	}
	if resolved.ArtifactPath() != absoluteArtifactPath ||
		resolved.ManifestPath() != manifestPath {
		t.Fatalf(
			"resolved paths = %q, %q",
			resolved.ArtifactPath(),
			resolved.ManifestPath(),
		)
	}
	got, err := resolved.ArtifactBytes()
	if err != nil || !bytes.Equal(got, artifact) {
		t.Fatalf("resolved file bytes = %q, %v", got, err)
	}

	if err := os.Remove(manifestPath); err != nil {
		t.Fatalf("remove exact sibling: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "other.tcodegen.json"),
		[]byte("{}"),
		0o644,
	); err != nil {
		t.Fatalf("write unrelated manifest: %v", err)
	}
	if _, err := LoadAndResolveIntelNativeArtifactForCapturedHost(
		artifactPath,
		mustArtifactManifestIntelAVX2Evidence(t),
	); err == nil || !strings.Contains(err.Error(), "sibling manifest") {
		t.Fatalf("missing exact sibling resolver error = %v", err)
	}
}

func TestCurrentHostSelfDescribingIntelArtifactResolutionCapturesOneReceipt(t *testing.T) {
	artifact := []byte("current-host-self-describing-intel-artifact")
	manifest, err := NewNativeArtifactCodegenManifest(
		"linux-x64",
		"x64-target-features-v1|intel_cpuid|sse2",
		artifact,
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifest: %v", err)
	}
	resolved, err := ResolveIntelNativeArtifactForCurrentHost(manifest, artifact)
	if err != nil {
		t.Skipf("current host has no validated Intel receipt: %v", err)
	}
	evidence, err := resolved.HostEvidence()
	if err != nil {
		t.Fatalf("ResolvedIntelNativeArtifact.HostEvidence: %v", err)
	}
	wantFingerprint, err := evidence.CanonicalSnapshotSHA256()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshotSHA256: %v", err)
	}
	gotFingerprint, err := resolved.HostSnapshotSHA256()
	if err != nil || gotFingerprint != wantFingerprint {
		t.Fatalf("current-host resolved receipt = %q, %v", gotFingerprint, err)
	}

	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	if err := os.WriteFile(artifactPath, artifact, 0o755); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	if _, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		manifest.TargetTriple,
		manifest.CodegenCacheVariant,
	); err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}
	fileResolved, err := LoadAndResolveIntelNativeArtifactForCurrentHost(artifactPath)
	if err != nil {
		t.Fatalf("LoadAndResolveIntelNativeArtifactForCurrentHost: %v", err)
	}
	fileBytes, err := fileResolved.ArtifactBytes()
	if err != nil || !bytes.Equal(fileBytes, artifact) {
		t.Fatalf("current-host resolved file bytes = %q, %v", fileBytes, err)
	}
}

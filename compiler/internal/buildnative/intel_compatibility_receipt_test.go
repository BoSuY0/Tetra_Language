package buildnative

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
)

func TestIntelArtifactCompatibilityReceiptRoundTripBindsResolvedEvidence(t *testing.T) {
	artifact := []byte("intel-compatibility-receipt-artifact")
	resolved := mustResolvedIntelAVX2Artifact(t, artifact, 0x000906ea)
	receipt, err := NewIntelArtifactCompatibilityReceipt(resolved)
	if err != nil {
		t.Fatalf("NewIntelArtifactCompatibilityReceipt: %v", err)
	}
	if receipt.SchemaVersion != IntelArtifactCompatibilityReceiptSchemaV2 ||
		receipt.ArtifactManifestSchemaVersion != NativeArtifactCodegenManifestSchemaV2 ||
		receipt.ArtifactISARequirement != x64.EmittedISARequirementIntelAVX2.String() {
		t.Fatalf("compatibility receipt schema/ISA requirement = %#v", receipt)
	}
	if err := receipt.ValidateResolvedArtifact(resolved); err != nil {
		t.Fatalf("IntelArtifactCompatibilityReceipt.ValidateResolvedArtifact: %v", err)
	}
	raw, err := MarshalIntelArtifactCompatibilityReceipt(receipt)
	if err != nil {
		t.Fatalf("MarshalIntelArtifactCompatibilityReceipt: %v", err)
	}
	parsed, err := ParseIntelArtifactCompatibilityReceipt(raw)
	if err != nil {
		t.Fatalf("ParseIntelArtifactCompatibilityReceipt: %v", err)
	}
	if parsed != receipt {
		t.Fatalf("compatibility receipt round trip = %#v, want %#v", parsed, receipt)
	}

	otherHostResolved := mustResolvedIntelAVX2Artifact(t, artifact, 0x000906eb)
	if err := receipt.ValidateResolvedArtifact(otherHostResolved); err == nil ||
		!strings.Contains(err.Error(), "does not match") {
		t.Fatalf("different-host compatibility receipt error = %v", err)
	}
	mutated := receipt
	mutated.ArtifactManifestSHA256 = receipt.HostCPUIDSnapshotSHA256
	if err := mutated.ValidateResolvedArtifact(resolved); err == nil ||
		!strings.Contains(err.Error(), "does not match") {
		t.Fatalf("mutated compatibility receipt error = %v", err)
	}
	mutated = receipt
	mutated.ArtifactISARequirement = NativeArtifactISARequirementOpaque
	if err := mutated.ValidateResolvedArtifact(resolved); err == nil ||
		!strings.Contains(err.Error(), "does not match") {
		t.Fatalf("mutated artifact ISA requirement error = %v", err)
	}
	mutated = receipt
	mutated.ArtifactISARequirement = "intel_avx512f"
	if _, err := MarshalIntelArtifactCompatibilityReceipt(mutated); err == nil ||
		!strings.Contains(err.Error(), "exceeds codegen variant tier") {
		t.Fatalf("above-variant artifact ISA requirement error = %v", err)
	}
	mutated = receipt
	mutated.CodegenCacheVariant = "x64-target-features-v1|portable_baseline|sse2"
	if _, err := MarshalIntelArtifactCompatibilityReceipt(mutated); err == nil ||
		!strings.Contains(err.Error(), "canonical supported ISA tier") {
		t.Fatalf("portable compatibility receipt error = %v", err)
	}
	mutated = receipt
	mutated.TargetTriple = "linux-x86"
	if _, err := MarshalIntelArtifactCompatibilityReceipt(mutated); err == nil ||
		!strings.Contains(err.Error(), "requires a 64-bit x64 register target") {
		t.Fatalf("x86 compatibility receipt error = %v", err)
	}
}

func TestIntelArtifactCompatibilityReceiptParserRejectsUnsafeDrift(t *testing.T) {
	receipt, err := NewIntelArtifactCompatibilityReceipt(
		mustResolvedIntelAVX2Artifact(t, []byte("parser-artifact"), 0x000906ea),
	)
	if err != nil {
		t.Fatalf("NewIntelArtifactCompatibilityReceipt: %v", err)
	}
	raw, err := MarshalIntelArtifactCompatibilityReceipt(receipt)
	if err != nil {
		t.Fatalf("MarshalIntelArtifactCompatibilityReceipt: %v", err)
	}
	duplicate := bytes.Replace(
		raw,
		[]byte(`"schema_version":`),
		[]byte(`"schema_version":"duplicate","schema_version":`),
		1,
	)
	unknown := bytes.Replace(raw, []byte(`{`), []byte(`{"unknown":true,`), 1)
	pretty := append([]byte(" \n"), raw...)
	legacySchema := bytes.Replace(
		raw,
		[]byte(IntelArtifactCompatibilityReceiptSchemaV2),
		[]byte("tetra.intel_artifact_compatibility.v1"),
		1,
	)
	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{name: "empty", raw: nil},
		{name: "oversized", raw: bytes.Repeat([]byte("x"), 4097)},
		{name: "duplicate", raw: duplicate},
		{name: "unknown", raw: unknown},
		{name: "noncanonical", raw: pretty},
		{name: "legacy schema", raw: legacySchema},
		{name: "trailing", raw: append(append([]byte(nil), raw...), []byte(`{}`)...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseIntelArtifactCompatibilityReceipt(tc.raw); err == nil {
				t.Fatalf("parser accepted %s receipt", tc.name)
			}
		})
	}
}

func TestIntelArtifactCompatibilityReceiptPreservesLowerExactRequirement(t *testing.T) {
	artifact := []byte("lower-exact-requirement-receipt")
	manifest, err := NewNativeArtifactCodegenManifestWithISARequirement(
		"linux-x64",
		testIntelAVX512FCodegenVariant,
		"intel_avx2",
		artifact,
	)
	if err != nil {
		t.Fatalf("exact AVX2 manifest under AVX-512F variant: %v", err)
	}
	resolved, err := ResolveIntelNativeArtifactForCapturedHost(
		manifest,
		artifact,
		mustArtifactManifestIntelAVX2Evidence(t),
	)
	if err != nil {
		t.Fatalf("ResolveIntelNativeArtifactForCapturedHost: %v", err)
	}
	receipt, err := NewIntelArtifactCompatibilityReceipt(resolved)
	if err != nil {
		t.Fatalf("NewIntelArtifactCompatibilityReceipt: %v", err)
	}
	if receipt.CodegenCacheVariant != testIntelAVX512FCodegenVariant ||
		receipt.ArtifactISARequirement != "intel_avx2" {
		t.Fatalf("lower-exact compatibility receipt = %#v", receipt)
	}
	if err := receipt.ValidateResolvedArtifact(resolved); err != nil {
		t.Fatalf("lower-exact compatibility receipt validation: %v", err)
	}
}

func TestWriteIntelArtifactCompatibilityReceiptUsesExactResolvedFiles(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	artifact := []byte("file-backed-intel-compatibility-receipt")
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
	resolved, err := LoadAndResolveIntelNativeArtifactForCapturedHost(
		artifactPath,
		mustArtifactManifestIntelAVX2Evidence(t),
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
	absoluteArtifactPath, err := filepath.Abs(artifactPath)
	if err != nil {
		t.Fatalf("filepath.Abs: %v", err)
	}
	if receiptPath != IntelArtifactCompatibilityReceiptPath(absoluteArtifactPath) {
		t.Fatalf("compatibility receipt path = %q", receiptPath)
	}
	receipt, err := ReadIntelArtifactCompatibilityReceiptFile(receiptPath)
	if err != nil {
		t.Fatalf("ReadIntelArtifactCompatibilityReceiptFile: %v", err)
	}
	if err := receipt.ValidateResolvedArtifact(resolved); err != nil {
		t.Fatalf("persisted compatibility receipt validation: %v", err)
	}

	if err := os.WriteFile(artifactPath, []byte("changed"), 0o755); err != nil {
		t.Fatalf("replace artifact: %v", err)
	}
	if _, err := WriteIntelArtifactCompatibilityReceiptForResolvedArtifact(
		artifactPath,
		resolved,
	); err == nil || !strings.Contains(err.Error(), "do not match resolved artifact") {
		t.Fatalf("changed artifact compatibility receipt error = %v", err)
	}
}

func mustResolvedIntelAVX2Artifact(
	t *testing.T,
	artifact []byte,
	signature uint32,
) ResolvedIntelNativeArtifact {
	t.Helper()
	manifest, err := NewNativeArtifactCodegenManifestWithISARequirement(
		"linux-x64",
		testIntelAVX2CodegenVariant,
		"intel_avx2",
		artifact,
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifest: %v", err)
	}
	evidence, err := x64.ResolveIntelHostEvidence(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     signature,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	})
	if err != nil {
		t.Fatalf("ResolveIntelHostEvidence: %v", err)
	}
	resolved, err := ResolveIntelNativeArtifactForCapturedHost(
		manifest,
		artifact,
		evidence,
	)
	if err != nil {
		t.Fatalf("ResolveIntelNativeArtifactForCapturedHost: %v", err)
	}
	return resolved
}

package buildnative

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/format/tobj"
)

func TestNativeArtifactCodegenManifestRoundTripAndIntelHostValidation(t *testing.T) {
	artifact := []byte("ELF-test-artifact")
	evidence := mustArtifactManifestIntelAVX2Evidence(t)
	profile, err := evidence.Profile()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.Profile: %v", err)
	}
	selection, err := IntelCodegenSelectionForProfile(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		profile,
		x64.IntelISATierAVX2,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForProfile: %v", err)
	}
	bound, err := IntelCodegenSelectionForCapturedHost(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		evidence,
		x64.IntelISATierAVX2,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForCapturedHost: %v", err)
	}
	manifest, err := NewNativeArtifactCodegenManifest(
		selection.TargetTriple(),
		selection.CacheDiscriminator(),
		artifact,
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifest: %v", err)
	}
	if manifest.SchemaVersion != NativeArtifactCodegenManifestSchemaV2 ||
		manifest.ArtifactISARequirement != NativeArtifactISARequirementOpaque {
		t.Fatalf("manifest schema/ISA requirement = %#v", manifest)
	}
	raw, err := MarshalNativeArtifactCodegenManifest(manifest)
	if err != nil {
		t.Fatalf("MarshalNativeArtifactCodegenManifest: %v", err)
	}
	parsed, err := ParseNativeArtifactCodegenManifest(raw)
	if err != nil {
		t.Fatalf("ParseNativeArtifactCodegenManifest: %v", err)
	}
	if parsed != manifest {
		t.Fatalf("manifest round trip = %#v, want %#v", parsed, manifest)
	}
	if err := selection.ValidateNativeArtifactManifestForIntelHost(
		parsed,
		artifact,
		profile,
	); err != nil {
		t.Fatalf("ValidateNativeArtifactManifestForIntelHost: %v", err)
	}
	if err := selection.ValidateNativeArtifactManifestForCapturedIntelHost(
		parsed,
		artifact,
		evidence,
	); err != nil {
		t.Fatalf("ValidateNativeArtifactManifestForCapturedIntelHost: %v", err)
	}
	if err := bound.ValidateNativeArtifactManifest(parsed, artifact); err != nil {
		t.Fatalf("BoundIntelCodegenSelection.ValidateNativeArtifactManifest: %v", err)
	}
	if err := selection.ValidateNativeArtifactManifestForCapturedIntelHost(
		parsed,
		artifact,
		x64.CapturedIntelHostEvidence{},
	); err == nil {
		t.Fatal("captured-host manifest validation accepted a zero receipt")
	}
	wrongCompiler := parsed
	wrongCompiler.CompilerVersion += "-different"
	if err := selection.ValidateNativeArtifactManifestForIntelHost(
		wrongCompiler,
		artifact,
		profile,
	); err == nil || !strings.Contains(err.Error(), "does not match current compiler") {
		t.Fatalf("wrong-compiler artifact validation error = %v", err)
	}

	tamperedArtifact := append([]byte(nil), artifact...)
	tamperedArtifact[0] ^= 0xff
	if err := selection.ValidateNativeArtifactManifestForIntelHost(
		parsed,
		tamperedArtifact,
		profile,
	); err == nil || !strings.Contains(err.Error(), "does not match manifest") {
		t.Fatalf("tampered artifact validation error = %v", err)
	}

	wrongTarget := parsed
	wrongTarget.TargetTriple = "windows-x64"
	if err := selection.ValidateNativeArtifactManifestForIntelHost(
		wrongTarget,
		artifact,
		profile,
	); err == nil || !strings.Contains(err.Error(), "does not match selection target") {
		t.Fatalf("wrong-target artifact validation error = %v", err)
	}
}

func TestNativeArtifactCodegenManifestBindsExactISARequirement(t *testing.T) {
	artifact := []byte("exact-ISA-artifact")
	manifest, err := NewNativeArtifactCodegenManifestWithISARequirement(
		"linux-x64",
		testIntelAVX2CodegenVariant,
		tobj.EmittedISARequirementIntelAVX2,
		artifact,
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifestWithISARequirement: %v", err)
	}
	if manifest.ArtifactISARequirement != tobj.EmittedISARequirementIntelAVX2 {
		t.Fatalf("artifact ISA requirement = %q", manifest.ArtifactISARequirement)
	}
	raw, err := MarshalNativeArtifactCodegenManifest(manifest)
	if err != nil {
		t.Fatalf("MarshalNativeArtifactCodegenManifest: %v", err)
	}
	parsed, err := ParseNativeArtifactCodegenManifest(raw)
	if err != nil {
		t.Fatalf("ParseNativeArtifactCodegenManifest: %v", err)
	}
	if parsed != manifest {
		t.Fatalf("manifest round trip = %#v, want %#v", parsed, manifest)
	}

	_, err = NewNativeArtifactCodegenManifestWithISARequirement(
		"linux-x64",
		testIntelAVX2CodegenVariant,
		tobj.EmittedISARequirementIntelAVX512F,
		artifact,
	)
	if err == nil || !strings.Contains(err.Error(), "exceeds codegen variant tier") {
		t.Fatalf("above-variant artifact ISA error = %v", err)
	}
	_, err = NewNativeArtifactCodegenManifestWithISARequirement(
		"linux-x64",
		testIntelAVX2CodegenVariant,
		"",
		artifact,
	)
	if err == nil || !strings.Contains(err.Error(), "unsupported emitted ISA requirement") {
		t.Fatalf("empty artifact ISA error = %v", err)
	}
}

func TestNativeArtifactManifestHostGuardUsesExactRequirementAndOpaqueFallback(t *testing.T) {
	artifact := []byte("exact-host-tier-artifact")
	avx512Profile, err := mustArtifactManifestIntelAVX512FEvidence(t).Profile()
	if err != nil {
		t.Fatalf("AVX-512F evidence profile: %v", err)
	}
	selection, err := IntelCodegenSelectionForProfile(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		avx512Profile,
		x64.IntelISATierAVX512F,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForProfile(AVX-512F): %v", err)
	}
	avx2Profile, err := mustArtifactManifestIntelAVX2Evidence(t).Profile()
	if err != nil {
		t.Fatalf("AVX2 evidence profile: %v", err)
	}
	baselineProfile, err := x64.ResolveIntelTargetProfile(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 1,
		Leaf1EAX:     0x000306a9,
		Leaf1EDX:     1 << 26,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile(baseline): %v", err)
	}

	exactAVX2, err := NewNativeArtifactCodegenManifestWithISARequirement(
		"linux-x64",
		selection.CacheDiscriminator(),
		tobj.EmittedISARequirementIntelAVX2,
		artifact,
	)
	if err != nil {
		t.Fatalf("exact AVX2 manifest: %v", err)
	}
	if err := selection.ValidateNativeArtifactManifestForIntelHost(
		exactAVX2,
		artifact,
		avx2Profile,
	); err != nil {
		t.Fatalf("AVX2 host rejected exact AVX2 artifact under AVX-512F variant: %v", err)
	}
	required, err := nativeArtifactRequiredIntelISATier(exactAVX2)
	if err != nil || required != x64.IntelISATierAVX2 {
		t.Fatalf("exact AVX2 required tier = %q, %v", required, err)
	}

	exactPortable, err := NewNativeArtifactCodegenManifestWithISARequirement(
		"linux-x64",
		selection.CacheDiscriminator(),
		tobj.EmittedISARequirementPortable,
		artifact,
	)
	if err != nil {
		t.Fatalf("exact portable manifest: %v", err)
	}
	if err := selection.ValidateNativeArtifactManifestForIntelHost(
		exactPortable,
		artifact,
		baselineProfile,
	); err != nil {
		t.Fatalf("baseline Intel host rejected exact portable artifact: %v", err)
	}

	opaque, err := NewNativeArtifactCodegenManifest(
		"linux-x64",
		selection.CacheDiscriminator(),
		artifact,
	)
	if err != nil {
		t.Fatalf("opaque manifest: %v", err)
	}
	if err := selection.ValidateNativeArtifactManifestForIntelHost(
		opaque,
		artifact,
		avx2Profile,
	); err == nil || !strings.Contains(err.Error(), "does not support") {
		t.Fatalf("AVX2 host accepted opaque AVX-512F-variant artifact: %v", err)
	}
	required, err = nativeArtifactRequiredIntelISATier(opaque)
	if err != nil || required != x64.IntelISATierAVX512F {
		t.Fatalf("opaque required tier = %q, %v", required, err)
	}

	exactAVX512F, err := NewNativeArtifactCodegenManifestWithISARequirement(
		"linux-x64",
		selection.CacheDiscriminator(),
		tobj.EmittedISARequirementIntelAVX512F,
		artifact,
	)
	if err != nil {
		t.Fatalf("exact AVX-512F manifest: %v", err)
	}
	if err := selection.ValidateNativeArtifactManifestForIntelHost(
		exactAVX512F,
		artifact,
		avx2Profile,
	); err == nil || !strings.Contains(err.Error(), "does not support") {
		t.Fatalf("AVX2 host accepted exact AVX-512F artifact: %v", err)
	}
}

func TestNativeArtifactCodegenManifestRejectsUnsafeDrift(t *testing.T) {
	manifest, err := NewNativeArtifactCodegenManifest(
		"linux-x64",
		"x64-target-features-v1|portable_baseline|sse2",
		[]byte("artifact"),
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifest: %v", err)
	}
	raw, err := MarshalNativeArtifactCodegenManifest(manifest)
	if err != nil {
		t.Fatalf("MarshalNativeArtifactCodegenManifest: %v", err)
	}

	uppercaseDigest := manifest.ArtifactSHA256[:len("sha256:")] +
		strings.ToUpper(manifest.ArtifactSHA256[len("sha256:"):])
	for _, tc := range []struct {
		name string
		raw  []byte
		want string
	}{
		{
			name: "oversized document",
			raw:  bytes.Repeat([]byte(" "), int(maxNativeArtifactCodegenManifestBytes)+1),
			want: "document size",
		},
		{
			name: "duplicate field",
			raw: bytes.Replace(
				raw,
				[]byte(`{"schema_version":`),
				[]byte(`{"schema_version":"duplicate","schema_version":`),
				1,
			),
			want: "duplicate JSON field",
		},
		{
			name: "unknown field",
			raw:  append(append([]byte(nil), raw[:len(raw)-1]...), []byte(`,"unknown":true}`)...),
			want: "unknown field",
		},
		{
			name: "trailing value",
			raw:  append(append([]byte(nil), raw...), []byte(`{}`)...),
			want: "trailing JSON value",
		},
		{
			name: "non-canonical whitespace",
			raw:  append([]byte(" "), raw...),
			want: "not canonical JSON",
		},
		{
			name: "schema drift",
			raw: bytes.Replace(
				raw,
				[]byte(NativeArtifactCodegenManifestSchemaV2),
				[]byte("tetra.native_artifact_codegen.v3"),
				1,
			),
			want: "schema_version",
		},
		{
			name: "legacy schema",
			raw: bytes.Replace(
				raw,
				[]byte(NativeArtifactCodegenManifestSchemaV2),
				[]byte("tetra.native_artifact_codegen.v1"),
				1,
			),
			want: "schema_version",
		},
		{
			name: "ISA requirement above variant",
			raw: bytes.Replace(
				raw,
				[]byte(NativeArtifactISARequirementOpaque),
				[]byte(tobj.EmittedISARequirementIntelAVX2),
				1,
			),
			want: "requires a canonical Intel variant",
		},
		{
			name: "uppercase digest",
			raw: bytes.Replace(
				raw,
				[]byte(manifest.ArtifactSHA256),
				[]byte(uppercaseDigest),
				1,
			),
			want: "not canonical",
		},
		{
			name: "non-canonical compiler version",
			raw: bytes.Replace(
				raw,
				[]byte(manifest.CompilerVersion),
				[]byte(" version "),
				1,
			),
			want: "compiler_version is not canonical",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseNativeArtifactCodegenManifest(tc.raw)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ParseNativeArtifactCodegenManifest error = %v", err)
			}
		})
	}
}

func TestNativeArtifactManifestRejectsMalformedOrCrossTargetIntelVariant(t *testing.T) {
	artifact := []byte("strict-intel-variant-artifact")
	if _, err := NewNativeArtifactCodegenManifest(
		"linux-x32",
		testIntelAVX2CodegenVariant,
		artifact,
	); err != nil {
		t.Fatalf("x32 target with x64 registers rejected Intel variant: %v", err)
	}
	for _, tc := range []struct {
		name    string
		target  string
		variant string
		want    string
	}{
		{
			name:    "cross-target canonical Intel variant",
			target:  "linux-x86",
			variant: testIntelAVX2CodegenVariant,
			want:    "requires a 64-bit x64 register target",
		},
		{
			name:    "malformed Intel feature chain",
			target:  "linux-x64",
			variant: "x64-target-features-v1|intel_cpuid|avx2,sse2",
			want:    "canonical supported ISA tier",
		},
		{
			name:    "unknown Intel feature",
			target:  "linux-x64",
			variant: "x64-target-features-v1|intel_cpuid|future,sse2",
			want:    "canonical supported ISA tier",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewNativeArtifactCodegenManifest(
				tc.target,
				tc.variant,
				artifact,
			)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("NewNativeArtifactCodegenManifest error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestWriteNativeArtifactCodegenManifestForFileIsAtomicAndReadable(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	artifact := []byte("native executable")
	if err := os.WriteFile(artifactPath, artifact, 0o755); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	const variant = "x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1"
	manifestPath, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		"linux-x64",
		variant,
	)
	if err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}
	if manifestPath != NativeArtifactCodegenManifestPath(artifactPath) {
		t.Fatalf("manifest path = %q", manifestPath)
	}
	manifest, err := ReadNativeArtifactCodegenManifestFile(manifestPath)
	if err != nil {
		t.Fatalf("ReadNativeArtifactCodegenManifestFile: %v", err)
	}
	if manifest.TargetTriple != "linux-x64" ||
		manifest.CodegenCacheVariant != variant ||
		manifest.ArtifactSHA256 != nativeArtifactSHA256(artifact) {
		t.Fatalf("persisted manifest = %#v", manifest)
	}
	info, err := os.Stat(manifestPath)
	if err != nil {
		t.Fatalf("stat manifest: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("manifest mode = %o, want 644", info.Mode().Perm())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read manifest dir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("manifest directory entries = %#v", entries)
	}
}

func TestLoadAndValidateNativeArtifactForIntelHostReturnsSealedByteHandoff(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	artifact := []byte("validated-native-executable")
	if err := os.WriteFile(artifactPath, artifact, 0o755); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	profile := mustArtifactManifestIntelAVX2Profile(t)
	selection, err := IntelCodegenSelectionForProfile(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		profile,
		x64.IntelISATierAVX2,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForProfile: %v", err)
	}
	manifestPath, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		selection.TargetTriple(),
		selection.CacheDiscriminator(),
	)
	if err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}

	handoff, err := selection.LoadAndValidateNativeArtifactForIntelHost(
		artifactPath,
		profile,
	)
	if err != nil {
		t.Fatalf("LoadAndValidateNativeArtifactForIntelHost: %v", err)
	}
	evidence := mustArtifactManifestIntelAVX2Evidence(t)
	capturedHandoff, err := selection.LoadAndValidateNativeArtifactForCapturedIntelHost(
		artifactPath,
		evidence,
	)
	if err != nil {
		t.Fatalf("LoadAndValidateNativeArtifactForCapturedIntelHost: %v", err)
	}
	bound, err := IntelCodegenSelectionForCapturedHost(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		evidence,
		x64.IntelISATierAVX2,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForCapturedHost: %v", err)
	}
	boundHandoff, err := bound.LoadAndValidateNativeArtifact(artifactPath)
	if err != nil {
		t.Fatalf("BoundIntelCodegenSelection.LoadAndValidateNativeArtifact: %v", err)
	}
	if !bytes.Equal(boundHandoff.ArtifactBytes(), artifact) {
		t.Fatalf("bound handoff bytes = %q", boundHandoff.ArtifactBytes())
	}
	if !bytes.Equal(capturedHandoff.ArtifactBytes(), artifact) {
		t.Fatalf("captured-host handoff bytes = %q", capturedHandoff.ArtifactBytes())
	}
	absoluteArtifactPath, err := filepath.Abs(artifactPath)
	if err != nil {
		t.Fatalf("filepath.Abs: %v", err)
	}
	if handoff.ArtifactPath() != absoluteArtifactPath ||
		handoff.ManifestPath() != manifestPath {
		t.Fatalf(
			"handoff paths = %q, %q",
			handoff.ArtifactPath(),
			handoff.ManifestPath(),
		)
	}
	if !bytes.Equal(handoff.ArtifactBytes(), artifact) {
		t.Fatalf("handoff artifact bytes = %q", handoff.ArtifactBytes())
	}
	if handoff.Manifest().CodegenCacheVariant != selection.CacheDiscriminator() {
		t.Fatalf("handoff manifest = %#v", handoff.Manifest())
	}

	mutatedBytes := handoff.ArtifactBytes()
	mutatedBytes[0] ^= 0xff
	mutatedHost := handoff.HostProfile()
	mutatedHost.Model++
	originalFirstFeature := profile.TargetFeatures.Features[0]
	profile.TargetFeatures.Features[0] = x64.TargetFeatureSSE41
	mutatedHost.TargetFeatures.Features[0] = x64.TargetFeatureSSE41
	if !bytes.Equal(handoff.ArtifactBytes(), artifact) {
		t.Fatal("caller mutation changed sealed artifact bytes")
	}
	sealedHost := handoff.HostProfile()
	if sealedHost.Model != profile.Model ||
		sealedHost.TargetFeatures.Features[0] != originalFirstFeature {
		t.Fatalf("caller mutation changed sealed host profile = %#v", sealedHost)
	}
	if supported, err := sealedHost.SupportsISATier(x64.IntelISATierAVX2); err != nil || !supported {
		t.Fatalf("sealed host profile validation = %v, %v", supported, err)
	}
}

func TestLoadAndValidateNativeArtifactForIntelHostRequiresExactSiblingAndDigest(t *testing.T) {
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "app")
	artifact := []byte("native-executable")
	if err := os.WriteFile(artifactPath, artifact, 0o755); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	profile := mustArtifactManifestIntelAVX2Profile(t)
	selection, err := IntelCodegenSelectionForProfile(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		profile,
		x64.IntelISATierAVX2,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForProfile: %v", err)
	}
	manifestPath, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		selection.TargetTriple(),
		selection.CacheDiscriminator(),
	)
	if err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}
	manifestRaw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if err := os.Remove(manifestPath); err != nil {
		t.Fatalf("remove exact sibling manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.tcodegen.json"), manifestRaw, 0o644); err != nil {
		t.Fatalf("write unrelated manifest: %v", err)
	}
	if _, err := selection.LoadAndValidateNativeArtifactForIntelHost(
		artifactPath,
		profile,
	); err == nil || !strings.Contains(err.Error(), "sibling manifest") {
		t.Fatalf("missing sibling manifest error = %v", err)
	}
	if err := os.WriteFile(manifestPath, manifestRaw, 0o644); err != nil {
		t.Fatalf("restore manifest: %v", err)
	}
	if err := os.WriteFile(artifactPath, []byte("tampered-executable"), 0o755); err != nil {
		t.Fatalf("tamper artifact: %v", err)
	}
	if _, err := selection.LoadAndValidateNativeArtifactForIntelHost(
		artifactPath,
		profile,
	); err == nil || !strings.Contains(err.Error(), "does not match manifest") {
		t.Fatalf("tampered artifact load error = %v", err)
	}
}

func TestNativeArtifactFileHandoffRejectsIndirectionAndOversizedInputs(t *testing.T) {
	profile := mustArtifactManifestIntelAVX2Profile(t)
	selection, err := IntelCodegenSelectionForProfile(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		profile,
		x64.IntelISATierAVX2,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForProfile: %v", err)
	}

	t.Run("symbolic link artifact", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symbolic-link creation needs elevated Windows privileges")
		}
		dir := t.TempDir()
		realArtifact := filepath.Join(dir, "real-app")
		linkedArtifact := filepath.Join(dir, "linked-app")
		if err := os.WriteFile(realArtifact, []byte("artifact"), 0o755); err != nil {
			t.Fatalf("write real artifact: %v", err)
		}
		if err := os.Symlink(realArtifact, linkedArtifact); err != nil {
			t.Fatalf("symlink artifact: %v", err)
		}
		if _, err := WriteNativeArtifactCodegenManifestForFile(
			linkedArtifact,
			selection.TargetTriple(),
			selection.CacheDiscriminator(),
		); err == nil || !strings.Contains(err.Error(), "symbolic link") {
			t.Fatalf("symbolic-link artifact manifest error = %v", err)
		}
	})

	t.Run("symbolic link manifest", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symbolic-link creation needs elevated Windows privileges")
		}
		dir := t.TempDir()
		artifactPath := filepath.Join(dir, "app")
		if err := os.WriteFile(artifactPath, []byte("artifact"), 0o755); err != nil {
			t.Fatalf("write artifact: %v", err)
		}
		manifestPath, err := WriteNativeArtifactCodegenManifestForFile(
			artifactPath,
			selection.TargetTriple(),
			selection.CacheDiscriminator(),
		)
		if err != nil {
			t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
		}
		realManifestPath := manifestPath + ".real"
		if err := os.Rename(manifestPath, realManifestPath); err != nil {
			t.Fatalf("rename manifest: %v", err)
		}
		if err := os.Symlink(realManifestPath, manifestPath); err != nil {
			t.Fatalf("symlink manifest: %v", err)
		}
		if _, err := selection.LoadAndValidateNativeArtifactForIntelHost(
			artifactPath,
			profile,
		); err == nil || !strings.Contains(err.Error(), "symbolic link") {
			t.Fatalf("symbolic-link manifest load error = %v", err)
		}
	})

	t.Run("oversized manifest", func(t *testing.T) {
		dir := t.TempDir()
		artifactPath := filepath.Join(dir, "app")
		if err := os.WriteFile(artifactPath, []byte("artifact"), 0o755); err != nil {
			t.Fatalf("write artifact: %v", err)
		}
		manifestPath := NativeArtifactCodegenManifestPath(artifactPath)
		if err := os.WriteFile(manifestPath, nil, 0o644); err != nil {
			t.Fatalf("create manifest: %v", err)
		}
		if err := os.Truncate(
			manifestPath,
			maxNativeArtifactCodegenManifestBytes+1,
		); err != nil {
			t.Fatalf("truncate manifest: %v", err)
		}
		if _, err := selection.LoadAndValidateNativeArtifactForIntelHost(
			artifactPath,
			profile,
		); err == nil || !strings.Contains(err.Error(), "byte limit") {
			t.Fatalf("oversized manifest load error = %v", err)
		}
	})

	t.Run("oversized artifact", func(t *testing.T) {
		dir := t.TempDir()
		artifactPath := filepath.Join(dir, "app")
		if err := os.WriteFile(artifactPath, nil, 0o755); err != nil {
			t.Fatalf("create artifact: %v", err)
		}
		if err := os.Truncate(
			artifactPath,
			maxNativeArtifactCodegenArtifactBytes+1,
		); err != nil {
			t.Fatalf("truncate artifact: %v", err)
		}
		if _, err := WriteNativeArtifactCodegenManifestForFile(
			artifactPath,
			selection.TargetTriple(),
			selection.CacheDiscriminator(),
		); err == nil || !strings.Contains(err.Error(), "byte limit") {
			t.Fatalf("oversized artifact manifest error = %v", err)
		}
	})

	t.Run("non-regular artifact", func(t *testing.T) {
		dir := t.TempDir()
		if _, err := WriteNativeArtifactCodegenManifestForFile(
			dir,
			selection.TargetTriple(),
			selection.CacheDiscriminator(),
		); err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("non-regular artifact manifest error = %v", err)
		}
	})
}

func TestNativeArtifactManifestCurrentIntelHostValidationReturnsFreshEvidence(t *testing.T) {
	host, err := x64.DetectHostIntelTargetProfile()
	if err != nil {
		t.Skipf("current host has no validated Intel CPUID profile: %v", err)
	}
	selection, err := IntelCodegenSelectionForProfile(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		host,
		host.ISATier,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForProfile: %v", err)
	}
	artifact := []byte("current-host-artifact")
	manifest, err := NewNativeArtifactCodegenManifest(
		selection.TargetTriple(),
		selection.CacheDiscriminator(),
		artifact,
	)
	if err != nil {
		t.Fatalf("NewNativeArtifactCodegenManifest: %v", err)
	}
	fresh, err := selection.ValidateNativeArtifactManifestForCurrentIntelHost(
		manifest,
		artifact,
	)
	if err != nil {
		t.Fatalf("ValidateNativeArtifactManifestForCurrentIntelHost: %v", err)
	}
	if fresh.VendorID != x64.IntelCPUIDVendorID || fresh.ISATier != host.ISATier ||
		fresh.Family != host.Family || fresh.Model != host.Model {
		t.Fatalf("fresh Intel host evidence = %#v, initial = %#v", fresh, host)
	}
	receipt, err := selection.ValidateNativeArtifactManifestForCurrentIntelHostEvidence(
		manifest,
		artifact,
	)
	if err != nil {
		t.Fatalf("ValidateNativeArtifactManifestForCurrentIntelHostEvidence: %v", err)
	}
	canonicalSnapshot, err := receipt.CanonicalSnapshot()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshot: %v", err)
	}
	if _, err := x64.ParseIntelCPUIDSnapshot(canonicalSnapshot); err != nil {
		t.Fatalf("ParseIntelCPUIDSnapshot(current-host receipt): %v", err)
	}
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "current-host-app")
	if err := os.WriteFile(artifactPath, artifact, 0o755); err != nil {
		t.Fatalf("write current-host artifact: %v", err)
	}
	if _, err := WriteNativeArtifactCodegenManifestForFile(
		artifactPath,
		selection.TargetTriple(),
		selection.CacheDiscriminator(),
	); err != nil {
		t.Fatalf("WriteNativeArtifactCodegenManifestForFile: %v", err)
	}
	handoff, loadReceipt, err :=
		selection.LoadAndValidateNativeArtifactForCurrentIntelHostEvidence(artifactPath)
	if err != nil {
		t.Fatalf("LoadAndValidateNativeArtifactForCurrentIntelHostEvidence: %v", err)
	}
	loadProfile, err := loadReceipt.Profile()
	if err != nil {
		t.Fatalf("load receipt profile: %v", err)
	}
	if !bytes.Equal(handoff.ArtifactBytes(), artifact) ||
		handoff.HostProfile().VendorID != x64.IntelCPUIDVendorID ||
		loadProfile.VendorID != x64.IntelCPUIDVendorID {
		t.Fatalf("current-host handoff has invalid evidence")
	}
	if _, err := selection.LoadAndValidateNativeArtifactForCurrentIntelHost(
		artifactPath,
	); err != nil {
		t.Fatalf("LoadAndValidateNativeArtifactForCurrentIntelHost wrapper: %v", err)
	}
}

func mustArtifactManifestIntelAVX2Profile(t *testing.T) x64.IntelTargetProfile {
	t.Helper()
	evidence := mustArtifactManifestIntelAVX2Evidence(t)
	profile, err := evidence.Profile()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.Profile: %v", err)
	}
	return profile
}

func mustArtifactManifestIntelAVX2Evidence(t *testing.T) x64.CapturedIntelHostEvidence {
	t.Helper()
	evidence, err := x64.ResolveIntelHostEvidence(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	})
	if err != nil {
		t.Fatalf("ResolveIntelHostEvidence: %v", err)
	}
	return evidence
}

func mustArtifactManifestIntelAVX512FEvidence(t *testing.T) x64.CapturedIntelHostEvidence {
	t.Helper()
	evidence, err := x64.ResolveIntelHostEvidence(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000806f8,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1<<5 | 1<<16,
		XCR0:         1<<0 | 1<<1 | 1<<2 | 1<<5 | 1<<6 | 1<<7,
	})
	if err != nil {
		t.Fatalf("ResolveIntelHostEvidence(AVX-512F): %v", err)
	}
	return evidence
}

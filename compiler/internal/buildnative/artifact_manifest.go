package buildnative

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/cache"
	"tetra_language/compiler/internal/codegenvariant"
	"tetra_language/compiler/internal/version"
	ctarget "tetra_language/compiler/target"
	"tetra_language/internal/strictjson"
)

const NativeArtifactCodegenManifestSchemaV2 = "tetra.native_artifact_codegen.v2"

// NativeArtifactISARequirementOpaque means that at least one linked object did
// not supply a durable emitted-ISA attestation. It makes no ISA ceiling claim.
const NativeArtifactISARequirementOpaque = "opaque"

const nativeArtifactCodegenManifestSuffix = ".tcodegen.json"

const (
	maxNativeArtifactCodegenManifestBytes int64 = 4096
	maxNativeArtifactCodegenArtifactBytes       = maxTrustedArtifactBytes
)

type NativeArtifactCodegenManifest struct {
	SchemaVersion          string `json:"schema_version"`
	TargetTriple           string `json:"target_triple"`
	CodegenCacheVariant    string `json:"codegen_cache_variant"`
	ArtifactISARequirement string `json:"artifact_isa_requirement"`
	CompilerVersion        string `json:"compiler_version"`
	ArtifactSHA256         string `json:"artifact_sha256"`
}

// ValidatedIntelNativeArtifact is a sealed handoff of artifact bytes, their
// exact sibling manifest, and the Intel host evidence that accepted them.
// ArtifactBytes and HostProfile return copies so a caller cannot mutate the
// validated value after the handoff.
type ValidatedIntelNativeArtifact interface {
	ArtifactPath() string
	ManifestPath() string
	ArtifactBytes() []byte
	Manifest() NativeArtifactCodegenManifest
	HostProfile() x64.IntelTargetProfile
	sealedValidatedIntelNativeArtifact()
}

type validatedIntelNativeArtifact struct {
	artifactPath string
	manifestPath string
	artifact     []byte
	manifest     NativeArtifactCodegenManifest
	host         x64.IntelTargetProfile
}

func (a *validatedIntelNativeArtifact) ArtifactPath() string {
	return a.artifactPath
}

func (a *validatedIntelNativeArtifact) ManifestPath() string {
	return a.manifestPath
}

func (a *validatedIntelNativeArtifact) ArtifactBytes() []byte {
	return append([]byte(nil), a.artifact...)
}

func (a *validatedIntelNativeArtifact) Manifest() NativeArtifactCodegenManifest {
	return a.manifest
}

func (a *validatedIntelNativeArtifact) HostProfile() x64.IntelTargetProfile {
	host := a.host
	host.TargetFeatures = a.host.CodegenTargetFeatures()
	return host
}

func (a *validatedIntelNativeArtifact) sealedValidatedIntelNativeArtifact() {}

func NewNativeArtifactCodegenManifest(
	targetTriple string,
	codegenCacheVariant string,
	artifact []byte,
) (NativeArtifactCodegenManifest, error) {
	return NewNativeArtifactCodegenManifestWithISARequirement(
		targetTriple,
		codegenCacheVariant,
		NativeArtifactISARequirementOpaque,
		artifact,
	)
}

func NewNativeArtifactCodegenManifestWithISARequirement(
	targetTriple string,
	codegenCacheVariant string,
	artifactISARequirement string,
	artifact []byte,
) (NativeArtifactCodegenManifest, error) {
	if len(artifact) == 0 {
		return NativeArtifactCodegenManifest{}, fmt.Errorf(
			"native artifact manifest: artifact is empty",
		)
	}
	manifest := NativeArtifactCodegenManifest{
		SchemaVersion:          NativeArtifactCodegenManifestSchemaV2,
		TargetTriple:           targetTriple,
		CodegenCacheVariant:    codegenCacheVariant,
		ArtifactISARequirement: artifactISARequirement,
		CompilerVersion:        version.CompilerVersion,
		ArtifactSHA256:         nativeArtifactSHA256(artifact),
	}
	if err := validateNativeArtifactCodegenManifest(manifest); err != nil {
		return NativeArtifactCodegenManifest{}, err
	}
	return manifest, nil
}

func MarshalNativeArtifactCodegenManifest(
	manifest NativeArtifactCodegenManifest,
) ([]byte, error) {
	if err := validateNativeArtifactCodegenManifest(manifest); err != nil {
		return nil, err
	}
	return json.Marshal(manifest)
}

func ParseNativeArtifactCodegenManifest(
	raw []byte,
) (NativeArtifactCodegenManifest, error) {
	if len(raw) == 0 || int64(len(raw)) > maxNativeArtifactCodegenManifestBytes {
		return NativeArtifactCodegenManifest{}, fmt.Errorf(
			"parse native artifact manifest: document size %d is outside 1..%d bytes",
			len(raw),
			maxNativeArtifactCodegenManifestBytes,
		)
	}
	var manifest NativeArtifactCodegenManifest
	if err := decodeStrictNativeArtifactJSON(raw, &manifest); err != nil {
		return NativeArtifactCodegenManifest{}, fmt.Errorf(
			"parse native artifact manifest: %w",
			err,
		)
	}
	if err := validateNativeArtifactCodegenManifest(manifest); err != nil {
		return NativeArtifactCodegenManifest{}, fmt.Errorf(
			"parse native artifact manifest: %w",
			err,
		)
	}
	canonical, err := json.Marshal(manifest)
	if err != nil {
		return NativeArtifactCodegenManifest{}, err
	}
	if !bytes.Equal(raw, canonical) {
		return NativeArtifactCodegenManifest{}, fmt.Errorf(
			"parse native artifact manifest: document is not canonical JSON",
		)
	}
	return manifest, nil
}

func NativeArtifactCodegenManifestPath(artifactPath string) string {
	return artifactPath + nativeArtifactCodegenManifestSuffix
}

func WriteNativeArtifactCodegenManifestForFile(
	artifactPath string,
	targetTriple string,
	codegenCacheVariant string,
) (string, error) {
	return WriteNativeArtifactCodegenManifestForFileWithISARequirement(
		artifactPath,
		targetTriple,
		codegenCacheVariant,
		NativeArtifactISARequirementOpaque,
	)
}

func WriteNativeArtifactCodegenManifestForFileWithISARequirement(
	artifactPath string,
	targetTriple string,
	codegenCacheVariant string,
	artifactISARequirement string,
) (string, error) {
	if strings.TrimSpace(artifactPath) == "" {
		return "", fmt.Errorf("native artifact manifest: artifact path is empty")
	}
	artifact, err := readTrustedRegularFile(
		artifactPath,
		maxNativeArtifactCodegenArtifactBytes,
	)
	if err != nil {
		return "", fmt.Errorf("read native artifact for manifest: %w", err)
	}
	manifest, err := NewNativeArtifactCodegenManifestWithISARequirement(
		targetTriple,
		codegenCacheVariant,
		artifactISARequirement,
		artifact,
	)
	if err != nil {
		return "", err
	}
	raw, err := MarshalNativeArtifactCodegenManifest(manifest)
	if err != nil {
		return "", err
	}
	path := NativeArtifactCodegenManifestPath(artifactPath)
	if err := writeAtomicNativeSidecar(path, raw); err != nil {
		return "", err
	}
	return path, nil
}

func writeAtomicNativeSidecar(path string, raw []byte) error {
	return writeAtomicNativeSidecarMode(path, raw, 0o644)
}

func writeAtomicNativeSidecarMode(
	path string,
	raw []byte,
	mode os.FileMode,
) error {
	if mode == 0 || mode.Perm() != mode {
		return fmt.Errorf("native sidecar mode %v is invalid", mode)
	}
	temporary, err := os.CreateTemp(
		filepath.Dir(path),
		"."+filepath.Base(path)+".*.tmp",
	)
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(raw); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func ReadNativeArtifactCodegenManifestFile(
	path string,
) (NativeArtifactCodegenManifest, error) {
	raw, err := readTrustedRegularFile(
		path,
		maxNativeArtifactCodegenManifestBytes,
	)
	if err != nil {
		return NativeArtifactCodegenManifest{}, err
	}
	return ParseNativeArtifactCodegenManifest(raw)
}

func (s CodegenSelection) ValidateNativeArtifactManifestForIntelHost(
	manifest NativeArtifactCodegenManifest,
	artifact []byte,
	host x64.IntelTargetProfile,
) error {
	if err := validateNativeArtifactCodegenManifestForArtifact(
		manifest,
		artifact,
	); err != nil {
		return err
	}
	if manifest.TargetTriple != s.TargetTriple() {
		return fmt.Errorf(
			"native artifact target %q does not match selection target %q",
			manifest.TargetTriple,
			s.TargetTriple(),
		)
	}
	if err := s.validateArtifactVariant(manifest.CodegenCacheVariant); err != nil {
		return err
	}
	requiredTier, err := nativeArtifactRequiredIntelISATier(manifest)
	if err != nil {
		return err
	}
	supported, err := host.SupportsISATier(requiredTier)
	if err != nil {
		return err
	}
	if !supported {
		return fmt.Errorf(
			("Intel host does not support native artifact ISA requirement %q " +
				"(required tier %q)"),
			manifest.ArtifactISARequirement,
			requiredTier,
		)
	}
	return nil
}

// nativeArtifactRequiredIntelISATier uses the exact final requirement when it
// is available. Opaque artifacts conservatively retain their selected variant
// tier because no lower machine-code ceiling was proved.
func nativeArtifactRequiredIntelISATier(
	manifest NativeArtifactCodegenManifest,
) (x64.IntelISATier, error) {
	if err := validateIntelNativeArtifactTarget(manifest.TargetTriple); err != nil {
		return "", err
	}
	variantTier, err := x64.IntelISATierForTargetFeatureCacheDiscriminator(
		manifest.CodegenCacheVariant,
	)
	if err != nil {
		return "", fmt.Errorf("native artifact ISA requirement: %w", err)
	}
	switch manifest.ArtifactISARequirement {
	case NativeArtifactISARequirementOpaque:
		return variantTier, nil
	}
	requirement, err := x64.ParseEmittedISARequirement(
		manifest.ArtifactISARequirement,
	)
	if err != nil {
		return "", fmt.Errorf("native artifact ISA requirement: %w", err)
	}
	return requirement.IntelISATier()
}

func validateIntelNativeArtifactTarget(targetTriple string) error {
	tgt, err := ctarget.Parse(targetTriple)
	if err != nil {
		return fmt.Errorf("Intel native artifact target: %w", err)
	}
	if tgt.Arch != ctarget.ArchX64 || tgt.RegisterWidthBits != 64 {
		return fmt.Errorf(
			"Intel native artifact target %q requires a 64-bit x64 register target",
			targetTriple,
		)
	}
	return nil
}

func validateNativeArtifactCodegenManifestForArtifact(
	manifest NativeArtifactCodegenManifest,
	artifact []byte,
) error {
	if err := validateNativeArtifactCodegenManifest(manifest); err != nil {
		return err
	}
	if manifest.CompilerVersion != version.CompilerVersion {
		return fmt.Errorf(
			"native artifact compiler version %q does not match current compiler %q",
			manifest.CompilerVersion,
			version.CompilerVersion,
		)
	}
	if len(artifact) == 0 {
		return fmt.Errorf("native artifact manifest: artifact is empty")
	}
	actualDigest := nativeArtifactSHA256(artifact)
	if manifest.ArtifactSHA256 != actualDigest {
		return fmt.Errorf(
			"native artifact digest %q does not match manifest %q",
			actualDigest,
			manifest.ArtifactSHA256,
		)
	}
	return nil
}

// ValidateNativeArtifactManifestForCapturedIntelHost preserves the sealed raw
// snapshot/profile receipt through deterministic artifact validation.
func (s CodegenSelection) ValidateNativeArtifactManifestForCapturedIntelHost(
	manifest NativeArtifactCodegenManifest,
	artifact []byte,
	evidence x64.CapturedIntelHostEvidence,
) error {
	host, err := evidence.Profile()
	if err != nil {
		return err
	}
	return s.ValidateNativeArtifactManifestForIntelHost(manifest, artifact, host)
}

// LoadAndValidateNativeArtifactForIntelHost reads an artifact and only its
// derived sibling manifest path. It returns the exact bytes covered by the
// manifest digest, not a path-based execution claim.
func (s CodegenSelection) LoadAndValidateNativeArtifactForIntelHost(
	artifactPath string,
	host x64.IntelTargetProfile,
) (ValidatedIntelNativeArtifact, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(artifactPath) == "" {
		return nil, fmt.Errorf("load native artifact: artifact path is empty")
	}
	absoluteArtifactPath, err := filepath.Abs(artifactPath)
	if err != nil {
		return nil, fmt.Errorf("resolve native artifact path: %w", err)
	}
	artifact, err := readTrustedRegularFile(
		absoluteArtifactPath,
		maxNativeArtifactCodegenArtifactBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("read native artifact: %w", err)
	}
	manifestPath := NativeArtifactCodegenManifestPath(absoluteArtifactPath)
	manifest, err := ReadNativeArtifactCodegenManifestFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read native artifact sibling manifest: %w", err)
	}
	if err := s.ValidateNativeArtifactManifestForIntelHost(
		manifest,
		artifact,
		host,
	); err != nil {
		return nil, err
	}
	validatedHost, err := host.ValidatedCopy()
	if err != nil {
		return nil, err
	}
	return &validatedIntelNativeArtifact{
		artifactPath: absoluteArtifactPath,
		manifestPath: manifestPath,
		artifact:     append([]byte(nil), artifact...),
		manifest:     manifest,
		host:         validatedHost,
	}, nil
}

// LoadAndValidateNativeArtifactForCapturedIntelHost validates an exact file
// handoff against a caller-supplied sealed raw/profile receipt.
func (s CodegenSelection) LoadAndValidateNativeArtifactForCapturedIntelHost(
	artifactPath string,
	evidence x64.CapturedIntelHostEvidence,
) (ValidatedIntelNativeArtifact, error) {
	host, err := evidence.Profile()
	if err != nil {
		return nil, err
	}
	return s.LoadAndValidateNativeArtifactForIntelHost(artifactPath, host)
}

// LoadAndValidateNativeArtifactForCurrentIntelHost captures fresh CPUID
// evidence and returns an immutable handoff of the exact validated bytes.
func (s CodegenSelection) LoadAndValidateNativeArtifactForCurrentIntelHost(
	artifactPath string,
) (ValidatedIntelNativeArtifact, error) {
	handoff, _, err := s.LoadAndValidateNativeArtifactForCurrentIntelHostEvidence(
		artifactPath,
	)
	return handoff, err
}

// LoadAndValidateNativeArtifactForCurrentIntelHostEvidence returns both the
// immutable artifact handoff and the single raw/profile host-capture receipt.
func (s CodegenSelection) LoadAndValidateNativeArtifactForCurrentIntelHostEvidence(
	artifactPath string,
) (ValidatedIntelNativeArtifact, x64.CapturedIntelHostEvidence, error) {
	if err := s.Validate(); err != nil {
		return nil, x64.CapturedIntelHostEvidence{}, err
	}
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		return nil, x64.CapturedIntelHostEvidence{}, fmt.Errorf(
			"detect current Intel host for native artifact: %w",
			err,
		)
	}
	handoff, err := s.LoadAndValidateNativeArtifactForCapturedIntelHost(
		artifactPath,
		evidence,
	)
	if err != nil {
		return nil, x64.CapturedIntelHostEvidence{}, err
	}
	return handoff, evidence, nil
}

// ValidateNativeArtifactManifestForCurrentIntelHost captures fresh CPUID
// evidence and validates the artifact without executing or dispatching it.
func (s CodegenSelection) ValidateNativeArtifactManifestForCurrentIntelHost(
	manifest NativeArtifactCodegenManifest,
	artifact []byte,
) (x64.IntelTargetProfile, error) {
	evidence, err := s.ValidateNativeArtifactManifestForCurrentIntelHostEvidence(
		manifest,
		artifact,
	)
	if err != nil {
		return x64.IntelTargetProfile{}, err
	}
	return evidence.Profile()
}

// ValidateNativeArtifactManifestForCurrentIntelHostEvidence returns the raw
// snapshot/profile receipt used for the successful compatibility decision.
func (s CodegenSelection) ValidateNativeArtifactManifestForCurrentIntelHostEvidence(
	manifest NativeArtifactCodegenManifest,
	artifact []byte,
) (x64.CapturedIntelHostEvidence, error) {
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		return x64.CapturedIntelHostEvidence{}, fmt.Errorf(
			"detect current Intel host for native artifact: %w",
			err,
		)
	}
	if err := s.ValidateNativeArtifactManifestForCapturedIntelHost(
		manifest,
		artifact,
		evidence,
	); err != nil {
		return x64.CapturedIntelHostEvidence{}, err
	}
	return evidence, nil
}

func validateNativeArtifactCodegenManifest(
	manifest NativeArtifactCodegenManifest,
) error {
	if manifest.SchemaVersion != NativeArtifactCodegenManifestSchemaV2 {
		return fmt.Errorf(
			"native artifact manifest schema_version is %q, want %q",
			manifest.SchemaVersion,
			NativeArtifactCodegenManifestSchemaV2,
		)
	}
	if strings.TrimSpace(manifest.TargetTriple) != manifest.TargetTriple ||
		manifest.TargetTriple == "" {
		return fmt.Errorf("native artifact manifest target_triple is not canonical")
	}
	tgt, err := ctarget.Parse(manifest.TargetTriple)
	if err != nil {
		return fmt.Errorf("native artifact manifest target: %w", err)
	}
	if _, ok := ExecutableBackendForTarget(tgt); !ok {
		return fmt.Errorf(
			"native artifact manifest target %q has no executable backend",
			manifest.TargetTriple,
		)
	}
	if _, err := cache.NewCodegenCacheVariant(manifest.CodegenCacheVariant); err != nil {
		return fmt.Errorf("native artifact manifest: %w", err)
	}
	if err := codegenvariant.ValidateIntelTargetBinding(
		manifest.TargetTriple,
		manifest.CodegenCacheVariant,
	); err != nil {
		return fmt.Errorf("native artifact manifest: %w", err)
	}
	if manifest.ArtifactISARequirement != NativeArtifactISARequirementOpaque {
		if _, err := x64.ParseEmittedISARequirement(
			manifest.ArtifactISARequirement,
		); err != nil {
			return fmt.Errorf("native artifact manifest artifact_isa_requirement: %w", err)
		}
		if err := x64.ValidatePersistedEmittedISARequirement(
			manifest.ArtifactISARequirement,
			manifest.CodegenCacheVariant,
		); err != nil {
			return fmt.Errorf("native artifact manifest artifact_isa_requirement: %w", err)
		}
	}
	if manifest.CompilerVersion == "" ||
		strings.TrimSpace(manifest.CompilerVersion) != manifest.CompilerVersion ||
		strings.ContainsRune(manifest.CompilerVersion, '\x00') ||
		len(manifest.CompilerVersion) > 128 {
		return fmt.Errorf(
			"native artifact manifest compiler_version is not canonical",
		)
	}
	return validateCanonicalPrefixedSHA256(
		"native artifact manifest artifact_sha256",
		manifest.ArtifactSHA256,
	)
}

func nativeArtifactSHA256(artifact []byte) string {
	return canonicalPrefixedSHA256(artifact)
}

func decodeStrictNativeArtifactJSON(raw []byte, output any) error {
	err := strictjson.Decode(raw, output, strictjson.Limits{
		MaxInputBytes:  int(maxNativeArtifactCodegenManifestBytes),
		MaxDepth:       16,
		MaxArrayItems:  64,
		MaxObjectKeys:  128,
		MaxValues:      512,
		MaxStringBytes: 1024,
	})
	if errors.Is(err, strictjson.ErrMultipleTopLevelValues) {
		return errors.New("trailing JSON value")
	}
	const duplicatePrefix = "strict JSON duplicate key "
	if err != nil && strings.HasPrefix(err.Error(), duplicatePrefix) {
		return fmt.Errorf(
			"duplicate JSON field %s",
			strings.TrimPrefix(err.Error(), duplicatePrefix),
		)
	}
	return err
}

package buildnative

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"tetra_language/compiler/internal/backend/x64"
)

const IntelArtifactCompatibilityReceiptSchemaV2 = "tetra.intel_artifact_compatibility.v2"

const intelArtifactCompatibilityReceiptSuffix = ".tintel-compat.json"

const maxIntelArtifactCompatibilityReceiptBytes int64 = 4096

// IntelArtifactCompatibilityReceipt is deterministic audit evidence for one
// successful artifact/manifest/host compatibility decision. It is not an
// execution authorization for mutable paths or later host state.
type IntelArtifactCompatibilityReceipt struct {
	SchemaVersion                 string `json:"schema_version"`
	ArtifactManifestSchemaVersion string `json:"artifact_manifest_schema_version"`
	TargetTriple                  string `json:"target_triple"`
	CodegenCacheVariant           string `json:"codegen_cache_variant"`
	ArtifactISARequirement        string `json:"artifact_isa_requirement"`
	CompilerVersion               string `json:"compiler_version"`
	ArtifactSHA256                string `json:"artifact_sha256"`
	ArtifactManifestSHA256        string `json:"artifact_manifest_sha256"`
	HostCPUIDSnapshotSHA256       string `json:"host_cpuid_snapshot_sha256"`
}

func NewIntelArtifactCompatibilityReceipt(
	resolved ResolvedIntelNativeArtifact,
) (IntelArtifactCompatibilityReceipt, error) {
	if resolved == nil {
		return IntelArtifactCompatibilityReceipt{}, fmt.Errorf(
			"Intel artifact compatibility receipt: resolved artifact is nil",
		)
	}
	if err := resolved.Validate(); err != nil {
		return IntelArtifactCompatibilityReceipt{}, err
	}
	manifest, err := resolved.Manifest()
	if err != nil {
		return IntelArtifactCompatibilityReceipt{}, err
	}
	manifestRaw, err := MarshalNativeArtifactCodegenManifest(manifest)
	if err != nil {
		return IntelArtifactCompatibilityReceipt{}, err
	}
	hostFingerprint, err := resolved.HostSnapshotSHA256()
	if err != nil {
		return IntelArtifactCompatibilityReceipt{}, err
	}
	receipt := IntelArtifactCompatibilityReceipt{
		SchemaVersion:                 IntelArtifactCompatibilityReceiptSchemaV2,
		ArtifactManifestSchemaVersion: manifest.SchemaVersion,
		TargetTriple:                  manifest.TargetTriple,
		CodegenCacheVariant:           manifest.CodegenCacheVariant,
		ArtifactISARequirement:        manifest.ArtifactISARequirement,
		CompilerVersion:               manifest.CompilerVersion,
		ArtifactSHA256:                manifest.ArtifactSHA256,
		ArtifactManifestSHA256:        canonicalPrefixedSHA256(manifestRaw),
		HostCPUIDSnapshotSHA256:       hostFingerprint,
	}
	if err := validateIntelArtifactCompatibilityReceipt(receipt); err != nil {
		return IntelArtifactCompatibilityReceipt{}, err
	}
	return receipt, nil
}

func (r IntelArtifactCompatibilityReceipt) ValidateResolvedArtifact(
	resolved ResolvedIntelNativeArtifact,
) error {
	if err := validateIntelArtifactCompatibilityReceipt(r); err != nil {
		return err
	}
	want, err := NewIntelArtifactCompatibilityReceipt(resolved)
	if err != nil {
		return err
	}
	if r != want {
		return fmt.Errorf(
			"Intel artifact compatibility receipt does not match resolved artifact and host evidence",
		)
	}
	return nil
}

// CanonicalSHA256 returns the digest of the exact canonical receipt bytes.
// The digest is stable because receipt parsing rejects non-canonical JSON.
func (r IntelArtifactCompatibilityReceipt) CanonicalSHA256() (string, error) {
	raw, err := MarshalIntelArtifactCompatibilityReceipt(r)
	if err != nil {
		return "", err
	}
	return canonicalPrefixedSHA256(raw), nil
}

func MarshalIntelArtifactCompatibilityReceipt(
	receipt IntelArtifactCompatibilityReceipt,
) ([]byte, error) {
	if err := validateIntelArtifactCompatibilityReceipt(receipt); err != nil {
		return nil, err
	}
	return json.Marshal(receipt)
}

func ParseIntelArtifactCompatibilityReceipt(
	raw []byte,
) (IntelArtifactCompatibilityReceipt, error) {
	if len(raw) == 0 || int64(len(raw)) > maxIntelArtifactCompatibilityReceiptBytes {
		return IntelArtifactCompatibilityReceipt{}, fmt.Errorf(
			"parse Intel artifact compatibility receipt: document size %d is outside 1..%d bytes",
			len(raw),
			maxIntelArtifactCompatibilityReceiptBytes,
		)
	}
	var receipt IntelArtifactCompatibilityReceipt
	if err := decodeStrictNativeArtifactJSON(raw, &receipt); err != nil {
		return IntelArtifactCompatibilityReceipt{}, fmt.Errorf(
			"parse Intel artifact compatibility receipt: %w",
			err,
		)
	}
	if err := validateIntelArtifactCompatibilityReceipt(receipt); err != nil {
		return IntelArtifactCompatibilityReceipt{}, fmt.Errorf(
			"parse Intel artifact compatibility receipt: %w",
			err,
		)
	}
	canonical, err := json.Marshal(receipt)
	if err != nil {
		return IntelArtifactCompatibilityReceipt{}, err
	}
	if !bytes.Equal(raw, canonical) {
		return IntelArtifactCompatibilityReceipt{}, fmt.Errorf(
			"parse Intel artifact compatibility receipt: document is not canonical JSON",
		)
	}
	return receipt, nil
}

func IntelArtifactCompatibilityReceiptPath(artifactPath string) string {
	return artifactPath + intelArtifactCompatibilityReceiptSuffix
}

func WriteIntelArtifactCompatibilityReceiptForResolvedArtifact(
	artifactPath string,
	resolved ResolvedIntelNativeArtifact,
) (string, error) {
	if strings.TrimSpace(artifactPath) == "" {
		return "", fmt.Errorf(
			"Intel artifact compatibility receipt: artifact path is empty",
		)
	}
	absoluteArtifactPath, err := filepath.Abs(artifactPath)
	if err != nil {
		return "", fmt.Errorf("resolve Intel artifact receipt path: %w", err)
	}
	if resolved == nil {
		return "", fmt.Errorf(
			"Intel artifact compatibility receipt: resolved artifact is nil",
		)
	}
	if resolved.ArtifactPath() != "" &&
		resolved.ArtifactPath() != absoluteArtifactPath {
		return "", fmt.Errorf(
			"Intel artifact compatibility receipt: resolved artifact path %q does not match %q",
			resolved.ArtifactPath(),
			absoluteArtifactPath,
		)
	}
	resolvedBytes, err := resolved.ArtifactBytes()
	if err != nil {
		return "", err
	}
	fileBytes, err := readTrustedRegularFile(
		absoluteArtifactPath,
		maxNativeArtifactCodegenArtifactBytes,
	)
	if err != nil {
		return "", fmt.Errorf("read Intel artifact for compatibility receipt: %w", err)
	}
	if !bytes.Equal(fileBytes, resolvedBytes) {
		return "", fmt.Errorf(
			"Intel artifact compatibility receipt: file bytes do not match resolved artifact",
		)
	}
	resolvedManifest, err := resolved.Manifest()
	if err != nil {
		return "", err
	}
	manifestPath := NativeArtifactCodegenManifestPath(absoluteArtifactPath)
	fileManifest, err := ReadNativeArtifactCodegenManifestFile(manifestPath)
	if err != nil {
		return "", fmt.Errorf(
			"read Intel artifact manifest for compatibility receipt: %w",
			err,
		)
	}
	if fileManifest != resolvedManifest {
		return "", fmt.Errorf(
			"Intel artifact compatibility receipt: sibling manifest does not match resolved artifact",
		)
	}
	receipt, err := NewIntelArtifactCompatibilityReceipt(resolved)
	if err != nil {
		return "", err
	}
	raw, err := MarshalIntelArtifactCompatibilityReceipt(receipt)
	if err != nil {
		return "", err
	}
	path := IntelArtifactCompatibilityReceiptPath(absoluteArtifactPath)
	if err := writeAtomicNativeSidecar(path, raw); err != nil {
		return "", err
	}
	return path, nil
}

func ReadIntelArtifactCompatibilityReceiptFile(
	path string,
) (IntelArtifactCompatibilityReceipt, error) {
	raw, err := readTrustedRegularFile(
		path,
		maxIntelArtifactCompatibilityReceiptBytes,
	)
	if err != nil {
		return IntelArtifactCompatibilityReceipt{}, err
	}
	return ParseIntelArtifactCompatibilityReceipt(raw)
}

func validateIntelArtifactCompatibilityReceipt(
	receipt IntelArtifactCompatibilityReceipt,
) error {
	if receipt.SchemaVersion != IntelArtifactCompatibilityReceiptSchemaV2 {
		return fmt.Errorf(
			"Intel artifact compatibility receipt schema_version is %q, want %q",
			receipt.SchemaVersion,
			IntelArtifactCompatibilityReceiptSchemaV2,
		)
	}
	if receipt.ArtifactManifestSchemaVersion !=
		NativeArtifactCodegenManifestSchemaV2 {
		return fmt.Errorf(
			"Intel artifact compatibility receipt artifact manifest schema is %q, want %q",
			receipt.ArtifactManifestSchemaVersion,
			NativeArtifactCodegenManifestSchemaV2,
		)
	}
	projection := NativeArtifactCodegenManifest{
		SchemaVersion:          receipt.ArtifactManifestSchemaVersion,
		TargetTriple:           receipt.TargetTriple,
		CodegenCacheVariant:    receipt.CodegenCacheVariant,
		ArtifactISARequirement: receipt.ArtifactISARequirement,
		CompilerVersion:        receipt.CompilerVersion,
		ArtifactSHA256:         receipt.ArtifactSHA256,
	}
	if err := validateNativeArtifactCodegenManifest(projection); err != nil {
		return fmt.Errorf("Intel artifact compatibility receipt: %w", err)
	}
	if err := validateIntelNativeArtifactTarget(receipt.TargetTriple); err != nil {
		return fmt.Errorf("Intel artifact compatibility receipt: %w", err)
	}
	if _, err := x64.IntelISATierForTargetFeatureCacheDiscriminator(
		receipt.CodegenCacheVariant,
	); err != nil {
		return fmt.Errorf("Intel artifact compatibility receipt: %w", err)
	}
	if err := validateCanonicalPrefixedSHA256(
		"Intel artifact compatibility receipt artifact_manifest_sha256",
		receipt.ArtifactManifestSHA256,
	); err != nil {
		return err
	}
	if err := validateCanonicalPrefixedSHA256(
		"Intel artifact compatibility receipt host_cpuid_snapshot_sha256",
		receipt.HostCPUIDSnapshotSHA256,
	); err != nil {
		return err
	}
	return nil
}

func canonicalPrefixedSHA256(raw []byte) string {
	digest := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(digest[:])
}

func validateCanonicalPrefixedSHA256(label string, value string) error {
	const prefix = "sha256:"
	if !strings.HasPrefix(value, prefix) {
		return fmt.Errorf("%s has no sha256 prefix", label)
	}
	digestText := strings.TrimPrefix(value, prefix)
	if digestText != strings.ToLower(digestText) {
		return fmt.Errorf("%s is not canonical", label)
	}
	digest, err := hex.DecodeString(digestText)
	if err != nil || len(digest) != sha256.Size {
		return fmt.Errorf("%s is invalid", label)
	}
	return nil
}

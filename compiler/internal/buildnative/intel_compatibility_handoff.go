package buildnative

import (
	"fmt"
	"path/filepath"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildapi"
)

// ValidatedIntelArtifactCompatibility seals the exact artifact bytes, their
// codegen manifest, the bound Intel host evidence, and the persisted
// compatibility receipt. Paths are diagnostic and do not authorize execution.
type ValidatedIntelArtifactCompatibility interface {
	Validate() error
	ArtifactPath() string
	ManifestPath() string
	ReceiptPath() string
	ArtifactBytes() ([]byte, error)
	Manifest() (NativeArtifactCodegenManifest, error)
	Receipt() (IntelArtifactCompatibilityReceipt, error)
	ReceiptBytes() ([]byte, error)
	ReceiptSHA256() (string, error)
	ValidateBuildStats(*buildapi.BuildStats) error
	ResolvedArtifact() (ResolvedIntelNativeArtifact, error)
	HostEvidence() (x64.CapturedIntelHostEvidence, error)
	HostSnapshotSHA256() (string, error)
	sealedValidatedIntelArtifactCompatibility()
}

type validatedIntelArtifactCompatibility struct {
	resolved    ResolvedIntelNativeArtifact
	receiptPath string
	receipt     IntelArtifactCompatibilityReceipt
}

func (h *validatedIntelArtifactCompatibility) sealedValidatedIntelArtifactCompatibility() {}

func (h *validatedIntelArtifactCompatibility) Validate() error {
	if h == nil {
		return fmt.Errorf("validated Intel artifact compatibility handoff is nil")
	}
	if h.resolved == nil {
		return fmt.Errorf(
			"validated Intel artifact compatibility handoff has no resolved artifact",
		)
	}
	return h.receipt.ValidateResolvedArtifact(h.resolved)
}

func (h *validatedIntelArtifactCompatibility) ArtifactPath() string {
	if h == nil || h.resolved == nil {
		return ""
	}
	return h.resolved.ArtifactPath()
}

func (h *validatedIntelArtifactCompatibility) ManifestPath() string {
	if h == nil || h.resolved == nil {
		return ""
	}
	return h.resolved.ManifestPath()
}

func (h *validatedIntelArtifactCompatibility) ReceiptPath() string {
	if h == nil {
		return ""
	}
	return h.receiptPath
}

func (h *validatedIntelArtifactCompatibility) ArtifactBytes() ([]byte, error) {
	if err := h.Validate(); err != nil {
		return nil, err
	}
	return h.resolved.ArtifactBytes()
}

func (h *validatedIntelArtifactCompatibility) Manifest() (
	NativeArtifactCodegenManifest,
	error,
) {
	if err := h.Validate(); err != nil {
		return NativeArtifactCodegenManifest{}, err
	}
	return h.resolved.Manifest()
}

func (h *validatedIntelArtifactCompatibility) Receipt() (
	IntelArtifactCompatibilityReceipt,
	error,
) {
	if err := h.Validate(); err != nil {
		return IntelArtifactCompatibilityReceipt{}, err
	}
	return h.receipt, nil
}

func (h *validatedIntelArtifactCompatibility) ReceiptBytes() ([]byte, error) {
	if err := h.Validate(); err != nil {
		return nil, err
	}
	return MarshalIntelArtifactCompatibilityReceipt(h.receipt)
}

func (h *validatedIntelArtifactCompatibility) ReceiptSHA256() (string, error) {
	if err := h.Validate(); err != nil {
		return "", err
	}
	return h.receipt.CanonicalSHA256()
}

// ValidateBuildStats requires every Intel artifact identity field in a build
// report to match this sealed persisted handoff. It does not trust paths as
// execution authorization.
func (h *validatedIntelArtifactCompatibility) ValidateBuildStats(
	stats *buildapi.BuildStats,
) error {
	if err := h.Validate(); err != nil {
		return err
	}
	if stats == nil {
		return fmt.Errorf("Intel artifact compatibility BuildStats is nil")
	}
	if h.ManifestPath() == "" || h.ReceiptPath() == "" {
		return fmt.Errorf(
			"Intel artifact compatibility BuildStats requires a persisted handoff",
		)
	}
	receiptDigest, err := h.ReceiptSHA256()
	if err != nil {
		return err
	}
	checks := []struct {
		label string
		got   string
		want  string
	}{
		{"codegen cache variant", stats.CodegenCacheVariant, h.receipt.CodegenCacheVariant},
		{
			"native artifact ISA requirement",
			stats.NativeArtifactISARequirement,
			h.receipt.ArtifactISARequirement,
		},
		{"compatibility receipt SHA-256", stats.IntelArtifactCompatibilityReceiptSHA256, receiptDigest},
		{
			"host CPUID snapshot SHA-256",
			stats.IntelHostCPUIDSnapshotSHA256,
			h.receipt.HostCPUIDSnapshotSHA256,
		},
		{"native artifact SHA-256", stats.NativeArtifactSHA256, h.receipt.ArtifactSHA256},
		{"compiler version", stats.CompilerVersion, h.receipt.CompilerVersion},
	}
	for _, check := range checks {
		if check.got != check.want {
			return fmt.Errorf(
				"Intel artifact compatibility BuildStats %s %q does not match sealed value %q",
				check.label,
				check.got,
				check.want,
			)
		}
	}
	paths := []struct {
		label string
		got   string
		want  string
	}{
		{"native artifact manifest path", stats.NativeArtifactCodegenManifestPath, h.ManifestPath()},
		{"compatibility receipt path", stats.IntelArtifactCompatibilityReceiptPath, h.ReceiptPath()},
	}
	for _, path := range paths {
		absolute, err := filepath.Abs(path.got)
		if err != nil {
			return fmt.Errorf(
				"resolve Intel artifact compatibility BuildStats %s: %w",
				path.label,
				err,
			)
		}
		if absolute != path.want {
			return fmt.Errorf(
				"Intel artifact compatibility BuildStats %s %q does not match sealed path %q",
				path.label,
				absolute,
				path.want,
			)
		}
	}
	return nil
}

func (h *validatedIntelArtifactCompatibility) ResolvedArtifact() (
	ResolvedIntelNativeArtifact,
	error,
) {
	if err := h.Validate(); err != nil {
		return nil, err
	}
	return h.resolved, nil
}

func (h *validatedIntelArtifactCompatibility) HostEvidence() (
	x64.CapturedIntelHostEvidence,
	error,
) {
	if err := h.Validate(); err != nil {
		return x64.CapturedIntelHostEvidence{}, err
	}
	return h.resolved.HostEvidence()
}

func (h *validatedIntelArtifactCompatibility) HostSnapshotSHA256() (
	string,
	error,
) {
	if err := h.Validate(); err != nil {
		return "", err
	}
	return h.resolved.HostSnapshotSHA256()
}

// LoadAndValidateIntelArtifactCompatibilityForCapturedHost reads the regular
// artifact plus its exact manifest and receipt siblings, then validates all
// three against the supplied sealed host receipt.
func LoadAndValidateIntelArtifactCompatibilityForCapturedHost(
	artifactPath string,
	evidence x64.CapturedIntelHostEvidence,
) (ValidatedIntelArtifactCompatibility, error) {
	resolved, err := LoadAndResolveIntelNativeArtifactForCapturedHost(
		artifactPath,
		evidence,
	)
	if err != nil {
		return nil, err
	}
	receiptPath := IntelArtifactCompatibilityReceiptPath(
		resolved.ArtifactPath(),
	)
	receipt, err := ReadIntelArtifactCompatibilityReceiptFile(receiptPath)
	if err != nil {
		return nil, fmt.Errorf(
			"read Intel artifact compatibility receipt sibling: %w",
			err,
		)
	}
	handoff := &validatedIntelArtifactCompatibility{
		resolved:    resolved,
		receiptPath: receiptPath,
		receipt:     receipt,
	}
	if err := handoff.Validate(); err != nil {
		return nil, err
	}
	return handoff, nil
}

// LoadAndValidateIntelArtifactCompatibilityForCurrentHost captures one fresh
// Intel receipt and validates the exact three-file handoff without execution.
func LoadAndValidateIntelArtifactCompatibilityForCurrentHost(
	artifactPath string,
) (ValidatedIntelArtifactCompatibility, error) {
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		return nil, fmt.Errorf(
			"capture current Intel host for compatibility receipt validation: %w",
			err,
		)
	}
	return LoadAndValidateIntelArtifactCompatibilityForCapturedHost(
		artifactPath,
		evidence,
	)
}

// ValidateIntelArtifactCompatibilityForHostSnapshot rehydrates the sealed
// host receipt from canonical bytes and validates an in-memory artifact,
// manifest, and compatibility receipt without probing the current host.
func ValidateIntelArtifactCompatibilityForHostSnapshot(
	receipt IntelArtifactCompatibilityReceipt,
	manifest NativeArtifactCodegenManifest,
	artifact []byte,
	hostSnapshot []byte,
) (ValidatedIntelArtifactCompatibility, error) {
	evidence, err := x64.ParseIntelHostEvidenceSnapshot(hostSnapshot)
	if err != nil {
		return nil, err
	}
	resolved, err := ResolveIntelNativeArtifactForCapturedHost(
		manifest,
		artifact,
		evidence,
	)
	if err != nil {
		return nil, err
	}
	handoff := &validatedIntelArtifactCompatibility{
		resolved: resolved,
		receipt:  receipt,
	}
	if err := handoff.Validate(); err != nil {
		return nil, err
	}
	return handoff, nil
}

// LoadAndValidateIntelArtifactCompatibilityForHostSnapshot validates the
// exact three-file artifact handoff with supplied canonical durable host
// evidence. It performs no current-host probe.
func LoadAndValidateIntelArtifactCompatibilityForHostSnapshot(
	artifactPath string,
	hostSnapshot []byte,
) (ValidatedIntelArtifactCompatibility, error) {
	evidence, err := x64.ParseIntelHostEvidenceSnapshot(hostSnapshot)
	if err != nil {
		return nil, err
	}
	return LoadAndValidateIntelArtifactCompatibilityForCapturedHost(
		artifactPath,
		evidence,
	)
}

// LoadAndValidateIntelArtifactCompatibilityForHostSnapshotFile reads a strict
// regular non-symlink snapshot file within the canonical format bound, then
// validates the exact artifact handoff without probing the current host.
func LoadAndValidateIntelArtifactCompatibilityForHostSnapshotFile(
	artifactPath string,
	hostSnapshotPath string,
) (ValidatedIntelArtifactCompatibility, error) {
	evidence, err := ReadIntelHostEvidenceSnapshotFile(hostSnapshotPath)
	if err != nil {
		return nil, err
	}
	return LoadAndValidateIntelArtifactCompatibilityForCapturedHost(
		artifactPath,
		evidence,
	)
}

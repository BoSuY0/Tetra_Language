package buildnative

import (
	"fmt"
	"path/filepath"
	"strings"

	"tetra_language/compiler/internal/backend/x64"
)

// ResolvedIntelNativeArtifact is a self-describing sealed handoff. It binds
// exact artifact bytes and their manifest requirement to a captured host
// receipt. It does not reconstruct or expose codegen authority from an
// artifact. Paths remain diagnostic and do not authorize execution of later
// file contents.
type ResolvedIntelNativeArtifact interface {
	Validate() error
	ArtifactPath() string
	ManifestPath() string
	ArtifactBytes() ([]byte, error)
	Manifest() (NativeArtifactCodegenManifest, error)
	HostEvidence() (x64.CapturedIntelHostEvidence, error)
	HostSnapshotSHA256() (string, error)
	sealedResolvedIntelNativeArtifact()
}

type resolvedIntelNativeArtifact struct {
	artifactPath string
	manifestPath string
	artifact     []byte
	manifest     NativeArtifactCodegenManifest
	hostEvidence x64.CapturedIntelHostEvidence
}

func (a *resolvedIntelNativeArtifact) sealedResolvedIntelNativeArtifact() {}

func (a *resolvedIntelNativeArtifact) Validate() error {
	if a == nil {
		return fmt.Errorf("resolved Intel native artifact is nil")
	}
	if err := validateNativeArtifactCodegenManifestForArtifact(
		a.manifest,
		a.artifact,
	); err != nil {
		return err
	}
	requiredTier, err := nativeArtifactRequiredIntelISATier(a.manifest)
	if err != nil {
		return err
	}
	host, err := a.hostEvidence.Profile()
	if err != nil {
		return err
	}
	supported, err := host.SupportsISATier(requiredTier)
	if err != nil {
		return err
	}
	if !supported {
		return fmt.Errorf(
			"native artifact ISA requirement tier %q exceeds host tier %q",
			requiredTier,
			host.ISATier,
		)
	}
	return nil
}

func (a *resolvedIntelNativeArtifact) ArtifactPath() string {
	if a == nil {
		return ""
	}
	return a.artifactPath
}

func (a *resolvedIntelNativeArtifact) ManifestPath() string {
	if a == nil {
		return ""
	}
	return a.manifestPath
}

func (a *resolvedIntelNativeArtifact) ArtifactBytes() ([]byte, error) {
	if err := a.Validate(); err != nil {
		return nil, err
	}
	return append([]byte(nil), a.artifact...), nil
}

func (a *resolvedIntelNativeArtifact) Manifest() (
	NativeArtifactCodegenManifest,
	error,
) {
	if err := a.Validate(); err != nil {
		return NativeArtifactCodegenManifest{}, err
	}
	return a.manifest, nil
}

func (a *resolvedIntelNativeArtifact) HostEvidence() (
	x64.CapturedIntelHostEvidence,
	error,
) {
	if err := a.Validate(); err != nil {
		return x64.CapturedIntelHostEvidence{}, err
	}
	return a.hostEvidence, nil
}

func (a *resolvedIntelNativeArtifact) HostSnapshotSHA256() (string, error) {
	if err := a.Validate(); err != nil {
		return "", err
	}
	return a.hostEvidence.CanonicalSnapshotSHA256()
}

// ResolveIntelNativeArtifactForCapturedHost uses an exact manifest ISA
// requirement when one exists and conservatively uses the persisted variant
// tier for an opaque artifact. It does not create codegen authority, choose a
// host tier, or dispatch code.
func ResolveIntelNativeArtifactForCapturedHost(
	manifest NativeArtifactCodegenManifest,
	artifact []byte,
	evidence x64.CapturedIntelHostEvidence,
) (ResolvedIntelNativeArtifact, error) {
	if err := validateNativeArtifactCodegenManifestForArtifact(
		manifest,
		artifact,
	); err != nil {
		return nil, err
	}
	resolved := &resolvedIntelNativeArtifact{
		artifact:     append([]byte(nil), artifact...),
		manifest:     manifest,
		hostEvidence: evidence,
	}
	if err := resolved.Validate(); err != nil {
		return nil, err
	}
	return resolved, nil
}

// ResolveIntelNativeArtifactForCurrentHost captures one fresh Intel receipt
// and resolves an in-memory artifact without executing or dispatching it.
func ResolveIntelNativeArtifactForCurrentHost(
	manifest NativeArtifactCodegenManifest,
	artifact []byte,
) (ResolvedIntelNativeArtifact, error) {
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		return nil, fmt.Errorf(
			"capture current Intel host for artifact resolution: %w",
			err,
		)
	}
	return ResolveIntelNativeArtifactForCapturedHost(
		manifest,
		artifact,
		evidence,
	)
}

// LoadAndResolveIntelNativeArtifactForCapturedHost reads one regular artifact
// and its exact sibling manifest, then resolves the sealed handoff without a
// caller-supplied selection or tier.
func LoadAndResolveIntelNativeArtifactForCapturedHost(
	artifactPath string,
	evidence x64.CapturedIntelHostEvidence,
) (ResolvedIntelNativeArtifact, error) {
	if strings.TrimSpace(artifactPath) == "" {
		return nil, fmt.Errorf("resolve Intel native artifact: artifact path is empty")
	}
	absoluteArtifactPath, err := filepath.Abs(artifactPath)
	if err != nil {
		return nil, fmt.Errorf("resolve Intel native artifact path: %w", err)
	}
	artifact, err := readTrustedRegularFile(
		absoluteArtifactPath,
		maxNativeArtifactCodegenArtifactBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("read Intel native artifact: %w", err)
	}
	manifestPath := NativeArtifactCodegenManifestPath(absoluteArtifactPath)
	manifest, err := ReadNativeArtifactCodegenManifestFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read Intel native artifact sibling manifest: %w", err)
	}
	resolved, err := ResolveIntelNativeArtifactForCapturedHost(
		manifest,
		artifact,
		evidence,
	)
	if err != nil {
		return nil, err
	}
	value, ok := resolved.(*resolvedIntelNativeArtifact)
	if !ok {
		return nil, fmt.Errorf("resolve Intel native artifact: unexpected handoff type")
	}
	value.artifactPath = absoluteArtifactPath
	value.manifestPath = manifestPath
	return value, nil
}

// LoadAndResolveIntelNativeArtifactForCurrentHost captures one fresh receipt
// and resolves the exact regular-file handoff without a caller-supplied tier.
func LoadAndResolveIntelNativeArtifactForCurrentHost(
	artifactPath string,
) (ResolvedIntelNativeArtifact, error) {
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		return nil, fmt.Errorf(
			"capture current Intel host for artifact resolution: %w",
			err,
		)
	}
	return LoadAndResolveIntelNativeArtifactForCapturedHost(
		artifactPath,
		evidence,
	)
}

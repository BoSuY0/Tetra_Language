package buildnative

import (
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/driver/buildapi"
	ctarget "tetra_language/compiler/target"
)

// BoundIntelCodegenSelection seals one explicit Intel codegen selection to
// the exact raw/profile host receipt that authorized it. The interface keeps
// callers from constructing or replacing either side of the binding.
type BoundIntelCodegenSelection interface {
	Validate() error
	Selection() (IntelCodegenSelection, error)
	HostEvidence() (x64.CapturedIntelHostEvidence, error)
	HostSnapshotSHA256() (string, error)
	ValidateArtifactVariant(artifactVariant string) error
	ValidateNativeArtifactManifest(
		manifest NativeArtifactCodegenManifest,
		artifact []byte,
	) error
	LoadAndValidateNativeArtifact(
		artifactPath string,
	) (ValidatedIntelNativeArtifact, error)
	sealedBoundIntelCodegenSelection()
}

type boundIntelCodegenSelectionProof struct {
	targetTriple       string
	cacheDiscriminator string
	hostSnapshotSHA256 string
}

type boundIntelCodegenSelection struct {
	selection    IntelCodegenSelection
	hostEvidence x64.CapturedIntelHostEvidence
	proof        boundIntelCodegenSelectionProof
}

func (b *boundIntelCodegenSelection) sealedBoundIntelCodegenSelection() {}

func (b *boundIntelCodegenSelection) Validate() error {
	if b == nil {
		return fmt.Errorf("bound Intel codegen selection is nil")
	}
	if err := b.selection.Validate(); err != nil {
		return fmt.Errorf("bound Intel codegen selection: %w", err)
	}
	fingerprint, err := b.hostEvidence.CanonicalSnapshotSHA256()
	if err != nil {
		return fmt.Errorf("bound Intel codegen selection: %w", err)
	}
	wantProof := boundIntelCodegenSelectionProof{
		targetTriple:       b.selection.TargetTriple(),
		cacheDiscriminator: b.selection.CacheDiscriminator(),
		hostSnapshotSHA256: fingerprint,
	}
	if b.proof != wantProof {
		return fmt.Errorf(
			"bound Intel codegen selection: selection or host receipt does not match sealed proof",
		)
	}
	supported, err := b.selection.SupportsCapturedIntelHost(b.hostEvidence)
	if err != nil {
		return fmt.Errorf("bound Intel codegen selection: %w", err)
	}
	if !supported {
		return fmt.Errorf(
			"bound Intel codegen selection: host does not support variant %q",
			b.selection.CacheDiscriminator(),
		)
	}
	return nil
}

func (b *boundIntelCodegenSelection) Selection() (
	IntelCodegenSelection,
	error,
) {
	if err := b.Validate(); err != nil {
		return IntelCodegenSelection{}, err
	}
	return cloneCodegenSelection(b.selection), nil
}

func (b *boundIntelCodegenSelection) HostEvidence() (
	x64.CapturedIntelHostEvidence,
	error,
) {
	if err := b.Validate(); err != nil {
		return x64.CapturedIntelHostEvidence{}, err
	}
	return b.hostEvidence, nil
}

func (b *boundIntelCodegenSelection) HostSnapshotSHA256() (string, error) {
	if err := b.Validate(); err != nil {
		return "", err
	}
	return b.proof.hostSnapshotSHA256, nil
}

func (b *boundIntelCodegenSelection) ValidateArtifactVariant(
	artifactVariant string,
) error {
	if err := b.Validate(); err != nil {
		return err
	}
	return b.selection.ValidateArtifactForCapturedIntelHost(
		artifactVariant,
		b.hostEvidence,
	)
}

func (b *boundIntelCodegenSelection) ValidateNativeArtifactManifest(
	manifest NativeArtifactCodegenManifest,
	artifact []byte,
) error {
	if err := b.Validate(); err != nil {
		return err
	}
	return b.selection.ValidateNativeArtifactManifestForCapturedIntelHost(
		manifest,
		artifact,
		b.hostEvidence,
	)
}

func (b *boundIntelCodegenSelection) LoadAndValidateNativeArtifact(
	artifactPath string,
) (ValidatedIntelNativeArtifact, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}
	return b.selection.LoadAndValidateNativeArtifactForCapturedIntelHost(
		artifactPath,
		b.hostEvidence,
	)
}

func cloneCodegenSelection(selection CodegenSelection) CodegenSelection {
	cloned := selection
	cloned.options = selection.Options()
	return cloned
}

func bindIntelCodegenSelectionToCapturedHost(
	selection IntelCodegenSelection,
	evidence x64.CapturedIntelHostEvidence,
) (BoundIntelCodegenSelection, error) {
	if err := selection.Validate(); err != nil {
		return nil, err
	}
	fingerprint, err := evidence.CanonicalSnapshotSHA256()
	if err != nil {
		return nil, err
	}
	bound := &boundIntelCodegenSelection{
		selection:    cloneCodegenSelection(selection),
		hostEvidence: evidence,
		proof: boundIntelCodegenSelectionProof{
			targetTriple:       selection.TargetTriple(),
			cacheDiscriminator: selection.CacheDiscriminator(),
			hostSnapshotSHA256: fingerprint,
		},
	}
	if err := bound.Validate(); err != nil {
		return nil, err
	}
	return bound, nil
}

// IntelCodegenSelectionForCapturedHost creates an explicit tier selection and
// seals it to one captured receipt. It never chooses the tier implicitly.
func IntelCodegenSelectionForCapturedHost(
	tgt ctarget.Target,
	opt buildapi.BuildOptions,
	evidence x64.CapturedIntelHostEvidence,
	tier x64.IntelISATier,
) (BoundIntelCodegenSelection, error) {
	profile, err := evidence.Profile()
	if err != nil {
		return nil, err
	}
	selection, err := IntelCodegenSelectionForProfile(tgt, opt, profile, tier)
	if err != nil {
		return nil, err
	}
	return bindIntelCodegenSelectionToCapturedHost(selection, evidence)
}

// IntelCodegenSelectionForCurrentHost captures one Intel receipt, applies only
// the caller's explicit tier, and returns the sealed selection/receipt pair.
func IntelCodegenSelectionForCurrentHost(
	tgt ctarget.Target,
	opt buildapi.BuildOptions,
	tier x64.IntelISATier,
) (BoundIntelCodegenSelection, error) {
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		return nil, err
	}
	return IntelCodegenSelectionForCapturedHost(tgt, opt, evidence, tier)
}

// CPUSelectionForCurrentHost selects a checked tier for a Linux x64 executable.
// Explicit tiers are limited to those supported by the current CPU and OS.
func CPUSelectionForCurrentHost(
	tgt ctarget.Target, opt buildapi.BuildOptions,
) (BoundIntelCodegenSelection, error) {
	var tier x64.IntelISATier
	switch opt.CPU {
	case "native":
	case "sse4.1":
		tier = x64.IntelISATierSSE41
	case "avx2":
		tier = x64.IntelISATierAVX2
	case "avx512f":
		tier = x64.IntelISATierAVX512F
	default:
		return nil, fmt.Errorf("unknown CPU tier %q; use baseline, native, sse4.1, avx2 or avx512f",
			opt.CPU)
	}
	if tgt.Triple != "linux-x64" || opt.Emit != buildapi.EmitExe || opt.InterfaceOnly ||
		opt.Freestanding || opt.UsesSystemLinker() {
		return nil, fmt.Errorf("--cpu=%s requires a Linux x64 executable and the internal linker",
			opt.CPU)
	}
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		return nil, fmt.Errorf("--cpu=%s: %w", opt.CPU, err)
	}
	if tier == "" {
		profile, err := evidence.Profile()
		if err != nil {
			return nil, err
		}
		tier = profile.ISATier
	}
	return IntelCodegenSelectionForCapturedHost(tgt, opt, evidence, tier)
}

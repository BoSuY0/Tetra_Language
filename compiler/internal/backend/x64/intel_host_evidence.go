package x64

import (
	"crypto/sha256"
	"fmt"
)

// CapturedIntelHostEvidence seals one raw CPUID snapshot together with the
// profile resolved from that exact capture. A stored canonical snapshot hash
// also detects drift in raw fields that do not change the derived profile. Its
// accessors return independent values so callers cannot mutate the receipt.
type CapturedIntelHostEvidence struct {
	snapshot       IntelCPUIDSnapshot
	profile        IntelTargetProfile
	snapshotSHA256 string
}

// CaptureHostIntelTargetEvidence captures and validates one current-host
// snapshot. It does not select a code-generation tier or dispatch code.
func CaptureHostIntelTargetEvidence() (CapturedIntelHostEvidence, error) {
	snapshot, err := captureHostIntelCPUIDSnapshot()
	if err != nil {
		return CapturedIntelHostEvidence{}, fmt.Errorf(
			"capture current Intel CPUID snapshot: %w",
			err,
		)
	}
	evidence, err := ResolveIntelHostEvidence(snapshot)
	if err != nil {
		return CapturedIntelHostEvidence{}, fmt.Errorf(
			"validate current Intel CPUID snapshot: %w",
			err,
		)
	}
	return evidence, nil
}

// ResolveIntelHostEvidence seals deterministic or parsed raw evidence with
// the exact profile resolved from it.
func ResolveIntelHostEvidence(
	snapshot IntelCPUIDSnapshot,
) (CapturedIntelHostEvidence, error) {
	profile, err := ResolveIntelTargetProfile(snapshot)
	if err != nil {
		return CapturedIntelHostEvidence{}, err
	}
	snapshotSHA256, err := intelCPUIDSnapshotSHA256(snapshot)
	if err != nil {
		return CapturedIntelHostEvidence{}, err
	}
	return CapturedIntelHostEvidence{
		snapshot:       snapshot,
		profile:        profile,
		snapshotSHA256: snapshotSHA256,
	}, nil
}

// ParseIntelHostEvidenceSnapshot rehydrates a sealed raw/profile receipt from
// strict canonical durable snapshot bytes. It does not probe the current host.
func ParseIntelHostEvidenceSnapshot(
	raw []byte,
) (CapturedIntelHostEvidence, error) {
	snapshot, err := ParseIntelCPUIDSnapshot(raw)
	if err != nil {
		return CapturedIntelHostEvidence{}, err
	}
	return ResolveIntelHostEvidence(snapshot)
}

// CaptureHostIntelCPUIDSnapshot returns a validated raw snapshot that a caller
// can persist with MarshalIntelCPUIDSnapshot.
func CaptureHostIntelCPUIDSnapshot() (IntelCPUIDSnapshot, error) {
	evidence, err := CaptureHostIntelTargetEvidence()
	if err != nil {
		return IntelCPUIDSnapshot{}, err
	}
	return evidence.Snapshot()
}

func (e CapturedIntelHostEvidence) Validate() error {
	snapshotSHA256, err := intelCPUIDSnapshotSHA256(e.snapshot)
	if err != nil {
		return fmt.Errorf("captured Intel host evidence: %w", err)
	}
	if e.snapshotSHA256 == "" || e.snapshotSHA256 != snapshotSHA256 {
		return fmt.Errorf(
			"captured Intel host evidence: exact raw snapshot fingerprint does not match sealed receipt",
		)
	}
	resolved, err := ResolveIntelTargetProfile(e.snapshot)
	if err != nil {
		return fmt.Errorf("captured Intel host evidence: %w", err)
	}
	if e.profile.profileProof == "" ||
		e.profile.profileProof != intelTargetProfileProof(e.profile) ||
		e.profile.profileProof != resolved.profileProof {
		return fmt.Errorf(
			"captured Intel host evidence: profile does not match captured snapshot",
		)
	}
	return nil
}

func (e CapturedIntelHostEvidence) Snapshot() (IntelCPUIDSnapshot, error) {
	if err := e.Validate(); err != nil {
		return IntelCPUIDSnapshot{}, err
	}
	return e.snapshot, nil
}

func (e CapturedIntelHostEvidence) Profile() (IntelTargetProfile, error) {
	if err := e.Validate(); err != nil {
		return IntelTargetProfile{}, err
	}
	return e.profile.ValidatedCopy()
}

func (e CapturedIntelHostEvidence) CanonicalSnapshot() ([]byte, error) {
	snapshot, err := e.Snapshot()
	if err != nil {
		return nil, err
	}
	return MarshalIntelCPUIDSnapshot(snapshot)
}

// CanonicalSnapshotSHA256 returns a stable identity for the exact canonical
// snapshot sealed by this receipt.
func (e CapturedIntelHostEvidence) CanonicalSnapshotSHA256() (string, error) {
	if err := e.Validate(); err != nil {
		return "", err
	}
	return e.snapshotSHA256, nil
}

func intelCPUIDSnapshotSHA256(snapshot IntelCPUIDSnapshot) (string, error) {
	raw, err := MarshalIntelCPUIDSnapshot(snapshot)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return fmt.Sprintf("sha256:%x", sum), nil
}

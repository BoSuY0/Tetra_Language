package buildnative

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/compiler/internal/backend/x64"
)

// WriteIntelHostEvidenceSnapshotFile explicitly persists canonical raw Intel
// host evidence with private permissions. It is never called implicitly by a
// build because raw CPUID configuration can be sensitive audit data.
func WriteIntelHostEvidenceSnapshotFile(
	path string,
	evidence x64.CapturedIntelHostEvidence,
) (string, error) {
	absolutePath, err := trustedIntelHostSnapshotOutputPath(path)
	if err != nil {
		return "", err
	}
	raw, err := evidence.CanonicalSnapshot()
	if err != nil {
		return "", err
	}
	if err := writeAtomicNativeSidecarMode(absolutePath, raw, 0o600); err != nil {
		return "", err
	}
	rehydrated, err := ReadIntelHostEvidenceSnapshotFile(absolutePath)
	if err != nil {
		return "", err
	}
	want, err := evidence.CanonicalSnapshotSHA256()
	if err != nil {
		return "", err
	}
	got, err := rehydrated.CanonicalSnapshotSHA256()
	if err != nil {
		return "", err
	}
	if got != want {
		return "", fmt.Errorf(
			"Intel host snapshot file fingerprint %q does not match receipt %q",
			got,
			want,
		)
	}
	return absolutePath, nil
}

// ReadIntelHostEvidenceSnapshotFile reads one bounded regular non-symlink file
// and rehydrates its strict canonical bytes into a sealed host receipt.
func ReadIntelHostEvidenceSnapshotFile(
	path string,
) (x64.CapturedIntelHostEvidence, error) {
	if strings.TrimSpace(path) == "" {
		return x64.CapturedIntelHostEvidence{}, fmt.Errorf(
			"Intel host snapshot path is empty",
		)
	}
	raw, err := readTrustedRegularFile(
		path,
		int64(x64.MaxIntelCPUIDSnapshotDocumentBytes),
	)
	if err != nil {
		return x64.CapturedIntelHostEvidence{}, fmt.Errorf(
			"read Intel host snapshot: %w",
			err,
		)
	}
	evidence, err := x64.ParseIntelHostEvidenceSnapshot(raw)
	if err != nil {
		return x64.CapturedIntelHostEvidence{}, fmt.Errorf(
			"parse Intel host snapshot: %w",
			err,
		)
	}
	return evidence, nil
}

func trustedIntelHostSnapshotOutputPath(path string) (string, error) {
	if strings.TrimSpace(path) == "" || strings.TrimSpace(path) != path {
		return "", fmt.Errorf("Intel host snapshot output path is not canonical")
	}
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve Intel host snapshot output path: %w", err)
	}
	parent := filepath.Dir(absolutePath)
	evaluatedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", fmt.Errorf("resolve Intel host snapshot output parent: %w", err)
	}
	if filepath.Clean(evaluatedParent) != filepath.Clean(parent) {
		return "", fmt.Errorf(
			"Intel host snapshot output parent must not contain a symbolic link",
		)
	}
	parentInfo, err := os.Lstat(parent)
	if err != nil {
		return "", fmt.Errorf("inspect Intel host snapshot output parent: %w", err)
	}
	if !parentInfo.IsDir() {
		return "", fmt.Errorf("Intel host snapshot output parent is not a directory")
	}
	info, err := os.Lstat(absolutePath)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf(
				"Intel host snapshot output must not be a symbolic link",
			)
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf(
				"Intel host snapshot output must be a regular file",
			)
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("inspect Intel host snapshot output: %w", err)
	}
	return absolutePath, nil
}

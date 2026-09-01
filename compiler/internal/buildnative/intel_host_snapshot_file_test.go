package buildnative

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
)

func TestIntelHostEvidenceSnapshotFileRoundTripIsPrivateAndSealed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "host.tcpuid.json")
	evidence := mustArtifactManifestIntelAVX2Evidence(t)
	writtenPath, err := WriteIntelHostEvidenceSnapshotFile(path, evidence)
	if err != nil {
		t.Fatalf("WriteIntelHostEvidenceSnapshotFile: %v", err)
	}
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("filepath.Abs: %v", err)
	}
	if writtenPath != absolutePath {
		t.Fatalf("written host snapshot path = %q, want %q", writtenPath, absolutePath)
	}
	info, err := os.Lstat(writtenPath)
	if err != nil {
		t.Fatalf("Lstat host snapshot: %v", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		t.Fatalf("host snapshot mode = %v", info.Mode())
	}
	rehydrated, err := ReadIntelHostEvidenceSnapshotFile(writtenPath)
	if err != nil {
		t.Fatalf("ReadIntelHostEvidenceSnapshotFile: %v", err)
	}
	wantFingerprint, err := evidence.CanonicalSnapshotSHA256()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshotSHA256: %v", err)
	}
	gotFingerprint, err := rehydrated.CanonicalSnapshotSHA256()
	if err != nil || gotFingerprint != wantFingerprint {
		t.Fatalf("rehydrated file fingerprint = %q, %v", gotFingerprint, err)
	}
	raw, err := os.ReadFile(writtenPath)
	if err != nil {
		t.Fatalf("read written snapshot bytes: %v", err)
	}
	wantRaw, err := evidence.CanonicalSnapshot()
	if err != nil || !bytes.Equal(raw, wantRaw) {
		t.Fatalf("written canonical snapshot = %q, %v", raw, err)
	}
}

func TestIntelHostEvidenceSnapshotFileRejectsIndirectionAndUnsafeInputs(t *testing.T) {
	dir := t.TempDir()
	evidence := mustArtifactManifestIntelAVX2Evidence(t)
	targetPath := filepath.Join(dir, "target")
	targetBytes := []byte("do-not-overwrite")
	if err := os.WriteFile(targetPath, targetBytes, 0o600); err != nil {
		t.Fatalf("write symlink target: %v", err)
	}
	finalLink := filepath.Join(dir, "host-link.tcpuid.json")
	if err := os.Symlink(targetPath, finalLink); err == nil {
		if _, err := WriteIntelHostEvidenceSnapshotFile(finalLink, evidence); err == nil ||
			!strings.Contains(err.Error(), "symbolic link") {
			t.Fatalf("final symlink writer error = %v", err)
		}
		got, readErr := os.ReadFile(targetPath)
		if readErr != nil || !bytes.Equal(got, targetBytes) {
			t.Fatalf("symlink target changed = %q, %v", got, readErr)
		}
		if _, err := ReadIntelHostEvidenceSnapshotFile(finalLink); err == nil ||
			!strings.Contains(err.Error(), "symbolic link") {
			t.Fatalf("final symlink reader error = %v", err)
		}
	}

	realParent := filepath.Join(dir, "real")
	if err := os.Mkdir(realParent, 0o700); err != nil {
		t.Fatalf("mkdir real parent: %v", err)
	}
	linkedParent := filepath.Join(dir, "linked")
	if err := os.Symlink(realParent, linkedParent); err == nil {
		if _, err := WriteIntelHostEvidenceSnapshotFile(
			filepath.Join(linkedParent, "host.tcpuid.json"),
			evidence,
		); err == nil || !strings.Contains(err.Error(), "parent") {
			t.Fatalf("symlink parent writer error = %v", err)
		}
	}

	oversized := filepath.Join(dir, "oversized.tcpuid.json")
	if err := os.WriteFile(
		oversized,
		bytes.Repeat([]byte("x"), x64.MaxIntelCPUIDSnapshotDocumentBytes+1),
		0o600,
	); err != nil {
		t.Fatalf("write oversized snapshot: %v", err)
	}
	if _, err := ReadIntelHostEvidenceSnapshotFile(oversized); err == nil ||
		!strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized snapshot reader error = %v", err)
	}

	zeroPath := filepath.Join(dir, "zero.tcpuid.json")
	if _, err := WriteIntelHostEvidenceSnapshotFile(
		zeroPath,
		x64.CapturedIntelHostEvidence{},
	); err == nil {
		t.Fatal("snapshot writer accepted zero host evidence")
	}
	if _, err := os.Lstat(zeroPath); !os.IsNotExist(err) {
		t.Fatalf("zero evidence created output: %v", err)
	}
}

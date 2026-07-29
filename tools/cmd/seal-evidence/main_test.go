package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
)

func TestRunRehearsesAndWritesClaimBlindSeal(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeEnvelope(t, root, "b/evidence.json", "V1-002")
	writeEnvelope(t, root, "a/evidence.json", "V1-001")
	if err := os.WriteFile(filepath.Join(root, "raw.json"), []byte(`{"schema":"tetra.raw.v1"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var rehearsal, stderr bytes.Buffer
	if code := run([]string{"--rehearsal", root}, &rehearsal, &stderr); code != 0 {
		t.Fatalf("rehearsal code=%d stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(root, sealFilename)); !os.IsNotExist(err) {
		t.Fatalf("rehearsal wrote seal: %v", err)
	}
	var preview Seal
	if err := json.Unmarshal(bytes.TrimSpace(rehearsal.Bytes()), &preview); err != nil {
		t.Fatal(err)
	}
	if !preview.ClaimBlind || preview.EntryCount != 2 ||
		preview.Entries[0].Locator != "a/evidence.json" || preview.Entries[1].Locator != "b/evidence.json" {
		t.Fatalf("preview = %+v", preview)
	}

	var stdout bytes.Buffer
	stderr.Reset()
	if code := run([]string{"--root", root}, &stdout, &stderr); code != 0 {
		t.Fatalf("write code=%d stderr=%s", code, stderr.String())
	}
	sealed, err := os.ReadFile(filepath.Join(root, sealFilename))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.TrimSpace(stdout.Bytes()), sealed) || !bytes.Equal(bytes.TrimSpace(rehearsal.Bytes()), sealed) {
		t.Fatal("rehearsal, persisted seal and stdout differ")
	}
}

func TestRunRejectsSealOverwrite(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeEnvelope(t, root, "evidence.json", "V1-001")
	if err := os.WriteFile(filepath.Join(root, sealFilename), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--root", root}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "already exists") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func writeEnvelope(t *testing.T, root, relative, taskID string) {
	t.Helper()
	zero := strings.Repeat("0", 64)
	binding := []envelope.DigestBinding{{ID: "binding", SHA256: zero}}
	document := envelope.Document{
		Schema: envelope.SchemaID, TaskID: taskID, RunID: strings.ToLower(taskID) + "-run",
		SourceCommit: strings.Repeat("a", 40), SourceTreeSHA256: zero, SourceWorktreeClean: true,
		ScopedInputRootSHA256: zero, ProducerIdentity: "test-producer", Argv: []string{"test-producer"},
		EnvironmentBindings: binding, DecisionBindings: binding, ABIBindings: binding,
		SchemaBindings: binding, ToolchainBindings: binding, ProfileBindings: binding,
		Outputs:              []envelope.OutputDigest{{Locator: "reports/" + strings.ToLower(taskID) + ".json", Kind: "FILE", BytesU64: "1", SHA256: zero}},
		ParentEvidenceSHA256: []string{}, RawEvidenceRootSHA256: zero, Verdict: "PASS",
		Nonclaims: []string{"TEST_ONLY"}, EnvelopeRootSHA256: zero,
	}
	raw, err := envelope.SealRoot(document)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

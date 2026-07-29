package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
)

func TestRunValidatesEnvelopeFile(t *testing.T) {
	t.Parallel()
	zero := strings.Repeat("0", 64)
	binding := []envelope.DigestBinding{{ID: "binding", SHA256: zero}}
	document := envelope.Document{
		Schema: "tetra.release.evidence-envelope.v1", TaskID: "V1-999", RunID: "v1-999-run",
		SourceCommit: strings.Repeat("a", 40), SourceTreeSHA256: zero, SourceWorktreeClean: true,
		ScopedInputRootSHA256: zero, ProducerIdentity: "test-producer", Argv: []string{"test-producer"},
		EnvironmentBindings: binding, DecisionBindings: binding, ABIBindings: binding,
		SchemaBindings: binding, ToolchainBindings: binding, ProfileBindings: binding,
		Outputs:              []envelope.OutputDigest{{Locator: "reports/test.json", Kind: "FILE", BytesU64: "1", SHA256: zero}},
		ParentEvidenceSHA256: []string{}, RawEvidenceRootSHA256: zero, Verdict: "PASS",
		Nonclaims: []string{"TEST_ONLY"}, EnvelopeRootSHA256: zero,
	}
	raw, err := envelope.SealRoot(document)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "evidence.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--input", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if !bytes.Equal(stdout.Bytes(), append(raw, '\n')) {
		t.Fatalf("stdout differs from canonical envelope")
	}
}

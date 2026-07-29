package envelope

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateAcceptsCanonicalRootBoundEnvelope(t *testing.T) {
	t.Parallel()
	document := validEnvelope()
	raw, err := SealRoot(document)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Validate(raw)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.EnvelopeRootSHA256 == strings.Repeat("0", 64) {
		t.Fatal("sealed envelope retained the zero root placeholder")
	}
}

func TestValidateRejectsDirtySourceAndStaleRoot(t *testing.T) {
	t.Parallel()
	document := validEnvelope()
	document.SourceWorktreeClean = false
	raw, err := SealRoot(document)
	if err == nil || raw != nil {
		t.Fatalf("dirty source sealed: raw=%q err=%v", raw, err)
	}

	document = validEnvelope()
	raw, err = SealRoot(document)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	value["task_id"] = "V1-998"
	tampered, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Validate(tampered); err == nil || !strings.Contains(err.Error(), "root") {
		t.Fatalf("tampered root error = %v", err)
	}
}

func TestStandaloneSchemaContainsClosedEnvelopeDefinition(t *testing.T) {
	t.Parallel()
	schemaPath := filepath.Join("..", "..", "..", "..", "docs", "contracts", "release", "evidence-envelope.v1.schema.json")
	raw, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" ||
		schema["$id"] != "https://tetra-lang.org/schemas/release/evidence-envelope.v1.schema.json" ||
		schema["additionalProperties"] != false {
		t.Fatalf("standalone schema identity/closure = %+v", schema)
	}
	required, ok := schema["required"].([]any)
	if !ok || len(required) != 21 {
		t.Fatalf("required field count = %d, want 21", len(required))
	}
}

func validEnvelope() Document {
	zero := strings.Repeat("0", 64)
	binding := []DigestBinding{{ID: "binding", SHA256: zero}}
	return Document{
		Schema: "tetra.release.evidence-envelope.v1", TaskID: "V1-999", RunID: "v1-999-run",
		SourceCommit: strings.Repeat("a", 40), SourceTreeSHA256: zero, SourceWorktreeClean: true,
		ScopedInputRootSHA256: zero, ProducerIdentity: "test-producer", Argv: []string{"test-producer"},
		EnvironmentBindings: binding, DecisionBindings: binding, ABIBindings: binding,
		SchemaBindings: binding, ToolchainBindings: binding, ProfileBindings: binding,
		Outputs:              []OutputDigest{{Locator: "reports/test.json", Kind: "FILE", BytesU64: "1", SHA256: zero}},
		ParentEvidenceSHA256: []string{}, RawEvidenceRootSHA256: zero, Verdict: "PASS",
		Nonclaims: []string{"TEST_ONLY"}, EnvelopeRootSHA256: zero,
	}
}

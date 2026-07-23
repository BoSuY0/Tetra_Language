package nativebootstrapcontract

import (
	"strings"
	"testing"
)

func TestValidateDocumentReplaysNestedIdentities(t *testing.T) {
	limits := LimitProfile("TEST_V1", 1024)
	nonclaims := NonclaimSet([]string{"NO_EXTERNAL_PUBLICATION"})
	body := map[string]any{
		"schema":    "https://tetra-lang.org/schemas/release/validation-report.v1.schema.json",
		"validator": "test", "validator_sha256": strings.Repeat("0", 64),
		"subject": "TEST", "subject_id": strings.Repeat("1", 64),
		"input_set_id": strings.Repeat("2", 64), "check_count": 0,
		"checks": []any{}, "mismatch_count": 0, "result": "PASS",
		"failure": nil, "limits": limits, "nonclaims": nonclaims,
	}
	body["report_id"] = ObjectID("tetra.release.validation-report.v1", body)
	raw := Canonical(body)
	if _, err := ValidateDocument(raw, body["schema"].(string), 1<<20); err != nil {
		t.Fatal(err)
	}
	mutated := append([]byte(nil), raw...)
	needle := []byte(limits["limits_id"].(string))
	index := strings.Index(string(mutated), string(needle))
	if index < 0 {
		t.Fatal("nested limits identity absent")
	}
	mutated[index] = 'f'
	if _, err := ValidateDocument(mutated, body["schema"].(string), 1<<20); err == nil {
		t.Fatal("nested identity mutation accepted")
	}
}

func TestValidateDocumentRejectsDuplicateKey(t *testing.T) {
	raw := []byte(`{"schema":"x","schema":"x"}`)
	if _, err := ValidateDocument(raw, "x", 1024); err == nil {
		t.Fatal("duplicate key accepted")
	}
}

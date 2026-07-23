package nativebootstrapcontract

import (
	"os"
	"path/filepath"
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

func TestFindRustSignatureFromV14Plan(t *testing.T) {
	path := filepath.Join("..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-acquisition-plan.v1.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(raw, SchemaPrefix+"native-bootstrap-acquisition-plan.v1.schema.json", 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := FindRustSignature(document.Value)
	if err != nil {
		t.Fatal(err)
	}
	if signature["sha256"] != "14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017" {
		t.Fatalf("unexpected Rust signature: %v", signature["sha256"])
	}
}

func TestDeriveRecipeV2ReplacesPlanWithLockedRows(t *testing.T) {
	recipe := map[string]any{"schema": SchemaPrefix + "native-bootstrap-recipe.v3.schema.json", "recipe_id": "old", "acquisition_plan": map[string]any{"plan_id": "plan"}, "decision_id": "D"}
	lock := map[string]any{"schema": SchemaPrefix + "native-bootstrap-source-lock.v2.schema.json", "rows": []any{map[string]any{"source_id": "S"}}}
	derived, err := DeriveRecipeV2(recipe, lock)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := derived["acquisition_plan"]; ok {
		t.Fatal("acquisition plan retained in runtime recipe")
	}
	if derived["schema"] != SchemaPrefix+"native-bootstrap-recipe.v2.schema.json" {
		t.Fatal("runtime recipe schema mismatch")
	}
	if !IsSHA256(derived["recipe_id"].(string)) {
		t.Fatal("runtime recipe identity absent")
	}
}

func TestValidateDocumentRejectsDuplicateKey(t *testing.T) {
	raw := []byte(`{"schema":"x","schema":"x"}`)
	if _, err := ValidateDocument(raw, "x", 1024); err == nil {
		t.Fatal("duplicate key accepted")
	}
}

package nativebootstrapcontract

import (
	"encoding/json"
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

func TestCanonicalPreservesRFC8785HTMLCharacters(t *testing.T) {
	raw := Canonical(map[string]any{"edge": "A->B", "comparison": "A<B&C"})
	if string(raw) != `{"comparison":"A<B&C","edge":"A->B"}` {
		t.Fatalf("canonical JSON = %s", raw)
	}
}

func loadExecutableRecipeFixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join("..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v4.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(raw, SchemaPrefix+"native-bootstrap-recipe.v4.schema.json", 4<<20)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV5Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v5.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v5.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV6Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v6.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v6.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV7Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v7.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v7.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV8Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v8.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v8.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV9Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v9.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v9.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV10Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v10.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v10.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV11Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v11.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v11.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV12Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v12.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v12.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV13Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v13.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v13.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV14Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v14.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v14.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV15Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v15.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v15.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV16Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v16.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v16.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV17Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v17.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v17.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV18Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v18.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v18.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV19Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v19.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v19.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV20Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v20.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v20.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV21Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v21.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v21.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV22Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v22.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v22.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV23Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v23.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v23.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV24Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v24.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v24.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV25Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v25.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v25.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV26Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v26.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v26.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV27Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v27.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v27.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV28Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v28.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v28.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV29Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v29.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v29.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV30Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v30.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v30.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV31Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v31.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v31.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV32Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v32.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v32.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV33Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v33.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v33.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV34Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v34.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v34.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV35Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v35.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v35.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV36Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v36.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v36.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV37Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v37.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v37.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV38Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v38.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v38.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV39Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v39.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v39.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV40Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v40.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v40.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV41Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v41.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v41.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV42Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v42.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v42.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV43Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v43.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v43.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV44Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v44.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v44.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV45Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v45.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v45.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV46Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v46.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v46.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV47Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v47.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v47.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func loadExecutableRecipeV48Fixture(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v48.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ValidateDocument(
		raw, SchemaPrefix+"native-bootstrap-recipe.v48.schema.json", 4<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return document.Value
}

func cloneFixture(t *testing.T, value map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func sourceLockForRecipe(t *testing.T, recipe map[string]any) map[string]any {
	t.Helper()
	seen := map[string]string{}
	commands, err := Array(recipe, "command_rows")
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range commands {
		row := raw.(map[string]any)
		inputs, _ := Array(row, "inputs")
		for _, inputRaw := range inputs {
			input := inputRaw.(map[string]any)
			if input["kind"] == "SOURCE_LOCK_MEMBER" {
				seen[input["source_id"].(string)] = input["expected_sha256"].(string)
			}
		}
	}
	rows := make([]any, 0, len(seen))
	for sourceID, digest := range seen {
		rows = append(rows, map[string]any{"source_id": sourceID, "sha256": digest})
	}
	return map[string]any{"rows": rows}
}

func TestValidateExecutableRecipeV4RejectsZeroCommands(t *testing.T) {
	recipe := cloneFixture(t, loadExecutableRecipeFixture(t))
	recipe["command_row_count"] = json.Number("0")
	recipe["command_rows"] = []any{}
	if err := ValidateExecutableRecipeV4(recipe, sourceLockForRecipe(t, loadExecutableRecipeFixture(t))); err == nil {
		t.Fatal("zero-command recipe accepted")
	}
}

func TestValidateExecutableRecipeV4RejectsMissingCompilerStage(t *testing.T) {
	recipe := cloneFixture(t, loadExecutableRecipeFixture(t))
	commands, _ := Array(recipe, "command_rows")
	for _, raw := range commands {
		row := raw.(map[string]any)
		if row["stage"] == "RUST_1_96_0" {
			row["stage"] = "RUST_1_96_0_MISSING"
		}
	}
	if err := ValidateExecutableRecipeV4(recipe, sourceLockForRecipe(t, loadExecutableRecipeFixture(t))); err == nil {
		t.Fatal("recipe missing a compiler stage accepted")
	}
}

func TestValidateExecutableRecipeV4RejectsCompilerDigestMismatch(t *testing.T) {
	original := loadExecutableRecipeFixture(t)
	recipe := cloneFixture(t, original)
	commands, _ := Array(recipe, "command_rows")
	for _, raw := range commands {
		row := raw.(map[string]any)
		if row["phase"] != "RUST" {
			continue
		}
		inputs, _ := Array(row, "inputs")
		for _, inputRaw := range inputs {
			input := inputRaw.(map[string]any)
			if input["kind"] == "SOURCE_LOCK_MEMBER" {
				input["expected_sha256"] = strings.Repeat("f", 64)
				if err := ValidateExecutableRecipeV4(recipe, sourceLockForRecipe(t, original)); err == nil {
					t.Fatal("compiler source digest mismatch accepted")
				}
				return
			}
		}
	}
	t.Fatal("Rust source input fixture absent")
}

func TestValidateExecutableRecipeV4RejectsStaleCommandSourceRow(t *testing.T) {
	recipe := cloneFixture(t, loadExecutableRecipeFixture(t))
	commands, _ := Array(recipe, "command_rows")
	commands[0].(map[string]any)["command_source_row_id"] = strings.Repeat("f", 64)
	if err := ValidateExecutableRecipeV4(recipe, sourceLockForRecipe(t, loadExecutableRecipeFixture(t))); err == nil {
		t.Fatal("stale command source row accepted")
	}
}

func TestValidateExecutableRecipeV4RejectsAlternateSelfConsistentAuthority(t *testing.T) {
	recipe := cloneFixture(t, loadExecutableRecipeFixture(t))
	recipe["deterministic_environment"] = "ALTERNATE_SELF_CONSISTENT_AUTHORITY"
	recipe["recipe_id"] = ObjectID(
		"tetra.release.native-bootstrap-recipe.v4", recipe,
	)
	if err := ValidateExecutableRecipeV4(
		recipe, sourceLockForRecipe(t, loadExecutableRecipeFixture(t)),
	); err == nil {
		t.Fatal("alternate self-consistent recipe authority accepted")
	}
}

func TestValidateExecutableRecipeV4RejectsPriorOutputWithoutDependencyEdge(t *testing.T) {
	recipe := cloneFixture(t, loadExecutableRecipeFixture(t))
	commands, _ := Array(recipe, "command_rows")
	row := commands[1].(map[string]any)
	row["dependency_count"] = json.Number("0")
	row["dependencies"] = []any{}
	if err := ValidateExecutableRecipeV4(recipe, sourceLockForRecipe(t, loadExecutableRecipeFixture(t))); err == nil {
		t.Fatal("prior output without dependency edge accepted")
	}
}

func TestValidateExecutableRecipeV4RejectsDuplicateCommandIdentity(t *testing.T) {
	recipe := cloneFixture(t, loadExecutableRecipeFixture(t))
	commands, _ := Array(recipe, "command_rows")
	commands[1].(map[string]any)["row_id"] = commands[0].(map[string]any)["row_id"]
	if err := ValidateExecutableRecipeV4(recipe, sourceLockForRecipe(t, loadExecutableRecipeFixture(t))); err == nil {
		t.Fatal("duplicate command identity accepted")
	}
}

func TestValidateExecutableRecipeV4RejectsNonBindingLaneTest(t *testing.T) {
	recipe := cloneFixture(t, loadExecutableRecipeFixture(t))
	tests, _ := Array(recipe, "test_rows")
	tests[0].(map[string]any)["inputs"] = []any{strings.Repeat("f", 64)}
	if err := ValidateExecutableRecipeV4(recipe, sourceLockForRecipe(t, loadExecutableRecipeFixture(t))); err == nil {
		t.Fatal("lane test with unrelated input accepted")
	}
}

func TestValidateExecutableRecipeV4AcceptsFrozenTopology(t *testing.T) {
	recipe := loadExecutableRecipeFixture(t)
	if err := ValidateExecutableRecipeV4(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV5AcceptsSourceCaptureRepair(t *testing.T) {
	recipe := loadExecutableRecipeV5Fixture(t)
	if err := ValidateExecutableRecipeV5(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV6AcceptsLiveBootstrapIdentityRepair(t *testing.T) {
	recipe := loadExecutableRecipeV6Fixture(t)
	if err := ValidateExecutableRecipeV6(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV7AcceptsGlibcMirrorRepair(t *testing.T) {
	recipe := loadExecutableRecipeV7Fixture(t)
	if err := ValidateExecutableRecipeV7(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV8AcceptsCompleteGlibcMirrorRepair(t *testing.T) {
	recipe := loadExecutableRecipeV8Fixture(t)
	if err := ValidateExecutableRecipeV8(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV9AcceptsResponseDrainRepair(t *testing.T) {
	recipe := loadExecutableRecipeV9Fixture(t)
	if err := ValidateExecutableRecipeV9(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV10AcceptsGNUKeyringIdentityRepair(t *testing.T) {
	recipe := loadExecutableRecipeV10Fixture(t)
	if err := ValidateExecutableRecipeV10(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV11AcceptsExactGCCLegacySignaturePolicy(t *testing.T) {
	recipe := loadExecutableRecipeV11Fixture(t)
	if err := ValidateExecutableRecipeV11(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV12AcceptsSignerEntityAuthorityScope(t *testing.T) {
	recipe := loadExecutableRecipeV12Fixture(t)
	if err := ValidateExecutableRecipeV12(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV13AcceptsPrimaryAuthoritySigningSubkeyScope(t *testing.T) {
	recipe := loadExecutableRecipeV13Fixture(t)
	if err := ValidateExecutableRecipeV13(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV14AcceptsCertifyOnlyPrimaryAuthorityScope(t *testing.T) {
	recipe := loadExecutableRecipeV14Fixture(t)
	if err := ValidateExecutableRecipeV14(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV15AcceptsExactGNULegacyPostExpiryPrimaryScope(t *testing.T) {
	recipe := loadExecutableRecipeV15Fixture(t)
	if err := ValidateExecutableRecipeV15(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV16AcceptsHTTPDiagnosticSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV16Fixture(t)
	if err := ValidateExecutableRecipeV16(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV17AcceptsExactHTTPUserAgentSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV17Fixture(t)
	if err := ValidateExecutableRecipeV17(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV18AcceptsMRustCVCSIdentitySuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV18Fixture(t)
	if err := ValidateExecutableRecipeV18(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV19AcceptsGNUMirrorSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV19Fixture(t)
	if err := ValidateExecutableRecipeV19(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV20AcceptsSecondaryGNUMirrorSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV20Fixture(t)
	if err := ValidateExecutableRecipeV20(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV21AcceptsExactGoRedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV21Fixture(t)
	if err := ValidateExecutableRecipeV21(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV22AcceptsUnlistedRedirectDiagnosticSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV22Fixture(t)
	if err := ValidateExecutableRecipeV22(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV23AcceptsExactWaylandRedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV23Fixture(t)
	if err := ValidateExecutableRecipeV23(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV24AcceptsExactSecondWaylandRedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV24Fixture(t)
	if err := ValidateExecutableRecipeV24(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV25AcceptsListedRedirectDiagnosticSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV25Fixture(t)
	if err := ValidateExecutableRecipeV25(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV26AcceptsWaylandSigV4RedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV26Fixture(t)
	if err := ValidateExecutableRecipeV26(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV27AcceptsWaylandSigV4ResponseOverrideSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV27Fixture(t)
	if err := ValidateExecutableRecipeV27(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV28AcceptsWaylandSignatureRedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV28Fixture(t)
	if err := ValidateExecutableRecipeV28(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV29AcceptsWaylandSignatureSecondRedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV29Fixture(t)
	if err := ValidateExecutableRecipeV29(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV30AcceptsWaylandSignatureResponseOverrideSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV30Fixture(t)
	if err := ValidateExecutableRecipeV30(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV31AcceptsWaylandSignatureResponseProfileDiagnosticSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV31Fixture(t)
	if err := ValidateExecutableRecipeV31(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV32AcceptsWaylandSignaturePGPContentTypeSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV32Fixture(t)
	if err := ValidateExecutableRecipeV32(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV33AcceptsWaylandProtocolsExactRedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV33Fixture(t)
	if err := ValidateExecutableRecipeV33(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV34AcceptsWaylandProtocolsExactSecondRedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV34Fixture(t)
	if err := ValidateExecutableRecipeV34(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV35AcceptsWaylandProtocolsSignedQuerySuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV35Fixture(t)
	if err := ValidateExecutableRecipeV35(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV36AcceptsWaylandProtocolsSignatureRedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV36Fixture(t)
	if err := ValidateExecutableRecipeV36(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV37AcceptsWaylandProtocolsSignatureSecondRedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV37Fixture(t)
	if err := ValidateExecutableRecipeV37(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV38AcceptsProtocolsSignatureDiagnosticSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV38Fixture(t)
	if err := ValidateExecutableRecipeV38(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV39AcceptsProtocolsSignatureResponseOverrideSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV39Fixture(t)
	if err := ValidateExecutableRecipeV39(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV40AcceptsArtifactSizeDiagnosticSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV40Fixture(t)
	if err := ValidateExecutableRecipeV40(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV41AcceptsArtifactSizeDigestDiagnosticSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV41Fixture(t)
	if err := ValidateExecutableRecipeV41(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV42AcceptsMarkupSafeProvenanceAuthoritySuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV42Fixture(t)
	if err := ValidateExecutableRecipeV42(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV43AcceptsBoundedCryptographicMarkupSafeProvenanceSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV43Fixture(t)
	if err := ValidateExecutableRecipeV43(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV44AcceptsBoundedCryptographicPackagingProvenanceSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV44Fixture(t)
	if err := ValidateExecutableRecipeV44(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV45AcceptsBoundLiveBootstrapArchiveRootSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV45Fixture(t)
	if err := ValidateExecutableRecipeV45(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV46AcceptsDerivedDebianSnapshotRedirectSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV46Fixture(t)
	if err := ValidateExecutableRecipeV46(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV47AcceptsDerivedDebianTransportAliasSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV47Fixture(t)
	if err := ValidateExecutableRecipeV47(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutableRecipeV48AcceptsTransportObservationNumberSuccessor(t *testing.T) {
	recipe := loadExecutableRecipeV48Fixture(t)
	if err := ValidateExecutableRecipeV48(recipe, sourceLockForRecipe(t, recipe)); err != nil {
		t.Fatal(err)
	}
}

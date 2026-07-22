package model

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestExecutionKernelV3ClosesWKEXE06Counterexamples(t *testing.T) {
	t.Parallel()
	_, file, _, _ := runtime.Caller(0)
	repo := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))

	v2Path := filepath.Join(repo, "docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json")
	v2, err := os.ReadFile(v2Path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprintf("%x", sha256.Sum256(v2)), "58b532070b429da610e5a8e640bf7dc4e912f3aad671a60dc8bfaebf6bbb19fc"; got != want {
		t.Fatalf("historical v2 digest = %s, want %s", got, want)
	}

	v3Path := filepath.Join(repo, "docs/contracts/release/v1-roadmap-execution-kernel.v3.schema.json")
	v3, err := os.ReadFile(v3Path)
	if err != nil {
		t.Fatalf("read active v3 schema: %v", err)
	}
	var root struct {
		ID   string                    `json:"$id"`
		Defs map[string]map[string]any `json:"$defs"`
	}
	if err := json.Unmarshal(v3, &root); err != nil {
		t.Fatalf("decode v3 schema: %v", err)
	}
	if root.ID != "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v3" {
		t.Fatalf("v3 schema id = %q", root.ID)
	}

	report := requiredObject(t, root.Defs, "BootstrapVerificationReportV2")
	requireConst(t, report, "exception_checkpoint_count", float64(51))
	requireConst(t, report, "precommit_death_checkpoint_count", float64(33))
	requireConst(t, report, "post_pointer_death_case_count", float64(1))

	policy := requiredObject(t, root.Defs, "TransactionPolicyV4")
	requireConst(t, policy, "exception_checkpoints", float64(51))
	requireConst(t, policy, "precommit_death_checkpoints", float64(33))
	requireConst(t, policy, "post_pointer_death_cases", float64(1))

	receipt := requiredObject(t, root.Defs, "BootstrapFreezeReceiptV2")
	required, ok := receipt["required"].([]any)
	if !ok {
		t.Fatal("BootstrapFreezeReceiptV2.required is absent")
	}
	var names []string
	for _, value := range required {
		name, ok := value.(string)
		if !ok {
			t.Fatalf("non-string required member: %#v", value)
		}
		names = append(names, name)
	}
	if !slices.Contains(names, "bootstrap_generation_commitment_sha256") {
		t.Fatal("V2 receipt lacks bootstrap generation commitment")
	}
	if slices.Contains(names, "bootstrap_trust_bundle_sha256") {
		t.Fatal("V2 receipt retains the cyclic final trust-bundle digest")
	}
	if !slices.Contains(schemaPaths, "docs/contracts/release/v1-roadmap-execution-kernel.v3.schema.json") {
		t.Fatal("active schema set does not select execution-kernel v3")
	}
}

func requiredObject(t *testing.T, defs map[string]map[string]any, name string) map[string]any {
	t.Helper()
	value, ok := defs[name]
	if !ok {
		t.Fatalf("missing definition %s", name)
	}
	return value
}

func requireConst(t *testing.T, definition map[string]any, field string, want any) {
	t.Helper()
	properties, ok := definition["properties"].(map[string]any)
	if !ok {
		t.Fatalf("definition has no properties")
	}
	property, ok := properties[field].(map[string]any)
	if !ok {
		t.Fatalf("definition has no property %s", field)
	}
	if got := property["const"]; got != want {
		t.Fatalf("%s const = %#v, want %#v", field, got, want)
	}
}

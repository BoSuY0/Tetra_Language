package main

import (
	"strings"
	"testing"
)

func TestBaselineAllowsStructuredMetadataAllowance(t *testing.T) {
	dir := t.TempDir()
	baselinePath := dir + "/baseline.json"
	writeFile(t, dir, "baseline.json", `{
  "schema": "tetra.directory-budget.v1",
  "limit": 6,
  "allowances": {
    "compiler": {
      "count": 7,
      "owner": "compiler",
      "reason": "legacy-god-file-decomposition",
      "added": "2026-06-20",
      "review_after": "2099-01-01",
      "exit_condition": "split directory below the hard limit"
    }
  }
}`)

	baseline, err := readBaseline(baselinePath)
	if err != nil {
		t.Fatalf("readBaseline: %v", err)
	}

	violations := findViolations(6, []directoryCount{{Path: "compiler", Count: 7}}, &baseline)
	if len(violations) != 0 {
		t.Fatalf("violations = %d, want 0", len(violations))
	}
}

func TestBaselineAllowsExistingViolationButRejectsGrowth(t *testing.T) {
	counts := []directoryCount{
		{Path: "compiler", Count: 7},
		{Path: "examples", Count: 8},
	}
	baseline := &baselineFile{
		Schema: baselineSchema,
		Limit:  6,
		Allowances: map[string]baselineAllowance{
			"compiler": testAllowance(7),
		},
	}

	violations := findViolations(6, counts, baseline)
	if len(violations) != 1 {
		t.Fatalf("violations = %d, want 1", len(violations))
	}
	if violations[0].Path != "examples" {
		t.Fatalf("violation path = %s, want examples", violations[0].Path)
	}
}

func TestWriteBaselineIncludesOnlyOverBudgetDirectories(t *testing.T) {
	cfg := testConfig([]string{"compiler", "docs"})
	baseline := buildBaseline(cfg, []directoryCount{
		{Path: "compiler", Count: 7},
		{Path: "docs/audits", Count: 6},
	})

	if baseline.Schema != baselineSchema {
		t.Fatalf("schema = %s", baseline.Schema)
	}
	if got := baseline.Allowances["compiler"].Count; got != 7 {
		t.Fatalf("compiler allowance = %d, want 7", got)
	}
	allowance := baseline.Allowances["compiler"]
	if allowance.Owner == "" || allowance.Reason == "" ||
		allowance.Added == "" || allowance.ReviewAfter == "" ||
		allowance.ExitCondition == "" {
		t.Fatalf("compiler allowance missing metadata: %#v", allowance)
	}
	if _, ok := baseline.Allowances["docs/audits"]; ok {
		t.Fatalf("docs/audits should not be in baseline at limit")
	}
}

func TestBaselineRejectsStructuredAllowanceMissingMetadata(t *testing.T) {
	dir := t.TempDir()
	baselinePath := dir + "/baseline.json"
	writeFile(t, dir, "baseline.json", `{
  "schema": "tetra.directory-budget.v1",
  "limit": 6,
  "allowances": {
    "compiler": {
      "count": 7,
      "reason": "legacy-god-file-decomposition",
      "added": "2026-06-20",
      "review_after": "2099-01-01",
      "exit_condition": "split directory below the hard limit"
    }
  }
}`)

	_, err := readBaseline(baselinePath)
	if err == nil {
		t.Fatal("readBaseline succeeded, want missing owner error")
	}
	if !strings.Contains(err.Error(), `baseline allowance "compiler": missing owner`) {
		t.Fatalf("error = %v", err)
	}
}

func TestBaselineReadsLegacyNumericAllowanceDuringTransition(t *testing.T) {
	dir := t.TempDir()
	baselinePath := dir + "/baseline.json"
	writeFile(t, dir, "baseline.json", `{
  "schema": "tetra.directory-budget.v1",
  "limit": 6,
  "allowances": {
    "compiler": 7
  }
}`)

	baseline, err := readBaseline(baselinePath)
	if err != nil {
		t.Fatalf("readBaseline: %v", err)
	}

	allowance := baseline.Allowances["compiler"]
	if allowance.Count != 7 {
		t.Fatalf("legacy allowance count = %d, want 7", allowance.Count)
	}
	if allowance.Owner != "legacy" || allowance.Reason == "" || allowance.ReviewAfter == "" {
		t.Fatalf("legacy allowance metadata = %#v", allowance)
	}
}

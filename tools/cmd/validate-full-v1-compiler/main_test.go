package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildPreActorCharacterizationIsClosedAndComplete(t *testing.T) {
	root, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := loadCompilerSnapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	report, err := buildPreActorCharacterization(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := validatePreActorCharacterization(snapshot, report); err != nil {
		t.Fatalf("validate characterization: %v", err)
	}

	if report.Schema != characterizationSchemaV1 ||
		report.TaskID != characterizationTaskID ||
		report.Verdict != preActorVerdict || report.PromotionEligible {
		t.Fatalf("unexpected characterization identity: %#v", report)
	}
	if report.RowCount != 28 || report.MandatoryRowCount != 26 ||
		report.CharacterizedRowCount != 21 || report.PlannedRowCount != 7 {
		t.Fatalf(
			"unexpected row counts: total=%d mandatory=%d characterized=%d planned=%d",
			report.RowCount,
			report.MandatoryRowCount,
			report.CharacterizedRowCount,
			report.PlannedRowCount,
		)
	}
	if report.ForbiddenRuleObservations[forbiddenFinalPassRuleID] {
		t.Fatal("pre-Actor characterization observed the forbidden final claim")
	}

	requiredBindings := map[string]bool{
		"compiler-tree":                       false,
		"semantics-tree":                      false,
		"lowering-tree":                       false,
		"runtime-abi-tree":                    false,
		"tobj-tree":                           false,
		"linker-tree":                         false,
		"generated-release-descriptor-leaves": false,
		"object-contract-registry":            false,
		"generated-manifest":                  false,
		"full-v1-feature-ledger":              false,
	}
	for _, binding := range report.Bindings {
		if _, ok := requiredBindings[binding.ID]; ok {
			requiredBindings[binding.ID] = true
		}
		if len(binding.SHA256) != 64 || binding.BytesU64 == "" {
			t.Fatalf("invalid binding: %#v", binding)
		}
	}
	for id, found := range requiredBindings {
		if !found {
			t.Fatalf("missing invalidation binding %q", id)
		}
	}

	for _, row := range report.Rows {
		if row.LedgerImplementationState != "OPEN" ||
			row.EvidenceState != evidenceNotAccepted || len(row.Gaps) == 0 {
			t.Fatalf("row is not fail-closed: %#v", row)
		}
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"PASS"`)) {
		t.Fatal("pre-Actor characterization contains a forbidden final verdict token")
	}
}

func TestPreActorCharacterizationRejectsSemanticMutations(t *testing.T) {
	root, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := loadCompilerSnapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	valid, err := buildPreActorCharacterization(snapshot)
	if err != nil {
		t.Fatal(err)
	}

	mutations := []struct {
		name   string
		mutate func(*compilerCharacterizationV1)
		reseal bool
	}{
		{
			name: "missing-row",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows = value.Rows[1:]
			},
			reseal: true,
		},
		{
			name: "duplicate-row",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows[1].ScopeRowID = value.Rows[0].ScopeRowID
			},
			reseal: true,
		},
		{
			name: "docs-only-green",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows[0].LedgerImplementationState = "PASS"
			},
			reseal: true,
		},
		{
			name: "accepted-evidence-without-evidence",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows[0].EvidenceState = "ACCEPTED"
			},
			reseal: true,
		},
		{
			name: "missing-gap",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows[0].Gaps = nil
			},
			reseal: true,
		},
		{
			name: "successor-drift",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows[0].SuccessorTask = "V1-087"
			},
			reseal: true,
		},
		{
			name: "stale-compiler-binding",
			mutate: func(value *compilerCharacterizationV1) {
				value.Bindings[0].SHA256 = strings.Repeat("0", 64)
			},
			reseal: true,
		},
		{
			name: "missing-binding",
			mutate: func(value *compilerCharacterizationV1) {
				value.Bindings = value.Bindings[1:]
			},
			reseal: true,
		},
		{
			name: "promotion-forgery",
			mutate: func(value *compilerCharacterizationV1) {
				value.PromotionEligible = true
			},
			reseal: true,
		},
		{
			name: "forbidden-final-observation",
			mutate: func(value *compilerCharacterizationV1) {
				value.ForbiddenRuleObservations[forbiddenFinalPassRuleID] = true
			},
			reseal: true,
		},
		{
			name: "root-digest-forgery",
			mutate: func(value *compilerCharacterizationV1) {
				value.RootSHA256 = strings.Repeat("f", 64)
			},
		},
	}

	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			candidate := cloneCharacterizationForTest(t, valid)
			mutation.mutate(&candidate)
			if mutation.reseal {
				if err := sealCharacterization(&candidate); err != nil {
					t.Fatal(err)
				}
			}
			if err := validatePreActorCharacterization(snapshot, candidate); err == nil {
				t.Fatal("semantic mutation was accepted")
			}
		})
	}
}

func TestNegativeFixtureCorpusRejectsEveryMutation(t *testing.T) {
	root, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	result, err := runNegativeFixtures(root)
	if err != nil {
		t.Fatal(err)
	}
	if result.Schema != negativeFixtureSchemaV1 ||
		result.Status != negativeFixtureStatus ||
		result.CaseCount < 10 || result.RejectedCount != result.CaseCount {
		t.Fatalf("unexpected negative fixture result: %#v", result)
	}
	if len(result.Cases) != result.CaseCount {
		t.Fatalf("negative fixture cases = %d, want %d", len(result.Cases), result.CaseCount)
	}
	for _, current := range result.Cases {
		if current.ID == "" || current.ObservedDiagnostic == "" || !current.Rejected {
			t.Fatalf("invalid negative fixture result: %#v", current)
		}
	}
}

func TestPreActorCharacterizationCannotPromoteFinalAggregate(t *testing.T) {
	root, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := loadCompilerSnapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	report, err := buildPreActorCharacterization(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateFinalEligibility(report); err == nil {
		t.Fatal("pre-Actor characterization was accepted as final")
	}
}

func cloneCharacterizationForTest(
	t *testing.T,
	value compilerCharacterizationV1,
) compilerCharacterizationV1 {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var result compilerCharacterizationV1
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTestAllFailureGroupingKeepsAttemptsAndAdmitsOnlyEvidence(t *testing.T) {
	root := t.TempDir()
	base := testAllFailureRecord{Schema: testAllFailureSchema, Target: json.RawMessage(`"linux-x64"`),
		auditIdentity: auditIdentity{CandidateSHA: strings.Repeat("a", 40),
			CandidateTree: strings.Repeat("b", 40), AttemptID: "one", PlanSHA256: strings.Repeat("c", 64),
			Mode: "full", Profile: "separate.test-all-full"},
		First: auditFailure{Step: "host smoke linux-x64", ExitCode: 124}}
	base.Log.Status, base.Log.SHA256 = "bound", auditSHA([]byte("reported timeout"))
	put := func(name string, record any) string {
		t.Helper()
		writeAcceptFile(t, root, name, string(auditFixtureJSON(t, record)))
		return filepath.Join(root, name)
	}
	one := put("one.json", base)
	pretty, err := json.MarshalIndent(base, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeAcceptFile(t, root, "one-pretty.json", string(pretty))
	onePretty := filepath.Join(root, "one-pretty.json")
	variant := base
	variant.Target = nil
	variant.Log.Status, variant.Log.SHA256 = "unavailable", ""
	oneMissing := put("one-missing.json", variant)
	variant.Target = json.RawMessage(`"unknown"`)
	oneUnknown := put("one-unknown.json", variant)
	second := base
	second.AttemptID, second.CandidateSHA = "two", strings.Repeat("d", 40)
	second.Log.SHA256 = auditSHA([]byte("different observation with the same terminal exit"))
	two := put("two.json", second)
	other := base
	other.Target, other.AttemptID = json.RawMessage(`"macos-arm64"`), "three"
	three := put("three.json", other)
	conflict := base
	conflict.First.ExitCode = 1
	conflict.Log.Status = "unavailable"
	conflicting := put("conflict.json", conflict)
	unbound := base
	unbound.Target, unbound.AttemptID = nil, "unbound-audit"
	unbound.First = auditFailure{Step: auditStep, ExitCode: 1}
	unbound.Log.SHA256 = auditSHA([]byte(auditStatusMismatch))
	unboundPath := put("unbound.json", unbound)
	missing := filepath.Join(root, "missing.json")
	healthy := base
	healthy.First.ExitCode = 0
	healthyPath := put("healthy.json", healthy)
	malformed := put("malformed.json", "not an attempt")
	args := []string{one, two, three, unboundPath, one, onePretty, oneMissing, oneUnknown}
	raw, report := readTestAllFailureGroups(t, root, 1, args...)
	reversed := slices.Clone(args)
	slices.Reverse(reversed)
	reordered, _ := readTestAllFailureGroups(t, root, 1, reversed...)
	if !bytes.Equal(raw, reordered) || report.OriginalVerdict != "FAIL" || len(report.Groups) != 3 {
		t.Fatalf("unexpected or unstable groups: %s\n%s", raw, reordered)
	}
	timeout := report.Groups[0]
	if timeout.Unit != base.First.Step || timeout.Target != "linux-x64" ||
		timeout.Symptom != "terminal-exit" || timeout.ExitCode != 124 ||
		len(timeout.Attempts) != 2 ||
		timeout.Attempts[0].AttemptID != "one" || timeout.Attempts[0].Conflict ||
		timeout.Attempts[1].AttemptID != "two" || timeout.Attempts[1].Conflict {
		t.Fatalf("attempts or exact terminal lost; deliveries are not conflicts: %s", raw)
	}
	statuses := make(map[[2]string]int)
	for _, delivery := range timeout.Attempts[0].Deliveries {
		statuses[[2]string{delivery.TargetStatus, delivery.LogStatus}]++
	}
	if len(timeout.Attempts[0].Deliveries) != 4 || statuses[[2]string{"known", "bound"}] != 2 ||
		statuses[[2]string{"absent", "unavailable"}] != 1 ||
		statuses[[2]string{"unknown", "unavailable"}] != 1 {
		t.Fatalf("bound, missing or equivalent deliveries lost: %s", raw)
	}
	if report.Groups[1].Target != "macos-arm64" || report.Groups[2].Unit != auditStep ||
		report.Groups[2].Target != "" {
		t.Fatalf("different symptom/target/unit collapsed: %s", raw)
	}
	for _, group := range report.Groups {
		for _, attempt := range group.Attempts {
			if attempt.Cause != "unknown" || attempt.CauseEvidence != nil {
				t.Fatalf("unsupported input credited with a cause or replay: %s", raw)
			}
			for _, delivery := range attempt.Deliveries {
				if delivery.DiagnosticStatus != "unavailable" {
					t.Fatalf("unsupported input credited with a replay: %s", raw)
				}
			}
		}
	}
	raw, report = readTestAllFailureGroups(t, root, 1, append(args, conflicting)...)
	if len(report.Groups) != 4 || report.Groups[0].ExitCode != 1 ||
		report.Groups[1].ExitCode != 124 || !report.Groups[0].Attempts[0].Conflict ||
		!report.Groups[1].Attempts[0].Conflict || report.Groups[1].Attempts[1].Conflict {
		t.Fatalf("a genuinely different terminal exit was not kept and flagged: %s", raw)
	}
	raw, report = readTestAllFailureGroups(t, root, 2, missing, healthyPath, malformed)
	if report.OriginalVerdict != "INCOMPLETE" ||
		!slices.Equal(report.UnavailableInputs, []int{1, 2, 3}) || len(report.Groups) != 0 {
		t.Fatalf("missing inputs not made explicit: %s", raw)
	}
}

func readTestAllFailureGroups(
	t *testing.T, root string, want int, paths ...string,
) ([]byte, testAllFailureGroups) {
	t.Helper()
	var out, diagnostic bytes.Buffer
	args := append([]string{"group"}, paths...)
	var result testAllFailureGroups
	if code := reproTestAll(root, args, &out, &diagnostic); code != want || diagnostic.Len() != 0 {
		t.Fatalf("group exit %d (want %d), out: %s, diagnostic: %s", code, want, &out, &diagnostic)
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil ||
		result.Schema != "tetra.verify.test-all-failure-groups.v1" {
		t.Fatalf("group result %s: %v", &out, err)
	}
	return out.Bytes(), result
}

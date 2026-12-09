//go:build linux && amd64

package command

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

func TestProtectedCaptureChild(t *testing.T) {
	i := slices.Index(os.Args, "--")
	if i < 1 || i+1 == len(os.Args) {
		return
	}
	args := os.Args[i+1:]
	if args[0] == "capture-test-all" {
		os.Exit(runTestAllCapture(args[1:], os.Stdout, os.Stderr))
	}
	if len(args) != 7 || args[0] != "consume-fixture" {
		t.Fatal("unexpected runner fixture command")
	}
	report, planPath, contractPath, pin := args[1], args[2], args[3], args[4]
	read := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write := func(path string, raw []byte) {
		t.Helper()
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var plan testallplan.Plan
	if sum, err := readShadowJSON(planPath, &plan); err != nil || sum != pin {
		t.Fatalf("wrong independently retained fixture plan: %v", err)
	}
	id := protectedFixtureIdentity()
	id.shadowIdentity, id.BaseSHA, id.Target = plan.Identity, plan.CandidateSHA, plan.Platform
	id.ContractSHA256, id.PlanSHA256 = plan.ContractSHA256, pin
	start, startErr := strconv.ParseInt(args[5], 10, 64)
	cutoff, cutoffErr := strconv.ParseInt(args[6], 10, 64)
	if startErr != nil || cutoffErr != nil {
		t.Fatal("test-owned capture window unavailable")
	}
	p, err := newProtectedWrapperExpected(id, start, cutoff, plan.CandidateSHA, plan.CandidateTree,
		read(planPath), read(contractPath))
	if err != nil {
		t.Fatal(err)
	}
	observation := filepath.Join(report, captureObservation)
	if code := runShadowCheck(planPath, observation, id.ContractSHA256,
		filepath.Join(report, "summary.json"), report, "json", false, io.Discard, io.Discard); code != 1 {
		t.Fatalf("existing v2 wrapper validator lost the real fixture failure: exit %d", code)
	}
	initial, err := p.reconcileLocalCapture(report, &id)
	checkFailure := func(r capturedWrapperReport, err error) {
		t.Helper()
		if err != nil || r.localFailure == nil || r.localFailure.Step != "repo test script" ||
			r.localFailure.ExitCode != 11 || r.protected.Status != "incomplete" ||
			r.protected.FirstMS != nil {
			t.Fatalf("fixture result lost or upgraded its failure: %+v, %v", r, err)
		}
	}
	checkFailure(initial, err)
	if unit := initial.protected.Units["repo test script"]; !unit.Observed ||
		unit.State != "unbound_revision" || len(initial.unavailable) != 0 {
		t.Fatalf("the raw terminal failed local binding or got invented coverage: %+v", initial)
	}
	for _, context := range []*protectedIdentity{nil, new(protectedIdentity)} {
		if r, err := p.reconcileLocalCapture(report, context); err == nil ||
			r.protected.Bound || r.localFailure != nil {
			t.Fatalf("missing test-owned context was accepted: %+v %v", r, err)
		}
	}
	stale := id
	stale.RunAttempt++
	if r, err := p.reconcileLocalCapture(report, &stale); err == nil ||
		r.protected.Bound || r.localFailure != nil {
		t.Fatalf("stale provider attempt was accepted: %+v %v", r, err)
	}

	const record = "01-terminal.json"
	terminal := filepath.Join(report, captureDir, record)
	before := read(terminal)
	for _, tc := range []struct{ field, want string }{
		{"result_mode", "terminal mode"}, {"attempt_id", "planned attempt"},
		{"exit_code", "terminal exit"},
	} {
		var edited map[string]json.RawMessage
		if err := json.Unmarshal(before, &edited); err != nil {
			t.Fatal(err)
		}
		delete(edited, tc.field)
		data, err := json.Marshal(edited)
		if err != nil {
			t.Fatal(err)
		}
		write(terminal, data)
		r, err := p.reconcileLocalCapture(report, &id)
		checkFailure(r, err)
		if !strings.Contains(r.unavailable[record], tc.want) {
			t.Fatalf("missing %s reported incorrectly: %+v", tc.field, r.unavailable)
		}
	}
	write(terminal, before)
	if err := os.Remove(filepath.Join(report, "logs", "01-repo-test-script.log")); err != nil {
		t.Fatal(err)
	}
	noLog, err := p.reconcileLocalCapture(report, &id)
	checkFailure(noLog, err)
	if !strings.Contains(noLog.unavailable[record], "evidence missing") {
		t.Fatalf("lost log was accepted: %+v", noLog)
	}
	comparison := compareProtectedRuns(initial.protected, noLog.protected)
	if !comparison.Comparable || !slices.Equal(comparison.Missing, []string{"repo test script"}) ||
		len(comparison.MissedFailures) != 0 || comparison.ControlFirstMS != nil ||
		comparison.CandidateFirstMS != nil {
		t.Fatalf("local receipt was improperly promoted to protected coverage: %+v", comparison)
	}
	if err := os.Remove(observation); err != nil {
		t.Fatal(err)
	}
	checkFailure(p.reconcileLocalCapture(report, &id))
}

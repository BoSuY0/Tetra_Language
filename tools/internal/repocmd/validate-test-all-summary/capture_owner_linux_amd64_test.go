//go:build linux && amd64

package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallcapture"
	"tetra_language/tools/internal/verify/testallplan"
)

type ownerCaptureFixture struct {
	report, owner, planPath string
	plan                    testallplan.NestedPlan
	pin                     string
}

func newOwnerCaptureFixture(t *testing.T) ownerCaptureFixture {
	t.Helper()
	f := ownerCaptureFixture{report: t.TempDir(), owner: t.TempDir()}
	for _, d := range []string{f.report, f.owner} {
		if err := os.Chmod(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{captureDir, "logs"} {
		if err := os.Mkdir(filepath.Join(f.report, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	id := testallplan.Identity{CandidateSHA: strings.Repeat("a", 40), CandidateTree: strings.Repeat(
		"b", 40),
		AttemptID: "owner-control-1", Profile: testallplan.FullProfile, Mode: "full"}
	f.plan = testallplan.NestedPlan{
		Plan: testallplan.Plan{Schema: testallplan.SchemaV3, Identity: id,
			RequiredSteps: testallplan.FullStepIDs(),
			Platform:      testallplan.FullPlatform, ContractSHA256: strings.Repeat("c", 64)},
		NestedInventory: testallplan.NestedInventory{Schema: testallplan.NestedInventorySchema,
			ApprovedCommit: id.CandidateSHA, ApprovedTree: id.CandidateTree, Profile: id.Profile,
			Platform: testallplan.FullPlatform, Unresolved: []string{"fixture has no nested executions"}},
	}
	f.planPath = filepath.Join(t.TempDir(), "independent-plan.json")
	raw, err := json.MarshalIndent(f.plan, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	f.pin = ownerCaptureSHA(raw)
	if err := os.WriteFile(f.planPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func ownerCaptureSHA(raw []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func (f ownerCaptureFixture) writeProducerPlan(t *testing.T, plan testallplan.NestedPlan) {
	t.Helper()
	if err := captureWrite(filepath.Join(f.report, captureDir), "plan.json",
		captureState{Plan: plan.Plan, PlanSHA: f.pin, Nested: &plan.NestedInventory}); err != nil {
		t.Fatal(err)
	}
}

func (f ownerCaptureFixture) capture(t *testing.T, args ...string) {
	t.Helper()
	var diagnostic bytes.Buffer
	if code := runTestAllCapture(args, io.Discard, &diagnostic); code != 0 {
		t.Fatalf("existing capture %s exited %d: %s", args[0], code, diagnostic.String())
	}
}

func (f ownerCaptureFixture) args() []string {
	return []string{"seal-originals", "--closed-report", f.report, "--owner-root", f.owner,
		"--plan", f.planPath,
		"--plan-sha256", f.pin, "--candidate-sha", f.plan.CandidateSHA, "--candidate-tree",
		f.plan.CandidateTree,
		"--contract-sha256", f.plan.ContractSHA256, "--attempt-id", f.plan.AttemptID, "--target",
		f.plan.Platform}
}

func (f ownerCaptureFixture) write(t *testing.T, name string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.report, name), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readOwnerCaptureFixture(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type ownerTestOriginal struct {
	Name     string `json:"name"`
	SHA256   string `json:"sha256"`
	StoredAs string `json:"stored_as"`
	Missing  string `json:"missing"`
}

type ownerTestUnit struct {
	ID       string            `json:"id"`
	Exit     *int              `json:"exit_code"`
	Conflict bool              `json:"conflict"`
	Terminal ownerTestOriginal `json:"terminal"`
	Log      ownerTestOriginal `json:"log"`
	Smoke    ownerTestOriginal `json:"smoke"`
}

func TestOwnerCaptureSealRetainsExistingSpoolOriginals(t *testing.T) {
	f := newOwnerCaptureFixture(t)
	f.writeProducerPlan(t, f.plan)
	captureStep := func(step, exit string, logBytes []byte) (string, string) {
		t.Helper()
		n := slices.Index(f.plan.RequiredSteps, step) + 1
		if n == 0 {
			t.Fatalf("no planned step %q", step)
		}
		log := fmt.Sprintf("logs/%02d-%s.log", n, strings.ReplaceAll(step, " ", "-"))
		f.write(t, log, logBytes)
		f.capture(t, "terminal", f.report, step, exit, log)
		return fmt.Sprintf("%s/%02d-terminal.json", captureDir, n), log
	}
	repoRecord, lostLog := captureStep("repo test script", "7", []byte(
		"original failing wrapper log\n"))
	bootstrapRecord, changedLog := captureStep("bootstrap", "0", []byte("original bootstrap log\n"))
	const smokeName = "host-smoke.json"
	smoke := []byte(`{"target":"linux-x64","host":"linux-x64","cases":[{"ran":true}]}`)
	f.write(t, smokeName, smoke)
	hostRecord, hostLog := captureStep("host smoke linux-x64", "0", []byte(
		"original host smoke log\n"))
	f.write(t, "logs/99-targets-json-report.log", []byte("unused report log\n"))
	f.capture(t, "terminal", f.report, "targets json report", "0", "logs/99-targets-json-report.log")
	f.capture(t, "finish", f.report)
	if err := os.Remove(filepath.Join(f.report, lostLog)); err != nil {
		t.Fatal(err)
	}
	f.write(t, changedLog, []byte("different bootstrap log bytes\n"))
	f.write(t, captureDir+"/02-terminal.json", []byte("incomplete original record\n"))

	var out, diagnostic bytes.Buffer
	if code := runTestAllCapture(f.args(), &out, &diagnostic); code != 0 {
		t.Fatalf("seal exited %d: %s", code, diagnostic.String())
	}
	if got, want := diagnostic.String(), captureDir+"/02-terminal.json: unavailable\n"+
		bootstrapRecord+": conflict\n"; got != want {
		t.Fatalf("diagnostic = %q, want %q", got, want)
	}
	attemptDir := filepath.Join(f.owner, f.plan.AttemptID)
	indexPath := filepath.Join(attemptDir, testallcapture.IndexName)
	indexBytes := readOwnerCaptureFixture(t, indexPath)
	var index struct {
		Schema        string          `json:"schema"`
		PlanSHA       string          `json:"plan_sha256"`
		PlanFile      string          `json:"plan_file"`
		Attempt       string          `json:"attempt_id"`
		Target        string          `json:"target"`
		CandidateTree string          `json:"candidate_tree"`
		Primary       ownerTestUnit   `json:"primary_failure"`
		Units         []ownerTestUnit `json:"units"`
	}
	if err := json.Unmarshal(indexBytes, &index); err != nil {
		t.Fatal(err)
	}
	if index.Schema != "tetra.test-all.original-index.v1" || index.PlanSHA != f.pin ||
		index.Attempt != f.plan.AttemptID || index.Target != f.plan.Platform || index.CandidateTree !=
		f.plan.CandidateTree ||
		len(index.Units) != len(f.plan.RequiredSteps) || strings.TrimSpace(out.String()) !=
		ownerCaptureSHA(indexBytes) ||
		!bytes.Equal(readOwnerCaptureFixture(t, filepath.Join(attemptDir, index.PlanFile)),
			readOwnerCaptureFixture(t, f.planPath)) {
		t.Fatalf("sealed pins or digest differ from the owner inputs: %#v", index)
	}
	rows := make(map[string]ownerTestUnit)
	for _, row := range index.Units {
		rows[row.ID] = row
	}
	checkOriginal := func(ref ownerTestOriginal, reportName string) {
		t.Helper()
		original := readOwnerCaptureFixture(t, filepath.Join(f.report, reportName))
		if ref.Name != reportName || ref.SHA256 != ownerCaptureSHA(original) || ref.Missing != "" ||
			!bytes.Equal(readOwnerCaptureFixture(t, filepath.Join(attemptDir, ref.StoredAs)), original) {
			t.Fatalf("original %s did not retain the producer's exact bytes: %#v", reportName, ref)
		}
	}
	repo := rows["repo test script"]
	if repo.Exit == nil || *repo.Exit != 7 || repo.Log.Name != lostLog ||
		repo.Log.StoredAs != "" || repo.Log.Missing != "original-not-delivered" ||
		index.Primary.ID != repo.ID || index.Primary.Exit == nil || *index.Primary.Exit != 7 {
		t.Fatalf("missing source log erased or replaced the original failure: row %#v primary %#v",
			repo, index.Primary)
	}
	checkOriginal(repo.Terminal, repoRecord)
	checkOriginal(index.Primary.Terminal, captureDir+"/primary-failure.json")
	bootstrap := rows["bootstrap"]
	if !bootstrap.Conflict || bootstrap.Log.StoredAs != "" || bootstrap.Log.Missing !=
		"digest-mismatch" {
		t.Fatalf("changed source log was not marked conflicting: %#v", bootstrap)
	}
	checkOriginal(bootstrap.Terminal, bootstrapRecord)
	checkOriginal(rows["host smoke linux-x64"].Terminal, hostRecord)
	checkOriginal(rows["host smoke linux-x64"].Log, hostLog)
	checkOriginal(rows["host smoke linux-x64"].Smoke, smokeName)
	for _, step := range []string{"unsafe promotion blocker suite", "targets json report"} {
		if row := rows[step]; row.Exit != nil || row.Terminal.Missing !=
			"wrapper-terminal-not-delivered" {
			t.Fatalf("unavailable or out-of-plan receipt supplied a wrapper result: %#v", row)
		}
	}
	out.Reset()
	if code := runTestAllCapture(f.args(), &out, io.Discard); code != 2 || out.Len() != 0 ||
		!bytes.Equal(readOwnerCaptureFixture(t, indexPath), indexBytes) {
		t.Fatalf("second owner claim changed the existing index: exit %d", code)
	}
}

func TestOwnerCaptureSealRefusesUnboundInputsBeforeClaim(t *testing.T) {
	f := newOwnerCaptureFixture(t)
	stale := f.plan
	stale.CandidateTree = strings.Repeat("d", 40)
	f.writeProducerPlan(t, stale)
	args := f.args()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{append([]string{args[0]}, args[3:]...), "all spool writers have stopped"},
		{args, "capture plan state does not match the independent plan"},
	} {
		var out, diagnostic bytes.Buffer
		if code := runTestAllCapture(tc.args, &out, &diagnostic); code != 2 || out.Len() != 0 ||
			!strings.Contains(diagnostic.String(), tc.want) {
			t.Fatalf("unbound input = exit %d, stdout %q, diagnostic %q", code, out.String(),
				diagnostic.String())
		}
		if _, err := os.Stat(filepath.Join(f.owner, f.plan.AttemptID)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unbound input created an owner claim: %v", err)
		}
	}
}

package testall

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTestAllQuickShadowBindsRunnerReports(t *testing.T) {
	t.Parallel()
	root := testAllFakeRepo(t, false)
	repo := repoRoot(t)
	reportDir := filepath.Join(root, "report")
	controlDir := t.TempDir()
	planPath := filepath.Join(controlDir, "plan.json")
	observationPath := filepath.Join(controlDir, "observation.json")
	read := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write := func(path string, v any) []byte {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	var tiers struct {
		Legs []struct {
			ID    string   `json:"id"`
			Cases []string `json:"cases"`
		} `json:"legs"`
	}
	manifest := read(filepath.Join(repo, "scripts/ci/test-tiers.json"))
	if err := json.Unmarshal(manifest, &tiers); err != nil {
		t.Fatal(err)
	}
	const profile = "separate.test-all-quick"
	var required []string
	for _, leg := range tiers.Legs {
		if leg.ID == profile {
			required = leg.Cases
		}
	}
	if len(required) == 0 {
		t.Fatal("quick plan has no required steps")
	}
	identity := map[string]any{
		"candidate_sha": strings.Repeat("a", 40), "candidate_tree": strings.Repeat("b", 40),
		"attempt_id": "fixture-001", "mode": "quick", "profile": profile,
	}
	identity["schema"] = "tetra.test-all.shadow-plan.v1"
	identity["required_steps"] = required
	plan := write(planPath, identity)
	out, err := runTestAll(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test-all harness: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	jsonPath := filepath.Join(reportDir, "summary.json")
	toonPath := filepath.Join(reportDir, "summary.toon")
	cmd := exec.Command("go", "run", "./tools/cmd/json-to-toon", "--in", jsonPath, "--out", toonPath)
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("convert runner summary with real TOON encoder: %v\n%s", err, out)
	}
	validator := filepath.Join(controlDir, "validator")
	cmd = exec.Command(
		"go",
		"build",
		"-o",
		validator,
		"./tools/cmd/repo",
	)
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build validator: %v\n%s", err, out)
	}
	validate := func(path string, flags ...string) *exec.Cmd {
		args := []string{"validate-test-all-summary", "--summary", path}
		return exec.Command(validator, append(args, flags...)...)
	}
	check := func(path string, code int, want string, flags ...string) {
		t.Helper()
		cmd := validate(path, append([]string{"--report-dir", reportDir}, flags...)...)
		out, err := cmd.CombinedOutput()
		got := 0
		if err != nil {
			exit, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatalf("run validator: %v", err)
			}
			got = exit.ExitCode()
		}
		if got != code || !strings.Contains(string(out), want) {
			t.Fatalf("got %d %q; want %d %q", got, out, code, want)
		}
	}
	delete(identity, "required_steps")
	identity["schema"] = "tetra.test-all.shadow-observation.v1"
	identity["plan_sha256"] = fmt.Sprintf("%x", sha256.Sum256(plan))
	hostSmoke := read(filepath.Join(reportDir, "host-smoke.json"))
	artifacts := map[string]string{"host-smoke.json": fmt.Sprintf("%x", sha256.Sum256(hostSmoke))}
	for _, step := range summary.Steps {
		artifacts[step.Log] = fmt.Sprintf("%x", sha256.Sum256(read(filepath.Join(reportDir, step.Log))))
	}
	identity["artifacts"] = artifacts
	binding := []string{"--shadow-plan", planPath, "--shadow-observation", observationPath}
	for _, path := range []string{jsonPath, toonPath} {
		t.Run(filepath.Ext(path)[1:], func(t *testing.T) {
			name := filepath.Base(path)
			artifacts[name] = fmt.Sprintf("%x", sha256.Sum256(read(path)))
			write(observationPath, identity)
			check(path, 0, "SHADOW PASS", binding...)
			check(path, 0, "")
			delete(artifacts, name)
		})
	}
	check(jsonPath, 2, "both required", "--shadow-plan=", "--shadow-observation=")

	t.Run("failure diagnostic", func(t *testing.T) {
		var failedPlan map[string]any
		if err := json.Unmarshal(plan, &failedPlan); err != nil {
			t.Fatal(err)
		}
		failedPlan["attempt_id"], identity["attempt_id"] = "fixture-002", "fixture-002"
		failedPlanBytes := write(planPath, failedPlan)
		identity["plan_sha256"] = fmt.Sprintf("%x", sha256.Sum256(failedPlanBytes))
		failedDir := filepath.Join(root, "failed-report")
		out, err := runTestAll(t, root, []string{"TETRA_FAKE_SMOKE_FAILURE_TARGET=linux-x64"},
			"--quick", "--json-only", "--report-dir", failedDir)
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
			t.Fatalf("host smoke did not fail: %v\n%s", err, out)
		}
		failed := decodeTestAllSummary(t, out)
		log := testAllStepLog(t, failed, "host smoke linux-x64")
		path := filepath.Join(failedDir, "summary.json")
		identity["artifacts"] = map[string]string{
			"summary.json": fmt.Sprintf("%x", sha256.Sum256(read(path))),
			log:            fmt.Sprintf("%x", sha256.Sum256(read(filepath.Join(failedDir, log)))),
		}
		write(observationPath, identity)
		cmd := validate(path, append([]string{"--shadow-failure-json"}, binding...)...)
		raw, err := cmd.Output()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
			t.Fatalf("diagnostic changed original exit: %v\n%s", err, raw)
		}
		var diagnostic struct {
			Target  string `json:"target"`
			Failure struct {
				Step string `json:"step"`
			} `json:"first_required_failure"`
			Log struct {
				Path string `json:"path"`
			} `json:"log"`
		}
		if err := json.Unmarshal(raw, &diagnostic); err != nil ||
			diagnostic.Target != "linux-x64" || diagnostic.Failure.Step != "host smoke linux-x64" ||
			diagnostic.Log.Path != log {
			t.Fatalf("wrong failure diagnostic: %v\n%s", err, raw)
		}
	})
}

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShadowSummaryBinding(t *testing.T) {
	tests := []struct {
		name, want string
		change     func(*testing.T, *shadowFixture)
	}{
		{"healthy", "SHADOW PASS", nil},
		{"wrong SHA", "expected candidate", func(_ *testing.T, f *shadowFixture) {
			f.observation.CandidateSHA = strings.Repeat("c", 40)
		}},
		{"wrong tree", "expected candidate", func(_ *testing.T, f *shadowFixture) {
			f.observation.CandidateTree = strings.Repeat("c", 40)
		}},
		{"old attempt", "attempt binding", func(_ *testing.T, f *shadowFixture) {
			f.observation.AttemptID = "attempt-01"
		}},
		{"different plan bytes", "attempt binding", func(_ *testing.T, f *shadowFixture) {
			f.observation.PlanSHA256 = strings.Repeat("0", 64)
		}},
		{"wrong profile", "attempt binding", func(_ *testing.T, f *shadowFixture) {
			f.observation.Profile = "separate.test-all-quick"
		}},
		{"wrong summary mode", "does not match expected mode", func(t *testing.T, f *shadowFixture) {
			f.summary.Mode = "stabilization"
			f.rewriteSummary(t)
		}},
		{"unplanned terminal step", "unplanned step", func(t *testing.T, f *shadowFixture) {
			f.summary.Steps[0].Name = "different check"
			f.rewriteSummary(t)
		}},
		{"missing terminal step", "step count does not match", func(t *testing.T, f *shadowFixture) {
			f.summary.Steps = f.summary.Steps[:len(f.summary.Steps)-1]
			f.rewriteSummary(t)
		}},
		{"missing digest", "missing observed digest for macos", func(_ *testing.T, f *shadowFixture) {
			delete(f.observation.Artifacts, "macos-smoke.json")
		}},
		{"missing artifact", "artifact macos-smoke.json", func(t *testing.T, f *shadowFixture) {
			if err := os.Remove(filepath.Join(f.dir, "macos-smoke.json")); err != nil {
				t.Fatal(err)
			}
		}},
		{"conflicting artifact", "macos-smoke.json digest mismatch", func(
			t *testing.T, f *shadowFixture,
		) {
			writeSmokeFixture(t, f.dir, "macos-smoke.json", "macos-x64", true)
		}},
		{"digest matches wrong mode", "wrong execution mode", func(t *testing.T, f *shadowFixture) {
			writeSmokeFixture(t, f.dir, "macos-smoke.json", "macos-x64", true)
			f.observation.Artifacts["macos-smoke.json"] = shadowFileDigest(t, f.dir, "macos-smoke.json")
		}},
		{"modified log", "logs/01-step.log digest mismatch", func(t *testing.T, f *shadowFixture) {
			path := filepath.Join(f.dir, "logs/01-step.log")
			if err := os.WriteFile(path, []byte("other run"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"unknown artifact", "unexpected artifact", func(_ *testing.T, f *shadowFixture) {
			f.observation.Artifacts["leftover.json"] = strings.Repeat("0", 64)
		}},
		{"advisory plan", "invalid expected plan schema", func(_ *testing.T, f *shadowFixture) {
			f.plan.Schema = "tetra.verify.advisory-quick-plan.v1"
		}},
		{"incomplete plan", "invalid expected plan: missing required step", func(
			_ *testing.T, f *shadowFixture,
		) {
			f.plan.RequiredSteps = f.plan.RequiredSteps[1:]
		}},
		{"legacy quick subset", "invalid expected plan: missing required step", func(
			_ *testing.T, f *shadowFixture,
		) {
			f.plan.Mode, f.plan.Profile = "quick", "separate.test-all-quick"
			f.plan.RequiredSteps = []string{
				"go test all packages", "json diagnostic shape", "host smoke linux-x64",
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newShadowFixture(t)
			if tc.change != nil {
				tc.change(t, &f)
			}
			code := 2
			if tc.change == nil {
				code = 0
			}
			f.check(t, code, tc.want)
		})
	}
}

func TestShadowSummaryFailurePrecedence(t *testing.T) {
	for _, scenario := range []string{
		"absent", "changed", "later pass", "bound partial", "other attempt", "unknown step",
	} {
		t.Run(scenario, func(t *testing.T) {
			f := newShadowFixture(t)
			failure := &shadowFailure{Step: "cross-target build smoke macos-x64", ExitCode: 1}
			f.observation.RequiredFailure = failure
			code, want := 1, "SHADOW FAIL: "+failure.Error()
			switch scenario {
			case "absent":
				if err := os.Remove(filepath.Join(f.dir, "summary.json")); err != nil {
					t.Fatal(err)
				}
				f.observation.Artifacts = nil
			case "changed":
				path := filepath.Join(f.dir, "summary.json")
				if err := os.WriteFile(path, []byte("modified"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "later pass":
			case "bound partial":
				f.observation.RequiredFailure = nil
				f.summary.Status, f.summary.FailedCount = "fail", 1
				f.summary.Steps = []testAllStep{
					{Name: failure.Step, Status: "fail", ExitCode: &failure.ExitCode},
				}
				f.observation.Artifacts = make(map[string]string)
				f.rewriteSummary(t)
			case "other attempt":
				f.observation.AttemptID = "attempt-01"
				code, want = 2, "observation does not match"
			case "unknown step":
				failure.Step = "not a planned step"
				code, want = 2, "invalid retained required failure"
			}
			f.check(t, code, want)
		})
	}
}

type shadowFixture struct {
	dir         string
	summary     testAllSummary
	plan        shadowPlan
	observation shadowObservation
}

func newShadowFixture(t *testing.T) shadowFixture {
	t.Helper()
	dir, summary := fullSummaryFixture(t, "full")
	writeFullSummaryFixture(t, dir, summary)
	id := shadowIdentity{
		strings.Repeat("a", 40), strings.Repeat("b", 40), "attempt-02", "separate.test-all-full", "full",
	}
	plan := shadowPlan{shadowPlanSchema, id, append([]string{}, fullPassingSteps...)}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	artifacts := map[string]string{"summary.json": shadowFileDigest(t, dir, "summary.json")}
	for i := range summary.Steps {
		name := fmt.Sprintf("logs/%02d-step.log", i+1)
		artifacts[name] = shadowFileDigest(t, dir, name)
	}
	for _, smoke := range fullSmokeEvidence {
		artifacts[smoke.file] = shadowFileDigest(t, dir, smoke.file)
	}
	return shadowFixture{dir, summary, plan, shadowObservation{
		Schema: shadowObservationSchema, shadowIdentity: id,
		PlanSHA256: fmt.Sprintf("%x", sha256.Sum256(raw)), Artifacts: artifacts,
	}}
}

func (f shadowFixture) rewriteSummary(t *testing.T) {
	t.Helper()
	raw := writeFullSummaryFixture(t, f.dir, f.summary)
	f.observation.Artifacts["summary.json"] = fmt.Sprintf("%x", sha256.Sum256(raw))
}

func (f shadowFixture) check(t *testing.T, wantCode int, want string) {
	t.Helper()
	var out bytes.Buffer
	code := f.run(t, false, &out, &out)
	if code != wantCode || !strings.Contains(out.String(), want) {
		t.Fatalf("got %d %q; want %d %q", code, out.String(), wantCode, want)
	}
}

func (f shadowFixture) run(t *testing.T, failureJSON bool, out, diagnostic io.Writer) int {
	t.Helper()
	for name, input := range map[string]any{"plan.json": f.plan, "observation.json": f.observation} {
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(f.dir, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return runShadowCheck(filepath.Join(f.dir, "plan.json"), filepath.Join(f.dir, "observation.json"),
		filepath.Join(f.dir, "summary.json"), f.dir, "auto", failureJSON, out, diagnostic)
}

func shadowFileDigest(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

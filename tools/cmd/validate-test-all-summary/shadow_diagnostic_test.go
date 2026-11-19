package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShadowFailureDiagnosticKeepsFirstFailure(t *testing.T) {
	for _, scenario := range []string{
		"complete", "missing summary", "stale log", "missing smoke", "conflicting target",
		"diagnostic pass", "later failure", "output error", "foreign attempt",
	} {
		t.Run(scenario, func(t *testing.T) {
			f := newShadowFixture(t)
			first := shadowFailure{Step: "cross-target build smoke macos-x64", ExitCode: 1}
			marker := filepath.Join(f.dir, "should-not-exist")
			firstLog := ""
			for i, step := range f.summary.Steps {
				switch step.Name {
				case first.Step:
					f.summary.Steps[i].Status, f.summary.Steps[i].ExitCode = "fail", &first.ExitCode
					f.summary.Steps[i].Command = "touch " + marker
					firstLog = fmt.Sprintf("logs/%02d-step.log", i+1)
				case "cross-target build smoke windows-x64":
					exit := 9
					f.summary.Steps[i].Status, f.summary.Steps[i].ExitCode = "fail", &exit
				}
			}
			f.summary.Status, f.summary.FailedCount = "fail", 2
			f.rewriteSummary(t)
			smokeFile := "macos-smoke.json"
			wantSummary, wantLog, wantSmoke := "bound", "bound", "bound"
			f.observation.RequiredFailure = &first
			switch scenario {
			case "complete":
				f.observation.RequiredFailure = nil
			case "missing summary":
				removeDiagnosticFixture(t, f.dir, "summary.json")
				wantSummary, wantLog = "unavailable", "unavailable"
			case "stale log":
				if err := os.WriteFile(filepath.Join(f.dir, firstLog), []byte("stale log"), 0o644); err != nil {
					t.Fatal(err)
				}
				wantLog = "unavailable"
			case "missing smoke":
				removeDiagnosticFixture(t, f.dir, smokeFile)
				wantSmoke = "unavailable"
			case "conflicting target":
				writeSmokeFixture(t, f.dir, smokeFile, "windows-x64", false)
				f.observation.Artifacts[smokeFile] = shadowFileDigest(t, f.dir, smokeFile)
				wantSmoke = "unavailable"
			case "diagnostic pass":
				_, f.summary = fullSummaryFixture(t, "full")
				f.rewriteSummary(t)
				wantSummary, wantLog = "unavailable", "unavailable"
			case "later failure":
				for i, step := range f.summary.Steps {
					if step.Name == first.Step {
						exit := 0
						f.summary.Steps[i].Status, f.summary.Steps[i].ExitCode = "pass", &exit
					}
				}
				f.summary.FailedCount = 1
				f.rewriteSummary(t)
				wantSummary, wantLog = "unavailable", "unavailable"
			case "output error":
				var diagnostic bytes.Buffer
				code := f.run(t, true, brokenDiagnosticOutput{}, &diagnostic)
				if code != 1 ||
					!strings.Contains(diagnostic.String(), "shadow failure diagnostic unavailable") {
					t.Fatalf("output error overrode failure: %d %s", code, diagnostic.String())
				}
				return
			case "foreign attempt":
				f.observation.AttemptID = "old-attempt"
				var out bytes.Buffer
				if code := f.run(t, true, &out, io.Discard); code != 2 || out.Len() != 0 {
					t.Fatalf("foreign failure produced a diagnostic: %d %s", code, out.String())
				}
				return
			}
			var out bytes.Buffer
			if code := f.run(t, true, &out, io.Discard); code != 1 {
				t.Fatalf("diagnostic changed the failure exit: %d", code)
			}
			var got failureDiagnostic
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Schema != "tetra.test-all.shadow-failure.v1" || got.Failure != first ||
				got.shadowIdentity != f.plan.shadowIdentity ||
				got.PlanSHA256 != f.observation.PlanSHA256 || got.Target != "macos-x64" ||
				got.Cause != "unknown" || got.Reproduction.Status != "unavailable" ||
				got.Summary.Status != wantSummary || got.Log.Status != wantLog ||
				got.Smoke == nil || got.Smoke.Status != wantSmoke {
				t.Fatalf("unexpected failure diagnostic: %s", out.String())
			}
			if wantLog == "bound" && (got.Log.Path != firstLog ||
				got.Log.SHA256 != f.observation.Artifacts[firstLog]) {
				t.Fatalf("wrong failure log: %#v", got.Log)
			}
			if strings.Contains(out.String(), marker) {
				t.Fatal("unbound command leaked into reproduction data")
			}
			if _, err := os.Lstat(marker); !os.IsNotExist(err) {
				t.Fatalf("report command ran or marker could not be checked: %v", err)
			}
		})
	}
}

func removeDiagnosticFixture(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

type brokenDiagnosticOutput struct{}

func (brokenDiagnosticOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

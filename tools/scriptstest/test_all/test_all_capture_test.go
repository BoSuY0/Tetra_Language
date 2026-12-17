//go:build linux && amd64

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

	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/testallplan"
)

// Capture verifies the audit executable's build metadata as well as its digest.
func captureToolBuilder(t *testing.T, dir string) func(string, string) string {
	t.Helper()
	return func(name, pkg string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		cmd := exec.Command("go", "build", "-p=2", "-buildvcs=false", "-o", path, pkg)
		cmd.Dir = repoRoot(t)
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=go1.26.5", "GOEXPERIMENT=nodwarf5",
			"GOOS=linux", "GOARCH=amd64", "GOAMD64=v1", "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, out)
		}
		return path
	}
}

func TestTestAllCaptureProducesBoundAuditAndTerminalResults(t *testing.T) {
	t.Parallel()
	control := t.TempDir()
	repo := repoRoot(t)
	build := captureToolBuilder(t, control)
	producer := build("producer", "./tools/cmd/repo")
	audit := build(answer.TestAllAuditExecutable, "./tools/internal/verify/auditfacts/cmd")
	repro := build("verify", "./tools/cmd/verify")
	for _, scenario := range []string{"healthy", "audit and Mac fail", "Go suite fails"} {
		t.Run(scenario, func(t *testing.T) {
			root := testAllFakeRepo(t, false)
			captureFixtureTools(t, root)
			inputPath := filepath.Join(root, answer.TestAllAuditPath)
			input := captureFixtureRead(t, filepath.Join(repo, answer.TestAllAuditPath))
			if scenario == "audit and Mac fail" {
				input = []byte(strings.Replace(string(input), "Status: achieved.",
					"Status: not achieved.", 1))
			}
			captureFixtureWrite(t, inputPath, input, 0o644)
			if scenario == "Go suite fails" {
				stub := []byte("#!/usr/bin/env bash\nprintf 'Go suite fixture failure\\n'\nexit 11\n")
				captureFixtureWrite(t, filepath.Join(root, "scripts/ci/test.sh"), stub, 0o755)
			}
			plan := captureFixturePlan(t, root)
			planPath := filepath.Join(t.TempDir(), "external-plan.json")
			planBytes, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			captureFixtureWrite(t, planPath, planBytes, 0o600)
			pin := fmt.Sprintf("%x", sha256.Sum256(planBytes))
			auditPin := fmt.Sprintf("%x", sha256.Sum256(captureFixtureRead(t, audit)))
			env := append(testAllHermeticEnv(t, root, nil),
				"TETRA_TEST_CAPTURE_FIXTURE_HELPER="+producer,
				"TETRA_TEST_ALL_CAPTURE_PLAN="+planPath,
				"TETRA_TEST_ALL_CAPTURE_PLAN_SHA256="+pin,
				"TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256="+plan.ContractSHA256,
				"TETRA_TEST_ALL_CAPTURE_AUDIT="+audit,
				"TETRA_TEST_ALL_CAPTURE_AUDIT_SHA256="+auditPin)
			if scenario == "audit and Mac fail" {
				env = append(env, "TETRA_FAKE_SMOKE_FAILURE_TARGET=macos-x64")
			}
			if scenario == "healthy" {
				bad := append(append([]string{}, env...),
					"TETRA_TEST_ALL_CAPTURE_PLAN_SHA256="+strings.Repeat("0", 64))
				cmd := newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", bad,
					"--full", "--json-only", "--report-dir", filepath.Join(root, ".bad-plan"))
				out, err := cmd.CombinedOutput()
				captureFixtureExit(t, out, err, 2)
				if !strings.Contains(string(out), "does not match its independent pins") {
					t.Fatalf("wrong independent plan pin was not refused: %s", out)
				}
			}
			report := filepath.Join(root, "report")
			args := []string{"--full", "--json-only", "--report-dir", report}
			if scenario == "audit and Mac fail" {
				args = append(args, "--keep-going")
			}
			cmd := newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", env, args...)
			out, err := cmd.CombinedOutput()
			want := 1
			if scenario == "healthy" {
				want = 0
			}
			captureFixtureExit(t, out, err, want)
			claimRoot := filepath.Join(report, "shadow-capture")
			var obs struct {
				testallplan.Identity
				PlanSHA string            `json:"plan_sha256"`
				Files   map[string]string `json:"artifacts"`
				Failure *struct {
					Step string `json:"step"`
					Exit int    `json:"exit_code"`
				} `json:"required_failure"`
			}
			observed := captureFixtureRead(t, filepath.Join(report, "shadow-observation.json"))
			if err := json.Unmarshal(observed, &obs); err != nil ||
				obs.Identity != plan.Identity || obs.PlanSHA != pin || obs.Files["summary.json"] == "" {
				t.Fatalf("wrong sourced observation: %s (%v)", observed, err)
			}
			terms := captureFixtureTerminals(t, claimRoot, pin, plan.Identity)
			mustBeCaptured := func(name string) {
				t.Helper()
				digest := fmt.Sprintf("%x", sha256.Sum256(captureFixtureRead(t,
					filepath.Join(report, name))))
				if obs.Files[name] != digest {
					t.Fatalf("artifact %s not matched to its original bytes", name)
				}
			}
			mustBeCaptured("logs/01-repo-test-script.log")
			if terms["repo test script"].Kind != "go-suite-terminal" ||
				terms["repo test script"].ResultMode != "gate" {
				t.Fatalf("wrong Go-suite terminal evidence: %+v", terms["repo test script"])
			}
			switch scenario {
			case "healthy":
				if obs.Failure != nil {
					t.Fatalf("healthy runner recorded a failure: %s", observed)
				}
				mustBeCaptured("host-smoke.json")
				mustBeCaptured("macos-smoke.json")
				if terms["host smoke linux-x64"].ResultMode != "run" ||
					terms["cross-target build smoke macos-x64"].ResultMode != "build" {
					t.Fatal("runtime and build smoke evidence was not separated")
				}
			case "audit and Mac fail":
				if obs.Failure == nil || obs.Failure.Step != answer.TestAllAuditStep ||
					obs.Failure.Exit != 1 || obs.Files["macos-smoke.json"] != "" {
					t.Fatalf("missing original audit failure or false Mac evidence: %s", observed)
				}
				mustBeCaptured("wasm32-web-artifact-smoke.json")
				mac := terms["cross-target build smoke macos-x64"]
				web := terms["cross-target build smoke wasm32-web"]
				if mac.Exit == 0 || mac.Smoke.Status != "unavailable" || web.Exit != 0 ||
					web.Smoke.Status != "bound" {
					t.Fatalf("Mac failure or independent Web pass was lost: %+v, %+v", mac, web)
				}
				captureFixtureReplay(t, root, report, claimRoot, repro, audit)
			case "Go suite fails":
				if obs.Failure == nil || obs.Failure.Step != "repo test script" ||
					obs.Failure.Exit != 11 || obs.Files["host-smoke.json"] != "" {
					t.Fatalf("wrong first Go-suite failure: %s", observed)
				}
			}
			other := filepath.Join(root, "fresh-report-reused-attempt")
			cmd = newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", env,
				"--full", "--json-only", "--report-dir", other)
			out, err = cmd.CombinedOutput()
			captureFixtureExit(t, out, err, 2)
			if !strings.Contains(string(out), "attempt already claimed") {
				t.Fatalf("duplicate attempt not refused: %s", out)
			}
		})
	}
}

type captureFixtureTerminal struct {
	testallplan.Identity
	Schema     string `json:"schema"`
	PlanSHA    string `json:"plan_sha256"`
	Step       string `json:"step"`
	Exit       int    `json:"exit_code"`
	Kind       string `json:"kind"`
	ResultMode string `json:"result_mode"`
	Smoke      struct {
		Status string `json:"status"`
	} `json:"smoke"`
}

func captureFixtureTerminals(
	t *testing.T, dir, pin string, id testallplan.Identity,
) map[string]captureFixtureTerminal {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]captureFixtureTerminal{}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), "-terminal.json") {
			continue
		}
		var term captureFixtureTerminal
		raw := captureFixtureRead(t, filepath.Join(dir, entry.Name()))
		if err := json.Unmarshal(raw, &term); err != nil || term.PlanSHA != pin ||
			term.Identity != id || term.Schema != "tetra.test-all.capture-terminal.v1" ||
			term.Step == "" {
			t.Fatalf("wrong terminal record %s: %s (%v)", entry.Name(), raw, err)
		}
		out[term.Step] = term
	}
	return out
}

func captureFixtureTools(t *testing.T, root string) {
	t.Helper()
	bin := filepath.Join(root, "bin")
	goPath := filepath.Join(bin, "go")
	if err := os.Rename(goPath, goPath+"-stub"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	captureFixtureWrite(t, goPath, shellScript(
		"#!/usr/bin/env bash", "set -euo pipefail",
		`if [[ "$#" == 4 && "$1 $2 $4" == "build -o ./tools/cmd/repo" ]]; then`,
		`  cp -- "$TETRA_TEST_CAPTURE_FIXTURE_HELPER" "$3"`,
		`  exit 0`,
		`fi`,
		`exec "$0-stub" "$@"`,
	), 0o755)
}

func captureFixturePlan(t *testing.T, root string) testallplan.Plan {
	t.Helper()
	git := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Stdin = root, strings.NewReader(input)
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture Git %v: %v\n%s", args, err, raw)
		}
		return strings.TrimSpace(string(raw))
	}
	git("", "init", "-q", "--object-format=sha1")
	git("", "add", "--all")
	tree := git("", "write-tree")
	stamp := "fixture <fixture@example.test> 1700000000 +0000\n"
	sha := git("tree "+tree+"\nauthor "+stamp+"committer "+stamp+"\ncapture fixture\n",
		"hash-object", "-w", "-t", "commit", "--stdin")
	git("", "update-ref", "HEAD", sha)
	return testallplan.Plan{Schema: testallplan.SchemaV2,
		Identity: testallplan.Identity{CandidateSHA: sha, CandidateTree: tree,
			AttemptID: "fixture-attempt", Profile: testallplan.FullProfile, Mode: "full"},
		RequiredSteps: testallplan.FullStepIDs(), Platform: testallplan.FullPlatform,
		ContractSHA256: strings.Repeat("e", 64)}
}

func captureFixtureReplay(t *testing.T, root, report, claim, verifier, audit string) {
	t.Helper()
	var diagnosis struct {
		Log struct {
			Path string `json:"path"`
		} `json:"log"`
	}
	failure := filepath.Join(claim, "failure.json")
	binding := filepath.Join(claim, "audit-repro-binding.json")
	if err := json.Unmarshal(captureFixtureRead(t, failure), &diagnosis); err != nil ||
		diagnosis.Log.Path == "" {
		t.Fatalf("producer did not supply a bound failure log: %+v %v", diagnosis, err)
	}
	log := filepath.Join(report, diagnosis.Log.Path)
	run := func(action string, want int) []byte {
		t.Helper()
		cmd := exec.Command(verifier, "repro", "--test-all", action, binding, failure, log, audit)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "TETRA_VERIFY_ROOT="+root)
		out, err := cmd.CombinedOutput()
		captureFixtureExit(t, out, err, want)
		return out
	}
	run("record", 0)
	out := run("replay", 1)
	digest := fmt.Sprintf("%x", sha256.Sum256(captureFixtureRead(t, log)))
	if !strings.Contains(string(out), `"diagnostic_output_sha256":"`+digest+`"`) {
		t.Fatalf("produced binding did not reproduce the original output: %s", out)
	}
}

func captureFixtureExit(t *testing.T, out []byte, err error, want int) {
	t.Helper()
	status := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		status = exit.ExitCode()
	}
	if status != want {
		t.Fatalf("runner exit %d; want %d: %s", status, want, out)
	}
}

func captureFixtureRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func captureFixtureWrite(t *testing.T, path string, raw []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, mode); err != nil {
		t.Fatal(err)
	}
}

//go:build linux && amd64

package testall

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

const canonicalGoFixturePackage = "tetra_language/compiler"
const canonicalGoFixtureName = "TestAutoIslandStandaloneRunsNatively"
const canonicalGoFixtureCase = "./compiler/" + canonicalGoFixtureName

func TestTestAllCanonicalGoCapture(t *testing.T) {
	t.Parallel()
	producer := filepath.Join(t.TempDir(), "observe-test-all")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", producer,
		"./tools/internal/repocmd/validate-test-all-summary")
	build.Dir = repoRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build canonical Go collector: %v\n%s", err, out)
	}
	for _, scenario := range []string{"healthy", "failure", "sharded"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			root, controls := testAllFakeRepo(t, false), t.TempDir()
			prepareNestedFixture(t, root)
			bin := filepath.Join(root, "bin", "go")
			if err := os.Rename(bin, bin+"-nested"); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(bin+"-stub", bin+"-nested-stub"); err != nil {
				t.Fatal(err)
			}
			captureFixtureWrite(t, bin, []byte(canonicalGoFixtureShell), 0o755)
			plan := nestedFixturePlan(t, root)
			family := goCaptureFixtureFamily(t)
			plan.NestedInventory.Families = append(plan.NestedInventory.Families, family)
			planBytes := nestedFixtureJSON(t, plan)
			pin := fmt.Sprintf("%x", sha256.Sum256(planBytes))
			planPath := filepath.Join(controls, "plan.json")
			captureFixtureWrite(t, planPath, planBytes, 0o600)
			cgo := filepath.Join(controls, "cgo.jsonl")
			cgoEvents := nestedFixtureEvents(t, plan.NestedInventory.Families[0], "healthy")
			captureFixtureWrite(t, cgo, cgoEvents, 0o600)
			status := "pass"
			shards, exit, wrapperExit := "0", 0, 0
			if scenario == "failure" {
				status, exit, wrapperExit = "fail", 31, 1
			} else if scenario == "sharded" {
				shards = "1"
			}
			stream := filepath.Join(controls, "canonical.jsonl")
			raw := canonicalGoFixtureStream(t, status)
			captureFixtureWrite(t, stream, raw, 0o600)
			actual := filepath.Join(controls, "actual-argv.txt")
			env := append(testAllHermeticEnv(t, root, nil),
				"GOWORK=auto", "TETRA_GO_SHARDS="+shards,
				"TETRA_TEST_CAPTURE_FIXTURE_HELPER="+producer,
				"TETRA_TEST_ALL_CAPTURE_PLAN="+planPath,
				"TETRA_TEST_ALL_CAPTURE_PLAN_SHA256="+pin,
				"TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256="+plan.ContractSHA256,
				"TETRA_TEST_GOROOT="+filepath.Join(root, "fixture-toolchain"),
				"TETRA_CI_NATIVE_CLI="+filepath.Join(root, "bin", "native-fixture"),
				"TETRA_FIXTURE_CGO_JSON="+cgo, "TETRA_FIXTURE_SCENARIO=healthy",
				"TETRA_FIXTURE_CANONICAL_JSON="+stream, "TETRA_FIXTURE_CANONICAL_ARGV="+actual,
				fmt.Sprintf("TETRA_FIXTURE_CANONICAL_EXIT=%d", exit))
			report := filepath.Join(root, "report")
			cmd := newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", env,
				"--full", "--json-only", "--report-dir", report)
			out, err := cmd.CombinedOutput()
			captureFixtureExit(t, out, err, wrapperExit)
			dir := filepath.Join(report, "shadow-capture")
			wantDigest := fmt.Sprintf("%x", sha256.Sum256(raw))
			obs := readCanonicalGoFixture(t, dir, plan, pin, family)
			argv := string(captureFixtureRead(t, actual))
			if scenario == "sharded" {
				if obs.Reason != "sharded" || obs.Exit != nil || obs.Raw != "" ||
					!strings.HasPrefix(argv, "go-shard --out ") ||
					strings.Contains(argv, "--cache-results") ||
					strings.Count(argv, "\n") != 1 {
					t.Fatalf("sharder converted or replayed: %q %+v", argv, obs)
				}
				status = "incomplete"
			} else {
				expected := "go test -json ./... ./compiler/... ./cli/... ./tools/..." +
					" -p=4 -count=1 -timeout=45m"
				if argv != expected+"\n" || !slices.Equal(obs.Argv, strings.Split(expected, " ")) ||
					obs.Raw != wantDigest || obs.Exit == nil || *obs.Exit != exit || !obs.Complete ||
					obs.Env["CGO_ENABLED"] != "0" || obs.Env["GOVERSION"] != "go1.26.5" {
					t.Fatalf("wrong argv, mode, digest or exit: %q %+v", argv, obs)
				}
				log := captureFixtureRead(t, filepath.Join(report, "logs", "01-repo-test-script.log"))
				if bytes.Contains(log, raw) {
					t.Fatal("raw canonical JSON was retained in the report")
				}
				if scenario == "failure" {
					checkNestedFixtureOuterFailure(t, report, 31)
					if _, err := os.Stat(filepath.Join(dir, "nested-cgo-invocation.json")); !os.IsNotExist(err) {
						t.Fatalf("cgo ran after canonical failure: %v", err)
					}
				} else if obs.Reason != "" {
					t.Fatalf("healthy invocation left incomplete: %+v", obs)
				} else {
					nested := readNestedFixtureRows(t, report, plan, pin)
					if row := nested[canonicalGoFixtureCase]; row.Family != nestedCGOFixture ||
						row.Status != "pass" {
						t.Fatalf("same test ID lost from separate cgo family: %+v", row)
					}
				}
			}
			if obs.Rows[0].Status != status || obs.Rows[1].Status != status ||
				obs.Rows[2].Status != "incomplete" || obs.Rows[0].Test != "" ||
				obs.Rows[1].Test != canonicalGoFixtureName || obs.Rows[1].Pkg != canonicalGoFixturePackage {
				t.Fatalf("package and exact case receipts were conflated: %+v", obs.Rows)
			}
		})
	}
}

func goCaptureFixtureFamily(t *testing.T) testallplan.ChildFamily {
	t.Helper()
	family := testallplan.ChildFamily{ID: "canonical.go", ParentStep: "repo test script",
		Protocol: "go-list-and-test-binary.v1", Coverage: "known-subset",
		SnapshotSHA256: strings.Repeat("c", 64), Environment: map[string]string{
			"GOOS": "linux", "GOARCH": "amd64", "GOTOOLCHAIN": "go1.26.5", "GOAMD64": "v1",
			"CGO_ENABLED": "0", "GOEXPERIMENT": "nodwarf5", "GOFLAGS": "", "GOENV": "off",
			"GOWORK": "auto", "TETRA_GO_SHARDS": "0", "TETRA_MEMORY_SOAK_TIER": "",
			"TETRA_SURFACE2_EXHAUSTIVE_UNICODE": "", "TETRA_BIDI_CASE_START": "", "TETRA_BIDI_CASE_END": "",
		}}
	for _, child := range []struct{ id, mode string }{
		{"go-package/" + canonicalGoFixturePackage, "go-test-package"},
		{canonicalGoFixtureCase, testallplan.ResultRun},
		{canonicalGoFixtureCase + "Missing", testallplan.ResultRun},
	} {
		family.Required = append(family.Required, testallplan.Child{
			ID: child.id, ResultMode: child.mode, Target: testallplan.FullPlatform})
	}
	var err error
	family.RevisionSHA256, err = family.Digest()
	if err != nil {
		t.Fatal(err)
	}
	return family
}

func canonicalGoFixtureStream(t *testing.T, terminal string) []byte {
	t.Helper()
	var raw bytes.Buffer
	write := func(action, name string) {
		row := map[string]string{"Action": action, "Package": canonicalGoFixturePackage}
		if name != "" {
			row["Test"] = name
		}
		if err := json.NewEncoder(&raw).Encode(row); err != nil {
			t.Fatal(err)
		}
	}
	if terminal == "pass" {
		raw.Write(fakeGoStageEvents(t, "other-packages"))
	}
	write("start", "")
	write("run", canonicalGoFixtureName)
	write(terminal, canonicalGoFixtureName)
	if terminal == "pass" {
		raw.Write(fakeGoStageEvents(t, "compiler-cases"))
	}
	write(terminal, "")
	return raw.Bytes()
}

type canonicalGoFixtureReceipt struct {
	testallplan.Identity
	PlanSHA  string            `json:"plan_sha256"`
	Revision string            `json:"family_revision_sha256"`
	Exit     *int              `json:"exit_code"`
	Complete bool              `json:"stream_complete"`
	Argv     []string          `json:"argv"`
	Env      map[string]string `json:"environment"`
	Raw      string            `json:"raw_sha256"`
	Reason   string            `json:"incomplete_reason"`
	Rows     []struct {
		Family string `json:"family_id"`
		Status string `json:"status"`
		Pkg    string `json:"package"`
		Test   string `json:"test"`
	} `json:"terminals"`
}

func readCanonicalGoFixture(t *testing.T, dir string, plan testallplan.NestedPlan,
	pin string, family testallplan.ChildFamily) canonicalGoFixtureReceipt {
	t.Helper()
	var obs canonicalGoFixtureReceipt
	raw := captureFixtureRead(t, filepath.Join(dir, "canonical-go-observation.json"))
	if err := json.Unmarshal(raw, &obs); err != nil || obs.Identity != plan.Identity ||
		obs.PlanSHA != pin || obs.Revision != family.RevisionSHA256 || len(obs.Rows) != 3 {
		t.Fatalf("invalid bound observation: %s: %v", raw, err)
	}
	for _, row := range obs.Rows {
		if row.Family != "canonical.go" {
			t.Fatalf("wrong family in projected row: %+v", row)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "canonical-go-stage.json")); !os.IsNotExist(err) {
		t.Fatalf("staged evidence escaped into report: %v", err)
	}
	return obs
}

const canonicalGoFixtureShell = `#!/usr/bin/env bash
set -euo pipefail
if [[ "${1-} ${2-}" == "env -json" ]]; then
  [[ "$GOENV" == off ]]
  printf '{"GOOS":"linux","GOARCH":"amd64","GOVERSION":"go1.26.5",'
  printf '"GOTOOLCHAIN":"%s","GOEXPERIMENT":"%s",' "$GOTOOLCHAIN" "$GOEXPERIMENT"
  printf '"CGO_ENABLED":"%s","GOAMD64":"%s",' "$CGO_ENABLED" "$GOAMD64"
  printf '"GOFLAGS":"%s","GOENV":"","GOWORK":"%s/go.work"}\n' "$GOFLAGS" "$PWD"
  exit 0
fi
if [[ "${1-} ${2-} ${3-}" == "test -json ./..." ]]; then
  printf 'go %s\n' "$*" >>"$TETRA_FIXTURE_CANONICAL_ARGV"
  cat "$TETRA_FIXTURE_CANONICAL_JSON"
  exit "$TETRA_FIXTURE_CANONICAL_EXIT"
fi
if [[ "${1-}" == build && "${*: -1}" == ./tools/cmd/go-shard ]]; then
  while [[ "$1" != -o ]]; do shift; done
  cat >"$2" <<'SHARD'
#!/usr/bin/env bash
printf 'go-shard %s\n' "$*" >>"$TETRA_FIXTURE_CANONICAL_ARGV"
bash bin/emit-go-events
SHARD
  chmod +x "$2"
  exit 0
fi
exec "$0-nested" "$@"
`

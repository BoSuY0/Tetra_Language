//go:build linux && amd64

package testall

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

const nestedCGOFixture = "merge.cgo-refusals"
const nestedNativeFixture = "merge.linux-native-reports"

type nestedFixtureRow struct {
	Family      string            `json:"family_id"`
	Revision    string            `json:"family_revision_sha256"`
	ID          string            `json:"id"`
	ResultMode  string            `json:"result_mode"`
	Target      string            `json:"target"`
	Environment map[string]string `json:"environment"`
	Status      string            `json:"status"`
	ExitCode    *int              `json:"exit_code"`
	Artifact    *struct {
		Path string `json:"path"`
		SHA  string `json:"sha256"`
	} `json:"artifact"`
}

func TestTestAllNestedCaptureUsesChildSinks(t *testing.T) {
	t.Parallel()
	producer := filepath.Join(t.TempDir(), "observe-test-all")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", producer,
		"./tools/internal/repocmd/validate-test-all-summary")
	build.Dir = repoRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build nested producer: %v\n%s", err, out)
	}
	for _, scenario := range []string{"healthy", "gaps", "cgo fail", "native fail", "wrong cgo"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			root := testAllFakeRepo(t, false)
			prepareNestedFixture(t, root)
			plan := nestedFixturePlan(t, root)
			cgo, native := plan.NestedInventory.Families[0], plan.NestedInventory.Families[1]
			controls := t.TempDir()
			planBytes := nestedFixtureJSON(t, plan)
			planPath := filepath.Join(controls, "plan.json")
			captureFixtureWrite(t, planPath, planBytes, 0o600)
			pin := fmt.Sprintf("%x", sha256.Sum256(planBytes))
			stream := filepath.Join(controls, "cgo.jsonl")
			captureFixtureWrite(t, stream, nestedFixtureEvents(t, cgo, scenario), 0o600)
			report := filepath.Join(root, "report")
			env := append(testAllHermeticEnv(t, root, nil),
				"TETRA_TEST_CAPTURE_FIXTURE_HELPER="+producer,
				"TETRA_TEST_ALL_CAPTURE_PLAN="+planPath,
				"TETRA_TEST_ALL_CAPTURE_PLAN_SHA256="+pin,
				"TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256="+plan.ContractSHA256,
				"TETRA_TEST_GOROOT="+filepath.Join(root, "fixture-toolchain"),
				"TETRA_CI_NATIVE_CLI="+filepath.Join(root, "bin", "native-fixture"),
				"TETRA_FIXTURE_CGO_JSON="+stream, "TETRA_FIXTURE_SCENARIO="+scenario)
			cmd := newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", env,
				"--full", "--json-only", "--report-dir", report)
			out, err := cmd.CombinedOutput()
			want := 0
			if scenario == "cgo fail" || scenario == "native fail" || scenario == "gaps" {
				want = 1
			}
			captureFixtureExit(t, out, err, want)
			capture := filepath.Join(report, "shadow-capture")
			rows := readNestedFixtureRows(t, report, plan, pin)
			var invoke struct {
				Argv     []string          `json:"argv"`
				Env      map[string]string `json:"environment"`
				ExitCode int               `json:"exit_code"`
			}
			raw := captureFixtureRead(t, filepath.Join(capture, "nested-cgo-invocation.json"))
			if json.Unmarshal(raw, &invoke) != nil || len(invoke.Argv) != 9 ||
				!slices.Equal(invoke.Argv[:5],
					[]string{"go", "test", "-json", "./compiler", "./compiler/tests/memory"}) ||
				!slices.Equal(invoke.Argv[7:], []string{"-count=1", "-timeout=10m"}) ||
				invoke.Env["CGO_ENABLED"] != "1" {
				t.Fatalf("wrong observed cgo argv/env: %s", raw)
			}
			switch scenario {
			case "healthy":
				if len(rows) != len(cgo.Required)+len(native.Required) {
					t.Fatalf("wrong nested roster: %+v", rows)
				}
				for _, row := range rows {
					if row.Status != "pass" || row.Artifact == nil {
						t.Fatalf("missing child outcome or artifact: %+v", row)
					}
				}
			case "gaps":
				for _, child := range cgo.Required[:3] {
					if rows[child.ID].Status != "incomplete" {
						t.Fatalf("skip, foreign package or missing terminal passed: %s", child.ID)
					}
				}
				if got := rows[cgo.Required[3].ID].Status; got != "pass" {
					t.Fatalf("unrelated named cgo pass lost: %s", got)
				}
				for _, row := range rows {
					if row.Family == native.ID && row.Status == "pass" {
						t.Fatalf("failed suites-only validation did not constrain a report: %+v", row)
					}
				}
				if rows["native/linux-x64/atomic-stress"].Artifact != nil ||
					rows["native/linux-x64/abi"].Artifact == nil {
					t.Fatal("a wrong-target report qualified or an observed valid report was lost")
				}
			case "wrong cgo":
				for _, child := range cgo.Required {
					if rows[child.ID].Status != "incomplete" {
						t.Fatalf("foreign target qualified a cgo result: %s", child.ID)
					}
				}
			case "cgo fail":
				if invoke.ExitCode != 17 || rows[cgo.Required[0].ID].Status != "fail" ||
					len(rows) != len(cgo.Required) {
					t.Fatalf("cgo failure was overwritten or native launched afterward: %+v", rows)
				}
				checkNestedFixtureOuterFailure(t, report, 17)
			case "native fail":
				row := rows["native/linux-x86/abi"]
				if row.Status != "fail" || row.ExitCode == nil || *row.ExitCode != 19 ||
					row.Artifact != nil || len(rows) != len(cgo.Required)+1 {
					t.Fatalf("missing native failure or guessed missing child: %+v", rows)
				}
				checkNestedFixtureOuterFailure(t, report, 19)
			}
		})
	}
}

func prepareNestedFixture(t *testing.T, root string) {
	t.Helper()
	captureFixtureTools(t, root)
	for _, name := range []string{"scripts/ci/test.sh", "scripts/ci/test-tiers.json"} {
		path := filepath.Join(root, name)
		captureFixtureWrite(t, path, captureFixtureRead(t, filepath.Join(repoRoot(t), name)), 0o755)
	}
	bin := filepath.Join(root, "bin")
	writePassingPython(t, bin)
	writePassingTodiumScopeTest(t, root)
	captureFixtureWrite(t, filepath.Join(root, "fixture-toolchain", "bin", "gofmt"),
		shellScript("#!/usr/bin/env bash", "exit 0"), 0o755)
	captureFixtureWrite(t, filepath.Join(bin, "go"), []byte(nestedGoFixture), 0o755)
	captureFixtureWrite(t, filepath.Join(bin, "native-fixture"), []byte(nestedNativeStub), 0o755)
}

const nestedGoFixture = `#!/usr/bin/env bash
set -euo pipefail
if [[ "$#" == 4 && "$1 $2 $4" == "build -o ./tools/internal/repocmd/validate-test-all-summary" ]]; then
  cp -- "$TETRA_TEST_CAPTURE_FIXTURE_HELPER" "$3"
  exit 0
fi
` + fakeGoRootQuery + `
if [[ "$*" == "env GOOS GOARCH CGO_ENABLED" ]]; then
  arch=amd64
  if [[ "$TETRA_FIXTURE_SCENARIO" == "wrong cgo" ]]; then arch=386; fi
  printf 'linux\n%s\n%s\n' "$arch" "$CGO_ENABLED"
  exit 0
fi
if [[ "${1-} ${2-} ${3-}" == "test -json ./..." ]]; then
  exec bash bin/emit-go-events
fi
if [[ "${1-} ${2-}" == "test -json" ]]; then
  cat -- "$TETRA_FIXTURE_CGO_JSON"
  if [[ "$TETRA_FIXTURE_SCENARIO" == "cgo fail" ]]; then exit 17; fi
  exit 0
fi
if [[ "${1-} ${2-}" == "run -buildvcs=false" &&
      "${3-}" == ./tools/internal/repocmd/validate-linux-native-targets ]]; then
  if [[ -n "${TETRA_FIXTURE_NATIVE_GO:-}" ]]; then
    printf '%s\n' go "$@" >>"$TETRA_FIXTURE_NATIVE_VALIDATION_LOG"
    [[ "$4 $5" == "--suites-only --targets" && "$6" == /proc/*/fd/* ]]
    if (: >"$6") 2>/dev/null; then exit 94; fi
    printf '{}\n' >"$TETRA_TEST_ALL_NESTED_SCRATCH/linux-native/targets.json"
    printf '{}\n' >"$TETRA_TEST_ALL_NESTED_SCRATCH/linux-native/x86-abi.json"
    if [[ "$TETRA_FIXTURE_SCENARIO" == "retained drift" ]]; then
      printf '{}\n' >"$TETRA_FIXTURE_NATIVE_REPORT_ROOT/nested-artifacts/x32-fuzz.json"
    fi
    GOCACHE="$TETRA_FIXTURE_NATIVE_GOCACHE" GOMODCACHE="$TETRA_FIXTURE_NATIVE_GOMODCACHE" \
      GOPROXY=off GOSUMDB=off GOWORK=auto \
      exec "$TETRA_FIXTURE_NATIVE_GO" -C "$TETRA_FIXTURE_NATIVE_SOURCE" "$@"
  fi
  if [[ "$TETRA_FIXTURE_SCENARIO" == gaps ]]; then exit 23; fi
  exit 0
fi
exec "$0-stub" "$@"
`

const nestedNativeStub = `#!/usr/bin/env bash
set -euo pipefail
if [[ "$1" == targets ]]; then
  if [[ -n "${TETRA_FIXTURE_NATIVE_INPUTS:-}" ]]; then
    cat "$TETRA_FIXTURE_NATIVE_INPUTS/targets.json"
  else
    printf '{}\n'
  fi
  exit 0
fi
test "$1 $2 $4 $5" = "test --target $4 --report=json"
if [[ "$TETRA_FIXTURE_SCENARIO" == "native fail" && "$3 $4" == "x86 --abi" ]]; then
  exit 19
fi
if [[ -n "${TETRA_FIXTURE_NATIVE_INPUTS:-}" ]]; then
  if [[ "$TETRA_FIXTURE_SCENARIO" == "prepare drift" && "$3 $4" == "x32 --fuzz" ]]; then
    printf '{}\n' >"$TETRA_FIXTURE_NATIVE_REPORT_ROOT/nested-artifacts/targets.json"
  fi
  suite="${4#--}"
  cat "$TETRA_FIXTURE_NATIVE_INPUTS/$3-${suite%-stress}.json"
  exit 0
fi
target="linux-$3"
if [[ "$TETRA_FIXTURE_SCENARIO" == gaps && "$3 $4" == "x64 --atomic-stress" ]]; then
  target=linux-x32
fi
printf '{"target":"%s","total":1,"passed":1,"failed":0,' "$target"
printf '"files":[{"filename":"stub.tetra"}],'
printf '"results":[{"name":"stub","filename":"stub.tetra","passed":true,"exit_code":0}]}\n'
`

func nestedFixturePlan(t *testing.T, root string) testallplan.NestedPlan {
	t.Helper()
	outer := captureFixturePlan(t, root)
	cgo := testallplan.ChildFamily{
		ID: nestedCGOFixture, ParentStep: "repo test script", Protocol: "cgo-prewrite-refusal.v2",
		Environment: map[string]string{"CGO_ENABLED": "1"},
	}
	for _, id := range []string{
		"./compiler/TestAutoIslandStandaloneRunsNatively",
		"./compiler/tests/memory/TestAutoIslandClosedSourceRouteV2Native",
		"./compiler/tests/memory/TestStandaloneStaticV2AutoClosedIslandCGO1PreWriteRefusal",
		"./compiler/tests/memory/TestExplicitIslandStaticRouteV2CGO1PreWriteRefusal",
	} {
		cgo.Required = append(cgo.Required, testallplan.Child{ID: id,
			ResultMode: testallplan.ChildRejection, Target: testallplan.FullPlatform})
	}
	native := testallplan.ChildFamily{
		ID: nestedNativeFixture, ParentStep: "repo test script", Protocol: "native-suites-only.v1",
		Pending: []string{
			"x86 island free executable smoke", "x86 actor-state self-host runtime smoke",
			"x32 island free executable smoke", "x32 actor-state self-host runtime smoke",
		},
	}
	for _, triple := range []string{"x86", "x64", "x32"} {
		for _, suite := range []string{"abi", "atomic-stress", "fuzz"} {
			target := "linux-" + triple
			native.Required = append(native.Required, testallplan.Child{
				ID: "native/" + target + "/" + suite, Target: target,
				ResultMode: testallplan.ChildNativeReport,
				Artifact:   triple + "-" + strings.TrimSuffix(suite, "-stress") + ".json",
			})
		}
	}
	families := []testallplan.ChildFamily{cgo, native, {ID: "future-unknown-family"}}
	for i := range families[:2] {
		for _, name := range []string{"scripts/ci/test.sh", "scripts/ci/test-tiers.json"} {
			cmd := exec.Command("git", "rev-parse", "HEAD:"+name)
			cmd.Dir = root
			raw, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			families[i].Inputs = append(families[i].Inputs, testallplan.Revision{
				Path: name, OID: strings.TrimSpace(string(raw)),
			})
		}
		var err error
		families[i].RevisionSHA256, err = families[i].Digest()
		if err != nil {
			t.Fatal(err)
		}
	}
	outer.Schema = testallplan.SchemaV3
	return testallplan.NestedPlan{Plan: outer, NestedInventory: testallplan.NestedInventory{
		Schema: testallplan.NestedInventorySchema, Profile: outer.Profile, Platform: outer.Platform,
		ApprovedCommit: outer.CandidateSHA, ApprovedTree: outer.CandidateTree, Families: families,
		Unresolved: []string{"dynamic nested roster"},
	}}
}

func nestedFixtureEvents(t *testing.T, family testallplan.ChildFamily, scenario string) []byte {
	t.Helper()
	var stream bytes.Buffer
	emit := func(action, pkg, name string) {
		t.Helper()
		row := map[string]string{"Action": action, "Package": pkg, "Test": name}
		if err := json.NewEncoder(&stream).Encode(row); err != nil {
			t.Fatal(err)
		}
	}
	for i, child := range family.Required {
		split := strings.LastIndex(child.ID, "/")
		pkg, name := "tetra_language/"+child.ID[2:split], child.ID[split+1:]
		if scenario == "gaps" && i == 1 {
			pkg = "tetra_language/compiler/foreign"
		}
		emit("run", pkg, name)
		switch {
		case scenario == "gaps" && i == 0:
			emit("skip", pkg, name)
		case scenario == "gaps" && i == 2:
			emit("pass", pkg, name+"/not-the-parent")
		case scenario == "cgo fail" && i == 0:
			emit("fail", pkg, name)
			emit("pass", pkg, name)
		default:
			emit("pass", pkg, name)
		}
	}
	emit("pass", "tetra_language/compiler", "")
	return stream.Bytes()
}

func readNestedFixtureRows(
	t *testing.T, report string, plan testallplan.NestedPlan, pin string,
) map[string]nestedFixtureRow {
	t.Helper()
	raw := captureFixtureRead(t, filepath.Join(report, "shadow-capture", "nested-observation.json"))
	var obs struct {
		testallplan.Identity
		Schema  string             `json:"schema"`
		Pin     string             `json:"plan_sha256"`
		Results []nestedFixtureRow `json:"terminals"`
	}
	if err := json.Unmarshal(raw, &obs); err != nil || obs.Pin != pin ||
		obs.Identity != plan.Identity || obs.Schema != "tetra.test-all.nested-observation.v1" {
		t.Fatalf("wrong captured sidecar: %s (%v)", raw, err)
	}
	rows := make(map[string]nestedFixtureRow)
	for _, result := range obs.Results {
		valid := false
		for _, family := range plan.NestedInventory.Families[:2] {
			for _, child := range family.Required {
				valid = valid || (family.ID == result.Family &&
					family.RevisionSHA256 == result.Revision && child.ID == result.ID &&
					child.ResultMode == result.ResultMode && child.Target == result.Target)
			}
		}
		if !valid || rows[result.ID].ID != "" {
			t.Fatalf("foreign, duplicate or unsupported child: %+v", result)
		}
		if result.Artifact != nil {
			ref := result.Artifact
			if !strings.HasPrefix(ref.Path, "shadow-capture/nested-artifacts/") ||
				strings.Contains(ref.Path, "..") ||
				fmt.Sprintf("%x", sha256.Sum256(captureFixtureRead(t,
					filepath.Join(report, ref.Path)))) != ref.SHA {
				t.Fatalf("invalid captured artifact: %+v", ref)
			}
		}
		if result.Family == nestedCGOFixture && result.ExitCode != nil {
			t.Fatalf("fabricated per-test exit code: %+v", result)
		}
		rows[result.ID] = result
	}
	return rows
}

func checkNestedFixtureOuterFailure(t *testing.T, report string, want int) {
	t.Helper()
	raw := captureFixtureRead(t, filepath.Join(report, "shadow-observation.json"))
	var obs struct {
		Failure struct {
			Step string `json:"step"`
			Exit int    `json:"exit_code"`
		} `json:"required_failure"`
	}
	if err := json.Unmarshal(raw, &obs); err != nil || obs.Failure.Step != "repo test script" ||
		obs.Failure.Exit != want {
		t.Fatalf("original parent failure was lost: %+v (%v)", obs, err)
	}
}

func nestedFixtureJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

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

	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/testallplan"
)

const sharedNestedLeaf = canonicalGoFixtureCase

func summaryCommand(consumer string, args ...string) *exec.Cmd {
	return exec.Command(consumer, append([]string{"validate-test-all-summary"}, args...)...)
}

type nestedBridgeComparison struct {
	testallplan.Identity
	PlanSHA         string            `json:"plan_sha256"`
	Bound           bool              `json:"capture_bound"`
	LocalStatus     string            `json:"local_status"`
	ProtectedStatus string            `json:"protected_status"`
	CGOGroupExit    *int              `json:"cgo_group_exit_code"`
	NativeGroupExit *int              `json:"native_group_exit_code"`
	Children        []nestedBridgeRow `json:"children"`
	Gaps            []string          `json:"gaps"`
}

type nestedBridgeRow struct {
	nestedFixtureRow
	Reason string `json:"reason"`
}

func TestTestAllNestedPlannerCaptureConsumer(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	build := func(name, pkg string) string {
		t.Helper()
		path := filepath.Join(bin, name)
		cmd := exec.Command("go", "build", "-p=2", "-buildvcs=false", "-o", path, pkg)
		cmd.Dir = repoRoot(t)
		// The pinned audit tool must be static, including under go test -race.
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, raw)
		}
		return path
	}
	verify := build("verify", "./tools/cmd/verify")
	consumer := build("consumer", "./tools/cmd/repo")
	audit := build(answer.TestAllAuditExecutable, "./tools/internal/verify/auditfacts/cmd")
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	cacheEnv := exec.Command(goBin, "env", "GOCACHE", "GOMODCACHE")
	cacheEnv.Dir = repoRoot(t)
	rawEnv, err := cacheEnv.Output()
	caches := strings.Split(strings.TrimSuffix(string(rawEnv), "\n"), "\n")
	if err != nil || len(caches) != 2 {
		t.Fatalf("Go cache paths unavailable: %v", err)
	}
	t.Run("audit alternatives", func(t *testing.T) {
		t.Parallel()
		testPinnedAuditAlternatives(t, verify, consumer, audit)
	})
	for _, scenario := range []string{
		"healthy", "cgo fail", "native fail", "report fail", "validator fail",
		"retained drift", "prepare drift",
	} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			root, controls := testAllFakeRepo(t, false), t.TempDir()
			prepareNestedFixture(t, root)
			approved, candidate, roster := nestedBridgeApproval(t, root)
			rosterPath := filepath.Join(controls, "approved-go.json")
			rosterBytes := nestedFixtureJSON(t, roster)
			captureFixtureWrite(t, rosterPath, rosterBytes, 0o600)
			contractPath := filepath.Join(controls, "contract.json")
			contract := nestedBridgePlan(t, verify, root, "--approved", approved, "--print-contract")
			captureFixtureWrite(t, contractPath, contract, 0o600)
			planPath := filepath.Join(controls, "plan.json")
			planBytes := nestedBridgePlan(t, verify, root, "--approved", approved,
				"--head", candidate, "--attempt", "nested-bridge", "--nested",
				"--go-roster", rosterPath, "--go-roster-sha256", nestedBridgeDigest(rosterBytes))
			captureFixtureWrite(t, planPath, planBytes, 0o600)
			var plan testallplan.NestedPlan
			if err := json.Unmarshal(planBytes, &plan); err != nil ||
				plan.CandidateSHA != candidate || plan.CandidateTree != roster.Tree ||
				plan.NestedInventory.ApprovedCommit != approved ||
				plan.NestedInventory.ApprovedTree != roster.ApprovedTree ||
				plan.ContractSHA256 != nestedBridgeDigest(contract) ||
				len(plan.NestedInventory.Families) != 3 {
				t.Fatalf("unexpected real planner output: %v\n%s", err, planBytes)
			}
			var cgo testallplan.ChildFamily
			for _, family := range plan.NestedInventory.Families {
				if family.ID == nestedCGOFixture {
					cgo = family
				}
			}
			if len(cgo.Required) != 4 || cgo.Required[0].ID != sharedNestedLeaf {
				t.Fatalf("unexpected pinned cgo roster: %+v", cgo)
			}
			stream := filepath.Join(controls, "cgo.jsonl")
			events := nestedFixtureEvents(t, cgo, "healthy")
			if scenario == "cgo fail" {
				events = bytes.Replace(events, []byte(`"Action":"pass"`), []byte(`"Action":"fail"`), 1)
			}
			captureFixtureWrite(t, stream, events, 0o600)
			report := filepath.Join(root, "report")
			argvLog := filepath.Join(controls, "validator-argv.txt")
			fixtures := nativeBridgeInputs(t, scenario)
			pin := nestedBridgeDigest(planBytes)
			env := append(testAllHermeticEnv(t, root, nil),
				"TETRA_TEST_CAPTURE_FIXTURE_HELPER="+consumer,
				"TETRA_TEST_ALL_CAPTURE_PLAN="+planPath,
				"TETRA_TEST_ALL_CAPTURE_PLAN_SHA256="+pin,
				"TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256="+plan.ContractSHA256,
				"TETRA_TEST_GOROOT="+filepath.Join(root, "fixture-toolchain"),
				"TETRA_CI_NATIVE_CLI="+filepath.Join(root, "bin", "native-fixture"),
				"TETRA_FIXTURE_CGO_JSON="+stream, "TETRA_FIXTURE_SCENARIO="+scenario,
				"TETRA_FIXTURE_NATIVE_GO="+goBin, "TETRA_FIXTURE_NATIVE_SOURCE="+repoRoot(t),
				"TETRA_FIXTURE_NATIVE_GOCACHE="+caches[0], "TETRA_FIXTURE_NATIVE_GOMODCACHE="+caches[1],
				"TETRA_FIXTURE_NATIVE_INPUTS="+fixtures, "TETRA_FIXTURE_NATIVE_VALIDATION_LOG="+argvLog,
				"TETRA_FIXTURE_NATIVE_REPORT_ROOT="+filepath.Join(report, "shadow-capture"))
			cmd := newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", env,
				"--full", "--json-only", "--report-dir", report)
			out, err := cmd.CombinedOutput()
			if scenario == "healthy" || scenario == "retained drift" {
				captureFixtureExit(t, out, err, 0)
			} else {
				captureFixtureExit(t, out, err, 1)
			}
			consume := func(t *testing.T, report string, want int) nestedBridgeComparison {
				t.Helper()
				cmd := summaryCommand(consumer, "compare-nested", "--report-dir", report,
					"--plan", planPath, "--plan-sha256", pin,
					"--contract", contractPath, "--contract-sha256", plan.ContractSHA256)
				raw, err := cmd.CombinedOutput()
				captureFixtureExit(t, raw, err, want)
				var comparison nestedBridgeComparison
				if json.Unmarshal(raw, &comparison) != nil || comparison.Identity != plan.Identity ||
					comparison.PlanSHA != pin || comparison.ProtectedStatus != "incomplete" {
					t.Fatalf("invalid comparison: %s", raw)
				}
				return comparison
			}
			switch scenario {
			case "prepare drift":
				checkNativeValidatorNotStarted(t, argvLog, report)
				checkNestedFixtureOuterFailure(t, report, 2)
				result := consume(t, report, 2)
				if result.NativeGroupExit != nil {
					t.Fatalf("never-started validator received an invented exit: %+v", result)
				}
				result.check(t, nestedNativeFixture, "native/linux-x86/abi", "incomplete")
				return
			case "validator fail":
				checkNativeBridgeValidation(t, report, argvLog, fixtures, 1, false)
				checkNestedFixtureOuterFailure(t, report, 1)
				metadata := filepath.Join(report, "shadow-capture", "nested-artifacts", "targets.json")
				if err := os.Remove(metadata); err != nil {
					t.Fatal(err)
				}
				result := consume(t, report, 1)
				row := result.check(t, nestedNativeFixture, "native/linux-x86/abi", "incomplete")
				if !result.Bound || result.LocalStatus != "fail" || result.NativeGroupExit == nil ||
					*result.NativeGroupExit != 1 || row.ExitCode != nil {
					t.Fatalf("validator exit lost or attributed to a leaf: %+v, %+v", result, row)
				}
				return
			case "report fail":
				checkNativeBridgeValidation(t, report, argvLog, fixtures, 1, false)
				claim := filepath.Join(report, "shadow-capture")
				companion := []string{"nested-native-validation.json", "nested-artifacts/targets.json"}
				for _, name := range companion {
					if err := os.Remove(filepath.Join(claim, name)); err != nil {
						t.Fatal(err)
					}
				}
				result := consume(t, report, 1)
				row := result.check(t, nestedNativeFixture, "native/linux-x64/fuzz", "fail")
				if row.ExitCode == nil || *row.ExitCode != 0 || result.NativeGroupExit != nil {
					t.Fatalf("report failure lost or assigned an invented exit: %+v, %+v", result, row)
				}
				return
			case "retained drift":
				checkNativeBridgeValidation(t, report, argvLog, fixtures, 0, true)
				result := consume(t, report, 2)
				result.check(t, nestedNativeFixture, "native/linux-x86/abi", "incomplete")
				result.check(t, nestedNativeFixture, "native/linux-x32/fuzz", "incomplete")
				result.check(t, nestedCGOFixture, sharedNestedLeaf, "pass")
				return
			case "cgo fail", "native fail":
				checkNativeValidatorNotStarted(t, argvLog, report)
				capture := filepath.Join(report, "shadow-capture")
				if err := os.Remove(filepath.Join(report, "summary.json")); err != nil {
					t.Fatal(err)
				}
				var obs struct{ Terminals []nestedFixtureRow }
				nestedBridgeRead(t, filepath.Join(capture, "nested-observation.json"), &obs)
				for _, row := range obs.Terminals {
					if row.Status == "pass" && row.Artifact != nil {
						if err := os.Remove(filepath.Join(report, row.Artifact.Path)); err != nil {
							t.Fatal(err)
						}
					}
				}
				result := consume(t, report, 1)
				if !result.Bound || result.LocalStatus != "fail" {
					t.Fatalf("lost bound required failure: %+v", result)
				}
				if scenario == "native fail" {
					path := filepath.Join(capture, "nested-artifacts", "targets.json")
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
					result = consume(t, report, 1)
					row := result.check(t, nestedNativeFixture, "native/linux-x86/abi", "fail")
					if row.ExitCode == nil || *row.ExitCode != 19 {
						t.Fatalf("wrong observed native failure: %+v", row)
					}
				} else {
					row := result.check(t, nestedCGOFixture, sharedNestedLeaf, "fail")
					if row.ExitCode != nil || result.CGOGroupExit == nil || *result.CGOGroupExit != 17 {
						t.Fatalf("cgo invocation exit was lost or assigned to a leaf: %+v", result)
					}
					result.check(t, testallplan.GoRosterFamily, sharedNestedLeaf, "incomplete")
				}
				return
			}
			checkNativeBridgeValidation(t, report, argvLog, fixtures, 0, false)
			result := consume(t, report, 2)
			if !result.Bound || result.LocalStatus != "incomplete" || result.NativeGroupExit == nil ||
				*result.NativeGroupExit != 0 ||
				!slices.Contains(result.Gaps, testallplan.GoRosterTopLevelGap) ||
				!slices.Contains(result.Gaps, "canonical.go covers only a known subset") {
				t.Fatalf("healthy wrapper promoted incomplete obligations: %+v", result)
			}
			for _, child := range cgo.Required {
				row := result.check(t, nestedCGOFixture, child.ID, "pass")
				if row.ExitCode != nil {
					t.Fatalf("assigned cgo group exit to a leaf: %+v", row)
				}
			}
			result.check(t, testallplan.GoRosterFamily, sharedNestedLeaf, "incomplete")
			for _, family := range plan.NestedInventory.Families {
				if family.ID == nestedNativeFixture {
					for _, child := range family.Required {
						row := result.check(t, nestedNativeFixture, child.ID, "pass")
						if row.ExitCode == nil || *row.ExitCode != 0 {
							t.Fatalf("missing observed suite command exit: %+v", row)
						}
					}
				}
			}
			for _, row := range result.Children {
				if row.Family == nestedNativeFixture && row.Status != "pass" {
					t.Fatalf("unexpected unverified native result: %+v", row)
				}
			}
			nestedBridgeControls(t, report, consume)
			for _, path := range []string{planPath, contractPath} {
				raw := captureFixtureRead(t, path)
				captureFixtureWrite(t, path, append(append([]byte{}, raw...), '\n'), 0o600)
				cmd := summaryCommand(consumer, "compare-nested", "--report-dir", report,
					"--plan", planPath, "--plan-sha256", pin,
					"--contract", contractPath, "--contract-sha256", plan.ContractSHA256)
				out, err := cmd.Output()
				captureFixtureWrite(t, path, raw, 0o600)
				captureFixtureExit(t, out, err, 2)
				if len(out) != 0 {
					t.Fatalf("reformatted but unpinned input qualified: %s", out)
				}
			}
			legacy := summaryCommand(consumer, "--summary", filepath.Join(report, "summary.json"),
				"--shadow-plan", planPath, "--shadow-contract-sha256", plan.ContractSHA256,
				"--shadow-observation", filepath.Join(report, "shadow-capture", "shadow-observation.json"))
			if raw, err := legacy.CombinedOutput(); err == nil ||
				!strings.Contains(string(raw), "expected plan") {
				t.Fatalf("v3 fell through to the legacy reader: %v\n%s", err, raw)
			}
		})
	}
}

func testPinnedAuditAlternatives(t *testing.T, verify, consumer, audit string) {
	t.Helper()
	const fallback = `if [[ "${1-} ${2-} ${3-}" == \
  "run ./tools/cmd/repo validate-ownership-audit" ]]; then
  test "$#" -eq 7
  test "$4" = --audit
  test "$5" = docs/release/production/ownership_production_audit.md
  test "$6" = --expected-status
  test "$7" = achieved
  printf 'fallback\n' >"$TETRA_FIXTURE_AUDIT_ROUTE"
  exec "$TETRA_FIXTURE_AUDIT" "${@:4}"
fi
`
	for _, tc := range []struct {
		name     string
		captured bool
	}{
		{"plain go run failure", false},
		{"pinned capture failure and replay", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, control := testAllFakeRepo(t, false), t.TempDir()
			prepareNestedFixture(t, root)
			goFixture := strings.Replace(nestedGoFixture, "set -euo pipefail\n",
				"set -euo pipefail\n"+fallback, 1)
			captureFixtureWrite(t, filepath.Join(root, "bin", "go"), []byte(goFixture), 0o755)
			input := captureFixtureRead(t, filepath.Join(repoRoot(t), answer.TestAllAuditPath))
			input = bytes.Replace(input, []byte("Status: achieved."), []byte("Status: not achieved."), 1)
			captureFixtureWrite(t, filepath.Join(root, answer.TestAllAuditPath), input, 0o644)
			approved, candidate, _ := nestedBridgeApproval(t, root)
			contract := nestedBridgePlan(t, verify, root, "--approved", approved, "--print-contract")
			plan := nestedBridgePlan(t, verify, root, "--approved", approved, "--head", candidate,
				"--attempt", "audit-bridge")
			var expected testallplan.Plan
			if err := json.Unmarshal(plan, &expected); err != nil ||
				expected.Schema != testallplan.SchemaV2 ||
				expected.ContractSHA256 != nestedBridgeDigest(contract) || !expected.HasFullStepIDs() {
				t.Fatalf("audit alternatives did not produce the legacy v2 expectation: %v\n%s", err, plan)
			}
			count := 0
			for _, id := range expected.RequiredSteps {
				if id == answer.TestAllAuditStep {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("planned %d ownership audit obligations", count)
			}
			planPath := filepath.Join(control, "expected-plan.json")
			captureFixtureWrite(t, planPath, plan, 0o600)
			route := filepath.Join(control, "audit-route")
			report := filepath.Join(root, "report")
			pin := nestedBridgeDigest(plan)
			env := append(testAllHermeticEnv(t, root, nil),
				"TETRA_TEST_CAPTURE_FIXTURE_HELPER="+consumer,
				"TETRA_TEST_ALL_CAPTURE_PLAN="+planPath,
				"TETRA_TEST_ALL_CAPTURE_PLAN_SHA256="+pin,
				"TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256="+expected.ContractSHA256,
				"TETRA_GO_SHARDS=0",
				"TETRA_TEST_GOROOT="+filepath.Join(root, "fixture-toolchain"),
				"TETRA_CI_NATIVE_CLI="+filepath.Join(root, "bin", "native-fixture"),
				"TETRA_FIXTURE_SCENARIO=healthy",
				"TETRA_FIXTURE_AUDIT="+audit, "TETRA_FIXTURE_AUDIT_ROUTE="+route)
			auditPin := nestedBridgeDigest(captureFixtureRead(t, audit))
			if tc.captured {
				env = append(env, "TETRA_TEST_ALL_CAPTURE_AUDIT="+audit,
					"TETRA_TEST_ALL_CAPTURE_AUDIT_SHA256="+auditPin)
				bad := append(slices.Clone(env),
					"TETRA_TEST_ALL_CAPTURE_AUDIT_SHA256="+strings.Repeat("0", 64))
				cmd := newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", bad,
					"--full", "--json-only", "--report-dir", filepath.Join(root, "wrong-audit-pin"))
				raw, err := cmd.CombinedOutput()
				captureFixtureExit(t, raw, err, 2)
				if !strings.Contains(string(raw), "pinned local audit binary is unavailable or changed") {
					t.Fatalf("mismatched audit pin did not fail closed: %s", raw)
				}
			}
			cmd := newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", env,
				"--full", "--json-only", "--report-dir", report)
			out, err := cmd.CombinedOutput()
			captureFixtureExit(t, out, err, 1)
			claim := filepath.Join(report, "shadow-capture")
			term := captureFixtureTerminals(t, claim, pin, expected.Identity)[answer.TestAllAuditStep]
			if term.Exit != 1 || term.Kind != "audit-terminal" || term.ResultMode != testallplan.ResultGate {
				t.Fatalf("missing original required audit failure: %+v", term)
			}
			if tc.captured {
				if _, err := os.Stat(route); !os.IsNotExist(err) {
					t.Fatalf("fallback ran under pinned capture: %v", err)
				}
				var binding answer.TestAllAuditBinding
				nestedBridgeRead(t, filepath.Join(claim, "audit-repro-binding.json"), &binding)
				if binding.PlanSHA256 != pin || binding.CandidateTree != expected.CandidateTree ||
					binding.AttemptID != expected.AttemptID || binding.ExecutableSHA256 != auditPin ||
					binding.InputSHA256 != nestedBridgeDigest(input) ||
					!slices.Equal(binding.Argv, answer.TestAllAuditArgv()) ||
					!slices.Equal(binding.Env, answer.TestAllAuditEnv()) {
					t.Fatalf("pinned execution is not bound to the actual audit inputs: %+v", binding)
				}
				captureFixtureReplay(t, root, report, claim, verify, audit)
			} else {
				if string(captureFixtureRead(t, route)) != "fallback\n" {
					t.Fatal("fallback selection was not observed by the fixture")
				}
				for _, name := range []string{"audit-invocation.json", "audit-repro-binding.json"} {
					if _, err := os.Stat(filepath.Join(claim, name)); !os.IsNotExist(err) {
						t.Fatalf("fallback received pinned audit evidence %s: %v", name, err)
					}
				}
			}
			summary := filepath.Join(report, "summary.json")
			if err := os.Remove(summary); err != nil {
				t.Fatal(err)
			}
			legacy := summaryCommand(consumer, "--summary", summary, "--report-dir", report,
				"--shadow-plan", planPath, "--shadow-contract-sha256", expected.ContractSHA256,
				"--shadow-observation", filepath.Join(report, "shadow-observation.json"))
			raw, err := legacy.CombinedOutput()
			captureFixtureExit(t, raw, err, 1)
			if !strings.Contains(string(raw),
				`observed required step "ownership production audit" exit 1`) {
				t.Fatalf("legacy comparison lost the bound failure after summary loss: %s", raw)
			}
		})
	}
}

func nestedBridgeApproval(t *testing.T, root string) (string, string, testallplan.GoRoster) {
	t.Helper()
	const assertion = "compiler/driver/memory_runtime_auto_test.go"
	for _, name := range []string{
		"scripts/dev/selfhost.sh", "tetra-compiler/driver/target_matrix.t4",
	} {
		captureFixtureWrite(t, filepath.Join(root, name), []byte("# fixture only\n"), 0o644)
	}
	for _, path := range []string{
		"cli/internal/cmd/tetra_commands.go", "cli/internal/cmd/tetra_lsp_smoke.go",
		"compiler/driver/compiler_evidence_gates.go", "compiler/driver/abisuite/fixture.go",
		"compiler/tests/memory/island_auto_route_test.go",
		"compiler/tests/memory/compiler_standalone_static_cgo_refusal_test.go",
		"compiler/tests/memory/compiler_explicit_island_static_route_cgo_test.go",
		"tools/internal/repocmd/validate-linux-native-targets/main.go",
		"tools/internal/repocmd/validate-test-all-summary/main.go",
	} {
		captureFixtureWrite(t, filepath.Join(root, path), []byte("package fixture\n"), 0o644)
	}
	captureFixtureWrite(t, filepath.Join(root, assertion), []byte(
		"package compiler\nimport \"testing\"\n"+
			"func TestAutoIslandStandaloneRunsNatively(t *testing.T) {}\n",
	), 0o644)
	captureFixtureWrite(t, filepath.Join(root, "examples/cli/smoke/basic/hello.tetra"),
		[]byte("# fixture only\n"), 0o644)
	captureFixtureWrite(t, filepath.Join(root, "go.work"),
		[]byte("go 1.26.5\nuse (\n.\n./compiler\n./cli\n./tools\n)\n"), 0o644)
	for _, dir := range []string{".", "compiler", "cli", "tools"} {
		module := "tetra_language"
		if dir != "." {
			module += "/" + dir
		}
		captureFixtureWrite(t, filepath.Join(root, dir, "go.mod"),
			[]byte("module "+module+"\n\ngo 1.26.5\n"), 0o644)
	}
	src := filepath.Join(root, "compiler/fixture.go")
	captureFixtureWrite(t, src, []byte("package compiler\nconst fixture = 1\n"), 0o644)
	approved := captureFixturePlan(t, root).Identity
	captureFixtureWrite(t, src, []byte("package compiler\nconst fixture = 2\n"), 0o644)
	candidate := captureFixturePlan(t, root).Identity
	cmd := exec.Command("git", "rev-parse", approved.CandidateTree+":"+assertion)
	cmd.Dir = root
	oid, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return approved.CandidateSHA, candidate.CandidateSHA, testallplan.GoRoster{
		Schema: testallplan.GoRosterSchema, Protocol: testallplan.GoRosterProtocol,
		Coverage: testallplan.GoRosterSubset, ApprovedTree: approved.CandidateTree,
		Tree:    candidate.CandidateTree,
		Profile: testallplan.FullProfile, Platform: testallplan.FullPlatform,
		Patterns: []string{"./...", "./compiler/...", "./cli/...", "./tools/..."},
		Environment: map[string]string{
			"GOOS": "linux", "GOARCH": "amd64", "GOTOOLCHAIN": "go1.26.5", "GOAMD64": "v1",
			"CGO_ENABLED": "0", "GOEXPERIMENT": "nodwarf5", "GOFLAGS": "", "GOENV": "off",
			"GOWORK": "auto", "TETRA_GO_SHARDS": "0", "TETRA_MEMORY_SOAK_TIER": "",
			"TETRA_SURFACE2_EXHAUSTIVE_UNICODE": "", "TETRA_BIDI_CASE_START": "",
			"TETRA_BIDI_CASE_END": "",
		},
		Assertions: []testallplan.GoRosterInput{},
		Packages: []testallplan.GoRosterPackage{{
			ImportPath: canonicalGoFixturePackage, Directory: "compiler/driver",
			Files: []testallplan.GoRosterInput{{
				Revision: testallplan.Revision{Path: assertion, OID: strings.TrimSpace(string(oid))},
				Mode:     "100644",
			}},
			Cases: []testallplan.GoRosterCase{{
				Name: "TestAutoIslandStandaloneRunsNatively", Assertion: assertion,
			}},
		}},
	}
}

func nestedBridgePlan(t *testing.T, verify, root string, flags ...string) []byte {
	t.Helper()
	cmd := exec.Command(verify, append([]string{"plan-full"}, flags...)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "TETRA_VERIFY_ROOT="+root)
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("real planner %v: %v\n%s", flags, err, &diagnostic)
	}
	return raw
}

func nestedBridgeDigest(raw []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func nestedBridgeRead(t *testing.T, path string, into any) {
	t.Helper()
	if err := json.Unmarshal(captureFixtureRead(t, path), into); err != nil {
		t.Fatal(err)
	}
}

func (c nestedBridgeComparison) check(t *testing.T, family, id, status string) nestedBridgeRow {
	t.Helper()
	for _, row := range c.Children {
		if row.Family == family && row.ID == id {
			if row.Status != status {
				t.Fatalf("%s/%s got %+v, want %s", family, id, row, status)
			}
			return row
		}
	}
	t.Fatalf("missing comparison row (%s, %s)", family, id)
	return nestedBridgeRow{}
}

func nestedBridgeControls(
	t *testing.T, report string, consume func(*testing.T, string, int) nestedBridgeComparison,
) {
	t.Helper()
	capture := filepath.Join(report, "shadow-capture")
	obs := filepath.Join(capture, "nested-observation.json")
	inv := filepath.Join(capture, "nested-cgo-invocation.json")
	edit := func(t *testing.T, path string, change func(map[string]any)) {
		t.Helper()
		original := captureFixtureRead(t, path)
		t.Cleanup(func() { captureFixtureWrite(t, path, original, 0o600) })
		var doc map[string]any
		if err := json.Unmarshal(original, &doc); err != nil {
			t.Fatal(err)
		}
		change(doc)
		captureFixtureWrite(t, path, nestedFixtureJSON(t, doc), 0o600)
	}
	changeLeaf := func(doc map[string]any, change func(map[string]any)) {
		for _, value := range doc["terminals"].([]any) {
			row := value.(map[string]any)
			if row["family_id"] == nestedCGOFixture && row["id"] == sharedNestedLeaf {
				change(row)
				return
			}
		}
		panic("fixture leaf is missing")
	}
	for _, tc := range []struct {
		name   string
		change func(map[string]any)
	}{
		{"wrong result mode", func(row map[string]any) { row["result_mode"] = "run" }},
		{"wrong target", func(row map[string]any) { row["target"] = "linux-x86" }},
		{"wrong environment", func(row map[string]any) { row["environment"] = map[string]string{} }},
		{"wrong revision", func(row map[string]any) { row["family_revision_sha256"] = "other" }},
		{"invented leaf exit", func(row map[string]any) { row["exit_code"] = 0 }},
		{"foreign terminal", func(row map[string]any) { row["family_id"] = "unknown.family" }},
		{"skip", func(row map[string]any) { row["status"] = "skip" }},
		{"malformed terminal", func(row map[string]any) { row["extra"] = true }},
		{"traversal artifact", func(row map[string]any) {
			row["artifact"].(map[string]any)["path"] = "shadow-capture/nested-artifacts/../foreign"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edit(t, obs, func(doc map[string]any) { changeLeaf(doc, tc.change) })
			result := consume(t, report, 2)
			result.check(t, nestedCGOFixture, sharedNestedLeaf, "incomplete")
			result.check(t, testallplan.GoRosterFamily, sharedNestedLeaf, "incomplete")
		})
	}
	t.Run("duplicate terminal", func(t *testing.T) {
		edit(t, obs, func(doc map[string]any) {
			changeLeaf(doc, func(row map[string]any) {
				doc["terminals"] = append(doc["terminals"].([]any), row)
			})
		})
		row := consume(t, report, 2).check(t, nestedCGOFixture, sharedNestedLeaf, "incomplete")
		if row.Reason != "duplicate terminals" {
			t.Fatalf("duplicate was not diagnosed: %+v", row)
		}
	})
	t.Run("wrong attempt", func(t *testing.T) {
		edit(t, obs, func(doc map[string]any) { doc["attempt_id"] = "other" })
		if result := consume(t, report, 2); result.Bound {
			t.Fatalf("foreign attempt bound: %+v", result)
		}
	})
	t.Run("wrong capture plan pin", func(t *testing.T) {
		edit(t, filepath.Join(capture, "plan.json"), func(doc map[string]any) {
			doc["plan_sha256"] = strings.Repeat("a", 64)
		})
		if result := consume(t, report, 2); result.Bound {
			t.Fatalf("foreign capture plan bound: %+v", result)
		}
	})
	for _, tc := range []struct {
		name   string
		change func(map[string]any)
	}{
		{"cgo argv", func(doc map[string]any) { doc["argv"] = []string{"go", "test"} }},
		{"cgo attempt", func(doc map[string]any) { doc["attempt_id"] = "other" }},
		{"cgo target", func(doc map[string]any) { doc["target"] = "linux-x86" }},
		{"cgo missing exit", func(doc map[string]any) { delete(doc, "exit_code") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edit(t, inv, tc.change)
			result := consume(t, report, 2)
			result.check(t, nestedCGOFixture, sharedNestedLeaf, "incomplete")
			if result.CGOGroupExit != nil {
				t.Fatalf("invented cgo invocation exit: %+v", result)
			}
		})
	}
	t.Run("group success cannot replace named events", func(t *testing.T) {
		edit(t, obs, func(doc map[string]any) {
			changeLeaf(doc, func(row map[string]any) { delete(row, "artifact") })
		})
		consume(t, report, 2).check(t, nestedCGOFixture, sharedNestedLeaf, "incomplete")
	})
	for _, tc := range []struct {
		name   string
		change func([]map[string]string) []map[string]string
	}{
		{"cgo subtest only", func(events []map[string]string) []map[string]string {
			for _, event := range events {
				event["Test"] += "/subtest"
			}
			return events
		}},
		{"cgo conflicting terminals", func(events []map[string]string) []map[string]string {
			return append(events, map[string]string{
				"Action": "fail", "Package": events[1]["Package"], "Test": events[1]["Test"],
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edit(t, obs, func(doc map[string]any) {
				changeLeaf(doc, func(row map[string]any) {
					ref := row["artifact"].(map[string]any)
					path := filepath.Join(report, ref["path"].(string))
					original := captureFixtureRead(t, path)
					t.Cleanup(func() { captureFixtureWrite(t, path, original, 0o600) })
					var events []map[string]string
					nestedBridgeRead(t, path, &events)
					raw := nestedFixtureJSON(t, tc.change(events))
					captureFixtureWrite(t, path, raw, 0o600)
					ref["sha256"] = nestedBridgeDigest(raw)
				})
			})
			consume(t, report, 2).check(t, nestedCGOFixture, sharedNestedLeaf, "incomplete")
		})
	}
	t.Run("foreign native validation attempt", func(t *testing.T) {
		edit(t, filepath.Join(capture, "nested-native-validation.json"), func(doc map[string]any) {
			doc["attempt_id"] = "other"
		})
		result := consume(t, report, 2)
		result.check(t, nestedCGOFixture, sharedNestedLeaf, "pass")
		if !slices.Contains(result.Gaps, "same-attempt native suites-only confirmation unavailable") {
			t.Fatalf("foreign native validation was not rejected: %+v", result)
		}
	})
	validation := filepath.Join(capture, "nested-native-validation.json")
	for _, tc := range []struct {
		name   string
		change func(map[string]any)
	}{
		{"changed native argv", func(doc map[string]any) {
			doc["argv"].([]any)[4] = "--not-the-approved-mode"
		}},
		{"changed native input revision", func(doc map[string]any) {
			doc["family_revision_sha256"] = strings.Repeat("e", 64)
		}},
		{"changed native approval context", func(doc map[string]any) {
			doc["approved_tree"] = strings.Repeat("b", 40)
		}},
		{"missing validator exit", func(doc map[string]any) { delete(doc, "exit_code") }},
		{"missing payload reference", func(doc map[string]any) {
			doc["payloads"] = doc["payloads"].([]any)[1:]
		}},
		{"duplicate payload reference", func(doc map[string]any) {
			payloads := doc["payloads"].([]any)
			payloads[1] = payloads[0]
		}},
		{"snapshot path drift", func(doc map[string]any) {
			doc["payloads"].([]any)[0].(map[string]any)["snapshot_path"] = "/some/mutable/targets.json"
		}},
		{"retained path drift", func(doc map[string]any) {
			doc["payloads"].([]any)[0].(map[string]any)["path"] = "shadow-capture/other/targets.json"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edit(t, validation, tc.change)
			result := consume(t, report, 2)
			result.check(t, nestedNativeFixture, "native/linux-x86/abi", "incomplete")
			if result.NativeGroupExit != nil {
				t.Fatalf("unbound validation supplied a group exit: %+v", result)
			}
		})
	}
	t.Run("missing group confirmation", func(t *testing.T) {
		raw := captureFixtureRead(t, validation)
		if err := os.Remove(validation); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { captureFixtureWrite(t, validation, raw, 0o600) })
		consume(t, report, 2).check(t, nestedNativeFixture, "native/linux-x86/abi", "incomplete")
	})
	t.Run("missing targets bytes", func(t *testing.T) {
		path := filepath.Join(capture, "nested-artifacts", "targets.json")
		raw := captureFixtureRead(t, path)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { captureFixtureWrite(t, path, raw, 0o600) })
		consume(t, report, 2).check(t, nestedNativeFixture, "native/linux-x86/abi", "incomplete")
	})
	t.Run("reformatted targets bytes", func(t *testing.T) {
		path := filepath.Join(capture, "nested-artifacts", "targets.json")
		raw := captureFixtureRead(t, path)
		t.Cleanup(func() { captureFixtureWrite(t, path, raw, 0o600) })
		captureFixtureWrite(t, path, append(bytes.Clone(raw), '\n'), 0o600)
		consume(t, report, 2).check(t, nestedNativeFixture, "native/linux-x86/abi", "incomplete")
	})
	t.Run("targets symlink with exact bytes", func(t *testing.T) {
		path := filepath.Join(capture, "nested-artifacts", "targets.json")
		outside := filepath.Join(t.TempDir(), "targets.json")
		if err := os.Rename(path, outside); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, path); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(outside, path); err != nil {
				t.Fatal(err)
			}
		})
		consume(t, report, 2).check(t, nestedNativeFixture, "native/linux-x86/abi", "incomplete")
	})
	t.Run("changed companion report", func(t *testing.T) {
		path := filepath.Join(capture, "nested-artifacts", "x86-fuzz.json")
		raw := captureFixtureRead(t, path)
		t.Cleanup(func() { captureFixtureWrite(t, path, raw, 0o600) })
		captureFixtureWrite(t, path, []byte("{}"), 0o600)
		row := consume(t, report, 2).check(t, nestedNativeFixture, "native/linux-x86/abi", "incomplete")
		if !strings.Contains(row.Reason, "does not bind all nine") {
			t.Fatalf("an unrelated report was treated as sufficient on its own: %+v", row)
		}
	})
	t.Run("duplicate native terminal blocks its siblings", func(t *testing.T) {
		edit(t, obs, func(doc map[string]any) {
			rows := doc["terminals"].([]any)
			for _, item := range rows {
				if item.(map[string]any)["id"] == "native/linux-x86/abi" {
					doc["terminals"] = append(rows, item)
					return
				}
			}
			t.Fatal("native ABI terminal missing from fixture")
		})
		result := consume(t, report, 2)
		result.check(t, nestedNativeFixture, "native/linux-x86/abi", "incomplete")
		result.check(t, nestedNativeFixture, "native/linux-x64/abi", "incomplete")
	})
	t.Run("report root symlink", func(t *testing.T) {
		alias := filepath.Join(t.TempDir(), "report")
		if err := os.Symlink(report, alias); err != nil {
			t.Fatal(err)
		}
		if result := consume(t, alias, 2); result.Bound {
			t.Fatalf("symlink REPORT root bound: %+v", result)
		}
	})
	t.Run("artifact directory symlink", func(t *testing.T) {
		path := filepath.Join(capture, "nested-artifacts")
		move := filepath.Join(t.TempDir(), "artifacts")
		if err := os.Rename(path, move); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(move, path); err != nil {
				t.Fatal(err)
			}
		})
		if err := os.Symlink(move, path); err != nil {
			t.Fatal(err)
		}
		consume(t, report, 2).check(t, nestedCGOFixture, sharedNestedLeaf, "incomplete")
	})
}

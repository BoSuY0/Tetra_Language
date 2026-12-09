//go:build linux && amd64

package testall

import (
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

func TestTestAllCanonicalGoPlannerCaptureConsumer(t *testing.T) {
	t.Parallel()
	tools := t.TempDir()
	build := func(name, pkg string) string {
		t.Helper()
		path := filepath.Join(tools, name)
		cmd := exec.Command("go", "build", "-p=2", "-buildvcs=false", "-o", path, pkg)
		cmd.Dir = repoRoot(t)
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, raw)
		}
		return path
	}
	verify := build("verify", "./tools/cmd/verify")
	consumer := build("consumer", "./tools/internal/repocmd/validate-test-all-summary")
	for _, tc := range []struct {
		name, shards, terminal string
		invocation, wrapper    int
	}{
		{"unsharded", "0", "pass", 0, 0},
		{"bound failure", "0", "fail", 31, 1},
		{"sharded", "1", "pass", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root, controls := testAllFakeRepo(t, false), t.TempDir()
			prepareNestedFixture(t, root)
			goStub := filepath.Join(root, "bin", "go")
			for _, pair := range [][2]string{{"", "-nested"}, {"-stub", "-nested-stub"}} {
				if err := os.Rename(goStub+pair[0], goStub+pair[1]); err != nil {
					t.Fatal(err)
				}
			}
			captureFixtureWrite(t, goStub, []byte(canonicalGoFixtureShell), 0o755)
			approved, candidate, roster := nestedBridgeApproval(t, root)
			rosterPath := filepath.Join(controls, "approved-go.json")
			rosterBytes := nestedFixtureJSON(t, roster)
			rosterPin := nestedBridgeDigest(rosterBytes)
			captureFixtureWrite(t, rosterPath, rosterBytes, 0o600)
			planPath := filepath.Join(controls, "plan.json")
			contractPath := filepath.Join(controls, "contract.json")
			contract := nestedBridgePlan(t, verify, root, "--approved", approved, "--print-contract")
			planBytes := nestedBridgePlan(t, verify, root, "--approved", approved,
				"--head", candidate, "--attempt", "canonical-go-bridge", "--nested",
				"--go-roster", rosterPath, "--go-roster-sha256", rosterPin)
			captureFixtureWrite(t, planPath, planBytes, 0o600)
			captureFixtureWrite(t, contractPath, contract, 0o600)
			planPin, contractPin := nestedBridgeDigest(planBytes), nestedBridgeDigest(contract)
			var plan testallplan.NestedPlan
			if err := json.Unmarshal(planBytes, &plan); err != nil ||
				plan.ContractSHA256 != contractPin || plan.CandidateTree != roster.Tree {
				t.Fatalf("unexpected planner output: %s (%v)", planBytes, err)
			}
			var cgo, canonical testallplan.ChildFamily
			for _, family := range plan.NestedInventory.Families {
				switch family.ID {
				case nestedCGOFixture:
					cgo = family
				case testallplan.GoRosterFamily:
					canonical = family
				}
			}
			if len(canonical.Required) != 2 || canonical.SnapshotSHA256 != rosterPin ||
				len(cgo.Required) != 4 {
				t.Fatalf("wrong independent roster: canonical=%+v cgo=%+v", canonical, cgo)
			}
			stream := filepath.Join(controls, "canonical.jsonl")
			raw := canonicalGoFixtureStream(t, tc.terminal)
			captureFixtureWrite(t, stream, raw, 0o600)
			cgoStream := filepath.Join(controls, "cgo.jsonl")
			captureFixtureWrite(t, cgoStream, nestedFixtureEvents(t, cgo, "healthy"), 0o600)
			actualArgv := filepath.Join(controls, "argv.txt")
			report := filepath.Join(root, "report")
			env := append(testAllHermeticEnv(t, root, nil),
				"GOWORK=auto", "TETRA_GO_SHARDS="+tc.shards,
				"TETRA_TEST_CAPTURE_FIXTURE_HELPER="+consumer,
				"TETRA_TEST_ALL_CAPTURE_PLAN="+planPath,
				"TETRA_TEST_ALL_CAPTURE_PLAN_SHA256="+planPin,
				"TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256="+contractPin,
				"TETRA_TEST_GOROOT="+filepath.Join(root, "fixture-toolchain"),
				"TETRA_CI_NATIVE_CLI="+filepath.Join(root, "bin", "native-fixture"),
				"TETRA_FIXTURE_CGO_JSON="+cgoStream, "TETRA_FIXTURE_SCENARIO=healthy",
				"TETRA_FIXTURE_CANONICAL_JSON="+stream, "TETRA_FIXTURE_CANONICAL_ARGV="+actualArgv,
				fmt.Sprintf("TETRA_FIXTURE_CANONICAL_EXIT=%d", tc.invocation))
			cmd := newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", env,
				"--full", "--json-only", "--report-dir", report)
			out, err := cmd.CombinedOutput()
			captureFixtureExit(t, out, err, tc.wrapper)
			if tc.invocation != 0 {
				checkNestedFixtureOuterFailure(t, report, tc.invocation)
				for _, file := range []string{"summary.json", "shadow-capture/nested-observation.json"} {
					if err := os.Remove(filepath.Join(report, file)); err != nil {
						t.Fatal(err)
					}
				}
			}
			consume := func() (canonicalGoBridgeResult, int) {
				t.Helper()
				cmd := exec.Command(consumer, "compare-nested", "--report-dir", report,
					"--plan", planPath, "--plan-sha256", planPin,
					"--contract", contractPath, "--contract-sha256", contractPin)
				raw, err := cmd.Output()
				status := 0
				if err != nil {
					exit, ok := err.(*exec.ExitError)
					if !ok {
						t.Fatal(err)
					}
					status = exit.ExitCode()
				}
				var got canonicalGoBridgeResult
				if err := json.Unmarshal(raw, &got); err != nil || got.Identity != plan.Identity ||
					got.PlanSHA != planPin || got.ProtectedStatus != "incomplete" || got.Go == nil ||
					got.Go.Snapshot != rosterPin || got.Go.Revision != canonical.RevisionSHA256 ||
					got.Go.Coverage != testallplan.GoRosterSubset ||
					!slices.Contains(got.Gaps, "canonical.go covers only a known subset") {
					t.Fatalf("unbound comparison: %s (%v)", raw, err)
				}
				return got, status
			}
			got, status := consume()
			if !got.Go.Bound {
				t.Fatalf("expected locally bound sidecar: %+v", got.Go)
			}
			argv := string(captureFixtureRead(t, actualArgv))
			if tc.shards == "1" {
				got.check(t, testallplan.GoRosterFamily, canonicalGoFixtureCase, "incomplete")
				if status != 2 || got.Go.Exit != nil || got.Go.Stdout != "" ||
					!strings.Contains(got.Go.Reason, "sharded") ||
					!strings.HasPrefix(argv, "go-shard --out ") ||
					strings.Contains(argv, "--cache-results") {
					t.Fatalf("sharder qualified: status=%d argv=%q %+v", status, argv, got.Go)
				}
				return
			}
			const command = "go test -json ./... ./compiler/... ./cli/... ./tools/..." +
				" -p=4 -count=1 -timeout=45m\n"
			if argv != command || got.Go.Exit == nil || *got.Go.Exit != tc.invocation ||
				got.Go.Stdout != nestedBridgeDigest(raw) || got.Go.StreamComplete == nil ||
				!*got.Go.StreamComplete {
				t.Fatalf("wrong reported invocation: argv=%q %+v", argv, got.Go)
			}
			for _, child := range canonical.Required {
				row := got.check(t, canonical.ID, child.ID, "reported-"+tc.terminal)
				if row.ExitCode != nil {
					t.Fatalf("invocation exit was assigned to a canonical Go row: %+v", row)
				}
			}
			if tc.invocation != 0 {
				if status != 1 || got.LocalStatus != "fail" || got.Bound {
					t.Fatalf("canonical Go failure did not survive loss: status=%d %+v", status, got)
				}
			} else {
				got.check(t, nestedCGOFixture, canonicalGoFixtureCase, "pass")
				if status != 2 || got.LocalStatus != "incomplete" ||
					!slices.Contains(got.Gaps, "canonical.go retains a digest, not revalidated stdout events") {
					t.Fatalf("matching receipts promoted overall proof: status=%d %+v", status, got)
				}
			}
		})
	}
}

type canonicalGoBridgeResult struct {
	nestedBridgeComparison
	Go *struct {
		Bound          bool   `json:"capture_bound"`
		Exit           *int   `json:"invocation_exit_code"`
		Stdout         string `json:"reported_stdout_sha256"`
		StreamComplete *bool  `json:"reported_stream_complete"`
		Revision       string `json:"family_revision_sha256"`
		Snapshot       string `json:"snapshot_sha256"`
		Coverage       string `json:"coverage"`
		Reason         string `json:"reason"`
	} `json:"canonical_go"`
}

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
	"strings"
	"testing"
)

func TestTestAllOwnerHandoffAfterFinalWriter(t *testing.T) {
	t.Parallel()
	control := t.TempDir()
	build := func(name string) string {
		t.Helper()
		bin := filepath.Join(control, name)
		cmd := exec.Command("go", "build", "-p=1", "-buildvcs=false", "-o", bin, "./tools/cmd/"+name)
		cmd.Dir = repoRoot(t)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", name, err, out)
		}
		return bin
	}
	producer, converter := build("repo"), build("json-to-toon")
	helper := filepath.Join(control, "runner-capture")
	captureFixtureWrite(t, helper, shellScript(
		"#!/usr/bin/env bash", "set -euo pipefail",
		`[[ "$1" == validate-test-all-summary ]] || exit 2; shift`,
		`if [[ "$1 $2" == "capture-test-all seal-originals" ]]; then`,
		"  [[ \"$3\" == \"--closed-report\" && \"$(cat "+
			"\"$TETRA_FIXTURE_WRITER_ORDER\")\" == \"converter returned\" ]]",
		`  test -s "$4/summary.toon"`,
		`  test -s "$4/shadow-capture/failure.json"`,
		`  test -s "$4/shadow-capture/nested-observation.json"`,
		`  printf '%s\n' 'owner called' >>"$TETRA_FIXTURE_WRITER_ORDER"`,
		`fi`,
		`exec "$TETRA_FIXTURE_HANDOFF_PRODUCER" validate-test-all-summary "$@"`,
	), 0o755)
	for _, scenario := range []string{"sealed", "seal-refused", "opt-out"} {
		t.Run(scenario, func(t *testing.T) {
			root, controls := testAllFakeRepo(t, false), t.TempDir()
			captureFixtureTools(t, root)
			goPath := filepath.Join(root, "bin", "go")
			stub := captureFixtureRead(t, goPath)
			marker := []byte(`exec "$0-stub" "$@"`)
			if !bytes.Contains(stub, marker) {
				t.Fatal("no existing formatter dispatch seam in the fixture")
			}
			captureFixtureWrite(t, goPath, bytes.Replace(stub, marker, []byte(
				`if [[ "$1 $2" == "run ./tools/cmd/json-to-toon" ]]; then
  "$TETRA_FIXTURE_HANDOFF_CONVERTER" "${@:3}"
  printf '%s\n' 'converter returned' >"$TETRA_FIXTURE_WRITER_ORDER"
  exit 0
fi
exec "$0-stub" "$@"`), 1), 0o755)
			captureFixtureWrite(t, filepath.Join(root, "scripts/ci/test.sh"), shellScript(
				"#!/usr/bin/env bash", `printf '%s\n' 'bound failing fixture'`, "exit 11",
			), 0o755)
			captureFixtureWrite(t, filepath.Join(root, "scripts/ci/test-tiers.json"),
				captureFixtureRead(t, filepath.Join(repoRoot(t), "scripts/ci/test-tiers.json")), 0o644)
			plan := nestedFixturePlan(t, root)
			plan.NestedInventory.Families = plan.NestedInventory.Families[:2]
			planPath := filepath.Join(controls, "independent-plan.json")
			planBytes := nestedFixtureJSON(t, plan)
			captureFixtureWrite(t, planPath, planBytes, 0o600)
			pin := fmt.Sprintf("%x", sha256.Sum256(planBytes))
			report, owner := filepath.Join(root, "report"), filepath.Join(controls, "owner")
			for _, dir := range []string{report, owner} {
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			order := filepath.Join(controls, "writer-order")
			config := []string{
				"TETRA_TEST_CAPTURE_FIXTURE_HELPER=" + helper,
				"TETRA_FIXTURE_HANDOFF_PRODUCER=" + producer,
				"TETRA_FIXTURE_HANDOFF_CONVERTER=" + converter,
				"TETRA_FIXTURE_WRITER_ORDER=" + order,
				"TETRA_TEST_ALL_CAPTURE_PLAN=" + planPath,
				"TETRA_TEST_ALL_CAPTURE_PLAN_SHA256=" + pin,
				"TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256=" + plan.ContractSHA256,
			}
			if scenario != "opt-out" {
				tree := plan.CandidateTree
				if scenario == "seal-refused" {
					tree = strings.Repeat("f", len(tree))
				}
				config = append(config,
					"TETRA_TEST_ALL_CAPTURE_OWNER_ROOT="+owner,
					"TETRA_TEST_ALL_CAPTURE_OWNER_CANDIDATE_SHA="+plan.CandidateSHA,
					"TETRA_TEST_ALL_CAPTURE_OWNER_CANDIDATE_TREE="+tree,
					"TETRA_TEST_ALL_CAPTURE_OWNER_ATTEMPT_ID="+plan.AttemptID,
					"TETRA_TEST_ALL_CAPTURE_OWNER_TARGET="+plan.Platform)
			}
			env := append(testAllHermeticEnv(t, root, nil), config...)
			cmd := newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", env,
				"--full", "--report-format", "both", "--json-only", "--report-dir", report)
			out, err := cmd.Output()
			captureFixtureExit(t, out, err, 1)
			var summary struct{ Status string }
			if err := json.Unmarshal(out, &summary); err != nil || summary.Status != "fail" {
				t.Fatalf("fixture's original JSON-only failure changed: %s (%v)", out, err)
			}
			checkNestedFixtureOuterFailure(t, report, 11)
			t.Log("wrapper exit 1; original required step exit 11")
			wantOrder := "converter returned\n"
			if scenario != "opt-out" {
				wantOrder += "owner called\n"
			}
			if got := string(captureFixtureRead(t, order)); got != wantOrder {
				t.Fatalf("writer/owner order = %q, want %q", got, wantOrder)
			}
			dir := filepath.Join(owner, plan.AttemptID)
			indexName := filepath.Join(dir, "final-index.json")
			if scenario != "sealed" {
				if _, err := os.Stat(indexName); !os.IsNotExist(err) {
					t.Fatalf("unexpected seal after %s: %v", scenario, err)
				}
				return
			}
			var index struct {
				Primary struct {
					Exit     int `json:"exit_code"`
					Terminal struct {
						File string `json:"stored_as"`
					}
				} `json:"primary_failure"`
			}
			if err := json.Unmarshal(captureFixtureRead(t, indexName), &index); err != nil ||
				index.Primary.Exit != 11 {
				t.Fatalf("sealed primary failure differs: %+v (%v)", index, err)
			}
			if !bytes.Equal(captureFixtureRead(t, filepath.Join(dir, index.Primary.Terminal.File)),
				captureFixtureRead(t, filepath.Join(report, "shadow-capture", "primary-failure.json"))) {
				t.Fatal("the owner seal replaced the actual primary failure bytes")
			}
		})
	}
}

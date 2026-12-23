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

func TestTestAllOwnerGoSealSelection(t *testing.T) {
	t.Parallel()
	control := t.TempDir()
	producer := filepath.Join(control, "observe-test-all")
	build := exec.Command("go", "build", "-p=1", "-buildvcs=false", "-o", producer,
		"./tools/cmd/repo")
	build.Dir = repoRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build original capture and sealer: %v\n%s", err, out)
	}
	helper := filepath.Join(control, "capture")
	captureFixtureWrite(t, helper, shellScript(
		"#!/usr/bin/env bash", "set -euo pipefail",
		`[[ "$1" == validate-test-all-summary ]] || exit 2; shift`,
		`if [[ "$1 $2" == "capture-test-all seal-originals" ]]; then`,
		"  [[ \"$3\" == --closed-report && -s \"$4/summary.toon\" && -s "+
			"\"$4/shadow-capture/canonical-go-observation.json\" ]]",
		`  [[ ! -v TETRA_TEST_ALL_CAPTURE_OWNER_CANONICAL_GO_ORIGINALS ]]`,
		`  printf '%s\n' "${!#}" >"$TETRA_FIXTURE_OWNER_SEAL_ARG"`,
		`fi`,
		`exec "$TETRA_FIXTURE_OWNER_PRODUCER" validate-test-all-summary "$@"`,
	), 0o755)
	for _, scenario := range []string{"v2", "v2-missing", "v2-refused", "v1-with-raw", "off"} {
		t.Run(scenario, func(t *testing.T) {
			root, controls := testAllFakeRepo(t, false), t.TempDir()
			prepareNestedFixture(t, root)
			bin := filepath.Join(root, "bin", "go")
			for _, suffix := range []string{"", "-stub"} {
				if err := os.Rename(bin+suffix, bin+"-nested"+suffix); err != nil {
					t.Fatal(err)
				}
			}
			start := `if [[ "${1-} ${2-} ${3-}" == "test -json ./..." ]]; then`
			check := start + "\n" +
				"  [[ ! -v TETRA_TEST_ALL_CAPTURE_OWNER_ROOT && ! -v " +
				"TETRA_TEST_ALL_CAPTURE_OWNER_CANONICAL_GO_ORIGINALS ]]"
			if scenario != "v1-with-raw" {
				check += "\n" + `  [[ ! -v TETRA_TEST_ALL_CAPTURE_GO_ORIGINALS ]]`
			}
			captureFixtureWrite(t, bin, []byte(strings.Replace(canonicalGoFixtureShell, start, check, 1)),
				0o755)
			plan := nestedFixturePlan(t, root)
			family := goCaptureFixtureFamily(t)
			plan.NestedInventory.Families = append(plan.NestedInventory.Families[:2], family)
			planPath := filepath.Join(controls, "plan.json")
			planBytes := nestedFixtureJSON(t, plan)
			pin := fmt.Sprintf("%x", sha256.Sum256(planBytes))
			captureFixtureWrite(t, planPath, planBytes, 0o600)
			report, owner := filepath.Join(root, "report"), filepath.Join(controls, "owner")
			for _, dir := range []string{report, owner} {
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			raw := canonicalGoFixtureStream(t, "fail")
			if scenario == "v2-missing" {
				raw = nil
			}
			stream := filepath.Join(controls, "go.jsonl")
			captureFixtureWrite(t, stream, raw, 0o600)
			call := filepath.Join(controls, "owner-seal-last-arg")
			config := []string{
				"GOWORK=auto",
				"TETRA_TEST_CAPTURE_FIXTURE_HELPER=" + helper,
				"TETRA_FIXTURE_OWNER_PRODUCER=" + producer,
				"TETRA_FIXTURE_OWNER_SEAL_ARG=" + call,
				"TETRA_TEST_ALL_CAPTURE_PLAN=" + planPath,
				"TETRA_TEST_ALL_CAPTURE_PLAN_SHA256=" + pin,
				"TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256=" + plan.ContractSHA256,
				"TETRA_TEST_GOROOT=" + filepath.Join(root, "fixture-toolchain"),
				"TETRA_FIXTURE_CANONICAL_JSON=" + stream,
				"TETRA_FIXTURE_CANONICAL_ARGV=" + filepath.Join(controls, "argv"),
				"TETRA_FIXTURE_CANONICAL_EXIT=31",
			}
			if scenario != "off" {
				tree := plan.CandidateTree
				if scenario == "v2-refused" {
					tree = strings.Repeat("f", len(tree))
				}
				config = append(config,
					"TETRA_TEST_ALL_CAPTURE_OWNER_ROOT="+owner,
					"TETRA_TEST_ALL_CAPTURE_OWNER_CANDIDATE_SHA="+plan.CandidateSHA,
					"TETRA_TEST_ALL_CAPTURE_OWNER_CANDIDATE_TREE="+tree,
					"TETRA_TEST_ALL_CAPTURE_OWNER_ATTEMPT_ID="+plan.AttemptID,
					"TETRA_TEST_ALL_CAPTURE_OWNER_TARGET="+plan.Platform)
			}
			if scenario == "v1-with-raw" {
				config = append(config, "TETRA_TEST_ALL_CAPTURE_GO_ORIGINALS=1")
			} else {
				config = append(config, "TETRA_TEST_ALL_CAPTURE_OWNER_CANONICAL_GO_ORIGINALS=1")
			}
			cmd := newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh",
				append(testAllHermeticEnv(t, root, nil), config...),
				"--full", "--report-format", "both", "--json-only", "--report-dir", report)
			out, err := cmd.Output()
			captureFixtureExit(t, out, err, 1)
			checkNestedFixtureOuterFailure(t, report, 31)
			t.Log("wrapper exit 1; original required step exit 31")

			indexDir := filepath.Join(owner, plan.AttemptID)
			indexFile := filepath.Join(indexDir, "final-index.json")
			if scenario == "off" {
				for _, name := range []string{call, indexFile, filepath.Join(report,
					"shadow-capture/canonical-go-stdout.jsonl")} {
					if _, err := os.Stat(name); !os.IsNotExist(err) {
						t.Fatalf("off produced an owner call or raw retention: %v", err)
					}
				}
				return
			}
			lastArg := "--canonical-go-originals\n"
			schema := "tetra.test-all.original-index.v2"
			if scenario == "v1-with-raw" {
				lastArg, schema = plan.Platform+"\n", "tetra.test-all.original-index.v1"
			}
			if got := string(captureFixtureRead(t, call)); got != lastArg {
				t.Fatalf("closed-edge seal option = %q, want %q", got, lastArg)
			}
			if scenario == "v2-refused" {
				if _, err := os.Stat(indexFile); !os.IsNotExist(err) {
					t.Fatalf("refused pin produced an index: %v", err)
				}
				return
			}
			checkOwnerGoSealIndex(t, indexDir, report, indexFile, scenario, schema, raw)
		})
	}
}

func checkOwnerGoSealIndex(t *testing.T, indexDir, report, indexFile, scenario, schema string,
	raw []byte) {
	t.Helper()
	type ref struct {
		Name    string `json:"name"`
		SHA     string `json:"sha256"`
		File    string `json:"stored_as"`
		Missing string `json:"missing"`
	}
	var index struct {
		Schema  string `json:"schema"`
		Primary struct {
			Exit     int `json:"exit_code"`
			Terminal ref `json:"terminal"`
		} `json:"primary_failure"`
		CanonicalGo *struct {
			Stream ref `json:"stream"`
		} `json:"canonical_go"`
		Units []struct {
			ID       string `json:"id"`
			Family   string `json:"family_id"`
			Action   string `json:"terminal_action"`
			Exit     *int   `json:"exit_code"`
			Terminal ref    `json:"terminal"`
		} `json:"units"`
	}
	if err := json.Unmarshal(captureFixtureRead(t, indexFile), &index); err != nil ||
		index.Schema != schema || index.Primary.Exit != 31 {
		t.Fatalf("unexpected index or original failure: %s (%v)", index.Schema, err)
	}
	if !bytes.Equal(captureFixtureRead(t, filepath.Join(indexDir, index.Primary.Terminal.File)),
		captureFixtureRead(t, filepath.Join(report, "shadow-capture/primary-failure.json"))) {
		t.Fatal("owner seal changed the sticky primary")
	}
	if scenario == "v1-with-raw" {
		if index.CanonicalGo != nil || !bytes.Equal(raw, captureFixtureRead(t, filepath.Join(report,
			"shadow-capture/canonical-go-stdout.jsonl"))) {
			t.Fatal("existing raw producer opt-in incorrectly selected v2")
		}
	} else if index.CanonicalGo == nil {
		t.Fatal("selected v2 index has no canonical Go section")
	} else if scenario == "v2" {
		if got := index.CanonicalGo.Stream; got.SHA != fmt.Sprintf("%x", sha256.Sum256(raw)) ||
			!bytes.Equal(raw, captureFixtureRead(t, filepath.Join(indexDir, got.File))) {
			t.Fatal("v2 seal did not retain the original Go stream")
		}
	} else if index.CanonicalGo.Stream.File != "" || index.CanonicalGo.Stream.Missing == "" {
		t.Fatal("missing named evidence was inferred from an empty stream")
	}
	found := false
	for _, row := range index.Units {
		if row.Family != "canonical.go" || (row.ID != canonicalGoFixtureCase && row.ID !=
			canonicalGoFixtureCase+"Missing") {
			continue
		}
		if row.Exit != nil {
			t.Fatal("wrapper exit became a child exit")
		}
		if row.ID == canonicalGoFixtureCase {
			found = true
		}
		if scenario != "v2" || row.ID != canonicalGoFixtureCase {
			if row.Action != "" || row.Terminal.File != "" || row.Terminal.Missing == "" {
				t.Fatalf("absent named evidence was inferred: %+v", row)
			}
			continue
		}
		line := bytes.SplitAfter(raw, []byte{'\n'})[2]
		name := fmt.Sprintf("shadow-capture/canonical-go-terminals/%x.jsonl", sha256.Sum256([]byte(
			"canonical.go\x00"+row.ID)))
		if row.Action != "fail" || row.Terminal.Name != name || row.Terminal.SHA != fmt.Sprintf("%x",
			sha256.Sum256(line)) ||
			!bytes.Equal(line, captureFixtureRead(t, filepath.Join(indexDir, row.Terminal.File))) {
			t.Fatalf("v2 named terminal differs from the original JSON line: %+v", row)
		}
	}
	if !found {
		t.Fatal("planned Go case absent from index")
	}
}

//go:build linux && amd64

package testall

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/testallplan"
)

func TestTestAllCaptureFeedsProtectedWrapperConsumer(t *testing.T) {
	t.Parallel()
	control := t.TempDir()
	binary := filepath.Join(control, "consumer.test")
	cmd := exec.Command("go", "test", "-p=2", "-c", "-o", binary,
		"./tools/internal/repocmd/validate-test-all-summary")
	cmd.Dir = repoRoot(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build capture and consumer fixture: %v\n%s", err, out)
	}
	helper := filepath.Join(control, "runner-capture")
	captureFixtureWrite(t, helper, shellScript(
		"#!/usr/bin/env bash", "set -euo pipefail",
		`[[ "$1" == validate-test-all-summary ]] && shift || exit 2`,
		`exec "$TETRA_TEST_PROTECTED_CONSUMER_BINARY" -test.run '^TestProtectedCaptureChild$' -- "$@"`,
	), 0o755)

	root := testAllFakeRepo(t, false)
	captureFixtureTools(t, root)
	captureFixtureWrite(t, filepath.Join(root, "scripts/ci/test.sh"),
		shellScript("#!/usr/bin/env bash", "printf 'bound failing fixture\\n'", "exit 11"), 0o755)
	plan := captureFixturePlan(t, root)
	contract := map[string]any{
		"schema": "tetra.verify.test-all-contract.v1", "approved_commit": plan.CandidateSHA,
		"approved_tree": plan.CandidateTree, "platform": plan.Platform, "profile": plan.Profile,
		"obligations": testallplan.FullObligations(),
	}
	marshal := func(v any) []byte {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	contractPath := filepath.Join(control, "expected-contract.json")
	contractBytes := marshal(contract)
	captureFixtureWrite(t, contractPath, contractBytes, 0o600)
	plan.ContractSHA256 = fmt.Sprintf("%x", sha256.Sum256(contractBytes))
	planPath := filepath.Join(control, "expected-plan.json")
	planBytes := marshal(plan)
	captureFixtureWrite(t, planPath, planBytes, 0o600)
	pin := fmt.Sprintf("%x", sha256.Sum256(planBytes))

	report := filepath.Join(root, "report")
	env := append(testAllHermeticEnv(t, root, nil),
		"TETRA_TEST_CAPTURE_FIXTURE_HELPER="+helper,
		"TETRA_TEST_PROTECTED_CONSUMER_BINARY="+binary,
		"TETRA_TEST_ALL_CAPTURE_PLAN="+planPath,
		"TETRA_TEST_ALL_CAPTURE_PLAN_SHA256="+pin,
		"TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256="+plan.ContractSHA256)
	cmd = newTestAllCommandWithEnv(t, root, "scripts/ci/test-all.sh", env,
		"--full", "--json-only", "--report-dir", report)
	start := time.Now().UnixMilli()
	out, err := cmd.CombinedOutput()
	cutoff := time.Now().UnixMilli() + 1
	captureFixtureExit(t, out, err, 1)

	cmd = exec.Command(binary, "-test.run", "^TestProtectedCaptureChild$", "--",
		"consume-fixture", report, planPath, contractPath, pin,
		strconv.FormatInt(start, 10), strconv.FormatInt(cutoff, 10))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compare same-attempt producer receipt: %v\n%s", err, out)
	}
}

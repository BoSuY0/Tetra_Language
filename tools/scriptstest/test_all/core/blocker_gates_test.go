package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	harness "tetra_language/tools/scriptstest/test_all/internal/testallharness"
)

func TestTestAllRunsUnsafePromotionBlockerSuite(t *testing.T) {
	raw, err := harness.ReadTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`run_step "unsafe promotion blocker suite" check_unsafe_promotion_blockers`,
		`require_go_test_names ./compiler/internal/memoryfacts 'UnsafeUnknown|UnsafeVerified|Promotion'`,
		`TestMemoryFactsRejectsUnsafeUnknownToSafeKnown`,
		`TestValidateMemoryReportRejectsUnsafeUnknownOptimizationClaim`,
		`TestMemoryFuzzOracleReportCoversMPC15CategoriesAndInvariants`,
		`TestValidateMemoryFuzzOracleReportFileRejectsInvalidReport`,
		`go test ./compiler/internal/memoryfacts -run 'UnsafeUnknown|UnsafeVerified|Promotion' -count=1`,
		`go test ./compiler -run 'Unsafe|Raw|MemoryFuzzOracle' -count=1`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("scripts/ci/test-all.sh missing unsafe promotion blocker requirement %q", want)
		}
	}
}

func TestTestAllQuickReportsUnsafePromotionBlockerSuite(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if !harness.HasStep(summary, "unsafe promotion blocker suite") {
		t.Fatalf("summary missing passing unsafe promotion blocker suite step: %#v", summary.Steps)
	}
}

func TestTestAllQuickFailsWhenUnsafePromotionBlockerSuiteMissing(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_SKIP_UNSAFE_PROMOTION_LIST=1"},
		"--quick",
		"--keep-going",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected unsafe promotion blocker suite failure\n%s", out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "fail" || summary.FailedCount != 1 {
		t.Fatalf(
			"summary status/counts = %q/%d, want fail/1: %#v",
			summary.Status,
			summary.FailedCount,
			summary.Steps,
		)
	}
	var sawUnsafePromotionFailure bool
	var unsafePromotionLog string
	for _, step := range summary.Steps {
		if step.Name == "unsafe promotion blocker suite" {
			sawUnsafePromotionFailure = true
			if step.Status != "fail" || step.ExitCode == nil || *step.ExitCode == 0 {
				t.Fatalf("unsafe promotion blocker step = %#v", step)
			}
			if !strings.Contains(step.Log, "unsafe-promotion-blocker-suite.log") {
				t.Fatalf("unsafe promotion blocker log path = %q", step.Log)
			}
			unsafePromotionLog = step.Log
		}
	}
	if !sawUnsafePromotionFailure {
		t.Fatalf("summary missing failing unsafe promotion blocker suite step: %#v", summary.Steps)
	}
	logPath := filepath.Join(reportDir, unsafePromotionLog)
	logRaw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read unsafe promotion blocker log: %v", err)
	}
	if !strings.Contains(string(logRaw), "missing required unsafe promotion blocker test") {
		t.Fatalf("unsafe promotion blocker log missing required-test failure:\n%s", logRaw)
	}
}

func TestTestAllRunsBoundsProofBlockerSuite(t *testing.T) {
	raw, err := harness.ReadTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`run_step "bounds proof blocker suite" check_bounds_proof_blockers`,
		`require_bounds_go_test_names ./compiler/internal/validation 'Bounds|Proof|Unchecked'`,
		`TestCheckBoundsProofsRejectsRemovedCheckWithoutProofID`,
		`TestCheckBoundsProofsWithPLIRRejectsUnknownLiveProof`,
		`TestValidateMemoryReportRejectsBareBoundsCheckEliminatedWithoutProofID`,
		`TestMemoryFuzzOracleReportCoversV12ReleaseEvidence`,
		`go test ./compiler/internal/plir ./compiler/internal/lower ` +
			`./compiler/internal/validation -run 'Bounds|Proof|Unchecked' -count=1`,
		`go test ./compiler -run 'Bounds|MemoryFuzzOracle' -count=1`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("scripts/ci/test-all.sh missing bounds proof blocker requirement %q", want)
		}
	}
}

func TestTestAllQuickReportsBoundsProofBlockerSuite(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if !harness.HasStep(summary, "bounds proof blocker suite") {
		t.Fatalf("summary missing passing bounds proof blocker suite step: %#v", summary.Steps)
	}
}

func TestTestAllQuickFailsWhenBoundsProofBlockerSuiteMissing(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_SKIP_BOUNDS_PROOF_LIST=1"},
		"--quick",
		"--keep-going",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected bounds proof blocker suite failure\n%s", out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "fail" || summary.FailedCount != 1 {
		t.Fatalf(
			"summary status/counts = %q/%d, want fail/1: %#v",
			summary.Status,
			summary.FailedCount,
			summary.Steps,
		)
	}
	var sawBoundsProofFailure bool
	var boundsProofLog string
	for _, step := range summary.Steps {
		if step.Name == "bounds proof blocker suite" {
			sawBoundsProofFailure = true
			if step.Status != "fail" || step.ExitCode == nil || *step.ExitCode == 0 {
				t.Fatalf("bounds proof blocker step = %#v", step)
			}
			if !strings.Contains(step.Log, "bounds-proof-blocker-suite.log") {
				t.Fatalf("bounds proof blocker log path = %q", step.Log)
			}
			boundsProofLog = step.Log
		}
	}
	if !sawBoundsProofFailure {
		t.Fatalf("summary missing failing bounds proof blocker suite step: %#v", summary.Steps)
	}
	logRaw, err := os.ReadFile(filepath.Join(reportDir, boundsProofLog))
	if err != nil {
		t.Fatalf("read bounds proof blocker log: %v", err)
	}
	if !strings.Contains(string(logRaw), "missing required bounds proof blocker test") {
		t.Fatalf("bounds proof blocker log missing required-test failure:\n%s", logRaw)
	}
}

func TestTestAllRunsMemoryFuzzOracleGate(t *testing.T) {
	raw, err := harness.ReadTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`run_step "memory fuzz oracle artifact gate" check_memory_fuzz_oracle_gate`,
		`local fuzz_dir="$report_dir/memory-fuzz-tier1"`,
		`go run ./tools/cmd/memory-fuzz-short --tier 1 --report-dir "$fuzz_dir"`,
		`go run ./tools/cmd/validate-memory-fuzz-oracle ` +
			`--report "$fuzz_dir/memory-fuzz-oracle.json" --artifact-dir "$fuzz_dir"`,
		`require_memory_fuzz_go_test_names ./tools/cmd/memory-fuzz-short ` +
			`'MemoryFuzzShort|Tier|ReportDir'`,
		`TestRunMemoryFuzzShortWritesValidatedArtifacts`,
		`TestRunMemoryFuzzShortRejectsStaleReportDir`,
		`TestValidateMemoryFuzzOracleReportFileAcceptsTier1ArtifactBundle`,
		`TestValidateMemoryFuzzOracleReportFileRejectsMissingArtifactSummary`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("scripts/ci/test-all.sh missing memory fuzz oracle gate requirement %q", want)
		}
	}
}

func TestTestAllQuickReportsMemoryFuzzOracleGate(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if !harness.HasStep(summary, "memory fuzz oracle artifact gate") {
		t.Fatalf(
			"summary missing passing memory fuzz oracle artifact gate step: %#v",
			summary.Steps,
		)
	}
}

func TestTestAllRunsRAMContractFuzzOracleGate(t *testing.T) {
	raw, err := harness.ReadTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`run_step "RAM contract fuzz oracle artifact gate" check_ram_contract_fuzz_oracle_gate`,
		`local fuzz_dir="$report_dir/ram-contract-fuzz"`,
		`go run ./tools/cmd/ram-contract-fuzz-short --report-dir "$fuzz_dir"`,
		`go run ./tools/cmd/validate-ram-contract-fuzz-oracle ` +
			`--report "$fuzz_dir/ram-contract-fuzz-oracle.json" --artifact-dir "$fuzz_dir"`,
		`go run ./tools/cmd/validate-ram-contract-report --report "$fuzz_dir/ram-contract-report.json"`,
		`TestRunRAMContractFuzzShortWritesValidatedArtifacts`,
		`TestValidateRAMContractFuzzOracleAcceptsArtifactBundle`,
		`TestRAMContractEnforcementFailsForHeap`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf(
				"scripts/ci/test-all.sh missing RAM contract fuzz oracle gate requirement %q",
				want,
			)
		}
	}
}

func TestTestAllQuickReportsRAMContractFuzzOracleGate(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if !harness.HasStep(summary, "RAM contract fuzz oracle artifact gate") {
		t.Fatalf(
			"summary missing passing RAM contract fuzz oracle artifact gate step: %#v",
			summary.Steps,
		)
	}
}

func TestTestAllQuickFailsWhenRAMContractFuzzOracleGateTestsMissing(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_SKIP_RAM_CONTRACT_LIST=1"},
		"--quick",
		"--keep-going",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected RAM contract fuzz oracle gate failure\n%s", out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "fail" || summary.FailedCount != 1 {
		t.Fatalf(
			"summary status/counts = %q/%d, want fail/1: %#v",
			summary.Status,
			summary.FailedCount,
			summary.Steps,
		)
	}
	var fuzzLog string
	for _, step := range summary.Steps {
		if step.Name == "RAM contract fuzz oracle artifact gate" {
			if step.Status != "fail" || step.ExitCode == nil || *step.ExitCode == 0 {
				t.Fatalf("RAM contract fuzz oracle gate step = %#v", step)
			}
			fuzzLog = step.Log
		}
	}
	if fuzzLog == "" {
		t.Fatalf(
			"summary missing failing RAM contract fuzz oracle artifact gate step: %#v",
			summary.Steps,
		)
	}
	logRaw, err := os.ReadFile(filepath.Join(reportDir, fuzzLog))
	if err != nil {
		t.Fatalf("read RAM contract fuzz oracle gate log: %v", err)
	}
	if !strings.Contains(string(logRaw), "missing required RAM contract fuzz oracle gate test") {
		t.Fatalf("RAM contract fuzz oracle gate log missing required-test failure:\n%s", logRaw)
	}
}

func TestTestAllQuickFailsWhenMemoryFuzzOracleGateTestsMissing(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_SKIP_MEMORY_FUZZ_ORACLE_LIST=1"},
		"--quick",
		"--keep-going",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected memory fuzz oracle gate failure\n%s", out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "fail" || summary.FailedCount != 1 {
		t.Fatalf(
			"summary status/counts = %q/%d, want fail/1: %#v",
			summary.Status,
			summary.FailedCount,
			summary.Steps,
		)
	}
	var fuzzLog string
	for _, step := range summary.Steps {
		if step.Name == "memory fuzz oracle artifact gate" {
			if step.Status != "fail" || step.ExitCode == nil || *step.ExitCode == 0 {
				t.Fatalf("memory fuzz oracle gate step = %#v", step)
			}
			fuzzLog = step.Log
		}
	}
	if fuzzLog == "" {
		t.Fatalf(
			"summary missing failing memory fuzz oracle artifact gate step: %#v",
			summary.Steps,
		)
	}
	logRaw, err := os.ReadFile(filepath.Join(reportDir, fuzzLog))
	if err != nil {
		t.Fatalf("read memory fuzz oracle gate log: %v", err)
	}
	if !strings.Contains(string(logRaw), "missing required memory fuzz oracle gate test") {
		t.Fatalf("memory fuzz oracle gate log missing required-test failure:\n%s", logRaw)
	}
}

func TestTestAllRunsHostLeakBlockerSuite(t *testing.T) {
	raw, err := harness.ReadTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`run_step "host leak blocker suite" check_host_leak_blockers`,
		`require_host_leak_go_test_names ./cli/internal/actornet 'Broker|Leak|CloseWithoutCancel'`,
		`TestBrokerCloseReopenWithoutGoroutineLeak`,
		`TestBrokerCloseWithoutCancelStopsServeWatcher`,
		`go test ./cli/internal/actornet -run 'Broker|Leak|CloseWithoutCancel' -count=1`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("scripts/ci/test-all.sh missing host leak blocker requirement %q", want)
		}
	}
}

func TestTestAllRunsMemory100ProdStableGate(t *testing.T) {
	raw, err := harness.ReadTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`run_step "Memory100 prod-stable gate" check_memory100_prod_stable_gate`,
		`local memory100_dir="$report_dir/memory-100-prod-stable"`,
		`local memory100_go_cache="$repo_root/.cache/go-build-memory-100-test-all"`,
		`local memory100_go_tmp="$repo_root/.cache/go-tmp-memory-100-test-all"`,
		`GOCACHE="$memory100_go_cache"`,
		`GOTMPDIR="$memory100_go_tmp"`,
		`bash scripts/release/post_v0_4/memory-100-prod-stable-gate.sh --report-dir "$memory100_dir"`,
		`test -s "$memory100_dir/memory-100-prod-stable-manifest.json"`,
		`test -s "$memory100_dir/artifact-hashes.json"`,
		`go run ./tools/cmd/validate-memory-100-prod-stable ` +
			`--report-dir "$memory100_dir" --current-git-head "$(git rev-parse HEAD)"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf(
				"scripts/ci/test-all.sh missing Memory100 prod-stable gate requirement %q",
				want,
			)
		}
	}
	for _, forbidden := range []string{"GOCACHE=/tmp", "GOTMPDIR=/tmp"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("scripts/ci/test-all.sh must not use tmpfs Go cache marker %q", forbidden)
		}
	}
}

func TestTestAllQuickReportsHostLeakBlockerSuite(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(t, root, nil, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := harness.DecodeSummary(t, out)
	if !harness.HasStep(summary, "host leak blocker suite") {
		t.Fatalf("summary missing passing host leak blocker suite step: %#v", summary.Steps)
	}
}

func TestTestAllQuickFailsWhenHostLeakBlockerSuiteMissing(t *testing.T) {
	root := harness.FakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := harness.Run(
		t,
		root,
		[]string{"TETRA_FAKE_SKIP_HOST_LEAK_LIST=1"},
		"--quick",
		"--keep-going",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected host leak blocker suite failure\n%s", out)
	}
	summary := harness.DecodeSummary(t, out)
	if summary.Status != "fail" || summary.FailedCount != 1 {
		t.Fatalf(
			"summary status/counts = %q/%d, want fail/1: %#v",
			summary.Status,
			summary.FailedCount,
			summary.Steps,
		)
	}
	var sawHostLeakFailure bool
	var hostLeakLog string
	for _, step := range summary.Steps {
		if step.Name == "host leak blocker suite" {
			sawHostLeakFailure = true
			if step.Status != "fail" || step.ExitCode == nil || *step.ExitCode == 0 {
				t.Fatalf("host leak blocker step = %#v", step)
			}
			if !strings.Contains(step.Log, "host-leak-blocker-suite.log") {
				t.Fatalf("host leak blocker log path = %q", step.Log)
			}
			hostLeakLog = step.Log
		}
	}
	if !sawHostLeakFailure {
		t.Fatalf("summary missing failing host leak blocker suite step: %#v", summary.Steps)
	}
	logRaw, err := os.ReadFile(filepath.Join(reportDir, hostLeakLog))
	if err != nil {
		t.Fatalf("read host leak blocker log: %v", err)
	}
	if !strings.Contains(string(logRaw), "missing required host leak blocker test") {
		t.Fatalf("host leak blocker log missing required-test failure:\n%s", logRaw)
	}
}

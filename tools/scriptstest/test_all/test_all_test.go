package testall

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTestAllQuickJSONIncludesStepExitCodes(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if summary.Status != "pass" || len(summary.Steps) == 0 {
		t.Fatalf("summary = %#v", summary)
	}
	if summary.StepCount != len(summary.Steps) || summary.FailedCount != 0 {
		t.Fatalf(
			"summary counts = steps:%d failed:%d len:%d",
			summary.StepCount,
			summary.FailedCount,
			len(summary.Steps),
		)
	}
	if summary.ReleaseVersion != "v0.4.0" {
		t.Fatalf("release_version = %q", summary.ReleaseVersion)
	}
	if summary.ReleaseArtifact != "tetra.release.v0_4_0.test-all-summary.v1" {
		t.Fatalf("release_artifact = %q", summary.ReleaseArtifact)
	}
	for _, step := range summary.Steps {
		if step.Status != "pass" || step.ExitCode == nil || *step.ExitCode != 0 {
			t.Fatalf("step missing pass exit code: %#v", step)
		}
		if step.Command == "" {
			t.Fatalf("step missing command: %#v", step)
		}
	}
}

func TestTestAllQuickWritesTOONSummaryMirror(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
		"--report-format",
		"both",
	)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if summary.Status != "pass" || summary.StepCount == 0 {
		t.Fatalf("summary = %#v", summary)
	}
	if _, err := os.Stat(filepath.Join(reportDir, "summary.json")); err != nil {
		t.Fatalf("expected summary.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(reportDir, "summary.toon")); err != nil {
		t.Fatalf("expected summary.toon mirror: %v", err)
	}
}

func TestTestAllRunsUnsafePromotionBlockerSuite(t *testing.T) {
	raw, err := readTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`run_step "unsafe promotion blocker suite" check_unsafe_promotion_blockers`,
		`require_go_test_names ./compiler/internal/memoryfacts_test \` + "\n" +
			`    'UnsafeUnknown|UnsafeVerified|Promotion'`,
		`TestMemoryFactsRejectsUnsafeUnknownToSafeKnown`,
		`TestValidateMemoryReportRejectsUnsafeUnknownOptimizationClaim`,
		`TestMemoryFuzzOracleReportCoversMPC15CategoriesAndInvariants`,
		`TestValidateMemoryFuzzOracleReportFileRejectsInvalidReport`,
		`go test ./compiler/internal/memoryfacts_test \` + "\n" +
			`    -run 'UnsafeUnknown|UnsafeVerified|Promotion' -count=1`,
		`go test ./compiler -run 'Unsafe|Raw|MemoryFuzzOracle' -count=1`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf(
				"scripts/ci/test-all.sh missing unsafe promotion blocker requirement %q",
				want,
			)
		}
	}
}

func TestTestAllQuickReportsUnsafePromotionBlockerSuite(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if !hasTestAllStep(summary, "unsafe promotion blocker suite") {
		t.Fatalf(
			"summary missing passing unsafe promotion blocker suite step: %#v",
			summary.Steps,
		)
	}
}

func TestTestAllQuickIgnoresAmbientFakeFailureControls(t *testing.T) {
	t.Setenv("TETRA_FAKE_SKIP_UNSAFE_PROMOTION_LIST", "1")
	t.Setenv("TETRA_FAKE_SKIP_RAM_CONTRACT_LIST", "1")

	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all quick should ignore ambient fake controls: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if summary.Status != "pass" || summary.FailedCount != 0 {
		t.Fatalf("summary status/counts = %q/%d, want pass/0: %#v",
			summary.Status,
			summary.FailedCount,
			summary.Steps,
		)
	}
}

func TestTestAllRequiredNameMembershipIsPipefailSafe(t *testing.T) {
	root := testAllFakeRepo(t, false)
	installLargeMemoryFactsListWrapper(t, root)

	reportDir := filepath.Join(root, "report-membership")
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all quick membership run failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if summary.Status != "pass" || summary.FailedCount != 0 {
		t.Fatalf(
			"membership summary status/counts = %q/%d, want pass/0: %#v",
			summary.Status,
			summary.FailedCount,
			summary.Steps,
		)
	}
}

func installLargeMemoryFactsListWrapper(t *testing.T, root string) {
	t.Helper()
	goPath := filepath.Join(root, "bin", "go")
	realGoPath := filepath.Join(root, "bin", "go-real")
	if err := os.Rename(goPath, realGoPath); err != nil {
		t.Fatalf("rename fake go for membership wrapper: %v", err)
	}

	var script strings.Builder
	script.WriteString("#!/usr/bin/env bash\n")
	script.WriteString("set -euo pipefail\n")
	script.WriteString(
		"if [[ \"${1:-}\" == \"test\" && \"${2:-}\" == " +
			"\"./compiler/internal/memoryfacts_test\" ]]; then\n",
	)
	script.WriteString("  list_mode=0\n")
	script.WriteString("  for arg in \"$@\"; do\n")
	script.WriteString("    case \"$arg\" in\n")
	script.WriteString("      -list|-list=*) list_mode=1 ;;\n")
	script.WriteString("    esac\n")
	script.WriteString("  done\n")
	script.WriteString("  if [[ \"$list_mode\" == \"1\" ]]; then\n")
	script.WriteString(
		"    printf '%s\\n' TestMemoryFactsRejectsUnsafeUnknownToSafeKnown\n",
	)
	for i := 0; i < 8000; i++ {
		script.WriteString(fmt.Sprintf("    printf 'TetraPipefailFiller%05d\\n'\n", i))
	}
	for _, name := range []string{
		"TestMemoryFactsRejectsDirectSafeBorrowedFromUnsafeUnknown",
		"TestMemoryFactsRejectsDirectSafeOwnedFromUnsafeUnknown",
		"TestMemoryFactsRejectsUnsafeUnknownNoAliasAndBoundsProofClaims",
		"TestMemoryFactsRejectsUnsafeCheckedGenericPromotions",
		"TestMemoryFactsRejectsUnsafeVerifiedRootGenericClaims",
		"TestMemoryFactsRejectsValidatedUnsafeUnknownTrustedStorage",
		"TestValidateMemoryReportRejectsUnsafeUnknownOptimizationClaims",
		"TestValidateMemoryReportRejectsUnsafeCheckedGenericPromotions",
		"TestValidateMemoryReportRejectsUnsafeVerifiedRootGenericClaims",
		"TestValidateMemoryReportRejectsValidatedUnsafeUnknownTrustedStorage",
		"TestMemoryIdealV6ProjectsBoundsProofFacts",
		"TestMemoryIdealV6ProjectsMissingProofRejection",
		"TestValidateMemoryReportRejectsV6BoundsRowsWithoutParent",
		"TestValidateMemoryReportRejectsBareBoundsCheckEliminatedWithoutProofID",
	} {
		script.WriteString("    printf '%s\\n' ")
		script.WriteString(shellSingleQuote(name))
		script.WriteString("\n")
	}
	script.WriteString("    exit 0\n")
	script.WriteString("  fi\n")
	script.WriteString("fi\n")
	script.WriteString("exec ")
	script.WriteString(shellSingleQuote(realGoPath))
	script.WriteString(" \"$@\"\n")

	if err := os.WriteFile(goPath, []byte(script.String()), 0o755); err != nil {
		t.Fatalf("write membership fake go wrapper: %v", err)
	}
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func TestTestAllQuickFailsWhenUnsafePromotionBlockerSuiteMissing(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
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
	summary := decodeTestAllSummary(t, out)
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
		t.Fatalf(
			"summary missing failing unsafe promotion blocker suite step: %#v",
			summary.Steps,
		)
	}
	logPath := filepath.Join(reportDir, unsafePromotionLog)
	logRaw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read unsafe promotion blocker log: %v", err)
	}
	if !strings.Contains(
		string(logRaw),
		"missing required unsafe promotion blocker test",
	) {
		t.Fatalf(
			"unsafe promotion blocker log missing required-test failure:\n%s",
			logRaw,
		)
	}
}

func TestTestAllRunsBoundsProofBlockerSuite(t *testing.T) {
	raw, err := readTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := normalizedStaticText(raw)
	for _, want := range []string{
		`run_step "bounds proof blocker suite" check_bounds_proof_blockers`,
		`require_bounds_go_test_names ./compiler/internal/validation 'Bounds|Proof|Unchecked'`,
		`TestCheckBoundsProofsRejectsRemovedCheckWithoutProofID`,
		`TestCheckBoundsProofsWithPLIRRejectsUnknownLiveProof`,
		`TestValidateMemoryReportRejectsBareBoundsCheckEliminatedWithoutProofID`,
		`TestMemoryFuzzOracleReportCoversV12ReleaseEvidence`,
		("go test ./compiler/internal/plir/plir_test ./compiler/internal/lower ./c" +
			"ompiler/internal/validation -run 'Bounds|Proof|Unchecked' -cou" +
			"nt=1"),
		`go test ./compiler -run 'Bounds|MemoryFuzzOracle' -count=1`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf(
				"scripts/ci/test-all.sh missing bounds proof blocker requirement %q",
				want,
			)
		}
	}
}

func TestTestAllQuickReportsBoundsProofBlockerSuite(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if !hasTestAllStep(summary, "bounds proof blocker suite") {
		t.Fatalf(
			"summary missing passing bounds proof blocker suite step: %#v",
			summary.Steps,
		)
	}
}

func TestTestAllQuickFailsWhenBoundsProofBlockerSuiteMissing(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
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
	summary := decodeTestAllSummary(t, out)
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
		t.Fatalf(
			"summary missing failing bounds proof blocker suite step: %#v",
			summary.Steps,
		)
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
	raw, err := readTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := normalizedStaticText(raw)
	for _, want := range []string{
		`run_step "memory fuzz oracle artifact gate" check_memory_fuzz_oracle_gate`,
		`local fuzz_dir="$report_dir/memory-fuzz-tier1"`,
		`go run ./tools/cmd/memory-fuzz-short --tier 1 --report-dir "$fuzz_dir"`,
		("go run ./tools/cmd/validate-memory-fuzz-oracle --report \"$fuz" +
			"z_dir/memory-fuzz-oracle.json\" --artifact-dir \"$fuzz_dir\""),
		("require_memory_fuzz_go_test_names ./tools/cmd/memory-fuzz-shor" +
			"t 'MemoryFuzzShort|Tier|ReportDir'"),
		`TestRunMemoryFuzzShortWritesValidatedArtifacts`,
		`TestRunMemoryFuzzShortRejectsStaleReportDir`,
		`TestValidateMemoryFuzzOracleReportFileAcceptsTier1ArtifactBundle`,
		`TestValidateMemoryFuzzOracleReportFileRejectsMissingArtifactSummary`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf(
				"scripts/ci/test-all.sh missing memory fuzz oracle gate requirement %q",
				want,
			)
		}
	}
}

func TestTestAllQuickReportsMemoryFuzzOracleGate(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if !hasTestAllStep(summary, "memory fuzz oracle artifact gate") {
		t.Fatalf(
			"summary missing passing memory fuzz oracle artifact gate step: %#v",
			summary.Steps,
		)
	}
}

func TestTestAllRunsRAMContractFuzzOracleGate(t *testing.T) {
	raw, err := readTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := normalizedStaticText(raw)
	for _, want := range []string{
		`run_step "RAM contract fuzz oracle artifact gate" check_ram_contract_fuzz_oracle_gate`,
		`local fuzz_dir="$report_dir/ram-contract-fuzz"`,
		`go run ./tools/cmd/ram-contract-fuzz-short --report-dir "$fuzz_dir"`,
		("go run ./tools/cmd/validate-ram-contract-fuzz-oracle --report " +
			"\"$fuzz_dir/ram-contract-fuzz-oracle.json\" --artifact-dir \"$" +
			"fuzz_dir\""),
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
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if !hasTestAllStep(summary, "RAM contract fuzz oracle artifact gate") {
		t.Fatalf(
			"summary missing passing RAM contract fuzz oracle artifact gate step: %#v",
			summary.Steps,
		)
	}
}

func TestTestAllQuickFailsWhenRAMContractFuzzOracleGateTestsMissing(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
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
	summary := decodeTestAllSummary(t, out)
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
	if !strings.Contains(
		string(logRaw),
		"missing required RAM contract fuzz oracle gate test",
	) {
		t.Fatalf(
			"RAM contract fuzz oracle gate log missing required-test failure:\n%s",
			logRaw,
		)
	}
}

func TestTestAllQuickFailsWhenMemoryFuzzOracleGateTestsMissing(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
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
	summary := decodeTestAllSummary(t, out)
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
	if !strings.Contains(
		string(logRaw),
		"missing required memory fuzz oracle gate test",
	) {
		t.Fatalf(
			"memory fuzz oracle gate log missing required-test failure:\n%s",
			logRaw,
		)
	}
}

func TestTestAllRunsHostLeakBlockerSuite(t *testing.T) {
	raw, err := readTestAllScript(t)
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
			t.Fatalf(
				"scripts/ci/test-all.sh missing host leak blocker requirement %q",
				want,
			)
		}
	}
}

func TestTestAllRunsCurrentMemorySurface2StabilityGate(t *testing.T) {
	raw, err := readTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := normalizedStaticText(raw)
	for _, want := range []string{
		(`if [[ "$mode" == "stabilization" ]]; then run_step "Memory functional ` +
			`and Surface 2 truth gate" check_memory_surface2_stability_gate`),
		(`run_step "Memory functional and Surface 2 truth gate" ` +
			`check_memory_surface2_stability_gate`),
		`local gate_dir="$report_dir/memory-surface2-stability"`,
		("go run ./tools/cmd/validate-memory-closure-v2 " +
			"--phase functional >\"$gate_dir/memory-functional-closure.json\""),
		("go run ./tools/cmd/validate-surface2-truth " +
			"--root \"$repo_root\" --out \"$gate_dir/surface2-truth.json\""),
		("go run ./tools/cmd/validate-artifact-hashes " +
			"--write --root \"$gate_dir\" --out \"$gate_dir/artifact-hashes.json\""),
		`test -s "$gate_dir/memory-functional-closure.json"`,
		`test -s "$gate_dir/surface2-truth.json"`,
		`test -s "$gate_dir/artifact-hashes.json"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf(
				"scripts/ci/test-all.sh missing current Memory/Surface 2 gate requirement %q",
				want,
			)
		}
	}
	if strings.Contains(text, "memory-100-prod-stable-gate.sh") {
		t.Fatal("stabilization must not execute obsolete Surface v1 Memory100 evidence")
	}
	for _, forbidden := range []string{"GOCACHE=/tmp", "GOTMPDIR=/tmp"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf(
				"scripts/ci/test-all.sh must not use tmpfs Go cache marker %q",
				forbidden,
			)
		}
	}
}

func TestTestAllQuickReportsHostLeakBlockerSuite(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if !hasTestAllStep(summary, "host leak blocker suite") {
		t.Fatalf(
			"summary missing passing host leak blocker suite step: %#v",
			summary.Steps,
		)
	}
}

func TestTestAllQuickFailsWhenHostLeakBlockerSuiteMissing(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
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
	summary := decodeTestAllSummary(t, out)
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
		t.Fatalf(
			"summary missing failing host leak blocker suite step: %#v",
			summary.Steps,
		)
	}
	logRaw, err := os.ReadFile(filepath.Join(reportDir, hostLeakLog))
	if err != nil {
		t.Fatalf("read host leak blocker log: %v", err)
	}
	if !strings.Contains(string(logRaw), "missing required host leak blocker test") {
		t.Fatalf("host leak blocker log missing required-test failure:\n%s", logRaw)
	}
}

func TestTestAllStabilizationRunsCurrentMemorySurface2Gate(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		nil,
		"--stabilization",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all stabilization failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if !hasTestAllStep(summary, "Memory functional and Surface 2 truth gate") {
		t.Fatalf("summary missing current Memory/Surface 2 gate: %#v", summary.Steps)
	}
	gateDir := filepath.Join(reportDir, "memory-surface2-stability")
	for _, name := range []string{
		"memory-functional-closure.json",
		"surface2-truth.json",
		"artifact-hashes.json",
	} {
		if info, statErr := os.Stat(filepath.Join(gateDir, name)); statErr != nil || info.Size() == 0 {
			t.Fatalf("stabilization artifact %s missing or empty: %v", name, statErr)
		}
	}
}

func TestTestAllStabilizationProducesAPIReviewWithoutApprovingBaseline(t *testing.T) {
	raw, err := readTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all script: %v", err)
	}
	text := normalizedStaticText(raw)
	for _, want := range []string{
		`run_step "api diff review artifact" bash scripts/release/v1_0/api-diff.sh`,
		`--baseline docs/baselines/api-diff-baseline.v1alpha1.json --enforce none`,
		`The future v1 release gate keeps --enforce no-change.`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("stabilization API review boundary missing %q", want)
		}
	}
	if strings.Contains(text, `run_step "api diff no-change"`) {
		t.Fatal("local stabilization must not claim unapproved API baseline compatibility")
	}
}

func TestTestAllWorkflowLivesInCIEntryPoint(t *testing.T) {
	root := repoRoot(t)
	ciPath := filepath.Join(root, "scripts", "ci", "test-all.sh")
	assertLegacyFileRemoved(t, "scripts/test_all.sh", "scripts/ci/test-all.sh")
	ciRaw, err := os.ReadFile(ciPath)
	if err != nil {
		t.Fatalf("read ci test-all: %v", err)
	}
	ciText := string(ciRaw)
	assertNoLegacyMention(
		t,
		ciText,
		"scripts/test_all.sh",
		"scripts/ci/test-all.sh help",
	)
	helpRoot := testAllFakeRepo(t, false)
	helpOut, err := runTestAll(t, helpRoot, nil, "--help")
	if err != nil {
		t.Fatalf("scripts/ci/test-all.sh --help failed: %v\n%s", err, helpOut)
	}
	helpText := string(helpOut)
	assertNoLegacyMention(
		t,
		helpText,
		"scripts/test_all.sh",
		"scripts/ci/test-all.sh --help",
	)
	for _, want := range []string{
		"Usage: bash scripts/ci/test-all.sh",
		"--quick",
		"--full",
		"--stabilization",
		"--report-format",
		"release_artifact defaults",
	} {
		if !strings.Contains(helpText, want) {
			t.Fatalf("scripts/ci/test-all.sh --help missing %q", want)
		}
	}
	reportParent := t.TempDir()
	reportDir := filepath.Join(reportParent, "test-all-help-report")
	helpOut, err = runTestAll(t, helpRoot, nil, "--report-dir", reportDir, "--help")
	if err != nil {
		t.Fatalf(
			"scripts/ci/test-all.sh --report-dir DIR --help failed: %v\n%s",
			err,
			helpOut,
		)
	}
	assertNoLegacyMention(
		t,
		string(helpOut),
		"scripts/test_all.sh",
		"scripts/ci/test-all.sh --report-dir DIR --help",
	)
	if _, err := os.Stat(reportDir); !os.IsNotExist(err) {
		t.Fatalf(
			"scripts/ci/test-all.sh --help must not create report dir %s: %v",
			reportDir,
			err,
		)
	}
	for _, want := range []string{
		"Usage: bash scripts/ci/test-all.sh",
		"run_step \"bootstrap\"",
		"write_summary()",
		"validate-test-all-summary",
	} {
		if !strings.Contains(ciText, want) {
			t.Fatalf("scripts/ci/test-all.sh missing %q", want)
		}
	}
}

func TestTestAllReleaseArtifactFollowsReleaseVersion(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(t, root, []string{
		"TETRA_TEST_ALL_RELEASE_VERSION=v0.3.0",
		"TETRA_FAKE_TETRA_VERSION=v0.3.0",
	}, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if summary.ReleaseVersion != "v0.3.0" {
		t.Fatalf("release_version = %q", summary.ReleaseVersion)
	}
	if summary.ReleaseArtifact != "tetra.release.v0_3_0.test-all-summary.v1" {
		t.Fatalf("release_artifact = %q", summary.ReleaseArtifact)
	}
}

func TestTestAllReleaseArtifactCanBeOverridden(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(t, root, []string{
		"TETRA_TEST_ALL_RELEASE_VERSION=v0.3.0",
		"TETRA_TEST_ALL_RELEASE_ARTIFACT=tetra.release.custom.test-all-summary.v1",
		"TETRA_FAKE_TETRA_VERSION=v0.3.0",
	}, "--quick", "--json-only", "--report-dir", reportDir)
	if err != nil {
		t.Fatalf("test_all quick failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if summary.ReleaseArtifact != "tetra.release.custom.test-all-summary.v1" {
		t.Fatalf("release_artifact = %q", summary.ReleaseArtifact)
	}
}

func TestTestAllRejectsMalformedReportDirFlag(t *testing.T) {
	root := testAllFakeRepo(t, false)
	out, err := runTestAll(t, root, nil, "--report-dir")
	if err == nil {
		t.Fatalf("expected malformed --report-dir failure\n%s", out)
	}
	if !strings.Contains(string(out), "--report-dir requires a directory") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestTestAllRejectsExistingReportArtifacts(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(reportDir, "summary.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected stale report-dir rejection\n%s", out)
	}
	if !strings.Contains(string(out), "refusing to reuse non-empty report directory") {
		t.Fatalf("unexpected stale report-dir output:\n%s", out)
	}
}

func assertTestAllRejectsNonDirectoryReportPath(
	t *testing.T,
	root, reportPath, label string,
) {
	t.Helper()
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportPath,
	)
	if err == nil {
		t.Fatalf("expected %s report path rejection\n%s", label, out)
	}
	assertExitCode(t, err, 2, string(out))
	output := string(out)
	if !strings.Contains(
		output,
		"refusing to use non-directory report path: "+reportPath,
	) {
		t.Fatalf("unexpected %s report path output:\n%s", label, out)
	}
	if !strings.Contains(output, "choose a fresh --report-dir directory") {
		t.Fatalf("%s report path output missing remediation:\n%s", label, out)
	}
	if strings.Contains(output, "mkdir:") {
		t.Fatalf("%s report path should fail before mkdir:\n%s", label, out)
	}
}

func TestTestAllRejectsExistingReportPathFile(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportPath := filepath.Join(root, "report-file")
	if err := os.WriteFile(reportPath, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	assertTestAllRejectsNonDirectoryReportPath(t, root, reportPath, "regular-file")
}

func TestTestAllRejectsDanglingReportDirSymlink(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportPath := filepath.Join(root, "report-link")
	if err := os.Symlink(filepath.Join(root, "missing-report-target"), reportPath); err != nil {
		t.Fatalf("create dangling report-dir symlink: %v", err)
	}
	assertTestAllRejectsSymlinkReportPath(t, root, reportPath, "dangling symlink")
}

func TestTestAllRejectsReportDirSymlinkToFile(t *testing.T) {
	root := testAllFakeRepo(t, false)
	targetPath := filepath.Join(root, "report-file-target")
	if err := os.WriteFile(targetPath, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(root, "report-link")
	if err := os.Symlink(targetPath, reportPath); err != nil {
		t.Fatalf("create report-dir symlink to file: %v", err)
	}
	assertTestAllRejectsSymlinkReportPath(t, root, reportPath, "file symlink")
}

func assertTestAllRejectsSymlinkReportPath(
	t *testing.T,
	root, reportPath, label string,
) {
	t.Helper()
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportPath,
	)
	if err == nil {
		t.Fatalf("expected %s report path rejection\n%s", label, out)
	}
	assertExitCode(t, err, 2, string(out))
	output := string(out)
	if !strings.Contains(
		output,
		"refusing to use symlink report directory: "+reportPath,
	) {
		t.Fatalf("unexpected %s report path output:\n%s", label, out)
	}
	if !strings.Contains(output, "choose a real fresh --report-dir") {
		t.Fatalf("%s report path output missing remediation:\n%s", label, out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
}

func TestTestAllRejectsSymlinkToExistingReportArtifacts(t *testing.T) {
	root := testAllFakeRepo(t, false)
	targetDir := filepath.Join(root, "stale-target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(targetDir, "summary.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	reportDir := filepath.Join(root, "report-link")
	if err := os.Symlink(targetDir, reportDir); err != nil {
		t.Fatalf("create report-dir symlink: %v", err)
	}
	goLog := filepath.Join(root, "go.log")
	out, err := runTestAll(
		t,
		root,
		[]string{"TETRA_FAKE_GO_LOG=" + goLog},
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected stale symlinked report-dir rejection\n%s", out)
	}
	assertExitCode(t, err, 2, string(out))
	if !strings.Contains(string(out), "refusing to reuse non-empty report directory") {
		t.Fatalf("unexpected stale symlinked report-dir output:\n%s", out)
	}
	if _, err := os.Stat(goLog); err == nil {
		t.Fatalf("fake go ran for stale symlinked report-dir\noutput:\n%s", out)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat fake go marker: %v", err)
	}
}

func TestTestAllAllowsExistingEmptyReportDir(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf("test_all quick with empty report-dir failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if summary.Status != "pass" {
		t.Fatalf("summary status = %q", summary.Status)
	}
}

func TestTestAllAllowsDashPrefixedFreshReportDir(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := "-fresh-report"
	goLog := filepath.Join(root, "go.log")
	out, err := runTestAll(
		t,
		root,
		[]string{"TETRA_FAKE_GO_LOG=" + goLog},
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err != nil {
		t.Fatalf(
			"test_all quick with dash-prefixed fresh report-dir failed: %v\n%s",
			err,
			out,
		)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
	summary := decodeTestAllSummary(t, out)
	if summary.Status != "pass" {
		t.Fatalf("summary status = %q", summary.Status)
	}
	if _, err := os.Stat(filepath.Join(root, reportDir, "summary.json")); err != nil {
		t.Fatalf("expected summary.json in dash-prefixed report-dir: %v", err)
	}
	if _, err := os.Stat(goLog); err != nil {
		t.Fatalf("expected fake go to run for fresh report-dir: %v", err)
	}
}

func TestTestAllRejectsSymlinkToEmptyReportDirBeforeExecution(t *testing.T) {
	root := testAllFakeRepo(t, false)
	targetDir := filepath.Join(root, "empty-target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reportDir := filepath.Join(root, "report-link")
	if err := os.Symlink(targetDir, reportDir); err != nil {
		t.Fatalf("create report-dir symlink: %v", err)
	}
	goLog := filepath.Join(root, "go.log")
	out, err := runTestAll(
		t,
		root,
		[]string{"TETRA_FAKE_GO_LOG=" + goLog},
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected symlink report-dir rejection\n%s", out)
	}
	assertExitCode(t, err, 2, string(out))
	output := string(out)
	if !strings.Contains(
		output,
		"refusing to use symlink report directory: "+reportDir,
	) {
		t.Fatalf("unexpected symlink report-dir output:\n%s", out)
	}
	if !strings.Contains(output, "choose a real fresh --report-dir") {
		t.Fatalf("symlink report-dir output missing remediation:\n%s", out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
	if _, err := os.Stat(goLog); err == nil {
		t.Fatalf("fake go ran for symlink report-dir\noutput:\n%s", out)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat fake go marker: %v", err)
	}
}

func TestTestAllRejectsDashPrefixedExistingReportArtifacts(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := "-stale-report"
	if err := os.MkdirAll(filepath.Join(root, reportDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, reportDir, "summary.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected dash-prefixed stale report-dir rejection\n%s", out)
	}
	assertExitCode(t, err, 2, string(out))
	if !strings.Contains(
		string(out),
		"refusing to reuse non-empty report directory: "+reportDir,
	) {
		t.Fatalf("unexpected dash-prefixed stale report-dir output:\n%s", out)
	}
	if strings.Contains(string(out), "find:") {
		t.Fatalf(
			"dash-prefixed report-dir should not be parsed as a find option:\n%s",
			out,
		)
	}
}

func TestTestAllRejectsDashPrefixedSymlinkToExistingReportArtifacts(t *testing.T) {
	root := testAllFakeRepo(t, false)
	targetDir := filepath.Join(root, "stale-target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(targetDir, "summary.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	reportDir := "-stale-report-link"
	if err := os.Symlink(targetDir, filepath.Join(root, reportDir)); err != nil {
		t.Fatalf("create dash-prefixed report-dir symlink: %v", err)
	}
	out, err := runTestAll(
		t,
		root,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected dash-prefixed stale symlink report-dir rejection\n%s", out)
	}
	assertExitCode(t, err, 2, string(out))
	if !strings.Contains(
		string(out),
		"refusing to reuse non-empty report directory: "+reportDir,
	) {
		t.Fatalf("unexpected dash-prefixed stale symlink report-dir output:\n%s", out)
	}
	if strings.Contains(string(out), "find:") {
		t.Fatalf(
			"dash-prefixed symlink report-dir should not be parsed as a find option:\n%s",
			out,
		)
	}
}

func TestTestAllRunsFromNestedWorkingDirectory(t *testing.T) {
	root := testAllFakeRepo(t, false)
	nested := filepath.Join(root, "sub", "dir")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := runTestAllFromWorkingDir(
		t,
		root,
		nested,
		nil,
		"--quick",
		"--json-only",
		"--report-dir",
		filepath.Join(root, "report"),
	)
	if err != nil {
		t.Fatalf("test_all run from nested dir failed: %v\n%s", err, out)
	}
	summary := decodeTestAllSummary(t, out)
	if summary.Status != "pass" {
		t.Fatalf("summary status = %q", summary.Status)
	}
}

func TestTestAllKeepGoingJSONRecordsFailingExitCode(t *testing.T) {
	root := testAllFakeRepo(t, true)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		[]string{"TETRA_FAIL_FMT=1"},
		"--quick",
		"--keep-going",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected failing test_all run\n%s", out)
	}
	summary := decodeTestAllSummary(t, out)
	if summary.Status != "fail" {
		t.Fatalf("status = %q, want fail", summary.Status)
	}
	if summary.StepCount != len(summary.Steps) || summary.FailedCount != 1 {
		t.Fatalf(
			"summary counts = steps:%d failed:%d len:%d",
			summary.StepCount,
			summary.FailedCount,
			len(summary.Steps),
		)
	}
	var sawFmt bool
	var sawLaterStep bool
	for _, step := range summary.Steps {
		if step.Name == testAllFormatterStepName {
			sawFmt = true
			if step.Status != "fail" || step.ExitCode == nil || *step.ExitCode != 7 {
				t.Fatalf("formatter step = %#v", step)
			}
		}
		if step.Name == "host smoke linux-x64" && step.Status == "pass" &&
			step.ExitCode != nil &&
			*step.ExitCode == 0 {
			sawLaterStep = true
		}
	}
	if !sawFmt || !sawLaterStep {
		t.Fatalf("summary did not record failing and later steps: %#v", summary.Steps)
	}
}

func TestTestAllJSONSmokeValidatorFailureIsNotMasked(t *testing.T) {
	root := testAllFakeRepo(t, false)
	reportDir := filepath.Join(root, "report")
	out, err := runTestAll(
		t,
		root,
		[]string{"TETRA_FAKE_SMOKE_REPORT_FAIL=1"},
		"--quick",
		"--json-only",
		"--report-dir",
		reportDir,
	)
	if err == nil {
		t.Fatalf("expected smoke-list validator failure\n%s", out)
	}
	summary := decodeTestAllSummary(t, out)
	if summary.Status != "fail" || summary.FailedCount != 1 {
		t.Fatalf("summary = %#v", summary)
	}
	step := summary.Steps[len(summary.Steps)-1]
	if step.Name != "smoke list json report" || step.Status != "fail" ||
		step.ExitCode == nil || *step.ExitCode != 1 {
		t.Fatalf("smoke-list step = %#v", step)
	}
}

func TestTestAllFailurePathPreservesSummaryWhenSummaryValidatorFails(t *testing.T) {
	root := testAllFakeRepo(t, true)
	reportDir := filepath.Join(root, "report")
	stdout, stderr, err := runTestAllSplit(t, root, []string{
		"TETRA_FAIL_FMT=1",
		"TETRA_FAIL_SUMMARY_VALIDATOR=1",
	}, "--quick", "--json-only", "--report-dir", reportDir)
	if err == nil {
		t.Fatalf(
			"expected failing test_all run\nstdout:\n%s\nstderr:\n%s",
			stdout,
			stderr,
		)
	}
	if !strings.Contains(
		string(stderr),
		"warning: summary validation failed; preserving original test failure",
	) {
		t.Fatalf("stderr missing best-effort validator warning:\n%s", stderr)
	}
	summary := decodeTestAllSummary(t, stdout)
	if summary.Status != "fail" {
		t.Fatalf("status = %q, want fail", summary.Status)
	}
	if summary.StepCount != len(summary.Steps) || summary.FailedCount != 1 {
		t.Fatalf(
			"summary counts = steps:%d failed:%d len:%d",
			summary.StepCount,
			summary.FailedCount,
			len(summary.Steps),
		)
	}
	if got := len(summary.Steps); got == 0 {
		t.Fatalf("summary has no steps")
	}
	step := summary.Steps[len(summary.Steps)-1]
	if step.Name != testAllFormatterStepName || step.Status != "fail" ||
		step.ExitCode == nil ||
		*step.ExitCode != 7 {
		t.Fatalf("last failing step = %#v", step)
	}
}

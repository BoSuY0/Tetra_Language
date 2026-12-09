package command

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/reportdecode"
	"tetra_language/tools/internal/verify/testallplan"
)

type testAllSummary struct {
	Mode            string        `json:"mode"`
	Status          string        `json:"status"`
	StartedAt       string        `json:"started_at"`
	EndedAt         string        `json:"ended_at"`
	StepCount       int           `json:"step_count"`
	FailedCount     int           `json:"failed_count"`
	ReleaseVersion  string        `json:"release_version,omitempty"`
	ReleaseArtifact string        `json:"release_artifact,omitempty"`
	Steps           []testAllStep `json:"steps"`
}

type testAllStep struct {
	Name            string `json:"name"`
	Status          string `json:"status"`
	DurationSeconds int    `json:"duration_seconds"`
	ExitCode        *int   `json:"exit_code"`
	Command         string `json:"command"`
	Log             string `json:"log"`
}

const canonicalRepoTestCommand = "env -u TETRA_TEST_ALL_RELEASE_VERSION -u " +
	"TETRA_TEST_ALL_RELEASE_ARTIFACT -u TETRA_SECURITY_REVIEW_SIGNOFF bash scripts/ci/test.sh"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "capture-test-all" {
		os.Exit(runTestAllCapture(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "compare-nested" {
		os.Exit(runNestedComparison(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "compare-protected" {
		os.Exit(runProtectedOwnerComparison(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "observe-protected-host-smoke" {
		os.Exit(runProtectedHostSmokeObservation(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "read-branch-arm-memory" {
		os.Exit(runBranchArmMemoryOriginal(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "read-local-go-cgo-v5" {
		os.Exit(runLocalGoCGOV5(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "read-local-native-v4" {
		os.Exit(runLocalNativeV4(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "read-local-direct-named-go" {
		os.Exit(runLocalDirectNamedGo(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "read-local-go-test-edge" {
		os.Exit(runLocalGoTestEdge(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "read-local-flow-only" {
		os.Exit(runLocalFlowOnly(os.Args[2:], os.Stdout, os.Stderr))
	}
	var summaryPath string
	var reportDir string
	var format string
	var shadowPlan, shadowObservation, expectedContract string
	var failureJSON bool
	flag.StringVar(
		&summaryPath,
		"summary",
		"",
		"path to scripts/ci/test-all.sh summary report",
	)
	flag.StringVar(&reportDir, "report-dir", "", "report directory containing logs")
	flag.StringVar(&format, "format", "auto", "summary format: auto, json, or toon")
	flag.StringVar(&shadowPlan, "shadow-plan", "", "expected finalized plan (shadow only)")
	flag.StringVar(&shadowObservation, "shadow-observation", "", "retained observation (shadow only)")
	flag.StringVar(&expectedContract, "shadow-contract-sha256", "",
		"independently retained contract digest (required by v2 plans)")
	flag.BoolVar(&failureJSON, "shadow-failure-json", false, "emit a bound failure diagnostic")
	flag.Parse()
	shadow, contractFlag := false, false
	flag.Visit(func(f *flag.Flag) {
		contractFlag = contractFlag || f.Name == "shadow-contract-sha256"
		shadow = shadow || f.Name == "shadow-plan" || f.Name == "shadow-observation" ||
			f.Name == "shadow-contract-sha256"
	})
	if contractFlag && !shadowContractSHA.MatchString(expectedContract) {
		fmt.Fprintln(os.Stderr, "error: --shadow-contract-sha256 requires a lowercase SHA-256 digest")
		os.Exit(2)
	}

	if summaryPath == "" {
		fmt.Fprintln(os.Stderr, "error: --summary is required")
		os.Exit(2)
	}
	if reportDir == "" {
		reportDir = filepath.Dir(summaryPath)
	}
	if shadow || failureJSON {
		os.Exit(runShadowCheck(
			shadowPlan, shadowObservation, expectedContract, summaryPath, reportDir, format,
			failureJSON,
			os.Stdout, os.Stderr,
		))
	}
	raw, err := os.ReadFile(summaryPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := validateTestAllSummaryFormat(raw, reportDir, format); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func validateTestAllSummary(raw []byte, reportDir string) error {
	return validateTestAllSummaryFormat(raw, reportDir, "auto")
}

func validateTestAllSummaryFormat(raw []byte, reportDir string, format string) error {
	var summary testAllSummary
	if err := reportdecode.DecodeStrictFormat(raw, format, &summary); err != nil {
		return err
	}
	return validateSummary(summary, func(step testAllStep) error {
		return validateStepLog(step, reportDir)
	}, func() error {
		return validateSmokeEvidence(localSmokeEvidence(reportDir), func(name string, out any) error {
			path := filepath.Join(reportDir, name)
			return strictjson.DecodeExtensibleFile(path, out, strictjson.DefaultLimits())
		})
	})
}

func validateSummary(
	summary testAllSummary, checkLog func(testAllStep) error, checkSmoke func() error,
) error {
	switch summary.Mode {
	case "quick", "full", "stabilization":
	default:
		return fmt.Errorf("invalid mode %q", summary.Mode)
	}
	switch summary.Status {
	case "pass", "fail":
	default:
		return fmt.Errorf("invalid status %q", summary.Status)
	}
	if summary.StartedAt == "" {
		return fmt.Errorf("started_at is required")
	}
	if summary.EndedAt == "" {
		return fmt.Errorf("ended_at is required")
	}
	startedAt, err := time.Parse(time.RFC3339, summary.StartedAt)
	if err != nil {
		return fmt.Errorf("started_at must be RFC3339: %w", err)
	}
	endedAt, err := time.Parse(time.RFC3339, summary.EndedAt)
	if err != nil {
		return fmt.Errorf("ended_at must be RFC3339: %w", err)
	}
	if endedAt.Before(startedAt) {
		return fmt.Errorf("ended_at must not be before started_at")
	}
	if summary.StepCount != len(summary.Steps) {
		return fmt.Errorf(
			"step_count mismatch: got %d, computed %d",
			summary.StepCount,
			len(summary.Steps),
		)
	}
	if len(summary.Steps) == 0 {
		return fmt.Errorf("summary must contain at least one step")
	}
	failed := 0
	repoTestCommand := ""
	seenNames := make(map[string]bool, len(summary.Steps))
	seenLogs := make(map[string]bool, len(summary.Steps))
	for i, step := range summary.Steps {
		if err := validateStep(step, i+1); err != nil {
			return err
		}
		if err := checkLog(step); err != nil {
			return err
		}
		if seenNames[step.Name] {
			return fmt.Errorf("duplicate step name %q", step.Name)
		}
		seenNames[step.Name] = true
		if step.Name == "repo test script" {
			repoTestCommand = step.Command
		}
		if seenLogs[step.Log] {
			return fmt.Errorf("duplicate step log %q", step.Log)
		}
		seenLogs[step.Log] = true
		if step.Status == "fail" {
			failed++
		}
	}
	if summary.FailedCount != failed {
		return fmt.Errorf(
			"failed_count mismatch: got %d, computed %d",
			summary.FailedCount,
			failed,
		)
	}
	if summary.Status == "pass" && failed != 0 {
		return fmt.Errorf("pass summary contains failing steps")
	}
	if summary.Status == "fail" && failed == 0 {
		return fmt.Errorf("fail summary contains no failing steps")
	}
	if summary.Status == "pass" {
		if err := validateRequiredPassingSteps(summary.Mode, seenNames, false); err != nil {
			return err
		}
		if summary.Mode != "quick" {
			if repoTestCommand != canonicalRepoTestCommand {
				return fmt.Errorf("repo test script does not record the canonical test.sh invocation")
			}
			if err := checkSmoke(); err != nil {
				return err
			}
		}
	}
	if summary.ReleaseVersion != "" &&
		(!strings.HasPrefix(
			summary.ReleaseVersion,
			"v",
		) || strings.ContainsAny(
			summary.ReleaseVersion,
			" \t\n\r",
		)) {
		return fmt.Errorf("invalid release_version %q", summary.ReleaseVersion)
	}
	expectedArtifact := expectedTestAllSummaryArtifact(summary.ReleaseVersion)
	if summary.ReleaseArtifact != "" && summary.ReleaseArtifact != expectedArtifact {
		return fmt.Errorf(
			"release_artifact = %q, want %q",
			summary.ReleaseArtifact,
			expectedArtifact,
		)
	}
	return nil
}

var quickPassingSteps = append(
	append([]string{"go test all packages"}, testallplan.CommonSteps()...),
	"host smoke linux-x64",
)

var fullPassingSteps = testallplan.FullStepIDs()

var stabilizationPassingSteps = testallplan.StabilizationStepIDs()

func validateRequiredPassingSteps(mode string, seen map[string]bool, exactQuick bool) error {
	required := fullPassingSteps
	if mode == "quick" {
		required = quickPassingSteps
		if !exactQuick {
			required = []string{"json diagnostic shape", "host smoke linux-x64"}
			if !seen["compile all Go test packages"] && !seen["go test all packages"] {
				return fmt.Errorf(
					"missing required step %q for %s pass summary",
					"compile all Go test packages",
					mode,
				)
			}
		}
	}
	if mode == "stabilization" {
		required = append(append([]string{}, required...), stabilizationPassingSteps...)
	}
	known := make(map[string]bool, len(required))
	for _, step := range required {
		if !seen[step] {
			return fmt.Errorf(
				"missing required step %q for %s pass summary",
				step,
				mode,
			)
		}
		known[step] = true
	}
	if mode != "quick" || exactQuick {
		for step := range seen {
			if !known[step] {
				return fmt.Errorf("unknown step %q for %s pass summary", step, mode)
			}
		}
	}
	return nil
}

type smokeEvidence struct {
	target  string
	file    string
	runtime bool
}

var fullSmokeEvidence = func() []smokeEvidence {
	var evidence []smokeEvidence
	for _, step := range testallplan.FullObligations() {
		if step.Artifact != "" {
			evidence = append(evidence, smokeEvidence{
				step.Target, step.Artifact, step.ResultMode == testallplan.ResultRun,
			})
		}
	}
	return evidence
}()

// The local wrapper can reuse its run report for the Linux x64 build gate.
// Protected captures still use the separate build-mode report in the plan.
func localSmokeEvidence(reportDir string) []smokeEvidence {
	const linuxReport = "linux-smoke.json"
	var host, linux json.RawMessage
	limits := strictjson.DefaultLimits()
	if err := strictjson.DecodeExtensibleFile(
		filepath.Join(reportDir, "host-smoke.json"), &host, limits,
	); err != nil {
		return fullSmokeEvidence
	}
	if err := strictjson.DecodeExtensibleFile(
		filepath.Join(reportDir, linuxReport), &linux, limits,
	); err != nil || !bytes.Equal(host, linux) {
		return fullSmokeEvidence
	}
	expected := slices.Clone(fullSmokeEvidence)
	for i := range expected {
		if expected[i].file == linuxReport {
			expected[i].runtime = true
		}
	}
	return expected
}

func validateSmokeEvidence(expected []smokeEvidence, decode func(string, any) error) error {
	for _, want := range expected {
		var report struct {
			Target string `json:"target"`
			Host   string `json:"host"`
			Cases  []struct {
				Name        string `json:"name"`
				Unsupported bool   `json:"unsupported"`
				Ran         *bool  `json:"ran"`
				Pass        bool   `json:"pass"`
				ActualExit  *int   `json:"actual_exit"`
			} `json:"cases"`
		}
		if err := decode(want.file, &report); err != nil {
			return fmt.Errorf("smoke evidence %s: %w", want.file, err)
		}
		if report.Target != want.target || (want.runtime && report.Host != want.target) {
			return fmt.Errorf("smoke evidence %s has wrong target or runtime host", want.file)
		}
		seen := map[string]bool{}
		supported := 0
		for _, c := range report.Cases {
			if c.Name == "" || seen[c.Name] || !c.Pass || c.Ran == nil {
				return fmt.Errorf("smoke evidence %s has missing, duplicate, or failing case data", want.file)
			}
			seen[c.Name] = true
			if !c.Unsupported {
				supported++
			}
			ran := want.runtime && !c.Unsupported
			if *c.Ran != ran || (c.ActualExit != nil) != ran {
				return fmt.Errorf("smoke evidence %s has wrong execution mode for case %q", want.file, c.Name)
			}
		}
		if supported == 0 {
			return fmt.Errorf("smoke evidence %s has no supported cases", want.file)
		}
	}
	return nil
}

func expectedTestAllSummaryArtifact(version string) string {
	if version == "" {
		version = "v0.2.0"
	}
	slug := strings.TrimPrefix(version, "v")
	slug = strings.ReplaceAll(slug, ".", "_")
	return "tetra.release.v" + slug + ".test-all-summary.v1"
}

func validateStep(step testAllStep, expectedIndex int) error {
	if step.Name == "" {
		return fmt.Errorf("step missing name")
	}
	if step.ExitCode == nil {
		return fmt.Errorf("step %s missing exit code", step.Name)
	}
	switch step.Status {
	case "pass":
		if *step.ExitCode != 0 {
			return fmt.Errorf(
				"pass step %s has non-zero exit code %d",
				step.Name,
				*step.ExitCode,
			)
		}
	case "fail":
		if *step.ExitCode == 0 {
			return fmt.Errorf("fail step %s has zero exit code", step.Name)
		}
	default:
		return fmt.Errorf("step %s has invalid status %q", step.Name, step.Status)
	}
	if step.DurationSeconds < 0 {
		return fmt.Errorf("step %s has negative duration", step.Name)
	}
	if step.Command == "" {
		return fmt.Errorf("step %s missing command", step.Name)
	}
	if step.Log == "" {
		return fmt.Errorf("step %s missing log", step.Name)
	}
	if filepath.IsAbs(step.Log) || strings.Contains(step.Log, "..") ||
		!strings.HasPrefix(filepath.ToSlash(step.Log), "logs/") {
		return fmt.Errorf("step %s has unsafe log path %s", step.Name, step.Log)
	}
	if err := validateLogOrdinal(step.Log, expectedIndex); err != nil {
		return fmt.Errorf("step %s %w", step.Name, err)
	}
	return nil
}

func validateStepLog(step testAllStep, reportDir string) error {
	logPath := filepath.Join(reportDir, step.Log)
	if info, err := os.Stat(logPath); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("step %s missing log file %s", step.Name, step.Log)
		}
		return err
	} else if info.IsDir() {
		return fmt.Errorf("step %s log path is a directory", step.Name)
	}
	return nil
}

func validateLogOrdinal(logPath string, expectedIndex int) error {
	base := filepath.Base(logPath)
	if len(base) < 3 {
		return fmt.Errorf("has malformed log filename %s", logPath)
	}
	prefix := base[:2]
	index, err := strconv.Atoi(prefix)
	if err != nil {
		return fmt.Errorf("has malformed step ordinal in log %s", logPath)
	}
	if index != expectedIndex {
		return fmt.Errorf(
			"log ordinal %02d does not match step order %02d",
			index,
			expectedIndex,
		)
	}
	if len(base) == 2 || base[2] != '-' {
		return fmt.Errorf("has malformed log filename %s", logPath)
	}
	return nil
}

// Main runs this tool with the selected command arguments.
func Main() { main() }

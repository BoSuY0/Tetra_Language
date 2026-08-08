package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func buildReleaseStateReport(input releaseStateInputs) releaseStateReport {
	classified := classifyGitStatus(input.GitStatus)
	expectedVersion := strings.TrimSpace(input.ExpectedVersion)
	if expectedVersion == "" {
		expectedVersion = defaultExpectedVersion
	}
	generated := inspectRequiredArtifacts(
		input.StatFile,
		requiredReleaseArtifactPaths(expectedVersion, input.ReportDir),
	)
	freshness := append([]freshnessCheck{}, input.Freshness...)
	if expectedVersion == "v1.0.0" {
		freshness = append(
			freshness,
			checkV1EvidenceMetadata(
				input.ReadFile,
				expectedVersion,
				input.GitHead,
				input.ReportDir,
			),
		)
	}
	runtimeExecution := inspectRuntimeExecutionEvidence(
		input.ReadFile,
		expectedVersion,
		input.ReportDir,
		input.GitHead,
	)
	securityReview := inspectSecurityReviewEvidence(
		input.ReadFile,
		expectedVersion,
		input.ReportDir,
		input.GitHead,
	)
	gate := inspectLastGateEvidence(input.ReadFile, expectedVersion, input.ReportDir)
	issues := collectReleaseStateIssues(
		input,
		expectedVersion,
		generated,
		runtimeExecution,
		securityReview,
		gate,
		freshness,
	)
	return releaseStateReport{
		Schema:             releaseStateSchema,
		Status:             statusFromIssues(issues),
		Branch:             input.Branch,
		Version:            input.Version,
		ExpectedVersion:    expectedVersion,
		ReportDir:          input.ReportDir,
		Git:                classified,
		GeneratedArtifacts: generated,
		RuntimeExecution:   runtimeExecution,
		SecurityReview:     securityReview,
		Freshness:          freshness,
		LastGateEvidence:   gate,
		Issues:             issues,
	}
}

func collectReleaseStateIssues(
	input releaseStateInputs,
	expectedVersion string,
	generated generatedArtifactsReport,
	runtimeExecution runtimeExecutionEvidenceReport,
	securityReview securityReviewEvidenceReport,
	gate gateEvidenceReport,
	freshness []freshnessCheck,
) []string {
	issues := releaseVersionIssues(input, expectedVersion)
	issues = append(issues, generatedArtifactIssues(generated)...)
	issues = append(issues, runtimeExecutionIssues(runtimeExecution)...)
	issues = append(issues, securityReviewIssues(securityReview)...)
	issues = append(issues, gateEvidenceIssues(input, expectedVersion, gate)...)
	issues = append(issues, freshnessIssues(freshness)...)
	return issues
}

func releaseVersionIssues(input releaseStateInputs, expectedVersion string) []string {
	var issues []string
	if input.Version == "" {
		issues = append(issues, "version is missing")
	} else if input.Version != expectedVersion {
		issues = append(issues, fmt.Sprintf("version %q is not %q", input.Version, expectedVersion))
	}
	if isPromotedReleaseVersion(expectedVersion) && strings.TrimSpace(input.ReportDir) == "" {
		issues = append(
			issues,
			fmt.Sprintf("report-dir is required for %s release validation", expectedVersion),
		)
	}
	return issues
}

func generatedArtifactIssues(generated generatedArtifactsReport) []string {
	var issues []string
	for _, missing := range generated.Missing {
		issues = append(issues, "missing required release artifact: "+missing)
	}
	return issues
}

func runtimeExecutionIssues(runtimeExecution runtimeExecutionEvidenceReport) []string {
	var issues []string
	for _, missing := range runtimeExecution.Missing {
		issues = append(issues, "missing required runtime execution evidence: "+missing)
	}
	for _, check := range runtimeExecution.Required {
		for _, issue := range check.Issues {
			issues = append(issues, "runtime execution evidence: "+issue)
		}
	}
	return issues
}

func securityReviewIssues(securityReview securityReviewEvidenceReport) []string {
	var issues []string
	for _, missing := range securityReview.Missing {
		issues = append(issues, "missing required security review evidence: "+missing)
	}
	for _, issue := range securityReview.Issues {
		issues = append(issues, "security review evidence: "+issue)
	}
	return issues
}

func gateEvidenceIssues(
	input releaseStateInputs,
	expectedVersion string,
	gate gateEvidenceReport,
) []string {
	var issues []string
	if gate.Error != "" {
		issues = append(issues, "last gate evidence: "+gate.Error)
	} else if gate.Status != "pass" {
		issues = append(issues, fmt.Sprintf("last gate evidence status is %q", gate.Status))
	} else if gate.FailedCount != 0 {
		issues = append(issues, fmt.Sprintf("last gate evidence has %d failed step(s)", gate.FailedCount))
	} else if minimumSteps := minimumReleaseGateSteps(expectedVersion); gate.StepCount < minimumSteps {
		issues = append(
			issues,
			fmt.Sprintf("last gate evidence has %d step(s), want at least %d", gate.StepCount, minimumSteps),
		)
	}
	if isPromotedReleaseVersion(expectedVersion) {
		expectedArtifact := expectedReleaseArtifact(expectedVersion)
		expectedGateCommand := expectedReleaseGateCommand(expectedVersion)
		if gate.ReleaseVersion != expectedVersion {
			issues = append(
				issues,
				fmt.Sprintf(
					"last gate evidence release_version is %q, want %q",
					gate.ReleaseVersion,
					expectedVersion,
				),
			)
		}
		if gate.ReleaseArtifact != expectedArtifact {
			issues = append(
				issues,
				fmt.Sprintf(
					"last gate evidence release_artifact is %q, want %q",
					gate.ReleaseArtifact,
					expectedArtifact,
				),
			)
		}
		if gate.ReleaseGateCommand != expectedGateCommand {
			issues = append(
				issues,
				fmt.Sprintf(
					"last gate evidence release_gate_command is %q, want %q",
					gate.ReleaseGateCommand,
					expectedGateCommand,
				),
			)
		}
		if err := validateGateEvidenceTimestamps(gate); err != nil {
			issues = append(issues, "last gate evidence "+err.Error())
		}
		if strings.TrimSpace(gate.ReportDir) == "" {
			issues = append(issues, "last gate evidence report_dir is missing")
		} else if strings.TrimSpace(
			input.ReportDir,
		) != "" && filepath.Clean(
			gate.ReportDir,
		) != filepath.Clean(
			input.ReportDir,
		) {
			issues = append(
				issues,
				fmt.Sprintf("last gate evidence report_dir is %q, want %q", gate.ReportDir, input.ReportDir),
			)
		}
	}
	return issues
}

func freshnessIssues(freshness []freshnessCheck) []string {
	var issues []string
	for _, fresh := range freshness {
		if fresh.Status != "pass" {
			issues = append(issues, fmt.Sprintf("%s: %s", fresh.Name, fresh.Detail))
		}
	}
	return issues
}

func statusFromIssues(issues []string) string {
	if len(issues) > 0 {
		return "fail"
	}
	return "pass"
}

func parseGitStatus(raw string) []gitStatusEntry {
	var entries []gitStatusEntry
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line) < 4 {
			continue
		}
		entry := gitStatusEntry{
			Index: line[0:1],
			Work:  line[1:2],
			Path:  strings.TrimSpace(line[3:]),
		}
		if strings.Contains(entry.Path, " -> ") {
			parts := strings.SplitN(entry.Path, " -> ", 2)
			entry.Rename = parts[0]
			entry.Path = parts[1]
		}
		entries = append(entries, entry)
	}
	return entries
}

func classifyGitStatus(entries []gitStatusEntry) gitStatusClassification {
	out := gitStatusClassification{Entries: entries}
	for _, entry := range entries {
		if entry.Index == "?" && entry.Work == "?" {
			if isReleaseArtifactPath(entry.Path) {
				out.UntrackedReleaseArtifacts = append(out.UntrackedReleaseArtifacts, entry.Path)
			} else {
				out.UntrackedNonReleaseEntries = append(out.UntrackedNonReleaseEntries, entry.Path)
			}
			continue
		}
		out.DirtyTracked = append(out.DirtyTracked, entry.Path)
	}
	sort.Strings(out.DirtyTracked)
	sort.Strings(out.UntrackedReleaseArtifacts)
	sort.Strings(out.UntrackedNonReleaseEntries)
	return out
}

func isReleaseArtifactPath(path string) bool {
	slash := filepath.ToSlash(path)
	return strings.HasPrefix(slash, "docs/generated/v1_0/") ||
		strings.HasPrefix(slash, "docs/baselines/") ||
		strings.HasPrefix(slash, "docs/release/")
}

func inspectRequiredArtifacts(
	statFile func(string) (fileInfo, error),
	paths []string,
) generatedArtifactsReport {
	report := generatedArtifactsReport{}
	for _, path := range paths {
		info, err := statFile(path)
		check := artifactCheck{Path: path}
		if err == nil {
			check.Exists = true
			check.Size = info.Size()
		} else if errors.Is(err, fs.ErrNotExist) {
			report.Missing = append(report.Missing, path)
		} else {
			report.Missing = append(report.Missing, path+" ("+err.Error()+")")
		}
		report.Required = append(report.Required, check)
	}
	return report
}

func requiredReleaseArtifactPaths(expectedVersion string, reportDir string) []string {
	if expectedVersion == "v1.0.0" && strings.TrimSpace(reportDir) != "" {
		return v1ReportDirRequiredArtifacts(reportDir)
	}
	return requiredReleaseArtifacts
}

func v1ReportDirRequiredArtifacts(reportDir string) []string {
	prefix := filepath.ToSlash(filepath.Clean(reportDir))
	join := func(parts ...string) string {
		all := append([]string{prefix}, parts...)
		return filepath.ToSlash(filepath.Join(all...))
	}
	return []string{
		join("summary.json"),
		join("summary.md"),
		join("artifacts", "manifest.json"),
		join("artifacts", "artifact-hashes.json"),
		join("artifacts", "known_issues.md"),
		join("artifacts", "security-review.md"),
		join("artifacts", "security-review.md.sha256"),
		join("artifacts", "reproducible-build.json"),
		join("artifacts", "binary-size-thresholds.json"),
		join("artifacts", "performance-regression.json"),
		join("artifacts", "targets.json"),
		join("artifacts", "doctor.json"),
		join("artifacts", "tetra-test-report.json"),
		join("artifacts", "smoke-list.json"),
		join("artifacts", "host-smoke.json"),
		join("artifacts", "linux-smoke.json"),
		join("artifacts", "macos-smoke.json"),
		join("artifacts", "windows-smoke.json"),
		join("artifacts", "wasm32-wasi-artifact-smoke.json"),
		join("artifacts", "wasm32-web-artifact-smoke.json"),
		join("artifacts", "wasi-smoke.artifact.json"),
		join("artifacts", "wasi-smoke.json"),
		join("artifacts", "web-ui-smoke.json"),
		join("artifacts", "backend-summary.md"),
		join("artifacts", "api-diff", "api-docs.md"),
		join("artifacts", "api-diff", "api-diff.json"),
		join("artifacts", "tetra-docs.md"),
		join("artifacts", "test-all", "summary.json"),
		join("artifacts", "test-all", "summary.md"),
	}
}

func inspectLastGateEvidence(
	readFile func(string) ([]byte, error),
	expectedVersion string,
	reportDir string,
) gateEvidenceReport {
	path := releaseGateSummaryPath(expectedVersion, reportDir)
	report := gateEvidenceReport{SummaryPath: path}
	raw, err := readFile(path)
	if err != nil {
		report.Error = err.Error()
		return report
	}
	var summary struct {
		Status             string `json:"status"`
		ReleaseVersion     string `json:"release_version"`
		ReleaseArtifact    string `json:"release_artifact"`
		ReleaseGateCommand string `json:"release_gate_command"`
		StartedAt          string `json:"started_at"`
		EndedAt            string `json:"ended_at"`
		ReportDir          string `json:"report_dir"`
		StepCount          int    `json:"step_count"`
		FailedCount        int    `json:"failed_count"`
	}
	if err := json.Unmarshal(raw, &summary); err != nil {
		report.Error = err.Error()
		return report
	}
	report.Status = summary.Status
	report.ReleaseVersion = summary.ReleaseVersion
	report.ReleaseArtifact = summary.ReleaseArtifact
	report.ReleaseGateCommand = summary.ReleaseGateCommand
	report.StartedAt = summary.StartedAt
	report.EndedAt = summary.EndedAt
	report.ReportDir = summary.ReportDir
	report.StepCount = summary.StepCount
	report.FailedCount = summary.FailedCount
	return report
}

func releaseGateSummaryPath(expectedVersion string, reportDir string) string {
	if strings.TrimSpace(reportDir) != "" {
		return filepath.ToSlash(filepath.Join(reportDir, "summary.json"))
	}
	return "docs/generated/v1_0/release_gate_summary.json"
}

func isPromotedReleaseVersion(version string) bool {
	switch version {
	case "v0.2.0", "v0.3.0", "v0.4.0", "v1.0.0":
		return true
	default:
		return false
	}
}

func minimumReleaseGateSteps(version string) int {
	switch version {
	case "v0.3.0":
		return 8
	case "v1.0.0":
		return 32
	default:
		return 33
	}
}

func expectedReleaseArtifact(version string) string {
	if version == "v1.0.0" {
		return "tetra.release.v1_0.gate-report.v1"
	}
	return "tetra.release." + strings.ReplaceAll(version, ".", "_") + ".gate-report.v1"
}

func expectedReleaseGateScript(version string) string {
	switch version {
	case "v0.1.1":
		return "scripts/release/v0_1_1/gate.sh"
	case "v0.1.2":
		return "scripts/release/v0_1_2/gate.sh"
	case "v0.1.3":
		return "scripts/release/v0_1_3/gate.sh"
	case "v0.2.0":
		return "scripts/release/v0_2_0/gate.sh"
	case "v0.3.0":
		return "scripts/release/v0_3_0/gate.sh"
	case "v0.4.0":
		return "scripts/release/v0_4_0/gate.sh"
	case "v1.0.0":
		return "scripts/release/v1_0/gate.sh"
	}
	return "scripts/release_" + strings.ReplaceAll(version, ".", "_") + "_gate.sh"
}

func expectedReleaseGateCommand(version string) string {
	return "bash " + expectedReleaseGateScript(version)
}

func validateGateEvidenceTimestamps(gate gateEvidenceReport) error {
	if gate.Error != "" {
		return nil
	}
	if strings.TrimSpace(gate.StartedAt) == "" {
		return fmt.Errorf("started_at is missing")
	}
	startedAt, err := time.Parse(time.RFC3339, gate.StartedAt)
	if err != nil {
		return fmt.Errorf("started_at is not RFC3339: %w", err)
	}
	if strings.TrimSpace(gate.EndedAt) == "" {
		return fmt.Errorf("ended_at is missing")
	}
	endedAt, err := time.Parse(time.RFC3339, gate.EndedAt)
	if err != nil {
		return fmt.Errorf("ended_at is not RFC3339: %w", err)
	}
	if endedAt.Before(startedAt) {
		return fmt.Errorf("ended_at is before started_at")
	}
	return nil
}

func validateStartEndJSONFields(obj map[string]json.RawMessage, path string) error {
	startRaw, ok, err := jsonStringField(obj, path, "started_at")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s started_at is missing", path)
	}
	startedAt, err := time.Parse(time.RFC3339, startRaw)
	if err != nil {
		return fmt.Errorf("%s started_at is not RFC3339: %w", path, err)
	}
	endRaw, ok, err := jsonStringField(obj, path, "ended_at")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s ended_at is missing", path)
	}
	endedAt, err := time.Parse(time.RFC3339, endRaw)
	if err != nil {
		return fmt.Errorf("%s ended_at is not RFC3339: %w", path, err)
	}
	if endedAt.Before(startedAt) {
		return fmt.Errorf("%s ended_at is before started_at", path)
	}
	return nil
}

func validateRFC3339JSONField(obj map[string]json.RawMessage, path string, field string) error {
	value, ok, err := jsonStringField(obj, path, field)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s %s is missing", path, field)
	}
	if _, err := time.Parse(time.RFC3339, value); err != nil {
		return fmt.Errorf("%s %s is not RFC3339: %w", path, field, err)
	}
	return nil
}

func jsonStringField(
	obj map[string]json.RawMessage,
	path string,
	field string,
) (string, bool, error) {
	raw, ok := obj[field]
	if !ok {
		return "", false, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", true, fmt.Errorf("%s %s must be a string: %w", path, field, err)
	}
	return value, true, nil
}

func gitHeadMatches(artifactHead string, currentHead string) bool {
	artifactHead = strings.TrimSpace(artifactHead)
	currentHead = strings.TrimSpace(currentHead)
	if artifactHead == "" || currentHead == "" {
		return false
	}
	if artifactHead == currentHead {
		return true
	}
	if len(artifactHead) >= 7 && len(currentHead) >= 7 {
		return strings.HasPrefix(artifactHead, currentHead) ||
			strings.HasPrefix(currentHead, artifactHead)
	}
	return false
}

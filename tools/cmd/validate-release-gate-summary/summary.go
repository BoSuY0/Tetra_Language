package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func validateReleaseGateSummaryFile(summaryPath, reportDir string) error {
	return validateReleaseGateSummaryFileWithExpectations(
		summaryPath,
		reportDir,
		defaultReleaseGateSummaryExpectations(),
	)
}

func validateReleaseGateSummaryFileWithExpectations(
	summaryPath, reportDir string,
	expectations releaseGateSummaryExpectations,
) error {
	raw, err := os.ReadFile(summaryPath)
	if err != nil {
		return err
	}
	if reportDir == "" {
		reportDir = filepath.Dir(summaryPath)
	}
	return validateReleaseGateSummaryWithExpectations(raw, reportDir, expectations)
}

func validateReleaseGateSummary(raw []byte, reportDir string) error {
	return validateReleaseGateSummaryWithExpectations(
		raw,
		reportDir,
		defaultReleaseGateSummaryExpectations(),
	)
}

func validateReleaseGateSummaryWithExpectations(
	raw []byte,
	reportDir string,
	expectations releaseGateSummaryExpectations,
) error {
	var summary releaseGateSummary
	if err := decodeStrictJSON(raw, &summary); err != nil {
		return err
	}
	if err := validateReleaseGateSummaryHeader(summary, expectations); err != nil {
		return err
	}
	failed, err := validateReleaseGateSummarySteps(summary, reportDir)
	if err != nil {
		return err
	}
	if err := validateReleaseGateSummaryStatus(summary, failed); err != nil {
		return err
	}
	if summary.Status == "pass" && summary.ReleaseVersion == "v0.4.0" {
		return validateV040PassingSummary(summary, reportDir)
	}
	return nil
}

func validateReleaseGateSummaryHeader(
	summary releaseGateSummary,
	expectations releaseGateSummaryExpectations,
) error {
	switch summary.Status {
	case "pass", "blocked":
	default:
		return fmt.Errorf("invalid status %q", summary.Status)
	}
	if summary.ReleaseVersion != expectations.ReleaseVersion {
		return fmt.Errorf(
			"release_version = %q, want %q",
			summary.ReleaseVersion,
			expectations.ReleaseVersion,
		)
	}
	if summary.ReleaseArtifact != expectations.ReleaseArtifact {
		return fmt.Errorf(
			"release_artifact = %q, want %q",
			summary.ReleaseArtifact,
			expectations.ReleaseArtifact,
		)
	}
	if summary.ReleaseGateCommand != expectations.ReleaseGateCommand {
		return fmt.Errorf(
			"release_gate_command = %q, want %q",
			summary.ReleaseGateCommand,
			expectations.ReleaseGateCommand,
		)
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
	if strings.TrimSpace(summary.ReportDir) == "" {
		return fmt.Errorf("report_dir is required")
	}
	return nil
}

func validateReleaseGateSummarySteps(summary releaseGateSummary, reportDir string) (int, error) {
	failed := 0
	seenNames := make(map[string]bool, len(summary.Steps))
	seenLogs := make(map[string]bool, len(summary.Steps))
	for i, step := range summary.Steps {
		if err := validateReleaseGateStep(step, reportDir, i+1); err != nil {
			return 0, err
		}
		if seenNames[step.Name] {
			return 0, fmt.Errorf("duplicate step name %q", step.Name)
		}
		seenNames[step.Name] = true
		if seenLogs[step.Log] {
			return 0, fmt.Errorf("duplicate step log %q", step.Log)
		}
		seenLogs[step.Log] = true
		if step.Status == "fail" {
			failed++
		}
	}
	return failed, nil
}

func validateReleaseGateSummaryStatus(summary releaseGateSummary, failed int) error {
	if summary.FailedCount != failed {
		return fmt.Errorf(
			"failed_count mismatch: got %d, computed %d",
			summary.FailedCount,
			failed,
		)
	}
	if summary.Status == "blocked" && failed == 0 {
		return fmt.Errorf("blocked summary contains no failing steps")
	}
	if summary.Status == "pass" && failed != 0 {
		return fmt.Errorf("pass summary contains failing steps")
	}
	return nil
}

func decodeStrictJSON(raw []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("summary must contain a single JSON document")
	}
	return nil
}

func validateReleaseGateStep(step releaseGateStep, reportDir string, expectedIndex int) error {
	if step.Name == "" {
		return fmt.Errorf("step missing name")
	}
	switch step.Status {
	case "pass":
		if step.ExitCode != 0 {
			return fmt.Errorf(
				"pass step %s has non-zero exit code %d",
				step.Name,
				step.ExitCode,
			)
		}
	case "fail":
		if step.ExitCode == 0 {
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

package main

import (
	"fmt"
	"strings"
)

func formatTextReport(report releaseStateReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "status: %s\n", report.Status)
	fmt.Fprintf(&b, "branch: %s\n", valueOrUnknown(report.Branch))
	fmt.Fprintf(&b, "version: %s\n", valueOrUnknown(report.Version))
	fmt.Fprintf(&b, "expected_version: %s\n", valueOrUnknown(report.ExpectedVersion))
	if report.ReportDir != "" {
		fmt.Fprintf(&b, "report_dir: %s\n", report.ReportDir)
	}
	fmt.Fprintf(&b, "dirty tracked files: %d\n", len(report.Git.DirtyTracked))
	fmt.Fprintf(&b, "untracked release artifacts: %d\n", len(report.Git.UntrackedReleaseArtifacts))
	fmt.Fprintf(&b, "required artifacts: %d\n", len(report.GeneratedArtifacts.Required))
	fmt.Fprintf(&b, "missing artifacts: %d\n", len(report.GeneratedArtifacts.Missing))
	fmt.Fprintf(
		&b,
		"last gate evidence: %s (%d failed of %d steps, %s)\n",
		valueOrUnknown(report.LastGateEvidence.Status),
		report.LastGateEvidence.FailedCount,
		report.LastGateEvidence.StepCount,
		valueOrUnknown(report.LastGateEvidence.SummaryPath),
	)
	if report.LastGateEvidence.ReleaseVersion != "" {
		fmt.Fprintf(&b, "last gate release_version: %s\n", report.LastGateEvidence.ReleaseVersion)
	}
	if isPromotedReleaseVersion(report.ExpectedVersion) {
		fmt.Fprintf(
			&b,
			"last gate identity: %s (release_version=%s, release_artifact=%s, release_gate_command=%s)\n",
			lastGateIdentityStatus(report),
			valueOrUnknown(report.LastGateEvidence.ReleaseVersion),
			valueOrUnknown(report.LastGateEvidence.ReleaseArtifact),
			valueOrUnknown(report.LastGateEvidence.ReleaseGateCommand),
		)
	}
	if len(report.RuntimeExecution.Required) > 0 || len(report.RuntimeExecution.Missing) > 0 {
		passed, failed := runtimeExecutionEvidenceCounts(report.RuntimeExecution)
		fmt.Fprintf(
			&b,
			"runtime execution evidence: %d/%d pass, %d missing",
			passed,
			len(report.RuntimeExecution.Required),
			len(report.RuntimeExecution.Missing),
		)
		if failed > 0 {
			fmt.Fprintf(&b, ", %d fail", failed)
		}
		fmt.Fprintln(&b)
		if details := runtimeExecutionEvidenceTargetDetails(report.RuntimeExecution); details != "" {
			fmt.Fprintf(&b, "runtime execution targets: %s\n", details)
		}
		if commands := runtimeExecutionEvidenceCommands(report.RuntimeExecution); commands != "" {
			fmt.Fprintf(&b, "runtime execution commands: %s\n", commands)
		}
	}
	if report.SecurityReview.Status != "" {
		fmt.Fprintf(
			&b,
			"security review evidence: %s (%s)\n",
			report.SecurityReview.Status,
			valueOrUnknown(report.SecurityReview.Path),
		)
		if report.SecurityReview.ValidatorCommand != "" {
			fmt.Fprintf(
				&b,
				"security review validator: %s\n",
				report.SecurityReview.ValidatorCommand,
			)
		}
	}
	for _, fresh := range report.Freshness {
		if fresh.Detail == "" {
			fmt.Fprintf(&b, "freshness %s: %s\n", fresh.Name, fresh.Status)
		} else {
			fmt.Fprintf(&b, "freshness %s: %s (%s)\n", fresh.Name, fresh.Status, fresh.Detail)
		}
	}
	if len(report.Issues) > 0 {
		fmt.Fprintf(&b, "issues:\n")
		for _, issue := range report.Issues {
			fmt.Fprintf(&b, "- %s\n", issue)
		}
	}
	return b.String()
}

func runtimeExecutionEvidenceCounts(
	report runtimeExecutionEvidenceReport,
) (passed int, failed int) {
	for _, check := range report.Required {
		switch check.Status {
		case "pass":
			passed++
		case "fail":
			failed++
		}
	}
	return passed, failed
}

func runtimeExecutionEvidenceTargetDetails(report runtimeExecutionEvidenceReport) string {
	var details []string
	for _, check := range report.Required {
		status := valueOrUnknown(check.Status)
		detail := fmt.Sprintf("%s=%s", valueOrUnknown(check.Target), status)
		if strings.TrimSpace(check.Host) != "" {
			detail += fmt.Sprintf("(host=%s)", check.Host)
		}
		details = append(details, detail)
	}
	return strings.Join(details, ", ")
}

func runtimeExecutionEvidenceCommands(report runtimeExecutionEvidenceReport) string {
	var commands []string
	for _, check := range report.Required {
		if strings.TrimSpace(check.EvidenceCommand) != "" {
			commands = append(commands, check.EvidenceCommand)
		}
	}
	return strings.Join(commands, "; ")
}

func lastGateIdentityStatus(report releaseStateReport) string {
	if report.LastGateEvidence.ReleaseVersion == report.ExpectedVersion &&
		report.LastGateEvidence.ReleaseArtifact == expectedReleaseArtifact(
			report.ExpectedVersion,
		) &&
		report.LastGateEvidence.ReleaseGateCommand == expectedReleaseGateCommand(
			report.ExpectedVersion,
		) {
		return "pass"
	}
	return "fail"
}

func valueOrUnknown(value string) string {
	if value == "" {
		return "<unknown>"
	}
	return value
}

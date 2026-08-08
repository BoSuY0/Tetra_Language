package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func inspectRuntimeExecutionEvidence(
	readFile func(string) ([]byte, error),
	expectedVersion string,
	reportDir string,
	currentGitHead string,
) runtimeExecutionEvidenceReport {
	if expectedVersion != "v0.3.0" {
		return runtimeExecutionEvidenceReport{}
	}
	report := runtimeExecutionEvidenceReport{}
	for _, target := range []string{"macos-x64", "windows-x64"} {
		path := runtimeExecutionEvidencePath(reportDir, target)
		check := runtimeExecutionEvidenceCheck{
			Target:          target,
			Path:            path,
			Status:          "pass",
			EvidenceCommand: runtimeExecutionEvidenceCommand(target, path),
		}
		raw, err := readFile(path)
		if err != nil {
			report.Missing = append(report.Missing, path)
			check.Status = "missing"
			check.Issues = append(
				check.Issues,
				fmt.Sprintf("%s read failed: %v", filepath.Base(path), err),
			)
			report.Required = append(report.Required, check)
			continue
		}
		smoke, smokeIssues := validateRuntimeSmokeReport(
			raw,
			path,
			target,
			expectedVersion,
			currentGitHead,
		)
		check.Host = smoke.Host
		check.Issues = append(check.Issues, smokeIssues...)
		if len(check.Issues) > 0 {
			check.Status = "fail"
		}
		report.Required = append(report.Required, check)
	}
	return report
}

func inspectSecurityReviewEvidence(
	readFile func(string) ([]byte, error),
	expectedVersion string,
	reportDir string,
	currentGitHead string,
) securityReviewEvidenceReport {
	if !requiresSecurityReviewEvidence(expectedVersion) {
		return securityReviewEvidenceReport{}
	}
	path := securityReviewEvidencePath(reportDir)
	hashPath := path + ".sha256"
	report := securityReviewEvidenceReport{
		Path:             path,
		HashPath:         hashPath,
		Status:           "pass",
		ValidatorCommand: securityReviewValidatorCommand(expectedVersion, path),
	}
	raw, err := readFile(path)
	hashRaw, hashErr := readFile(hashPath)
	if err != nil && hashErr != nil && strings.TrimSpace(reportDir) != "" {
		report.Status = "deferred"
		return report
	}
	if err != nil {
		report.Missing = append(report.Missing, path)
	}
	if hashErr != nil {
		report.Missing = append(report.Missing, hashPath)
	}
	if err == nil && hashErr == nil {
		report.Issues = append(
			report.Issues,
			validateSecurityReviewEvidence(
				raw,
				hashRaw,
				path,
				hashPath,
				expectedVersion,
				reportDir,
				currentGitHead,
			)...)
	}
	if len(report.Missing) > 0 || len(report.Issues) > 0 {
		report.Status = "fail"
	}
	return report
}

func requiresSecurityReviewEvidence(version string) bool {
	switch version {
	case "v0.3.0", "v1.0.0":
		return true
	default:
		return false
	}
}

func securityReviewEvidencePath(reportDir string) string {
	if strings.TrimSpace(reportDir) == "" {
		return filepath.ToSlash(filepath.Join("artifacts", "security-review.md"))
	}
	return filepath.ToSlash(filepath.Join(reportDir, "artifacts", "security-review.md"))
}

func securityReviewValidatorCommand(version string, signoffPath string) string {
	return "bash " + securityReviewValidatorScript(version) + " --signoff " + signoffPath
}

func securityReviewValidatorScript(version string) string {
	if version == "v1.0.0" {
		return "scripts/release/v1_0/security-review.sh"
	}
	if version == "v0.3.0" {
		return "scripts/release/v0_3_0/security-review.sh"
	}
	return "scripts/release_" + strings.ReplaceAll(version, ".", "_") + "_security_review.sh"
}

func validateSecurityReviewEvidence(
	raw []byte,
	hashRaw []byte,
	path string,
	hashPath string,
	expectedVersion string,
	reportDir string,
	currentGitHead string,
) []string {
	var issues []string
	label := filepath.Base(path)
	text := string(raw)
	expectedDecision := fmt.Sprintf("approved for %s release", expectedVersion)
	decision := securityReviewLineValue(text, "Decision:")
	if decision != expectedDecision {
		issues = append(
			issues,
			fmt.Sprintf("%s decision is not an approval for %s", label, expectedVersion),
		)
	}
	if strings.Contains(text, "missing-security-signoff") ||
		strings.Contains(strings.ToLower(text), "blocked: missing human security signoff") {
		issues = append(
			issues,
			fmt.Sprintf("%s contains missing security signoff placeholder text", label),
		)
	}
	if strings.Contains(text, "TODO") || strings.Contains(text, "TBD") {
		issues = append(issues, fmt.Sprintf("%s contains unresolved placeholder text", label))
	}
	if strings.Contains(
		text,
		"sha256:0000000000000000000000000000000000000000000000000000000000000000",
	) {
		issues = append(issues, fmt.Sprintf("%s contains placeholder artifact hash", label))
	}
	reviewedCommit := securityReviewLineValue(text, "Reviewed commit:")
	if !gitHeadMatches(reviewedCommit, currentGitHead) {
		issues = append(
			issues,
			fmt.Sprintf("%s reviewed commit is %q, want %q", label, reviewedCommit, currentGitHead),
		)
	}
	reviewReportDir := securityReviewLineValue(text, "Report directory:")
	if strings.TrimSpace(reviewReportDir) == "" {
		issues = append(issues, fmt.Sprintf("%s report directory is missing", label))
	} else if strings.TrimSpace(
		reportDir,
	) != "" && filepath.Clean(
		reviewReportDir,
	) != filepath.Clean(
		reportDir,
	) {
		issues = append(
			issues,
			fmt.Sprintf("%s report directory is %q, want %q", label, reviewReportDir, reportDir),
		)
	}
	for _, section := range []string{
		"## Evidence Commands",
		"## Artifact Hashes",
		"## Residual Risks",
	} {
		if !strings.Contains(text, section) {
			issues = append(
				issues,
				fmt.Sprintf("%s missing %s section", label, strings.TrimPrefix(section, "## ")),
			)
		}
	}
	issues = append(issues, validateSecurityReviewDetachedHash(raw, hashRaw, hashPath)...)
	return issues
}

func validateSecurityReviewDetachedHash(raw []byte, hashRaw []byte, hashPath string) []string {
	line := strings.TrimSpace(string(hashRaw))
	fields := strings.Fields(line)
	if len(fields) != 2 {
		return []string{
			fmt.Sprintf(
				"%s must contain '<sha256>  artifacts/security-review.md'",
				filepath.Base(hashPath),
			),
		}
	}
	if fields[1] != "artifacts/security-review.md" {
		return []string{
			fmt.Sprintf(
				"%s path is %q, want %q",
				filepath.Base(hashPath),
				fields[1],
				"artifacts/security-review.md",
			),
		}
	}
	expected := fmt.Sprintf("%x", sha256.Sum256(raw))
	if fields[0] != expected {
		return []string{
			fmt.Sprintf(
				"%s hash mismatch: got %s, want %s",
				filepath.Base(hashPath),
				fields[0],
				expected,
			),
		}
	}
	return nil
}

func securityReviewLineValue(text string, prefix string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

func runtimeExecutionEvidencePath(reportDir string, target string) string {
	filename := strings.TrimSuffix(target, "-x64") + "-runtime-smoke.json"
	if strings.TrimSpace(reportDir) == "" {
		return filepath.ToSlash(filepath.Join("artifacts", filename))
	}
	return filepath.ToSlash(filepath.Join(reportDir, "artifacts", filename))
}

func runtimeExecutionEvidenceCommand(target string, reportPath string) string {
	return "./tetra smoke --target " + target + " --run=true --report " + reportPath
}

func validateRuntimeSmokeReport(
	raw []byte,
	path string,
	expectedTarget string,
	expectedVersion string,
	currentGitHead string,
) (runtimeSmokeReport, []string) {
	var report runtimeSmokeReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return runtimeSmokeReport{}, []string{
			fmt.Sprintf("%s is not valid JSON: %v", filepath.Base(path), err),
		}
	}
	label := filepath.Base(path)
	issues := runtimeSmokeMetadataIssues(
		report,
		label,
		expectedTarget,
		expectedVersion,
		currentGitHead,
	)
	issues = append(issues, runtimeSmokeCountIssues(report, label)...)
	byName, caseIssues := runtimeSmokeCasesByName(report, label)
	issues = append(issues, caseIssues...)
	issues = append(issues, requiredRuntimeSmokeCaseIssues(byName, label)...)
	return report, issues
}

func runtimeSmokeMetadataIssues(
	report runtimeSmokeReport,
	label string,
	expectedTarget string,
	expectedVersion string,
	currentGitHead string,
) []string {
	var issues []string
	if _, err := time.Parse(time.RFC3339, report.Timestamp); err != nil {
		issues = append(issues, fmt.Sprintf("%s timestamp is not RFC3339: %v", label, err))
	}
	if report.Target != expectedTarget {
		issues = append(
			issues,
			fmt.Sprintf("%s target is %q, want %q", label, report.Target, expectedTarget),
		)
	}
	if report.Host != expectedTarget {
		issues = append(
			issues,
			fmt.Sprintf("%s host is %q, want %q", label, report.Host, expectedTarget),
		)
	}
	if report.BuildOnly {
		issues = append(issues, fmt.Sprintf("%s build_only is true, want false", label))
	}
	if report.Runner != "" {
		issues = append(
			issues,
			fmt.Sprintf("%s runner is %q, want empty host-native runtime", label, report.Runner),
		)
	}
	if report.Unsupported {
		issues = append(issues, fmt.Sprintf("%s unsupported is true, want false", label))
	}
	if report.Version != expectedVersion {
		issues = append(
			issues,
			fmt.Sprintf("%s version is %q, want %q", label, report.Version, expectedVersion),
		)
	}
	if !gitHeadMatches(report.GitHead, currentGitHead) {
		issues = append(
			issues,
			fmt.Sprintf("%s git_head is %q, want %q", label, report.GitHead, currentGitHead),
		)
	}
	return issues
}

func runtimeSmokeCountIssues(report runtimeSmokeReport, label string) []string {
	var issues []string
	passed := 0
	for _, c := range report.Cases {
		if c.Pass {
			passed++
		}
	}
	total := len(report.Cases)
	failed := total - passed
	if report.Total != total || report.Passed != passed || report.Failed != failed {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s counts mismatch: got total=%d passed=%d failed=%d, computed total=%d passed=%d failed=%d",
				label,
				report.Total,
				report.Passed,
				report.Failed,
				total,
				passed,
				failed,
			),
		)
	}
	return issues
}

func runtimeSmokeCasesByName(
	report runtimeSmokeReport,
	label string,
) (map[string]runtimeSmokeCaseReport, []string) {
	var issues []string
	byName := map[string]runtimeSmokeCaseReport{}
	for _, c := range report.Cases {
		if c.Name == "" {
			issues = append(issues, fmt.Sprintf("%s contains a case with empty name", label))
			continue
		}
		if _, ok := byName[c.Name]; ok {
			issues = append(issues, fmt.Sprintf("%s duplicate case %s", label, c.Name))
			continue
		}
		byName[c.Name] = c
	}
	return byName, issues
}

func requiredRuntimeSmokeCaseIssues(
	byName map[string]runtimeSmokeCaseReport,
	label string,
) []string {
	var issues []string
	for _, name := range requiredRuntimeSmokeCases() {
		c, ok := byName[name]
		if !ok {
			issues = append(issues, fmt.Sprintf("%s missing required runtime case %s", label, name))
			continue
		}
		if !c.Ran {
			issues = append(issues, fmt.Sprintf("%s case %s did not run", label, name))
		}
		if !c.Pass {
			issues = append(issues, fmt.Sprintf("%s case %s did not pass", label, name))
		}
		if c.Unsupported {
			issues = append(issues, fmt.Sprintf("%s case %s is marked unsupported", label, name))
		}
		if c.ActualExit == nil {
			issues = append(issues, fmt.Sprintf("%s case %s missing actual_exit", label, name))
		} else if *c.ActualExit != c.ExpectedExit {
			issues = append(
				issues,
				fmt.Sprintf("%s case %s actual_exit is %d, want %d", label, name, *c.ActualExit, c.ExpectedExit),
			)
		}
		if strings.TrimSpace(c.Error) != "" {
			issues = append(issues, fmt.Sprintf("%s case %s has error text", label, name))
		}
	}
	return issues
}

func requiredRuntimeSmokeCases() []string {
	return []string{
		"actors_pingpong",
		"actor_sleep_pingpong",
		"task_smoke",
		"time_sleep_smoke",
		"task_sleep_deadline_smoke",
		"task_join_wait_smoke",
		"deadline_aware_waits_smoke",
		"wait_composition_smoke",
	}
}

var v1GeneratedEvidenceRules = []generatedEvidenceRule{
	{Path: "docs/generated/manifest.json", VersionField: "compiler_version"},
	{Path: "docs/generated/v1_0/manifest.json", VersionField: "compiler_version"},
	{
		Path:         "docs/generated/v1_0/binary-size-thresholds.json",
		Schema:       "tetra.binary-size-thresholds.v1alpha1",
		VersionField: "compiler_version",
	},
	{
		Path:         "docs/generated/v1_0/reproducible-build.json",
		Schema:       "tetra.reproducible-build-proof.v1alpha1",
		VersionField: "compiler_version",
	},
	{
		Path:           "docs/generated/v1_0/performance-regression.json",
		Schema:         "tetra.performance-regression.v1",
		RequireGitHead: true,
	},
	{Path: "docs/generated/v1_0/api-diff/api-diff.json", Schema: "tetra.api.diff.v1alpha1"},
	{
		Path:         "docs/generated/v1_0/release-state.json",
		Schema:       releaseStateSchema,
		VersionField: "version",
	},
	{
		Path:           "docs/generated/v1_0/release_gate_summary.json",
		StartEndFields: true,
		ReleaseSummary: true,
	},
	{Path: "docs/generated/v1_0/test_all_full_summary.json", StartEndFields: true},
	{Path: "docs/generated/v1_0/test-all/summary.json", StartEndFields: true},
	{
		Path:            "docs/generated/v1_0/host-smoke.json",
		VersionField:    "version",
		RequireGitHead:  true,
		TimestampFields: []string{"timestamp"},
	},
	{
		Path:            "docs/generated/v1_0/linux-smoke.json",
		VersionField:    "version",
		RequireGitHead:  true,
		TimestampFields: []string{"timestamp"},
	},
	{
		Path:            "docs/generated/v1_0/macos-smoke.json",
		VersionField:    "version",
		RequireGitHead:  true,
		TimestampFields: []string{"timestamp"},
	},
	{
		Path:            "docs/generated/v1_0/windows-smoke.json",
		VersionField:    "version",
		RequireGitHead:  true,
		TimestampFields: []string{"timestamp"},
	},
	{
		Path:            "docs/generated/v1_0/wasm32-wasi-artifact-smoke.json",
		VersionField:    "version",
		RequireGitHead:  true,
		TimestampFields: []string{"timestamp"},
	},
	{
		Path:            "docs/generated/v1_0/wasm32-web-artifact-smoke.json",
		VersionField:    "version",
		RequireGitHead:  true,
		TimestampFields: []string{"timestamp"},
	},
	{
		Path:            "docs/generated/v1_0/wasi-smoke.artifact.json",
		VersionField:    "version",
		RequireGitHead:  true,
		TimestampFields: []string{"timestamp"},
	},
	{
		Path:            "docs/generated/v1_0/wasi-smoke.json",
		VersionField:    "version",
		RequireGitHead:  true,
		TimestampFields: []string{"timestamp"},
	},
	{
		Path:            "docs/generated/v1_0/test-all/host-smoke.json",
		VersionField:    "version",
		RequireGitHead:  true,
		TimestampFields: []string{"timestamp"},
	},
	{
		Path:            "docs/generated/v1_0/web-ui-smoke.json",
		Schema:          "tetra.web-ui-smoke.v1alpha1",
		TimestampFields: []string{"generated_at"},
	},
}

func checkV1EvidenceMetadata(
	readFile func(string) ([]byte, error),
	expectedVersion string,
	currentGitHead string,
	reportDir string,
) freshnessCheck {
	name := "docs/generated/v1_0 metadata"
	rules := v1GeneratedEvidenceRules
	if strings.TrimSpace(reportDir) != "" {
		name = "v1 report-dir metadata"
		rules = v1ReportDirEvidenceRules(reportDir)
	}
	check := freshnessCheck{Name: name, Status: "pass"}
	if readFile == nil {
		check.Status = "fail"
		check.Detail = "readFile is unavailable"
		return check
	}
	var issues []string
	for _, rule := range rules {
		raw, err := readFile(rule.Path)
		if err != nil {
			issues = append(issues, fmt.Sprintf("%s read failed: %v", rule.Path, err))
			continue
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			issues = append(issues, fmt.Sprintf("%s is not valid JSON: %v", rule.Path, err))
			continue
		}
		if rule.Schema != "" {
			value, ok, err := jsonStringField(obj, rule.Path, "schema")
			if err != nil {
				issues = append(issues, err.Error())
			} else if !ok {
				issues = append(issues, fmt.Sprintf("%s schema is missing, want %q", rule.Path, rule.Schema))
			} else if value != rule.Schema {
				issues = append(issues, fmt.Sprintf("%s schema is %q, want %q", rule.Path, value, rule.Schema))
			}
		}
		if rule.VersionField != "" {
			value, ok, err := jsonStringField(obj, rule.Path, rule.VersionField)
			if err != nil {
				issues = append(issues, err.Error())
			} else if !ok {
				issues = append(
					issues,
					fmt.Sprintf("%s %s is missing, want %q", rule.Path, rule.VersionField, expectedVersion),
				)
			} else if value != expectedVersion {
				issues = append(
					issues,
					fmt.Sprintf("%s %s is %q, want %q", rule.Path, rule.VersionField, value, expectedVersion),
				)
			}
		}
		if rule.RequireGitHead {
			value, ok, err := jsonStringField(obj, rule.Path, "git_head")
			if err != nil {
				issues = append(issues, err.Error())
			} else if !ok {
				issues = append(
					issues,
					fmt.Sprintf("%s git_head is missing, want %q", rule.Path, currentGitHead),
				)
			} else if !gitHeadMatches(value, currentGitHead) {
				issues = append(
					issues,
					fmt.Sprintf("%s git_head is %q, want %q", rule.Path, value, currentGitHead),
				)
			}
		}
		for _, field := range rule.TimestampFields {
			if err := validateRFC3339JSONField(obj, rule.Path, field); err != nil {
				issues = append(issues, err.Error())
			}
		}
		if rule.StartEndFields {
			if err := validateStartEndJSONFields(obj, rule.Path); err != nil {
				issues = append(issues, err.Error())
			}
		}
		if rule.ReleaseSummary {
			issues = append(
				issues,
				validateReleaseSummaryMetadata(obj, rule.Path, expectedVersion)...)
		}
	}
	if len(issues) > 0 {
		check.Status = "fail"
		check.Detail = strings.Join(issues, "; ")
	}
	return check
}

func v1ReportDirEvidenceRules(reportDir string) []generatedEvidenceRule {
	prefix := filepath.ToSlash(filepath.Clean(reportDir))
	join := func(parts ...string) string {
		all := append([]string{prefix}, parts...)
		return filepath.ToSlash(filepath.Join(all...))
	}
	return []generatedEvidenceRule{
		{Path: join("artifacts", "manifest.json"), VersionField: "compiler_version"},
		{
			Path:         join("artifacts", "binary-size-thresholds.json"),
			Schema:       "tetra.binary-size-thresholds.v1alpha1",
			VersionField: "compiler_version",
		},
		{
			Path:         join("artifacts", "reproducible-build.json"),
			Schema:       "tetra.reproducible-build-proof.v1alpha1",
			VersionField: "compiler_version",
		},
		{
			Path:           join("artifacts", "performance-regression.json"),
			Schema:         "tetra.performance-regression.v1",
			RequireGitHead: true,
		},
		{Path: join("artifacts", "api-diff", "api-diff.json"), Schema: "tetra.api.diff.v1alpha1"},
		{Path: join("summary.json"), StartEndFields: true, ReleaseSummary: true},
		{Path: join("artifacts", "test-all", "summary.json"), StartEndFields: true},
		{
			Path:            join("artifacts", "host-smoke.json"),
			VersionField:    "version",
			RequireGitHead:  true,
			TimestampFields: []string{"timestamp"},
		},
		{
			Path:            join("artifacts", "linux-smoke.json"),
			VersionField:    "version",
			RequireGitHead:  true,
			TimestampFields: []string{"timestamp"},
		},
		{
			Path:            join("artifacts", "macos-smoke.json"),
			VersionField:    "version",
			RequireGitHead:  true,
			TimestampFields: []string{"timestamp"},
		},
		{
			Path:            join("artifacts", "windows-smoke.json"),
			VersionField:    "version",
			RequireGitHead:  true,
			TimestampFields: []string{"timestamp"},
		},
		{
			Path:            join("artifacts", "wasm32-wasi-artifact-smoke.json"),
			VersionField:    "version",
			RequireGitHead:  true,
			TimestampFields: []string{"timestamp"},
		},
		{
			Path:            join("artifacts", "wasm32-web-artifact-smoke.json"),
			VersionField:    "version",
			RequireGitHead:  true,
			TimestampFields: []string{"timestamp"},
		},
		{
			Path:            join("artifacts", "wasi-smoke.artifact.json"),
			VersionField:    "version",
			RequireGitHead:  true,
			TimestampFields: []string{"timestamp"},
		},
		{
			Path:            join("artifacts", "wasi-smoke.json"),
			VersionField:    "version",
			RequireGitHead:  true,
			TimestampFields: []string{"timestamp"},
		},
		{
			Path:            join("artifacts", "test-all", "host-smoke.json"),
			VersionField:    "version",
			RequireGitHead:  true,
			TimestampFields: []string{"timestamp"},
		},
		{
			Path:            join("artifacts", "web-ui-smoke.json"),
			Schema:          "tetra.web-ui-smoke.v1alpha1",
			TimestampFields: []string{"generated_at"},
		},
	}
}

func validateReleaseSummaryMetadata(
	obj map[string]json.RawMessage,
	path string,
	expectedVersion string,
) []string {
	var issues []string
	expectedArtifact := expectedReleaseArtifact(expectedVersion)
	expectedGateCommand := expectedReleaseGateCommand(expectedVersion)
	for _, expected := range []struct {
		field string
		value string
	}{
		{field: "release_version", value: expectedVersion},
		{field: "release_artifact", value: expectedArtifact},
		{field: "release_gate_command", value: expectedGateCommand},
	} {
		value, ok, err := jsonStringField(obj, path, expected.field)
		if err != nil {
			issues = append(issues, err.Error())
		} else if !ok {
			issues = append(
				issues,
				fmt.Sprintf("%s %s is missing, want %q", path, expected.field, expected.value),
			)
		} else if value != expected.value {
			issues = append(
				issues,
				fmt.Sprintf("%s %s is %q, want %q", path, expected.field, value, expected.value),
			)
		}
	}
	return issues
}

func checkGeneratedManifestFreshness(repoRoot string) freshnessCheck {
	tmp, err := os.CreateTemp("", "tetra-manifest-*.json")
	if err != nil {
		return freshnessCheck{
			Name:   "docs/generated/manifest.json",
			Status: "fail",
			Detail: err.Error(),
		}
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(tmpPath)
	cmd := exec.Command("go", "run", "./tools/cmd/gen-manifest", "-o", tmpPath)
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		return freshnessCheck{
			Name:   "docs/generated/manifest.json",
			Status: "fail",
			Detail: strings.TrimSpace(string(out)) + err.Error(),
		}
	}
	current, err := os.ReadFile(filepath.Join(repoRoot, "docs/generated/manifest.json"))
	if err != nil {
		return freshnessCheck{
			Name:   "docs/generated/manifest.json",
			Status: "fail",
			Detail: err.Error(),
		}
	}
	generated, err := os.ReadFile(tmpPath)
	if err != nil {
		return freshnessCheck{
			Name:   "docs/generated/manifest.json",
			Status: "fail",
			Detail: err.Error(),
		}
	}
	if !bytes.Equal(bytes.TrimSpace(current), bytes.TrimSpace(generated)) {
		return freshnessCheck{
			Name:   "docs/generated/manifest.json",
			Status: "fail",
			Detail: "manifest differs from generator output",
		}
	}
	return freshnessCheck{Name: "docs/generated/manifest.json", Status: "pass"}
}

func checkArtifactHashManifest(repoRoot string, reportDir string) freshnessCheck {
	manifestPath := "docs/generated/v1_0/artifact-hashes.json"
	if strings.TrimSpace(reportDir) != "" {
		manifestPath = filepath.ToSlash(
			filepath.Join(reportDir, "artifacts", "artifact-hashes.json"),
		)
	}
	cmd := exec.Command(
		"go",
		"run",
		"./tools/cmd/validate-artifact-hashes",
		"--manifest",
		manifestPath,
	)
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		} else {
			detail += ": " + err.Error()
		}
		return freshnessCheck{Name: manifestPath, Status: "fail", Detail: detail}
	}
	return freshnessCheck{Name: manifestPath, Status: "pass"}
}

func checkSmokeEvidenceFreshness(repoRoot string, reportDir string) freshnessCheck {
	prefix := "docs/generated/v1_0"
	name := "docs/generated/v1_0 smoke evidence"
	if strings.TrimSpace(reportDir) != "" {
		prefix = filepath.ToSlash(filepath.Join(reportDir, "artifacts"))
		name = "v1 report-dir smoke evidence"
	}
	return checkValidationCommands(
		repoRoot,
		name,
		smokeEvidenceValidationCommands(prefix),
		commandOutput,
	)
}

func smokeEvidenceValidationCommands(prefix string) []validationCommand {
	commands := []validationCommand{
		smokeListValidationCommand(prefix, "smoke-list.json"),
		smokeListValidationCommand(prefix, filepath.Join("test-all", "smoke-list.json")),
	}
	for _, report := range []string{
		"host-smoke.json",
		"linux-smoke.json",
		"macos-smoke.json",
		"windows-smoke.json",
		"wasm32-wasi-artifact-smoke.json",
		"wasm32-web-artifact-smoke.json",
		"wasi-smoke.artifact.json",
		"wasi-smoke.json",
		filepath.Join("test-all", "host-smoke.json"),
	} {
		commands = append(commands, smokeReportChecklistCommand(prefix, report))
	}
	return commands
}

func smokeListValidationCommand(prefix string, report string) validationCommand {
	return validationCommand{
		Name: "go",
		Args: []string{
			"run",
			"./tools/cmd/validate-smoke-list",
			"--report",
			filepath.ToSlash(filepath.Join(prefix, report)),
			"--examples-root",
			"examples",
		},
	}
}

func smokeReportChecklistCommand(prefix string, report string) validationCommand {
	return validationCommand{
		Name: "go",
		Args: []string{
			"run",
			"./tools/cmd/smoke-report-to-checklist",
			"--validate-only",
			"--report",
			filepath.ToSlash(filepath.Join(prefix, report)),
		},
	}
}

func checkValidationCommands(
	repoRoot string,
	name string,
	commands []validationCommand,
	run func(string, string, ...string) (string, error),
) freshnessCheck {
	check := freshnessCheck{Name: name, Status: "pass"}
	if run == nil {
		check.Status = "fail"
		check.Detail = "validator runner is unavailable"
		return check
	}
	var issues []string
	for _, validation := range commands {
		out, err := run(repoRoot, validation.Name, validation.Args...)
		if err != nil {
			detail := strings.TrimSpace(out)
			if detail == "" {
				detail = err.Error()
			} else {
				detail += ": " + err.Error()
			}
			issues = append(
				issues,
				strings.Join(
					append([]string{validation.Name}, validation.Args...),
					" ",
				)+": "+detail,
			)
		}
	}
	if len(issues) > 0 {
		check.Status = "fail"
		check.Detail = strings.Join(issues, "; ")
	}
	return check
}

func commandOutput(dir string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	raw, err := cmd.CombinedOutput()
	return string(raw), err
}

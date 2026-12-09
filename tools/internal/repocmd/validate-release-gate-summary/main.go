package command

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"tetra_language/internal/strictjson"
	"time"
)

const expectedReleaseVersion = "v0.3.0"
const expectedReleaseArtifact = "tetra.release.v0_3_0.gate-report.v1"
const expectedReleaseGateCommand = "bash scripts/release/v0_3_0/gate.sh"
const releaseArtifactHashesSchema = "tetra.release-artifact-hashes.v1alpha1"
const v040SecurityReviewArtifactPath = "artifacts/security-review.md"
const v040SecurityReviewDetachedHashPath = "artifacts/security-review.md.sha256"

var v040RequiredArtifacts = []struct {
	Path   string
	Schema string
}{
	{Path: "summary.json"},
	{Path: "summary.md"},
	{Path: "artifacts/features.json", Schema: "tetra.features.v1"},
	{Path: "artifacts/targets.json"},
	{Path: "artifacts/linux-host-smoke.json"},
	{
		Path:   "artifacts/memory-production-linux-x64.json",
		Schema: "tetra.memory.production.v1",
	},
	{
		Path:   "artifacts/parallel-production-linux-x64.json",
		Schema: "tetra.parallel.production.v1",
	},
	{
		Path:   "artifacts/compiler-production-linux-x64.json",
		Schema: "tetra.compiler.production.v1",
	},
	{
		Path:   "artifacts/distributed-actors-linux-x64.json",
		Schema: "tetra.actors.distributed-runtime.v1",
	},
	{Path: "artifacts/native-ui-linux-x64.json", Schema: "tetra.ui.native-runtime.v1"},
	{
		Path:   "artifacts/release-state.json",
		Schema: "tetra.release.v0_4_0.release-state.v1",
	},
	{Path: "artifacts/release-state.txt"},
	{Path: v040SecurityReviewArtifactPath},
	{Path: v040SecurityReviewDetachedHashPath},
}

var v040RequiredPassingSteps = []string{
	"readiness preflight",
	"version parity",
	"readiness validator tests",
	"docs verification",
	"techempower report schemas",
	"compiler cli tools baseline",
	"memory production linux x64 smoke",
	"validate memory production",
	"parallel production linux x64 smoke",
	"validate parallel production",
	"compiler production linux x64 smoke",
	"validate compiler production",
	"linux host smoke",
	"distributed actors linux x64 smoke",
	"validate distributed actor runtime",
	"native ui linux x64 smoke",
	"validate native ui runtime",
	"readiness final",
	"completion audit validation",
	"release state",
	"security review signoff",
	"security review detached hash",
	"diff check",
}

type releaseGateSummaryExpectations struct {
	ReleaseVersion     string
	ReleaseArtifact    string
	ReleaseGateCommand string
}

type releaseGateSummary struct {
	Status             string            `json:"status"`
	ReleaseVersion     string            `json:"release_version"`
	ReleaseArtifact    string            `json:"release_artifact"`
	ReleaseGateCommand string            `json:"release_gate_command"`
	StartedAt          string            `json:"started_at"`
	EndedAt            string            `json:"ended_at"`
	StepCount          int               `json:"step_count"`
	FailedCount        int               `json:"failed_count"`
	ReportDir          string            `json:"report_dir"`
	Steps              []releaseGateStep `json:"steps"`
}

type releaseGateStep struct {
	Name            string `json:"name"`
	Status          string `json:"status"`
	DurationSeconds int    `json:"duration_seconds"`
	ExitCode        int    `json:"exit_code"`
	Command         string `json:"command"`
	Log             string `json:"log"`
}

type releaseArtifactHashesManifest struct {
	Schema    string                `json:"schema"`
	Root      string                `json:"root"`
	Artifacts []releaseHashArtifact `json:"artifacts"`
}

type releaseHashArtifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Schema string `json:"schema,omitempty"`
}

func main() {
	var summaryPath string
	var reportDir string
	expectations := defaultReleaseGateSummaryExpectations()
	flag.StringVar(
		&summaryPath,
		"summary",
		"",
		"path to release_v0_3_0_gate summary.json",
	)
	flag.StringVar(&reportDir, "report-dir", "", "report directory containing logs")
	flag.StringVar(
		&expectations.ReleaseVersion,
		"expected-version",
		expectations.ReleaseVersion,
		"expected release version",
	)
	flag.StringVar(
		&expectations.ReleaseArtifact,
		"expected-artifact",
		expectations.ReleaseArtifact,
		"expected release artifact",
	)
	flag.StringVar(
		&expectations.ReleaseGateCommand,
		"expected-command",
		expectations.ReleaseGateCommand,
		"expected release gate command",
	)
	flag.Parse()

	if summaryPath == "" {
		fmt.Fprintln(os.Stderr, "error: --summary is required")
		os.Exit(2)
	}
	if err := validateReleaseGateSummaryFileWithExpectations(
		summaryPath,
		reportDir,
		expectations,
	); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func defaultReleaseGateSummaryExpectations() releaseGateSummaryExpectations {
	return releaseGateSummaryExpectations{
		ReleaseVersion:     expectedReleaseVersion,
		ReleaseArtifact:    expectedReleaseArtifact,
		ReleaseGateCommand: expectedReleaseGateCommand,
	}
}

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

	failed := 0
	seenNames := make(map[string]bool, len(summary.Steps))
	seenLogs := make(map[string]bool, len(summary.Steps))
	for i, step := range summary.Steps {
		if err := validateReleaseGateStep(step, reportDir, i+1); err != nil {
			return err
		}
		if seenNames[step.Name] {
			return fmt.Errorf("duplicate step name %q", step.Name)
		}
		seenNames[step.Name] = true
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
	if summary.Status == "blocked" && failed == 0 {
		return fmt.Errorf("blocked summary contains no failing steps")
	}
	if summary.Status == "pass" && failed != 0 {
		return fmt.Errorf("pass summary contains failing steps")
	}
	if summary.Status == "pass" && summary.ReleaseVersion == "v0.4.0" {
		if err := validateV040ReportDir(summary, reportDir); err != nil {
			return err
		}
		if err := validateV040RequiredPassingSteps(summary); err != nil {
			return err
		}
		if err := validateV040ReleaseArtifacts(summary, reportDir); err != nil {
			return err
		}
	}
	return nil
}

func validateV040ReportDir(summary releaseGateSummary, reportDir string) error {
	if normalizeReleaseGateReportDir(
		summary.ReportDir,
	) != normalizeReleaseGateReportDir(
		reportDir,
	) {
		return fmt.Errorf(
			"passing v0.4.0 summary report_dir = %q, want %q",
			summary.ReportDir,
			filepath.ToSlash(reportDir),
		)
	}
	return nil
}

func normalizeReleaseGateReportDir(path string) string {
	return strings.TrimRight(filepath.ToSlash(filepath.Clean(path)), "/")
}

func validateV040RequiredPassingSteps(summary releaseGateSummary) error {
	steps := make(map[string]releaseGateStep, len(summary.Steps))
	for _, step := range summary.Steps {
		steps[step.Name] = step
	}
	for _, required := range v040RequiredPassingSteps {
		step, ok := steps[required]
		if !ok {
			return fmt.Errorf(
				"passing v0.4.0 summary missing required step %q",
				required,
			)
		}
		if step.Status != "pass" {
			return fmt.Errorf(
				"passing v0.4.0 summary required step %q status = %q, want pass",
				required,
				step.Status,
			)
		}
		expectedCommand, ok := expectedV040RequiredStepCommand(
			required,
			summary.ReportDir,
		)
		if ok &&
			!v040RequiredStepCommandMatches(required, step.Command, expectedCommand) {
			return fmt.Errorf(
				"passing v0.4.0 summary required step %q command = %q, want %q",
				required,
				step.Command,
				expectedCommand,
			)
		}
	}
	for i, required := range v040RequiredPassingSteps {
		if i >= len(summary.Steps) {
			return fmt.Errorf(
				"passing v0.4.0 summary missing required step %q",
				required,
			)
		}
		if summary.Steps[i].Name != required {
			return fmt.Errorf(
				"passing v0.4.0 summary required step %02d = %q, want %q",
				i+1,
				summary.Steps[i].Name,
				required,
			)
		}
		expectedLog := expectedV040RequiredStepLog(i+1, required)
		if filepath.ToSlash(summary.Steps[i].Log) != expectedLog {
			return fmt.Errorf(
				"passing v0.4.0 summary required step %q log = %q, want %q",
				required,
				summary.Steps[i].Log,
				expectedLog,
			)
		}
	}
	return nil
}

func expectedV040RequiredStepLog(index int, name string) string {
	return fmt.Sprintf("logs/%02d-%s.log", index, v040StepLogSlug(name))
}

func v040StepLogSlug(name string) string {
	slug := strings.ToLower(name)
	slug = strings.NewReplacer(" ", "-", "/", "-", ".", "-").Replace(slug)
	return strings.Trim(slug, "-")
}

func expectedV040RequiredStepCommand(name, summaryReportDir string) (string, bool) {
	artifactPath := func(path string) string {
		reportDir := strings.TrimRight(filepath.ToSlash(summaryReportDir), "/")
		return reportDir + "/artifacts/" + path
	}
	switch name {
	case "readiness preflight":
		return fmt.Sprintf(
			("go run ./tools/cmd/repo validate-v0-4-readiness --expected-version " +
				"v0.4.0 --features %s --targets %s --manifest docs/generated/" +
				"manifest.json --scope-decisions docs/release/v0_4/data/v0_4_0_scope_" +
				"decisions.json"),
			artifactPath("features.json"),
			artifactPath("targets.json"),
		), true
	case "version parity":
		return "check_versions", true
	case "readiness validator tests":
		return ("go test ./tools/internal/repocmd/validate-v0-4-readiness ./tools/cmd/" +
			"validate-v0-4-completion-audit -count=1"), true
	case "docs verification":
		return "go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json", true
	case "techempower report schemas":
		return "check_techempower_reports", true
	case "compiler cli tools baseline":
		return "check_go_test_packages", true
	case "memory production linux x64 smoke":
		return "run_memory_production_smoke", true
	case "validate memory production":
		return fmt.Sprintf(
			"go run ./tools/cmd/repo validate-memory-production --report %s",
			artifactPath("memory-production-linux-x64.json"),
		), true
	case "parallel production linux x64 smoke":
		return "run_parallel_production_smoke", true
	case "validate parallel production":
		return fmt.Sprintf(
			"go run ./tools/cmd/repo validate-parallel-production --report %s",
			artifactPath("parallel-production-linux-x64.json"),
		), true
	case "compiler production linux x64 smoke":
		return "run_compiler_production_smoke", true
	case "validate compiler production":
		return fmt.Sprintf(
			"go run ./tools/cmd/repo validate-compiler-production --report %s",
			artifactPath("compiler-production-linux-x64.json"),
		), true
	case "linux host smoke":
		return "run_linux_host_smoke", true
	case "distributed actors linux x64 smoke":
		return "run_distributed_actor_smoke", true
	case "validate distributed actor runtime":
		return fmt.Sprintf(
			"go run ./tools/cmd/repo validate-distributed-actor-runtime --report %s",
			artifactPath("distributed-actors-linux-x64.json"),
		), true
	case "native ui linux x64 smoke":
		return "run_native_ui_smoke", true
	case "validate native ui runtime":
		return fmt.Sprintf(
			"go run ./tools/cmd/repo validate-native-ui-runtime --report %s",
			artifactPath("native-ui-linux-x64.json"),
		), true
	case "readiness final":
		return "check_readiness_final", true
	case "completion audit validation":
		return ("go run ./tools/cmd/repo validate-v0-4-completion-audit --audit docs/" +
			"release/v0_4/v0_4_0_completion_audit.md --expected-status achieved"), true
	case "release state":
		return "check_release_state", true
	case "security review signoff":
		return "check_security_review_signoff", true
	case "security review detached hash":
		return "write_security_review_hash", true
	case "diff check":
		return "git diff --check", true
	default:
		return "", false
	}
}

func v040RequiredStepCommandMatches(name, got, expected string) bool {
	if got == expected {
		return true
	}
	return name == "readiness preflight" &&
		strings.HasPrefix(got, expected+" --runtime-report ")
}

func validateV040ReleaseArtifacts(summary releaseGateSummary, reportDir string) error {
	manifestPath := filepath.Join(reportDir, "artifact-hashes.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf(
				"passing v0.4.0 summary missing artifact hash manifest %s",
				manifestPath,
			)
		}
		return err
	}
	var manifest releaseArtifactHashesManifest
	if err := decodeStrictJSON(raw, &manifest); err != nil {
		return fmt.Errorf("artifact-hashes.json is invalid: %w", err)
	}
	if manifest.Schema != releaseArtifactHashesSchema {
		return fmt.Errorf(
			"artifact-hashes.json schema = %q, want %q",
			manifest.Schema,
			releaseArtifactHashesSchema,
		)
	}
	if manifest.Root != "." {
		return fmt.Errorf("artifact-hashes.json root = %q, want %q", manifest.Root, ".")
	}
	artifacts := make(map[string]releaseHashArtifact, len(manifest.Artifacts))
	lastPath := ""
	for _, artifact := range manifest.Artifacts {
		path := filepath.ToSlash(artifact.Path)
		if path == "" || filepath.IsAbs(artifact.Path) || strings.Contains(path, "..") {
			return fmt.Errorf(
				"unsafe artifact path %q in artifact-hashes.json",
				artifact.Path,
			)
		}
		if _, ok := artifacts[path]; ok {
			return fmt.Errorf(
				"duplicate artifact path %q in artifact-hashes.json",
				path,
			)
		}
		if lastPath != "" && path < lastPath {
			return fmt.Errorf(
				"artifact-hashes.json artifacts must be sorted by path: %s appears before %s",
				path,
				lastPath,
			)
		}
		if err := validateReleaseHashArtifactMetadata(artifact, path); err != nil {
			return err
		}
		lastPath = path
		artifacts[path] = artifact
	}
	for _, required := range v040RequiredArtifacts {
		artifact, ok := artifacts[required.Path]
		if !ok {
			return fmt.Errorf(
				"passing v0.4.0 summary missing required artifact %s in artifact-hashes.json",
				required.Path,
			)
		}
		if required.Schema != "" && artifact.Schema != required.Schema {
			return fmt.Errorf(
				"artifact %s schema = %q, want %q",
				required.Path,
				artifact.Schema,
				required.Schema,
			)
		}
	}
	for _, step := range summary.Steps {
		log := filepath.ToSlash(step.Log)
		if _, ok := artifacts[log]; !ok {
			return fmt.Errorf(
				"passing v0.4.0 summary missing step log %s in artifact-hashes.json",
				log,
			)
		}
	}
	if err := validateV040SecurityReviewDetachedHash(reportDir, artifacts); err != nil {
		return err
	}
	return nil
}

func validateV040SecurityReviewDetachedHash(
	reportDir string,
	artifacts map[string]releaseHashArtifact,
) error {
	review, ok := artifacts[v040SecurityReviewArtifactPath]
	if !ok {
		return fmt.Errorf(
			"passing v0.4.0 summary missing required artifact %s in artifact-hashes.json",
			v040SecurityReviewArtifactPath,
		)
	}
	if _, ok := artifacts[v040SecurityReviewDetachedHashPath]; !ok {
		return fmt.Errorf(
			"passing v0.4.0 summary missing required artifact %s in artifact-hashes.json",
			v040SecurityReviewDetachedHashPath,
		)
	}
	path := filepath.Join(
		reportDir,
		filepath.FromSlash(v040SecurityReviewDetachedHashPath),
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf(
				"passing v0.4.0 summary missing %s file",
				v040SecurityReviewDetachedHashPath,
			)
		}
		return err
	}
	line := strings.TrimSuffix(string(raw), "\n")
	if strings.ContainsAny(line, "\r\n") {
		return fmt.Errorf(
			"%s must contain exactly one detached hash line",
			v040SecurityReviewDetachedHashPath,
		)
	}
	expected := review.SHA256 + "  " + v040SecurityReviewArtifactPath
	if line != expected {
		return fmt.Errorf(
			"%s = %q, want %q",
			v040SecurityReviewDetachedHashPath,
			line,
			expected,
		)
	}
	return nil
}

func validateReleaseHashArtifactMetadata(
	artifact releaseHashArtifact,
	path string,
) error {
	if artifact.Size < 0 {
		return fmt.Errorf("artifact %s has negative size", path)
	}
	if !strings.HasPrefix(artifact.SHA256, "sha256:") {
		return fmt.Errorf(
			"artifact %s has invalid sha256 format %q",
			path,
			artifact.SHA256,
		)
	}
	hexPart := strings.TrimPrefix(artifact.SHA256, "sha256:")
	if len(hexPart) != 64 {
		return fmt.Errorf("artifact %s sha256 must contain 64 hex chars", path)
	}
	for _, ch := range hexPart {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return fmt.Errorf("artifact %s sha256 has non-hex characters", path)
		}
	}
	return nil
}

func decodeStrictJSON(raw []byte, out any) error {
	dec := strictjson.NewDecoder(raw, strictjson.DefaultLimits())
	if err := dec.Decode(out); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("summary must contain a single JSON document")
	}
	return nil
}

func validateReleaseGateStep(
	step releaseGateStep,
	reportDir string,
	expectedIndex int,
) error {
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

// Main runs this tool with the selected command arguments.
func Main() { main() }

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/tools/internal/ramvalidate"
)

const ramFuzzOracleSchema = "tetra.ram-contract-fuzz-oracle.v1"

var requiredRAMFuzzMutations = map[string]string{
	"mutated_proof_id":        "validate-ram-contract-report",
	"mutated_proof_hash":      "validate-ram-contract-report",
	"placement_drift":         "validate-ram-contract-report",
	"widened_grade":           "validate-memory-grade-report",
	"missing_blocker":         "validate-heap-blockers",
	"budget_drift":            "validate-memory-grade-report",
	"git_head_drift":          "validate-ram-contract-release",
	"artifact_hash_drift":     "validate-artifact-hashes",
	"forbidden_nonclaim_text": "validate-ram-contract-report",
}

type ramFuzzOracleReport struct {
	SchemaVersion string                     `json:"schema_version"`
	Observations  []ramFuzzOracleObservation `json:"observations"`
	Summary       struct {
		Mutations int `json:"mutations"`
		Rejected  int `json:"rejected"`
	} `json:"summary"`
	NonClaims   []string `json:"non_claims"`
	GitHead     string   `json:"git_head,omitempty"`
	GeneratedAt string   `json:"generated_at"`
}

type ramFuzzOracleObservation struct {
	Mutation     string `json:"mutation"`
	Rejected     bool   `json:"rejected"`
	Validator    string `json:"validator"`
	ArtifactPath string `json:"artifact_path"`
	Reason       string `json:"reason"`
}

type ramFuzzShortSummary struct {
	SchemaVersion string                       `json:"schema_version"`
	Status        string                       `json:"status"`
	Artifacts     map[string]string            `json:"artifacts"`
	Commands      []ramFuzzShortSummaryCommand `json:"commands"`
	NonClaims     []string                     `json:"non_claims,omitempty"`
}

type ramFuzzShortSummaryCommand struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	Status  string `json:"status"`
}

type ramFuzzArtifactHashManifest struct {
	Schema    string                  `json:"schema"`
	Root      string                  `json:"root"`
	Artifacts []ramFuzzHashedArtifact `json:"artifacts"`
}

type ramFuzzHashedArtifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Schema string `json:"schema,omitempty"`
}

func main() {
	reportPath := flag.String("report", "", "path to tetra.ram-contract-fuzz-oracle.v1 JSON report")
	artifactDir := flag.String("artifact-dir", "", "optional RAM contract fuzz artifact directory to validate with the oracle")
	flag.Parse()
	if *reportPath == "" {
		fmt.Fprintln(os.Stderr, "error: --report is required")
		os.Exit(2)
	}
	if err := validateRAMContractFuzzOracle(*reportPath, *artifactDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func validateRAMContractFuzzOracle(path string, artifactDirs ...string) error {
	var report ramFuzzOracleReport
	if err := ramvalidate.ReadStrictJSONFile(path, &report); err != nil {
		return err
	}
	if report.SchemaVersion != ramFuzzOracleSchema {
		return fmt.Errorf("schema_version is %q, want %s", report.SchemaVersion, ramFuzzOracleSchema)
	}
	if strings.TrimSpace(report.GeneratedAt) == "" {
		return fmt.Errorf("generated_at is required")
	}
	if len(report.NonClaims) == 0 {
		return fmt.Errorf("non_claims are required")
	}
	seen := map[string]bool{}
	rejected := 0
	for _, obs := range report.Observations {
		wantValidator, ok := requiredRAMFuzzMutations[obs.Mutation]
		if !ok {
			return fmt.Errorf("unknown mutation class %s", obs.Mutation)
		}
		if seen[obs.Mutation] {
			return fmt.Errorf("duplicate mutation class %s", obs.Mutation)
		}
		seen[obs.Mutation] = true
		if !obs.Rejected {
			return fmt.Errorf("mutation %s is not rejected", obs.Mutation)
		}
		if obs.Validator != wantValidator {
			return fmt.Errorf("mutation %s validator is %q, want %q", obs.Mutation, obs.Validator, wantValidator)
		}
		if strings.TrimSpace(obs.Reason) == "" {
			return fmt.Errorf("mutation %s missing rejection reason", obs.Mutation)
		}
		if strings.TrimSpace(obs.ArtifactPath) == "" {
			return fmt.Errorf("mutation %s missing artifact_path", obs.Mutation)
		}
		if err := validateRAMFuzzRelativePath(obs.ArtifactPath); err != nil {
			return fmt.Errorf("mutation %s artifact_path: %w", obs.Mutation, err)
		}
		rejected++
	}
	for mutation := range requiredRAMFuzzMutations {
		if !seen[mutation] {
			return fmt.Errorf("missing mutation class %s", mutation)
		}
	}
	if report.Summary.Mutations != len(report.Observations) || report.Summary.Rejected != rejected {
		return fmt.Errorf("summary mismatch")
	}
	if len(artifactDirs) == 0 || strings.TrimSpace(artifactDirs[0]) == "" {
		return nil
	}
	return validateRAMContractFuzzArtifactDir(path, artifactDirs[0], report)
}

func validateRAMContractFuzzArtifactDir(reportPath string, artifactDir string, report ramFuzzOracleReport) error {
	info, err := os.Lstat(artifactDir)
	if err != nil {
		return fmt.Errorf("RAM contract fuzz artifact dir: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("RAM contract fuzz artifact dir %s must not be a symlink", artifactDir)
	}
	if !info.IsDir() {
		return fmt.Errorf("RAM contract fuzz artifact dir %s is not a directory", artifactDir)
	}
	expectedReport := filepath.Join(artifactDir, "ram-contract-fuzz-oracle.json")
	if same, err := sameCleanPath(reportPath, expectedReport); err != nil {
		return err
	} else if !same {
		return fmt.Errorf("--report must point at %s when --artifact-dir is used, got %s", expectedReport, reportPath)
	}
	for _, rel := range []string{
		"ram-contract-report.json",
		"memory-grade-report.json",
		"proof-store-summary.json",
		"validation-pipeline-coverage.json",
		"heap-blockers.json",
		"copy-blockers.json",
		"ram-contract-fuzz-oracle.json",
		"ram-contract-fuzz-summary.md",
		"summary.json",
		"artifact-hashes.json",
	} {
		if err := requireRAMFuzzArtifactFile(artifactDir, rel); err != nil {
			return err
		}
	}
	if err := validateRAMFuzzBaseArtifacts(artifactDir); err != nil {
		return err
	}
	if err := validateRAMFuzzSummary(filepath.Join(artifactDir, "summary.json")); err != nil {
		return err
	}
	if err := validateRAMFuzzArtifactHashes(filepath.Join(artifactDir, "artifact-hashes.json")); err != nil {
		return err
	}
	for _, obs := range report.Observations {
		if err := validateRAMFuzzRejectedMutation(artifactDir, report.GitHead, obs); err != nil {
			return err
		}
	}
	return nil
}

func validateRAMFuzzBaseArtifacts(reportDir string) error {
	var issues []string
	if err := ramvalidate.ValidateReportFile(filepath.Join(reportDir, "ram-contract-report.json")); err != nil {
		issues = append(issues, "ram-contract-report.json: "+err.Error())
	}
	if err := ramvalidate.ValidateGradeReportFile(filepath.Join(reportDir, "memory-grade-report.json")); err != nil {
		issues = append(issues, "memory-grade-report.json: "+err.Error())
	}
	if err := ramvalidate.ValidateProofStoreSummaryFile(filepath.Join(reportDir, "proof-store-summary.json")); err != nil {
		issues = append(issues, "proof-store-summary.json: "+err.Error())
	}
	if err := ramvalidate.ValidatePipelineCoverageFile(filepath.Join(reportDir, "validation-pipeline-coverage.json")); err != nil {
		issues = append(issues, "validation-pipeline-coverage.json: "+err.Error())
	}
	if err := ramvalidate.ValidateBlockerReportFile(filepath.Join(reportDir, "heap-blockers.json"), "heap"); err != nil {
		issues = append(issues, "heap-blockers.json: "+err.Error())
	}
	if err := ramvalidate.ValidateBlockerReportFile(filepath.Join(reportDir, "copy-blockers.json"), "copy"); err != nil {
		issues = append(issues, "copy-blockers.json: "+err.Error())
	}
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validateRAMFuzzRejectedMutation(artifactDir string, gitHead string, obs ramFuzzOracleObservation) error {
	path := filepath.Join(artifactDir, filepath.FromSlash(obs.ArtifactPath))
	var err error
	switch obs.Validator {
	case "validate-ram-contract-report":
		err = ramvalidate.ValidateReportFile(path)
	case "validate-memory-grade-report":
		err = ramvalidate.ValidateGradeReportFile(path)
	case "validate-heap-blockers":
		err = ramvalidate.ValidateBlockerReportFile(path, "heap")
	case "validate-ram-contract-release":
		err = validateRAMFuzzReleaseBundle(path, gitHead)
	case "validate-artifact-hashes":
		err = validateRAMFuzzArtifactHashes(path)
	default:
		return fmt.Errorf("mutation %s has unsupported validator %s", obs.Mutation, obs.Validator)
	}
	if err == nil {
		return fmt.Errorf("mutation %s accepted by %s", obs.Mutation, obs.Validator)
	}
	return nil
}

func validateRAMFuzzReleaseBundle(reportDir string, currentGitHead string) error {
	if err := validateRAMFuzzBaseArtifacts(reportDir); err != nil {
		return err
	}
	if err := validateRAMFuzzBundleGitHeads(reportDir, currentGitHead); err != nil {
		return err
	}
	return validateRAMFuzzArtifactHashes(filepath.Join(reportDir, "artifact-hashes.json"))
}

func validateRAMFuzzBundleGitHeads(reportDir string, currentGitHead string) error {
	currentGitHead = strings.TrimSpace(currentGitHead)
	if currentGitHead == "" {
		return fmt.Errorf("current git head is required for release bundle validation")
	}
	check := func(label string, gitHead string) error {
		if gitHead != currentGitHead {
			return fmt.Errorf("%s git_head %s does not match current git head %s", label, gitHead, currentGitHead)
		}
		return nil
	}
	var ramReport ramvalidate.Report
	if err := ramvalidate.ReadStrictJSONFile(filepath.Join(reportDir, "ram-contract-report.json"), &ramReport); err != nil {
		return err
	}
	if err := check("ram-contract-report", ramReport.GitHead); err != nil {
		return err
	}
	var gradeReport ramvalidate.GradeReport
	if err := ramvalidate.ReadStrictJSONFile(filepath.Join(reportDir, "memory-grade-report.json"), &gradeReport); err != nil {
		return err
	}
	if err := check("memory-grade-report", gradeReport.GitHead); err != nil {
		return err
	}
	var proofStore ramvalidate.ProofStoreSummary
	if err := ramvalidate.ReadStrictJSONFile(filepath.Join(reportDir, "proof-store-summary.json"), &proofStore); err != nil {
		return err
	}
	if err := check("proof-store-summary", proofStore.GitHead); err != nil {
		return err
	}
	var pipeline ramvalidate.PipelineCoverageReport
	if err := ramvalidate.ReadStrictJSONFile(filepath.Join(reportDir, "validation-pipeline-coverage.json"), &pipeline); err != nil {
		return err
	}
	if err := check("validation-pipeline-coverage", pipeline.GitHead); err != nil {
		return err
	}
	for _, blocker := range []struct {
		file  string
		label string
	}{
		{file: "heap-blockers.json", label: "heap-blockers"},
		{file: "copy-blockers.json", label: "copy-blockers"},
	} {
		var report ramvalidate.BlockerReport
		if err := ramvalidate.ReadStrictJSONFile(filepath.Join(reportDir, blocker.file), &report); err != nil {
			return err
		}
		if err := check(blocker.label, report.GitHead); err != nil {
			return err
		}
	}
	return nil
}

func validateRAMFuzzSummary(path string) error {
	var summary ramFuzzShortSummary
	if err := ramvalidate.ReadStrictJSONFile(path, &summary); err != nil {
		return err
	}
	if summary.SchemaVersion != "tetra.ram-contract-fuzz-short.summary.v1" {
		return fmt.Errorf("summary.json schema_version = %q, want tetra.ram-contract-fuzz-short.summary.v1", summary.SchemaVersion)
	}
	if summary.Status != "pass" {
		return fmt.Errorf("summary.json status = %q, want pass", summary.Status)
	}
	for key, want := range map[string]string{
		"artifact_hashes": "artifact-hashes.json",
		"oracle_report":   "ram-contract-fuzz-oracle.json",
		"summary_md":      "ram-contract-fuzz-summary.md",
		"summary_json":    "summary.json",
	} {
		if got := summary.Artifacts[key]; got != want {
			return fmt.Errorf("summary.json artifact %s = %q, want %q", key, got, want)
		}
		if err := validateRAMFuzzRelativePath(want); err != nil {
			return fmt.Errorf("summary.json artifact %s: %w", key, err)
		}
	}
	var sawRunner, sawValidator bool
	for _, command := range summary.Commands {
		if command.Status != "pass" {
			return fmt.Errorf("summary.json command %s status = %q, want pass", command.Name, command.Status)
		}
		switch command.Name {
		case "ram-contract-fuzz-short":
			if strings.Contains(command.Command, "go run ./tools/cmd/ram-contract-fuzz-short") && strings.Contains(command.Command, "--report-dir") {
				sawRunner = true
			}
		case "validate-ram-contract-fuzz-oracle":
			if strings.Contains(command.Command, "go run ./tools/cmd/validate-ram-contract-fuzz-oracle") && strings.Contains(command.Command, "--report") && strings.Contains(command.Command, "--artifact-dir") {
				sawValidator = true
			}
		}
	}
	if !sawRunner {
		return fmt.Errorf("summary.json missing ram-contract-fuzz-short command provenance")
	}
	if !sawValidator {
		return fmt.Errorf("summary.json missing validate-ram-contract-fuzz-oracle command provenance")
	}
	return nil
}

func validateRAMFuzzArtifactHashes(manifestPath string) error {
	manifestPath = filepath.Clean(manifestPath)
	if err := rejectRAMFuzzSymlinkPath(manifestPath, "artifact-hashes.json"); err != nil {
		return err
	}
	var manifest ramFuzzArtifactHashManifest
	if err := ramvalidate.ReadStrictJSONFile(manifestPath, &manifest); err != nil {
		return err
	}
	if manifest.Schema != "tetra.release-artifact-hashes.v1alpha1" {
		return fmt.Errorf("artifact-hashes.json schema = %q, want tetra.release-artifact-hashes.v1alpha1", manifest.Schema)
	}
	if manifest.Root != "." {
		return fmt.Errorf("artifact-hashes.json root = %q, want .", manifest.Root)
	}
	if len(manifest.Artifacts) == 0 {
		return fmt.Errorf("artifact-hashes.json artifacts must not be empty")
	}
	root := filepath.Dir(manifestPath)
	manifestRel := filepath.ToSlash(filepath.Base(manifestPath))
	seen := map[string]bool{}
	lastPath := ""
	for _, expected := range manifest.Artifacts {
		if err := validateRAMFuzzRelativePath(expected.Path); err != nil {
			return fmt.Errorf("artifact-hashes.json artifact %s: %w", expected.Path, err)
		}
		if expected.Path == manifestRel {
			return fmt.Errorf("artifact-hashes.json must not list itself")
		}
		if lastPath != "" && expected.Path < lastPath {
			return fmt.Errorf("artifact-hashes.json artifacts must be sorted by path: %s appears before %s", expected.Path, lastPath)
		}
		lastPath = expected.Path
		if seen[expected.Path] {
			return fmt.Errorf("artifact-hashes.json duplicate artifact %s", expected.Path)
		}
		seen[expected.Path] = true
		if expected.Size < 0 {
			return fmt.Errorf("artifact-hashes.json artifact %s has negative size", expected.Path)
		}
		if err := validateRAMFuzzSHA256(expected.SHA256, expected.Path); err != nil {
			return err
		}
		actual, err := hashRAMFuzzArtifact(root, expected.Path)
		if err != nil {
			return err
		}
		if actual.Size != expected.Size {
			return fmt.Errorf("artifact-hashes.json size mismatch for %s: got %d want %d", expected.Path, actual.Size, expected.Size)
		}
		if actual.SHA256 != expected.SHA256 {
			return fmt.Errorf("artifact-hashes.json sha256 mismatch for %s: got %s want %s", expected.Path, actual.SHA256, expected.SHA256)
		}
		if actual.Schema != expected.Schema {
			return fmt.Errorf("artifact-hashes.json schema mismatch for %s: got %q want %q", expected.Path, actual.Schema, expected.Schema)
		}
	}
	actualPaths, err := listRAMFuzzArtifactPaths(root, manifestRel)
	if err != nil {
		return err
	}
	for _, path := range actualPaths {
		if !seen[path] {
			return fmt.Errorf("artifact-hashes.json missing listed artifact %s", path)
		}
	}
	return nil
}

func hashRAMFuzzArtifact(root string, rel string) (ramFuzzHashedArtifact, error) {
	if err := validateRAMFuzzRelativePath(rel); err != nil {
		return ramFuzzHashedArtifact{}, err
	}
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := rejectRAMFuzzSymlinkPath(path, "artifact "+rel); err != nil {
		return ramFuzzHashedArtifact{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return ramFuzzHashedArtifact{}, err
	}
	if !info.Mode().IsRegular() {
		return ramFuzzHashedArtifact{}, fmt.Errorf("artifact %s is not a regular file", rel)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ramFuzzHashedArtifact{}, err
	}
	sum := sha256.Sum256(raw)
	return ramFuzzHashedArtifact{
		Path:   filepath.ToSlash(rel),
		SHA256: "sha256:" + hex.EncodeToString(sum[:]),
		Size:   int64(len(raw)),
		Schema: detectRAMFuzzJSONSchema(raw),
	}, nil
}

func listRAMFuzzArtifactPaths(root string, manifestRel string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == manifestRel {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("artifact %s must not be a symlink", rel)
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	return paths, nil
}

func requireRAMFuzzArtifactFile(root string, rel string) error {
	if err := validateRAMFuzzRelativePath(rel); err != nil {
		return err
	}
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := rejectRAMFuzzSymlinkPath(path, rel); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("missing artifact %s: %w", rel, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("artifact %s must be a regular file", rel)
	}
	return nil
}

func validateRAMFuzzRelativePath(rel string) error {
	if strings.TrimSpace(rel) == "" {
		return fmt.Errorf("path is empty")
	}
	if filepath.IsAbs(rel) {
		return fmt.Errorf("absolute paths are not allowed")
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if clean == "." || clean != rel || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return fmt.Errorf("path must be clean and stay under artifact root")
	}
	return nil
}

func validateRAMFuzzSHA256(value string, path string) error {
	if !strings.HasPrefix(value, "sha256:") {
		return fmt.Errorf("artifact %s has invalid sha256 format %q", path, value)
	}
	hexPart := strings.TrimPrefix(value, "sha256:")
	if len(hexPart) != 64 {
		return fmt.Errorf("artifact %s sha256 must contain 64 hex chars", path)
	}
	for _, ch := range hexPart {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return fmt.Errorf("artifact %s sha256 has non-hex character %q", path, ch)
		}
	}
	return nil
}

func rejectRAMFuzzSymlinkPath(path string, label string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s must not be a symlink", label)
	}
	return nil
}

func sameCleanPath(a string, b string) (bool, error) {
	absA, err := filepath.Abs(a)
	if err != nil {
		return false, err
	}
	absB, err := filepath.Abs(b)
	if err != nil {
		return false, err
	}
	return filepath.Clean(absA) == filepath.Clean(absB), nil
}

func detectRAMFuzzJSONSchema(raw []byte) string {
	var envelope struct {
		Schema        string `json:"schema"`
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return ""
	}
	if envelope.Schema != "" {
		return envelope.Schema
	}
	return envelope.SchemaVersion
}

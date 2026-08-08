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

var requiredReleaseArtifacts = []string{
	"ram-contract-report.json",
	"memory-grade-report.json",
	"proof-store-summary.json",
	"validation-pipeline-coverage.json",
	"heap-blockers.json",
	"copy-blockers.json",
}

func main() {
	reportDir := flag.String("report-dir", "", "RAM contract release report directory")
	currentGitHead := flag.String("current-git-head", "", "optional current git HEAD to require")
	flag.Parse()
	if *reportDir == "" {
		fmt.Fprintln(os.Stderr, "error: --report-dir is required")
		os.Exit(2)
	}
	if err := validateRAMContractRelease(*reportDir, *currentGitHead); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func validateRAMContractRelease(reportDir string, currentGitHead string) error {
	var issues []string
	ramPath := filepath.Join(reportDir, "ram-contract-report.json")
	if err := ramvalidate.ValidateReportFile(ramPath); err != nil {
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
	issues = append(issues, validateReleaseGitHeads(reportDir, currentGitHead)...)
	if err := validateReleaseHashManifest(filepath.Join(reportDir, "artifact-hashes.json")); err != nil {
		issues = append(issues, "artifact-hashes.json: "+err.Error())
	}
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validateReleaseGitHeads(reportDir string, currentGitHead string) []string {
	currentGitHead = strings.TrimSpace(currentGitHead)
	if currentGitHead == "" {
		return nil
	}
	check := func(label string, gitHead string) []string {
		if gitHead != currentGitHead {
			return []string{fmt.Sprintf("%s git_head %s does not match current git head %s", label, gitHead, currentGitHead)}
		}
		return nil
	}
	var issues []string
	var ramReport ramvalidate.Report
	if err := ramvalidate.ReadStrictJSONFile(filepath.Join(reportDir, "ram-contract-report.json"), &ramReport); err == nil {
		issues = append(issues, check("ram-contract-report", ramReport.GitHead)...)
	}
	var gradeReport ramvalidate.GradeReport
	if err := ramvalidate.ReadStrictJSONFile(filepath.Join(reportDir, "memory-grade-report.json"), &gradeReport); err == nil {
		issues = append(issues, check("memory-grade-report", gradeReport.GitHead)...)
	}
	var proofStore ramvalidate.ProofStoreSummary
	if err := ramvalidate.ReadStrictJSONFile(filepath.Join(reportDir, "proof-store-summary.json"), &proofStore); err == nil {
		issues = append(issues, check("proof-store-summary", proofStore.GitHead)...)
	}
	var pipeline ramvalidate.PipelineCoverageReport
	if err := ramvalidate.ReadStrictJSONFile(filepath.Join(reportDir, "validation-pipeline-coverage.json"), &pipeline); err == nil {
		issues = append(issues, check("validation-pipeline-coverage", pipeline.GitHead)...)
	}
	for _, blocker := range []struct {
		file  string
		label string
	}{
		{file: "heap-blockers.json", label: "heap-blockers"},
		{file: "copy-blockers.json", label: "copy-blockers"},
	} {
		var report ramvalidate.BlockerReport
		if err := ramvalidate.ReadStrictJSONFile(filepath.Join(reportDir, blocker.file), &report); err == nil {
			issues = append(issues, check(blocker.label, report.GitHead)...)
		}
	}
	return issues
}

func validateReleaseHashManifest(path string) error {
	var manifest struct {
		Schema    string `json:"schema"`
		Root      string `json:"root"`
		Artifacts []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
			Size   int64  `json:"size"`
			Schema string `json:"schema,omitempty"`
		} `json:"artifacts"`
	}
	if err := ramvalidate.ReadStrictJSONFile(path, &manifest); err != nil {
		return err
	}
	if manifest.Schema != "tetra.release-artifact-hashes.v1alpha1" {
		return fmt.Errorf("schema is %q, want tetra.release-artifact-hashes.v1alpha1", manifest.Schema)
	}
	if manifest.Root != "." {
		return fmt.Errorf("root is %q, want .", manifest.Root)
	}
	root := filepath.Join(filepath.Dir(path), filepath.FromSlash(manifest.Root))
	seen := map[string]struct {
		SHA256 string
		Size   int64
		Schema string
	}{}
	lastPath := ""
	for _, artifact := range manifest.Artifacts {
		if err := validateReleaseArtifactPath(artifact.Path); err != nil {
			return fmt.Errorf("invalid artifact path %q: %w", artifact.Path, err)
		}
		if lastPath != "" && artifact.Path < lastPath {
			return fmt.Errorf("artifacts must be sorted by path: %s appears before %s", artifact.Path, lastPath)
		}
		lastPath = artifact.Path
		if _, ok := seen[artifact.Path]; ok {
			return fmt.Errorf("duplicate artifact path %s", artifact.Path)
		}
		if err := validateReleaseSHA256(artifact.SHA256, artifact.Path); err != nil {
			return err
		}
		seen[artifact.Path] = struct {
			SHA256 string
			Size   int64
			Schema string
		}{SHA256: artifact.SHA256, Size: artifact.Size, Schema: artifact.Schema}
	}
	for _, required := range requiredReleaseArtifacts {
		if _, ok := seen[required]; !ok {
			return fmt.Errorf("missing hash entry for %s", required)
		}
	}
	for rel, expected := range seen {
		actual, err := hashReleaseArtifact(root, rel)
		if err != nil {
			return fmt.Errorf("hash artifact %s: %w", rel, err)
		}
		if actual.Size != expected.Size {
			return fmt.Errorf("size mismatch for %s: got %d want %d", rel, actual.Size, expected.Size)
		}
		if actual.SHA256 != expected.SHA256 {
			return fmt.Errorf("sha256 mismatch for %s: got %s want %s", rel, actual.SHA256, expected.SHA256)
		}
		if actual.Schema != expected.Schema {
			return fmt.Errorf("schema mismatch for %s: got %q want %q", rel, actual.Schema, expected.Schema)
		}
	}
	actualPaths, err := listReleaseArtifactPaths(root)
	if err != nil {
		return err
	}
	for _, rel := range actualPaths {
		if _, ok := seen[rel]; !ok {
			return fmt.Errorf("unlisted artifact %s", rel)
		}
	}
	return nil
}

func validateReleaseArtifactPath(rel string) error {
	if strings.TrimSpace(rel) == "" {
		return fmt.Errorf("path is empty")
	}
	if filepath.IsAbs(rel) {
		return fmt.Errorf("absolute paths are not allowed")
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if clean == "." || clean != rel || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return fmt.Errorf("path must be clean and stay under report root")
	}
	return nil
}

func validateReleaseSHA256(value string, path string) error {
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

type releaseHashArtifact struct {
	SHA256 string
	Size   int64
	Schema string
}

func hashReleaseArtifact(root string, rel string) (releaseHashArtifact, error) {
	if err := validateReleaseArtifactPath(rel); err != nil {
		return releaseHashArtifact{}, err
	}
	path := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(path)
	if err != nil {
		return releaseHashArtifact{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return releaseHashArtifact{}, fmt.Errorf("symlink artifact is not allowed")
	}
	if !info.Mode().IsRegular() {
		return releaseHashArtifact{}, fmt.Errorf("artifact is not a regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return releaseHashArtifact{}, err
	}
	sum := sha256.Sum256(raw)
	return releaseHashArtifact{
		SHA256: "sha256:" + hex.EncodeToString(sum[:]),
		Size:   int64(len(raw)),
		Schema: detectReleaseArtifactSchema(raw),
	}, nil
}

func detectReleaseArtifactSchema(raw []byte) string {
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

func listReleaseArtifactPaths(root string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink artifact %s is not allowed", path)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "artifact-hashes.json" {
			return nil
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

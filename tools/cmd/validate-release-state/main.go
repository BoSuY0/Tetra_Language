package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	var format string
	var repoRoot string
	var reportDir string
	var expectedVersion string
	flag.StringVar(&format, "format", "text", "output format: text or json")
	flag.StringVar(&repoRoot, "repo", ".", "repository root")
	flag.StringVar(&reportDir, "report-dir", "", "current release gate report directory")
	flag.StringVar(
		&expectedVersion,
		"expected-version",
		defaultExpectedVersion,
		"expected version boundary for release-state validation",
	)
	flag.Parse()

	repoRoot = filepath.Clean(repoRoot)
	readFile := func(path string) ([]byte, error) {
		localPath := filepath.FromSlash(path)
		if filepath.IsAbs(localPath) {
			return os.ReadFile(localPath)
		}
		return os.ReadFile(filepath.Join(repoRoot, localPath))
	}
	statFile := func(path string) (fileInfo, error) {
		return os.Stat(filepath.Join(repoRoot, filepath.FromSlash(path)))
	}
	branch, branchErr := commandOutput(repoRoot, "git", "branch", "--show-current")
	gitHead, gitHeadErr := commandOutput(repoRoot, "git", "rev-parse", "--short", "HEAD")
	version, versionErr := commandOutput(repoRoot, "./tetra", "version")
	statusRaw, statusErr := commandOutput(repoRoot, "git", "status", "--porcelain")
	freshness := []freshnessCheck{
		checkGeneratedManifestFreshness(repoRoot),
		checkArtifactHashManifest(repoRoot, reportDir),
		checkSmokeEvidenceFreshness(repoRoot, reportDir),
	}

	inputs := releaseStateInputs{
		Branch:          strings.TrimSpace(branch),
		Version:         strings.TrimSpace(version),
		ExpectedVersion: strings.TrimSpace(expectedVersion),
		ReportDir:       reportDir,
		GitHead:         strings.TrimSpace(gitHead),
		GitStatus:       parseGitStatus(statusRaw),
		ReadFile:        readFile,
		StatFile:        statFile,
		Freshness:       freshness,
	}
	report := buildReleaseStateReport(inputs)
	if branchErr != nil {
		report.Issues = append(report.Issues, fmt.Sprintf("git branch failed: %v", branchErr))
	}
	if gitHeadErr != nil {
		report.Issues = append(
			report.Issues,
			fmt.Sprintf("git rev-parse HEAD failed: %v", gitHeadErr),
		)
	}
	if versionErr != nil {
		report.Issues = append(report.Issues, fmt.Sprintf("./tetra version failed: %v", versionErr))
	}
	if statusErr != nil {
		report.Issues = append(report.Issues, fmt.Sprintf("git status failed: %v", statusErr))
	}
	report.Status = statusFromIssues(report.Issues)

	switch format {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "text", "":
		fmt.Print(formatTextReport(report))
	default:
		fmt.Fprintf(os.Stderr, "unsupported --format %q\n", format)
		os.Exit(2)
	}
	if report.Status != "pass" {
		os.Exit(1)
	}
}

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tetra_language/internal/strictjson"
)

const (
	wantTag                = "v3.3.0"
	wantCommit             = "07161ccc84242a5571f14d33504fc0b4b84da0b2"
	wantSpecSHA            = "dec9ef6470969006d80c60c59f0ae610ef270095093970c12388b0f1c289eee6"
	wantSchemaSHA          = "892d3b3f38ea579e1e9df71bb282d8b0aab538aac2f6eccdc916b48325108791"
	wantFixtureManifestSHA = "033a105038a1cac9971a62e3477b9460bb8cc3336d06ca9eab0d0e2a13a405cc"
)

type result struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	Status  string `json:"status"`
}

type evidence struct {
	SpecTag               string   `json:"spec_tag"`
	SpecCommit            string   `json:"spec_commit"`
	SpecSHA256            string   `json:"spec_sha256"`
	SchemaSHA256          string   `json:"fixtures_schema_sha256"`
	FixtureManifestSHA256 string   `json:"fixtures_manifest_sha256"`
	RepoHEAD              string   `json:"repo_head"`
	EncodeFixtures        int      `json:"encode_fixtures"`
	DecodeFixtures        int      `json:"decode_fixtures"`
	Claim                 string   `json:"claim"`
	Results               []result `json:"results"`
	Migration             struct {
		HistoricalFixtureCount     int    `json:"historical_fixture_count"`
		Status                     string `json:"status"`
		HistoricalReportsRewritten bool   `json:"historical_reports_rewritten"`
	} `json:"migration"`
	ResidualRisks []string `json:"residual_risks"`
}

func main() {
	reportPath := flag.String("report", "reports/toon-v33-conformance/report.json", "evidence report")
	repo := flag.String("repo", ".", "repository root")
	flag.Parse()
	if err := validate(*repo, *reportPath); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("OK TOON v3.3 conformance evidence")
}

func validate(repo, reportPath string) error {
	raw, err := os.ReadFile(filepath.Join(repo, reportPath))
	if err != nil {
		return err
	}
	var report evidence
	if err := strictjson.Decode(raw, &report, strictjson.DefaultLimits()); err != nil {
		return err
	}
	if report.SpecTag != wantTag || report.SpecCommit != wantCommit {
		return fmt.Errorf("TOON spec provenance mismatch")
	}
	if report.SpecSHA256 != wantSpecSHA || report.SchemaSHA256 != wantSchemaSHA ||
		report.FixtureManifestSHA256 != wantFixtureManifestSHA {
		return fmt.Errorf("recorded fixture checksums mismatch")
	}
	for path, want := range map[string]string{
		"internal/toon/testdata/upstream/v3.3.0/SPEC.md":              wantSpecSHA,
		"internal/toon/testdata/upstream/v3.3.0/fixtures.schema.json": wantSchemaSHA,
		"internal/toon/testdata/upstream/v3.3.0/FIXTURES.sha256":      wantFixtureManifestSHA,
	} {
		got, err := fileSHA(filepath.Join(repo, path))
		if err != nil || got != want {
			return fmt.Errorf("vendored checksum mismatch for %s", path)
		}
	}
	if err := verifyFixtureManifest(repo); err != nil {
		return err
	}
	if report.EncodeFixtures != 153 || report.DecodeFixtures != 236 {
		return fmt.Errorf("fixture count mismatch")
	}
	if report.Claim == "toon-v3.3.0-conformant" {
		ancestorCommand := exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", report.RepoHEAD, "HEAD")
		if err := ancestorCommand.Run(); err != nil {
			return fmt.Errorf("evidence implementation commit is not an ancestor of HEAD")
		}
		evidenceDir := filepath.ToSlash(filepath.Dir(reportPath))
		committedDiffCommand := exec.Command("git", "-C", repo, "diff", "--name-only", report.RepoHEAD+"..HEAD")
		committedDiff, err := committedDiffCommand.Output()
		if err != nil || pathsOutsideEvidence(committedDiff, evidenceDir) {
			return fmt.Errorf("commits after the implementation commit must be evidence-only")
		}
		statusCommand := exec.Command("git", "-C", repo, "status", "--porcelain", "--untracked-files=all")
		status, err := statusCommand.Output()
		if err != nil || dirtyOutsideAllowedPaths(status, evidenceDir) {
			return fmt.Errorf("same-commit conformance claim requires a clean implementation tree")
		}
		return validateClaimResults(report.Results)
	}
	return nil
}

func pathsOutsideEvidence(paths []byte, evidenceDir string) bool {
	evidenceDir = strings.TrimSuffix(evidenceDir, "/") + "/"
	for _, path := range strings.Split(strings.TrimSpace(string(paths)), "\n") {
		if path != "" && !strings.HasPrefix(filepath.ToSlash(path), evidenceDir) {
			return true
		}
	}
	return false
}

func dirtyOutsideAllowedPaths(status []byte, evidenceDir string) bool {
	for _, line := range strings.Split(strings.TrimSpace(string(status)), "\n") {
		if line == "" {
			continue
		}
		path := strings.TrimSpace(line[2:])
		if arrow := strings.LastIndex(path, " -> "); arrow >= 0 {
			path = path[arrow+4:]
		}
		path = filepath.ToSlash(path)
		if pathsOutsideEvidence([]byte(path), evidenceDir) && !strings.HasPrefix(path, "dumps/") {
			return true
		}
	}
	return false
}

func validateClaimResults(results []result) error {
	required := map[string]bool{
		"upstream-fixtures": false,
		"configured-limits": false,
		"json-differential": false,
		"fuzz-toon":         false,
		"fuzz-json":         false,
		"ci-relative-temp":  false,
		"ci-absolute-temp":  false,
		"module-compile":    false,
	}
	for _, item := range results {
		if _, exists := required[item.Name]; exists && item.Status == "pass" && item.Command != "" {
			required[item.Name] = true
		}
	}
	for name, passed := range required {
		if !passed {
			return fmt.Errorf("conformance claim lacks passing result %s", name)
		}
	}
	return nil
}

func verifyFixtureManifest(repo string) error {
	base := filepath.Join(repo, "internal", "toon", "testdata", "upstream", "v3.3.0")
	raw, err := os.ReadFile(filepath.Join(base, "FIXTURES.sha256"))
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		parts := strings.SplitN(line, "  ", 2)
		if len(parts) != 2 || !strings.HasPrefix(parts[1], "fixtures/") {
			return fmt.Errorf("invalid fixture checksum manifest line")
		}
		got, err := fileSHA(filepath.Join(base, filepath.FromSlash(parts[1])))
		if err != nil || got != parts[0] {
			return fmt.Errorf("fixture checksum mismatch for %s", parts[1])
		}
	}
	return nil
}

func fileSHA(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:]), nil
}

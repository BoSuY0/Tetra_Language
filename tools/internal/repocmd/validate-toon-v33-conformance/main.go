package command

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	Name       string `json:"name"`
	Command    string `json:"command"`
	Status     string `json:"status"`
	Log        string `json:"log,omitempty"`
	LogSHA256  string `json:"log_sha256,omitempty"`
	ExitCode   int    `json:"exit_code,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
}

type migrationEvidence struct {
	HistoricalFixtureCount     int    `json:"historical_fixture_count"`
	Status                     string `json:"status"`
	HistoricalReportsRewritten bool   `json:"historical_reports_rewritten"`
}

type evidence struct {
	EvidenceVersion       int                `json:"evidence_version,omitempty"`
	SpecTag               string             `json:"spec_tag"`
	SpecCommit            string             `json:"spec_commit"`
	SpecSHA256            string             `json:"spec_sha256"`
	SchemaSHA256          string             `json:"fixtures_schema_sha256"`
	FixtureManifestSHA256 string             `json:"fixtures_manifest_sha256"`
	RepoHEAD              string             `json:"repo_head"`
	EncodeFixtures        int                `json:"encode_fixtures"`
	DecodeFixtures        int                `json:"decode_fixtures"`
	Claim                 string             `json:"claim"`
	Source                string             `json:"source,omitempty"`
	Profile               string             `json:"profile,omitempty"`
	GoVersion             string             `json:"go_version,omitempty"`
	RunnerOS              string             `json:"runner_os,omitempty"`
	RunnerArch            string             `json:"runner_arch,omitempty"`
	GitHubRunID           string             `json:"github_run_id,omitempty"`
	Results               []result           `json:"results"`
	Migration             *migrationEvidence `json:"migration,omitempty"`
	ResidualRisks         []string           `json:"residual_risks,omitempty"`
}

func main() {
	reportPath := flag.String("report", "reports/toon-v33-conformance/report.json", "evidence report")
	repo := flag.String("repo", ".", "repository root")
	mode := flag.String("mode", "historical", "historical or live")
	write := flag.Bool("write-live", false, "write live evidence from results JSONL before validation")
	resultsPath := flag.String("results", "", "live results JSONL")
	currentHEAD := flag.String("current-git-head", "", "exact checkout or tag SHA for live evidence")
	source := flag.String("source", "local", "evidence source")
	profile := flag.String("profile", "", "assurance profile")
	githubRunID := flag.String("github-run-id", "", "GitHub Actions run id")
	flag.Parse()

	var err error
	if *write {
		err = writeLive(*repo, *reportPath, *resultsPath, *currentHEAD, *source, *profile, *githubRunID)
	} else if *mode == "historical" {
		err = validateHistorical(*repo, *reportPath)
	} else if *mode == "live" {
		err = validateLive(*repo, *reportPath, *currentHEAD)
	} else {
		err = fmt.Errorf("unsupported evidence mode %q", *mode)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("OK TOON v3.3 conformance evidence")
}

func validateHistorical(repo, reportPath string) error {
	report, _, err := readEvidence(repo, reportPath)
	if err != nil {
		return err
	}
	if err := validatePinnedContract(repo, report); err != nil {
		return err
	}
	if report.Claim != "toon-v3.3.0-conformant" {
		return fmt.Errorf("historical evidence has unexpected claim %q", report.Claim)
	}
	if report.RepoHEAD == "" {
		return fmt.Errorf("historical evidence lacks implementation commit")
	}
	command := exec.Command("git", "-C", repo, "merge-base", "--is-ancestor", report.RepoHEAD, "HEAD")
	if err := command.Run(); err != nil {
		return fmt.Errorf("historical implementation commit is not an ancestor of HEAD")
	}
	return validateClaimResults(report.Results)
}

func validateLive(repo, reportPath, currentHEAD string) error {
	report, resolvedReport, err := readEvidence(repo, reportPath)
	if err != nil {
		return err
	}
	if err := validatePinnedContract(repo, report); err != nil {
		return err
	}
	if report.EvidenceVersion != 2 || report.Claim != "toon-v3.3.0-assurance" {
		return fmt.Errorf("invalid live assurance identity")
	}
	if !fullSHA(currentHEAD) || report.RepoHEAD != currentHEAD {
		return fmt.Errorf(
			"live evidence repo_head %q does not equal checkout SHA %q",
			report.RepoHEAD,
			currentHEAD,
		)
	}
	if report.Source == "" || report.Profile == "" || report.GoVersion == "" ||
		report.RunnerOS == "" || report.RunnerArch == "" {
		return fmt.Errorf("live evidence lacks runtime identity")
	}
	if err := validateLiveResults(report.Results); err != nil {
		return err
	}
	base := filepath.Dir(resolvedReport)
	for _, item := range report.Results {
		logPath, err := resolveArtifact(base, item.Log)
		if err != nil {
			return fmt.Errorf("result %s log: %w", item.Name, err)
		}
		if err := requireRegularArtifact(logPath); err != nil {
			return fmt.Errorf("result %s log: %w", item.Name, err)
		}
		got, err := fileSHA(logPath)
		if err != nil || got != item.LogSHA256 {
			return fmt.Errorf("result %s log checksum mismatch", item.Name)
		}
	}
	return nil
}

func writeLive(
	repo string,
	reportPath string,
	resultsPath string,
	currentHEAD string,
	source string,
	profile string,
	githubRunID string,
) error {
	if !fullSHA(currentHEAD) || resultsPath == "" || source == "" || profile == "" {
		return fmt.Errorf("live evidence write requires results, current SHA, source, and profile")
	}
	resolvedReport := resolvePath(repo, reportPath)
	resolvedResults := resolvePath(repo, resultsPath)
	if filepath.Clean(filepath.Dir(resolvedReport)) != filepath.Clean(filepath.Dir(resolvedResults)) {
		return fmt.Errorf("live report and results must share an artifact directory")
	}
	results, err := readResultLines(resolvedResults)
	if err != nil {
		return err
	}
	base := filepath.Dir(resolvedReport)
	for index := range results {
		logPath, err := resolveArtifact(base, results[index].Log)
		if err != nil {
			return fmt.Errorf("result %s log: %w", results[index].Name, err)
		}
		if err := requireRegularArtifact(logPath); err != nil {
			return fmt.Errorf("result %s log: %w", results[index].Name, err)
		}
		results[index].LogSHA256, err = fileSHA(logPath)
		if err != nil {
			return err
		}
	}
	report := evidence{
		EvidenceVersion:       2,
		SpecTag:               wantTag,
		SpecCommit:            wantCommit,
		SpecSHA256:            wantSpecSHA,
		SchemaSHA256:          wantSchemaSHA,
		FixtureManifestSHA256: wantFixtureManifestSHA,
		RepoHEAD:              currentHEAD,
		EncodeFixtures:        153,
		DecodeFixtures:        236,
		Claim:                 "toon-v3.3.0-assurance",
		Source:                source,
		Profile:               profile,
		GoVersion:             runtime.Version(),
		RunnerOS:              runtime.GOOS,
		RunnerArch:            runtime.GOARCH,
		GitHubRunID:           githubRunID,
		Results:               results,
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := writeAtomic(resolvedReport, raw); err != nil {
		return err
	}
	return validateLive(repo, reportPath, currentHEAD)
}

func validatePinnedContract(repo string, report evidence) error {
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
	return nil
}

func liveRequiredResults() []string {
	return []string{
		"strict-json-tests",
		"toon-tests",
		"json-runtime-tests",
		"integration-tests",
		"fuzz-strict-json",
		"fuzz-json-view",
		"fuzz-toon-decode",
		"fuzz-toon-ordered",
		"fuzz-json-string",
	}
}

func validateLiveResults(results []result) error {
	required := make(map[string]bool, len(liveRequiredResults()))
	for _, name := range liveRequiredResults() {
		required[name] = false
	}
	seen := map[string]bool{}
	for _, item := range results {
		if seen[item.Name] {
			return fmt.Errorf("duplicate live result %s", item.Name)
		}
		seen[item.Name] = true
		if _, ok := required[item.Name]; !ok {
			return fmt.Errorf("unexpected live result %s", item.Name)
		}
		if item.Status != "pass" || item.Command == "" || item.Log == "" || item.LogSHA256 == "" {
			return fmt.Errorf("live result %s is incomplete or not passing", item.Name)
		}
		required[item.Name] = true
	}
	for name, passed := range required {
		if !passed {
			return fmt.Errorf("live evidence lacks passing result %s", name)
		}
	}
	return nil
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
	seen := map[string]bool{}
	for _, item := range results {
		if seen[item.Name] {
			return fmt.Errorf("duplicate historical result %s", item.Name)
		}
		seen[item.Name] = true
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

func readEvidence(repo, reportPath string) (evidence, string, error) {
	resolved := resolvePath(repo, reportPath)
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return evidence{}, resolved, err
	}
	var report evidence
	if err := strictjson.Decode(raw, &report, strictjson.DefaultLimits()); err != nil {
		return evidence{}, resolved, err
	}
	return report, resolved, nil
}

func readResultLines(path string) ([]result, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 16<<20)
	var results []result
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var item result
		if err := strictjson.Decode(line, &item, strictjson.DefaultLimits()); err != nil {
			return nil, err
		}
		results = append(results, item)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func resolvePath(repo, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(repo, path)
}

func resolveArtifact(base, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) {
		return "", fmt.Errorf("artifact path must be relative")
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("artifact path escapes report directory")
	}
	return filepath.Join(base, clean), nil
}

func requireRegularArtifact(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("artifact must be a regular non-symlink file")
	}
	return nil
}

func fullSHA(value string) bool {
	if len(value) != 40 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func writeAtomic(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".assurance-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err = temp.Write(raw); err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	err = dir.Sync()
	if closeErr := dir.Close(); err == nil {
		err = closeErr
	}
	return err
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

// Main runs this tool with the selected command arguments.
func Main() { main() }

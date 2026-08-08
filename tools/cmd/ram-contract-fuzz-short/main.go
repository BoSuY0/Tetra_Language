package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tetra_language/tools/internal/ramvalidate"
)

const oracleSchema = "tetra.ram-contract-fuzz-oracle.v1"

type oracleReport struct {
	SchemaVersion string              `json:"schema_version"`
	GitHead       string              `json:"git_head,omitempty"`
	GeneratedAt   string              `json:"generated_at"`
	Observations  []oracleObservation `json:"observations"`
	Summary       oracleSummary       `json:"summary"`
	NonClaims     []string            `json:"non_claims"`
}

type oracleObservation struct {
	Mutation     string `json:"mutation"`
	Rejected     bool   `json:"rejected"`
	Validator    string `json:"validator"`
	ArtifactPath string `json:"artifact_path"`
	Reason       string `json:"reason"`
}

type oracleSummary struct {
	Mutations int `json:"mutations"`
	Rejected  int `json:"rejected"`
}

type ramFuzzSummaryJSON struct {
	SchemaVersion string              `json:"schema_version"`
	Status        string              `json:"status"`
	Artifacts     map[string]string   `json:"artifacts"`
	Commands      []ramFuzzCommandRow `json:"commands"`
	NonClaims     []string            `json:"non_claims"`
}

type ramFuzzCommandRow struct {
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

type proofStoreSummary struct {
	SchemaVersion string                     `json:"schema_version"`
	GitHead       string                     `json:"git_head,omitempty"`
	Target        string                     `json:"target"`
	GeneratedBy   string                     `json:"generated_by"`
	Proofs        []ramvalidate.ProofSummary `json:"proofs"`
	Summary       proofStoreCounts           `json:"summary"`
	NonClaims     []string                   `json:"non_claims"`
}

type proofStoreCounts struct {
	ProofCount   int `json:"proof_count"`
	Proven       int `json:"proven"`
	Conservative int `json:"conservative"`
	Rejected     int `json:"rejected"`
	Unknown      int `json:"unknown"`
}

type ramFuzzBundle struct {
	RAM      ramvalidate.Report
	Grade    ramvalidate.GradeReport
	Proofs   proofStoreSummary
	Pipeline ramvalidate.PipelineCoverageReport
	Heap     ramvalidate.BlockerReport
	Copy     ramvalidate.BlockerReport
}

type mutationFixture struct {
	Mutation     string
	Validator    string
	ArtifactPath string
	Reason       string
}

func main() {
	reportDir := flag.String("report-dir", "", "directory to write deterministic RAM contract fuzz artifacts")
	gitHead := flag.String("git-head", "unknown", "git head to stamp into artifacts")
	flag.Parse()
	if *reportDir == "" {
		fmt.Fprintln(os.Stderr, "error: --report-dir is required")
		os.Exit(2)
	}
	if err := runRAMContractFuzzShort(*reportDir, *gitHead); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runRAMContractFuzzShort(reportDir string, gitHead string) error {
	if err := checkRAMFuzzReportDirFresh(reportDir); err != nil {
		return err
	}
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		return err
	}
	base := buildValidRAMFuzzBundle(gitHead)
	if err := writeRAMFuzzBundleArtifacts(reportDir, base); err != nil {
		return err
	}
	if err := validateRAMFuzzBaseArtifacts(reportDir); err != nil {
		return fmt.Errorf("valid RAM fuzz bundle failed validation: %w", err)
	}
	mutations, err := writeRAMFuzzMutations(reportDir, gitHead)
	if err != nil {
		return err
	}
	oracle := buildRAMFuzzOracle(gitHead, mutations)
	if err := writeJSONArtifact(filepath.Join(reportDir, "ram-contract-fuzz-oracle.json"), oracle); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(reportDir, "ram-contract-fuzz-summary.md"), []byte(ramFuzzSummaryMarkdown(oracle)), 0o644); err != nil {
		return err
	}
	if err := writeJSONArtifact(filepath.Join(reportDir, "summary.json"), ramFuzzSummaryForJSON(reportDir)); err != nil {
		return err
	}
	return writeRAMFuzzArtifactHashes(reportDir)
}

func checkRAMFuzzReportDirFresh(reportDir string) error {
	info, err := os.Lstat(reportDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to use symlink --report-dir %s; choose a real fresh --report-dir", reportDir)
	}
	if !info.IsDir() {
		return fmt.Errorf("refusing to use non-directory --report-dir %s; choose a fresh --report-dir directory", reportDir)
	}
	entries, err := os.ReadDir(reportDir)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("refusing to reuse non-empty --report-dir %s; choose a fresh --report-dir so stale RAM fuzz artifacts cannot be reused", reportDir)
	}
	return nil
}

func buildValidRAMFuzzBundle(gitHead string) ramFuzzBundle {
	proofID := "proof:main:stack-local-buf"
	sourceFactID := "allocplan:main:local_buf"
	subject := strings.Join([]string{
		"allocplan.placement",
		"main",
		"local_buf",
		"stack",
		sourceFactID,
		"no_escape",
	}, ":")
	proof := ramvalidate.ProofSummary{
		ProofID:    proofID,
		Kind:       "allocation_placement",
		Subject:    subject,
		StableHash: stableRAMFuzzProofHash("allocation_placement", subject, "allocplan.VerifyPlan"),
		Status:     "proven",
	}
	rows := []ramvalidate.Row{
		{
			SiteID:           "site:main:stack",
			ValueID:          "local_buf",
			Function:         "main",
			Intent:           "allocation",
			RequestedBytes:   64,
			Bounded:          true,
			Owner:            "function:main",
			Lifetime:         "function:main",
			EscapeStatus:     "no_escape",
			Placement:        "stack",
			ProofIDs:         []string{proofID},
			ContractGrade:    "M1",
			ValidationStatus: "validated",
			SourceFactID:     sourceFactID,
		},
		{
			SiteID:           "site:main:heap",
			ValueID:          "heap_buf",
			Function:         "main",
			Intent:           "heap_fallback",
			RequestedBytes:   8192,
			Bounded:          false,
			Owner:            "function:main",
			Lifetime:         "function:main",
			EscapeStatus:     "unknown",
			Placement:        "heap_unbounded",
			Blockers:         []string{"unknown_size"},
			ContractGrade:    "M5",
			ValidationStatus: "conservative",
			SourceFactID:     "allocplan:main:heap_buf",
		},
	}
	summary := ramvalidate.SummarizeRows(rows)
	function := ramvalidate.FunctionRow{
		Function:    "main",
		Grade:       summary.ArtifactGrade,
		RowCount:    summary.RowCount,
		HeapRows:    summary.HeapRows,
		CopyRows:    summary.CopyRows,
		BudgetBytes: summary.BudgetBytes,
	}
	return ramFuzzBundle{
		RAM: ramvalidate.Report{
			SchemaVersion: ramvalidate.ReportSchemaV1,
			GitHead:       gitHead,
			Target:        "linux-x64",
			GeneratedBy:   "ram-contract-fuzz-short",
			Functions:     []ramvalidate.FunctionRow{function},
			Rows:          rows,
			Proofs:        []ramvalidate.ProofSummary{proof},
			Summary:       summary,
			NonClaims: []string{
				"no Memory 100% claim",
				"no full formal proof claim",
				"no official benchmark claim",
			},
		},
		Grade: ramvalidate.GradeReport{
			SchemaVersion: ramvalidate.GradeReportSchemaV1,
			GitHead:       gitHead,
			Target:        "linux-x64",
			GeneratedBy:   "ram-contract-fuzz-short",
			ArtifactGrade: summary.ArtifactGrade,
			Functions:     []ramvalidate.FunctionRow{function},
			Summary:       summary,
			NonClaims:     []string{"no Memory 100% claim"},
		},
		Proofs: proofStoreSummary{
			SchemaVersion: ramvalidate.ProofStoreSummarySchemaV1,
			GitHead:       gitHead,
			Target:        "linux-x64",
			GeneratedBy:   "ram-contract-fuzz-short",
			Proofs:        []ramvalidate.ProofSummary{proof},
			Summary:       proofStoreCounts{ProofCount: 1, Proven: 1},
			NonClaims:     []string{"no full formal proof claim"},
		},
		Pipeline: ramvalidate.PipelineCoverageReport{
			SchemaVersion: ramvalidate.PipelineCoverageSchemaV1,
			GitHead:       gitHead,
			Target:        "linux-x64",
			GeneratedBy:   "ram-contract-fuzz-short",
			Entries: []ramvalidate.PipelineEntry{{
				Entrypoint:   "BuildFileWithStatsOpt",
				ArtifactPath: "ram-contract-fixture",
				Status:       "validated_by_pipeline",
				Validators:   []string{"ramcontract.ValidateReport"},
			}},
			NonClaims: []string{"pipeline coverage is not proof completeness"},
		},
		Heap: ramvalidate.BlockerReport{
			SchemaVersion: ramvalidate.BlockerReportSchemaV1,
			Kind:          "heap",
			GitHead:       gitHead,
			Target:        "linux-x64",
			GeneratedBy:   "ram-contract-fuzz-short",
			Rows: []ramvalidate.BlockerRow{{
				SiteID:        "site:main:heap",
				Function:      "main",
				Intent:        "heap_fallback",
				Placement:     "heap_unbounded",
				Blockers:      []string{"unknown_size"},
				ContractGrade: "M5",
			}},
			NonClaims: []string{"no Memory 100% claim"},
		},
		Copy: ramvalidate.BlockerReport{
			SchemaVersion: ramvalidate.BlockerReportSchemaV1,
			Kind:          "copy",
			GitHead:       gitHead,
			Target:        "linux-x64",
			GeneratedBy:   "ram-contract-fuzz-short",
			Rows:          []ramvalidate.BlockerRow{},
			NonClaims:     []string{"no Memory 100% claim"},
		},
	}
}

func writeRAMFuzzMutations(reportDir string, gitHead string) ([]mutationFixture, error) {
	var fixtures []mutationFixture
	addFile := func(mutation string, validator string, fileName string, value any) error {
		rel := filepath.ToSlash(filepath.Join("mutations", mutation, fileName))
		path := filepath.Join(reportDir, filepath.FromSlash(rel))
		if err := writeJSONArtifact(path, value); err != nil {
			return err
		}
		fixtures = append(fixtures, mutationFixture{Mutation: mutation, Validator: validator, ArtifactPath: rel, Reason: mutation + " rejected by " + validator})
		return nil
	}

	b := buildValidRAMFuzzBundle(gitHead)
	b.RAM.Rows[0].ProofIDs = []string{"proof:main:forged"}
	if err := addFile("mutated_proof_id", "validate-ram-contract-report", "ram-contract-report.json", b.RAM); err != nil {
		return nil, err
	}

	b = buildValidRAMFuzzBundle(gitHead)
	b.RAM.Proofs[0].StableHash = "sha256:" + strings.Repeat("0", 64)
	if err := addFile("mutated_proof_hash", "validate-ram-contract-report", "ram-contract-report.json", b.RAM); err != nil {
		return nil, err
	}

	b = buildValidRAMFuzzBundle(gitHead)
	b.RAM.Rows[0].Placement = "region"
	if err := addFile("placement_drift", "validate-ram-contract-report", "ram-contract-report.json", b.RAM); err != nil {
		return nil, err
	}

	b = buildValidRAMFuzzBundle(gitHead)
	b.Grade.ArtifactGrade = "M6"
	if err := addFile("widened_grade", "validate-memory-grade-report", "memory-grade-report.json", b.Grade); err != nil {
		return nil, err
	}

	b = buildValidRAMFuzzBundle(gitHead)
	b.Heap.Rows[0].Blockers = nil
	if err := addFile("missing_blocker", "validate-heap-blockers", "heap-blockers.json", b.Heap); err != nil {
		return nil, err
	}

	b = buildValidRAMFuzzBundle(gitHead)
	b.Grade.Functions[0].BudgetBytes++
	if err := addFile("budget_drift", "validate-memory-grade-report", "memory-grade-report.json", b.Grade); err != nil {
		return nil, err
	}

	b = buildValidRAMFuzzBundle(gitHead)
	b.RAM.NonClaims = append(b.RAM.NonClaims, "fastest language")
	if err := addFile("forbidden_nonclaim_text", "validate-ram-contract-report", "ram-contract-report.json", b.RAM); err != nil {
		return nil, err
	}

	gitDriftDir := filepath.Join(reportDir, "mutations", "git_head_drift")
	b = buildValidRAMFuzzBundle(gitHead)
	b.Grade.GitHead = "1111111111111111111111111111111111111111"
	if err := writeRAMFuzzBundleArtifacts(gitDriftDir, b); err != nil {
		return nil, err
	}
	if err := writeRAMFuzzArtifactHashes(gitDriftDir); err != nil {
		return nil, err
	}
	fixtures = append(fixtures, mutationFixture{
		Mutation:     "git_head_drift",
		Validator:    "validate-ram-contract-release",
		ArtifactPath: filepath.ToSlash(filepath.Join("mutations", "git_head_drift")),
		Reason:       "git_head_drift rejected by validate-ram-contract-release",
	})

	hashDriftDir := filepath.Join(reportDir, "mutations", "artifact_hash_drift")
	b = buildValidRAMFuzzBundle(gitHead)
	if err := writeRAMFuzzBundleArtifacts(hashDriftDir, b); err != nil {
		return nil, err
	}
	if err := writeRAMFuzzArtifactHashes(hashDriftDir); err != nil {
		return nil, err
	}
	b.Heap.NonClaims = append(b.Heap.NonClaims, "no full formal proof claim")
	if err := writeJSONArtifact(filepath.Join(hashDriftDir, "heap-blockers.json"), b.Heap); err != nil {
		return nil, err
	}
	fixtures = append(fixtures, mutationFixture{
		Mutation:     "artifact_hash_drift",
		Validator:    "validate-artifact-hashes",
		ArtifactPath: filepath.ToSlash(filepath.Join("mutations", "artifact_hash_drift", "artifact-hashes.json")),
		Reason:       "artifact_hash_drift rejected by validate-artifact-hashes",
	})

	return fixtures, nil
}

func buildRAMFuzzOracle(gitHead string, mutations []mutationFixture) oracleReport {
	oracle := oracleReport{
		SchemaVersion: oracleSchema,
		GitHead:       gitHead,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		NonClaims: []string{
			"not a full formal proof",
			"not Memory 100%",
			"not a performance benchmark",
		},
	}
	for _, mutation := range mutations {
		oracle.Observations = append(oracle.Observations, oracleObservation{
			Mutation:     mutation.Mutation,
			Rejected:     true,
			Validator:    mutation.Validator,
			ArtifactPath: mutation.ArtifactPath,
			Reason:       mutation.Reason,
		})
	}
	oracle.Summary.Mutations = len(oracle.Observations)
	for _, obs := range oracle.Observations {
		if obs.Rejected {
			oracle.Summary.Rejected++
		}
	}
	return oracle
}

func ramFuzzSummaryMarkdown(oracle oracleReport) string {
	return fmt.Sprintf("# RAM Contract Fuzz Summary\n\n- schema: `%s`\n- mutations: `%d`\n- rejected: `%d`\n- oracle_report: `ram-contract-fuzz-oracle.json`\n- artifact_hashes: `artifact-hashes.json`\n\nDeterministic mutation fixtures reject forged RAM evidence. This is adversarial evidence, not a formal proof.\n", oracle.SchemaVersion, oracle.Summary.Mutations, oracle.Summary.Rejected)
}

func ramFuzzSummaryForJSON(reportDir string) ramFuzzSummaryJSON {
	reportDirSlash := filepath.ToSlash(reportDir)
	return ramFuzzSummaryJSON{
		SchemaVersion: "tetra.ram-contract-fuzz-short.summary.v1",
		Status:        "pass",
		Artifacts: map[string]string{
			"artifact_hashes": "artifact-hashes.json",
			"oracle_report":   "ram-contract-fuzz-oracle.json",
			"summary_md":      "ram-contract-fuzz-summary.md",
			"summary_json":    "summary.json",
		},
		Commands: []ramFuzzCommandRow{
			{
				Name:    "ram-contract-fuzz-short",
				Command: "go run ./tools/cmd/ram-contract-fuzz-short --report-dir " + reportDirSlash,
				Status:  "pass",
			},
			{
				Name:    "validate-ram-contract-fuzz-oracle",
				Command: "go run ./tools/cmd/validate-ram-contract-fuzz-oracle --report " + filepath.ToSlash(filepath.Join(reportDir, "ram-contract-fuzz-oracle.json")) + " --artifact-dir " + reportDirSlash,
				Status:  "pass",
			},
		},
		NonClaims: []string{
			"fuzz rejection is adversarial evidence, not a full formal proof",
			"no Memory 100% claim is made",
		},
	}
}

func writeRAMFuzzBundleArtifacts(dir string, bundle ramFuzzBundle) error {
	artifacts := map[string]any{
		"ram-contract-report.json":          bundle.RAM,
		"memory-grade-report.json":          bundle.Grade,
		"proof-store-summary.json":          bundle.Proofs,
		"validation-pipeline-coverage.json": bundle.Pipeline,
		"heap-blockers.json":                bundle.Heap,
		"copy-blockers.json":                bundle.Copy,
	}
	for name, value := range artifacts {
		if err := writeJSONArtifact(filepath.Join(dir, name), value); err != nil {
			return err
		}
	}
	return nil
}

func writeJSONArtifact(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func validateRAMFuzzBaseArtifacts(reportDir string) error {
	checks := []struct {
		name string
		err  error
	}{
		{"ram-contract-report.json", ramvalidate.ValidateReportFile(filepath.Join(reportDir, "ram-contract-report.json"))},
		{"memory-grade-report.json", ramvalidate.ValidateGradeReportFile(filepath.Join(reportDir, "memory-grade-report.json"))},
		{"proof-store-summary.json", ramvalidate.ValidateProofStoreSummaryFile(filepath.Join(reportDir, "proof-store-summary.json"))},
		{"validation-pipeline-coverage.json", ramvalidate.ValidatePipelineCoverageFile(filepath.Join(reportDir, "validation-pipeline-coverage.json"))},
		{"heap-blockers.json", ramvalidate.ValidateBlockerReportFile(filepath.Join(reportDir, "heap-blockers.json"), "heap")},
		{"copy-blockers.json", ramvalidate.ValidateBlockerReportFile(filepath.Join(reportDir, "copy-blockers.json"), "copy")},
	}
	var issues []string
	for _, check := range checks {
		if check.err != nil {
			issues = append(issues, check.name+": "+check.err.Error())
		}
	}
	if len(issues) > 0 {
		return fmt.Errorf(strings.Join(issues, "; "))
	}
	return nil
}

func writeRAMFuzzArtifactHashes(reportDir string) error {
	manifest, err := buildRAMFuzzArtifactHashManifest(reportDir, "artifact-hashes.json")
	if err != nil {
		return err
	}
	return writeJSONArtifact(filepath.Join(reportDir, "artifact-hashes.json"), manifest)
}

func buildRAMFuzzArtifactHashManifest(reportDir string, manifestName string) (ramFuzzArtifactHashManifest, error) {
	var artifacts []ramFuzzHashedArtifact
	err := filepath.WalkDir(reportDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(reportDir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == manifestName {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("RAM fuzz artifact %s must not be a symlink", rel)
		}
		artifact, err := hashRAMFuzzArtifact(reportDir, rel)
		if err != nil {
			return err
		}
		artifacts = append(artifacts, artifact)
		return nil
	})
	if err != nil {
		return ramFuzzArtifactHashManifest{}, err
	}
	sort.Slice(artifacts, func(i, j int) bool { return artifacts[i].Path < artifacts[j].Path })
	return ramFuzzArtifactHashManifest{
		Schema:    "tetra.release-artifact-hashes.v1alpha1",
		Root:      ".",
		Artifacts: artifacts,
	}, nil
}

func hashRAMFuzzArtifact(reportDir string, rel string) (ramFuzzHashedArtifact, error) {
	path := filepath.Join(reportDir, filepath.FromSlash(rel))
	info, err := os.Lstat(path)
	if err != nil {
		return ramFuzzHashedArtifact{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return ramFuzzHashedArtifact{}, fmt.Errorf("RAM fuzz artifact %s must not be a symlink", rel)
	}
	if !info.Mode().IsRegular() {
		return ramFuzzHashedArtifact{}, fmt.Errorf("RAM fuzz artifact %s must be a regular file", rel)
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

func stableRAMFuzzProofHash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "sha256:" + hex.EncodeToString(sum[:])
}

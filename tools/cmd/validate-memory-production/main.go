package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"tetra_language/tools/validators/islandproof"
	"tetra_language/tools/validators/memoryprod"
)

const (
	memoryReleaseManifestSchema = "tetra.memory.release-manifest.v1"
	memoryReleaseHashSchema     = "tetra.release-artifact-hashes.v1alpha1"
)

type memoryReleaseManifest struct {
	Schema       string                  `json:"schema"`
	Target       string                  `json:"target"`
	GitHead      string                  `json:"git_head"`
	GeneratedAt  string                  `json:"generated_at"`
	ReportDir    string                  `json:"report_dir"`
	HashManifest string                  `json:"hash_manifest"`
	Commands     []memoryReleaseCommand  `json:"commands"`
	Artifacts    []memoryReleaseArtifact `json:"artifacts"`
}

type memoryReleaseCommand struct {
	Name    string `json:"name"`
	Command string `json:"command"`
}

type memoryReleaseArtifact struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Schema  string `json:"schema,omitempty"`
	Target  string `json:"target"`
	Command string `json:"command"`
}

type memoryReleaseHashManifest struct {
	Schema    string                      `json:"schema"`
	Root      string                      `json:"root"`
	Artifacts []memoryReleaseHashArtifact `json:"artifacts"`
}

type memoryReleaseHashArtifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Schema string `json:"schema,omitempty"`
}

type requiredMemoryReleaseArtifact struct {
	Kind            string
	Path            string
	Schema          string
	CommandFragment string
	RequireHash     bool
}

type memoryReleaseIslandProofArtifactFile struct {
	Schema        string   `json:"schema"`
	ArtifactID    string   `json:"artifact_id"`
	SourceFactID  string   `json:"source_fact_id"`
	ProofID       string   `json:"proof_id"`
	ProofKind     string   `json:"proof_kind"`
	IslandID      string   `json:"island_id"`
	Epoch         int      `json:"epoch"`
	BaseID        string   `json:"base_id"`
	SubjectBaseID string   `json:"subject_base_id"`
	IndexValueID  string   `json:"index_value_id"`
	Operation     string   `json:"operation"`
	Range         string   `json:"range"`
	Target        string   `json:"target"`
	NonClaims     []string `json:"non_claims,omitempty"`
}

func main() {
	reportPath := flag.String("report", "", "path to tetra.memory.production.v1 JSON report")
	manifestPath := flag.String("manifest", "", "path to tetra.memory.release-manifest.v1 JSON manifest")
	reportDir := flag.String("report-dir", "", "memory release report directory")
	flag.Parse()
	if *reportPath == "" {
		fmt.Fprintln(os.Stderr, "error: --report is required")
		os.Exit(2)
	}
	if *manifestPath == "" && *reportDir != "" {
		fmt.Fprintln(os.Stderr, "error: --report-dir requires --manifest")
		os.Exit(2)
	}
	var err error
	if *manifestPath != "" {
		root := *reportDir
		if root == "" {
			root = filepath.Dir(*manifestPath)
		}
		err = validateMemoryProductionReleaseManifest(*reportPath, *manifestPath, root)
	} else {
		err = validateMemoryProductionReport(*reportPath)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func validateMemoryProductionReport(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return memoryprod.ValidateReport(raw)
}

func validateMemoryProductionReleaseManifest(reportPath string, manifestPath string, reportDir string) error {
	if strings.TrimSpace(manifestPath) == "" {
		return fmt.Errorf("--manifest is required for release provenance validation")
	}
	if strings.TrimSpace(reportDir) == "" {
		return fmt.Errorf("--report-dir is required for release provenance validation")
	}
	if err := validateMemoryProductionReport(reportPath); err != nil {
		return fmt.Errorf("memory production report: %w", err)
	}

	reportDirAbs, err := filepath.Abs(reportDir)
	if err != nil {
		return err
	}
	reportPathAbs, err := filepath.Abs(reportPath)
	if err != nil {
		return err
	}
	manifestPathAbs, err := filepath.Abs(manifestPath)
	if err != nil {
		return err
	}

	var issues []string
	if cleanAbs(reportPathAbs) != cleanAbs(filepath.Join(reportDirAbs, "memory-production-linux-x64.json")) {
		issues = append(issues, fmt.Sprintf("--report must be %s", filepath.Join(reportDir, "memory-production-linux-x64.json")))
	}
	if cleanAbs(manifestPathAbs) != cleanAbs(filepath.Join(reportDirAbs, "memory-release-manifest.json")) {
		issues = append(issues, fmt.Sprintf("--manifest must be %s", filepath.Join(reportDir, "memory-release-manifest.json")))
	}

	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var manifest memoryReleaseManifest
	if err := decodeMemoryReleaseStrictJSON(raw, &manifest); err != nil {
		return err
	}
	issues = append(issues, validateMemoryReleaseManifestEnvelope(manifest)...)
	issues = append(issues, validateMemoryReleaseCommands(manifest.Commands)...)
	required := requiredMemoryReleaseArtifacts()
	issues = append(issues, validateMemoryReleaseArtifacts(reportDirAbs, manifest, required)...)
	issues = append(issues, validateMemoryReleaseIslandProofArtifacts(reportDirAbs)...)
	issues = append(issues, validateMemoryReleaseHashManifest(reportDirAbs, manifest.HashManifest, required)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validateMemoryReleaseManifestEnvelope(manifest memoryReleaseManifest) []string {
	var issues []string
	if manifest.Schema != memoryReleaseManifestSchema {
		issues = append(issues, fmt.Sprintf("release manifest schema is %q, want %q", manifest.Schema, memoryReleaseManifestSchema))
	}
	if manifest.Target != "linux-x64" {
		issues = append(issues, fmt.Sprintf("release manifest target is %q, want linux-x64", manifest.Target))
	}
	if !isMemoryReleaseGitHead(manifest.GitHead) {
		issues = append(issues, "release manifest git_head must be a 40-character lowercase hex commit")
	}
	if _, err := time.Parse(time.RFC3339, manifest.GeneratedAt); err != nil {
		issues = append(issues, fmt.Sprintf("release manifest generated_at must be RFC3339: %v", err))
	}
	if manifest.ReportDir != "." {
		issues = append(issues, fmt.Sprintf("release manifest report_dir is %q, want .", manifest.ReportDir))
	}
	if manifest.HashManifest != "artifact-hashes.json" {
		issues = append(issues, fmt.Sprintf("release manifest hash_manifest is %q, want artifact-hashes.json", manifest.HashManifest))
	}
	return issues
}

func validateMemoryReleaseCommands(commands []memoryReleaseCommand) []string {
	required := map[string]string{
		"memory-production-smoke":         "go run ./tools/cmd/memory-production-smoke",
		"target-report":                   "go run ./cli/cmd/tetra targets",
		"validate-targets":                "go run ./tools/cmd/validate-targets",
		"memory-fuzz-short":               "go run ./tools/cmd/memory-fuzz-short",
		"validate-memory-fuzz-oracle":     "go run ./tools/cmd/validate-memory-fuzz-oracle",
		"memory-island-proof":             "bash scripts/release/post_v0_4/memory-island-proof-gate.sh",
		"validate-island-proof":           "go run ./tools/cmd/validate-island-proof",
		"memory-leak-soak":                "bash scripts/release/post_v0_4/memory-leak-soak-gate.sh",
		"validate-memory-leak-soak":       "go run ./tools/cmd/validate-memory-gates --kind leak",
		"memory-runtime-latency":          "bash scripts/release/post_v0_4/memory-runtime-latency-gate.sh",
		"validate-memory-runtime-latency": "go run ./tools/cmd/validate-memory-gates --kind bench",
		"artifact-hashes-write":           "go run ./tools/cmd/validate-artifact-hashes --write",
		"artifact-hashes-validate":        "go run ./tools/cmd/validate-artifact-hashes --manifest",
	}
	seen := map[string]string{}
	var issues []string
	for _, command := range commands {
		name := strings.TrimSpace(command.Name)
		text := strings.TrimSpace(command.Command)
		if name == "" {
			issues = append(issues, "release manifest command name is required")
			continue
		}
		if _, ok := seen[name]; ok {
			issues = append(issues, fmt.Sprintf("duplicate release manifest command %s", name))
		}
		seen[name] = text
		if text == "" {
			issues = append(issues, fmt.Sprintf("release manifest command %s command is required", name))
		}
		if fragment, ok := required[name]; ok && !strings.Contains(text, fragment) {
			issues = append(issues, fmt.Sprintf("release manifest command %s must contain %q", name, fragment))
		}
	}
	for name, fragment := range required {
		text, ok := seen[name]
		if !ok {
			issues = append(issues, fmt.Sprintf("missing release manifest command %s", name))
			continue
		}
		if strings.TrimSpace(text) == "" {
			issues = append(issues, fmt.Sprintf("release manifest command %s command is required", name))
			continue
		}
		if !strings.Contains(text, fragment) {
			issues = append(issues, fmt.Sprintf("release manifest command %s must contain %q", name, fragment))
		}
	}
	return issues
}

func validateMemoryReleaseArtifacts(reportDir string, manifest memoryReleaseManifest, required []requiredMemoryReleaseArtifact) []string {
	var issues []string
	byKind := map[string]memoryReleaseArtifact{}
	seenPath := map[string]bool{}
	for _, artifact := range manifest.Artifacts {
		if artifact.Kind == "" {
			issues = append(issues, "release manifest artifact kind is required")
			continue
		}
		if _, ok := byKind[artifact.Kind]; ok {
			issues = append(issues, fmt.Sprintf("duplicate release manifest artifact kind %s", artifact.Kind))
		}
		byKind[artifact.Kind] = artifact
		if err := validateMemoryReleaseSafeRel(artifact.Path); err != nil {
			issues = append(issues, fmt.Sprintf("artifact %s path is invalid: %v", artifact.Kind, err))
			continue
		}
		if seenPath[artifact.Path] {
			issues = append(issues, fmt.Sprintf("duplicate release manifest artifact path %s", artifact.Path))
		}
		seenPath[artifact.Path] = true
		if artifact.Target != manifest.Target {
			issues = append(issues, fmt.Sprintf("%s target is %q, want %q", artifact.Kind, artifact.Target, manifest.Target))
		}
		if strings.TrimSpace(artifact.Command) == "" {
			issues = append(issues, fmt.Sprintf("%s command is required", artifact.Kind))
		}
	}
	for _, req := range required {
		artifact, ok := byKind[req.Kind]
		if !ok {
			issues = append(issues, fmt.Sprintf("missing release manifest artifact %s", req.Kind))
			continue
		}
		if artifact.Path != req.Path {
			issues = append(issues, fmt.Sprintf("%s path is %q, want %s", req.Kind, artifact.Path, req.Path))
		}
		if req.Schema != "" && artifact.Schema != req.Schema {
			issues = append(issues, fmt.Sprintf("%s schema is %q, want %s", req.Kind, artifact.Schema, req.Schema))
		}
		if req.CommandFragment != "" && strings.TrimSpace(artifact.Command) != "" && !strings.Contains(artifact.Command, req.CommandFragment) {
			issues = append(issues, fmt.Sprintf("%s command must contain %q", req.Kind, req.CommandFragment))
		}
		path := filepath.Join(reportDir, filepath.FromSlash(req.Path))
		if _, err := os.Stat(path); err != nil {
			issues = append(issues, fmt.Sprintf("%s artifact %s is missing: %v", req.Kind, req.Path, err))
			continue
		}
		if req.Schema != "" {
			actualSchema := detectMemoryReleaseJSONSchema(path)
			if actualSchema != req.Schema {
				issues = append(issues, fmt.Sprintf("%s artifact schema is %q, want %s", req.Kind, actualSchema, req.Schema))
			}
		}
	}
	return issues
}

func validateMemoryReleaseIslandProofArtifacts(reportDir string) []string {
	proofReportPath := filepath.Join(reportDir, "island-proof", "island-proof.json")
	rawProof, err := os.ReadFile(proofReportPath)
	if err != nil {
		return []string{fmt.Sprintf("read island proof report: %v", err)}
	}
	var issues []string
	if err := islandproof.ValidateReport(rawProof); err != nil {
		issues = append(issues, fmt.Sprintf("island proof report: %v", err))
	}
	var proofReport islandproof.Report
	if err := decodeMemoryReleaseStrictJSON(rawProof, &proofReport); err != nil {
		issues = append(issues, fmt.Sprintf("decode island proof report: %v", err))
		return issues
	}

	memoryReportPath := filepath.Join(reportDir, "island-proof", "memory-report.json")
	rawMemory, err := os.ReadFile(memoryReportPath)
	if err != nil {
		issues = append(issues, fmt.Sprintf("read island memory report: %v", err))
	} else {
		var memoryReport islandproof.MemoryReport
		if err := decodeMemoryReleaseStrictJSON(rawMemory, &memoryReport); err != nil {
			issues = append(issues, fmt.Sprintf("decode island memory report: %v", err))
		} else if !reflect.DeepEqual(memoryReport, proofReport.MemoryReport) {
			issues = append(issues, "island memory report artifact does not match island proof embedded memory_report")
		}
	}

	sanitizerPath := filepath.Join(reportDir, "island-proof", "island-sanitizer.json")
	rawSanitizer, err := os.ReadFile(sanitizerPath)
	if err != nil {
		issues = append(issues, fmt.Sprintf("read island sanitizer report: %v", err))
	} else {
		if err := islandproof.ValidateStandaloneSanitizerReport(rawSanitizer, proofReport.ProofArtifact, proofReport.Target); err != nil {
			issues = append(issues, fmt.Sprintf("island sanitizer report: %v", err))
		}
		var sanitizerReport islandproof.SanitizerReport
		if err := decodeMemoryReleaseStrictJSON(rawSanitizer, &sanitizerReport); err != nil {
			issues = append(issues, fmt.Sprintf("decode island sanitizer report: %v", err))
		} else if !reflect.DeepEqual(sanitizerReport, proofReport.SanitizerReport) {
			issues = append(issues, "island sanitizer artifact does not match island proof embedded sanitizer_report")
		}
	}

	proofArtifactPath := filepath.Join(reportDir, "island-proof", "proof-artifact.json")
	rawArtifact, err := os.ReadFile(proofArtifactPath)
	if err != nil {
		issues = append(issues, fmt.Sprintf("read island proof artifact: %v", err))
	} else {
		var artifact memoryReleaseIslandProofArtifactFile
		if err := decodeMemoryReleaseStrictJSON(rawArtifact, &artifact); err != nil {
			issues = append(issues, fmt.Sprintf("decode island proof artifact: %v", err))
		} else {
			issues = append(issues, validateMemoryReleaseIslandProofArtifactFile(artifact, proofReport.ProofArtifact)...)
		}
		sum := sha256.Sum256(rawArtifact)
		actual := hex.EncodeToString(sum[:])
		if proofReport.ProofArtifact.SHA256 != actual {
			issues = append(issues, fmt.Sprintf("island proof artifact sha256 %s does not match island proof report %s", actual, proofReport.ProofArtifact.SHA256))
		}
	}
	return issues
}

func validateMemoryReleaseIslandProofArtifactFile(file memoryReleaseIslandProofArtifactFile, report islandproof.ProofArtifact) []string {
	var issues []string
	if file.Schema != "tetra.island.proof-artifact.v1" {
		issues = append(issues, fmt.Sprintf("island proof artifact schema is %q, want tetra.island.proof-artifact.v1", file.Schema))
	}
	compare := []struct {
		name string
		got  string
		want string
	}{
		{"artifact_id", file.ArtifactID, report.ArtifactID},
		{"source_fact_id", file.SourceFactID, report.SourceFactID},
		{"proof_id", file.ProofID, report.ProofID},
		{"proof_kind", file.ProofKind, report.ProofKind},
		{"island_id", file.IslandID, report.IslandID},
		{"base_id", file.BaseID, report.BaseID},
		{"subject_base_id", file.SubjectBaseID, report.SubjectBaseID},
		{"index_value_id", file.IndexValueID, report.IndexValueID},
		{"operation", file.Operation, report.Operation},
		{"range", file.Range, report.Range},
		{"target", file.Target, report.Target},
	}
	for _, field := range compare {
		if field.got != field.want {
			issues = append(issues, fmt.Sprintf("island proof artifact %s is %q, want %q", field.name, field.got, field.want))
		}
	}
	if file.Epoch != report.Epoch {
		issues = append(issues, fmt.Sprintf("island proof artifact epoch is %d, want %d", file.Epoch, report.Epoch))
	}
	if !memoryReleaseHasString(file.NonClaims, "not a full formal proof") {
		issues = append(issues, "island proof artifact must include nonclaim \"not a full formal proof\"")
	}
	return issues
}

func memoryReleaseHasString(values []string, want string) bool {
	for _, value := range values {
		if strings.Contains(value, want) {
			return true
		}
	}
	return false
}

func validateMemoryReleaseHashManifest(reportDir string, manifestRel string, required []requiredMemoryReleaseArtifact) []string {
	if manifestRel == "" {
		return []string{"release manifest hash_manifest is required"}
	}
	if err := validateMemoryReleaseSafeRel(manifestRel); err != nil {
		return []string{fmt.Sprintf("release manifest hash_manifest path is invalid: %v", err)}
	}
	hashPath := filepath.Join(reportDir, filepath.FromSlash(manifestRel))
	raw, err := os.ReadFile(hashPath)
	if err != nil {
		return []string{fmt.Sprintf("read hash manifest: %v", err)}
	}
	var manifest memoryReleaseHashManifest
	if err := decodeMemoryReleaseStrictJSON(raw, &manifest); err != nil {
		return []string{fmt.Sprintf("decode hash manifest: %v", err)}
	}

	var issues []string
	if manifest.Schema != memoryReleaseHashSchema {
		issues = append(issues, fmt.Sprintf("artifact-hashes schema is %q, want %s", manifest.Schema, memoryReleaseHashSchema))
	}
	if manifest.Root != "." {
		issues = append(issues, fmt.Sprintf("artifact-hashes root is %q, want .", manifest.Root))
	}
	if len(manifest.Artifacts) == 0 {
		issues = append(issues, "artifact-hashes artifacts must not be empty")
	}

	byPath := map[string]memoryReleaseHashArtifact{}
	lastPath := ""
	for _, artifact := range manifest.Artifacts {
		if err := validateMemoryReleaseSafeRel(artifact.Path); err != nil {
			issues = append(issues, fmt.Sprintf("artifact-hashes path %q is invalid: %v", artifact.Path, err))
			continue
		}
		if lastPath != "" && artifact.Path < lastPath {
			issues = append(issues, "artifact-hashes artifacts must be sorted by path")
		}
		lastPath = artifact.Path
		if _, ok := byPath[artifact.Path]; ok {
			issues = append(issues, fmt.Sprintf("duplicate hash manifest entry for %s", artifact.Path))
		}
		if err := validateMemoryReleaseSHA256(artifact.SHA256, artifact.Path); err != nil {
			issues = append(issues, err.Error())
		}
		byPath[artifact.Path] = artifact
	}

	requiredHashPaths := map[string]bool{"memory-release-manifest.json": true}
	for _, req := range required {
		if req.RequireHash {
			requiredHashPaths[req.Path] = true
		}
	}
	var sortedRequired []string
	for path := range requiredHashPaths {
		sortedRequired = append(sortedRequired, path)
	}
	sort.Strings(sortedRequired)
	for _, rel := range sortedRequired {
		expected, ok := byPath[rel]
		if !ok {
			issues = append(issues, fmt.Sprintf("missing hash manifest entry for %s", rel))
			continue
		}
		actual, err := hashMemoryReleaseFile(reportDir, rel)
		if err != nil {
			issues = append(issues, fmt.Sprintf("hash %s: %v", rel, err))
			continue
		}
		if actual.Size != expected.Size {
			issues = append(issues, fmt.Sprintf("size mismatch for %s: got %d want %d", rel, actual.Size, expected.Size))
		}
		if actual.SHA256 != expected.SHA256 {
			issues = append(issues, fmt.Sprintf("sha256 mismatch for %s: got %s want %s", rel, actual.SHA256, expected.SHA256))
		}
		if actual.Schema != expected.Schema {
			issues = append(issues, fmt.Sprintf("schema mismatch for %s: got %q want %q", rel, actual.Schema, expected.Schema))
		}
	}
	return issues
}

func requiredMemoryReleaseArtifacts() []requiredMemoryReleaseArtifact {
	return []requiredMemoryReleaseArtifact{
		{
			Kind:            "memory_production_report",
			Path:            "memory-production-linux-x64.json",
			Schema:          memoryprod.SchemaV1,
			CommandFragment: "go run ./tools/cmd/memory-production-smoke",
			RequireHash:     true,
		},
		{
			Kind:            "target_report",
			Path:            "targets.json",
			CommandFragment: "go run ./cli/cmd/tetra targets",
			RequireHash:     true,
		},
		{
			Kind:            "memory_fuzz_oracle_report",
			Path:            "memory-fuzz-tier1/memory-fuzz-oracle.json",
			Schema:          "tetra.memory-fuzz.oracle.v1",
			CommandFragment: "go run ./tools/cmd/memory-fuzz-short",
			RequireHash:     true,
		},
		{
			Kind:            "memory_fuzz_summary",
			Path:            "memory-fuzz-tier1/summary.json",
			Schema:          "tetra.memory-fuzz-short.summary.v1",
			CommandFragment: "go run ./tools/cmd/memory-fuzz-short",
			RequireHash:     true,
		},
		{
			Kind:            "island_proof_report",
			Path:            "island-proof/island-proof.json",
			Schema:          islandproof.SchemaV1,
			CommandFragment: "bash scripts/release/post_v0_4/memory-island-proof-gate.sh",
			RequireHash:     true,
		},
		{
			Kind:            "island_memory_report",
			Path:            "island-proof/memory-report.json",
			Schema:          "tetra.memory-report.v1",
			CommandFragment: "bash scripts/release/post_v0_4/memory-island-proof-gate.sh",
			RequireHash:     true,
		},
		{
			Kind:            "island_sanitizer_report",
			Path:            "island-proof/island-sanitizer.json",
			Schema:          "tetra.island.sanitizer.v1",
			CommandFragment: "bash scripts/release/post_v0_4/memory-island-proof-gate.sh",
			RequireHash:     true,
		},
		{
			Kind:            "island_proof_artifact",
			Path:            "island-proof/proof-artifact.json",
			Schema:          "tetra.island.proof-artifact.v1",
			CommandFragment: "bash scripts/release/post_v0_4/memory-island-proof-gate.sh",
			RequireHash:     true,
		},
		{
			Kind:            "memory_leak_soak_report",
			Path:            "memory-leak-soak/memory-leak-soak.json",
			Schema:          "tetra.memory.leak-soak.v1",
			CommandFragment: "bash scripts/release/post_v0_4/memory-leak-soak-gate.sh",
			RequireHash:     true,
		},
		{
			Kind:            "memory_leak_pprof_report",
			Path:            "memory-leak-soak/pprof/goroutine-pprof.txt",
			CommandFragment: "bash scripts/release/post_v0_4/memory-leak-soak-gate.sh",
			RequireHash:     true,
		},
		{
			Kind:            "memory_leak_fd_summary",
			Path:            "memory-leak-soak/fd-summary.json",
			CommandFragment: "bash scripts/release/post_v0_4/memory-leak-soak-gate.sh",
			RequireHash:     true,
		},
		{
			Kind:            "memory_leak_rss_summary",
			Path:            "memory-leak-soak/rss-summary.json",
			CommandFragment: "bash scripts/release/post_v0_4/memory-leak-soak-gate.sh",
			RequireHash:     true,
		},
		{
			Kind:            "memory_runtime_latency_report",
			Path:            "memory-runtime-latency/memory-runtime-latency.json",
			Schema:          "tetra.memory.runtime-latency.v1",
			CommandFragment: "bash scripts/release/post_v0_4/memory-runtime-latency-gate.sh",
			RequireHash:     true,
		},
		{
			Kind:            "memory_runtime_latency_summary",
			Path:            "memory-runtime-latency/bench-summary.json",
			CommandFragment: "bash scripts/release/post_v0_4/memory-runtime-latency-gate.sh",
			RequireHash:     true,
		},
		{
			Kind:            "artifact_hash_manifest",
			Path:            "artifact-hashes.json",
			Schema:          memoryReleaseHashSchema,
			CommandFragment: "go run ./tools/cmd/validate-artifact-hashes --write",
			RequireHash:     false,
		},
	}
}

func decodeMemoryReleaseStrictJSON(raw []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("JSON must contain a single document")
	}
	return nil
}

func validateMemoryReleaseSafeRel(rel string) error {
	if strings.TrimSpace(rel) == "" {
		return fmt.Errorf("path is required")
	}
	if filepath.IsAbs(rel) {
		return fmt.Errorf("absolute paths are not allowed")
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if clean == "." || clean != rel {
		return fmt.Errorf("path must be clean relative path")
	}
	for _, part := range strings.Split(clean, "/") {
		if part == ".." {
			return fmt.Errorf("parent traversal is not allowed")
		}
	}
	return nil
}

func validateMemoryReleaseSHA256(value string, path string) error {
	if !strings.HasPrefix(value, "sha256:") {
		return fmt.Errorf("artifact %s has invalid sha256 format %q", path, value)
	}
	hexPart := strings.TrimPrefix(value, "sha256:")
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

func hashMemoryReleaseFile(root string, rel string) (memoryReleaseHashArtifact, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return memoryReleaseHashArtifact{}, err
	}
	sum := sha256.Sum256(raw)
	return memoryReleaseHashArtifact{
		Path:   rel,
		SHA256: "sha256:" + hex.EncodeToString(sum[:]),
		Size:   int64(len(raw)),
		Schema: detectMemoryReleaseJSONSchema(filepath.Join(root, filepath.FromSlash(rel))),
	}, nil
}

func detectMemoryReleaseJSONSchema(path string) string {
	if filepath.Ext(path) != ".json" {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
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

func isMemoryReleaseGitHead(value string) bool {
	if len(value) != 40 {
		return false
	}
	for _, ch := range value {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func cleanAbs(path string) string {
	return filepath.Clean(path)
}

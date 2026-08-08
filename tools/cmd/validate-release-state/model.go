package main

import "io/fs"

const releaseStateSchema = "tetra.release-state.v1alpha1"
const defaultExpectedVersion = "v0.3.0"

var requiredReleaseArtifacts = []string{
	"docs/generated/manifest.json",
	"docs/generated/v1_0/README.md",
	"docs/generated/v1_0/release_gate_summary.json",
	"docs/generated/v1_0/release_gate_summary.md",
	"docs/generated/v1_0/test_all_full_summary.json",
	"docs/generated/v1_0/test_all_full_summary.md",
	"docs/generated/v1_0/api-diff/api-diff.json",
	"docs/generated/v1_0/api-diff/api-docs.md",
	"docs/generated/v1_0/reproducible-build.json",
	"docs/generated/v1_0/binary-size-thresholds.json",
	"docs/generated/v1_0/release-state.json",
	"docs/generated/v1_0/release-state.txt",
	"docs/generated/v1_0/targets.json",
	"docs/generated/v1_0/doctor.json",
	"docs/generated/v1_0/tetra-test-report.json",
	"docs/generated/v1_0/smoke-list.json",
	"docs/generated/v1_0/host-smoke.json",
	"docs/generated/v1_0/linux-smoke.json",
	"docs/generated/v1_0/macos-smoke.json",
	"docs/generated/v1_0/windows-smoke.json",
	"docs/generated/v1_0/wasm32-wasi-artifact-smoke.json",
	"docs/generated/v1_0/wasm32-web-artifact-smoke.json",
	"docs/generated/v1_0/wasi-smoke.artifact.json",
	"docs/generated/v1_0/wasi-smoke.json",
	"docs/generated/v1_0/web-ui-smoke.json",
	"docs/generated/v1_0/web-ui-smoke.dom.html",
	"docs/generated/v1_0/invalid-diagnostic.json",
	"docs/generated/v1_0/missing-effect-diagnostic.json",
	"docs/generated/v1_0/tabs-diagnostic.json",
	"docs/generated/v1_0/planned-actor-diagnostic.json",
	"docs/generated/v1_0/known_issues.md",
	"docs/generated/v1_0/artifact-hashes.json",
	"docs/generated/v1_0/test-all/summary.json",
	"docs/generated/v1_0/test-all/summary.md",
	"docs/generated/v1_0/test-all/lsp-smoke.json",
	"docs/generated/v1_0/test-all/tetra-docs.md",
}

type gitStatusEntry struct {
	Index  string `json:"index"`
	Work   string `json:"worktree"`
	Path   string `json:"path"`
	Rename string `json:"rename,omitempty"`
}

type gitStatusClassification struct {
	Entries                    []gitStatusEntry `json:"entries"`
	DirtyTracked               []string         `json:"dirty_tracked"`
	UntrackedReleaseArtifacts  []string         `json:"untracked_release_artifacts"`
	UntrackedNonReleaseEntries []string         `json:"untracked_non_release_entries,omitempty"`
}

type artifactCheck struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Size   int64  `json:"size,omitempty"`
}

type generatedArtifactsReport struct {
	Required []artifactCheck `json:"required"`
	Missing  []string        `json:"missing,omitempty"`
}

type gateEvidenceReport struct {
	SummaryPath        string `json:"summary_path"`
	Status             string `json:"status,omitempty"`
	ReleaseVersion     string `json:"release_version,omitempty"`
	ReleaseArtifact    string `json:"release_artifact,omitempty"`
	ReleaseGateCommand string `json:"release_gate_command,omitempty"`
	StartedAt          string `json:"started_at,omitempty"`
	EndedAt            string `json:"ended_at,omitempty"`
	ReportDir          string `json:"report_dir,omitempty"`
	StepCount          int    `json:"step_count,omitempty"`
	FailedCount        int    `json:"failed_count,omitempty"`
	Error              string `json:"error,omitempty"`
}

type runtimeExecutionEvidenceReport struct {
	Required []runtimeExecutionEvidenceCheck `json:"required,omitempty"`
	Missing  []string                        `json:"missing,omitempty"`
}

type securityReviewEvidenceReport struct {
	Path             string   `json:"path,omitempty"`
	HashPath         string   `json:"hash_path,omitempty"`
	Status           string   `json:"status,omitempty"`
	ValidatorCommand string   `json:"validator_command,omitempty"`
	Missing          []string `json:"missing,omitempty"`
	Issues           []string `json:"issues,omitempty"`
}

type runtimeExecutionEvidenceCheck struct {
	Target          string   `json:"target"`
	Path            string   `json:"path"`
	Status          string   `json:"status"`
	EvidenceCommand string   `json:"evidence_command,omitempty"`
	Host            string   `json:"host,omitempty"`
	Issues          []string `json:"issues,omitempty"`
}

type freshnessCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type releaseStateReport struct {
	Schema             string                         `json:"schema"`
	Status             string                         `json:"status"`
	Branch             string                         `json:"branch"`
	Version            string                         `json:"version"`
	ExpectedVersion    string                         `json:"expected_version"`
	ReportDir          string                         `json:"report_dir,omitempty"`
	Git                gitStatusClassification        `json:"git"`
	GeneratedArtifacts generatedArtifactsReport       `json:"generated_artifacts"`
	RuntimeExecution   runtimeExecutionEvidenceReport `json:"runtime_execution,omitempty"`
	SecurityReview     securityReviewEvidenceReport   `json:"security_review,omitempty"`
	Freshness          []freshnessCheck               `json:"freshness,omitempty"`
	LastGateEvidence   gateEvidenceReport             `json:"last_gate_evidence"`
	Issues             []string                       `json:"issues,omitempty"`
}

type releaseStateInputs struct {
	Branch          string
	Version         string
	ExpectedVersion string
	ReportDir       string
	GitHead         string
	GitStatus       []gitStatusEntry
	ReadFile        func(string) ([]byte, error)
	StatFile        func(string) (fileInfo, error)
	Freshness       []freshnessCheck
}

type fileInfo interface {
	Size() int64
}

type fakeFileInfo struct {
	size int64
}

func (f fakeFileInfo) Size() int64 { return f.size }

func errNotExist(path string) error {
	return &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
}

type runtimeSmokeReport struct {
	Timestamp    string                   `json:"timestamp"`
	Target       string                   `json:"target"`
	BuildOnly    bool                     `json:"build_only,omitempty"`
	Runner       string                   `json:"runner,omitempty"`
	Host         string                   `json:"host"`
	Unsupported  bool                     `json:"unsupported,omitempty"`
	Version      string                   `json:"version"`
	GitHead      string                   `json:"git_head,omitempty"`
	IslandsDebug bool                     `json:"islands_debug"`
	Total        int                      `json:"total"`
	Passed       int                      `json:"passed"`
	Failed       int                      `json:"failed"`
	Cases        []runtimeSmokeCaseReport `json:"cases"`
}

type runtimeSmokeCaseReport struct {
	Name         string `json:"name"`
	SrcPath      string `json:"src_path"`
	OutPath      string `json:"out_path,omitempty"`
	ExpectedExit int    `json:"expected_exit"`
	ActualExit   *int   `json:"actual_exit,omitempty"`
	Ran          bool   `json:"ran"`
	Pass         bool   `json:"pass"`
	Unsupported  bool   `json:"unsupported,omitempty"`
	Error        string `json:"error,omitempty"`
}

type generatedEvidenceRule struct {
	Path            string
	Schema          string
	VersionField    string
	RequireGitHead  bool
	TimestampFields []string
	StartEndFields  bool
	ReleaseSummary  bool
}

type validationCommand struct {
	Name string
	Args []string
}

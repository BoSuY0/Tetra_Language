package main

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
	{
		Path:   "artifacts/native-ui-linux-x64.json",
		Schema: "tetra.ui.native-runtime.v1",
	},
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

func defaultReleaseGateSummaryExpectations() releaseGateSummaryExpectations {
	return releaseGateSummaryExpectations{
		ReleaseVersion:     expectedReleaseVersion,
		ReleaseArtifact:    expectedReleaseArtifact,
		ReleaseGateCommand: expectedReleaseGateCommand,
	}
}

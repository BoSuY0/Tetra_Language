package testallplan

import "slices"

const (
	SchemaV1       = "tetra.test-all.shadow-plan.v1"
	SchemaV2       = "tetra.test-all.shadow-plan.v2"
	FullProfile    = "separate.test-all-full"
	FullPlatform   = "linux-x64"
	Required       = "required"
	OptionalReport = "compatibility-optional-report"
	ResultGate     = "gate"
	ResultBuild    = "build"
	ResultRun      = "run"
)

type Identity struct {
	CandidateSHA  string `json:"candidate_sha"`
	CandidateTree string `json:"candidate_tree"`
	AttemptID     string `json:"attempt_id"`
	Profile       string `json:"profile"`
	Mode          string `json:"mode"`
}

type Plan struct {
	Schema string `json:"schema"`
	Identity
	RequiredSteps  []string `json:"required_steps"`
	Platform       string   `json:"platform,omitempty"`
	ContractSHA256 string   `json:"contract_sha256,omitempty"`
}

type Obligation struct {
	ID          string `json:"id"`
	ResultMode  string `json:"result_mode"`
	Disposition string `json:"disposition"`
	Target      string `json:"target,omitempty"`
	Artifact    string `json:"artifact,omitempty"`
}

func CommonSteps() []string {
	return []string{
		"unsafe promotion blocker suite",
		"bounds proof blocker suite",
		"memory fuzz oracle artifact gate",
		"RAM contract fuzz oracle artifact gate",
		"host leak blocker suite",
		"bootstrap",
		"version preflight",
		"short alias version",
		"formatter check examples lib runtime",
		"flow-only source scan",
		"targets json report",
		"doctor json report",
		"tetra check flow hello",
		"json diagnostic shape",
		"smoke list json report",
		"tetra test examples",
	}
}

func FullObligations() []Obligation {
	names := append(append([]string{"repo test script"}, CommonSteps()...),
		"tetra test json report", "host smoke linux-x64", "docs manifest diff", "docs verification",
		"safety readiness evidence", "ownership production audit", "performance report schema",
		"techempower report schemas", "lsp stdio smoke", "lsp json-rpc stdio",
		"tetra doc examples", "generated api docs", "eco dependency bundle vault",
	)
	obligations := make([]Obligation, 0, len(names)+8)
	for _, name := range names {
		disposition := Required
		if name == "performance report schema" || name == "techempower report schemas" {
			disposition = OptionalReport
		}
		row := Obligation{ID: name, Disposition: disposition, ResultMode: ResultGate}
		if name == "host smoke linux-x64" {
			row.Target = FullPlatform
			row.Artifact = "host-smoke.json"
			row.ResultMode = ResultRun
		}
		obligations = append(obligations, row)
	}
	for _, smoke := range []struct{ target, artifact string }{
		{"linux-x64", "linux-smoke.json"},
		{"macos-x64", "macos-smoke.json"},
		{"windows-x64", "windows-smoke.json"},
		{"wasm32-wasi", "wasm32-wasi-artifact-smoke.json"},
		{"wasm32-web", "wasm32-web-artifact-smoke.json"},
	} {
		obligations = append(obligations, Obligation{
			ID: "cross-target build smoke " + smoke.target, Disposition: Required,
			ResultMode: ResultBuild, Target: smoke.target, Artifact: smoke.artifact,
		})
	}
	for _, name := range []string{
		"wasm32-wasi smoke schema", "wasm32-web smoke schema", "tooling summary aggregation",
	} {
		obligations = append(obligations, Obligation{
			ID: name, Disposition: Required, ResultMode: ResultGate,
		})
	}
	return obligations
}

func FullStepIDs() []string {
	obligations := FullObligations()
	ids := make([]string, 0, len(obligations))
	for _, row := range obligations {
		ids = append(ids, row.ID)
	}
	return ids
}

func StabilizationStepIDs() []string {
	return []string{
		"Memory functional and Surface 2 truth gate",
		"compiler pipeline focused gate",
		"frontend callable focused gate",
		"safety runtime focused gate",
		"lowering ir focused gate",
		"wasm ui focused gate",
		"eco dx focused gate",
		"lsp docs validators focused gate",
		"wasi runner smoke",
		"web runtime browser smoke",
		"api diff review artifact",
		"working tree whitespace audit",
	}
}

func (p Plan) HasFullStepIDs() bool {
	return slices.Equal(p.RequiredSteps, FullStepIDs())
}

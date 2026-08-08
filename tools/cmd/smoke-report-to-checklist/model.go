package main

type smokeCaseReport struct {
	Name               string `json:"name"`
	SrcPath            string `json:"src_path"`
	OutPath            string `json:"out_path,omitempty"`
	ExpectedExit       int    `json:"expected_exit"`
	Unsupported        bool   `json:"unsupported,omitempty"`
	ExpectedDiagnostic string `json:"expected_diagnostic,omitempty"`
	Diagnostic         string `json:"diagnostic,omitempty"`
	ActualExit         *int   `json:"actual_exit,omitempty"`
	Ran                bool   `json:"ran"`
	Pass               bool   `json:"pass"`
	Error              string `json:"error,omitempty"`
}

type islandsDebugScopeRow struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	CaseName string `json:"case_name,omitempty"`
	SrcPath  string `json:"src_path,omitempty"`
	Evidence string `json:"evidence"`
	Reason   string `json:"reason"`
}

type smokeReport struct {
	Timestamp         string                 `json:"timestamp"`
	Target            string                 `json:"target"`
	BuildOnly         bool                   `json:"build_only,omitempty"`
	Runner            string                 `json:"runner,omitempty"`
	Host              string                 `json:"host"`
	Version           string                 `json:"version"`
	GitHead           string                 `json:"git_head,omitempty"`
	IslandsDebug      bool                   `json:"islands_debug"`
	IslandsDebugScope []islandsDebugScopeRow `json:"islands_debug_scope,omitempty"`
	Total             *int                   `json:"total,omitempty"`
	Passed            *int                   `json:"passed,omitempty"`
	Failed            *int                   `json:"failed,omitempty"`
	Cases             []smokeCaseReport      `json:"cases"`
}

type checkboxUpdate struct {
	Contains string
	Checked  bool
}

const smokeReportArtifact = "tetra.release.v0_2_0.smoke-report.v1"

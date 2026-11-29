package main

import "tetra_language/tools/internal/verify/testallplan"

const (
	lineBreakRosterSchema = "tetra.verify.unicode17-line-break-roster.v1"
	lineBreakFamilyID     = "unicode17.line-break-runtime-batches"
)

type lineBreakRoster struct {
	Schema               string                 `json:"schema"`
	Profile              string                 `json:"profile"`
	Target               string                 `json:"target"`
	Mode                 string                 `json:"mode"`
	Scope                string                 `json:"scope"`
	ApprovedCommit       string                 `json:"approved_commit"`
	ApprovedTree         string                 `json:"approved_tree"`
	ParentRevisionSHA256 string                 `json:"parent_revision_sha256"`
	Environment          map[string]string      `json:"environment"`
	Inputs               []testallplan.Revision `json:"inputs"`
	CodecRevision        string                 `json:"codec_revision"`
	CodecSHA256          string                 `json:"codec_sha256"`
	FixturePath          string                 `json:"fixture_path"`
	Fixture              lineBreakDigestPin     `json:"fixture"`
	Checker              lineBreakDigestPin     `json:"checker"`
	CheckerClosureSHA256 string                 `json:"checker_closure_sha256"`
	Batches              []lineBreakBatch       `json:"batches"`
}

type lineBreakDigestPin struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type lineBreakBatch struct {
	CaseID string             `json:"case_id"`
	First  int                `json:"first"`
	Rows   int                `json:"rows"`
	Frame  lineBreakDigestPin `json:"frame"`
	Status string             `json:"status"`
	Exit   int                `json:"exit"`
}

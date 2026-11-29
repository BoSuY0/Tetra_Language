package testallplan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

const (
	SchemaV3                 = "tetra.test-all.shadow-plan.v3"
	NestedInventorySchema    = "tetra.verify.nested-inventory.v1"
	ColdSoakProfile          = "cold.sharded-historical-soaks"
	ExactMemoryProfile       = "historical-exact-memory"
	ExhaustiveUnicodeProfile = "unicode17-release-conformance"
	ChildNativeReport        = "native-suite-report"
	ChildRejection           = "rejection"
)

type NestedPlan struct {
	Plan
	NestedInventory NestedInventory `json:"nested_inventory"`
}

type NestedInventory struct {
	Schema         string        `json:"schema"`
	ApprovedCommit string        `json:"approved_commit"`
	ApprovedTree   string        `json:"approved_tree"`
	Profile        string        `json:"profile"`
	Platform       string        `json:"platform"`
	Families       []ChildFamily `json:"families"`
	Unresolved     []string      `json:"unresolved"`
}

type ChildFamily struct {
	ID             string            `json:"id"`
	ParentStep     string            `json:"parent_step"`
	Protocol       string            `json:"protocol"`
	Coverage       string            `json:"coverage,omitempty"`
	RevisionSHA256 string            `json:"revision_sha256"`
	SnapshotSHA256 string            `json:"snapshot_sha256,omitempty"`
	Inputs         []Revision        `json:"inputs"`
	Environment    map[string]string `json:"environment,omitempty"`
	Required       []Child           `json:"required"`
	Pending        []string          `json:"pending,omitempty"`
}

type Revision struct {
	Path string `json:"path"`
	OID  string `json:"git_oid"`
}

type Child struct {
	ID         string `json:"id"`
	ResultMode string `json:"result_mode"`
	Target     string `json:"target"`
	Artifact   string `json:"artifact,omitempty"`
	Assertion  string `json:"assertion,omitempty"`
	SkipReason string `json:"skip_reason,omitempty"`
}

func (f ChildFamily) Digest() (string, error) {
	f.RevisionSHA256 = ""
	raw, err := json.Marshal(f)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}

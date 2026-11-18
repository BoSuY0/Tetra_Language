// Package proof evaluates evidence only for tests named by the caller.
package proof

import (
	"fmt"
	"io"
	"strconv"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/maps"
)

type replayEntry struct {
	Index        *int    `json:"index"`
	Entry        *string `json:"entry"`
	Status       *string `json:"status"`
	Unrecordable *bool   `json:"unrecordable"`
	Reason       *string `json:"reason"`
	IRDiff       string  `json:"ir_diff"`
}

type replayTest struct {
	Test         *string       `json:"test"`
	InsideRecord *bool         `json:"inside_record"`
	Reason       *string       `json:"reason"`
	Entries      []replayEntry `json:"entries"`
}

// ReplayReport is produced by compiler/cmd/test-build-replay. Missing fields,
// duplicate identities, unknown attribution, and unknown statuses are refusals.
type ReplayReport struct {
	Schema *string      `json:"schema"`
	Mode   *string      `json:"mode"`
	Tests  []replayTest `json:"tests"`
}

func ReadReplay(r io.Reader) (ReplayReport, error) {
	var report ReplayReport
	raw, err := io.ReadAll(r)
	if err != nil {
		return ReplayReport{}, err
	}
	if err := strictjson.DecodeExtensible(raw, &report, strictjson.UnlimitedLimits()); err != nil {
		return ReplayReport{}, err
	}
	if err := report.validate(); err != nil {
		return ReplayReport{}, err
	}
	return report, nil
}

func (r ReplayReport) validate() error {
	if r.Schema == nil || *r.Schema != "tetra.test.build-replay.v1" || r.Mode == nil ||
		(*r.Mode != "shadow" && *r.Mode != "replay") || len(r.Tests) == 0 {
		return fmt.Errorf("incomplete replay report")
	}
	seen := make(map[string]bool)
	indices := make(map[int]bool)
	for _, test := range r.Tests {
		if test.Test == nil || !maps.CanonicalTestID(*test.Test) ||
			test.InsideRecord == nil || test.Reason == nil || seen[*test.Test] {
			return fmt.Errorf("missing, duplicate, or unknown test attribution")
		}
		seen[*test.Test] = true
		for _, entry := range test.Entries {
			if entry.Index == nil || *entry.Index < 0 || indices[*entry.Index] ||
				entry.Entry == nil || *entry.Entry == "" || entry.Status == nil ||
				entry.Unrecordable == nil || entry.Reason == nil {
				return fmt.Errorf("incomplete or duplicate replay entry")
			}
			indices[*entry.Index] = true
			switch *entry.Status {
			case "equal", "shadow_equal", "changed", "unrecordable":
			default:
				return fmt.Errorf("unknown replay status %q", *entry.Status)
			}
		}
	}
	return nil
}

func (r ReplayReport) equal(testID string) bool {
	if r.validate() != nil || *r.Mode != "replay" {
		return false
	}
	for _, test := range r.Tests {
		if *test.Test != testID {
			continue
		}
		if !*test.InsideRecord || *test.Reason != "" || len(test.Entries) == 0 {
			return false
		}
		for _, entry := range test.Entries {
			if *entry.Unrecordable || *entry.Reason != "" || *entry.Status != "equal" {
				return false
			}
		}
		return true
	}
	return false
}

type ReplayChange struct {
	TestID string `json:"test_id"`
	Index  int    `json:"index"`
	Entry  string `json:"entry"`
	IRDiff string `json:"ir_diff,omitempty"`
}

// Changes exposes changed entries and their diff paths without asserting a claim.
func (r ReplayReport) Changes() ([]ReplayChange, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	var changes []ReplayChange
	for _, test := range r.Tests {
		for _, entry := range test.Entries {
			if *entry.Status == "changed" && !*entry.Unrecordable {
				changes = append(changes, ReplayChange{TestID: *test.Test, Index: *entry.Index,
					Entry: *entry.Entry, IRDiff: entry.IRDiff})
			}
		}
	}
	return changes, nil
}

type Claim struct {
	Kind                   string          // "no-output-change" or "only-programs-using"
	Feature                string          // Required for only-programs-using.
	FeatureUse             map[string]bool // Keys are test ID + "#" + replay entry index.
	UsageComplete          bool
	ReplayCoverageComplete bool
}

type ClaimResult struct {
	Status    string   `json:"status"` // "holds", "violated", or "unknown"
	Reason    string   `json:"reason,omitempty"`
	Offenders []string `json:"offenders,omitempty"`
}

// CheckClaim examines every replay entry, regardless of later test results.
func CheckClaim(report ReplayReport, claim Claim) ClaimResult {
	if err := report.validate(); err != nil {
		return ClaimResult{Status: "unknown", Reason: err.Error()}
	}
	if claim.Kind != "no-output-change" && claim.Kind != "only-programs-using" {
		return ClaimResult{Status: "unknown", Reason: "unknown claim"}
	}
	if claim.Kind == "only-programs-using" &&
		(claim.Feature == "" || !claim.UsageComplete || claim.FeatureUse == nil) {
		return ClaimResult{Status: "unknown", Reason: "feature-use evidence is incomplete"}
	}
	unknown := !claim.ReplayCoverageComplete
	var offenders []string
	for _, test := range report.Tests {
		if len(test.Entries) == 0 || (*test.InsideRecord && *test.Reason != "") ||
			(!*test.InsideRecord && *test.Reason != "output digest changed") {
			unknown = true
		}
		for _, entry := range test.Entries {
			id := *test.Test + "#" + strconv.Itoa(*entry.Index)
			if *entry.Reason != "" {
				unknown = true
			}
			if *entry.Unrecordable || *entry.Status == "unrecordable" {
				unknown = true
				continue
			}
			if *entry.Status != "changed" {
				continue
			}
			if claim.Kind == "no-output-change" {
				offenders = append(offenders, id)
				continue
			}
			uses, ok := claim.FeatureUse[id]
			if !ok {
				unknown = true
			} else if !uses {
				offenders = append(offenders, id)
			}
		}
	}
	if len(offenders) > 0 {
		return ClaimResult{Status: "violated", Offenders: offenders}
	}
	if unknown {
		return ClaimResult{Status: "unknown", Reason: "replay or feature-use evidence is incomplete"}
	}
	return ClaimResult{Status: "holds"}
}

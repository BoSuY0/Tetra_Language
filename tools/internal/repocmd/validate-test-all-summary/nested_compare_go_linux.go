//go:build linux

package command

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

type canonicalGoComparison struct {
	Bound                  bool   `json:"capture_bound"`
	Coverage               string `json:"coverage"`
	SnapshotSHA256         string `json:"snapshot_sha256"`
	FamilyRevision         string `json:"family_revision_sha256"`
	ExitCode               *int   `json:"invocation_exit_code,omitempty"`
	ReportedStdoutSHA256   string `json:"reported_stdout_sha256,omitempty"`
	ReportedStreamComplete *bool  `json:"reported_stream_complete,omitempty"`
	Reason                 string `json:"reason,omitempty"`
}

type canonicalGoComparisonReceipt struct {
	canonicalGoReceipt
	Rows     []json.RawMessage `json:"terminals"`
	Complete *bool             `json:"stream_complete"`
}

func appendCanonicalGoComparison(
	dir *os.Root, expected captureState, family testallplan.ChildFamily, result *nestedComparison,
) {
	meta := &canonicalGoComparison{
		Coverage: family.Coverage, SnapshotSHA256: family.SnapshotSHA256,
		FamilyRevision: family.RevisionSHA256,
	}
	result.CanonicalGo = meta
	result.Gaps = append(result.Gaps, "canonical.go retains a digest, not revalidated stdout events")
	if family.Coverage == testallplan.GoRosterSubset {
		result.Gaps = append(result.Gaps, "canonical.go covers only a known subset")
	}
	roster, _ := canonicalGoRoster(expected)
	var rows map[nestedChildKey]canonicalGoRow
	qualified := false
	switch {
	case roster == nil || len(family.Pending) != 0:
		meta.Reason = "unsupported planned canonical Go roster"
	case dir == nil:
		meta.Reason = "canonical Go capture directory unavailable"
	default:
		rows, qualified = loadCanonicalGoComparison(dir, expected, roster, meta)
	}
	if meta.Reason != "" {
		result.Gaps = append(result.Gaps, meta.Reason)
	}
	passes := make(map[nestedChildKey]bool)
	packagesWithCasePass := make(map[string]bool)
	if qualified {
		for _, child := range family.Required {
			key := nestedChildKey{FamilyID: family.ID, ID: child.ID}
			row := rows[key]
			if child.SkipReason == "" && row.Status == "pass" && !strings.Contains(row.Test, "/") {
				passes[key] = true
			}
		}
		for key := range passes {
			row := rows[key]
			parent := nestedChildKey{FamilyID: family.ID, ID: "go-package/" + row.Package}
			if row.Test != "" && !strings.Contains(row.Test, "/") && passes[parent] &&
				rows[parent].ResultMode == testallplan.GoPackageTerminal {
				packagesWithCasePass[row.Package] = true
			}
		}
	}
	for _, child := range family.Required {
		key := nestedChildKey{FamilyID: family.ID, ID: child.ID}
		row := rows[key]
		report := nestedChildComparison{
			nestedChildKey: key, RevisionSHA256: family.RevisionSHA256,
			ResultMode: child.ResultMode, Target: child.Target, Status: "incomplete",
		}
		parent := nestedChildKey{FamilyID: family.ID, ID: "go-package/" + row.Package}
		switch {
		case child.ResultMode == testallplan.ResultBuild:
			report.Reason = "canonical Go test receipt does not establish a build-only terminal"
		case meta.ExitCode != nil && *meta.ExitCode != 0 && row.Status == "fail" &&
			row.Action == "fail" && row.Reason == "":
			report.Status, report.Reason = "reported-fail", "bound canonical Go producer reported failure"
			result.LocalStatus = "fail"
		case passes[key] && packagesWithCasePass[row.Package] && passes[parent]:
			report.Status, report.Reason = "reported-pass", "matching receipt; stdout bytes unavailable"
		default:
			report.Reason = "no qualifying canonical Go terminal report"
		}
		result.Children = append(result.Children, report)
	}
}

func loadCanonicalGoComparison(
	dir *os.Root, expected captureState, roster *canonicalGoReceipt, meta *canonicalGoComparison,
) (map[nestedChildKey]canonicalGoRow, bool) {
	var state captureState
	if readNestedJSON(dir, "plan.json", &state) != nil || state.PlanSHA != expected.PlanSHA ||
		!reflect.DeepEqual(state.Plan, expected.Plan) ||
		!reflect.DeepEqual(state.Nested, expected.Nested) {
		meta.Reason = "canonical Go capture state does not match the independently pinned plan"
		return nil, false
	}
	var obs canonicalGoComparisonReceipt
	if readNestedJSON(dir, canonicalGoObservation, &obs) != nil || obs.Schema != roster.Schema ||
		obs.captureIdentity != roster.captureIdentity || obs.FamilyRevision != roster.FamilyRevision ||
		obs.Rows == nil || len(obs.Rows) > canonicalGoMaxIdentities || obs.Complete == nil {
		meta.Reason = "canonical Go observation is unavailable or does not bind this attempt and family"
		return nil, false
	}
	meta.Bound = true
	if obs.Reason == "sharded" && len(obs.Argv) == 0 && obs.Exit == nil && obs.RawSHA256 == "" {
		meta.Reason = "sharded canonical Go observation does not qualify as the approved unsharded run"
		return nil, false
	}
	wantEnv := maps.Clone(canonicalGoEnv)
	wantEnv["GOVERSION"] = canonicalGoEnv["GOTOOLCHAIN"]
	if !slices.Equal(obs.Argv, canonicalGoArgv) || !maps.Equal(obs.Environment, wantEnv) ||
		len(obs.Unmatched) != 0 || !nestedCommandExit(obs.Exit) ||
		!protectedSHA256(obs.RawSHA256) || obs.RawSHA256 == fmt.Sprintf("%x", sha256.Sum256(nil)) {
		meta.Reason = "canonical Go invocation, environment, process exit or stdout digest is unbound"
		return nil, false
	}
	switch obs.Reason {
	case "":
		if !*obs.Complete || *obs.Exit != 0 {
			meta.Reason = "canonical Go invocation status conflicts with its process exit or stream"
		}
	case "invocation-failed":
		if !*obs.Complete || *obs.Exit == 0 {
			meta.Reason = "canonical Go invocation status conflicts with its process exit or stream"
		}
	case "stream-incomplete":
		if *obs.Complete {
			meta.Reason = "canonical Go invocation status conflicts with its reported stream"
		}
	case "duplicate-invocation":
	default:
		meta.Reason = "canonical Go observation does not describe an established invocation"
	}
	if meta.Reason != "" {
		return nil, false
	}
	meta.ExitCode, meta.ReportedStdoutSHA256 = obs.Exit, obs.RawSHA256
	meta.ReportedStreamComplete = obs.Complete

	want := make(map[nestedChildKey]canonicalGoRow, len(roster.Terminals))
	for _, row := range roster.Terminals {
		want[nestedChildKey{FamilyID: row.FamilyID, ID: row.ID}] = row
	}
	rows := make(map[nestedChildKey]canonicalGoRow, len(want))
	seen := make(map[nestedChildKey]bool, len(want))
	projectionComplete := true
	conflict := false
	for _, raw := range obs.Rows {
		var key nestedChildKey
		if strictjson.DecodeExtensible(raw, &key, strictjson.DefaultLimits()) != nil ||
			want[key].ID == "" {
			projectionComplete = false
			continue
		}
		if seen[key] {
			delete(rows, key)
			projectionComplete = false
			continue
		}
		seen[key] = true
		var row canonicalGoRow
		if strictjson.Decode(raw, &row, strictjson.DefaultLimits()) != nil ||
			!validCanonicalGoProjection(row, want[key]) {
			projectionComplete = false
			continue
		}
		rows[key] = row
		conflict = conflict || (*obs.Exit == 0 && row.Status == "fail")
	}
	if !projectionComplete || len(rows) != len(want) {
		meta.Reason = "canonical Go projection has missing, unknown, duplicate or malformed rows"
	} else if conflict {
		meta.Reason = "reported canonical Go failure conflicts with a successful invocation"
	} else if obs.Reason != "" {
		meta.Reason = "canonical Go producer reported " + obs.Reason
	}
	return rows, meta.Reason == ""
}

func validCanonicalGoProjection(row, want canonicalGoRow) bool {
	if row.FamilyID != want.FamilyID || row.ID != want.ID || row.ResultMode != want.ResultMode ||
		row.Target != want.Target || row.Package != want.Package || row.Test != want.Test {
		return false
	}
	switch row.Status {
	case "pass", "fail":
		return row.Action == row.Status && row.Reason == ""
	case "incomplete":
		return row.Action == "" || row.Action == "pass" || row.Action == "fail" || row.Action == "skip"
	default:
		return false
	}
}

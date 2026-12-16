//go:build linux

package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const retainedIndexV5Schema = "tetra.test-all.original-index.v5"

type retainedCGOOriginals struct {
	FamilyID    string              `json:"family_id"`
	Revision    string              `json:"family_revision_sha256"`
	Target      string              `json:"target"`
	CaseIDs     []string            `json:"case_ids"`
	Storage     string              `json:"storage_status"`
	GoGroupExit *int                `json:"go_group_exit_code,omitempty"`
	Binding     retainedOriginalRef `json:"binding"`
	Invocation  retainedOriginalRef `json:"invocation"`
	Stdout      retainedOriginalRef `json:"stdout"`
	StdoutSize  int                 `json:"stdout_size,omitempty"`
	Gaps        []string            `json:"gaps"`
}

func joinRetainedCGO(plan testallplan.NestedPlan, binding retainedIndexBinding,
	group retainedCGOOriginals,
	read func(retainedOriginalRef, int64) ([]byte, bool), result *protectedV3JoinedOriginals,
) {
	gap := func(reason string) {
		result.gaps = append(result.gaps, "cgo originals: "+reason)
	}
	family := nestedFamily(captureState{Nested: &plan.NestedInventory}, nestedCGOFamily)
	ids := []string{
		"./compiler/driver/TestAutoIslandStandaloneRunsNatively",
		"./compiler/tests/memory/TestAutoIslandClosedSourceRouteV2Native",
		"./compiler/tests/memory/TestStandaloneStaticV2AutoClosedIslandCGO1PreWriteRefusal",
		"./compiler/tests/memory/TestExplicitIslandStaticRouteV2CGO1PreWriteRefusal",
	}
	gaps := []string{"named-cgo-terminals-not-retained", "child-numeric-exit-unavailable",
		"compiler-raw-error-unavailable", "compiler-native-process-exit-unavailable",
		"qualification-not-evaluated"}
	revision, err := family.Digest()
	if family.ID != nestedCGOFamily || family.ParentStep != "repo test script" ||
		!supportedCaptureFamily(family) || len(family.Pending) != 0 ||
		err != nil || revision != family.RevisionSHA256 || group.Revision != revision ||
		group.FamilyID != family.ID || group.Target != binding.Target ||
		group.Target != testallplan.FullPlatform || plan.Mode != "full" ||
		plan.Profile != testallplan.FullProfile || len(group.CaseIDs) != len(ids) ||
		!slices.Equal(group.Gaps, gaps) {
		gap("index or planned group is unbound")
		return
	}
	for i, child := range family.Required {
		if !slices.Contains(ids, child.ID) || group.CaseIDs[i] != child.ID {
			gap("index or planned case order is unbound")
			return
		}
	}
	result.gaps = append(result.gaps, gaps...)
	refs := [...]retainedOriginalRef{group.Binding, group.Invocation, group.Stdout}
	names := [...]string{captureDir + "/" + cgoOriginalBinding,
		captureDir + "/nested-cgo-invocation.json", captureDir + "/nested-artifacts/" + cgoOriginalStream}
	available, notDelivered := 0, 0
	for i, ref := range refs {
		switch {
		case ref == (retainedOriginalRef{Name: names[i], Missing: "cgo-bundle-unavailable"}):
			notDelivered++
		case validRetainedNativeGroupRef(ref, names[i]):
			if ref.StoredAs != "" {
				available++
			}
		default:
			gap("invalid original references")
			return
		}
	}
	limits := strictjson.DefaultLimits()
	if (notDelivered != 0 && notDelivered != len(refs)) ||
		(group.Stdout.StoredAs != "") != (group.StdoutSize > 0) ||
		group.StdoutSize < 0 || group.StdoutSize > limits.MaxInputBytes {
		gap("inconsistent original availability")
		return
	}
	if available != len(refs) {
		if group.Storage != "incomplete" || group.GoGroupExit != nil {
			gap("inconsistent storage status or group wait")
			return
		}
		gap("bundle unavailable or incomplete")
		return
	}
	if group.Storage != "retained" || group.GoGroupExit == nil ||
		*group.GoGroupExit < 0 || *group.GoGroupExit > 255 {
		gap("inconsistent storage status or group wait")
		return
	}
	var raw [3][]byte
	for i, ref := range refs {
		limit := int64(retainedOriginalLimit)
		if i == 2 {
			limit = int64(group.StdoutSize)
		}
		data, ok := read(ref, limit)
		if !ok {
			gap("exact retained bytes unavailable")
			return
		}
		raw[i] = data
	}
	var receipt struct {
		cgoOriginalReceipt
		Exit *int `json:"exit_code"`
	}
	var invocation struct {
		cgoCaptureInvocation
		Exit *int `json:"exit_code"`
	}
	identity := captureIdentity{Identity: binding.Identity, PlanSHA: binding.PlanSHA256}
	argv := cgoCaptureArgv(family)
	matches := func(inv cgoCaptureInvocation, exit *int) bool {
		return inv.captureIdentity == identity && inv.Target == group.Target &&
			len(inv.Environment) == 1 && inv.Environment["CGO_ENABLED"] == "1" &&
			slices.Equal(inv.Argv, argv) && exit != nil && *exit == *group.GoGroupExit
	}
	if strictjson.Decode(raw[0], &receipt, limits) != nil ||
		receipt.Schema != "tetra.test-all.cgo-original.v1" ||
		!matches(receipt.cgoCaptureInvocation, receipt.Exit) ||
		receipt.FamilyID != family.ID || receipt.FamilyRevision != revision ||
		!slices.Equal(receipt.CaseIDs, group.CaseIDs) ||
		strictjson.Decode(raw[1], &invocation, limits) != nil ||
		!matches(invocation.cgoCaptureInvocation, invocation.Exit) ||
		receipt.Stdout.Path != names[2] || receipt.Stdout.SHA256 != group.Stdout.SHA256 ||
		receipt.Stdout.Size != group.StdoutSize || len(raw[2]) != group.StdoutSize ||
		!readCGOEvents(raw[2], nil) {
		gap("retained binding, invocation or stdout does not match the pinned group")
		return
	}
	gap(fmt.Sprintf("exact retained group observed (Go group wait %d), without qualification",
		*group.GoGroupExit))
	result.cgoNamedObservations = &protectedCGONamedObservations{
		Identity: binding.Identity, PlanSHA256: binding.PlanSHA256, FamilyID: family.ID,
		Revision: revision, Target: group.Target, CGOEnabled: invocation.Environment["CGO_ENABLED"],
		StdoutSHA256: group.Stdout.SHA256, Argv: argv, Rows: observeRetainedCGONames(family, raw[2]),
	}
}

func observeRetainedCGONames(family testallplan.ChildFamily, stdout []byte) []protectedCGONamedRow {
	type name struct{ pkg, test string }
	rows := make([]protectedCGONamedRow, len(family.Required))
	byName := make(map[name]*protectedCGONamedRow, len(rows))
	for i, child := range family.Required {
		pkg, test, _ := cgoChildName(child)
		rows[i] = protectedCGONamedRow{ID: child.ID, Package: pkg, Test: test, Status: cgoNamedMissing}
		byName[name{pkg, test}] = &rows[i]
	}
	limits := strictjson.DefaultLimits()
	for start, end := 0, 0; start < len(stdout); start = end {
		length := bytes.IndexByte(stdout[start:], '\n') + 1
		if length == 0 {
			break
		}
		end = start + length
		line := stdout[start:end:end]
		event, unavailable := exactRetainedCGOEvent(line, limits)
		if unavailable != "" {
			for i := range rows {
				rows[i].Status = unavailable
			}
			break
		}
		row := byName[name{event.Package, event.Test}]
		if row == nil || row.Status == cgoNamedIncompatible || row.Status == cgoNamedAmbiguous {
			continue
		}
		var slot **protectedCGORawEvent
		switch event.Action {
		case "run":
			slot = &row.Start
		case "pass", "fail", "skip":
			slot = &row.Terminal
		case "output", "pause", "cont":
			continue
		default:
			row.Status = cgoNamedIncompatible
			continue
		}
		if *slot != nil {
			row.Status = cgoNamedAmbiguous
			continue
		}
		*slot = &protectedCGORawEvent{Action: event.Action, Start: start, End: end,
			SHA256: providerWitnessDigest(line), raw: line}
	}
	for i := range rows {
		row := &rows[i]
		if row.Status == cgoNamedMissing && row.Terminal != nil {
			if row.Start != nil && row.Start.End <= row.Terminal.Start {
				row.Status = cgoNamedObserved
			} else {
				row.Status = cgoNamedIncompatible
			}
		}
		if row.Status != cgoNamedObserved {
			row.Start, row.Terminal = nil, nil
		}
	}
	return rows
}

func exactRetainedCGOEvent(line []byte, limits strictjson.Limits) (cgoStreamEvent,
	protectedCGONamedStatus) {
	var fields map[string]json.RawMessage
	if strictjson.Decode(line, &fields, limits) != nil {
		return cgoStreamEvent{}, cgoNamedIncompatible
	}
	for key := range fields {
		switch key {
		case "Action", "Package", "Test":
			continue
		}
		if strings.EqualFold(key, "Action") || strings.EqualFold(key, "Package") ||
			strings.EqualFold(key, "Test") {
			return cgoStreamEvent{}, cgoNamedAmbiguous
		}
	}
	var event cgoStreamEvent
	for _, field := range []struct {
		key   string
		value *string
	}{
		{"Action", &event.Action}, {"Package", &event.Package}, {"Test", &event.Test},
	} {
		raw := fields[field.key]
		if len(raw) == 0 || raw[0] != '"' || strictjson.Decode(raw, field.value, limits) != nil {
			return cgoStreamEvent{}, ""
		}
	}
	return event, ""
}

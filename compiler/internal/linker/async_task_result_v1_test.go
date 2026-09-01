package linker

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
)

func TestLinkerAuthenticatesTaskResultTOBJv8UnionBeforeCodeSelection(t *testing.T) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementTaskResultV1,
	)
	if err != nil {
		t.Fatalf("Task-result requirement profile: %v", err)
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "app.async", RequirementProfile: &profile,
		Code:    []byte{0xc3},
		Symbols: []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1}},
	}
	result, err := linkcore.LinkX64Objects(
		[]*tobj.Object{object}, "main", []byte{0xe8, 0, 0, 0, 0}, 1, 0,
	)
	if err != nil {
		t.Fatalf("link Task-result TOBJ v8: %v", err)
	}
	if !result.ObjectContractProfile.HasRequirement(tobj.ObjectRequirementTaskResultV1) ||
		!result.ObjectContractProfile.HasRow(tobj.ObjectContractTaskResultHeaderV1) {
		t.Fatalf("linker union omitted Task-result contract: %#v", result.ObjectContractProfile)
	}
	const want = "sha256:591668f1d210e217c10f75cf769453a8b49746b8eceb10d17fc1d10831dcd4aa"
	for _, row := range result.ObjectContractProfile.Rows {
		if row.Kind == tobj.ObjectContractTaskResultHeaderV1 &&
			tobj.FormatContractDigest(row.Digest) != want {
			t.Fatalf("linker Task-result digest = %q, want %q", tobj.FormatContractDigest(row.Digest), want)
		}
	}

	badProfile := tobj.CloneObjectRequirementProfileV1(profile)
	for index, row := range badProfile.Rows {
		if row.Kind == tobj.ObjectContractTaskResultHeaderV1 {
			badProfile.Rows = append(badProfile.Rows[:index:index], badProfile.Rows[index+1:]...)
			break
		}
	}
	missingRow := *object
	missingRow.RequirementProfile = &badProfile
	if _, err := linkcore.LinkX64Objects(
		[]*tobj.Object{&missingRow}, "main", []byte{0xe8, 0, 0, 0, 0}, 1, 0,
	); err == nil || !strings.Contains(err.Error(), tobj.StaleObjectRebuildRequiredDiagnosticV1) {
		t.Fatalf("missing Task-result row error = %v, want stable rebuild diagnostic", err)
	}

	stale := *object
	stale.Version = 7
	if _, err := linkcore.LinkX64Objects(
		[]*tobj.Object{&stale}, "main", []byte{0xe8, 0, 0, 0, 0}, 1, 0,
	); err == nil || !strings.Contains(err.Error(), tobj.StaleObjectRebuildRequiredDiagnosticV1) {
		t.Fatalf("mixed TOBJ v7 error = %v, want stable rebuild diagnostic", err)
	}
}

package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"tetra_language/tools/internal/verify/testallplan"
)

const (
	lineBreakParent  = goUnicodePrefix + "TestSurfaceTextUnicode17OfficialLineBreakExhaustiveRuntime"
	lineBreakFixture = "tools/unicodegen/testdata/17.0.0/LineBreakTest.txt.gz"
	unicodeBatchGap  = "dynamic Unicode batches and other release gates"
)

var lineBreakRevision = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

type lineBreakReleaseInventory struct {
	testallplan.NestedInventory
	LineBreakExpectations *lineBreakRoster `json:"line_break_expectations"`
}

var lineBreakSupportedInputs = []testallplan.Revision{
	{Path: "compiler/tests/semantics/surface_text_unicode_conformance_test.go",
		OID: "2650984bdcb828e53d006479a0df8c8e1f64feb3"},
	{Path: "compiler/tests/semantics/surface_text_unicode_conformance_runner_test.go",
		OID: "e22531acbf19bdf01f7b0e5579f8a2468b9e52b6"},
	{Path: "compiler/tests/semantics/surface_text_unicode_fixture_test.go",
		OID: "73197d4e294e209a9adad27d5f9d9515877c8219"},
	{Path: "compiler/tests/semantics/surface_text_unicode_facts_test.go",
		OID: "7503c7cd1910ecd71204299e0af0332f77b1538d"},
	{Path: "compiler/tests/semantics/testdata/surface_text_unicode_line_break.t4",
		OID: "0a7f99e0d69a6501dca6475956dca62560d16b9a"},
	{Path: "compiler/tests/semantics/testdata/surface_text_unicode_runner.t4",
		OID: "0f2c92befab019204d68a089c6abc5a8dcc3ef32"},
	{Path: "compiler/tests/semantics/testdata/surface_text_unicode_status.t4",
		OID: "c70ec62ed77fc76844b12466cb71c5a74818d1e0"},
	{Path: "docs/contracts/surface/text-semantic-input-lock.v1.json",
		OID: "7c78e60d47778d4a56db9d4811d887ce5c768fea"},
	{Path: "tools/internal/verify/unicodefacts/model.go",
		OID: "b4b5bef4b6564f30737d3e15a73fd92556b29378"},
	{Path: "tools/internal/verify/unicodefacts/reconcile_linux.go",
		OID: "4978171cb838d4fd8c180eaf659e7473dba4d470"},
	{Path: lineBreakFixture, OID: "84a43e69571a713c53066caf490139b3b2a5d7b7"},
}

func addApprovedLineBreakRoster(ctx context.Context, root, file, digest string,
	result *lineBreakReleaseInventory,
) error {
	inventory := &result.NestedInventory
	var roster lineBreakRoster
	if err := readPinnedGoRosterJSON(file, digest, "LineBreak roster", &roster); err != nil {
		return err
	}
	if inventory.Profile != testallplan.ExhaustiveUnicodeProfile || inventory.Platform !=
		testallplan.FullPlatform ||
		len(inventory.Families) != 1 || result.LineBreakExpectations != nil ||
		!slices.Equal(inventory.Unresolved, []string{unicodeBatchGap}) {
		return fmt.Errorf("LineBreak roster requires the standalone Unicode release inventory")
	}
	source := inventory.Families[0]
	wantParent := testallplan.Child{ID: lineBreakParent, Target: inventory.Platform,
		ResultMode: testallplan.ResultRun}
	if source.ID != inventory.Profile || source.ParentStep != inventory.Profile ||
		!slices.Contains(source.Required, wantParent) ||
		roster.Schema != lineBreakRosterSchema || roster.Profile != inventory.Profile ||
		roster.Target != inventory.Platform || roster.Mode != wantParent.ResultMode || roster.Scope !=
		"whole-file" ||
		roster.ApprovedCommit != inventory.ApprovedCommit || roster.ApprovedTree !=
		inventory.ApprovedTree ||
		roster.ParentRevisionSHA256 != source.RevisionSHA256 || !maps.Equal(roster.Environment,
		source.Environment) {
		return fmt.Errorf("LineBreak roster does not bind the approved parent and exact profile scope")
	}
	if !lineBreakRevision.MatchString(roster.CodecRevision) || !goRosterDigest.MatchString(
		roster.CodecSHA256) ||
		!goRosterDigest.MatchString(roster.CheckerClosureSHA256) || !lineBreakDigest(roster.Checker, 1,
		64<<20) ||
		roster.FixturePath != lineBreakFixture || !lineBreakDigest(roster.Fixture, 1, 1<<20) {
		return fmt.Errorf("LineBreak roster lacks a pinned codec, fixture, or checker closure")
	}
	inputs := slices.Clone(source.Inputs)
	for _, pin := range lineBreakSupportedInputs {
		raw, err := gitRead(ctx, root, nil, "ls-tree", inventory.ApprovedTree, "--", pin.Path)
		if err != nil || string(raw) != "100644 blob "+pin.OID+"\t"+pin.Path+"\n" {
			return fmt.Errorf("unsupported approved LineBreak source revision %q", pin.Path)
		}
		if !slices.Contains(inputs, pin) {
			inputs = append(inputs, pin)
		}
	}
	if !slices.Equal(roster.Inputs, inputs) {
		return fmt.Errorf(
			"LineBreak roster does not pin the exact source, detector, adapter and checker inputs")
	}
	raw, err := gitRead(ctx, root, nil, "show", inventory.ApprovedTree+":"+lineBreakFixture)
	if err != nil || int64(len(raw)) != roster.Fixture.Size ||
		fmt.Sprintf("%x", sha256.Sum256(raw)) != roster.Fixture.SHA256 {
		return fmt.Errorf("LineBreak fixture bytes do not match the approved roster")
	}
	const total, batchRows = 19_338, 4096
	if len(roster.Batches) != (total+batchRows-1)/batchRows {
		return fmt.Errorf("LineBreak roster does not cover the complete ordinary batch family")
	}
	family := testallplan.ChildFamily{
		ID: lineBreakFamilyID, ParentStep: source.ParentStep,
		Protocol: roster.Schema, SnapshotSHA256: digest, Inputs: inputs, Environment: source.Environment,
	}
	for i, batch := range roster.Batches {
		first := i * batchRows
		rows := min(batchRows, total-first)
		id := fmt.Sprintf("%s/%05d-%05d", wantParent.ID, first, first+rows-1)
		if batch.CaseID != id || batch.First != first || batch.Rows != rows ||
			batch.Exit != 42 || batch.Status != fmt.Sprintf("P%06x000000", rows) ||
			!lineBreakDigest(batch.Frame, 16+int64(rows)*7, 16+(256<<10)) {
			return fmt.Errorf("LineBreak roster has no exact expectation for planned case %q", id)
		}
		family.Required = append(family.Required, testallplan.Child{ID: id, Target: roster.Target,
			ResultMode: roster.Mode})
	}
	family.RevisionSHA256, err = family.Digest()
	if err != nil {
		return err
	}
	inventory.Families = append(inventory.Families, family)
	result.LineBreakExpectations = &roster
	inventory.Unresolved = []string{
		"dynamic BidiCharacter runtime batches",
		"native Unicode rejection call expectations",
		"other release gates",
	}
	return nil
}

func lineBreakDigest(d lineBreakDigestPin, minimum, maximum int64) bool {
	return d.Size >= minimum && d.Size <= maximum && goRosterDigest.MatchString(d.SHA256)
}

package main

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"tetra_language/tools/internal/verify/testallplan"
	"tetra_language/tools/internal/verify/unicodefacts"
)

const (
	bidiCharacterParent = goUnicodePrefix +
		"TestSurfaceTextUnicode17OfficialBidiCharacterExhaustiveRuntime"
	bidiCharacterRosterSchema  = "tetra.verify.unicode17-bidi-character-roster.v1"
	bidiCharacterFamilyID      = "unicode17.bidi-character-runtime-batches"
	bidiCharacterFixture       = "tools/unicodegen/testdata/17.0.0/BidiCharacterTest.txt.gz"
	bidiCharacterFixtureSize   = 409230
	bidiCharacterFixtureSHA256 = "9dc3ac3d145e65988da136d6d29f261fe1856c0cde3b5cf9f73107f35d5dbb9a"
)

var bidiCharacterCodecRevision = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

type bidiCharacterReleaseInventory struct {
	testallplan.NestedInventory
	BidiCharacterExpectations *bidiCharacterRoster `json:"bidi_character_expectations"`
}

type bidiCharacterRoster struct {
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
	Fixture              unicodefacts.Digest    `json:"fixture"`
	Checker              unicodefacts.Digest    `json:"checker"`
	CheckerClosureSHA256 string                 `json:"checker_closure_sha256"`
	Batches              []bidiCharacterBatch   `json:"batches"`
}

type bidiCharacterBatch struct {
	CaseID string              `json:"case_id"`
	First  int                 `json:"first"`
	Rows   int                 `json:"rows"`
	Frame  unicodefacts.Digest `json:"frame"`
	Status string              `json:"status"`
	Exit   int                 `json:"exit"`
}

var bidiCharacterSupportedInputs = []testallplan.Revision{
	{Path: "compiler/tests/semantics/surface_text_unicode_conformance_test.go",
		OID: "2650984bdcb828e53d006479a0df8c8e1f64feb3"},
	{Path: "compiler/tests/semantics/surface_text_unicode_conformance_runner_test.go",
		OID: "e22531acbf19bdf01f7b0e5579f8a2468b9e52b6"},
	{Path: "compiler/tests/semantics/surface_text_unicode_fixture_test.go",
		OID: "73197d4e294e209a9adad27d5f9d9515877c8219"},
	{Path: "compiler/tests/semantics/surface_text_unicode_facts_test.go",
		OID: "7503c7cd1910ecd71204299e0af0332f77b1538d"},
	{Path: "compiler/tests/semantics/testdata/surface_text_unicode_bidi.t4",
		OID: "6bcdbe46fd674d14f2fb5951187417ae81deb252"},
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
	{Path: bidiCharacterFixture, OID: "28bbdf5492a2527bd6b3fcd18a85564ec4bb39e1"},
}

func addApprovedBidiCharacterRoster(ctx context.Context, root, file, digest string,
	result *bidiCharacterReleaseInventory,
) error {
	inventory := &result.NestedInventory
	var roster bidiCharacterRoster
	if err := readPinnedGoRosterJSON(file, digest, "BidiCharacter roster", &roster); err != nil {
		return err
	}
	if inventory.Profile != testallplan.ExhaustiveUnicodeProfile || inventory.Platform !=
		testallplan.FullPlatform ||
		len(inventory.Families) != 1 || result.BidiCharacterExpectations != nil ||
		!slices.Equal(inventory.Unresolved, []string{unicodeBatchGap}) {
		return fmt.Errorf("BidiCharacter roster requires the standalone Unicode release inventory")
	}
	source := inventory.Families[0]
	parent := testallplan.Child{ID: bidiCharacterParent, Target: inventory.Platform,
		ResultMode: testallplan.ResultRun}
	switches := map[string]string{unicodeSwitch: "1", "TETRA_BIDI_CASE_START": "",
		"TETRA_BIDI_CASE_END": ""}
	if source.ID != inventory.Profile || source.ParentStep != inventory.Profile ||
		!slices.Contains(source.Required, parent) ||
		roster.Schema != bidiCharacterRosterSchema || roster.Profile != inventory.Profile ||
		roster.Target != parent.Target || roster.Mode != parent.ResultMode || roster.Scope !=
		unicodefacts.WholeFileScope ||
		roster.ApprovedCommit != inventory.ApprovedCommit || roster.ApprovedTree !=
		inventory.ApprovedTree ||
		roster.ParentRevisionSHA256 != source.RevisionSHA256 || !maps.Equal(roster.Environment,
		switches) ||
		!maps.Equal(source.Environment, switches) {
		return fmt.Errorf("BidiCharacter roster does not bind the whole-file parent and exact variant")
	}
	if !bidiCharacterCodecRevision.MatchString(roster.CodecRevision) || !goRosterDigest.MatchString(
		roster.CodecSHA256) ||
		!goRosterDigest.MatchString(roster.CheckerClosureSHA256) ||
		roster.Checker.Size < 1 || roster.Checker.Size > 64<<20 || !goRosterDigest.MatchString(
		roster.Checker.SHA256) {
		return fmt.Errorf("BidiCharacter roster lacks exact codec and checker closure pins")
	}
	if roster.FixturePath != bidiCharacterFixture || roster.Fixture.Size != bidiCharacterFixtureSize ||
		roster.Fixture.SHA256 != bidiCharacterFixtureSHA256 {
		return fmt.Errorf("BidiCharacter roster does not bind the supported compressed fixture")
	}
	inputs := slices.Clone(source.Inputs)
	for _, pin := range bidiCharacterSupportedInputs {
		raw, err := gitRead(ctx, root, nil, "ls-tree", inventory.ApprovedTree, "--", pin.Path)
		if err != nil || string(raw) != "100644 blob "+pin.OID+"\t"+pin.Path+"\n" {
			return fmt.Errorf("unsupported approved BidiCharacter source revision %q", pin.Path)
		}
		if !slices.Contains(inputs, pin) {
			inputs = append(inputs, pin)
		}
	}
	if !slices.Equal(roster.Inputs, inputs) {
		return fmt.Errorf(
			"BidiCharacter roster does not pin the exact source, detector, adapter and checker inputs")
	}
	const total, batchRows = 91_707, 4096
	if len(roster.Batches) != (total+batchRows-1)/batchRows {
		return fmt.Errorf(
			"BidiCharacter roster does not cover the complete ordinary whole-file batch family")
	}
	family := testallplan.ChildFamily{
		ID: bidiCharacterFamilyID, ParentStep: source.ParentStep, Protocol: roster.Schema,
		SnapshotSHA256: digest, Inputs: inputs, Environment: switches,
	}
	for i, batch := range roster.Batches {
		first := i * batchRows
		rows := min(batchRows, total-first)
		id := fmt.Sprintf("%s/%05d-%05d", parent.ID, first, first+rows-1)
		if batch.CaseID != id || batch.First != first || batch.Rows != rows ||
			batch.Exit != 42 || batch.Status != fmt.Sprintf("P%06x000000", rows) ||
			batch.Frame.Size < 16+int64(rows)*8 || batch.Frame.Size > 16+(256<<10) ||
			!goRosterDigest.MatchString(batch.Frame.SHA256) {
			return fmt.Errorf("BidiCharacter roster has no exact expectation for planned case %q", id)
		}
		family.Required = append(family.Required, testallplan.Child{ID: id, Target: roster.Target,
			ResultMode: roster.Mode})
	}
	revision, err := family.Digest()
	if err != nil {
		return err
	}
	family.RevisionSHA256 = revision
	inventory.Families = append(inventory.Families, family)
	result.BidiCharacterExpectations = &roster
	inventory.Unresolved = []string{
		"dynamic LineBreak runtime batches",
		"native Unicode rejection call expectations",
		"BidiCharacter range overrides and default samples are outside this inventory",
		"runtime evidence, checker build verification, and approval authority",
		"other release gates",
	}
	return nil
}

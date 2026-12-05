//go:build linux

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
	"tetra_language/tools/internal/verify/unicodefacts"
)

// This tree contains the inputs reviewed by both Unicode roster validators.
const unicodeRosterReviewCommit = "a11eaadc4ce251ebfa6733a1202831256f1c397a"

func TestNestedInventoryPinnedBidiCharacterInput(t *testing.T) {
	const root = "../../.."
	approved := unicodeRosterReviewCommit
	tree := quickGit(t, root, "rev-parse", approved+"^{tree}")
	args := []string{"--approved", approved, "--profile", testallplan.ExhaustiveUnicodeProfile}
	var baseline, output, diagnostic bytes.Buffer
	if code := printNestedInventory(root, args, &baseline, &diagnostic); code != 0 {
		t.Fatalf("standalone inventory exit %d: %s", code, &diagnostic)
	}
	var base testallplan.NestedInventory
	if err := strictjson.Decode(baseline.Bytes(), &base, strictjson.DefaultLimits()); err != nil ||
		len(base.Families) != 1 || !slices.Equal(base.Unresolved, []string{unicodeBatchGap}) {
		t.Fatalf("off inventory changed: %v, %s", err, &baseline)
	}
	parent := base.Families[0]
	pin := func(label string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(label))) }
	roster := bidiCharacterRoster{
		Schema: bidiCharacterRosterSchema, Profile: base.Profile, Target: base.Platform, Mode: "run",
		Scope: "whole-file", ApprovedCommit: approved, ApprovedTree: tree,
		ParentRevisionSHA256: parent.RevisionSHA256, Environment: parent.Environment,
		Inputs: slices.Clone(parent.Inputs), CodecRevision: "synthetic-fixture-only",
		CodecSHA256: pin("synthetic codec"), CheckerClosureSHA256: pin("synthetic closure"),
		FixturePath: bidiCharacterFixture, Fixture: unicodefacts.Digest{
			Size: 409230, SHA256: "9dc3ac3d145e65988da136d6d29f261fe1856c0cde3b5cf9f73107f35d5dbb9a",
		},
		Checker: unicodefacts.Digest{Size: 1024, SHA256: pin("synthetic checker")},
	}
	for _, input := range bidiCharacterSupportedInputs {
		if !slices.Contains(roster.Inputs, input) {
			roster.Inputs = append(roster.Inputs, input)
		}
	}
	for i, window := range []string{
		"00000-04095", "04096-08191", "08192-12287", "12288-16383", "16384-20479",
		"20480-24575", "24576-28671", "28672-32767", "32768-36863", "36864-40959",
		"40960-45055", "45056-49151", "49152-53247", "53248-57343", "57344-61439",
		"61440-65535", "65536-69631", "69632-73727", "73728-77823", "77824-81919",
		"81920-86015", "86016-90111", "90112-91706",
	} {
		rows, status := 4096, "P001000000000"
		if i == 22 {
			rows, status = 1595, "P00063b000000"
		}
		roster.Batches = append(roster.Batches, bidiCharacterBatch{
			CaseID: bidiCharacterParent + "/" + window, First: i * 4096, Rows: rows, Status: status,
			Exit:  42,
			Frame: unicodefacts.Digest{Size: 65_536, SHA256: pin("synthetic Bidi frame " + window)},
		})
	}
	raw, err := json.Marshal(roster)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "synthetic-bidi-roster.json")
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	diagnostic.Reset()
	if code := printNestedInventory(root, append(args, "--bidi-character-roster", file,
		"--bidi-character-roster-sha256", digest), &output, &diagnostic); code != 0 {
		t.Fatalf("synthetic roster exit %d: %s", code, &diagnostic)
	}
	var got bidiCharacterReleaseInventory
	if err := strictjson.Decode(output.Bytes(), &got, strictjson.DefaultLimits()); err != nil ||
		got.BidiCharacterExpectations == nil || len(got.Families) != 2 ||
		got.Families[0].RevisionSHA256 != parent.RevisionSHA256 ||
		!slices.Equal(got.BidiCharacterExpectations.Batches, roster.Batches) ||
		!slices.Equal(got.Unresolved, []string{
			"dynamic LineBreak runtime batches",
			"native Unicode rejection call expectations",
			"BidiCharacter range overrides and default samples are outside this inventory",
			"runtime evidence, checker build verification, and approval authority",
			"other release gates",
		}) {
		t.Fatalf("unexpected scoped inventory: %v, %s", err, &output)
	}
	family := got.Families[1]
	if revision, err := family.Digest(); err != nil || revision != family.RevisionSHA256 ||
		family.ID != bidiCharacterFamilyID || family.SnapshotSHA256 != digest ||
		len(family.Required) != len(roster.Batches) || !slices.Equal(family.Inputs, roster.Inputs) {
		t.Fatalf("unbound synthetic family: %v, %+v", err, family)
	}
	for i, child := range family.Required {
		if child.ID != roster.Batches[i].CaseID || child.ResultMode != roster.Mode || child.Target !=
			roster.Target {
			t.Fatalf("planned batch differs from its supplied expectation: %+v", child)
		}
	}
	if err := strictjson.Decode(output.Bytes(), &base, strictjson.DefaultLimits()); err == nil {
		t.Fatal("the legacy inventory decoder accepted the opt-in BidiCharacter payload")
	}
	t.Logf("23 synthetic expectation rows; roster SHA-256 %s; inventory SHA-256 %x",
		digest, sha256.Sum256(output.Bytes()))
}

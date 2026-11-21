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
)

func TestNestedInventoryPinnedLineBreakInput(t *testing.T) {
	const root = "../../.."
	approved := quickGit(t, root, "rev-parse", "HEAD")
	tree := quickGit(t, root, "rev-parse", approved+"^{tree}")
	args := []string{"--approved", approved, "--profile", testallplan.ExhaustiveUnicodeProfile}
	var off, output, diagnostic bytes.Buffer
	if rc := printNestedInventory(root, args, &off, &diagnostic); rc != 0 {
		t.Fatalf("standalone Unicode inventory exit %d: %s", rc, &diagnostic)
	}
	var base testallplan.NestedInventory
	if err := json.Unmarshal(off.Bytes(), &base); err != nil || bytes.Contains(off.Bytes(), []byte("line_break_expectations")) ||
		len(base.Families) != 1 || !slices.Equal(base.Unresolved, []string{unicodeBatchGap}) {
		t.Fatalf("off inventory changed: %v, %s", err, &off)
	}
	fixture, err := gitRead(t.Context(), root, nil, "show", tree+":"+lineBreakFixture)
	if err != nil {
		t.Fatal(err)
	}
	parent := base.Families[0]
	pin := func(label string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(label))) }
	roster := lineBreakRoster{
		Schema: lineBreakRosterSchema, ApprovedCommit: approved, ApprovedTree: tree,
		Profile: base.Profile, Target: base.Platform, Mode: "run", Scope: "whole-file",
		ParentRevisionSHA256: parent.RevisionSHA256, Environment: parent.Environment,
		Inputs: slices.Clone(parent.Inputs), CodecRevision: "synthetic-fixture-only",
		CodecSHA256: pin("synthetic codec"), CheckerClosureSHA256: pin("synthetic closure"),
		FixturePath: lineBreakFixture, Fixture: lineBreakDigestPin{
			Size: int64(len(fixture)), SHA256: fmt.Sprintf("%x", sha256.Sum256(fixture)),
		},
		Checker: lineBreakDigestPin{Size: 1024, SHA256: pin("synthetic checker")},
	}
	for _, input := range lineBreakSupportedInputs {
		if !slices.Contains(roster.Inputs, input) {
			roster.Inputs = append(roster.Inputs, input)
		}
	}
	for i, window := range []string{"00000-04095", "04096-08191", "08192-12287", "12288-16383", "16384-19337"} {
		first, rows, status := i*4096, 4096, "P001000000000"
		if i == 4 {
			rows, status = 2954, "P000b8a000000"
		}
		roster.Batches = append(roster.Batches, lineBreakBatch{
			CaseID: lineBreakParent + "/" + window, First: first, Rows: rows, Status: status, Exit: 42,
			Frame: lineBreakDigestPin{Size: 65_536, SHA256: pin("synthetic frame " + window)},
		})
	}
	file := filepath.Join(t.TempDir(), "fixture-only.json")
	write := func() string {
		t.Helper()
		raw, err := json.Marshal(roster)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%x", sha256.Sum256(raw))
	}
	run := func(digest string) int {
		output.Reset()
		diagnostic.Reset()
		return printNestedInventory(root, append(slices.Clone(args), "--line-break-roster", file,
			"--line-break-roster-sha256", digest), &output, &diagnostic)
	}
	digest := write()
	if rc := run(digest); rc != 0 {
		t.Fatalf("synthetic pin mechanism exit %d: %s", rc, &diagnostic)
	}
	var got lineBreakReleaseInventory
	if err := json.Unmarshal(output.Bytes(), &got); err != nil || got.LineBreakExpectations == nil ||
		len(got.Families) != 2 || !slices.Equal(got.Unresolved, []string{
		"dynamic BidiCharacter runtime batches", "native Unicode rejection call expectations", "other release gates",
	}) ||
		got.Families[0].RevisionSHA256 != parent.RevisionSHA256 ||
		!slices.Equal(got.LineBreakExpectations.Batches, roster.Batches) {
		t.Fatalf("unexpected scoped inventory: %v, %s", err, &output)
	}
	var oldShape testallplan.NestedInventory
	if err := strictjson.Decode(output.Bytes(), &oldShape, strictjson.DefaultLimits()); err == nil {
		t.Fatal("the legacy strict inventory accepted the opt-in expectation payload")
	}
	family := got.Families[1]
	if revision, err := family.Digest(); err != nil || revision != family.RevisionSHA256 ||
		family.ID != lineBreakFamilyID || family.SnapshotSHA256 != digest ||
		len(family.Required) != len(roster.Batches) {
		t.Fatalf("unbound synthetic family: %v, %+v", err, family)
	}
	for i, child := range family.Required {
		if child.ID != roster.Batches[i].CaseID || child.ResultMode != "run" || child.Target != base.Platform {
			t.Fatalf("planned batch did not preserve its exact expected identity: %+v", child)
		}
	}
	if rc := run(pin("different manifest")); rc != 2 || output.Len() != 0 {
		t.Fatalf("wrong digest returned exit %d and emitted an inventory", rc)
	}
	originalInput := roster.Inputs[0]
	roster.Inputs[0].OID = approved
	if rc := run(write()); rc != 2 || output.Len() != 0 {
		t.Fatalf("wrong source revision returned exit %d and emitted an inventory", rc)
	}
	roster.Inputs[0] = originalInput
	roster.Batches = roster.Batches[:4]
	if rc := run(write()); rc != 2 || output.Len() != 0 {
		t.Fatalf("partial scope returned exit %d and emitted an inventory", rc)
	}
	t.Logf("synthetic five-row expectation file SHA-256 %s; no runtime exercised", digest)
}

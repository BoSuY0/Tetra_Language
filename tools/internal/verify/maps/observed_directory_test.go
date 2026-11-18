package maps

import (
	"os"
	"path/filepath"
	"testing"
)

func TestObservedDirectoryLookupBindsModeNotSize(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "pkg")
	ancestor := filepath.Join(dir, "ancestor")
	if err := os.MkdirAll(ancestor, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "file")
	writeObservedFixture(t, file, "a")
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	capture := func(path, operation string) string {
		t.Helper()
		observation := Observation{TestID: "p/TestA", RecordedRoot: root, WorkDir: "pkg",
			TestLog: []byte("# test log\n"), ObservedInputs: []ObservedInput{{
				Operation: operation, Path: path,
			}}, TestLogComplete: true, ModulesComplete: true, ProcessesComplete: true,
			EnvironmentComplete: true, OtherReadsComplete: true, ImmutableInputs: true}
		result, err := CaptureInputs(root, map[string]string{}, manifest, observation)
		if err != nil || !result.Complete {
			t.Fatalf("capture %s %s: %+v, %v", operation, path, result, err)
		}
		return result.Digest
	}
	dirLookup := capture(ancestor, "lookup")
	dirListing := capture(ancestor, "listing")
	fileLookup := capture(file, "lookup")
	writeObservedFixture(t, filepath.Join(ancestor, "sibling"), "entry")
	if got := capture(ancestor, "lookup"); got != dirLookup {
		t.Fatal("a new entry changed the directory lookup fingerprint")
	}
	if got := capture(ancestor, "listing"); got == dirListing {
		t.Fatal("a new entry did not change the directory listing fingerprint")
	}
	writeObservedFixture(t, file, "longer")
	if got := capture(file, "lookup"); got == fileLookup {
		t.Fatal("a changed file size kept its lookup fingerprint")
	}
	if err := os.Remove(filepath.Join(ancestor, "sibling")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(ancestor); err != nil {
		t.Fatal(err)
	}
	writeObservedFixture(t, ancestor, "replacement")
	if got := capture(ancestor, "lookup"); got == dirLookup {
		t.Fatal("replacing the directory with a file kept its lookup fingerprint")
	}
}

func TestMutableDirectoryLookupDoesNotBindEntries(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	snapshot, err := SnapshotObserved(outside, "lookup", 0)
	if err != nil {
		t.Fatal(err)
	}
	writeObservedFixture(t, filepath.Join(outside, "sibling"), "entry")
	input := ObservedInput{Operation: "lookup", Path: outside, Snapshot: snapshot}
	if err := CheckMutableInputs(root, []ObservedInput{input}); err != nil {
		t.Fatalf("a new entry changed a directory lookup: %v", err)
	}
	input.Operation = "listing"
	if err := CheckMutableInputs(root, []ObservedInput{input}); err == nil {
		t.Fatal("a changed directory listing was accepted")
	}
}

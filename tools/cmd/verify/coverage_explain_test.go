package main

import (
	"os"
	"path/filepath"
	"testing"

	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestExplainRecordedCoverageUsesBoundObservations(t *testing.T) {
	root := t.TempDir()
	const file = "compiler/p.go"
	const sourceText = "package p\ntype Box[T any] struct{}\nfunc (*Box[T]) Touch() {}\n"
	path := filepath.Join(root, file)
	if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(sourceText), 0o600); err != nil {
		t.Fatal(err)
	}
	sources, err := maps.SourceTree(root, "compiler")
	if err != nil {
		t.Fatal(err)
	}
	store, err := evidence.NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	hash := evidence.Digest([]byte("test-image"))
	image := slot.Image{Digest: "sha256:" + hash, Sealed: true, Level: slot.Quick}
	test := selector.Test{Package: "./compiler", Name: "TestTouch"}
	binding, err := evidence.NewBinding(test, image, hash, hash, hash)
	if err != nil {
		t.Fatal(err)
	}
	pass := evidence.Pass{Schema: "tetra.verify.pass.v2", RunID: "bound", Passed: true,
		Binding: binding, OutputDigest: hash, LedgerDigest: hash,
		Inputs: maps.InputSet{Complete: true, Digest: hash}, Observation: maps.Observation{
			TestID: test.ID(), TestLog: []byte("# test log\n"), TestLogComplete: true,
			ModulesComplete: true, ProcessesComplete: true, EnvironmentComplete: true,
			OtherReadsComplete: true, ImmutableInputs: true}}
	if err := store.WritePass(pass); err != nil {
		t.Fatal(err)
	}
	reach := maps.Reachability{TestID: test.ID(), Image: image.Digest,
		SourceDigest: sources.Digest, Complete: true, Reached: map[string]bool{file + ":0": true},
		Observed: &maps.CoverageObservations{Files: map[string]bool{file: true},
			Functions:      map[string]bool{file + ":0": true},
			NamedFunctions: map[string]bool{file + ":Box.Touch": true}}}
	if err := store.WriteCoverage(pass.RunID, reach); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteCoverage("orphan", reach); err != nil {
		t.Fatal(err)
	}
	for _, subject := range []string{path, "./" + file, "Box.Touch", file + ":Box.Touch"} {
		got, err := explainRecordedCoverage(root, subject, nil, nil)
		if err != nil || got.Subject != subject || got.Coverage.State != "partial" ||
			got.Coverage.Records != 2 || got.Coverage.KnownRecords != 1 || len(got.Tests) != 1 ||
			!got.Tests[0].Mapped || got.Tests[0].ID != test.ID() ||
			len(got.Tests[0].CoverageRuns) != 1 || got.Tests[0].CoverageRuns[0] != pass.RunID {
			t.Fatalf("%s: explanation=%+v coverage=%+v, error=%v", subject, got, got.Coverage, err)
		}
	}
	const edited = "package p\ntype Box[T any] struct{}\n" +
		"func Added() {}\nfunc (*Box[T]) Touch() { println(1) }\n"
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, subject := range []string{file, "Box.Touch"} {
		got, err := explainRecordedCoverage(root, subject, nil, nil)
		if err != nil || got.Coverage.State != "unknown" || len(got.Tests) != 1 ||
			got.Tests[0].Mapped || len(got.Tests[0].CoverageRuns) != 0 ||
			len(got.Tests[0].HistoricalCoverageRuns) != 1 ||
			got.Tests[0].HistoricalCoverageRuns[0] != pass.RunID {
			t.Fatalf("historical hit for %s was lost or marked current: %+v, %v", subject, got, err)
		}
	}
	for _, subject := range []string{"Added", file + ":0", file + ":1"} {
		got, err := explainRecordedCoverage(root, subject, nil, nil)
		if err != nil || len(got.Tests) != 0 {
			t.Fatalf("historical ordinal misidentified %s: %+v, %v", subject, got, err)
		}
	}
	const renamed = "package p\ntype Box[T any] struct{}\nfunc (*Box[T]) Renamed() {}\n"
	if err := os.WriteFile(path, []byte(renamed), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := explainRecordedCoverage(root, "Box.Renamed", nil, nil)
	if err != nil || len(got.Tests) != 0 {
		t.Fatalf("historical hit moved to a renamed function: %+v, %v", got, err)
	}
}

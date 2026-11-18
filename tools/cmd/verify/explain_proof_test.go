package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestExplainIncludesObservedProofRefusal(t *testing.T) {
	root := t.TempDir()
	const run = "20261109T010203-0123456789abcdef"
	test := selector.Test{Package: "./compiler/tests/memory", Name: "TestIslandNativeRowsV14Loops"}
	dir := filepath.Join(root, ".cache/verify/runs", run)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	image := slot.Image{Digest: "image", Sealed: true, Level: slot.Quick}
	shadow, err := newShadowRun(root, run, []selector.Test{test}, image, log, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	pass := evidence.Pass{RunID: "previous", Passed: true,
		OutputDigest: evidence.Digest([]byte("pass")),
		Binding:      evidence.Binding{Test: test, ImageDigest: "old"},
		Observation:  maps.Observation{InputReasons: []string{"test uses restricted prctl operation 41"}}}
	bound, reasons := shadowEvidence([]string{test.ID()},
		map[string]evidence.Pass{test.ID(): pass}, image, "")
	shadow.bound[test.ID()], shadow.reasons[test.ID()], shadow.passes[test.ID()] =
		bound[test.ID()], reasons[test.ID()], pass
	if result, err := shadow.Skip(context.Background(), test.ID()); err != nil || result != "" {
		t.Fatalf("skip=%q error=%v", result, err)
	}
	if err := log.Append(ledger.Event{Kind: "end", Status: "passed"}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: run, Status: "passed",
		Results: []ledger.Result{{ID: test.ID(), Status: "passed"}}}
	if err := ledger.WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	result := `{"Action":"pass","Package":"tetra_language/compiler/tests/memory",` +
		`"Test":"TestIslandNativeRowsV14Loops"}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(result), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := latestTestProof(root, test.Name)
	if err != nil || got == nil || got.Test != test.ID() || len(got.Decisions) == 0 ||
		!strings.Contains(got.Decisions[0].Detail, "test uses restricted prctl operation 41") {
		t.Fatalf("proof explanation=%+v error=%v", got, err)
	}
}

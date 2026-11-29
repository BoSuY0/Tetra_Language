//go:build linux

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/mutate"
)

func imageInventoryScaleFixture(t testing.TB) (root, marker string) {
	t.Helper()
	root = t.TempDir()
	write := func(path string, raw []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 260; i++ {
		started := time.Date(2026, 11, 8, 12, i, 0, 0, time.UTC)
		id := started.Format("20060102T150405") + fmt.Sprintf("-%016x", i+1)
		dir, err := runDir(root, id)
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(dir, "ledger.jsonl"), []byte("{\"kind\":\"end\",\"status\":\"passed\"}\n"))
		write(filepath.Join(dir, "results.jsonl"), []byte(
			`{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}`+"\n"))
		r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "passed", Sealed: true,
			Started: started, Results: []ledger.Result{{ID: "./p/TestOne", Status: "passed"}}}
		if err := ledger.WriteReceipt(dir, r); err != nil {
			t.Fatal(err)
		}
		if _, err := ledger.ReadSummary(dir); err != nil {
			t.Fatal(err)
		}
		if i < 10 {
			write(filepath.Join(dir, "replay/events.jsonl"), nil)
		}
		if i < 7 {
			write(
				filepath.Join(root, ".cache/verify/mutations", id, "trust-gotmp/output"),
				[]byte("fixture"),
			)
		}
		if i >= 20 && i < 23 {
			write(filepath.Join(dir, "mutants.json"), []byte("invalid cold report"))
		}
		if i == 42 {
			path := filepath.Join(root, ".cache/v/mutant-removed")
			report, err := json.Marshal(map[string]mutate.Report{"report": {Trials: []mutate.Trial{
				{Status: "invalid", RetainedAt: path},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			write(filepath.Join(dir, "mutation.json"), report)
			marker = mutantRetirementPath(dir, path)
			if err := writeMutantRetirement(retentionArtifact{retirement: marker, run: id,
				path: path, identity: "fixture:removed"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root, marker
}

func BenchmarkAdditionalImageInventory(b *testing.B) {
	root, _ := imageInventoryScaleFixture(b)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := additionalImageInventory(ctx, root); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAdditionalInventoryLoadsOnlyRelatedReceipts(t *testing.T) {
	root, marker := imageInventoryScaleFixture(t)
	broken := "20261108T120000-0000000000000001"
	dir, err := runDir(root, broken)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "receipt.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	storedBefore, fullBefore := ledger.SummaryReads()
	artifacts, items, err := additionalImageInventory(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	storedAfter, fullAfter := ledger.SummaryReads()
	if reads := storedAfter - storedBefore + fullAfter - fullBefore; reads != 8 {
		t.Errorf("inventory read %d receipts, want 7 work receipts and 1 retirement receipt", reads)
	}
	if len(artifacts) != 8 || len(items) != 7 || !artifacts["retirement:"+marker].eligible {
		t.Fatalf("inventory has %d artifacts and %d items; expected orphan retirement",
			len(artifacts), len(items),
		)
	}
	brokenWork := artifacts["work:"+filepath.Join(root, ".cache/verify/mutations", broken)]
	if brokenWork.run != broken || brokenWork.eligible || !brokenWork.started.IsZero() {
		t.Fatalf("malformed receipt did not protect its work: %+v", brokenWork)
	}
	valid := "20261108T120100-0000000000000002"
	validWork := artifacts["work:"+filepath.Join(root, ".cache/verify/mutations", valid)]
	if validWork.started.IsZero() || validWork.eligible {
		t.Fatalf("work without a report lost ordering or became eligible: %+v", validWork)
	}
}

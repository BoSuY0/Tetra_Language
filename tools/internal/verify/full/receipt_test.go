package full

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/slot"
)

func TestFullReceiptDistinguishesCommandAndGoFailures(t *testing.T) {
	for _, tc := range []struct {
		name, failed string
		readable     bool
	}{
		{"failed command with valid Go result", "first", true},
		{"failed Go leg without failed test", "go-tests", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, plan, raw, _, _ := machineFixture(t)
			code, err := runPlan(context.Background(), opts,
				verify.Services{Executor: &fakeExecutor{fail: tc.failed}}, plan, raw)
			if code != 1 || err != nil {
				t.Fatalf("run: code=%d err=%v", code, err)
			}
			runs, err := os.ReadDir(opts.RunDir)
			if err != nil || len(runs) != 1 {
				t.Fatalf("run directory: %v", err)
			}
			receipt, err := ledger.ReadReceipt(filepath.Join(opts.RunDir, runs[0].Name()))
			if (err == nil) != tc.readable || (tc.readable && receipt.Status != "failed") {
				t.Fatalf("receipt=%+v err=%v", receipt, err)
			}
		})
	}
}

func TestFullReceiptRejectsIncompleteOrCorruptAudit(t *testing.T) {
	for _, tc := range []struct {
		name, corruption string
		readable         bool
	}{
		{"valid", "", true},
		{"missing sample", "sample", false},
		{"foreign sample", "foreign", false},
		{"corrupt audit state", "state", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "run")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			store := AuditStore{Dir: filepath.Join(root, "audit")}
			if err := store.RegisterUse("run", []proof.Rule{proof.EqualOutput}); err != nil {
				t.Fatal(err)
			}
			skip := ledger.Result{ID: "./sample/TestOne", Status: "skipped",
				Proof: "N3 equal output since cold run 1", Detail: "leg go"}
			seed := uint64(17)
			record := fullRecord{Schema: "tetra.verify.full-result.v1", Run: "run", Anchor: "1",
				Complete: true, AuditStore: store.Dir, AuditSeed: &seed,
				AuditTests: []AuditCandidate{{TestID: skip.ID, Rule: string(proof.EqualOutput)}},
				Legs:       []legResult{{ID: "go", Kind: "go", Status: "passed", Tests: []ledger.Result{skip}}}}
			if tc.corruption == "sample" {
				record.AuditTests = nil
			} else if tc.corruption == "foreign" {
				record.AuditTests[0].TestID = "./sample/TestOther"
			} else if tc.corruption == "state" {
				if err := os.WriteFile(filepath.Join(store.Dir, "audit-state.json"), []byte("{}"),
					0o600); err != nil {
					t.Fatal(err)
				}
			}
			receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: "run", Status: "passed",
				Image: "image", GitTree: "tree", CaptureLevel: slot.Full, Sealed: true,
				FullCheckEligible: true, Results: []ledger.Result{skip},
				EnforcedRules: []string{string(proof.EqualOutput)}}
			if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := writeRun(dir, receipt, record); err != nil {
				t.Fatal(err)
			}
			_, err := ledger.ReadReceipt(dir)
			if (err == nil) != tc.readable {
				t.Fatalf("readable=%t err=%v", tc.readable, err)
			}
		})
	}
}

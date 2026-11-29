package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/slot"
)

type countedProof struct{ calls int }

func (p *countedProof) Skip(context.Context, string) (string, error) {
	p.calls++
	return "N1 exact repeat", nil
}

func TestFreshDoesNotConsultProof(t *testing.T) {
	p := &countedProof{}
	result, err := consultNamedProof(context.Background(), p, true, "./p/TestOne")
	if err != nil || result != "" || p.calls != 0 {
		t.Fatalf("fresh result=%q calls=%d error=%v", result, p.calls, err)
	}
	result, err = consultNamedProof(context.Background(), p, false, "./p/TestOne")
	if err != nil || result != "N1 exact repeat" || p.calls != 1 {
		t.Fatalf("normal result=%q calls=%d error=%v", result, p.calls, err)
	}
}

func TestProofOnlyRunReplacesPendingResults(t *testing.T) {
	dir := t.TempDir()
	receipt := ledger.Receipt{Status: "incomplete", Results: []ledger.Result{
		{ID: "./p/TestOne", Status: "not started"}}}
	if err := prepareProofOnlyResults(context.Background(), dir, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "passed" || len(receipt.Results) != 0 {
		t.Fatalf("receipt=%+v", receipt)
	}
	if info, err := os.Stat(filepath.Join(dir, "results.jsonl")); err != nil || info.Size() != 0 {
		t.Fatalf("result stream=%v error=%v", info, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	receipt.Status = "incomplete"
	if err := prepareProofOnlyResults(ctx, t.TempDir(), &receipt); err == nil ||
		receipt.Status != "incomplete" {
		t.Fatalf("cancelled proof-only receipt=%+v error=%v", receipt, err)
	}
}

func TestQuickProofReceiptIsInvalidatedByAudit(t *testing.T) {
	root := t.TempDir()
	const run = "20261109T010203-0123456789abcdef"
	dir := filepath.Join(root, ".cache/verify/runs", run)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	store := verifyfull.AuditStore{Dir: filepath.Join(root, ".cache/verify/full-audit")}
	if err := store.RegisterUse(run, []proof.Rule{proof.ExactRepeat}); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append(ledger.Event{Kind: "end", Status: "passed"}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: run, Status: "passed",
		CheckClass: "quick", EnforcedRules: []string{string(proof.ExactRepeat)},
		Results: []ledger.Result{{ID: "./p/TestOne", Status: "skipped",
			Proof: string(proof.ExactRepeat)}}}
	if err := ledger.WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.ReadReceipt(dir); err != nil {
		t.Fatal(err)
	}
	if err := store.Disable(verifyfull.AuditRegression{Rule: proof.ExactRepeat, RunID: "audit",
		AnchorID: "cold", TestID: "./p/TestOne", Detail: "audit mismatch"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.ReadReceipt(dir); err == nil {
		t.Fatal("affected quick proof receipt was accepted")
	}
}

func TestReserveWaitsForSlotAndHonorsDeadline(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, ".cache/verify/slots")
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	var locks []*os.File
	for n := 1; n <= 4; n++ {
		f, err := os.OpenFile(filepath.Join(base, strconv.Itoa(n)+".lock"),
			os.O_CREATE|os.O_RDONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
			t.Fatal(err)
		}
		locks = append(locks, f)
		defer f.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := reserve(ctx, root, slot.Manifest{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline, got %v", err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	type outcome struct {
		slot *reservedSlot
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		s, err := reserve(ctx, root, slot.Manifest{})
		done <- outcome{s, err}
	}()
	holder := reservedSlot{lock: locks[0], marker: filepath.Join(base, "1.marker")}
	if err := holder.release(true); err != nil {
		t.Fatal(err)
	}
	result := <-done
	got, err := result.slot, result.err
	if err != nil {
		t.Fatal(err)
	}
	if got.number != 1 {
		t.Fatalf("slot = %d", got.number)
	}
	if err = got.release(true); err != nil {
		t.Fatal(err)
	}
}

func TestFullReservationWaitsForStableSlot(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, ".cache/verify/slots")
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(base, "1.lock"), os.O_CREATE|os.O_RDONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := reserveFull(ctx, root, slot.Manifest{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("full reservation used a different slot: %v", err)
	}
}

func TestChangedWritableExceptionMakesRunIncomplete(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".cache/.ignore")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("captured"))
	expected := map[string]slot.ExceptionState{".cache/.ignore": {
		Exists: true, Mode: 0o600, Digest: "sha256:" + hex.EncodeToString(sum[:]),
	}}
	log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	receipt := ledger.Receipt{Status: "passed"}
	finishExceptions(root, expected, log, &receipt)
	if receipt.Status != "incomplete" || len(receipt.Warnings) == 0 {
		t.Fatalf("receipt = %+v", receipt)
	}
}

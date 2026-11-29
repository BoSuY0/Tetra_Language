package full

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/mutate"
	"tetra_language/tools/internal/verify/slot"
)

func TestColdExperimentPreservesColdRelease(t *testing.T) {
	_, _, _, slots, _ := machineFixture(t)
	provider := &heldProvider{inner: slots}
	lease, err := provider.Acquire(context.Background(), slot.Full)
	if err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("release failed")
	slots.lease.releaseErr = wantErr
	if err := lease.Release(context.Background(), false); !errors.Is(err, wantErr) ||
		!reflect.DeepEqual(slots.lease.releases, []bool{false}) {
		t.Fatalf("cold release result changed: %v, %v", slots.lease.releases, err)
	}
	if originalLease(lease) != slots.lease || !provider.held.released {
		t.Fatal("held lease lost its owner")
	}
}

func TestMutationReportDoesNotChangeReceiptOrAnchor(t *testing.T) {
	opts, plan, raw, _, _ := machineFixture(t)
	code, err := runPlan(context.Background(), opts,
		verify.Services{Executor: &fakeExecutor{}}, plan, raw)
	if code != 0 || err != nil {
		t.Fatalf("cold run = %d, %v", code, err)
	}
	anchor, err := latestAnyAnchor(opts.AnchorDir, opts.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(opts.RunDir, anchor.Receipt.Run)
	receiptPath := filepath.Join(dir, "receipt.json")
	anchorPath := filepath.Join(opts.AnchorDir, "1.json")
	beforeReceipt, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeAnchor, err := os.ReadFile(anchorPath)
	if err != nil {
		t.Fatal(err)
	}
	want := MutationReport{Schema: mutationReportSchema, Run: anchor.Receipt.Run,
		Image: anchor.Receipt.Image, Mode: "detection-matrix",
		Report: mutate.Report{Budget: "unknown: no previous anchor"}}
	if err := WriteMutationReport(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadMutationReport(dir)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("report = %+v, %v", got, err)
	}
	if err := WriteMutationReport(dir, want); err == nil {
		t.Fatal("existing report was replaced")
	}
	afterReceipt, _ := os.ReadFile(receiptPath)
	afterAnchor, _ := os.ReadFile(anchorPath)
	if !reflect.DeepEqual(beforeReceipt, afterReceipt) ||
		!reflect.DeepEqual(beforeAnchor, afterAnchor) {
		t.Fatal("experiment changed the receipt or anchor")
	}
	f, err := os.OpenFile(filepath.Join(dir, mutationReportName), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("damaged")
	_ = f.Close()
	if _, err := ReadMutationReport(dir); err == nil {
		t.Fatal("damaged report was accepted")
	}
}

func TestRelocateColdExperimentEnvironment(t *testing.T) {
	root := t.TempDir()
	copy := filepath.Join(root, "copy")
	old := filepath.Join(root, "old")
	env := []string{"GOCACHE=" + old + "/.cache/gocache",
		"GOTMPDIR=" + old + "/.cache/gotmp", "PATH=" + old + "/.cache/bin:/bin"}
	got, err := relocateEnvironment(env, old, copy)
	if err != nil || len(got) != len(env) ||
		got[0] != "GOCACHE="+copy+"/.cache/gocache" ||
		got[2] != "PATH="+copy+"/.cache/bin:/bin" {
		t.Fatalf("relocated environment = %v, %v", got, err)
	}
	if _, err := relocateEnvironment([]string{"GOCACHE=/outside"}, old, copy); err == nil {
		t.Fatal("accepted a Go cache outside the copied image")
	}
}

func TestPreviousAnchorDistinguishesAbsentFromDamaged(t *testing.T) {
	opts, plan, raw, _, _ := machineFixture(t)
	if _, err := latestAnyAnchor(opts.AnchorDir, opts.RunDir); !errors.Is(err, errNoPreviousAnchor) {
		t.Fatalf("missing anchor = %v", err)
	}
	code, err := runPlan(context.Background(), opts,
		verify.Services{Executor: &fakeExecutor{}}, plan, raw)
	if code != 0 || err != nil {
		t.Fatalf("cold run = %d, %v", code, err)
	}
	anchor, err := latestAnyAnchor(opts.AnchorDir, opts.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(opts.RunDir, anchor.Receipt.Run, "receipt.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := latestAnyAnchor(opts.AnchorDir, opts.RunDir); err == nil ||
		errors.Is(err, errNoPreviousAnchor) {
		t.Fatalf("damaged previous anchor = %v", err)
	}
}

//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
)

func TestSlotWaitCancelsWithoutDeadline(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- waitForSlot(ctx, int(read.Fd())) }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("slot wait = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("slot wait did not respond to cancellation")
	}
}

func TestSlotWaitReadsNotification(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	if _, err := write.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	if err := waitForSlot(context.Background(), int(read.Fd())); err != nil {
		t.Fatal(err)
	}
}

func TestWatchRequiresSelectors(t *testing.T) {
	if got := watch(t.TempDir(), nil); got != 4 {
		t.Fatalf("watch without selectors returned %d", got)
	}
}

func TestWatchReportsUncertainCanceledScope(t *testing.T) {
	if got := watchResult(errors.Join(context.Canceled, admission.ErrScopeUncertain)); got != 2 {
		t.Fatalf("uncertain canceled scope returned %d", got)
	}
}

//go:build linux

package admission

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func isolatedState(t *testing.T) *Executor {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"tickets", "metrics", "locks"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return &Executor{cfg: Config{StateDir: root, LegacyDir: filepath.Join(root, "locks")}}
}

func TestAdmissionTicketClassFIFO(t *testing.T) {
	e := isolatedState(t)
	classes := []string{"cold", "merge", "interactive", "merge", "interactive"}
	var added []ticket
	for _, class := range classes {
		ticket, err := e.enqueue(class)
		if err != nil {
			t.Fatal(err)
		}
		added = append(added, ticket)
	}
	lock, err := lockState(e.cfg.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.tickets()
	lock.Close()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{2, 4, 1, 3, 0} {
		if got[i].ID != added[want].ID {
			t.Fatalf("ticket %d = %s, want %s", i, got[i].ID, added[want].ID)
		}
	}
}

func TestAdmissionMemoryBounds(t *testing.T) {
	e := isolatedState(t)
	if err := os.WriteFile(filepath.Join(e.cfg.StateDir, "peaks.json"),
		[]byte(`{"merge":12884901888,"cold":3221225472}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		class  string
		weight int
		mib    int
		idle   bool
		want   uint64
	}{
		{"interactive", 1, 100, false, 2 << 30},
		{"merge", 1, 100, false, 8 << 30}, // a 12 GiB history is capped
		{"cold", 1, 0, false, 8 << 30},
		{"cold", 2, 5120, false, 5 << 30},
		{"merge", 1, 30720, false, 30 << 30}, // a declared size is not capped
		{"merge", 1, 100, true, 2 << 30},     // history cannot be waited out
		{"cold", 1, 0, true, 2 << 30},
		{"cold", 4, 0, true, 8 << 30},
		{"merge", 1, 30720, true, 30 << 30}, // a declared size still applies
		{"cold", 0, 512, false, 512 << 20},  // no slot: the declared size alone
	} {
		t.Run(fmt.Sprintf("%s-%d-%d-idle=%v", tc.class, tc.weight, tc.mib, tc.idle), func(t *testing.T) {
			got, err := e.requiredMemory(tc.class, tc.weight, tc.mib, tc.idle)
			if err != nil || got != tc.want {
				t.Fatalf("requiredMemory = %d, %v; want %d", got, err, tc.want)
			}
		})
	}
}

func TestAdmissionRejectsPartialState(t *testing.T) {
	e := isolatedState(t)
	sequence := filepath.Join(e.cfg.StateDir, "sequence")
	if err := os.WriteFile(sequence, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.enqueue("interactive"); err == nil {
		t.Fatal("empty sequence was accepted")
	}
	peaks := filepath.Join(e.cfg.StateDir, "peaks.json")
	if err := os.WriteFile(peaks, []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.requiredMemory("interactive", 1, 1, true); err == nil {
		t.Fatal("partial peak state was accepted")
	}
}

func TestAdmissionCgroupDisappearanceIsVerified(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "removed.scope")
	if !cgroupGone(missing, syscall.ENODEV) || !cgroupGone(missing, os.ErrNotExist) {
		t.Fatal("removed cgroup was not recognized")
	}
	if cgroupGone(dir, syscall.ENODEV) || cgroupGone(dir, os.ErrNotExist) {
		t.Fatal("an existing cgroup was treated as removed")
	}
	if _, err := populated(dir); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing events in an existing cgroup = %v", err)
	}
}

func TestAdmissionInotifyWake(t *testing.T) {
	e := isolatedState(t)
	w, err := e.watch()
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()
	path := filepath.Join(e.cfg.StateDir, "tickets", "wake")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := w.wait(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestAdmissionLegacyFallbackAndValidation(t *testing.T) {
	root := t.TempDir()
	heavy := filepath.Join(root, "heavy")
	if err := os.WriteFile(heavy, []byte("#!/bin/sh\nexec \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	e, err := New(Config{StateDir: filepath.Join(root, "state"),
		LegacyDir: filepath.Join(root, "locks"), HeavyPath: heavy, ForceLegacy: true})
	if err != nil || !strings.Contains(e.Limitation(), "descendants") {
		t.Fatalf("fallback = %v, %v", e, err)
	}
	job := verifyexec.Job{Class: "interactive", CompilerWeight: 1,
		Argv: []string{"/bin/sh", "-c", "exit 7"}}
	out, err := e.Run(context.Background(), job)
	if err != nil || out.ExitCode != 7 {
		t.Fatalf("fallback result = %+v, %v", out, err)
	}
	for _, bad := range []verifyexec.Job{
		{},
		{Class: "cold", CompilerWeight: 4, Argv: []string{"true"}},
		{Class: "unknown", CompilerWeight: 1, Argv: []string{"true"}},
		{Class: "cold", CompilerWeight: 0, Argv: []string{"true"}},
		{Class: "interactive", CompilerWeight: 0, MemoryMiB: 64, Argv: []string{"true"}},
		{Class: "merge", CompilerWeight: 0, MemoryMiB: 64, Argv: []string{"true"}},
	} {
		if _, err := e.Run(context.Background(), bad); err == nil {
			t.Fatalf("accepted invalid job: %+v", bad)
		}
	}
}

func TestSlotlessJobPassesOnlyColdWaiters(t *testing.T) {
	queue := func(classes ...string) []ticket {
		var result []ticket
		for i, class := range classes {
			result = append(result, ticket{ID: fmt.Sprint(i), Class: class})
		}
		return result
	}
	for _, tc := range []struct {
		name     string
		waiters  []ticket
		id       string
		slotless bool
		want     bool
	}{
		{"head", queue("cold", "cold"), "0", false, true},
		{"second with a slot", queue("cold", "cold"), "1", false, false},
		{"second without a slot", queue("cold", "cold"), "1", true, true},
		{"behind interactive", queue("interactive", "cold"), "1", true, false},
		{"behind merge", queue("merge", "cold", "cold"), "2", true, false},
		{"absent", queue("cold"), "9", true, false},
		{"empty", nil, "0", true, false},
	} {
		if got := atHead(tc.waiters, tc.id, tc.slotless); got != tc.want {
			t.Errorf("%s: atHead = %v, want %v", tc.name, got, tc.want)
		}
	}
}

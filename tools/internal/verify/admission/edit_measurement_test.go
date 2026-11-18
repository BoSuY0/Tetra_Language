//go:build linux

package admission

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestEditMeasurementRecordsEditsDuringRuns(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "input.go")
	if err := os.WriteFile(path, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	ledger := filepath.Join(root, ".cache", "events.jsonl")
	f, err := os.Create(ledger)
	if err != nil {
		t.Fatal(err)
	}
	encoder := json.NewEncoder(f)
	now := time.Now().UTC()
	for _, event := range []heavyEvent{
		{Schema: "tetra.heavy.event.v1", ID: "one", Event: "enqueue", Time: now},
		{Schema: "tetra.heavy.event.v1", ID: "one", Event: "start", Time: now},
	} {
		if err := encoder.Encode(event); err != nil {
			t.Fatal(err)
		}
	}
	f.Close()
	monitor, err := NewEditMonitor(root, ledger, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer monitor.Close()
	seen := make(chan string, 1)
	monitor.onEdit = func(path string) {
		select {
		case seen <- path:
		default:
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- monitor.Run(ctx) }()
	if err := os.WriteFile(path, []byte("after"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-seen:
		if got != "input.go" {
			t.Fatalf("observed path = %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("edit was not observed")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("monitor stopped with %v", err)
	}
	f, err = os.OpenFile(ledger, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	err = json.NewEncoder(f).Encode(heavyEvent{
		Schema: "tetra.heavy.event.v1", ID: "one", Event: "end", Time: time.Now().UTC(),
	})
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	stats, err := SummarizeHeavy(ledger)
	if err != nil || stats.RunsWithAnObservedEdit != 1 || stats.EditEventsDuringRuns == 0 {
		t.Fatalf("edit measurement = %+v, %v", stats, err)
	}
}

func TestTrackedEditDirectoriesUsesGitInventory(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	git := filepath.Join(bin, "git")
	if err := os.WriteFile(git, []byte("#!/bin/sh\nprintf 'alpha/beta/a.go\\0alpha/b.go\\0'\n"),
		0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dirs, err := TrackedEditDirectories(context.Background(), root)
	if err != nil || !reflect.DeepEqual(dirs, []string{".", "alpha", "alpha/beta"}) {
		t.Fatalf("directories = %v, %v", dirs, err)
	}
}

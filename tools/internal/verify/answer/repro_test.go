package answer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

func TestReproRefusesMissingEvidence(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"),
		[]byte("{\"Action\":\"fail\",\"Package\":\"tetra_language/p\",\"Test\":\"TestX\"}\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	w, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	start := ledger.Event{Time: time.Now(), Kind: "capture_start", Detail: "/slot/1"}
	if err := w.Append(start); err != nil {
		t.Fatal(err)
	}
	if err := w.Append(ledger.Event{Time: time.Now(), Kind: "end", Status: "failed"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: "run", Status: "failed",
		Image: "image", EnvironmentDigest: EnvironmentDigest([]string{"A=1"}),
		Results: []ledger.Result{{ID: "./p/TestX", Status: "failed"}}}
	if err := ledger.WriteReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	path, err := originalExecutionPath(filepath.Join(dir, "ledger.jsonl"))
	if err != nil || path != "/slot/1" {
		t.Fatalf("original path = %q, %v", path, err)
	}
	for _, tc := range []struct {
		name, test string
		env        []string
	}{
		{"wrong test", "./p/TestY", []string{"A=1"}},
		{"changed environment", "./p/TestX", []string{"A=2"}},
		{"missing image", "./p/TestX", []string{"A=1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			_, err := Repro(context.Background(), dir, filepath.Join(dir, "missing"), tc.test,
				tc.env, slot.Manifest{}, func(context.Context, string, string, []string) (string, error) {
					called = true
					return "passed", nil
				})
			if err == nil || called {
				t.Fatalf("ran without evidence: err=%v called=%v", err, called)
			}
		})
	}
}

func TestOriginalExecutionPathPrefersComposedSlot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	log, err := ledger.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []ledger.Event{
		{Kind: "capture_start", Detail: "/slot/1"},
		{Kind: "execution_path", Detail: "/slot/2"},
	} {
		if err := log.Append(event); err != nil {
			t.Fatal(err)
		}
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := originalExecutionPath(path); err != nil || got != "/slot/2" {
		t.Fatalf("execution path=%q error=%v", got, err)
	}
}

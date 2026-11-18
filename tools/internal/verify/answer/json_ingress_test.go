package answer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONIngressGoTestEvents(t *testing.T) {
	// Cold-run results carry Time and other fields beyond the fields used here.
	row := `{"Time":"2026-11-10T01:17:10+02:00","Action":"fail",` +
		`"Package":"tetra_language/compiler","Test":"TestA","Elapsed":1}`
	for _, tc := range []struct {
		name, raw string
		wantError bool
	}{
		{"stored event", row + "\n", false},
		{"complete final line without newline", row, false},
		{"torn final line", row[:len(row)-1], true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ReadFailures(strings.NewReader(tc.raw), "results.jsonl")
			if (err != nil) != tc.wantError || (err == nil && len(got) != 1) {
				t.Fatalf("failures = %+v, error = %v", got, err)
			}
		})
	}
}

func TestJSONHistoricalRunFiles(t *testing.T) {
	dir := os.Getenv("TETRA_ADMIT_SAMPLE_DIR")
	if dir == "" {
		t.Skip("set TETRA_ADMIT_SAMPLE_DIR to a task-owned historical fixture")
	}
	path, err := originalExecutionPath(filepath.Join(dir, "ledger.jsonl"))
	if err != nil || path == "" {
		t.Fatalf("historical execution path = %q, error = %v", path, err)
	}
	f, err := os.Open(filepath.Join(dir, "results.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := ReadFailures(f, "results.jsonl"); err != nil {
		t.Fatalf("historical results: %v", err)
	}
}

func TestJSONIngressExecutionLedger(t *testing.T) {
	row := `{"time":"2026-11-10T03:15:49Z","kind":"capture_start",` +
		`"detail":"/slot/1","future":true}`
	for _, tc := range []struct {
		name, raw string
		wantError bool
	}{
		{"future field", row + "\n", false},
		{"complete final line without newline", row, false},
		{"torn final line", row[:len(row)-1], true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ledger.jsonl")
			if err := os.WriteFile(path, []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := originalExecutionPath(path)
			if (err != nil) != tc.wantError || (err == nil && got != "/slot/1") {
				t.Fatalf("path = %q, error = %v", got, err)
			}
		})
	}
}

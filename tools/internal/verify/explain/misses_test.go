package explain

import (
	"os"
	"path/filepath"
	"testing"

	"tetra_language/tools/internal/verify/ledger"
)

func TestLearnOnlyUnselectedFailuresOfFullCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "misses.jsonl")
	receipt := ledger.Receipt{Run: "r1", Image: "image", Status: "failed", Results: []ledger.Result{
		{ID: "pkg/TestA", Status: "failed"},
		{ID: "pkg/TestB", Status: "failed"},
		{ID: "pkg/TestC", Status: "passed"},
	}}
	got, err := Learn(path, true, receipt, []string{"pkg/TestA/sub"}, []string{"b.go", "a.go"})
	if err != nil || len(got) != 1 || got[0].Test != "pkg/TestB" || got[0].ChangedFiles[0] != "a.go" {
		t.Fatalf("bad learned misses: %+v, %v", got, err)
	}
	read, err := ReadMisses(path)
	if err != nil || len(read) != 1 || read[0].Test != "pkg/TestB" {
		t.Fatalf("bad stored misses: %+v, %v", read, err)
	}
	if repeated, err := Learn(path, true, receipt, []string{"pkg/TestA/sub"},
		[]string{"a.go", "b.go"}); err != nil || len(repeated) != 0 {
		t.Fatalf("repeated learning was not idempotent: %+v, %v", repeated, err)
	}
	if _, err := Learn(path, true, receipt, []string{"pkg/TestA/sub"},
		[]string{"other.go"}); err == nil {
		t.Fatal("accepted conflicting evidence for the same run and test")
	}
	if _, err := Learn(path, false, receipt, nil, []string{"a.go"}); err == nil {
		t.Fatal("accepted a non-full run")
	}
	if _, err := Learn(path, true, receipt, nil, []string{"../outside"}); err == nil {
		t.Fatal("accepted an escaping path")
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadMisses(path); err == nil {
		t.Fatal("accepted a partial record")
	}
	validWithoutNewline := `{"schema":"tetra.verify.miss.v1","run":"r","image":"i","test":"t"}`
	if err := os.WriteFile(path, []byte(validWithoutNewline), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadMisses(path); err == nil {
		t.Fatal("accepted an unterminated record")
	}
	if _, err := Learn(path, true, receipt, nil, []string{"a.go"}); err == nil {
		t.Fatal("appended after an unterminated record")
	}
}

func TestJSONIngressMissLedger(t *testing.T) {
	row := `{"schema":"tetra.verify.miss.v1","run":"r","image":"i",` +
		`"test":"t","future":true}`
	for _, tc := range []struct {
		name, raw string
		wantError bool
	}{
		{"future field", row + "\n", false},
		{"complete final line without newline", row, true},
		{"torn final line", row[:len(row)-1], true},
		{"malformed line", row[:len(row)-1] + "\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "misses.jsonl")
			if err := os.WriteFile(path, []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := ReadMisses(path)
			if (err != nil) != tc.wantError || (err == nil && len(got) != 1) {
				t.Fatalf("misses = %+v, error = %v", got, err)
			}
		})
	}
}

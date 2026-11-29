package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/ledger"
)

func TestSealedWriteHintsIncludePathAndDeclaration(t *testing.T) {
	for _, output := range []string{
		"open /slot/pkg/output: read-only file system",
		"mkdir /slot/pkg/cache: EROFS",
	} {
		hint := sealedWriteHint(output)
		if !strings.Contains(hint, output) || !strings.Contains(hint, "sealed tree") ||
			!strings.Contains(hint, "verify-slot-manifest.json scratch") {
			t.Errorf("hint=%q", hint)
		}
	}
	if sealedWriteHint("unrelated error") != "" {
		t.Fatal("unrelated error produced a sealed-write hint")
	}
	log := `{"Action":"output","Package":"tetra_language/pkg","Test":"TestA/child",` +
		`"Output":"mkdir /slot/a: read-only file system\n"}` + "\n"
	found := readSealedWrites(strings.NewReader(log))
	if hint := sealedWriteFor(found, "./pkg/TestA"); !strings.Contains(hint, "/slot/a") {
		t.Fatalf("missing subtest path: %q", hint)
	}
}

func TestShowReportsSealedWriteAndLiveOnly(t *testing.T) {
	for _, tc := range []struct {
		name, status, output, detail string
		code                         int
	}{
		{"sealed write", "failed", `{"Action":"output","Package":"tetra_language/p",` +
			`"Test":"TestOne","Output":"mkdir /slot/p/cache: read-only file system\n"}` + "\n" +
			`{"Action":"fail","Package":"tetra_language/p","Test":"TestOne"}` + "\n",
			"", 1},
		{"live only", "incomplete", "", "live-only: needs live tree; live command: go test ./p", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			id := "20261108T123456-1234567890abcdef"
			dir, err := runDir(root, id)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			for name, data := range map[string]string{
				"owner.lock": "", "results.jsonl": tc.output,
				"ledger.jsonl": `{"kind":"end","status":"` + tc.status + `"}` + "\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: tc.status,
				Results: []ledger.Result{{ID: "./p/TestOne", Status: tc.status, Detail: tc.detail}}}
			if err := ledger.WriteReceipt(dir, receipt); err != nil {
				t.Fatal(err)
			}
			got, code := captureShowCommand(t, root, id)
			if code != tc.code {
				t.Fatalf("code=%d output=%q", code, got)
			}
			if tc.status == "failed" && (!strings.Contains(got, "/slot/p/cache") ||
				!strings.Contains(got, "sealed tree") ||
				!strings.Contains(got, "verify-slot-manifest.json scratch")) {
				t.Fatalf("missing sealed write hint: %q", got)
			}
			if tc.status == "incomplete" && (!strings.Contains(got, "needs live tree") ||
				!strings.Contains(got, "go test ./p")) {
				t.Fatalf("missing live-only reason: %q", got)
			}
		})
	}
}

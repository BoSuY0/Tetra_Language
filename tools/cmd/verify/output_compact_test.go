package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/notice"
)

func TestQuickRunStandingLimitsAndSpecificWarnings(t *testing.T) {
	standing := []string{
		"trust is derived in the sealed slot; verify live stamps before committing",
		"capture can combine concurrent live edits; not a full-check receipt",
		"quick identity uses Git's dirty-file detection; " +
			"metadata collisions or transient edits may be missed",
		"writable inputs are checked before and after tests; " +
			"a temporary change restored between checks is not detected",
		"proof rules run in shadow; no rule can skip a test",
	}
	specific := []string{
		"RTM2008 trust inventory: stale file; trust will be derived in the sealed slot",
		"sharing identifies unreadable tools by metadata: /usr/bin/example",
		"disk is low", "a proof failed", "after tests: writable input changed",
	}
	for _, compact := range []bool{false, true} {
		var out bytes.Buffer
		warnings := append(append([]string{}, standing...), specific...)
		printReceiptWarnings(&out, warnings, "run-id", compact)
		text := out.String()
		for _, note := range specific {
			if !strings.Contains(text, note) {
				t.Fatalf("specific warning hidden: %s", note)
			}
		}
		for _, note := range standing {
			if strings.Contains(text, note) == compact {
				t.Fatalf("compact=%t output=%s", compact, text)
			}
		}
		if compact && !strings.Contains(text, "limits of a quick run: 5 notes; see verify show run-id") {
			t.Fatalf("missing standing-limit summary: %s", text)
		}
	}
}

func captureShow(t *testing.T, root, id string, failures, jsonl bool) (string, int) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = writer
	code := show(root, id, failures, jsonl, false)
	os.Stdout = original
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	return string(out), code
}

func captureShowCommand(t *testing.T, root, id string) (string, int) {
	t.Helper()
	t.Setenv("TETRA_VERIFY_ROOT", root)
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = writer
	code := run([]string{"show", id, "--failures"})
	os.Stdout = original
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	return string(out), code
}

func TestShowFailuresOnly(t *testing.T) {
	root := t.TempDir()
	id := "20261108T123456-1234567890abcdef"
	dir, err := runDir(root, id)
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		t.Fatal(err)
	}
	results := strings.Join([]string{
		`{"Action":"output","Package":"tetra_language/p","Test":"TestOne",` +
			`"Output":"first failure\nsecond line\n"}`,
		`{"Action":"fail","Package":"tetra_language/p","Test":"TestOne"}`,
		`{"Action":"output","Package":"tetra_language/p","Test":"TestTwo/sub",` +
			`"Output":"subtest failed\nmore detail\n"}`,
		`{"Action":"fail","Package":"tetra_language/p","Test":"TestTwo/sub"}`,
		`{"Action":"fail","Package":"tetra_language/p","Test":"TestTwo"}`,
		`{"Action":"pass","Package":"tetra_language/p","Test":"TestPass"}`,
	}, "\n") + "\n"
	for name, data := range map[string]string{
		"owner.lock": "", "ledger.jsonl": `{"kind":"end","status":"failed"}` + "\n",
		"results.jsonl": results,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "failed",
		Image: "image", ImageKind: "fixture", SoakForm: "light", GitTree: "tree",
		Unchecked: "unchecked detail", Warnings: []string{
			"capture can combine concurrent live edits; not a full-check receipt", "disk is low"},
		Results: []ledger.Result{{ID: "./p/TestOne", Status: "failed"},
			{ID: "./p/TestTwo", Status: "failed"}, {ID: "./p/TestPass", Status: "passed"}}}
	if err := ledger.WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	if err := noticeStore(root).Publish(notice.Notice{ID: "notice-1", Subscriber: "alice",
		Image: "image", Test: "./p/TestOld", Evidence: "old-log", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_VERIFY_SUBSCRIBER", "alice")
	text, code := captureShowCommand(t, root, id)
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if code != 1 || len(lines) != 3 || !strings.HasPrefix(lines[0], "run "+id+": failed;") ||
		!strings.Contains(lines[1], "./p/TestOne — first failure") ||
		!strings.Contains(lines[2], "./p/TestTwo — subtest failed") ||
		!strings.Contains(lines[1], filepath.Join(dir, "results.jsonl")) ||
		!strings.Contains(lines[2], filepath.Join(dir, "results.jsonl")) {
		t.Fatalf("failures-only code=%d output=%q", code, text)
	}
	t.Setenv("TETRA_VERIFY_SUBSCRIBER", "")
	full, code := captureShow(t, root, id, false, false)
	if code != 1 || !strings.Contains(full, "disk is low") ||
		!strings.Contains(full, receipt.Warnings[0]) || !strings.Contains(full, "./p/TestPass: passed") {
		t.Fatalf("full code=%d output=%q", code, full)
	}
	jsonText, code := captureShow(t, root, id, true, true)
	var got ledger.Receipt
	if code != 1 || json.Unmarshal([]byte(jsonText), &got) != nil || len(got.Warnings) != 2 {
		t.Fatalf("JSON code=%d receipt=%q", code, jsonText)
	}
}

func TestShowFailuresWithoutFailedTests(t *testing.T) {
	root := t.TempDir()
	id := "20261108T123456-fedcba0987654321"
	dir, err := runDir(root, id)
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"owner.lock":   "",
		"ledger.jsonl": `{"kind":"end","status":"passed"}` + "\n",
		"results.jsonl": `{"Action":"pass","Package":"tetra_language/p",` +
			`"Test":"TestPass"}` + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "passed",
		Image: "image", Warnings: []string{"disk is low"},
		Results: []ledger.Result{{ID: "./p/TestPass", Status: "passed"}}}
	if err := ledger.WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_VERIFY_SUBSCRIBER", "")
	text, code := captureShowCommand(t, root, id)
	if code != 0 || strings.Count(text, "\n") != 1 || !strings.Contains(text, ": passed;") {
		t.Fatalf("passing run code=%d output=%q", code, text)
	}
	if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"), []byte("corrupt\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	text, code = captureShowCommand(t, root, id)
	if code != 2 || strings.Count(text, "\n") != 1 || !strings.Contains(text, ": incomplete") {
		t.Fatalf("incomplete run code=%d output=%q", code, text)
	}
}

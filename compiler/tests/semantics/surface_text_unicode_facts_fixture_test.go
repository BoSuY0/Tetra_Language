//go:build tetra_unicode_checker_facts_fixture

package compiler_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestLocalUnicodeCheckerFactsTinyFrame(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native checker requires Linux x64")
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write([]byte("× 0041 ÷\n")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(t.TempDir(), "unicode-facts-")
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(dir, "tiny.txt.gz")
	if err := os.WriteFile(fixture, compressed.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	facts, err := openUnicodeCheckerFacts(dir, "tiny-attempt", "line-break", "fixture", "tiny.txt.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer facts.directory.Close()
	cases, err := readUnicodeFixture(fixture, 0, parseLineBreakRow, &facts.fixture)
	if err != nil || len(cases) != 1 {
		t.Fatalf("fixture rows=%d: %v", len(cases), err)
	}

	path := lineBreakConformanceSuite.executable(t)
	checker, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	frame := lineBreakConformanceFrame(t, 0, cases)
	corrupt := slices.Clone(frame)
	corrupt[0] = 'B'
	checkRecord := func(t *testing.T, control, mode, status string, exit int, input []byte) {
		t.Helper()
		id := "./compiler/tests/semantics/" + t.Name()
		name := unicodeDigest([]byte(id+"\x00"+control)).SHA256 + ".json"
		raw, err := facts.directory.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		info, err := facts.directory.Stat(name)
		if err != nil || info.Mode().Perm() != 0o400 {
			t.Fatalf("receipt mode: %v / %v", info, err)
		}
		var record unicodeCheckerFactsRecord
		if err := json.Unmarshal(raw, &record); err != nil {
			t.Fatal(err)
		}
		if record.Schema != "tetra.test.unicode-checker-facts.v1" ||
			record.Attempt != "tiny-attempt" || record.Scope != "fixture" ||
			record.Target != "linux-x64" || record.Subject != "line-break" ||
			record.CaseID != id || record.Control != control || record.Mode != mode ||
			record.FixturePath != "tiny.txt.gz" || record.Fixture != unicodeDigest(compressed.Bytes()) ||
			record.Checker != unicodeDigest(checker) || record.Frame != unicodeDigest(input) ||
			!bytes.Equal(record.FrameBytes, input) || record.FrameBytes == nil ||
			record.ProcessState != "exited" || record.ExitCode == nil || *record.ExitCode != exit ||
			record.Interrupted || record.Status != status || record.StdoutSize != len(status) ||
			record.StderrSize != 0 {
			t.Fatalf("unexpected local checker record: %s", raw)
		}
		t.Logf("%s: frame=%d bytes sha256=%s native exit=%d status=%s",
			control, record.Frame.Size, record.Frame.SHA256, *record.ExitCode, record.Status)
	}

	t.Run("good", func(t *testing.T) {
		facts.call("").checkRows(t, path, frame, 1)
		checkRecord(t, "", "run", "P000001000000", 42, frame)
	})
	t.Run("failure-status", func(t *testing.T) {
		for _, row := range []struct {
			control, status string
			frame           []byte
		}{
			{"corrupt-tag", "F000000001005", corrupt},
			{"no-input", "F000000001005", nil},
			{"short-body", "F000000001007", frame[:len(frame)-1]},
		} {
			facts.call(row.control).check(t, path, row.frame, row.status, 1)
			checkRecord(t, row.control, "rejection", row.status, 1, row.frame)
		}
	})
	files, err := os.ReadDir(filepath.Join(dir, "tiny-attempt.line-break"))
	if err != nil || len(files) != 4 {
		t.Fatalf("wanted four per-call files, got %v: %v", files, err)
	}
}

func TestLocalUnicodeCheckerFactsRefusesUnboundInput(t *testing.T) {
	t.Setenv(unicodeFactsDirEnv, "")
	t.Setenv(unicodeFactsAttemptEnv, "")
	if facts := startUnicodeCheckerFacts(t, "line-break", unicodeLineBreakFixture); facts != nil {
		t.Fatal("default enables Unicode checker evidence")
	}
	dir, err := os.MkdirTemp(t.TempDir(), "unicode-facts-")
	if err != nil {
		t.Fatal(err)
	}
	if facts, err := openUnicodeCheckerFacts(
		dir, "../bad", "line-break", "fixture", "tiny.gz",
	); err == nil {
		facts.directory.Close()
		t.Fatal("accepted invalid attempt")
	}
	facts, err := openUnicodeCheckerFacts(dir, "attempt", "line-break", "fixture", "tiny.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer facts.directory.Close()
	if _, err := openUnicodeCheckerFacts(
		dir, "attempt", "line-break", "fixture", "tiny.gz",
	); !errors.Is(err, os.ErrExist) {
		t.Fatalf("reused attempt: %v", err)
	}

	path := filepath.Join(dir, "checker")
	if err := os.WriteFile(path, []byte("identity-only fixture, not executed"), 0o700); err != nil {
		t.Fatal(err)
	}
	call := facts.call("")
	if _, err := call.prepare(path, nil); err == nil {
		t.Fatal("accepted missing fixture identity")
	}
	facts.fixture = unicodeDigest([]byte("fixture"))
	identity, err := call.prepare(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer identity.file.Close()
	if err := call.retain(t.Name(), path, identity, nil, 42, nil, false, nil, 0); err == nil {
		t.Fatal("accepted an unobserved process terminal")
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := identity.check(path); err == nil {
		t.Fatal("accepted a replaced checker path")
	}
	files, err := os.ReadDir(filepath.Join(dir, "attempt.line-break"))
	if err != nil || len(files) != 0 {
		t.Fatalf("unbound input produced evidence: %v / %v", files, err)
	}
}

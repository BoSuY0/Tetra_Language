package unicodefacts

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func fixtureScope() Scope {
	return Scope{Kind: FixtureScope, Attempt: "attempt-9", Target: Target,
		CandidateSHA: strings.Repeat("1", 40), CandidateTree: strings.Repeat("2", 40),
		SourceRevisionSHA256: strings.Repeat("a", 64), EnvironmentSHA256: strings.Repeat("b", 64)}
}

func oneRowFrame() []byte {
	frame := append([]byte("L170"), make([]byte, 4)...)
	frame = binary.LittleEndian.AppendUint32(frame, 1)
	frame = binary.LittleEndian.AppendUint32(frame, 7)
	return append(frame, 1, 0, 1, 0, 'A', 0, 2)
}

func sample(status string, scope Scope) (Expectation, receipt) {
	frame := oneRowFrame()
	mode, control, exit := RunMode, "", 42
	if status[0] == 'F' {
		frame[0] = 'B'
		mode, control, exit = RejectionMode, "corrupt-tag", 1
	}
	c := Case{Subject: "line-break", ID: casePrefix + "TestTiny/frame", Control: control}
	e := Expectation{Case: c, Mode: mode, FixturePath: "tiny.txt.gz",
		Fixture: digest([]byte("fixture")), Checker: digest([]byte("checker")),
		Frame: digest(frame), Status: status}
	r := receipt{Schema: ReceiptSchema, Attempt: scope.Attempt, Scope: scope.Kind,
		Target: scope.Target, Subject: c.Subject, CaseID: c.ID, Control: control,
		Mode: mode, FixturePath: e.FixturePath, Fixture: e.Fixture, Checker: e.Checker,
		Frame: e.Frame, FrameBytes: frame, ProcessState: "exited", ExitCode: &exit,
		Status: status, StdoutSize: len(status)}
	return e, r
}

func receiptBytes(t *testing.T, r receipt) []byte {
	t.Helper()
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}

func writeFixtureReceipt(t *testing.T, dir string, scope Scope, c Case, raw []byte,
) (Binding, string) {
	t.Helper()
	root := filepath.Join(dir, scope.Attempt+"."+c.Subject)
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, digest([]byte(c.ID+"\x00"+c.Control)).SHA256+".json")
	if err := os.WriteFile(path, raw, 0o400); err != nil {
		t.Fatal(err)
	}
	return Binding{Case: c, Scope: scope, Receipt: digest(raw)}, path
}

func privateDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(t.TempDir(), "receipts-")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestReconcileProtocolPairs(t *testing.T) {
	for _, row := range []struct {
		name, want, seen string
		exit             int
		outcome          Outcome
	}{
		{"one-row", "P000001000000", "P000001000000", 42, LocalMatch},
		{"explicit-rejection", "F000000001005", "F000000001005", 1, LocalMatch},
		{"wrong-rejection-code", "F000000001005", "F000000001007", 1, LocalMismatch},
		{"wrong-rejection-row", "F000000001005", "F000001001005", 1, LocalMismatch},
		{"valid-unexpectedly-rejected", "P000001000000", "F000000001005", 1, LocalMismatch},
		{"rejection-unexpectedly-accepted", "F000000001005", "P000001000000", 42, LocalMismatch},
		{"positive-wrong-row-count", "P000001000000", "P000002000000", 42, LocalMismatch},
		{"generic-nonzero", "F000000001005", "F000000001005", 2, Incomplete},
		{"go-success-not-native-success", "P000001000000", "P000001000000", 0, Incomplete},
		{"positive-paired-with-rejection-exit", "P000001000000", "P000001000000", 1, Incomplete},
		{"negative-paired-with-positive-exit", "F000000001005", "F000000001005", 42, Incomplete},
		{"invalid-positive-status", "P000001000000", "P000001000001", 42, Incomplete},
		{"invalid-rejection-status", "F000000001005", "F000000000000", 1, Incomplete},
	} {
		t.Run(row.name, func(t *testing.T) {
			scope := fixtureScope()
			e, r := sample(row.want, scope)
			r.Status, r.ExitCode, r.StdoutSize = row.seen, &row.exit, len(row.seen)
			dir := privateDir(t)
			b, _ := writeFixtureReceipt(t, dir, scope, e.Case, receiptBytes(t, r))
			got, err := Reconcile(dir, scope, []Expectation{e}, []Binding{b})
			if err != nil || len(got) != 1 || got[0].Outcome != row.outcome {
				t.Fatalf("expected %s, got %+v / %v", row.outcome, got, err)
			}
			if row.outcome == Incomplete && got[0].Terminal != nil ||
				row.outcome != Incomplete && (got[0].Terminal == nil ||
					got[0].Terminal.Exit != row.exit || got[0].Terminal.Status != row.seen) {
				t.Fatalf("wrong terminal: %+v", got[0].Terminal)
			}
		})
	}
}

func TestReconcileRefusesForeignOrShearedEvidence(t *testing.T) {
	for _, row := range []struct {
		name string
		edit func(*receipt)
	}{
		{"other-attempt", func(r *receipt) { r.Attempt = "another" }},
		{"foreign-scope", func(r *receipt) { r.Scope = WholeFileScope }},
		{"foreign-target", func(r *receipt) { r.Target = "linux-arm64" }},
		{"foreign-subject", func(r *receipt) { r.Subject = "bidi" }},
		{"foreign-case", func(r *receipt) { r.CaseID += "-another" }},
		{"foreign-call", func(r *receipt) { r.Control = "other-call" }},
		{"unknown-mode", func(r *receipt) { r.Mode = "build" }},
		{"mode-swap", func(r *receipt) { r.Mode = RunMode }},
		{"foreign-corpus", func(r *receipt) { r.Fixture = digest([]byte("other corpus")) }},
		{"foreign-checker", func(r *receipt) { r.Checker = digest([]byte("other checker")) }},
		{"fixture-name", func(r *receipt) { r.FixturePath = "alternative.gz" }},
		{"different-bytes-same-claim", func(r *receipt) { r.FrameBytes[0] = 'L' }},
		{"different-bytes-and-claim", func(r *receipt) {
			r.FrameBytes[0] = 'L'
			r.Frame = digest(r.FrameBytes)
		}},
		{"missing-frame", func(r *receipt) { r.FrameBytes = nil }},
		{"interrupted", func(r *receipt) { r.Interrupted = true }},
		{"abnormal", func(r *receipt) { r.ProcessState = "abnormal" }},
		{"no-exit", func(r *receipt) { r.ExitCode = nil }},
		{"no-status", func(r *receipt) { r.Status = "" }},
		{"stdout-length", func(r *receipt) { r.StdoutSize-- }},
		{"stderr-bytes", func(r *receipt) { r.StderrSize = 1 }},
	} {
		t.Run(row.name, func(t *testing.T) {
			scope := fixtureScope()
			e, r := sample("F000000001005", scope)
			row.edit(&r)
			dir := privateDir(t)
			b, _ := writeFixtureReceipt(t, dir, scope, e.Case, receiptBytes(t, r))
			requireIncomplete(t, dir, scope, e, []Binding{b})
		})
	}
	for _, edit := range []struct {
		name string
		f    func([]byte) []byte
	}{
		{"truncated-record", func(s []byte) []byte { return s[:len(s)-3] }},
		{"omitted-zero", func(s []byte) []byte {
			return bytes.Replace(s, []byte(`,"interrupted":false`), nil, 1)
		}},
		{"duplicated-key", func(s []byte) []byte {
			return bytes.Replace(s, []byte(`"exit_code":42`), []byte(`"exit_code":42,"exit_code":42`), 1)
		}},
		{"alias-key", func(s []byte) []byte {
			return bytes.Replace(s, []byte(`"exit_code"`), []byte(`"EXIT_CODE"`), 1)
		}},
		{"unknown-environment-key", func(s []byte) []byte {
			return bytes.Replace(s, []byte(`"schema":`), []byte(`"environment":"other","schema":`), 1)
		}},
	} {
		t.Run(edit.name, func(t *testing.T) {
			scope := fixtureScope()
			e, r := sample("P000001000000", scope)
			dir := privateDir(t)
			b, _ := writeFixtureReceipt(t, dir, scope, e.Case, edit.f(receiptBytes(t, r)))
			requireIncomplete(t, dir, scope, e, []Binding{b})
		})
	}
}

func requireIncomplete(t *testing.T, dir string, scope Scope, e Expectation, bound []Binding) {
	t.Helper()
	got, err := Reconcile(dir, scope, []Expectation{e}, bound)
	if err != nil || len(got) != 1 || got[0].Outcome != Incomplete ||
		got[0].Terminal != nil || got[0].Reason == "" {
		t.Fatalf("wanted incomplete without terminal, got %+v / %v", got, err)
	}
}

func TestReconcileIndependentBindingsAndMissingSibling(t *testing.T) {
	scope := fixtureScope()
	e, r := sample("F000000001005", scope)
	r.Status = "F000000001007"
	dir := privateDir(t)
	b, _ := writeFixtureReceipt(t, dir, scope, e.Case, receiptBytes(t, r))
	sibling, siblingReceipt := sample("P000001000000", scope)
	siblingBound, siblingPath := writeFixtureReceipt(
		t, dir, scope, sibling.Case, receiptBytes(t, siblingReceipt),
	)

	wanted := []Expectation{e, sibling}
	pins := []Binding{b, siblingBound}
	got, err := Reconcile(dir, scope, wanted, pins)
	if err != nil || len(got) != 2 || got[0].Outcome != LocalMismatch ||
		got[0].Terminal.Status != r.Status || got[1].Outcome != LocalMatch {
		t.Fatalf("wrong original observations: %+v / %v", got, err)
	}
	if err := os.Remove(siblingPath); err != nil {
		t.Fatal(err)
	}
	for _, remaining := range [][]Binding{pins, {b}} {
		after, err := Reconcile(dir, scope, wanted, remaining)
		if err != nil || len(after) != 2 || after[0].Outcome != LocalMismatch ||
			*after[0].Terminal != *got[0].Terminal || after[1].Outcome != Incomplete {
			t.Fatalf("lost exact mismatch after deletion: %+v / %v", after, err)
		}
	}
	requireIncomplete(t, dir, scope, e, nil)
	requireIncomplete(t, dir, scope, e, []Binding{b, b})
	for _, change := range []func(*Binding){
		func(b *Binding) { b.Scope.Attempt = "foreign" },
		func(b *Binding) { b.Scope.CandidateSHA = strings.Repeat("3", 40) },
		func(b *Binding) { b.Scope.CandidateTree = strings.Repeat("4", 40) },
		func(b *Binding) { b.Scope.SourceRevisionSHA256 = strings.Repeat("c", 64) },
		func(b *Binding) { b.Scope.EnvironmentSHA256 = strings.Repeat("d", 64) },
		func(b *Binding) { b.Scope.BidiEnd = "1" },
		func(b *Binding) { b.Receipt.SHA256 = strings.Repeat("e", 64) },
	} {
		copy := b
		change(&copy)
		requireIncomplete(t, dir, scope, e, []Binding{copy})
	}
	if got, err := Reconcile(dir, scope, []Expectation{e, e}, []Binding{b}); err == nil || got != nil {
		t.Fatalf("accepted duplicate expected case: %+v / %v", got, err)
	}
	if got, err := Reconcile(dir, scope, []Expectation{e}, pins); err == nil || got != nil {
		t.Fatalf("accepted unrelated binding: %+v / %v", got, err)
	}
	e.Mode = "unknown"
	if got, err := Reconcile(dir, scope, []Expectation{e}, []Binding{b}); err == nil || got != nil {
		t.Fatalf("accepted an unknown expected mode: %+v / %v", got, err)
	}
}

func TestReconcileWholeFileCaseAndFrame(t *testing.T) {
	scope := fixtureScope()
	scope.Kind, scope.Exhaustive = WholeFileScope, "1"
	e, r := sample("P000001000000", scope)
	const parent = casePrefix + "TestSurfaceTextUnicode17OfficialLineBreakExhaustiveRuntime"
	e.Case.ID = parent + "/00000-00000"
	e.FixturePath = "tools/unicodegen/testdata/17.0.0/LineBreakTest.txt.gz"
	r.CaseID, r.FixturePath = e.Case.ID, e.FixturePath
	dir := privateDir(t)
	b, _ := writeFixtureReceipt(t, dir, scope, e.Case, receiptBytes(t, r))
	got, err := Reconcile(dir, scope, []Expectation{e}, []Binding{b})
	if err != nil || len(got) != 1 || got[0].Outcome != LocalMatch {
		t.Fatalf("expected explicit batch match, got %+v / %v", got, err)
	}
	e.Case.ID = parent + "/00001-00001"
	r.CaseID = e.Case.ID
	b, _ = writeFixtureReceipt(t, dir, scope, e.Case, receiptBytes(t, r))
	requireIncomplete(t, dir, scope, e, []Binding{b})

	e.Mode, e.Status, e.Case.ID = RejectionMode, "F000029000002", parent+"/failure-status"
	e.Case.Control = "inline-row-41"
	if !e.valid(scope) {
		t.Fatal("rejected known inline control")
	}
	e.Case.Control = ""
	if e.valid(scope) {
		t.Fatal("accepted an aggregate failure-status as an individual call")
	}
	scope.BidiStart = "12"
	if scope.valid() {
		t.Fatal("accepted narrowed whole-file mode")
	}
}

func TestReconcileRefusesUnsafeReceiptFiles(t *testing.T) {
	scope := fixtureScope()
	e, r := sample("P000001000000", scope)
	dir := privateDir(t)
	b, name := writeFixtureReceipt(t, dir, scope, e.Case, receiptBytes(t, r))
	if err := os.Rename(name, name+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(name+".moved", name); err != nil {
		t.Fatal(err)
	}
	requireIncomplete(t, dir, scope, e, []Binding{b})
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(name, 0o400); err != nil {
		t.Fatal(err)
	}
	requireIncomplete(t, dir, scope, e, []Binding{b})
}

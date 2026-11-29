package proof

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONIngressProcessAndReplay(t *testing.T) {
	process := `{"schema":"tetra.test.process-behavior-scan.v1",` +
		`"entries":[{"directory":"compiler/example","class":"process-behavior",` +
		`"future":true}],"future":1}`
	replay := `{"schema":"tetra.test.build-replay.v1","mode":"replay",` +
		`"tests":[{"test":"./p/TestA","inside_record":true,"reason":"",` +
		`"entries":[],"future":true}],"future":1}`
	for _, tc := range []struct {
		name, raw string
		read      func(string) error
		wantError bool
	}{
		{"process future fields", process, func(s string) error {
			_, err := ReadProcessScan(strings.NewReader(s))
			return err
		}, false},
		{"process torn", process[:len(process)-1], func(s string) error {
			_, err := ReadProcessScan(strings.NewReader(s))
			return err
		}, true},
		{"replay future fields", replay, func(s string) error {
			_, err := ReadReplay(strings.NewReader(s))
			return err
		}, false},
		{"replay trailing value", replay + ` {}`, func(s string) error {
			_, err := ReadReplay(strings.NewReader(s))
			return err
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.read(tc.raw); (err != nil) != tc.wantError {
				t.Fatalf("read error = %v, want error %t", err, tc.wantError)
			}
		})
	}
}

func TestJSONHistoricalValidationRecord(t *testing.T) {
	dir := os.Getenv("TETRA_ADMIT_SAMPLE_DIR")
	if dir == "" {
		t.Skip("set TETRA_ADMIT_SAMPLE_DIR to a task-owned historical fixture")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "validation.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record verdictValidation
	if err := readVerdictJSON(strings.NewReader(string(raw)), &record); err != nil ||
		record.Schema != "tetra.test.build-validation.v1" || len(record.Entries) != 1 {
		t.Fatalf("historical validation = %+v, error = %v", record, err)
	}
}

func TestJSONIngressVerdictValidation(t *testing.T) {
	// Shape from the stored build-validation.v1 record, including timing fields.
	good := `{"schema":"tetra.test.build-validation.v1","ledger_digest":"abc",` +
		`"image_identity":"image","validator_identity":"validator",` +
		`"lookup_source_bound_digest":"lookup","entries":[{"index":0,` +
		`"entry_digest":"digest","compiler_identity":"compiler",` +
		`"validated":true,"reason":"","validation_elapsed_ns":210287114}]}`
	for _, tc := range []struct {
		name, raw string
		wantError bool
	}{
		{"stored shape", good, false},
		{"unknown field", strings.Replace(good, `"schema":`, `"unknown":1,"schema":`, 1), true},
		{"trailing value", good + ` {}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var value verdictValidation
			err := readVerdictJSON(strings.NewReader(tc.raw), &value)
			if (err != nil) != tc.wantError {
				t.Fatalf("read error = %v, want error %t", err, tc.wantError)
			}
		})
	}
}

func TestJSONIngressVerdictLedger(t *testing.T) {
	row := `{"schema":"tetra.test.entry-ledger.v1","test":"./p/TestA",` +
		`"entry":"Build","unrecordable":true,"future":1}`
	index, reason, detail := 0, "baseline_unvalidated", "recording_incomplete"
	verdict := buildVerdict{
		Entries: []verdictEntry{{Index: &index, EntryDigest: verdictHash([]byte(row)),
			Test: "./p/TestA", Status: "refused", Reason: &reason, Detail: detail}},
		Tests: []verdictTest{{Test: "./p/TestA", Status: "unknown", Reason: &reason,
			Entries: []int{0}}},
	}
	validationJSON := `{"entries":[{"index":0,"entry_digest":"` +
		verdictHash([]byte(row)) + `","validated":false,"reason":"recording_incomplete"}]}`
	var validation verdictValidation
	if err := readVerdictJSON(strings.NewReader(validationJSON), &validation); err != nil {
		t.Fatal(err)
	}
	binding := VerdictBinding{TestID: "./p/TestA", RequestedTests: []string{"./p/TestA"},
		LedgerDigest: verdictHash([]byte(row + "\n"))}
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
			_, err := readVerdictLedger(verdict, validation, strings.NewReader(tc.raw),
				binding, VerdictOutcome{})
			if (err != nil) != tc.wantError {
				t.Fatalf("read error = %v, want error %t", err, tc.wantError)
			}
		})
	}
}

func TestJSONIngressGoListFrames(t *testing.T) {
	first := `{"Dir":"/image/a","ImportPath":"example/a",` +
		`"Future":{"strings":["}","\\\"{",{"nested":true}]}}`
	second := `{"Dir":"/image/b","ImportPath":"example/b"}`
	for _, tc := range []struct {
		name, raw string
		wantError bool
	}{
		{"concatenated objects", "\n" + first + second + "\n", false},
		{"torn last object", first + second[:len(second)-1], true},
		{"malformed object", first + `{"Dir":}`, true},
		{"null object", first + `null`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewTypedProcessClassifier("/image", []byte(tc.raw))
			if (err != nil) != tc.wantError {
				t.Fatalf("classifier error = %v, want error %t", err, tc.wantError)
			}
			if err == nil && len(got.packages) != 2 {
				t.Fatalf("packages = %d, want 2", len(got.packages))
			}
		})
	}
}

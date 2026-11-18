package evidence

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONIngressCompilerLedger(t *testing.T) {
	id := "./compiler/tests/memory/TestCleanupOnlyReleaseUnderAnAddressSpaceCap"
	digest := strings.Repeat("a", 64)
	// Includes fields from the stored entry.jsonl that this reader does not use.
	row := fmt.Sprintf(`{"schema":"tetra.test.entry-ledger.v1","test":%q,`+
		`"entry":"BuildFileWithStatsOpt","input_digest":%q,"env_digest":%q,`+
		`"runtime_digest":%q,"unrecordable":true,"reason":"unrecordable",`+
		`"output_digests":{"executable":%q},"build":{"source":"AA=="}}`,
		id, digest, digest, digest, digest)
	for _, tc := range []struct {
		name, raw string
		wantError bool
	}{
		{"stored fields", row + "\n", false},
		{"valid final row without newline", row, true},
		{"torn final row", row[:len(row)-1], true},
		{"malformed row", row[:len(row)-1] + "\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ReadLedger([]byte(tc.raw), id, t.TempDir())
			if (err != nil) != tc.wantError || (err == nil && got.Complete) {
				t.Fatalf("ledger = %+v, error = %v", got, err)
			}
		})
	}
}

func TestJSONHistoricalCompilerLedger(t *testing.T) {
	dir := os.Getenv("TETRA_ADMIT_SAMPLE_DIR")
	if dir == "" {
		t.Skip("set TETRA_ADMIT_SAMPLE_DIR to a task-owned historical fixture")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "entry.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	id := "./compiler/tests/memory/TestCleanupOnlyReleaseUnderAnAddressSpaceCap"
	got, err := ReadLedger(raw, id, t.TempDir())
	if err != nil || got.Complete {
		t.Fatalf("historical ledger = %+v, error = %v", got, err)
	}
}

func TestJSONIngressEvidenceEnvelope(t *testing.T) {
	payload := json.RawMessage(`{"example":1}`)
	raw, err := json.Marshal(envelope{Payload: payload, Digest: Digest(payload)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, raw string
		wantError bool
	}{
		{"writer envelope", string(raw), false},
		{"unknown envelope field", strings.Replace(string(raw), "{", `{"extra":1,`, 1), true},
		{"trailing value", string(raw) + ` {}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got envelope
			err := decodeOne([]byte(tc.raw), &got)
			if (err != nil) != tc.wantError {
				t.Fatalf("decode error = %v, want error %t", err, tc.wantError)
			}
		})
	}
}

package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"tetra_language/compiler/internal/entryledger"
)

func verdictFixture(t *testing.T) (entryledger.Entry, validationRecord) {
	t.Helper()
	identity := strings.Repeat("a", 64)
	entry := entryledger.Entry{Schema: entryledger.Schema, Test: "test/one",
		Entry:        "BuildFileWithStatsOpt",
		Unrecordable: true, Reason: entryledger.ShadowReason, EnvDigest: "environment",
		RuntimeDigest: "runtime", OutputDigests: map[string]string{"executable": "old"},
		Build: &entryledger.BuildInput{Source: []byte("source"), ProcessArgs: []string{"test"},
			GoRuntimeVersion: "go1.26.5-X:nodwarf5", Files: []entryledger.InputFile{{
				Class: "compiler", Path: "/proc/self/exe", Digest: identity,
			}}}}
	raw, err := json.Marshal(entry.Build)
	if err != nil {
		t.Fatal(err)
	}
	entry.InputDigest = entryledger.Digest(raw)
	raw, err = json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	record := validationRecord{Schema: validationSchema, LedgerDigest: "ledger",
		ImageIdentity: "image", ValidatorIdentity: "validator", Entries: []validationEntry{{
			Index: 0, EntryDigest: entryledger.Digest(raw), CompilerIdentity: identity,
			Validated: true,
		}}}
	return entry, record
}

func TestValidatedReplayRejectsUnboundValidation(t *testing.T) {
	entry, original := verdictFixture(t)
	for _, test := range []struct {
		name   string
		change func(*validationRecord)
	}{
		{"valid", func(*validationRecord) {}},
		{"ledger", func(r *validationRecord) { r.LedgerDigest = "different" }},
		{"image", func(r *validationRecord) { r.ImageIdentity = "different" }},
		{"validator", func(r *validationRecord) { r.ValidatorIdentity = "different" }},
		{"compiler", func(r *validationRecord) { r.Entries[0].CompilerIdentity = "different" }},
		{"entry digest", func(r *validationRecord) { r.Entries[0].EntryDigest = "different" }},
		{"index", func(r *validationRecord) { r.Entries[0].Index = 1 }},
		{"unknown reason", func(r *validationRecord) {
			r.Entries[0].Validated, r.Entries[0].Reason = false, "anything"
		}},
		{"missing row", func(r *validationRecord) { r.Entries = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			record := original
			record.Entries = append([]validationEntry(nil), original.Entries...)
			test.change(&record)
			raw, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			_, err = readValidationRecord(raw, []entryledger.Entry{entry}, "ledger", "image", "validator")
			if (err == nil) != (test.name == "valid") {
				t.Fatalf("validation result = %v", err)
			}
		})
	}
}

func TestValidatedReplayKeepsInvalidBaselineCompilerAsRefused(t *testing.T) {
	entry, record := verdictFixture(t)
	entry.Build.Files[0].Digest = "invalid"
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	record.Entries[0].EntryDigest = entryledger.Digest(raw)
	record.Entries[0].CompilerIdentity = ""
	record.Entries[0].Validated = false
	record.Entries[0].Reason = "recording_incomplete"
	raw, err = json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	_, err = readValidationRecord(raw, []entryledger.Entry{entry}, "ledger", "image", "validator")
	if err != nil {
		t.Fatalf("refused baseline row stopped unrelated replays: %v", err)
	}
}

func TestValidatedReplayClassifiesChangedCompiler(t *testing.T) {
	old, _ := verdictFixture(t)
	newIdentity := strings.Repeat("b", 64)
	for _, test := range []struct {
		name   string
		change func(*entryledger.Entry, *observation)
		status string
		reason string
	}{
		{"equal with a new allowed read", func(got *entryledger.Entry, _ *observation) {
			got.Build.EnvironmentReads = []entryledger.EnvironmentRead{{Name: "GOAMD64"}}
		}, "equal", ""},
		{"different output", func(got *entryledger.Entry, _ *observation) {
			got.OutputDigests["executable"] = "new"
		}, "changed", "output_mismatch"},
		{"unhooked file", func(_ *entryledger.Entry, o *observation) {
			o.err = errors.New("unrecorded file access")
		}, "refused", "tracer_refusal"},
		{"incomplete", func(got *entryledger.Entry, _ *observation) {
			got.Reason += "; environment variable outside the allowlist"
		}, "refused", "recording_incomplete"},
		{"wrong compiler", func(got *entryledger.Entry, _ *observation) {
			got.Build.Files[0].Digest = strings.Repeat("c", 64)
		}, "refused", "compiler_mismatch"},
		{"wrong environment", func(got *entryledger.Entry, _ *observation) {
			got.EnvDigest = "different"
		}, "refused", "environment_mismatch"},
		{"wrong runtime", func(got *entryledger.Entry, _ *observation) {
			got.Build.GoRuntimeVersion = "go-next"
		}, "refused", "runtime_mismatch"},
		{"wrong arguments", func(got *entryledger.Entry, _ *observation) {
			got.Build.ProcessArgs = []string{"other"}
		}, "refused", "arguments_mismatch"},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw, _ := json.Marshal(old)
			var got entryledger.Entry
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			got.Build.Files[0].Digest = newIdentity
			o := observation{job: job{entry: old}, entry: &got}
			test.change(&got, &o)
			status, reason, _ := classifyTracedReplay(o, newIdentity)
			if status != test.status || reason != test.reason {
				t.Fatalf("got %s/%s, want %s/%s", status, reason, test.status, test.reason)
			}
		})
	}
}

func TestBuildVerdictRequiresEveryBuildAndKnownAttribution(t *testing.T) {
	for _, test := range []struct {
		name      string
		entries   []entryledger.Entry
		rows      []buildVerdictEntry
		requested []string
		status    string
		reason    string
	}{
		{"all equal", []entryledger.Entry{{Test: "a"}, {Test: "a"}},
			[]buildVerdictEntry{{Status: "equal"}, {Status: "equal"}}, []string{"a"}, "equal", ""},
		{"refusal", []entryledger.Entry{{Test: "a"}, {Test: "a"}},
			[]buildVerdictEntry{{Status: "equal"}, {Status: "refused", Reason: "baseline_unvalidated"}},
			[]string{"a"}, "unknown", "baseline_unvalidated"},
		{"changed plus refusal", []entryledger.Entry{{Test: "a"}, {Test: "a"}},
			[]buildVerdictEntry{{Status: "refused"}, {Status: "changed", Reason: "output_mismatch"}},
			[]string{"a"}, "changed", "output_mismatch"},
		{"unknown attribution", []entryledger.Entry{{Test: "a"}, {Test: "unknown"}},
			[]buildVerdictEntry{{Status: "equal"}, {Status: "refused"}},
			[]string{"a"}, "unknown", "unknown_attribution"},
		{"zero builds", nil, nil, []string{"a"}, "unknown", "zero_builds"},
		{"missing manifest", []entryledger.Entry{{Test: "a"}},
			[]buildVerdictEntry{{Status: "equal"}}, nil, "unknown", "request_manifest_missing"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := buildTestVerdicts(test.entries, test.rows, test.requested)
			if len(got) != 1 || got[0].Status != test.status || got[0].Reason != test.reason {
				t.Fatalf("got %+v, want %s/%s", got, test.status, test.reason)
			}
		})
	}
}

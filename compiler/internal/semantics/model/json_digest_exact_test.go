package model

import (
	"testing"

	"tetra_language/compiler/internal/jsonexact"
	"tetra_language/compiler/internal/testkit/jsoncheck"
)

// The digest of a function contract and the digest of a privacy summary are
// stored and compared outside the process. Each must stay the digest of the
// text json.Marshal writes, whatever writes that text here.

func TestContractDigestPayloadsAreWrittenLikeJSON(t *testing.T) {
	jsoncheck.Exact[functionContractDigestPayload](t)
	jsoncheck.Exact[FunctionPrivacySummaryV1](t)
}

// A part that is passed to json.Marshal makes every digest slow. Nothing in
// these payloads is.
func TestContractDigestPayloadsAreWrittenStraightFromMemory(t *testing.T) {
	if report := jsonexact.Report[functionContractDigestPayload](); len(report) != 0 {
		t.Errorf("function contract digest payload: %q", report)
	}
	if report := jsonexact.Report[FunctionPrivacySummaryV1](); len(report) != 0 {
		t.Errorf("privacy summary: %q", report)
	}
}

func TestFunctionContractDigestIsTheDigestOfTheJSONText(t *testing.T) {
	digests := map[string]bool{}
	samples := jsoncheck.Samples[FunctionContractV1]()
	for number, contract := range samples {
		want := "sha256:" + jsoncheck.Digest(t, "", functionContractDigestPayloadOf(*contract))
		got, err := functionContractDigest(*contract)
		if err != nil || got != want {
			t.Fatalf("sample %d: digest %q, error %v, want %q", number, got, err, want)
		}
		digests[got] = true
	}
	if len(digests) < len(samples)/2 {
		t.Fatalf("%d samples gave %d digests", len(samples), len(digests))
	}
}

func TestFunctionPrivacySummaryDigestIsTheDigestOfTheJSONText(t *testing.T) {
	const prefix = "tetra.semantic.function-privacy-summary.v1\x00"
	digests := map[string]bool{}
	samples := jsoncheck.Samples[FunctionPrivacySummaryV1]()
	for number, summary := range samples {
		canonical := canonicalFunctionPrivacySummaryV1(*summary)
		want := "sha256:" + jsoncheck.Digest(t, prefix, canonical)
		got, err := functionPrivacySummaryDigestV1(*summary)
		if err != nil || got != want {
			t.Fatalf("sample %d: digest %q, error %v, want %q", number, got, err, want)
		}
		digests[got] = true
	}
	if len(digests) < len(samples)/2 {
		t.Fatalf("%d samples gave %d digests", len(samples), len(digests))
	}
}

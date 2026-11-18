package allocplan

import (
	"testing"

	"tetra_language/compiler/internal/jsonexact"
	"tetra_language/compiler/internal/testkit/jsoncheck"
)

// The digest of a release plan is stored and compared outside the process.
// It must stay the digest of the text json.Marshal writes, whatever writes
// that text here.

func TestReleasePlanIsWrittenLikeJSON(t *testing.T) {
	jsoncheck.Exact[ReleasePlanV1](t)
}

// A part that is passed to json.Marshal makes every digest slow. Nothing in
// a release plan is.
func TestReleasePlanIsWrittenStraightFromMemory(t *testing.T) {
	if report := jsonexact.Report[ReleasePlanV1](); len(report) != 0 {
		t.Errorf("release plan: %q", report)
	}
}

func TestReleasePlanDigestIsTheDigestOfTheJSONText(t *testing.T) {
	digests := map[string]bool{}
	samples := jsoncheck.Samples[ReleasePlanV1]()
	for number, plan := range samples {
		want := ReleasePlanDigestPrefixV1 + jsoncheck.Digest(t, "", *plan)
		got, err := releasePlanDigestCanonical(*plan)
		if err != nil || got != want {
			t.Fatalf("sample %d: digest %q, error %v, want %q", number, got, err, want)
		}
		digests[got] = true
	}
	if len(digests) < len(samples)/2 {
		t.Fatalf("%d samples gave %d digests", len(samples), len(digests))
	}
}

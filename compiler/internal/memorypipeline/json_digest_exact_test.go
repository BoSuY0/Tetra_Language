package memorypipeline

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/jsonexact"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/testkit/jsoncheck"
)

// Program IDs, function digests and module plan digests are stored and
// compared outside the process. Each must stay the digest of the text
// json.Marshal writes, whatever writes that text here.

func TestDigestPayloadsAreWrittenLikeJSON(t *testing.T) {
	jsoncheck.Exact[programDigestPayload](t)
	jsoncheck.Exact[modulePlanDigestPayload](t)
}

// A part that is passed to json.Marshal makes every digest slow. Only the
// text of a fact kind comes from its method, and each of those is kept.
func TestDigestPayloadsAreWrittenStraightFromMemory(t *testing.T) {
	for _, payload := range []struct {
		typ  reflect.Type
		want []string
	}{
		{reflect.TypeFor[programDigestPayload](), []string{}},
		{reflect.TypeFor[plir.Function](), []string{"kept: plir.FactKind"}},
		{reflect.TypeFor[modulePlanDigestPayload](), []string{"kept: plir.FactKind"}},
	} {
		if report := jsonexact.ReportOf(payload.typ); !reflect.DeepEqual(report, payload.want) {
			t.Errorf("%s: %q, want %q", payload.typ, report, payload.want)
		}
	}
}

func TestDigestPayloadIsTheDigestOfTheJSONText(t *testing.T) {
	checkDigestPayload[programDigestPayload](t)
	checkDigestPayload[plir.Function](t)
	checkDigestPayload[modulePlanDigestPayload](t)
}

func checkDigestPayload[T any](t *testing.T) {
	t.Helper()
	digests := map[string]bool{}
	samples := jsoncheck.Samples[T]()
	for number, sample := range samples {
		want := jsoncheck.Digest(t, "", *sample)
		got, err := digestPayload(sample)
		if err != nil || got != want {
			t.Fatalf("%T sample %d: digest %q, error %v, want %q", *sample, number, got, err, want)
		}
		digests[got] = true
	}
	if len(digests) < len(samples)/2 {
		t.Fatalf("%T: %d samples gave %d digests", *new(T), len(samples), len(digests))
	}
}

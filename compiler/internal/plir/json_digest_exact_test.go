package plir

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/jsonexact"
	"tetra_language/compiler/internal/testkit/jsoncheck"
)

// The digests of a cleanup plan and of an async frame layout are stored and
// compared outside the process, and a function summary is compared with its
// semantic contract as JSON text. Each text must stay the text json.Marshal
// writes, whatever writes it here.

func TestDigestPayloadsAreWrittenLikeJSON(t *testing.T) {
	jsoncheck.Exact[cleanupPlanDigestPayload](t)
	jsoncheck.Exact[AsyncSuspendPointV1](t)
	jsoncheck.Exact[FunctionSummary](t)
	jsoncheck.Exact[Function](t)
}

// A part that is passed to json.Marshal makes every digest slow. Only the
// text of a fact kind comes from its method, and each of those is kept.
func TestDigestPayloadsAreWrittenStraightFromMemory(t *testing.T) {
	for _, payload := range []struct {
		typ  reflect.Type
		want []string
	}{
		{reflect.TypeFor[cleanupPlanDigestPayload](), []string{}},
		{reflect.TypeFor[AsyncSuspendPointV1](), []string{}},
		{reflect.TypeFor[FunctionSummary](), []string{}},
		{reflect.TypeFor[Function](), []string{"kept: plir.FactKind"}},
	} {
		if report := jsonexact.ReportOf(payload.typ); !reflect.DeepEqual(report, payload.want) {
			t.Errorf("%s: %q, want %q", payload.typ, report, payload.want)
		}
	}
}

// Every fact kind, named or not, is written the way its method writes it:
// the first time, when its text is not kept yet, and after that.
func TestFactKindsAreWrittenLikeJSON(t *testing.T) {
	var kinds []FactKind
	for kind := FactKind(-3); kind < 300; kind++ {
		kinds = append(kinds, kind)
	}
	// Numbers that share their low bits with a named kind.
	kinds = append(kinds, 1<<40, 1<<40+FactOwned, 256+FactOwned, -1<<63)
	want, err := json.Marshal(kinds)
	if err != nil {
		t.Fatal(err)
	}
	for pass := range 2 {
		got, err := jsonexact.Append(nil, &kinds)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("pass %d: error %v\n got %s\nwant %s", pass, err, got, want)
		}
	}
}

func TestCleanupPlanDigestIsTheDigestOfTheJSONText(t *testing.T) {
	for _, none := range [][]CleanupAction{nil, {}} {
		if got, err := CleanupPlanDigest(none); got != "" || err != nil {
			t.Fatalf("no actions: digest %q, error %v", got, err)
		}
	}
	digests := map[string]bool{}
	var actions []CleanupAction
	for _, sample := range jsoncheck.Samples[CleanupAction]() {
		actions = append(actions, *sample)
		want := "cleanup:sha256:" + jsoncheck.Digest(t, "", cleanupPlanDigestPayload{
			Schema:  "tetra.plir.cleanup-plan.v1",
			Actions: actions,
		})
		got, err := CleanupPlanDigest(actions)
		if err != nil || got != want {
			t.Fatalf("%d actions: digest %q, error %v, want %q", len(actions), got, err, want)
		}
		digests[got] = true
	}
	if len(digests) != len(actions) {
		t.Fatalf("%d plans gave %d digests", len(actions), len(digests))
	}
}

func TestAsyncFrameLayoutDigestIsTheDigestOfTheJSONText(t *testing.T) {
	digests := map[string]bool{}
	samples := jsoncheck.Samples[AsyncSuspendPointV1]()
	for number, sample := range samples {
		covered := *sample
		covered.FrameLayoutDigest = ""
		want := "async-frame:sha256:" + jsoncheck.Digest(t, "", covered)
		got, err := AsyncFrameLayoutDigestV1(*sample)
		if err != nil || got != want {
			t.Fatalf("sample %d: digest %q, error %v, want %q", number, got, err, want)
		}
		digests[got] = true
	}
	if len(digests) < len(samples)/2 {
		t.Fatalf("%d samples gave %d digests", len(samples), len(digests))
	}
}

// compareFunctionSummaryTexts must tell the same pairs of summaries apart as
// a comparison of the two texts json.Marshal writes, in the same words: also
// when the buffer it keeps holds a longer text from the call before.
func TestFunctionSummaryTextsAreComparedLikeJSON(t *testing.T) {
	reference := func(name string, actual, expected *FunctionSummary) error {
		actualJSON, err := json.Marshal(*actual)
		if err != nil {
			return fmt.Errorf("function summary %q projection: %w", name, err)
		}
		expectedJSON, err := json.Marshal(*expected)
		if err != nil {
			return fmt.Errorf("function summary %q semantic projection: %w", name, err)
		}
		if string(actualJSON) != string(expectedJSON) {
			return fmt.Errorf(
				"function summary %q does not match its authenticated semantic contract", name)
		}
		return nil
	}
	samples := jsoncheck.Samples[FunctionSummary]()
	// A summary read back from its text is another value with the same text.
	var reread []*FunctionSummary
	for _, sample := range samples {
		text, err := json.Marshal(sample)
		if err != nil {
			t.Fatal(err)
		}
		again := new(FunctionSummary)
		if err := json.Unmarshal(text, again); err != nil {
			t.Fatal(err)
		}
		reread = append(reread, again)
	}
	equal, different := 0, 0
	check := func(actual, expected *FunctionSummary) {
		t.Helper()
		want := reference("f", actual, expected)
		got := compareFunctionSummaryTexts("f", actual, expected)
		if (got == nil) != (want == nil) || got != nil && got.Error() != want.Error() {
			t.Fatalf("got %v, want %v", got, want)
		}
		if want == nil {
			equal++
		} else {
			different++
		}
	}
	for first := range samples {
		for second := range samples {
			check(samples[first], samples[second])
			check(samples[first], reread[second])
		}
		// Two texts with one byte more near the end, or near the start.
		longer := *samples[first]
		longer.ThrowsType += "x"
		check(samples[first], &longer)
		check(&longer, samples[first])
		longer = *samples[first]
		longer.ContractSchema = "x" + longer.ContractSchema
		check(samples[first], &longer)
		check(&longer, samples[first])
		// Two texts of one length.
		other := longer
		other.ContractSchema = "y" + samples[first].ContractSchema
		check(&other, &longer)
	}
	if equal < len(samples) || different < len(samples) {
		t.Fatalf("%d equal pairs and %d different ones: too few to tell", equal, different)
	}
}

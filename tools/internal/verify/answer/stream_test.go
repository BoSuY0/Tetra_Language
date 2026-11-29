package answer

import (
	"encoding/json"
	"strings"
	"testing"
)

func event(t *testing.T, action, pkg, test, output string) []byte {
	t.Helper()
	b, err := json.Marshal(testEvent{Action: action, Package: pkg, Test: test, Output: output})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestStreamEmitsFailuresImmediately(t *testing.T) {
	cases := []struct {
		name, test, output string
		want               string
	}{
		{"test", "TestX", "    x_test.go:8: expected 3", "./tools/p/TestX"},
		{"package build", "", "compile error", "./tools/p"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []Failure
			s := NewStream("results.jsonl", func(f Failure) { got = append(got, f) })
			line := event(t, "output", "tetra_language/tools/p", tc.test, tc.output)
			if err := s.Accept(line); err != nil {
				t.Fatal(err)
			}
			if len(got) != 0 {
				t.Fatal("failure emitted before terminal event")
			}
			if err := s.Accept(event(t, "fail", "tetra_language/tools/p", tc.test, "")); err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Test != tc.want || got[0].Summary != strings.TrimSpace(tc.output) ||
				got[0].Log != "results.jsonl" {
				t.Fatalf("unexpected digest: %+v", got)
			}
		})
	}
}

func TestStreamBoundsAndDeduplicates(t *testing.T) {
	var got []Failure
	s := NewStream("full.jsonl", func(f Failure) { got = append(got, f) })
	for _, row := range [][]byte{
		event(t, "output", "tetra_language/p", "TestA/sub", strings.Repeat("x", 900)),
		event(t, "fail", "tetra_language/p", "TestA/sub", ""),
		event(t, "fail", "tetra_language/p", "TestA/sub", ""),
		event(t, "fail", "tetra_language/p", "TestA", ""),
		event(t, "fail", "tetra_language/p", "", ""),
	} {
		if err := s.Accept(row); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 1 || !got[0].Truncated || len(got[0].Summary) != diagnosticLimit {
		t.Fatalf("unexpected failures: %+v", got)
	}
	if err := s.Accept([]byte("{")); err == nil {
		t.Fatal("malformed event was accepted")
	}
}

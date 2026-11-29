package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

func TestDraftGoRosterScope(t *testing.T) {
	for _, scope := range []string{"", ".", "./...", "tools/...", "internal/testdata/p",
		"internal/_hidden", "internal/.hidden", "../other", "internal/vendor/p"} {
		var out, diagnostic bytes.Buffer
		args := []string{"--approved", strings.Repeat("a", 40), "--package", scope}
		if code := draftGoRoster("", args, &out, &diagnostic); code != 4 || out.Len() != 0 {
			t.Fatalf("unexpected result for %q: code=%d stdout=%q", scope, code, out.String())
		}
	}
	assertions := map[string][]string{
		"TestLast": {"last_test.go"}, "ExampleFirst": {"first_test.go"},
		"BenchmarkWork": {"last_test.go"}, "TestSourceOnly": {"first_test.go"},
		"TestAmbiguous": {"first_test.go", "last_test.go"},
	}
	got, err := draftGoCases([]byte("TestLast\nBenchmarkWork\nExampleFirst\n"), assertions)
	want := []testallplan.GoRosterCase{
		{Name: "ExampleFirst", Assertion: "first_test.go"},
		{Name: "TestLast", Assertion: "last_test.go"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("cases = %+v, err = %v, want %+v", got, err, want)
	}
	for _, output := range []string{
		"TestUnexpected\n", "TestLast\nTestLast\n", "TestAmbiguous\n", "PASS\n", "\n",
	} {
		if got, err := draftGoCases([]byte(output), assertions); err == nil || got != nil {
			t.Fatalf("non-list output %q accepted: %+v", output, got)
		}
	}
}

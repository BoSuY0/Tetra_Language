package compose

import "testing"

func TestBuildFailureNeverPasses(t *testing.T) {
	cases := []struct {
		name, log, evidence string
		missing             []string
		ok                  bool
		message             string
	}{
		{"unknown", "build.log", "", nil, true, "build failed; missing dependencies are unknown"},
		{"evidence", "build.log", "comparison.log", []string{"b.go", "a.go"}, true,
			"does not build without a.go, b.go"},
		{"no evidence", "build.log", "", []string{"a.go"}, false, ""},
		{"unsafe path", "build.log", "comparison.log", []string{"../a.go"}, false, ""},
		{"no log", "", "comparison.log", []string{"a.go"}, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := ExplainBuildFailure(tc.log, tc.evidence, tc.missing)
			if (err == nil) != tc.ok || (tc.ok &&
				(result.Status != "incomplete" || result.Message != tc.message)) {
				t.Fatalf("result=%+v err=%v", result, err)
			}
		})
	}
}

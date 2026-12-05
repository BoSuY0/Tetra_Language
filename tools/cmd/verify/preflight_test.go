package main

import (
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
	"tetra_language/tools/internal/verify/trust"
)

func TestNamedSlotManifestAddsGraphsOnlyForGraphJobs(t *testing.T) {
	graph := []string{".codegraph", ".codegraph-tool", "graphify-out/graph.json"}
	m := slot.Manifest{
		IgnoredInputs:     []string{"tetra", "t"},
		FullIgnoredInputs: append(slices.Clone(graph), "full-only"),
	}
	for _, tc := range []struct {
		name, pkg string
		explicit  bool
		include   bool
	}{
		{"ordinary", "./compiler/internal/buildruntime/memrt", false, false},
		{"graph package", "./tools/knowledge_graph", false, true},
		{"requested", "./compiler/internal/buildruntime/memrt", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test := selector.Test{Package: tc.pkg, Name: "TestInputs"}
			got := namedSlotManifest(m, options{GraphInputs: tc.explicit}, []selector.Test{test})
			for _, path := range graph {
				if slices.Contains(got.IgnoredInputs, path) != tc.include ||
					slices.Contains(got.FullIgnoredInputs, path) == tc.include {
					t.Fatalf("unexpected graph input %s: %+v", path, got)
				}
			}
			if !slices.Contains(got.FullIgnoredInputs, "full-only") {
				t.Fatal("lost unrelated full input")
			}
		})
	}
}

func TestOnlyVerifiedStaleTrustIsEligibleForDerivation(t *testing.T) {
	const prefix = "RTM2008 trust inventory differs: "
	const suffix = "; regenerate the trust inventory under its shared lock"
	plan := trust.Plan{ChangedInputs: []string{
		"compiler/input.go", "scripts/tools/rtm_v1_projection_v3.py"}}
	for _, tc := range []struct {
		name, failure string
		warning       bool
	}{
		{"known input", prefix + "repo/compiler/input.go differs" + suffix, true},
		{"known helper", prefix + "projection helper differs" + suffix, true},
		{"unknown input", prefix + "repo/compiler/other.go differs" + suffix, false},
		{"missing input", prefix + "repo/compiler/input.go missing or unreadable" + suffix, false},
		{"malformed inventory", prefix + "invalid manifest schema" + suffix, false},
		{"other failure", "low disk space", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			remaining, warnings := classifyStaleTrust([]string{tc.failure}, plan)
			if tc.warning {
				if len(remaining) != 0 || len(warnings) != 1 ||
					!strings.Contains(warnings[0], "derived in the sealed slot") {
					t.Fatalf("remaining=%v warnings=%v", remaining, warnings)
				}
			} else if len(remaining) != 1 || remaining[0] != tc.failure || len(warnings) != 0 {
				t.Fatalf("remaining=%v warnings=%v", remaining, warnings)
			}
		})
	}
}

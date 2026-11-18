package main

import (
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/trust"
)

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

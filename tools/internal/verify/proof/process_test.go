package proof

import (
	"strings"
	"testing"
)

func TestProcessScanIsOnlyAPositiveClassification(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		wantError bool
		wantMatch bool
	}{
		{"listed", `{"schema":"tetra.test.process-behavior-scan.v1","entries":[` +
			`{"directory":"compiler/example","class":"process-behavior"}]}`, false, true},
		{"unlisted", `{"schema":"tetra.test.process-behavior-scan.v1","entries":[]}`, false, false},
		{"missing schema", `{"entries":[]}`, true, false},
		{"missing entries", `{"schema":"tetra.test.process-behavior-scan.v1"}`, true, false},
		{"missing class", `{"schema":"tetra.test.process-behavior-scan.v1",` +
			`"entries":[{"directory":"compiler/example"}]}`, true, false},
		{"escape", `{"schema":"tetra.test.process-behavior-scan.v1","entries":[` +
			`{"directory":"../compiler/example","class":"process-behavior"}]}`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scan, err := ReadProcessScan(strings.NewReader(tc.raw))
			if (err != nil) != tc.wantError || scan.matches(testID) != tc.wantMatch ||
				scan.FlagsProcessBehavior(testID) != tc.wantMatch {
				t.Fatalf("scan = %+v, error %v", scan, err)
			}
		})
	}
}

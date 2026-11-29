package maps

import (
	"strings"
	"testing"
)

func TestJSONIngressScriptManifest(t *testing.T) {
	// This is the current scripts/ci/test-exec-inputs.json shape.
	good := `{"schema":"tetra.verify.script-inputs.v1","tests":{}}`
	for _, tc := range []struct {
		name, raw string
		wantError bool
	}{
		{"inventory", good, false},
		{"unknown field", strings.Replace(good, `"tests":`, `"extra":1,"tests":`, 1), true},
		{"torn", good[:len(good)-1], true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReadScriptManifest(strings.NewReader(tc.raw))
			if (err != nil) != tc.wantError {
				t.Fatalf("read error = %v, want error %t", err, tc.wantError)
			}
		})
	}
}

func TestJSONIngressSnapshot(t *testing.T) {
	for _, tc := range []struct{ name, raw, want string }{
		{"future field", `{"lookup":"value","extra":1}`, "value"},
		{"malformed preserves legacy value", `{"lookup":`, `{"lookup":`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := snapshotValue(tc.raw, "lookup"); got != tc.want {
				t.Fatalf("snapshot = %q, want %q", got, tc.want)
			}
		})
	}
}

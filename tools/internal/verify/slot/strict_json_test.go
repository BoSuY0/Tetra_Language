package slot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestManifestJSONAllowsExtensionsAndRejectsMalformedInput(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		valid      bool
	}{
		{"unknown field", `{"schema":"tetra.verify.slot-manifest.v1","future":true}`, true},
		{"malformed", `{"schema":`, false},
		{"unsafe full input", `{"schema":"tetra.verify.slot-manifest.v1",` +
			`"full_ignored_inputs":["../outside"]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, manifestPath)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := ReadManifest(root)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
}

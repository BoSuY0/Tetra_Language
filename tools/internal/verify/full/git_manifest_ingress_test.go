package full

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTreeManifestAcceptsExtensionsAndRejectsMalformedJSON(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		bad        bool
	}{
		{"extension", `{"schema":"tetra.verify.git-tree-manifest.v1",` +
			`"format":"sha1","entries":[],"extra":true}`, false},
		{"malformed", `{"schema":`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, treeManifestName)
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := ReadTreeManifest(dir, "4b825dc642cb6eb9a060e54bf8d69288fbee4904")
			if (err != nil) != tc.bad {
				t.Fatalf("manifest: %v", err)
			}
		})
	}
}

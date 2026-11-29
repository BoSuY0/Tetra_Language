//go:build linux

package filehash

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileHashReaderAcceptsExtensionsAndRejectsMalformedJSON(t *testing.T) {
	key, value := strings.Repeat("a", 64), strings.Repeat("b", 64)
	entries := map[string]string{key: value}
	encoded, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"schema": "tetra.verify.file-hashes.v1",
		"entries": entries, "checksum": digest(encoded), "future": true})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		raw  []byte
		want int
	}{
		{"extension", data, 1},
		{"malformed", []byte(`{"schema":`), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "hashes.json")
			if err := os.WriteFile(path, tc.raw, 0o600); err != nil {
				t.Fatal(err)
			}
			if got := read(path); len(got) != tc.want {
				t.Fatalf("entries=%v want=%d", got, tc.want)
			}
		})
	}
}

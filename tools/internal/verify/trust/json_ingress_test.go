//go:build linux

package trust

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONIngressInventory(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		wantError bool
	}{
		{"future fields", `{"schema":"inventory","inputs":[{"path":"x","future":1}],` +
			`"future":true}`, false},
		{"torn", `{"schema":"inventory","inputs":[`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "inventory.json")
			if err := os.WriteFile(path, []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := readInventory(root, "inventory.json", "inventory")
			if (err != nil) != tc.wantError {
				t.Fatalf("read error = %v, want error %t", err, tc.wantError)
			}
		})
	}
}

func TestJSONIngressRepositoryInventories(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, schema string }{
		{v1Inventory, "tetra.runtime-object-trust-manifest.inventory.v1"},
		{v2Inventory, "tetra.runtime-object-trust-manifest.standalone-static.v2"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			got, err := readInventory(root, tc.path, tc.schema)
			if err != nil || len(got.Inputs) == 0 {
				t.Fatalf("inventory inputs = %d, error = %v", len(got.Inputs), err)
			}
		})
	}
}

func TestJSONIngressTrustCache(t *testing.T) {
	for _, tc := range []struct {
		name      string
		change    func(string) string
		wantError bool
	}{
		{"future field", func(s string) string {
			return strings.Replace(s, "{", `{"future":1,`, 1)
		}, false},
		{"torn", func(s string) string {
			s = strings.TrimSpace(s)
			return s[:len(s)-1]
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			key := strings.Repeat("a", 64)
			values := make([][]byte, len(outputs))
			for i := range values {
				values[i] = []byte("cached output")
			}
			if err := writeCache(root, key, values); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, key, "entry.json")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.change(string(raw))), 0o600); err != nil {
				t.Fatal(err)
			}
			_, hit, err := readCache(root, key)
			if (err != nil) != tc.wantError || hit == tc.wantError {
				t.Fatalf("cache hit = %t, error = %v", hit, err)
			}
		})
	}
}

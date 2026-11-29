package goshard

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAuditEnvironmentChanged(t *testing.T) {
	root := t.TempDir()
	config := `{"schema":"tetra.test.go-shard.config.v1","packages":{` +
		`"tetra_language/a":{"env":{"WAYLAND_DISPLAY":""}},` +
		`"tetra_language/b":{"memory_soaks":true},` +
		`"tetra_language/c":{"shards":2}}}`
	if err := os.WriteFile(filepath.Join(root, "shards.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, file, pkg string
		want, bad       bool
	}{
		{"plain", "shards.json", "tetra_language/c", false, false},
		{"explicit environment", "shards.json", "tetra_language/a", true, false},
		{"soak environment", "shards.json", "tetra_language/b", true, false},
		{"memory package", "", "tetra_language/compiler/tests/memory", true, false},
		{"no config", "", "tetra_language/c", false, false},
		{"escape", "../shards.json", "tetra_language/c", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := AuditEnvironmentChanged(root, tc.file, tc.pkg)
			if (err != nil) != tc.bad || got != tc.want {
				t.Fatalf("changed=%t err=%v", got, err)
			}
		})
	}
}

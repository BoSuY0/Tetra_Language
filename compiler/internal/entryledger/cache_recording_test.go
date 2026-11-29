package entryledger

import (
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildapi"
)

func TestLedgerNamesCompilerCacheReuse(t *testing.T) {
	for _, test := range []struct {
		name string
		hits []string
		want bool
	}{
		{"miss", nil, false},
		{"hit", []string{"app.main"}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ledger := filepath.Join(t.TempDir(), "ledger")
			t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
			build := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
			build.Finish(&buildapi.BuildStats{CacheHits: test.hits}, nil)
			entry := readEntries(t, ledger)[0]
			if got := strings.Contains(entry.Reason, "build reused the compiler cache"); got != test.want {
				t.Fatalf("cache reuse reason = %q", entry.Reason)
			}
			if entry.OutputDigests["build_stats"] == "" {
				t.Fatal("stats digest missing")
			}
		})
	}
}

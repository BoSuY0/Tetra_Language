package entryledger

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildapi"
)

func TestBuildEndDetectsEnvironmentChange(t *testing.T) {
	mode := os.Getenv("TETRA_ORACLE_ENV_CONTROL")
	if strings.HasPrefix(mode, "end-") {
		build := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
		var err error
		switch mode {
		case "end-allowed":
			err = os.Setenv("TETRA_MEMORY_SOAK_TIER", "light")
		case "end-unset":
			err = os.Unsetenv("PATH")
		case "end-outside":
			err = os.Setenv("OUTSIDE_TOKEN", "secret")
		case "end-control":
			err = os.Setenv("TETRA_TEST_ENTRY_TEST", "changed")
		case "end-ledger":
			err = os.Unsetenv("TETRA_TEST_ENTRY_LEDGER")
		}
		if err != nil {
			t.Fatal(err)
		}
		build.Finish(nil, nil)
		return
	}
	for _, test := range []struct {
		name   string
		reason string
	}{
		{"unchanged", ""},
		{"allowed", "test changed the environment"},
		{"unset", "test changed the environment"},
		{"outside", "test changed the environment"},
		{"control", "test changed the environment"},
		{"ledger", "test changed the environment"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ledger := filepath.Join(t.TempDir(), "ledger")
			cmd := exec.Command(os.Args[0], "-test.run=^TestBuildEndDetectsEnvironmentChange$")
			cmd.Env = []string{"PATH=/usr/bin", "TETRA_ORACLE_ENV_CONTROL=end-" + test.name,
				"TETRA_TEST_ENTRY_LEDGER=" + ledger, "TETRA_TEST_ENTRY_TEST=./pkg/TestEnvironment"}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("child: %v: %s", err, out)
			}
			entry := readEntries(t, ledger)[0]
			if test.reason == "" {
				if entry.Reason != ShadowReason {
					t.Fatalf("unchanged environment: %s", entry.Reason)
				}
			} else if !entry.Unrecordable || !strings.Contains(entry.Reason, test.reason) {
				t.Fatalf("changed environment: %s", entry.Reason)
			}
		})
	}
}

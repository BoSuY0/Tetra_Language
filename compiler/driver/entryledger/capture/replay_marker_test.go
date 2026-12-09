package capture

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplayMarkerLeavesOrdinaryEnvironmentUnchanged(t *testing.T) {
	if os.Getenv("TETRA_CAPTURE_MARKER_CHILD") == "1" {
		if os.Getenv("TETRA_TEST_REPLAY_WORKER") != "1" {
			t.Fatal("ordinary environment variable was removed")
		}
		return
	}
	for _, test := range []struct {
		name   string
		ledger bool
	}{
		{"recorder disabled", false},
		{"unrelated descriptor", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "not-worker-control")
			if err := os.WriteFile(path, []byte("ordinary file"), 0o600); err != nil {
				t.Fatal(err)
			}
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			cmd := exec.Command(os.Args[0], "-test.run=^TestReplayMarkerLeavesOrdinaryEnvironmentUnchanged$")
			for _, item := range os.Environ() {
				name, _, _ := strings.Cut(item, "=")
				if name != "TETRA_CAPTURE_MARKER_CHILD" && name != "TETRA_TEST_REPLAY_WORKER" &&
					name != "TETRA_TEST_ENTRY_LEDGER" {
					cmd.Env = append(cmd.Env, item)
				}
			}
			cmd.Env = append(cmd.Env, "TETRA_CAPTURE_MARKER_CHILD=1", "TETRA_TEST_REPLAY_WORKER=1")
			if test.ledger {
				cmd.Env = append(cmd.Env, "TETRA_TEST_ENTRY_LEDGER="+filepath.Join(t.TempDir(), "ledger"))
			}
			cmd.ExtraFiles = []*os.File{file}
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(fmt.Errorf("child environment: %w: %s", err, output))
			}
		})
	}
}

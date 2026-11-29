//go:build linux && amd64 && tetra_compiler_gate && tetra_compiler_gate_control

package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/entryledger"
	"tetra_language/internal/compilergate"
)

func TestCompilerGateReplayRefusesUnenrolledWorker(t *testing.T) {
	const control = "TETRA_GATE_REPLAY_CONTROL_CHILD"
	if os.Getenv(control) != "1" {
		cmd := exec.CommandContext(t.Context(), os.Args[0],
			"-test.run=^TestCompilerGateReplayRefusesUnenrolledWorker$")
		cmd.Env = []string{control + "=1"}
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("scrubbed self-exec control: %v: %s", err, raw)
		}
		return
	}
	entry := entryledger.Entry{
		Entry: "BuildFileWithStatsOpt",
		Build: &entryledger.BuildInput{ImageRoot: t.TempDir()},
	}
	if _, err := replayIsolated(replayPaths{}, entry); !errors.Is(err, errIsolatedAdmission) {
		t.Fatalf("isolated launch did not refuse before resolving a worker: %v", err)
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err := runWorkerInput(append([]byte(workerControlHeader), raw...)); !errors.Is(
		err, compilergate.ErrAdmission,
	) {
		t.Fatalf("worker dispatch swallowed gate refusal: %v", err)
	}
}

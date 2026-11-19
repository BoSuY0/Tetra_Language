package full

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/goshard"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestShardedLightMemoryLinksTheRetainedAttempt(t *testing.T) {
	root := t.TempDir()
	image, runPath := filepath.Join(root, "image"), filepath.Join(root, "attempt")
	dir := filepath.Join(image, "compiler/tests/memory")
	for _, path := range []string{dir, runPath, filepath.Join(image, "scripts/ci")} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	const config, durations = "scripts/ci/test-shards.json", "scripts/ci/test-durations.json"
	const testSource = "compiler/tests/memory/memory_test.go"
	for name, raw := range map[string]string{
		config:     `{"schema":"tetra.test.go-shard.config.v1","packages":{}}`,
		durations:  `{"schema":"tetra.test.durations.v1","packages":{}}`,
		testSource: "package memory\nfunc TestMemory() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(image, name), []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const pkg = "tetra_language/compiler/tests/memory"
	const required = "./compiler/tests/memory/TestMemory/leaf"
	capture := &goshard.MemoryCapture{
		Directory: filepath.Join(runPath, "memory-evidence"),
		Binding: goshard.MemoryBinding{
			Run: "attempt", ImagePath: image, Image: "sealed", Tree: "git-tree",
			InventorySHA256: "raw-tier", BaseEnvironmentDigest: "base-env",
			ModuleCacheDigest: "modules", ToolchainDigest: "toolchain",
		},
		Required: []string{required},
	}
	now := time.Unix(90, 0)
	executor := auditExecutor(func(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
		switch {
		case job.Name == "go list":
			return verifyexec.Outcome{}, json.NewEncoder(job.Stdout).Encode(map[string]any{
				"Dir": dir, "ImportPath": pkg, "TestGoFiles": []string{"memory_test.go"},
			})
		case job.Name == "build "+pkg:
			path := job.Argv[slices.Index(job.Argv, "-o")+1]
			return verifyexec.Outcome{}, os.WriteFile(path, []byte("fixture test binary"), 0o700)
		case job.Name == "list "+pkg:
			_, err := io.WriteString(job.Stdout, "TestMemory\n")
			return verifyexec.Outcome{}, err
		case strings.HasPrefix(job.Name, "shard "+pkg+":"):
			for _, name := range []string{"TestMemory/leaf", "TestMemory"} {
				for _, data := range []struct{ action, output string }{
					{"run", ""}, {"output", "--- FAIL: " + name + " (0.00s)\n"}, {"fail", ""},
				} {
					event := map[string]string{"Package": pkg, "Action": data.action,
						"Test": name, "Output": data.output}
					if err := json.NewEncoder(job.Stdout).Encode(event); err != nil {
						return verifyexec.Outcome{}, err
					}
				}
			}
			return verifyexec.Outcome{StartedAt: now, EndedAt: now.Add(time.Second), ExitCode: 1}, nil
		case job.Name == "vet "+pkg:
			return verifyexec.Outcome{}, nil
		default:
			return verifyexec.Outcome{}, fmt.Errorf("unexpected fixture call: %s", job.Name)
		}
	})
	scratch := filepath.Join(image, ".cache")
	result, _, err := runSharded(t.Context(), executor, "attempt", image, scratch, runPath,
		[]string{"TETRA_MEMORY_SOAK_TIER=light"}, inventoryLeg{
			ID: "cold.sharded-historical-soaks", Kind: "sharded", CPUSeconds: 10,
			Patterns: []string{"./compiler/tests/memory"}, Cases: []string{required},
			ShardConfig: config, Durations: durations, memoryEvidence: capture,
			ShardLimits: &shardLimits{WallSeconds: 10, DefaultCPUSeconds: 10, MaxJobs: 1},
		}, legProofs{})
	if err != nil || result.Status != "failed" || result.MemoryEvidence == nil {
		t.Fatalf("shard result = %+v, error = %v", result, err)
	}
	raw, err := os.ReadFile(filepath.Join(runPath, result.MemoryEvidence.Path))
	if err != nil || !strings.Contains(string(raw), `"local_status": "failed"`) ||
		!strings.Contains(string(raw), `"run": "attempt"`) ||
		!strings.Contains(string(raw), required) {
		t.Fatalf("wrong retained attempt: %s, error = %v", raw, err)
	}
	out := filepath.Join(scratch, "shards-cold.sharded-historical-soaks", ".binaries-*")
	if paths, err := filepath.Glob(out); err != nil || len(paths) != 0 {
		t.Fatalf("private binary scratch was retained: %v, %v", paths, err)
	}
}

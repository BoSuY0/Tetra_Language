package goshard

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

type memoryCaptureExecutor func(verifyexec.Job) (verifyexec.Outcome, error)

func (f memoryCaptureExecutor) Run(
	_ context.Context, j verifyexec.Job,
) (verifyexec.Outcome, error) {
	return f(j)
}

func TestLightMemoryCaptureUsesOriginalStreams(t *testing.T) {
	const leaf = "TestMemory/leaf"
	events := func(status string, explicit bool) string {
		var out strings.Builder
		line := func(action, test, output string) {
			row := map[string]string{"Action": action, "Package": tetraMemoryPackage}
			if test != "" {
				row["Test"] = test
			}
			if output != "" {
				row["Output"] = output
			}
			if err := json.NewEncoder(&out).Encode(row); err != nil {
				t.Fatal(err)
			}
		}
		line("run", "TestMemory", "")
		line("run", leaf, "")
		line("output", leaf, "    soak.go:12: soak tier=light rounds=200000 observer=live_count+VmHWM\n")
		line("output", leaf, "    light.go:9: light soak "+
			"live_count=0 live_bytes=0 VmHWM=361 KiB exit=0\n")
		if explicit {
			line("output", leaf, "--- "+strings.ToUpper(status)+": "+leaf+" (0.01s)\n")
		}
		line(status, leaf, "")
		line("output", "TestMemory", "--- "+strings.ToUpper(status)+": TestMemory (0.01s)\n")
		line(status, "TestMemory", "")
		line(status, "", "")
		return out.String()
	}
	for _, tc := range []struct {
		name, action                               string
		explicit                                   bool
		lost, changedBinary, duplicate, unmeasured bool
		wantFailure                                bool
	}{
		{name: "local_pass_is_not_authority", action: "pass", explicit: true},
		{name: "failure_after_unrelated_stream_loss", action: "fail", explicit: true,
			lost: true, wantFailure: true},
		{name: "aggregate_or_synthetic_failure_is_not_bound", action: "fail"},
		{name: "changed_binary_invalidates_attribution", action: "fail", explicit: true,
			changedBinary: true},
		{name: "duplicate_named_stream_is_ambiguous", action: "fail", explicit: true, duplicate: true},
		{name: "swap_not_measured", action: "pass", explicit: true, unmeasured: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			runPath := filepath.Join(root, "run-123")
			if err := os.Mkdir(runPath, 0o700); err != nil {
				t.Fatal(err)
			}
			capture := &MemoryCapture{
				Directory: filepath.Join(runPath, "memory-evidence"),
				Required:  []string{memoryCasePrefix + leaf, memoryCasePrefix + "TestLost"},
				Binding: MemoryBinding{
					Run: "run-123", ImagePath: root, Image: "sealed-image", Tree: "selected-tree",
					InventorySHA256: "tier-digest", BaseEnvironmentDigest: "base-env",
					ModuleCacheDigest: "module-cache", ToolchainDigest: "toolchain",
				},
			}
			binary := filepath.Join(root, "memory.test")
			if err := os.WriteFile(binary, []byte("fixture test binary"), 0o700); err != nil {
				t.Fatal(err)
			}
			raw := events(tc.action, tc.explicit)
			started := time.Unix(15, 0)
			var launch verifyexec.Job
			opts := Options{
				Class: "cold", RunKey: "run-123", Timeout: time.Minute,
				Config: "scripts/ci/test-shards.json", Durations: "scripts/ci/test-durations.json",
				Env:    []string{"TETRA_MEMORY_SOAK_TIER=light", "PRIVATE_FIXTURE=test-only-value"},
				Stream: io.Discard, MemoryEvidence: capture,
				Executor: memoryCaptureExecutor(func(job verifyexec.Job) (verifyexec.Outcome, error) {
					launch = job
					if _, err := io.WriteString(job.Stdout, raw); err != nil {
						return verifyexec.Outcome{}, err
					}
					out := verifyexec.Outcome{
						StartedAt: started, EndedAt: started.Add(time.Second),
						SwapAccounted: !tc.unmeasured,
					}
					if tc.action == "fail" {
						out.ExitCode = 1
					}
					return out, nil
				}),
			}
			if err := capture.begin(root, opts); err != nil {
				t.Fatal(err)
			}
			capture.bindBinary(binary)
			job := shard{
				Package: goPackage{ImportPath: tetraMemoryPackage,
					Dir: filepath.Join(root, "compiler/tests/memory")},
				Index: 1, Binary: binary, Names: []string{"TestMemory"}, Soak: true,
				Env: map[string]string{"TETRA_MEMORY_SOAK_PIN": "1"},
			}
			completed := []jobResult{runShard(t.Context(), root, opts, job)}
			if tc.lost || tc.duplicate {
				job.Index = 2
				if tc.lost {
					job.Names = []string{"TestLost"}
				}
				completed = append(completed, runShard(t.Context(), root, opts, job))
				if tc.lost {
					if err := os.Remove(filepath.Join(capture.Directory, "shard-2.jsonl")); err != nil {
						t.Fatal(err)
					}
				}
			}
			if tc.changedBinary {
				if err := os.WriteFile(binary, []byte("another binary"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := capture.save(completed); err != nil {
				t.Fatal(err)
			}
			var manifest memoryManifest
			read := func(path string) []byte {
				t.Helper()
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return raw
			}
			meta := read(filepath.Join(runPath, capture.Receipt.Path))
			if err := json.Unmarshal(meta, &manifest); err != nil {
				t.Fatal(err)
			}
			want := "incomplete"
			if tc.wantFailure {
				want = "failed"
			}
			if body, ok := manifest.Binding, manifest.Status == want; body != capture.Binding || !ok {
				t.Fatalf("wrong binding/status: %+v", manifest)
			}
			if tc.wantFailure != slices.Equal(manifest.Failures, []string{memoryCasePrefix + leaf}) {
				t.Fatalf("bound failures = %v", manifest.Failures)
			}
			if (manifest.Binary == nil) != tc.changedBinary {
				t.Fatalf("binary evidence = %+v", manifest.Binary)
			}
			shard := manifest.Shards[0]
			retained := read(filepath.Join(capture.Directory, shard.Raw.Path))
			if string(retained) != raw || shard.Raw.Bytes != int64(len(retained)) ||
				shard.Raw.SHA256 != fmt.Sprintf("%x", sha256.Sum256(retained)) ||
				capture.Receipt.SHA256 != fmt.Sprintf("%x", sha256.Sum256(meta)) {
				t.Fatal("retained evidence differs from original bytes")
			}
			if !strings.Contains(strings.Join(shard.Argv, " "), "-test.run=^(TestMemory)$") ||
				shard.Tier != "light" || shard.Pin == nil || *shard.Pin != "1" ||
				!shard.Started.Equal(started) || (shard.Swap == nil) != tc.unmeasured ||
				!launch.NoSwap || strings.Contains(string(meta), "test-only-value") {
				t.Fatalf("wrong launch or scope facts: %+v", shard)
			}
			if tc.lost && (len(manifest.Shards) != 2 || manifest.Shards[1].Raw != nil) {
				t.Fatal("credited an unrelated lost stream")
			}
		})
	}
}

func TestLightMemoryCaptureRefusesUnsupportedBindings(t *testing.T) {
	root := t.TempDir()
	capture := MemoryCapture{
		Directory: filepath.Join(root, "run-123", "memory-evidence"),
		Required:  []string{memoryCasePrefix + "TestMemory"},
		Binding: MemoryBinding{
			Run: "run-123", ImagePath: root, Image: "sealed-image", Tree: "selected-tree",
			InventorySHA256: "tier-digest", BaseEnvironmentDigest: "base-env",
			ModuleCacheDigest: "module-cache", ToolchainDigest: "toolchain",
		},
	}
	for _, tc := range []struct {
		name string
		edit func(*Options)
	}{
		{"historical", func(o *Options) { o.Env = []string{"TETRA_MEMORY_SOAK_TIER="} }},
		{"short", func(o *Options) { o.Env = []string{"TETRA_MEMORY_SOAK_TIER=short"} }},
		{"exact slots", func(o *Options) { o.ExactMemorySlots = 2 }},
		{"different attempt", func(o *Options) { o.RunKey = "different" }},
		{"mutable config", func(o *Options) { o.Config = "/unbound/config.json" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := Options{
				Class: "cold", RunKey: "run-123", Executor: verifyexec.Direct{},
				Env:    []string{"TETRA_MEMORY_SOAK_TIER=light"},
				Config: "scripts/ci/test-shards.json", Durations: "scripts/ci/test-durations.json",
			}
			tc.edit(&opts)
			if err := capture.begin(root, opts); err == nil || os.IsNotExist(err) {
				t.Fatalf("evidence binding was not rejected: %v", err)
			}
		})
	}
}

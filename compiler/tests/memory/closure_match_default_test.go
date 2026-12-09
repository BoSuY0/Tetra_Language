package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
)

func TestClosureMatchDefaultV12KeepsExistingExamplesOnV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller did not resolve the test path")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	for _, example := range []struct{ project, entry string }{
		{"", "examples/actors/system_messages/system_exit_trap.tetra"},
		{"", "examples/actors/system_messages/system_monitor_down.tetra"},
		{"examples/services/microservices/compiler_callable_pack", "app/main.tetra"},
		{"examples/services/microservices/compiler_typed_actor_enum_payload_memory_pack", "app/main.tetra"},
	} {
		name := filepath.Base(filepath.Dir(example.entry)) + "-" + filepath.Base(example.entry)
		t.Run(name, func(t *testing.T) {
			project := filepath.Join(root, filepath.FromSlash(example.project))
			temp := t.TempDir()
			input := filepath.Join(temp, filepath.FromSlash(example.entry))
			original := filepath.Join(project, filepath.FromSlash(example.entry))
			source, err := os.ReadFile(original)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(input), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(input, source, 0o644); err != nil {
				t.Fatal(err)
			}
			originalParts := original[:len(original)-len(filepath.Ext(original))] + ".parts"
			inputParts := input[:len(input)-len(filepath.Ext(input))] + ".parts"
			if _, err := os.Stat(originalParts); err == nil {
				if err := os.Symlink(originalParts, inputParts); err != nil {
					t.Fatal(err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(project, "lib"), filepath.Join(temp, "lib")); err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(temp, "program")
			stats, err := compiler.BuildFileWithStatsOpt(
				input, output, "linux-x64",
				compiler.BuildOptions{Jobs: 1},
			)
			if err != nil {
				t.Fatalf("default build %s: %v", example.entry, err)
			}
			if stats.MemoryRuntimeSelection == nil ||
				stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("default selection for %s = %+v, want v2",
					example.entry, stats.MemoryRuntimeSelection)
			}
		})
	}
}

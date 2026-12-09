package memory_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	compiler "tetra_language/compiler"

	"tetra_language/compiler/tests/testkit"
)

func TestIslandOverflowExampleV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, debug := range []bool{false, true} {
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("debug-%t-opt-%t", debug, optimized), func(t *testing.T) {
				output := filepath.Join(t.TempDir(), "app")
				options := compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true,
					IslandsDebug: debug, ReleaseOptimize: optimized}
				if _, err := compiler.BuildFileWithStatsOpt(
					"../../../examples/cli/memory/islands/islands_overflow.tetra",
					output, "linux-x64", options,
				); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				result, err := testkit.NativeCombinedOutputContext(ctx, output)
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 70 ||
					string(result) != "island_resource_exhausted\n" {
					t.Fatalf("Island overflow: %v, output=%q", err, result)
				}
			})
		}
	}
}

func TestIslandDocumentationExamplesV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	document, err := os.ReadFile("../../../docs/spec/memory/islands.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split(string(document), "```tetra\n")[1:]
	if len(blocks) != 3 {
		t.Fatalf("Island source example count = %d, want 3", len(blocks))
	}
	for index, block := range blocks {
		source, _, closed := strings.Cut(block, "```")
		words := strings.Fields(source)
		if !closed || len(words) < 2 || words[0] != "func" {
			t.Fatal("invalid Island documentation example")
		}
		name, _, found := strings.Cut(words[1], "(")
		if !found {
			t.Fatal("missing example entry name")
		}
		if name != "main" {
			source += "\nfunc main() -> Int\nuses alloc, islands, mem:\n    return " + name + "()\n"
		}
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("example-%d-opt-%t", index, optimized), func(t *testing.T) {
				dir := t.TempDir()
				input, output := filepath.Join(dir, "example.tetra"), filepath.Join(dir, "app")
				if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
				options := compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true,
					ReleaseOptimize: optimized}
				if _, err := compiler.BuildFileWithStatsOpt(
					input, output, "linux-x64", options,
				); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				result, err := testkit.NativeCombinedOutputContext(ctx, output)
				if err != nil || len(result) != 0 {
					t.Fatalf("documented Island example: %v, output=%q", err, result)
				}
			})
		}
	}
}

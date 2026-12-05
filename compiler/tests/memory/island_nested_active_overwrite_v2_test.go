package memory_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestIslandNestedActiveOverwriteV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `enum Inner:
    case empty
    case held(island)
func step() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(__OLD__))
        value = Inner.held(core.island_new(__NEW__))
        if let inner = value:
            match inner:
            case Inner.held(owner):
                let bytes: []u8 = core.island_make_u8(owner, __READ__)
                return bytes.len - __READ__
            case Inner.empty:
                return 1
        return 2
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < __ITERATIONS__:
        if step() != 0:
            return 3
        index = index + 1
    return 0
`
	for _, test := range []struct {
		name                        string
		old, next, read, iterations string
		debug                       bool
	}{
		{"small-normal", "64", "128", "80", "512", false},
		{"small-debug", "64", "128", "80", "1025", true},
		// Memory's live logical-byte ceiling is 4 GiB. Two staged
		// capabilities are below it; one leaked 1.5 GB capability makes
		// the next step exceed it. This checks actual debit, not only exit.
		{"live-budget", "1500000000", "1500000001", "80", "6", false},
	} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimize_%t", test.name, optimize), func(t *testing.T) {
				if testing.Short() && (test.debug || optimize || test.name == "live-budget") {
					t.Skip("one small native mode in short tests")
				}
				program := strings.NewReplacer(
					"__OLD__", test.old, "__NEW__", test.next,
					"__READ__", test.read, "__ITERATIONS__", test.iterations,
				).Replace(source)
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				output := filepath.Join(dir, "main")
				if err := os.WriteFile(input, []byte(program), 0o600); err != nil {
					t.Fatal(err)
				}
				_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
					Jobs: 1, MemoryRuntimeV2: true,
					IslandsDebug: test.debug, ReleaseOptimize: optimize,
				})
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				got, err := testkit.NativeCombinedOutputContext(ctx, output)
				cancel()
				if err != nil || len(got) != 0 {
					t.Fatalf("native active overwrite: %v\n%s", err, got)
				}
			})
		}
	}
}

func TestIslandNestedActiveOverwriteEarlyExitV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `enum Inner:
    case empty
    case held(island)
func step(early: bool) -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(__OLD__))
        if early:
            return 7
        value = Inner.held(core.island_new(__NEW__))
        if let inner = value:
            match inner:
            case Inner.held(owner):
                let bytes: []u8 = core.island_make_u8(owner, __READ__)
                return bytes.len - __READ__
            case Inner.empty:
                return 1
        return 2
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < __ITERATIONS__:
        if step(true) != 7:
            return 3
        if step(false) != 0:
            return 4
        index = index + 1
    return 0
`
	for _, test := range []struct {
		name                        string
		old, next, read, iterations string
	}{
		{"small", "64", "128", "80", "64"},
		{"live-budget", "1500000000", "1500000001", "80", "6"},
	} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimize_%t", test.name, optimize), func(t *testing.T) {
				if testing.Short() && (optimize || test.name == "live-budget") {
					t.Skip("one small native mode in short tests")
				}
				program := strings.NewReplacer(
					"__OLD__", test.old, "__NEW__", test.next,
					"__READ__", test.read, "__ITERATIONS__", test.iterations,
				).Replace(source)
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				output := filepath.Join(dir, "main")
				if err := os.WriteFile(input, []byte(program), 0o600); err != nil {
					t.Fatal(err)
				}
				_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
					Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: optimize,
				})
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				got, err := testkit.NativeCombinedOutputContext(ctx, output)
				cancel()
				if err != nil || len(got) != 0 {
					t.Fatalf("native early/late active overwrite: %v\n%s", err, got)
				}
			})
		}
	}
}

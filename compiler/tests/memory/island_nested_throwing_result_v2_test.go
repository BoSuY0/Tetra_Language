package memory_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const nestedThrowingNativeSourceV2 = `enum Inner:
    case empty
    case held(island, []u8)
    case bytes([]u8)
enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(65536)
    var offset: Int = 0
    while offset < bytes.len:
        bytes[offset] = 17
        offset = offset + 4096
    return bytes
func make(which: Int, fail: Bool) -> Inner? throws Failure
uses alloc, islands, mem:
    unsafe:
        if fail && which == 0:
            throw Failure.failed
        if fail:
            let owner: island = core.island_new(64)
            let bytes: []u8 = fill()
            throw Failure.failed
        if which == 0:
            return none
        if which == 1:
            return Inner.empty
        if which == 2:
            return Inner.held(core.island_new(64), fill())
        return Inner.bytes(fill())
func inspect(which: Int, fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let prior: island = core.island_new(32)
        let value: Inner? = try make(which, fail)
        let alias: Inner? = value
        drop(alias)
        drop(prior)
        return 0
func main() -> Int uses alloc, islands, mem:
    var index: Int = 0
    var bad: Int = 0
    while index < 3072:
        let success: Int = catch inspect(index % 4, false):
        case Failure.failed:
            99
        let failure: Int = catch inspect(index % 4, true):
        case Failure.failed:
            7
        bad = bad + success + failure - 7
        index = index + 1
    return bad
`

// The caller acquires a nested result only on success. On failure, its prior
// Island and any owner created inside the callee must still be released.
func TestIslandNestedThrowingResultProductionV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, debug := range []bool{false, true} {
		for _, optimize := range []bool{false, true} {
			name := fmt.Sprintf("debug_%t/optimize_%t", debug, optimize)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				source := nestedThrowingNativeSourceV2
				shards := 1
				if debug {
					// Four arms create 12 Islands per cycle. One 1,024-iteration
					// process creates 3,072 retained debug mappings, below the
					// fixed 4,096 cap. Three fresh processes still run all 3,072
					// iterations and retain every success/error route.
					source = strings.Replace(source, "while index < 3072:", "while index < 1024:", 1)
					if source == nestedThrowingNativeSourceV2 {
						t.Fatal("debug shard source did not retain the iteration contract")
					}
					shards = 3
				}
				dir := t.TempDir()
				input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
				if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
				_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
					Jobs: 1, MemoryRuntimeV2: true, IslandsDebug: debug, ReleaseOptimize: optimize,
				})
				if err != nil {
					t.Fatal(err)
				}
				for shard := 0; shard < shards; shard++ {
					runIsolatedNativeRSSV1(t, fmt.Sprintf("%s/shard_%d", name, shard),
						output, 1600000, 72*1024)
				}
			})
		}
	}
}

// Arm 0 creates two prior Islands per iteration. Debug mode retains dropped
// mappings, so 2,048 iterations fill its 4,096-map cap and 2,049 exceed it.
func TestIslandNestedThrowingDebugMappingCapV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, iterations := range []int{2048, 2049} {
		t.Run(strconv.Itoa(iterations), func(t *testing.T) {
			source := strings.ReplaceAll(nestedThrowingNativeSourceV2, "index % 4", "0")
			source = strings.Replace(source, "while index < 3072:",
				"while index < "+strconv.Itoa(iterations)+":", 1)
			if source == nestedThrowingNativeSourceV2 || strings.Contains(source, "while index < 3072:") {
				t.Fatal("debug cap source did not retain its exact iteration contract")
			}
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
			if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
				Jobs: 1, MemoryRuntimeV2: true, IslandsDebug: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if iterations == 2048 {
				runIsolatedNativeRSSV1(t, "debug-cap-last-admissible", output, 1600000, 72*1024)
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			got, err := testkit.NativeCombinedOutputContext(ctx, output)
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 70 ||
				string(got) != "island_resource_exhausted\n" {
				t.Fatalf("debug retained-mapping cap: %v\n%s", err, got)
			}
		})
	}
}

func TestIslandNestedThrowingSeparateLocalProductionV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := strings.Replace(
		nestedThrowingNativeSourceV2,
		"return Inner.held(core.island_new(64), fill())",
		"let activeOwner: island = core.island_new(64)\n            let activeBytes: []u8 = fill()\n   "+
			"         return Inner.held(activeOwner, activeBytes)",
		1,
	)
	if source == nestedThrowingNativeSourceV2 {
		t.Fatal("separate-local source did not replace the held arm")
	}
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
		Jobs: 1, MemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	runIsolatedNativeRSSV1(t, "separate-local", output, 1600000, 72*1024)
}

func TestIslandNestedThrowingDebugArmSoakV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for arm := 0; arm < 4; arm++ {
		t.Run(strconv.Itoa(arm), func(t *testing.T) {
			source := strings.ReplaceAll(nestedThrowingNativeSourceV2, "index % 4", strconv.Itoa(arm))
			source = strings.Replace(source, "while index < 3072:", "while index < 768:", 1)
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
			if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
				Jobs: 1, MemoryRuntimeV2: true, IslandsDebug: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			runIsolatedNativeRSSV1(t, "debug-arm-"+strconv.Itoa(arm), output, 1600000, 72*1024)
		})
	}
}

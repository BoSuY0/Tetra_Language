package memory_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

const deferredReleaseFillV1 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(65536)
    var offset: Int = 0
    while offset < bytes.len:
        bytes[offset] = 1
        offset = offset + 4096
    return bytes
`

func TestDeferredReleaseLifecycleV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	tests := []struct {
		name        string
		source      string
		wantV2      string
		wantDefault string
		runV2       bool
		runDefault  bool
	}{
		{
			name: "c01_throw_with_live_owner",
			source: `enum Err:
    case failed
` + deferredReleaseFillV1 + `
func work() -> Int throws Err uses alloc, mem:
    let bytes: []u8 = fill()
    throw Err.failed
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 4096:
        let status: Int = catch work():
        case Err.failed:
            0
        bad = bad + status
        i = i + 1
    return bad
`,
			runV2:      true,
			runDefault: true,
		},
		{
			name: "c02_drop_then_throw",
			source: `enum Err:
    case failed
` + deferredReleaseFillV1 + `
func work() -> Int throws Err uses alloc, mem:
    let bytes: []u8 = fill()
    drop(bytes)
    throw Err.failed
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 4096:
        let status: Int = catch work():
        case Err.failed:
            0
        bad = bad + status
        i = i + 1
    return bad
`,
			wantDefault: "drop of owned allocation 'bytes' requires canonical release lowering",
			runV2:       true,
		},
		{
			// The catch arm consumes bytes, so the success edge releases it.
			// Only an explicit --memory-runtime-v2 build places that release
			// (decision D-02a); the default lane keeps the refusal.
			name: "c03_catch_only_consume_releases_success_path",
			source: `enum Err:
    case failed
func fail() -> Int throws Err:
    throw Err.failed
func sink(bytes: consume []u8) -> Int uses alloc, mem:
    drop(bytes)
    return 0
func main() -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(2)
    return catch fail():
    case Err.failed:
        sink(bytes)
`,
			wantDefault: "owned allocation 'bytes' is not released on every path (main)",
			runV2:       true,
		},
		{
			// The pre-wave default compiler already runs these two drops
			// at return. Keep that admission and execute both lanes.
			name: "c04_deferred_drop_on_return_lifo",
			source: deferredReleaseFillV1 + `
func work() -> Int uses alloc, mem:
    let first: []u8 = fill()
    let second: []u8 = fill()
    defer:
        drop(first)
    defer:
        drop(second)
    return first[0] + second[0] - 2
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 4096:
        bad = bad + work()
        i = i + 1
    return bad
`,
			runV2:      true,
			runDefault: true,
		},
		{
			name: "c05_deferred_drop_on_throw",
			source: `enum Err:
    case failed
` + deferredReleaseFillV1 + `
func work() -> Int throws Err uses alloc, mem:
    let bytes: []u8 = fill()
    defer:
        drop(bytes)
    throw Err.failed
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 4096:
        let status: Int = catch work():
        case Err.failed:
            0
        bad = bad + status
        i = i + 1
    return bad
`,
			wantDefault: "owned allocation drop in defer requires cleanup-frame release lowering",
			runV2:       true,
		},
		{
			name: "c06_async_owned_result_adoption",
			source: `async func make_async() -> []u8 uses alloc, mem:
    return core.make_u8(2)
async func exercise() -> Int uses alloc, mem:
    let bytes: []u8 = await make_async()
    return bytes.len - 2
func main() -> Int uses alloc, mem:
    return 0
`,
			wantV2:      "ASYNCV1001",
			wantDefault: "ASYNCV1001",
		},
		{
			name: "c07_async_live_owner_capture",
			source: `async func step() -> Int:
    return 0
async func work() -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(2)
    let status: Int = await step()
    return bytes.len - 2 + status
async func exercise() -> Int uses alloc, mem:
    return await work()
func main() -> Int uses alloc, mem:
    return 0
`,
			wantV2:      "ASYNCV1001",
			wantDefault: "ASYNCV1001",
		},
		{
			name: "c08_async_consumed_parameter_transfer",
			source: `async func sink(bytes: consume []u8) -> Int uses alloc, mem:
    return bytes.len - 2
async func exercise() -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(2)
    return await sink(bytes)
func main() -> Int uses alloc, mem:
    return 0
`,
			wantV2:      "ASYNCV1001",
			wantDefault: "ASYNCV1001",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(sourcePath, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			v2Path := filepath.Join(dir, "v2")
			_, v2Err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				v2Path,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			checkDeferredReleaseBuildV1(t, "v2", v2Err, test.wantV2)
			defaultPath := filepath.Join(dir, "default")
			_, defaultErr := compiler.BuildFileWithStatsOpt(
				sourcePath,
				defaultPath,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1},
			)
			checkDeferredReleaseBuildV1(t, "default", defaultErr, test.wantDefault)
			if test.runV2 {
				runDeferredReleaseRSSV1(t, "v2", v2Path)
			}
			if test.runDefault {
				command := exec.Command("sh", "-c", "ulimit -v 1600000; exec \"$1\"",
					"deferred-release-v1", defaultPath)
				if output, err := command.CombinedOutput(); err != nil {
					t.Fatalf("default run: %v\n%s", err, output)
				}
			}
		})
	}
}

func checkDeferredReleaseBuildV1(t *testing.T, lane string, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatalf("%s build: %v", lane, err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("%s build error = %v, want %q", lane, err, want)
	}
}

func runDeferredReleaseRSSV1(t *testing.T, lane string, path string) {
	t.Helper()
	const maxResidentKB = 64 * 1024
	runIsolatedNativeRSSV1(t, lane, path, 1600000, maxResidentKB)
}

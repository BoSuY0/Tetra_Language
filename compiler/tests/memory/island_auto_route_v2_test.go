package memory_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const autoIslandClosedConditionalSourceV2 = `
enum Owner:
    case empty
    case held(island)
func create(flag: Bool) -> Owner
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Owner.held(core.island_new(64))
        return Owner.empty
func step(flag: Bool) -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = create(flag)
        match value:
        case Owner.held(owner):
            let bytes: []u8 = core.island_make_u8(owner, 1)
            return bytes[0]
        case Owner.empty:
            return 7
func main() -> Int
uses alloc, islands, mem:
    if step(true) != 0:
        return 11
    if step(false) != 7:
        return 12
    return 0
`

const autoIslandClosedThrowingSourceV2 = `
enum Inner:
    case empty
    case held(island, []u8)
enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func create(fail: Bool) -> Inner? throws Failure
uses alloc, islands, mem:
    unsafe:
        if fail:
            let prior: island = core.island_new(32)
            throw Failure.failed
        return Inner.held(core.island_new(64), fill())
func inspect(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let result: Inner? = try create(fail)
        drop(result)
        return 0
func main() -> Int
uses alloc, islands, mem:
    let result: Int = catch inspect(false):
        case Failure.failed:
            7
    return result
`

const autoIslandClosedOverwriteSourceV2 = `
enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = none
        drop(value)
        return 0
`

const autoIslandClosedLiteralSourceV2 = `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
    return 0
`

func TestAutoIslandClosedSourceRouteV2Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	cgoEnabled := closedIslandTestBinaryCGOEnabledV2(t)
	for _, test := range []struct {
		name   string
		files  map[string]string
		entry  string
		matrix bool
	}{
		{"literal", map[string]string{"main.tetra": autoIslandClosedLiteralSourceV2}, "main.tetra", true},
		{
			"conditional",
			map[string]string{"main.tetra": autoIslandClosedConditionalSourceV2},
			"main.tetra",
			true,
		},
		{
			"throwing",
			map[string]string{"main.tetra": autoIslandClosedThrowingSourceV2},
			"main.tetra",
			false,
		},
		{
			"overwrite",
			map[string]string{"main.tetra": autoIslandClosedOverwriteSourceV2},
			"main.tetra",
			false,
		},
		{"imported pool", map[string]string{
			"app/main.tetra": `module app.main
import lib.pool as pool
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = pool.create()
        let bytes: []u8 = core.island_make_u8(owner, 1)
        let result: Int = bytes[0]
        drop(owner)
        return result
`,
			"lib/pool.tetra": `module lib.pool
pub func create() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(64)
`,
		}, "app/main.tetra", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, source := range test.files {
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			entry := filepath.Join(dir, test.entry)
			modes := []struct {
				name            string
				debug, optimize bool
			}{{"normal", false, false}}
			if test.matrix {
				modes = []struct {
					name            string
					debug, optimize bool
				}{
					{"normal", false, false},
					{"debug", true, false},
					{"optimized", false, true},
					{"debug-optimized", true, true},
				}
			}
			for _, mode := range modes {
				t.Run(mode.name, func(t *testing.T) {
					for _, policy := range []struct {
						name string
						opt  compiler.BuildOptions
					}{
						{"Auto", compiler.BuildOptions{Jobs: 1}},
						{
							"explicit V2",
							compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeV2},
						},
					} {
						t.Run(policy.name, func(t *testing.T) {
							policy.opt.IslandsDebug = mode.debug
							policy.opt.ReleaseOptimize = mode.optimize
							output := filepath.Join(dir, test.name+"-"+mode.name+"-"+policy.name+".out")
							_, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", policy.opt)
							if cgoEnabled {
								const want = "RTM1011 unsupported_target_privilege: standalone static V2 requires " +
									"linux/amd64 without cgo"
								if err == nil || !strings.Contains(err.Error(), want) {
									t.Fatalf("%s Island did not reach the cgo gate: %v", policy.name, err)
								}
								if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
									t.Fatalf("%s Island cgo refusal wrote an output: %v", policy.name, statErr)
								}
								return
							}
							if err != nil {
								t.Fatalf("%s build: %v", policy.name, err)
							}
							ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
							got, err := testkit.NativeCombinedOutputContext(ctx, output)
							cancel()
							if err != nil || len(got) != 0 {
								t.Fatalf("%s native run: %v\n%s", policy.name, err, got)
							}
						})
					}
				})
			}
		})
	}
}

func closedIslandTestBinaryCGOEnabledV2(t *testing.T) bool {
	t.Helper()
	info, ok := debug.ReadBuildInfo()
	if !ok || info == nil {
		t.Fatal("test binary build metadata is absent")
	}
	seen := false
	enabled := false
	for _, setting := range info.Settings {
		if setting.Key != "CGO_ENABLED" {
			continue
		}
		if seen || (setting.Value != "0" && setting.Value != "1") {
			t.Fatalf("test binary has invalid CGO_ENABLED setting %q", setting.Value)
		}
		seen = true
		enabled = setting.Value == "1"
	}
	if !seen {
		t.Fatal("test binary CGO_ENABLED setting is absent")
	}
	return enabled
}

func TestAutoIslandClosedSourceRouteV2PreservesSafetyDiagnostic(t *testing.T) {
	t.Parallel()
	const source = `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        drop(owner)
        let bytes: []u8 = core.island_make_u8(owner, 1)
        return bytes[0]
`
	dir := t.TempDir()
	entry := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(entry, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	_, autoErr := compiler.BuildFileWithStatsOpt(entry, filepath.Join(dir, "auto"), "linux-x64",
		compiler.BuildOptions{Jobs: 1})
	_, v2Err := compiler.BuildFileWithStatsOpt(entry, filepath.Join(dir, "v2"), "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeV2})
	if autoErr == nil || v2Err == nil || autoErr.Error() != v2Err.Error() {
		t.Fatalf("Auto and explicit V2 ownership diagnostics differ: Auto=%v explicit=%v", autoErr, v2Err)
	}
}

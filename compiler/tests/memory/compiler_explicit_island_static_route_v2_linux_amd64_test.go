//go:build linux && amd64 && !cgo

package memory_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestExplicitIslandStaticRouteV2NativeAutoParity(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		files  map[string]string
		entry  string
		matrix bool
	}{
		{
			name: "literal", files: map[string]string{"main.tetra": explicitIslandStaticSourceV2},
			entry: "main.tetra", matrix: true,
		},
		{
			name: "imported pool", entry: "app/main.tetra",
			files: map[string]string{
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
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			testkit.WriteFiles(t, root, test.files)
			entry := filepath.Join(root, test.entry)
			modes := []struct {
				name            string
				debug, optimize bool
			}{{name: "normal"}}
			if test.matrix {
				modes = []struct {
					name            string
					debug, optimize bool
				}{
					{name: "normal"},
					{name: "debug", debug: true},
					{name: "optimized", optimize: true},
					{name: "debug-optimized", debug: true, optimize: true},
				}
			}
			for _, mode := range modes {
				t.Run(mode.name, func(t *testing.T) {
					for _, policy := range []struct {
						name  string
						value compiler.MemoryRuntimePolicy
					}{
						{name: "Auto", value: compiler.MemoryRuntimeAuto},
						{name: "explicit V2", value: compiler.MemoryRuntimeV2},
					} {
						t.Run(policy.name, func(t *testing.T) {
							output := filepath.Join(root, test.name+"-"+mode.name+"-"+policy.name)
							_, err := compiler.BuildFileWithStatsOpt(
								entry, output, "linux-x64",
								compiler.BuildOptions{
									Jobs: 1, Emit: compiler.EmitExe, MemoryRuntimePolicy: policy.value,
									IslandsDebug: mode.debug, ReleaseOptimize: mode.optimize,
								},
							)
							if err != nil {
								t.Fatalf("closed Island build: %v", err)
							}
							raw, err := os.ReadFile(output)
							if err != nil || len(raw) < 4 || !bytes.Equal(raw[:4], []byte("\x7fELF")) {
								t.Fatalf("closed Island output is not an ELF: %v", err)
							}
							ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
							defer cancel()
							run := exec.CommandContext(ctx, output)
							run.Env = []string{"PATH=/usr/bin:/bin"}
							stdout, err := run.CombinedOutput()
							if ctx.Err() != nil || err != nil || len(stdout) != 0 {
								t.Fatalf("closed Island native run: %v, %v, %s", ctx.Err(), err, stdout)
							}
						})
					}
				})
			}
		})
	}
}

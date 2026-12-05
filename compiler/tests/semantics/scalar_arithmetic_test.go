package compiler_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
)

func TestScalarArithmeticExample(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	source := filepath.Join(root, "examples", "numerics", "scalar_arithmetic.tetra")
	for _, target := range []string{"linux-x64", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			var run func(binary string) *exec.Cmd
			if target == "linux-x64" {
				if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
					t.Skip("native proof needs linux-amd64")
				}
				run = func(binary string) *exec.Cmd { return exec.Command(binary) }
			} else if wasmtime, err := exec.LookPath("wasmtime"); err == nil {
				run = func(binary string) *exec.Cmd { return exec.Command(wasmtime, "run", binary) }
			} else if node, err := exec.LookPath("node"); err == nil {
				helper := filepath.Join(root, "scripts", "tools", "wasi_run_module.mjs")
				run = func(binary string) *exec.Cmd { return exec.Command(node, helper, binary) }
			} else {
				t.Skip("WASI proof needs wasmtime or node")
			}
			binary := filepath.Join(t.TempDir(), "arithmetic")
			opts := compiler.BuildOptions{Jobs: 1, ReleaseOptimize: true}
			if _, err := compiler.BuildFileWithStatsOpt(source, binary, target, opts); err != nil {
				t.Fatalf("build scalar example: %v", err)
			}
			if out, err := run(binary).CombinedOutput(); err != nil {
				t.Fatalf("run scalar example: %v\n%s", err, out)
			}
		})
	}
}

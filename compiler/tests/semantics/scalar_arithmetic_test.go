package compiler_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
)

func TestScalarArithmeticExample(t *testing.T) {
	runCoreLanguageExample(t, filepath.Join("examples", "cli", "numerics", "scalar_arithmetic.tetra"))
}

func TestPackedHeaderExample(t *testing.T) {
	runCoreLanguageExample(
		t,
		filepath.Join("examples", "services", "network", "ipv4_tcp_header.tetra"),
	)
}

func TestGenericValuesExample(t *testing.T) {
	runCoreLanguageExample(t, filepath.Join("examples", "cli", "generics", "generic_values.tetra"))
}

func TestRingBufferExample(t *testing.T) {
	runCoreLanguageExample(t, "examples/cli/generics/ring_buffer.tetra")
}

func TestCoreValuesExample(t *testing.T) {
	runCoreLanguageExample(t, "examples/cli/flow/core_values.tetra")
}

func runCoreLanguageExample(t *testing.T, example string) {
	t.Helper()
	root := filepath.Join("..", "..", "..")
	source := filepath.Join(root, example)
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
			binary := filepath.Join(t.TempDir(), "example")
			opts := compiler.BuildOptions{Jobs: 1, ReleaseOptimize: true}
			if _, err := compiler.BuildFileWithStatsOpt(source, binary, target, opts); err != nil {
				t.Fatalf("build %s: %v", example, err)
			}
			if out, err := run(binary).CombinedOutput(); err != nil {
				t.Fatalf("run %s: %v\n%s", example, err, out)
			}
		})
	}
}

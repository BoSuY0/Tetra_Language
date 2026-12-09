package cmd

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
)

func TestRunCommandJSONDiagnosticsForHostTargetMismatch(t *testing.T) {
	t.Parallel()
	target := nonHostTarget(t)
	diag := runCLIJSONDiagnostic(t, []string{"run", "--diagnostics=json", "--target", target}, 2)
	if diag.Code != compiler.DiagnosticCodeTargetRuntime || diag.Severity != "error" ||
		!strings.Contains(diag.Message, "cannot run target "+target) {
		t.Fatalf("diagnostic = %#v", diag)
	}
}

func TestRunCommandTOONDiagnosticsForHostTargetMismatch(t *testing.T) {
	t.Parallel()
	target := nonHostTarget(t)
	diag := runCLITOONDiagnostic(t, []string{"run", "--diagnostics=toon", "--target", target}, 2)
	if diag.Code != compiler.DiagnosticCodeTargetRuntime || diag.Severity != "error" ||
		!strings.Contains(diag.Message, "cannot run target "+target) {
		t.Fatalf("diagnostic = %#v", diag)
	}
}

func TestRunCommandJSONDiagnosticsForWASMWebRuntimeUnsupported(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(srcPath, []byte("func main() -> Int:\n    return 0\n"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	invocation := defaultCLI()
	invocation.deps.commandLookPath = func(name string) (string, error) {
		return "", exec.ErrNotFound
	}
	invocation.deps.webRunnerProbe = func(string) error { return nil }

	diag := invocation.runCLIJSONDiagnostic(
		t,
		[]string{"run", "--diagnostics=json", "--target", "wasm32-web", srcPath},
		1,
	)
	for _, want := range []string{"cannot run target wasm32-web", "browser runner unavailable"} {
		if !strings.Contains(diag.Message, want) {
			t.Fatalf("diagnostic missing %q: %#v", want, diag)
		}
	}
}

func TestRunCommandUsesBrowserRunnerForWASMWeb(t *testing.T) {
	t.Parallel()
	requireLocalTCPBind(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(srcPath, []byte("func main() -> Int:\n    return 7\n"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	browser := filepath.Join(dir, "fake-chromium")
	if err := os.WriteFile(browser, []byte(`#!/bin/sh
printf '<html><body><pre id="result">exit:7</pre></body></html>\n'
`), 0o755); err != nil {
		t.Fatalf("write fake browser: %v", err)
	}
	invocation := defaultCLI()
	invocation.deps.commandLookPath = func(name string) (string, error) {
		if name == "chromium" {
			return browser, nil
		}
		return "", exec.ErrNotFound
	}
	invocation.deps.webRunnerProbe = func(string) error { return nil }

	var stdout, stderr bytes.Buffer
	code := invocation.run([]string{"run", "--target", "wasm32-web", srcPath}, &stdout, &stderr)
	if code != 7 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run stderr = %q", stderr.String())
	}
}

func TestRunCommandJSONDiagnosticsForLinuxX32HostUnsupported(t *testing.T) {
	t.Parallel()
	invocation := defaultCLI()
	invocation.deps.linuxX32HostSupport = func() bool { return false }

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(srcPath, []byte("func main() -> Int:\n    return 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diag := invocation.runCLIJSONDiagnostic(
		t,
		[]string{"run", "--diagnostics=json", "--target", "x32", srcPath},
		2,
	)
	if diag.Code != compiler.DiagnosticCodeTargetRuntime || diag.Severity != "error" {
		t.Fatalf(
			"diagnostic identity = %#v, want code %s severity error",
			diag,
			compiler.DiagnosticCodeTargetRuntime,
		)
	}
	for _, want := range []string{
		"cannot run target linux-x32",
		expectedLinuxX32HostUnsupportedReason(t),
	} {
		if !strings.Contains(diag.Message, want) {
			t.Fatalf("diagnostic missing %q: %#v", want, diag)
		}
	}
}

func TestRunCommandUsesLinuxX32HostRunnerWhenProbePasses(t *testing.T) {
	t.Parallel()
	invocation := defaultCLI()
	invocation.deps.linuxX32HostSupport = func() bool { return true }
	invocation.deps.execNativeProgram = func(path string, stdout io.Writer, stderr io.Writer) int {
		if err := requireX32ExecutableFile(path); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 42
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(srcPath, []byte("func main() -> Int:\n    return 7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := invocation.run([]string{"run", "--target", "x32", srcPath}, &stdout, &stderr)
	if code != 42 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run stderr = %q", stderr.String())
	}
}

func TestExecWebProgramWithBrowserRunnerParsesBrowserExitResult(t *testing.T) {
	t.Parallel()
	requireLocalTCPBind(t)

	dir := t.TempDir()
	wasmPath := filepath.Join(dir, "app.wasm")
	if err := os.WriteFile(wasmPath, []byte("\x00asm\x01\x00\x00\x00"), 0o644); err != nil {
		t.Fatalf("write wasm: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "app.mjs"),
		[]byte("export async function runTetra() { return 7; }\n"),
		0o644,
	); err != nil {
		t.Fatalf("write loader: %v", err)
	}
	browser := filepath.Join(dir, "fake-chromium")
	if err := os.WriteFile(browser, []byte(`#!/bin/sh
printf '<html><body><pre id="result">exit:7</pre></body></html>\n'
`), 0o755); err != nil {
		t.Fatalf("write fake browser: %v", err)
	}

	exit, err := defaultCLI().execWebProgramWithBrowserRunner(
		wasmPath,
		browser,
		&bytes.Buffer{},
		&bytes.Buffer{},
	)
	if err != nil {
		t.Fatalf("execWebProgramWithBrowserRunner: %v", err)
	}
	if exit != 7 {
		t.Fatalf("exit = %d, want 7", exit)
	}
}

func TestSurfaceBrowserGPUFlagsPermitRealWebGPUProbe(t *testing.T) {
	t.Parallel()
	flags := surfaceBrowserGPUFlags()
	joined := strings.Join(flags, " ")
	if strings.Contains(joined, "--disable-gpu") {
		t.Fatalf("Surface browser flags disable the GPU: %q", flags)
	}
	if !strings.Contains(joined, "--enable-unsafe-webgpu") {
		t.Fatalf("Surface headless evidence cannot probe WebGPU: %q", flags)
	}
}

func TestSurfaceHostImportsRejectWebTargetWithoutCallABIAdapter(t *testing.T) {
	t.Parallel()
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Skipf("repo root unavailable: %v", err)
	}

	tmp := t.TempDir()
	wasmPath := filepath.Join(tmp, "surface-counter.wasm")
	if _, err := compiler.BuildFileWithStatsOpt(
		filepath.Join(repoRoot, "examples", "apps", "surface", "runtime", "surface_counter.tetra"),
		wasmPath,
		"wasm32-web",
		compiler.BuildOptions{Jobs: 1},
	); err == nil || !strings.Contains(
		err.Error(),
		missingMemoryCallABIDiagnostic("wasm32-web"),
	) {
		t.Fatalf("Surface counter Web adapter rejection = %v", err)
	}
	if _, err := os.Stat(wasmPath); !os.IsNotExist(err) {
		t.Fatalf("rejected Surface counter Web build emitted %s: %v", wasmPath, err)
	}
}

func requireX32ExecutableFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) < 20 {
		return fmt.Errorf("x32 executable too small: %d bytes", len(data))
	}
	if string(data[:4]) != "\x7fELF" {
		return fmt.Errorf("x32 executable missing ELF magic: % x", data[:4])
	}
	if data[4] != 1 {
		return fmt.Errorf("x32 executable class = %d, want ELFCLASS32", data[4])
	}
	if machine := binary.LittleEndian.Uint16(data[18:20]); machine != 0x3e {
		return fmt.Errorf("x32 executable machine = %#x, want EM_X86_64", machine)
	}
	return nil
}

func requireLocalTCPBind(t *testing.T) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("local TCP bind unavailable in this environment: %v", err)
	}
	if err := listener.Close(); err != nil {
		t.Fatalf("close local TCP probe: %v", err)
	}
}

func TestRunCommandPropagatesProgramExitCode(t *testing.T) {
	t.Parallel()
	if _, ok := hostTarget(); !ok {
		t.Skip("host target unsupported")
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(srcPath, []byte("func main() -> Int:\n    return 7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", mustHostTarget(t), srcPath}, &stdout, &stderr)
	if code != 7 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunCommandPropagatesLinuxX86NoRuntimeExitCode(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(srcPath, []byte("func main() -> Int:\n    return 7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	if code != 7 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run stderr = %q", stderr.String())
	}
}

func TestRunCommandPropagatesLinuxX86FunctionArgumentExitCode(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("func add(a: Int, b: Int) -> Int:\n    return a + b\n\nfunc " +
		"main() -> Int:\n    return add(40, 2)\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	if code != 42 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run stderr = %q", stderr.String())
	}
}

func TestRunCommandPropagatesLinuxX86GlobalExitCode(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := "var answer: Int = 1\n\nfunc main() -> Int:\n    answer = 42\n    return answer\n"
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	if code != 42 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run stderr = %q", stderr.String())
	}
}

func TestRunCommandPropagatesLinuxX86DirectCallbackExitCode(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("func add1(x: Int) -> Int:\n    return x + 1\n\nfunc apply(cb: " +
		"fn(Int) -> Int, x: Int) -> Int:\n    return cb(x)\n\nfunc " +
		"main() -> Int:\n    return apply(add1, 41)\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	if code != 42 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run stderr = %q", stderr.String())
	}
}

func assertTargetRunRejection(
	t *testing.T,
	code int,
	stdout *bytes.Buffer,
	stderr *bytes.Buffer,
	want string,
) {
	t.Helper()
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), want) {
		t.Fatalf(
			"run rejection code=%d stdout=%q stderr=%q, want %q",
			code, stdout.String(), stderr.String(), want,
		)
	}
}

// pendingIslandBindingDiagnostic is the refusal every target still gets for
// island_new. It is not a 32-bit gap: linux-x64 is refused by the same check in
// compiler/codegen/backend/islandv2, and V1-042 owns the owner-arena mapping
// that must land before any target can lower it.
func pendingIslandBindingDiagnostic(target string, fn string) string {
	return "ISLANDV2001 target \"" + target +
		"\" cannot lower island_new in function \"" + fn +
		"\": islands are unimplemented"
}

func missingMemoryCallABIDiagnostic(target string) string {
	return "target \"" + target +
		"\" has no physical adapter for hidden Memory or owner-token CallABI v3"
}

func TestRunCommandPropagatesLinuxX86MakeI32SliceExitCode(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("fun main(): i32 uses alloc, mem {\n  var xs: []i32 = " +
		"make_i32(3)\n  xs[0] = 10\n  xs[1] = 20\n  xs[2] = xs[0] + " +
		"xs[1]\n  return xs[2]\n}\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	if code != 30 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run stderr = %q", stderr.String())
	}
}

func TestRunCommandRejectsRetiredLinuxX86AllocBytes(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("fun main(): i32 uses alloc, mem {\n  unsafe {\n    let _p: " +
		"ptr = core.alloc_bytes(0)\n    return 0\n  }\n  return 0\n}\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	assertTargetRunRejection(t, code, &stdout, &stderr, "unknown function 'core.alloc_bytes'")
}

func TestRunCommandRejectsRetiredLinuxX86RawStoreAllocation(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("func main() -> Int\nuses alloc, capability, mem:\n  unsafe:\n  " +
		"  let mem: cap.mem = core.cap_mem()\n    let p: ptr = " +
		"core.alloc_bytes(4)\n    let _: Int = core.store_i32(p, 42, " +
		"mem)\n    return core.load_i32(p, mem)\n  return 0\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	assertTargetRunRejection(t, code, &stdout, &stderr, "unknown function 'core.alloc_bytes'")
}

func TestRunCommandRejectsRetiredLinuxX86RawPtrAllocation(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("func main() -> Int\nuses alloc, capability, mem:\n  unsafe:\n  " +
		"  let mem: cap.mem = core.cap_mem()\n    let p: ptr = " +
		"core.alloc_bytes(4)\n    let _: UInt8 = " +
		"core.store_u8(core.ptr_add(p, 1, mem), 7, mem)\n    return " +
		"core.load_u8(core.ptr_add(p, 1, mem), mem)\n  return 0\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	assertTargetRunRejection(t, code, &stdout, &stderr, "unknown function 'core.alloc_bytes'")
}

func TestRunCommandRejectsRetiredLinuxX86RawPtrUpperBoundAllocation(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("func main() -> Int\nuses alloc, capability, mem:\n  unsafe:\n  " +
		"  let mem: cap.mem = core.cap_mem()\n    let p: ptr = " +
		"core.alloc_bytes(4)\n    let q: ptr = core.ptr_add(p, 4, mem)" +
		"\n    let _: UInt8 = core.store_u8(q, 7, mem)\n    return 0\n  " +
		"return 0\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	assertTargetRunRejection(t, code, &stdout, &stderr, "unknown function 'core.alloc_bytes'")
}

func TestRunCommandPropagatesLinuxX86PrintStringStdout(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := "fun main(): i32 uses io {\n  print(\"x86 says hi\\n\")\n  return 0\n}\n"
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stdout.String() != "x86 says hi\n" {
		t.Fatalf("run stdout = %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run stderr = %q", stderr.String())
	}
}

func TestRunCommandPropagatesLinuxX86PrintSliceStdout(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("fun main(): i32 uses alloc, io, mem {\n  var xs: []u8 = " +
		"make_u8(2)\n  xs[0] = 65\n  xs[1] = 66\n  print(xs)\n  return " +
		"0\n}\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stdout.String() != "AB" {
		t.Fatalf("run stdout = %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run stderr = %q", stderr.String())
	}
}

func TestRunCommandRejectsLinuxX86ScopedIslandUntilTD004I(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("fun main(): i32 uses alloc, islands, mem {\n  var out: i32 = " +
		"0\n  island(64) as isl {\n    var xs: []u8 = " +
		"core.island_make_u8(isl, 1)\n    xs[0] = 7\n    out = xs[0]\n  " +
		"}\n  return out\n}\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	assertTargetRunRejection(
		t, code, &stdout, &stderr, pendingIslandBindingDiagnostic("linux-x86", "main"),
	)
}

func TestRunCommandRejectsLinuxX86ScopedIslandDebugUntilTD004I(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("fun main(): i32 uses alloc, islands, mem {\n  var out: i32 = " +
		"0\n  island(64) as isl {\n    var xs: []u8 = " +
		"core.island_make_u8(isl, 1)\n    xs[0] = 7\n    out = xs[0]\n  " +
		"}\n  return out\n}\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", "--islands-debug", srcPath}, &stdout, &stderr)
	assertTargetRunRejection(
		t, code, &stdout, &stderr, pendingIslandBindingDiagnostic("linux-x86", "main"),
	)
}

func TestRunCommandRejectsLinuxX86ScopedIslandOverflowUntilTD004I(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("fun main(): i32 uses alloc, islands, mem {\n  island(16) as " +
		"isl {\n    var xs: []u8 = core.island_make_u8(isl, 17)\n    " +
		"xs[0] = 1\n  }\n  return 0\n}\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	assertTargetRunRejection(
		t, code, &stdout, &stderr, pendingIslandBindingDiagnostic("linux-x86", "main"),
	)
}

func TestRunCommandRejectsRetiredLinuxX86MMIOAllocation(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := ("fun main(): i32 uses alloc, capability, io, mem, mmio {\n  " +
		"var out: i32 = 0\n  unsafe {\n    let io: cap.io = " +
		"core.cap_io()\n    let p: ptr = core.alloc_bytes(4)\n    let " +
		"_w: i32 = core.mmio_write_i32(p, 123, io)\n    out = " +
		"core.mmio_read_i32(p, io)\n  }\n  return out\n}\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
	assertTargetRunRejection(t, code, &stdout, &stderr, "unknown function 'core.alloc_bytes'")
}

func TestRunCommandPropagatesLinuxX86RuntimeMatrixExitCodes(t *testing.T) {
	t.Parallel()
	requireLinuxX86Execution(t)

	tests := []struct {
		name string
		src  string
		want int
	}{
		{
			name: "recursion",
			src: ("func fact(n: Int) -> Int:\n    if n <= 1:\n        return 1\n  " +
				"  return n * fact(n - 1)\n\nfunc main() -> Int:\n    return " +
				"fact(5)\n"),
			want: 120,
		},
		{
			name: "while_loop",
			src: ("func main() -> Int:\n    var i: Int = 0\n    var acc: Int = " +
				"0\n    while i < 6:\n        acc = acc + i\n        i = i + 1\n " +
				"   return acc\n"),
			want: 15,
		},
		{
			name: "struct_fields",
			src: ("struct Pair:\n    left: Int\n    right: Int\n\nfunc main() -> " +
				"Int:\n    let p: Pair = Pair(left: 19, right: 23)\n    return " +
				"p.left + p.right\n"),
			want: 42,
		},
		{
			name: "enum_payload_match",
			src: ("enum Msg:\n    case left(Int)\n    case right(Int)\n\nfunc " +
				"choose(flag: Int) -> Msg:\n    if flag:\n        return " +
				"Msg.left(40)\n    return Msg.right(2)\n\nfunc main() -> Int:\n  " +
				"  let msg: Msg = choose(0)\n    match msg:\n    case " +
				"Msg.left(value):\n        return value\n    case " +
				"Msg.right(value):\n        return value + 40\n"),
			want: 42,
		},
		{
			name: "u16_slice",
			src: ("fun main(): i32 uses alloc, mem {\n  var xs: []u16 = " +
				"make_u16(2)\n  xs[0] = 40\n  xs[1] = 2\n  return xs[0] + xs[1]" +
				"\n}\n"),
			want: 42,
		},
		{
			name: "bool_slice",
			src: ("func main() -> Int\nuses alloc, mem:\n    var flags: []bool = " +
				"make_bool(2)\n    flags[0] = true\n    flags[1] = false\n    " +
				"if flags[0]:\n        return 42\n    return 1\n"),
			want: 42,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			srcPath := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(srcPath, []byte(tt.src), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			code := runCLI([]string{"run", "--target", "x86", srcPath}, &stdout, &stderr)
			if code != tt.want {
				t.Fatalf(
					"run exit code = %d, want %d, stdout=%q stderr=%q",
					code,
					tt.want,
					stdout.String(),
					stderr.String(),
				)
			}
			if stderr.Len() != 0 {
				t.Fatalf("run stderr = %q", stderr.String())
			}
		})
	}
}

func TestRunCommandWithoutOutputDoesNotLeaveDefaultBinary(t *testing.T) {
	t.Parallel()
	if _, ok := hostTarget(); !ok {
		t.Skip("host target unsupported")
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(srcPath, []byte("func main() -> Int:\n    return 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	invocation := newCLIInvocation(dir, cliDeps{})

	var stdout, stderr bytes.Buffer
	code := invocation.run([]string{"run", "--target", mustHostTarget(t), srcPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	tgt, err := ctarget.Parse(mustHostTarget(t))
	if err != nil {
		t.Fatal(err)
	}
	defaultPath := filepath.Join(dir, defaultOutput(tgt, "exe"))
	if _, err := os.Stat(defaultPath); !os.IsNotExist(err) {
		t.Fatalf("run without -o should not leave %s, stat err=%v", defaultPath, err)
	}
}

var linuxX86TestProbe struct {
	sync.Mutex
	workDir  string
	environ  []string
	artifact cliMemoArtifact
}

func requireLinuxX86Execution(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "386") {
		t.Skipf(
			"linux-x86 execution requires a Linux i386-compatible host, got %s/%s",
			runtime.GOOS,
			runtime.GOARCH,
		)
	}
	if !canRunLinuxX86OnHost() {
		t.Skipf("Linux kernel cannot execute generated i386 ELF on this host")
	}
	dir := t.TempDir()
	outPath := filepath.Join(dir, "execution-probe")
	workDir, err := os.Getwd()
	environ := os.Environ()
	linuxX86TestProbe.Lock()
	defer linuxX86TestProbe.Unlock()
	reusable := err == nil && os.Getenv("TETRA_TEST_ENTRY_LEDGER") == ""
	hit := reusable && linuxX86TestProbe.workDir == workDir &&
		reflect.DeepEqual(linuxX86TestProbe.environ, environ)
	verify := os.Getenv("TETRA_TEST_BUILD_MEMO_VERIFY") == "1"
	if hit && !verify {
		if err := copyMemoArtifact(outPath, linuxX86TestProbe.artifact); err != nil {
			t.Fatalf("stage linux-x86 execution probe: %v", err)
		}
	} else {
		srcPath := filepath.Join(dir, "probe.tetra")
		src := []byte("func main() -> Int:\n    return 7\n")
		if err := os.WriteFile(srcPath, src, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := compiler.BuildFile(srcPath, outPath, "x86"); err != nil {
			t.Fatalf("build linux-x86 execution probe: %v", err)
		}
		if reusable {
			artifact, err := readMemoArtifact(outPath, nil)
			if err != nil && hit {
				t.Fatalf("verify linux-x86 execution probe: %v", err)
			}
			if err == nil {
				if hit && (artifact.mode != linuxX86TestProbe.artifact.mode ||
					!bytes.Equal(artifact.data, linuxX86TestProbe.artifact.data)) {
					t.Fatal("linux-x86 execution probe changed bytes or mode across paths")
				}
				if hit {
					t.Log("linux-x86 execution probe matches the saved bytes and mode")
				}
				linuxX86TestProbe.workDir = workDir
				linuxX86TestProbe.environ = environ
				linuxX86TestProbe.artifact = artifact
			}
		}
	}
	var stderr bytes.Buffer
	code := execProgram(outPath, &bytes.Buffer{}, &stderr)
	if code == 7 {
		return
	}
	if code == -1 && strings.TrimSpace(stderr.String()) == "" {
		t.Skipf("Linux kernel rejected generated i386 ELF with signal-like exit %d", code)
	}
	if strings.Contains(stderr.String(), "exec format error") ||
		strings.Contains(stderr.String(), "no such file or directory") {
		t.Skipf(
			"Linux kernel cannot execute generated i386 ELF on this host: exit=%d stderr=%q",
			code,
			stderr.String(),
		)
	}
	t.Fatalf("linux-x86 execution probe exit=%d stderr=%q", code, stderr.String())
}

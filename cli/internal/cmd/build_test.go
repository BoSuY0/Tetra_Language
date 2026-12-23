package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"tetra_language/compiler"
	"tetra_language/compiler/ir/tsir"
	ctarget "tetra_language/compiler/target"
	"tetra_language/internal/surface2buildmanifest"
	"time"
)

func TestDefaultOutputUsesTargetExtensionAndEmitMode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		target string
		emit   string
		want   string
	}{
		{target: "linux-x64", emit: "exe", want: "app"},
		{target: "windows-x64", emit: "exe", want: "app.exe"},
		{target: "wasm32-wasi", emit: "exe", want: "app.wasm"},
		{target: "wasm32-web", emit: "exe", want: "app.wasm"},
		{target: "linux-x64", emit: "object", want: "app.tobj"},
		{target: "windows-x64", emit: "library", want: "app.tobj"},
	}
	for _, tt := range tests {
		tgt, err := ctarget.Parse(tt.target)
		if err != nil {
			t.Fatalf("parse target %s: %v", tt.target, err)
		}
		if got := defaultOutput(tgt, tt.emit); got != tt.want {
			t.Fatalf("defaultOutput(%s, %s) = %q, want %q", tt.target, tt.emit, got, tt.want)
		}
	}
}

func TestBuildCommandJSONDiagnosticsForOptionValidation(t *testing.T) {
	t.Parallel()
	diag := runCLIJSONDiagnostic(
		t,
		[]string{
			"build",
			"--diagnostics=json",
			"--runtime=warpdrive",
			"examples/cli/smoke/basic/hello.tetra",
		},
		2,
	)
	if diag.Code != "TETRA0001" || diag.Message != `unsupported --runtime "warpdrive"` ||
		diag.Severity != "error" {
		t.Fatalf("diagnostic = %#v", diag)
	}
}

func TestBuildCommandWritesHashBoundReleaseManifest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input := filepath.Join(dir, "main.t4")
	binary := filepath.Join(dir, "app")
	manifestPath := filepath.Join(dir, "app.build.json")
	if err := os.WriteFile(input, []byte(`fun main(): i32 { return 0 }`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{
		"build", "--release", "--target", "linux-x64", "--build-manifest", manifestPath,
		"-o", binary, input,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("release build code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	manifest, err := surface2buildmanifest.ReadAndVerify(manifestPath, binary, true)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Schema != surface2buildmanifest.SchemaV2 || manifest.Target != "linux-x64" || manifest.Emit != "exe" || !manifest.ReleaseOptimize ||
		manifest.CompilerVersion == "" || manifest.CompilerSHA256 == "" || len(manifest.SourceUnits) != 1 ||
		manifest.SourceUnits[0].Module != "__entry" || manifest.SourceClosureSHA256 == "" {
		t.Fatalf("build manifest = %#v", manifest)
	}
}

func TestBuildManifestRejectsUnprovenExternalObjectBeforeBuild(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input := filepath.Join(dir, "main.t4")
	binary := filepath.Join(dir, "app")
	manifestPath := filepath.Join(dir, "app.build.json")
	if err := os.WriteFile(input, []byte(`fun main(): i32 { return 0 }`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{
		"build", "--release", "--target", "linux-x64", "--build-manifest", manifestPath,
		"--link-object", filepath.Join(dir, "unproven.tobj"), "-o", binary, input,
	}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "exact consumed bytes") {
		t.Fatalf("external object rejection code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(binary); !os.IsNotExist(err) {
		t.Fatalf("rejected build emitted binary: %v", err)
	}
	if _, err := os.Stat(manifestPath); !os.IsNotExist(err) {
		t.Fatalf("rejected build emitted manifest: %v", err)
	}
}

func TestBuildCommandRejectsWebStudioWithoutCallABIAdapterBeforeAtomicOutput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	appDir := filepath.Join(dir, "Studio")
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"new", "surface-app", "--template", "studio", appDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("new Studio code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	output := filepath.Join(dir, "studio.wasm")
	manifestPath := filepath.Join(dir, "studio.build.json")
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{
		"build", "--release", "--target", "wasm32-web", "--build-manifest", manifestPath,
		"-o", output, appDir,
	}, &stdout, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), missingMemoryCallABIDiagnostic("wasm32-web")) {
		t.Fatalf(
			"Web Studio adapter rejection code=%d stdout=%q stderr=%q",
			code, stdout.String(), stderr.String(),
		)
	}
	for _, path := range []string{output, manifestPath, output + ".loader.js", output + ".html"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("rejected legacy Web Studio build emitted %s: %v", path, err)
		}
	}
}

func buildStudioReleaseForTest(t *testing.T, appDir, target, output string, evidence bool) {
	t.Helper()
	args := []string{"build", "--release", "--target", target, "-o", output}
	if target == "linux-x64" {
		args = append(args, "--allocator=arena")
	}
	if evidence {
		args = append(args, "--emit-memory-report", "--emit-alloc-report")
	}
	var stdout, stderr bytes.Buffer
	if code := runCLI(append(args, appDir), &stdout, &stderr); code != 0 {
		t.Fatalf("Studio release build exit code = %d, stdout=%q stderr=%q",
			code, stdout.String(), stderr.String())
	}
}

func verifyStudioFrameMemoryEvidence(t *testing.T, output string) {
	t.Helper()
	var report struct {
		Functions []struct {
			Name        string `json:"name"`
			Allocations []any  `json:"allocations"`
		} `json:"functions"`
	}
	raw, err := os.ReadFile(output + ".alloc.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	for _, function := range report.Functions {
		if function.Name != "main.view_with_inspector" {
			continue
		}
		if len(function.Allocations) != 0 {
			t.Fatalf("frame view allocations = %#v", function.Allocations)
		}
	}
	var memoryReport struct {
		Rows []struct {
			FunctionID string `json:"function_id"`
		} `json:"rows"`
	}
	memoryRaw, err := os.ReadFile(output + ".memory.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(memoryRaw, &memoryReport); err != nil {
		t.Fatal(err)
	}
	foundFrameView := false
	for _, row := range memoryReport.Rows {
		if row.FunctionID == "main.view_with_inspector" {
			foundFrameView = true
			break
		}
	}
	if !foundFrameView {
		t.Fatal("validated memory report omitted main.view_with_inspector facts")
	}
	var callGraph struct {
		Kind      string `json:"kind"`
		Functions []struct {
			Function      string   `json:"function"`
			InternalCalls []string `json:"internal_calls"`
			ExternalCalls []string `json:"external_calls"`
		} `json:"functions"`
	}
	callRaw, err := os.ReadFile(output + ".alloc.calls.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(callRaw, &callGraph); err != nil {
		t.Fatal(err)
	}
	if callGraph.Kind != "allocation_call_graph" {
		t.Fatalf("allocation call graph kind = %q", callGraph.Kind)
	}
	edges := make(map[string][]string, len(callGraph.Functions))
	externalEdges := make(map[string][]string, len(callGraph.Functions))
	for _, function := range callGraph.Functions {
		edges[function.Function] = function.InternalCalls
		externalEdges[function.Function] = function.ExternalCalls
	}
	const frameRoot = "main.build_studio_frame"
	if _, ok := edges[frameRoot]; !ok {
		t.Fatalf("allocation call graph omitted %s", frameRoot)
	}
	reachable := map[string]bool{}
	work := []string{frameRoot}
	for len(work) > 0 {
		name := work[len(work)-1]
		work = work[:len(work)-1]
		if reachable[name] {
			continue
		}
		reachable[name] = true
		work = append(work, edges[name]...)
	}
	reachableAllocationFunctions := 0
	reachableAllocationSites := 0
	reachableExternalCalls := map[string]bool{}
	for function := range reachable {
		for _, external := range externalEdges[function] {
			reachableExternalCalls[external] = true
		}
	}
	for _, function := range report.Functions {
		if !reachable[function.Name] || len(function.Allocations) == 0 {
			continue
		}
		reachableAllocationFunctions++
		reachableAllocationSites += len(function.Allocations)
	}
	externalNames := make([]string, 0, len(reachableExternalCalls))
	for name := range reachableExternalCalls {
		externalNames = append(externalNames, name)
	}
	sort.Strings(externalNames)
	t.Logf(
		"Studio frame allocation closure contains %d lowered functions, %d allocation functions, %d possible sites and %d distinct external runtime calls: %v",
		len(reachable),
		reachableAllocationFunctions,
		reachableAllocationSites,
		len(reachableExternalCalls),
		externalNames,
	)
}

func TestApplyMemoryRuntimeV2OptionRequiresLinuxX64(t *testing.T) {
	t.Parallel()
	var opt compiler.BuildOptions
	var stderr bytes.Buffer
	if applyMemoryRuntimeV2Option(&opt, "wasm32-wasi", true, "text", &stderr) {
		t.Fatal("wasm32-wasi memory runtime v2 option unexpectedly accepted")
	}
	if opt.MemoryRuntimeV2 {
		t.Fatal("rejected memory runtime v2 option mutated build options")
	}
	if !strings.Contains(stderr.String(), "build --memory-runtime-v2 requires linux-x64, got wasm32-wasi") {
		t.Fatalf("memory runtime v2 diagnostic = %q", stderr.String())
	}

	stderr.Reset()
	if !applyMemoryRuntimeV2Option(&opt, "linux-x64", true, "text", &stderr) {
		t.Fatalf("linux-x64 memory runtime v2 rejected: %q", stderr.String())
	}
	if !opt.MemoryRuntimeV2 {
		t.Fatal("accepted memory runtime v2 option was not applied")
	}
}

func TestBuildMemoryRuntimePolicyFlags(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		args  []string
		want  compiler.MemoryRuntimePolicy
		valid bool
	}{
		{"absent is auto", nil, compiler.MemoryRuntimeAuto, true},
		{"explicit true", []string{"--memory-runtime-v2"}, compiler.MemoryRuntimeV2, true},
		{
			"explicit false opts out",
			[]string{"--memory-runtime-v2=false"},
			compiler.MemoryRuntimeLegacy,
			true,
		},
		{"legacy flag opts out", []string{"--legacy-memory-runtime"}, compiler.MemoryRuntimeLegacy, true},
		{
			"conflict",
			[]string{"--memory-runtime-v2", "--legacy-memory-runtime"},
			compiler.MemoryRuntimeAuto,
			false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fs := flag.NewFlagSet("build", flag.ContinueOnError)
			v2 := fs.Bool("memory-runtime-v2", false, "")
			legacy := fs.Bool("legacy-memory-runtime", false, "")
			if err := fs.Parse(test.args); err != nil {
				t.Fatalf("parse flags: %v", err)
			}
			got, valid := memoryRuntimePolicyForBuildFlags(fs, *v2, *legacy)
			if got != test.want || valid != test.valid {
				t.Fatalf("policy = %d, valid = %t; want %d, %t", got, valid, test.want, test.valid)
			}
		})
	}
}

func TestBuildCommandAutoMemoryRuntimeKeepsCanonicalSafetyAndLegacyOptOut(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "main.tetra")
	writeCLIProjectFile(t, dir, "main.tetra", `
struct P:
    name: String
func main() -> Int uses alloc, mem:
    let p: P = P(name: "abc".copy())
    return p.name.len - 3
`)
	var stdout, stderr bytes.Buffer
	autoOutput := filepath.Join(dir, "auto")
	code := runCLI(
		[]string{"build", "--target=linux-x64", "-o", autoOutput, sourcePath},
		&stdout, &stderr,
	)
	if code != 0 || stdout.String() != "Built: "+autoOutput+"\n" || stderr.Len() != 0 {
		t.Fatalf("Auto build exit = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		output, err := exec.CommandContext(
			ctx, "prlimit", "--as=1638400000", "--", autoOutput,
		).CombinedOutput()
		if err != nil || len(output) != 0 {
			t.Fatalf("Auto native result = %v, output %q", err, output)
		}
	}
	stdout.Reset()
	stderr.Reset()
	legacyOutput := filepath.Join(dir, "legacy")
	code = runCLI(
		[]string{
			"build",
			"--target=linux-x64",
			"--memory-runtime-v2=false",
			"-o",
			legacyOutput,
			sourcePath,
		},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf(
			"explicit Legacy build exit = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	code = runCLI(
		[]string{
			"build",
			"--target=linux-x64",
			"--memory-runtime-v2",
			"--legacy-memory-runtime",
			"-o",
			filepath.Join(dir, "conflict"),
			sourcePath,
		},
		&stdout,
		&stderr,
	)
	if code != 2 || !strings.Contains(stderr.String(), "conflicts with --legacy-memory-runtime") {
		t.Fatalf(
			"conflicting flags exit = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
}

func TestBuildCommandMemoryRuntimeV2RunsOwnedCleanup(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "main.tetra")
	outputPath := filepath.Join(dir, "app")
	writeCLIProjectFile(t, dir, "main.tetra", `func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(4097)
    bytes[0] = 7
    drop(bytes)
    return 0
`)

	var stdout, stderr bytes.Buffer
	code := runCLI(
		[]string{"build", "--target=linux-x64", "--memory-runtime-v2", "-o", outputPath, sourcePath},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("memory runtime v2 build exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("memory runtime v2 CLI binary: %v\n%s", err, output)
	}
}

func TestBuildCommandMemoryRuntimeV2RejectsMixedAllTargetsBeforeBuild(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeCLIProjectFile(t, dir, "Capsule.t4", `capsule Demo:
    id "tetra://demo"
    version "0.1.0"
    entry "src/main.t4"
    sources:
        src
    targets:
        linux
        wasm32-wasi
`)
	writeCLIProjectFile(t, dir, "src/main.t4", "func main() -> Int:\n    return 0\n")

	invocation := newCLIInvocation(dir, cliDeps{})

	var stdout, stderr bytes.Buffer
	code := invocation.run([]string{"build", "--all-targets", "--memory-runtime-v2"}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "build --memory-runtime-v2 requires linux-x64, got wasm32-wasi") {
		t.Fatalf("mixed target build exit = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "app-linux-x64")); !os.IsNotExist(err) {
		t.Fatalf("mixed target rejection wrote linux artifact: %v", err)
	}
}

func TestApplyRuntimeHeapTelemetryOptionsRequiresExplicitFlagAndLinuxX64(t *testing.T) {
	t.Parallel()
	var opt compiler.BuildOptions
	if applyRuntimeHeapTelemetryOptions(
		&opt,
		"linux-x64",
		false,
		"reports/heap",
		"text",
		ioDiscard{},
	) {
		t.Fatalf("telemetry dir without telemetry flag should be rejected")
	}

	opt = compiler.BuildOptions{}
	if applyRuntimeHeapTelemetryOptions(
		&opt,
		"wasm32-wasi",
		true,
		"reports/heap",
		"text",
		ioDiscard{},
	) {
		t.Fatalf("runtime heap telemetry should reject unsupported targets")
	}

	opt = compiler.BuildOptions{}
	if !applyRuntimeHeapTelemetryOptions(
		&opt,
		"linux-x64",
		true,
		"reports/heap",
		"text",
		ioDiscard{},
	) {
		t.Fatalf("runtime heap telemetry linux-x64 option should be accepted")
	}
	if !opt.EmitRuntimeHeapTelemetry || opt.RuntimeHeapTelemetryDir != "reports/heap" {
		t.Fatalf(
			"BuildOptions telemetry = enabled:%v dir:%q",
			opt.EmitRuntimeHeapTelemetry,
			opt.RuntimeHeapTelemetryDir,
		)
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }

func TestBuildCommandExplainFlagsWriteReports(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	outPath := filepath.Join(dir, "app")
	src := `func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 7
    for x in xs:
        return x
    return 0
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := runCLI(
		[]string{
			"build",
			"--target",
			"linux-x64",
			"--explain",
			"--emit-plir",
			"--emit-proof",
			"--emit-bounds-report",
			"--emit-alloc-report",
			"-o",
			outPath,
			srcPath,
		},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	for _, suffix := range []string{
		".plir.txt",
		".proof.json",
		".bounds.json",
		".alloc.json",
		".explain.txt",
	} {
		if _, err := os.Stat(outPath + suffix); err != nil {
			t.Fatalf("missing report %s: %v", outPath+suffix, err)
		}
	}
}

func TestBuildCommandWASMTargetWritesWasmModule(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	src := strings.Join([]string{
		"func main() -> Int\n",
		"uses io:\n",
		"    print(\"wasm hello\\n\")\n",
		"    return 0\n",
	}, "")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"wasm32-wasi", "wasm32-web"} {
		outPath := filepath.Join(t.TempDir(), target+".wasm")
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		code := runCLI(
			[]string{"build", "--target", target, "-o", outPath, srcPath},
			&stdout,
			&stderr,
		)
		if code != 0 {
			t.Fatalf("exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read output: %v", err)
		}
		if len(data) < 8 {
			t.Fatalf("wasm too short: %d bytes", len(data))
		}
		if !bytes.Equal(data[:4], []byte{0x00, 0x61, 0x73, 0x6d}) {
			t.Fatalf("missing wasm magic: % x", data[:4])
		}
		if !bytes.Equal(data[4:8], []byte{0x01, 0x00, 0x00, 0x00}) {
			t.Fatalf("unexpected wasm version header: % x", data[4:8])
		}
		if target == "wasm32-web" {
			loaderPath := strings.TrimSuffix(outPath, ".wasm") + ".mjs"
			loaderRaw, err := os.ReadFile(loaderPath)
			if err != nil {
				t.Fatalf("read web loader: %v", err)
			}
			loader := string(loaderRaw)
			if !strings.Contains(loader, "tetra_web_v0.4.0") ||
				!strings.Contains(loader, "tetra_main") {
				t.Fatalf("unexpected web loader content:\n%s", loader)
			}
		}
	}
}

func TestBuildCommandLinuxX32AutoRuntimeWritesSelfHostELF(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "time_x32.tetra")
	outPath := filepath.Join(dir, "time-x32")
	if err := os.WriteFile(srcPath, []byte(`
func main() -> Int
uses runtime:
    return core.time_now_ms()
`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := runCLI([]string{"build", "--target", "x32", "-o", outPath, srcPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read x32 output: %v", err)
	}
	if len(data) < 20 {
		t.Fatalf("x32 ELF too short: %d bytes", len(data))
	}
	if !bytes.Equal(data[:4], []byte{0x7f, 'E', 'L', 'F'}) {
		t.Fatalf("missing ELF magic: % x", data[:4])
	}
	if data[4] != 1 {
		t.Fatalf("x32 executable must use ELFCLASS32, got %d", data[4])
	}
	if got := uint16(data[18]) | uint16(data[19])<<8; got != 0x3e {
		t.Fatalf("x32 executable machine = %#x, want EM_X86_64", got)
	}
}

func TestBuildCommandUIWritesBackendSidecars(t *testing.T) {
	t.Parallel()
	src := `state CounterState:
    var count: Int = 0

view CounterView(state: CounterState):
    bind countValue: Int = state.count
    event click -> increment
    command increment:
        state.count = state.count + 1
    style width: Int = 320
    accessibility label: String = "Increment"

func main() -> Int:
    return 0
`

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "ui.tetra")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	wasmOut := filepath.Join(dir, "ui.wasm")
	if code := runCLI(
		[]string{"build", "--target", "wasm32-web", "-o", wasmOut, srcPath},
		&bytes.Buffer{},
		&bytes.Buffer{},
	); code != 0 {
		t.Fatalf("build wasm32-web exit code = %d", code)
	}
	for _, path := range []string{
		strings.TrimSuffix(wasmOut, ".wasm") + ".ui.json",
		strings.TrimSuffix(wasmOut, ".wasm") + ".ui.web.mjs",
		strings.TrimSuffix(wasmOut, ".wasm") + ".ui.html",
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected sidecar %s: %v", path, err)
		}
	}

	host, ok := hostTarget()
	if !ok {
		t.Skip("host target unsupported")
	}
	nativeOut := filepath.Join(dir, "ui-native")
	if host == "windows-x64" {
		nativeOut += ".exe"
	}
	if code := runCLI(
		[]string{"build", "--target", host, "-o", nativeOut, srcPath},
		&bytes.Buffer{},
		&bytes.Buffer{},
	); code != 0 {
		t.Fatalf("build host exit code = %d", code)
	}
	shellSidecar := strings.TrimSuffix(nativeOut, ".exe") + ".ui.shell.txt"
	if _, err := os.Stat(shellSidecar); err != nil {
		t.Fatalf("expected native sidecar %s: %v", shellSidecar, err)
	}
}

func TestBuildCommandWASMWebPackageOutputIsDeterministic(t *testing.T) {
	t.Parallel()
	src := `state CounterState:
    var count: Int = 0

view CounterView(state: CounterState):
    bind countValue: Int = state.count
    event click -> increment
    command increment:
        state.count = state.count + 1
    style width: Int = 320
    accessibility label: String = "Increment"

func main() -> Int:
    return 0
`

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "ui.tetra")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	buildDir := func(name string) string {
		outDir := filepath.Join(dir, name)
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatal(err)
		}
		outPath := filepath.Join(outDir, "app.wasm")
		var stderr bytes.Buffer
		if code := runCLI(
			[]string{"build", "--target", "wasm32-web", "-o", outPath, srcPath},
			&bytes.Buffer{},
			&stderr,
		); code != 0 {
			t.Fatalf("build %s exit code = %d stderr=%q", name, code, stderr.String())
		}
		return outDir
	}

	first := buildDir("first")
	second := buildDir("second")
	for _, name := range []string{
		"app.wasm",
		"app.mjs",
		"app.ui.json",
		"app.ui.web.mjs",
		"app.ui.html",
	} {
		a, err := os.ReadFile(filepath.Join(first, name))
		if err != nil {
			t.Fatalf("read first %s: %v", name, err)
		}
		b, err := os.ReadFile(filepath.Join(second, name))
		if err != nil {
			t.Fatalf("read second %s: %v", name, err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("wasm32-web package file %s is not deterministic", name)
		}
	}
}

func TestBuildCommandRejectsUnsupportedDiagnosticsMode(t *testing.T) {
	t.Parallel()
	if _, ok := hostTarget(); !ok {
		t.Skip("host target unsupported")
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(srcPath, []byte("func main() -> Int:\n    return 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	code := runCLI(
		[]string{
			"build",
			"--diagnostics=yaml",
			"--target",
			mustHostTarget(t),
			"-o",
			filepath.Join(dir, "app"),
			srcPath,
		},
		&bytes.Buffer{},
		&stderr,
	)
	if code != 2 {
		t.Fatalf("exit code = %d, stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "unsupported --diagnostics format") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestBuildCommandRejectsInvalidTarget(t *testing.T) {
	t.Parallel()
	var stderr bytes.Buffer
	code := runCLI(
		[]string{"build", "--target", "not-a-target", "examples/cli/flow/flow_hello.tetra"},
		&bytes.Buffer{},
		&stderr,
	)
	if code != 2 {
		t.Fatalf("exit code = %d, stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "unsupported target") ||
		!strings.Contains(
			stderr.String(),
			"supported targets: linux-x64, windows-x64, macos-x64, wasm32-wasi, wasm32-web",
		) ||
		!strings.Contains(stderr.String(), "build-only targets: linux-x86, linux-x32") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestBuildCommandJSONDiagnosticsForInvalidTarget(t *testing.T) {
	t.Parallel()
	diag := runCLIJSONDiagnostic(
		t,
		[]string{
			"build",
			"--diagnostics=json",
			"--target",
			"not-a-target",
			"examples/cli/flow/flow_hello.tetra",
		},
		2,
	)
	if diag.Code != "TETRA0001" || diag.Severity != "error" {
		t.Fatalf("diagnostic = %#v", diag)
	}
	for _, want := range []string{"unsupported target: not-a-target", (("supported targets: " +
		"linux-x64, windows-x64, macos-x64, ") +
		"wasm32-wasi, wasm32-web"), "build-only targets: linux-x86, linux-x32"} {
		if !strings.Contains(diag.Message, want) {
			t.Fatalf("diagnostic missing %q: %#v", want, diag)
		}
	}
	if !strings.Contains(diag.Hint, "tetra targets") {
		t.Fatalf("diagnostic hint = %q", diag.Hint)
	}
}

func TestBuildCommandJSONDiagnosticsForTooManyInputs(t *testing.T) {
	t.Parallel()
	diag := runCLIJSONDiagnostic(
		t,
		[]string{"build", "--diagnostics=json", "one.tetra", "two.tetra"},
		2,
	)
	if diag.Code != "TETRA0001" || diag.Message != "build accepts at most one input path" ||
		diag.Severity != "error" {
		t.Fatalf("diagnostic = %#v", diag)
	}
}

func TestBuildCommandUsesDefaultInput(t *testing.T) {
	t.Parallel()
	if _, ok := hostTarget(); !ok {
		t.Skip("host target unsupported")
	}
	dir := t.TempDir()
	src := []byte(`fun main(): i32 { return 0 }`)
	if err := os.WriteFile(filepath.Join(dir, "main.t4"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	invocation := newCLIInvocation(dir, cliDeps{})
	out := filepath.Join(dir, "app")

	var stdout bytes.Buffer
	code := invocation.run(
		[]string{"build", "--target", mustHostTarget(t), "-o", out},
		&stdout,
		&bytes.Buffer{},
	)
	if code != 0 {
		t.Fatalf("build exit code = %d, stdout=%q", code, stdout.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("expected build output %s: %v", out, err)
	}
}

func TestTodexSurfacePermission(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	project := filepath.Join("..", "..", "..", "compiler", "driver", "materialize",
		"testdata", "surface_window")
	for _, name := range []string{"Capsule.t4", "main.t4"} {
		data, err := os.ReadFile(filepath.Join(project, name))
		if err != nil {
			t.Fatal(err)
		}
		writeCLIProjectFile(t, dir, name, string(data))
	}
	cli := newCLIInvocation(dir, cliDeps{})
	out := filepath.Join(dir, "window.tdx")
	build := func() (int, string) {
		var stdout, stderr bytes.Buffer
		args := []string{"build", "--emit", "todex", "-o", out, dir}
		code := cli.run(args, &stdout, &stderr)
		return code, stderr.String()
	}
	if code, msg := build(); code != 0 {
		t.Fatalf("build exit %d: %s", code, msg)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := tsir.Open(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got := bundle.Program().Allow; got != tsir.IO|tsir.Surface {
		t.Fatalf("signed capability mask = %d", got)
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "Capsule.t4"))
	if err != nil {
		t.Fatal(err)
	}
	writeCLIProjectFile(t, dir, "Capsule.t4",
		strings.Replace(string(manifest), `permission "surface"`, "", 1))
	if code, msg := build(); code == 0 || !strings.Contains(msg, "missing from allow") {
		t.Fatalf("build without surface permission: exit %d: %s", code, msg)
	}
}

func TestBuildCommandDiscoversCapsuleT4ProjectEntry(t *testing.T) {
	t.Parallel()
	if _, ok := hostTarget(); !ok {
		t.Skip("host target unsupported")
	}
	dir := t.TempDir()
	writeCLIProjectFile(t, dir, "Capsule.t4", `capsule Demo:
    id "tetra://demo"
    version "0.1.0"
    entry "src/main.t4"
    sources:
        src
    targets:
        linux
`)
	writeCLIProjectFile(t, dir, "src/main.t4", "func main() -> Int:\n    return 0\n")

	invocation := newCLIInvocation(dir, cliDeps{})

	out := filepath.Join(dir, "app")
	var stdout, stderr bytes.Buffer
	args := []string{"build", "--target", mustHostTarget(t), "-o", out}
	code := invocation.run(args, &stdout, &stderr)
	if code != 0 {
		t.Fatalf(
			"build exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("expected build output %s: %v", out, err)
	}
}

func TestBuildAndRunCommandsAcceptExplicitProjectDirectory(t *testing.T) {
	t.Parallel()
	if _, ok := hostTarget(); !ok {
		t.Skip("host target unsupported")
	}
	dir := t.TempDir()
	writeCLIProjectFile(t, dir, "Capsule.t4", `capsule Demo:
    id "tetra://demo"
    version "0.1.0"
    entry "src/main.t4"
    sources:
        src
    targets:
        linux-x64
`)
	writeCLIProjectFile(t, dir, "src/main.t4", "func main() -> Int:\n    return 7\n")

	out := filepath.Join(dir, "demo")
	var stdout, stderr bytes.Buffer
	code := runCLI(
		[]string{"build", "--target", mustHostTarget(t), "-o", out, dir},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf(
			"build exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("expected build output %s: %v", out, err)
	}

	stdout.Reset()
	stderr.Reset()
	code = runCLI([]string{"run", "--target", mustHostTarget(t), dir}, &stdout, &stderr)
	if code != 7 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestBuildCheckRunCommandsAcceptExplicitProjectSourceFile(t *testing.T) {
	t.Parallel()
	if _, ok := hostTarget(); !ok {
		t.Skip("host target unsupported")
	}
	srcPath := filepath.Join(
		"..",
		"..",
		"..",
		"examples",
		"cli",
		"projects",
		"dogfood_cli",
		"src",
		"main.tetra",
	)
	if _, err := os.Stat(srcPath); err != nil {
		t.Fatalf("missing dogfood source %s: %v", srcPath, err)
	}

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"check", srcPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf(
			"check exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}

	out := filepath.Join(t.TempDir(), "dogfood-cli")
	stdout.Reset()
	stderr.Reset()
	code = runCLI(
		[]string{"build", "--target", mustHostTarget(t), "-o", out, srcPath},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf(
			"build exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("expected build output %s: %v", out, err)
	}

	stdout.Reset()
	stderr.Reset()
	code = runCLI([]string{"run", "--target", mustHostTarget(t), srcPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "tetra dogfood cli: ok") {
		t.Fatalf("run stdout = %q", stdout.String())
	}
}

func TestBuildCommandUsesCapsuleInterfaceAndObjectArtifacts(t *testing.T) {
	t.Parallel()
	target := mustHostTarget(t)
	dir := t.TempDir()
	libSrc := filepath.Join(dir, "Math", "src", "math", "core.t4")
	writeCLIProjectFile(
		t,
		dir,
		"Math/src/math/core.t4",
		"module math.core\nfunc add(a: Int, b: Int) -> Int:\n    return a + b\n",
	)
	iface, err := compiler.GenerateInterfaceFile(libSrc)
	if err != nil {
		t.Fatalf("GenerateInterfaceFile: %v", err)
	}
	writeCLIProjectFile(t, dir, "App/interfaces/math/core.t4i", string(iface))
	objPath := filepath.Join(dir, "App", "artifacts", "math-core.tobj")
	if err := os.MkdirAll(filepath.Dir(objPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		libSrc,
		objPath,
		target,
		compiler.BuildOptions{Jobs: 1, Emit: compiler.EmitLibrary},
	); err != nil {
		t.Fatalf("emit math library: %v", err)
	}
	writeCLIProjectFile(t, dir, "App/Capsule.t4", fmt.Sprintf(`capsule App:
    id "tetra://app"
    version "0.1.0"
    entry "src/app/main.t4"
    sources:
        src
    targets:
        %s
    artifacts:
        interface interfaces/math/core.t4i
        object artifacts/math-core.tobj
`, target))
	writeCLIProjectFile(
		t,
		dir,
		"App/src/app/main.t4",
		"module app.main\nimport math.core as math\nfunc main() -> Int:\n    return math.add(40, 2)\n",
	)

	invocation := newCLIInvocation(filepath.Join(dir, "App"), cliDeps{})

	out := filepath.Join(dir, "App", "app")
	var stdout, stderr bytes.Buffer
	code := invocation.run([]string{"build", "--target", target, "-o", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf(
			"build exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("expected build output %s: %v", out, err)
	}
}

func TestBuildCommandArtifactsAutoRepairsStaleObject(t *testing.T) {
	t.Parallel()
	target := mustHostTarget(t)
	dir := t.TempDir()
	appRoot := writeArtifactBuildFixture(t, dir, target)
	lockPath := filepath.Join(appRoot, "Tetra.lock")
	var stdout, stderr bytes.Buffer
	code := runCLI(
		[]string{
			"eco",
			"artifacts",
			"build",
			"--target",
			target,
			"--lock",
			lockPath,
			filepath.Join(appRoot, "Capsule.t4"),
		},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf(
			"eco artifacts build exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	writeCLIProjectFile(
		t,
		dir,
		"Math/src/math/core.t4",
		"module math.core\nfunc add(a: Int, b: Int) -> Int:\n    return a + b + 1\n",
	)

	invocation := newCLIInvocation(appRoot, cliDeps{})

	stdout.Reset()
	stderr.Reset()
	out := filepath.Join(appRoot, "app")
	code = invocation.run(
		[]string{"build", "--artifacts=auto", "--target", target, "-o", out},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf(
			"build --artifacts=auto exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("expected build output %s: %v", out, err)
	}
	if !strings.Contains(stdout.String(), "Artifacts repaired") {
		t.Fatalf("stdout = %q, want repair message", stdout.String())
	}
}

func TestBuildCommandWASMProjectLockDoesNotRequireNativeArtifacts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	appRoot := writeArtifactBuildFixture(t, dir, "wasm32-wasi")
	lockPath := filepath.Join(appRoot, "Tetra.lock")

	var stdout, stderr bytes.Buffer
	code := runCLI(
		[]string{"eco", "verify", "--lock", lockPath, filepath.Join(appRoot, "Capsule.t4")},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf(
			"eco verify exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}

	invocation := newCLIInvocation(appRoot, cliDeps{})

	stdout.Reset()
	stderr.Reset()
	code = invocation.run([]string{"build"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf(
			"build exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if _, err := os.Stat(filepath.Join(appRoot, "app.wasm")); err != nil {
		t.Fatalf("expected wasm build output: %v", err)
	}
}

func TestBuildCommandUsesCapsuleDefaultTarget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeCLIProjectFile(t, dir, "Capsule.t4", `capsule Demo:
    id "tetra://demo"
    version "0.1.0"
    entry "src/main.t4"
    sources:
        src
    targets:
        wasm32-wasi
`)
	writeCLIProjectFile(t, dir, "src/main.t4", "func main() -> Int:\n    return 0\n")

	invocation := newCLIInvocation(dir, cliDeps{})

	var stdout, stderr bytes.Buffer
	code := invocation.run([]string{"build"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf(
			"build exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if _, err := os.Stat(filepath.Join(dir, "app.wasm")); err != nil {
		t.Fatalf("expected wasm default build output: %v", err)
	}
}

func TestBuildCommandAllTargetsBuildsCapsuleTargets(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeCLIProjectFile(t, dir, "Capsule.t4", `capsule Demo:
    id "tetra://demo"
    version "0.1.0"
    entry "src/main.t4"
    sources:
        src
    targets:
        linux
        wasm32-wasi
`)
	writeCLIProjectFile(t, dir, "src/main.t4", "func main() -> Int:\n    return 0\n")

	invocation := newCLIInvocation(dir, cliDeps{})

	var stdout, stderr bytes.Buffer
	code := invocation.run([]string{"build", "--all-targets"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf(
			"build --all-targets exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	for _, rel := range []string{"app-linux-x64", "app-wasm32-wasi.wasm"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Fatalf("expected %s: %v", rel, err)
		}
	}
}

func TestBuildCommandJSONDiagnostics(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "bad.tetra")
	if err := os.WriteFile(
		srcPath,
		[]byte("func main() -> Int:\n    print(\"x\")\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	diag := runCLIJSONDiagnostic(
		t,
		[]string{
			"build",
			"--diagnostics=json",
			"--target",
			mustHostTarget(t),
			"-o",
			filepath.Join(dir, "app"),
			srcPath,
		},
		1,
	)
	if diag.Message == "" || diag.Severity != "error" {
		t.Fatalf("diagnostic = %#v", diag)
	}
}

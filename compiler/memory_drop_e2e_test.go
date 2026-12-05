package compiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/testkit"
)

const linuxX64OwnerTokenRelaySource = `
func pass(value: consume []u8) -> []u8:
    return value

func relay(value: consume []u8) -> []u8:
    let marker: Int = 7
    return pass(value)

func main() -> Int
uses alloc, mem:
    let original: []u8 = core.make_u8(1)
    let returned: []u8 = relay(original)
    return 0
`

func TestLinuxX64OwnedSliceSelfConsumeReturnTransportsHiddenOwnerToken(
	t *testing.T,
) {
	t.Parallel()
	checked := nativeOwnerTokenRelayObjectForTest(t)
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.owner-token-adapter-refusal")
	defer op.Finish(gateErr)
	macState, err := buildMemoryStateForTarget(checked, "macos-x64")
	if err != nil {
		t.Fatalf("macos memory pipeline: %v", err)
	}
	macResult, err := lowerMemoryStateForBuild(
		checked,
		macState,
		"macos-x64",
		BuildOptions{Jobs: 1, PhysicalOwnerTokenABI: true},
		nil,
	)
	if err == nil || macResult != nil || !strings.Contains(
		err.Error(),
		`target "macos-x64" has no physical adapter for hidden Memory or owner-token CallABI v3`,
	) {
		t.Fatalf("macos CallABI v3 adapter rejection = result %#v, error %v", macResult, err)
	}
}

func nativeOwnerTokenRelayObjectForTest(t *testing.T) *CheckedProgram {
	t.Helper()
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.owner-token-relay-object")
	defer op.Finish(gateErr)
	program, err := Parse([]byte(linuxX64OwnerTokenRelaySource))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if _, err := BuildPLIR(checked); err != nil {
		t.Fatalf("BuildPLIR after successful Check: %v", err)
	}
	state, err := buildMemoryStateForTarget(checked, "linux-x64")
	if err != nil {
		t.Fatalf("memory pipeline plan after successful Check: %v", err)
	}
	result, err := lowerMemoryStateForBuild(
		checked,
		state,
		"linux-x64",
		BuildOptions{Jobs: 1, PhysicalOwnerTokenABI: true},
		nil,
	)
	if err != nil {
		t.Fatalf("lower with physical hidden-owner-token ABI: %v", err)
	}
	if result == nil || result.Program == nil {
		t.Fatal("lower with physical hidden-owner-token ABI returned no IR program")
	}
	for _, name := range []string{"pass", "relay"} {
		fn := findIRFuncForMemoryTest(t, result.Program.Funcs, name)
		if fn.ParamSlots != 5 || fn.ReturnSlots != 3 {
			t.Fatalf(
				"%s physical ABI = %d params -> %d returns, want 5 -> 3",
				name,
				fn.ParamSlots,
				fn.ReturnSlots,
			)
		}
		if fn.CallABIDigest == "" || !fn.RequiresCallABIDigest {
			t.Fatalf("%s has no authenticated physical call ABI: %#v", name, fn)
		}
		if !fn.RequiresMemDomain || fn.MemoryDomainLocal != 0 ||
			fn.AllocatorAuthorityLocal != 1 || fn.SourceValueBaseLocal != 2 {
			t.Fatalf("%s has no authenticated hidden Memory pair", name)
		}
		if fn.CallABIDigest == callabi.LinuxX64CallABISchemaV2 {
			t.Fatalf("%s stored schema instead of call ABI digest", name)
		}
	}
	relay := findIRFuncForMemoryTest(t, result.Program.Funcs, "relay")
	if relay.LocalSlots < 6 {
		t.Fatalf("relay local frame did not shift past hidden token: %#v", relay)
	}
	assertPhysicalOwnerTokenCallForMemoryTest(t, relay, "pass")
	assertHiddenParamTokenIsNotOverwrittenForMemoryTest(
		t,
		findIRFuncForMemoryTest(t, result.Program.Funcs, "pass"),
		4,
	)
	assertCallResultTokenRelayedForMemoryTest(t, relay, "pass", 4)
	mainFn := findIRFuncForMemoryTest(t, result.Program.Funcs, "main")
	assertPhysicalOwnerTokenCallForMemoryTest(t, mainFn, "relay")

	obj, err := CodegenObjectLinuxX64(result.Program.Funcs)
	if err != nil {
		t.Fatalf("CodegenObjectLinuxX64: %v", err)
	}
	for _, name := range []string{"pass", "relay"} {
		found := false
		for _, symbol := range obj.Symbols {
			if symbol.Name != name {
				continue
			}
			found = true
			if !symbol.HasCallABIDigest || symbol.CallABIDigestString() == "" {
				t.Fatalf("TOBJ symbol %s has no call ABI digest: %#v", name, symbol)
			}
		}
		if !found {
			t.Fatalf("TOBJ has no symbol %q", name)
		}
	}
	return checked
}

func TestLinuxX64OwnedSliceOwnerTokenRelayRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "owner_token_relay.tetra")
	outputPath := filepath.Join(dir, "owner_token_relay")
	if err := os.WriteFile(sourcePath, []byte(linuxX64OwnerTokenRelaySource), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, PhysicalOwnerTokenABI: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native owner-token relay: %v\n%s", err, output)
	}
}

func TestLinuxX64MemoryRuntimeV2OwnedSliceRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "memory_runtime_v2_owned_slice.tetra")
	outputPath := filepath.Join(dir, "memory_runtime_v2_owned_slice")
	source := []byte(`
func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(4097)
    bytes[0] = 7
    bytes[4096] = 9
    drop(bytes)
    return 0
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native memory runtime v2 owned slice: %v\n%s", err, output)
	}
}

func TestLinuxX64MemoryRuntimeV2AllocationBoundariesRunNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "memory_runtime_v2_boundaries.tetra")
	outputPath := filepath.Join(dir, "memory_runtime_v2_boundaries")
	source := []byte(`
func main() -> Int
uses alloc, mem:
    let a0: []u8 = core.make_u8(0)
    drop(a0)
    let a1: []u8 = core.make_u8(1)
    drop(a1)
    let a16: []u8 = core.make_u8(16)
    drop(a16)
    let a17: []u8 = core.make_u8(17)
    drop(a17)
    let a4096: []u8 = core.make_u8(4096)
    drop(a4096)
    let a4097: []u8 = core.make_u8(4097)
    drop(a4097)
    let a32768: []u8 = core.make_u8(32768)
    drop(a32768)
    let a32769: []u8 = core.make_u8(32769)
    drop(a32769)
    return 0
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native memory runtime v2 boundaries: %v\n%s", err, output)
	}
}

func TestLinuxX64MemoryRuntimeV2OwnedSliceKindsRunNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "memory_runtime_v2_slice_kinds.tetra")
	outputPath := filepath.Join(dir, "memory_runtime_v2_slice_kinds")
	source := []byte(`
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(17)
    let words: []u16 = core.make_u16(17)
    let ints: []i32 = core.make_i32(17)
    let bools: []bool = core.make_bool(17)
    drop(bools)
    drop(ints)
    drop(words)
    drop(bytes)
    return 0
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native memory runtime v2 slice kinds: %v\n%s", err, output)
	}
}

func TestLinuxX64MemoryRuntimeV2OwnedSliceCopiesRunNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "memory_runtime_v2_slice_copies.tetra")
	outputPath := filepath.Join(dir, "memory_runtime_v2_slice_copies")
	source := []byte(`
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(17)
    let words: []u16 = core.make_u16(17)
    let ints: []i32 = core.make_i32(17)
    let bools: []bool = core.make_bool(17)
    let bytes_copy: []u8 = core.slice_copy_u8(bytes)
    let words_copy: []u16 = core.slice_copy_u16(words)
    let ints_copy: []i32 = core.slice_copy_i32(ints)
    let bools_copy: []bool = core.slice_copy_bool(bools)
    drop(bools_copy)
    drop(ints_copy)
    drop(words_copy)
    drop(bytes_copy)
    drop(bools)
    drop(ints)
    drop(words)
    drop(bytes)
    return 0
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native memory runtime v2 slice copies: %v\n%s", err, output)
	}
}

func TestLinuxX64MemoryRuntimeV2AutomaticCleanupRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "memory_runtime_v2_cleanup.tetra")
	outputPath := filepath.Join(dir, "memory_runtime_v2_cleanup")
	source := []byte(`
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4097)
    return bytes.len - 4097
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native memory runtime v2 automatic cleanup: %v\n%s", err, output)
	}
}

func TestLinuxX64MemoryRuntimeV2ZeroAllocationBinaryStaysProviderFree(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "memory_runtime_v2_zero.tetra")
	defaultPath := filepath.Join(dir, "memory_runtime_v2_zero_default")
	v2Path := filepath.Join(dir, "memory_runtime_v2_zero_v2")
	if err := os.WriteFile(
		sourcePath,
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		defaultPath,
		"linux-x64",
		BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("default BuildFileWithStatsOpt: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		v2Path,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("v2 BuildFileWithStatsOpt: %v", err)
	}
	defaultBinary, err := os.ReadFile(defaultPath)
	if err != nil {
		t.Fatalf("read default binary: %v", err)
	}
	v2Binary, err := os.ReadFile(v2Path)
	if err != nil {
		t.Fatalf("read v2 binary: %v", err)
	}
	if string(defaultBinary) != string(v2Binary) {
		t.Fatalf(
			"zero-allocation v2 binary differs from provider-free default: %d vs %d bytes",
			len(v2Binary),
			len(defaultBinary),
		)
	}
}

func TestLinuxX64MemoryRuntimeV2OwnerTokenRelayRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "memory_runtime_v2_relay.tetra")
	outputPath := filepath.Join(dir, "memory_runtime_v2_relay")
	if err := os.WriteFile(
		sourcePath,
		[]byte(linuxX64OwnerTokenRelaySource),
		0o644,
	); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native memory runtime v2 token relay: %v\n%s", err, output)
	}
}

func TestLinuxX64MemoryRuntimeV2OwnedSliceObjectUsesOnlyV2MemoryRelocations(
	t *testing.T,
) {
	t.Parallel()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "memory_runtime_v2_relocs.tetra")
	objectPath := filepath.Join(dir, "memory_runtime_v2_relocs.tobj")
	if err := os.WriteFile(sourcePath, []byte(`
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(17)
    drop(bytes)
    return 0
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		objectPath,
		"linux-x64",
		BuildOptions{Jobs: 1, Emit: EmitObject, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	object, err := ReadObject(objectPath)
	if err != nil {
		t.Fatalf("ReadObject: %v", err)
	}
	seen := map[string]bool{}
	for _, reloc := range object.Relocs {
		seen[reloc.Name] = true
	}
	for _, name := range []string{
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		if !seen[name] {
			t.Fatalf("owned slice object lacks %s relocation: %#v", name, seen)
		}
	}
	for _, name := range []string{
		runtimeabi.MemoryBackendReserveSymbol,
		runtimeabi.MemoryBackendCommitSymbol,
		runtimeabi.MemoryBackendReleaseSymbol,
	} {
		if seen[name] {
			t.Fatalf("owned slice object retained legacy %s relocation", name)
		}
	}
}

func TestLinuxX64MemoryRuntimeV2OwnedSliceOverwriteRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "memory_runtime_v2_overwrite.tetra")
	outputPath := filepath.Join(dir, "memory_runtime_v2_overwrite")
	if err := os.WriteFile(sourcePath, []byte(`
func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(4097)
    bytes = core.make_u8(17)
    let replacement: []u8 = core.make_u8(33)
    bytes = replacement
    drop(bytes)
    return 0
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native memory runtime v2 overwrite: %v\n%s", err, output)
	}
}

func TestMemoryRuntimeV2BuildOptionsFailClosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(
		sourcePath,
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatalf("write source: %v", err)
	}
	tests := []struct {
		name    string
		target  string
		options BuildOptions
		want    string
	}{
		{
			name:    "non-linux-x64 target",
			target:  "wasm32-wasi",
			options: BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			want:    "memory runtime v2 requires linux-x64, got wasm32-wasi",
		},
		{
			name:   "legacy lowering conflict",
			target: "linux-x64",
			options: BuildOptions{
				Jobs:                   1,
				MemoryRuntimeV2:        true,
				OwnedAllocDropLowering: true,
			},
			want: "memory runtime v2 conflicts with legacy OwnedAllocDropLowering",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outputPath := filepath.Join(dir, test.name+".out")
			_, err := BuildFileWithStatsOpt(
				sourcePath,
				outputPath,
				test.target,
				test.options,
			)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("BuildFileWithStatsOpt error = %v, want %q", err, test.want)
			}
			if _, statErr := os.Stat(outputPath); !os.IsNotExist(statErr) {
				t.Fatalf("rejected build wrote output: %v", statErr)
			}
		})
	}
}

func TestLinuxX64MemoryRuntimeV2TaskLifecycleUsesProcessOwnerBinding(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "task_memory_runtime_v2.tetra")
	outputPath := filepath.Join(dir, "task_memory_runtime_v2")
	if err := os.WriteFile(sourcePath, []byte(`
func worker() -> Int:
    return 42

func main() -> Int
uses alloc, mem, runtime:
    let bytes: []u8 = core.make_u8(17)
    let task: task.i32 = core.task_spawn_i32("worker")
    let value: Int = core.task_join_i32(task)
    drop(bytes)
    return value - 42
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt task lifecycle: %v", err)
	}
	stdout, exitCode := testkit.RunBinary(t, outputPath)
	if stdout != "" || exitCode != 0 {
		t.Fatalf("task lifecycle stdout/exit = %q/%d, want empty/0", stdout, exitCode)
	}
}

func TestLinuxX64MemoryRuntimeV2TaskWorkerMemoryEffectFailsClosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "task_worker_memory_runtime_v2.tetra")
	outputPath := filepath.Join(dir, "task_worker_memory_runtime_v2")
	if err := os.WriteFile(sourcePath, []byte(`
func worker() -> Int
uses mem:
    return 42

func main() -> Int
uses alloc, mem, runtime:
    let bytes: []u8 = core.make_u8(17)
    let task: task.i32 = core.task_spawn_i32("worker")
    let value: Int = core.task_join_i32(task)
    drop(bytes)
    return value - 42
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	)
	const want = "uses effect 'mem' and cannot cross task boundary"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("BuildFileWithStatsOpt error = %v, want %q", err, want)
	}
	if _, statErr := os.Stat(outputPath); !os.IsNotExist(statErr) {
		t.Fatalf("rejected task-worker build wrote output: %v", statErr)
	}
}

func findIRFuncForMemoryTest(t *testing.T, funcs []ir.IRFunc, name string) ir.IRFunc {
	t.Helper()
	for _, fn := range funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("missing IR function %q", name)
	return ir.IRFunc{}
}

func assertPhysicalOwnerTokenCallForMemoryTest(
	t *testing.T,
	fn ir.IRFunc,
	target string,
) {
	t.Helper()
	for _, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != target {
			continue
		}
		if instr.ArgSlots != 5 || instr.RetSlots != 3 || !instr.RequiresMemDomain {
			t.Fatalf(
				"%s call to %s physical ABI = %d args -> %d returns, want 5 -> 3",
				fn.Name,
				target,
				instr.ArgSlots,
				instr.RetSlots,
			)
		}
		return
	}
	t.Fatalf("%s has no call to %s", fn.Name, target)
}

func assertHiddenParamTokenIsNotOverwrittenForMemoryTest(
	t *testing.T,
	fn ir.IRFunc,
	tokenLocal int,
) {
	t.Helper()
	loaded := false
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRStoreLocal && instr.Local == tokenLocal {
			t.Fatalf(
				"%s overwrites hidden owner-token parameter local %d at ir.%d: %#v",
				fn.Name,
				tokenLocal,
				index,
				fn.Instrs,
			)
		}
		if instr.Kind == ir.IRLoadLocal && instr.Local == tokenLocal {
			loaded = true
		}
	}
	if !loaded {
		t.Fatalf("%s never relays hidden owner-token parameter local %d", fn.Name, tokenLocal)
	}
}

func assertCallResultTokenRelayedForMemoryTest(
	t *testing.T,
	fn ir.IRFunc,
	target string,
	consumedTokenLocal int,
) {
	t.Helper()
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != target {
			continue
		}
		if index+1 >= len(fn.Instrs) || fn.Instrs[index+1].Kind != ir.IRStoreLocal {
			t.Fatalf("%s does not capture %s result token immediately", fn.Name, target)
		}
		captured := fn.Instrs[index+1].Local
		if captured == consumedTokenLocal {
			t.Fatalf("%s reused consumed input token local %d", fn.Name, captured)
		}
		for _, later := range fn.Instrs[index+2:] {
			if later.Kind == ir.IRLoadLocal && later.Local == captured {
				return
			}
		}
		t.Fatalf("%s never returns captured result token local %d", fn.Name, captured)
	}
	t.Fatalf("%s has no call to %s", fn.Name, target)
}

func TestLinuxX64ScopedIslandFinalizersRunExactlyOnce(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	tests := []struct {
		name       string
		src        string
		autoNative bool

		autoRefusal string
	}{
		{
			name:       "drop with live slice",
			autoNative: true,
			src: `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
    return 0
`,
		},
		{
			name:       "explicit drop path",
			autoNative: true,
			src: `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        unsafe:
            drop(isl)
    return 0
`,
		},
		{
			name:       "aggregate slice leaf cleanup",
			autoNative: true,
			src: `
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        drop(isl)
    return 0
`,
		},
		{
			name:       "implicit optional slice payload cleanup",
			autoNative: true,
			src: `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: []u8? = bytes
        drop(isl)
    return 0
`,
		},
		{
			name:       "if-let payload alias cleanup",
			autoNative: true,
			src: `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: []u8? = bytes
        if let view = maybe:
            let alias: []u8 = view
            drop(isl)
            return 0
        drop(isl)
    return 0
`,
		},
		{
			name:       "enum slice payload cleanup",
			autoNative: true,
			src: `
enum MaybeBytes:
    case some([]u8)
    case empty

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: MaybeBytes = MaybeBytes.some(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name:       "enum match payload alias cleanup",
			autoNative: true,
			src: `
enum MaybeBytes:
    case some([]u8)
    case empty

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: MaybeBytes = MaybeBytes.some(bytes)
        match maybe:
            case MaybeBytes.some(view):
                let alias: []u8 = view
                drop(isl)
                return 0
            case MaybeBytes.empty:
                drop(isl)
                return 0
`,
		},
		{
			autoRefusal: "lower: canonical release lowering main unsupported " +
				"release lifecycle unsupported: control flow",

			name: "match expression result cleanup",
			src: `
enum Choice:
    case first
    case second

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let chosen: []u8 = match Choice.first:
        case Choice.first:
            bytes
        case Choice.second:
            bytes
        drop(isl)
    return 0
`,
		},
		{
			name:       "nested field match expression cleanup",
			autoNative: true,
			src: `
enum Choice:
    case first
    case second

struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let initial: []u8 = make_u8(1)
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        var box: Box = Box(bytes: initial.borrow())
        box.bytes = match Choice.first:
        case Choice.first:
            bytes
        case Choice.second:
            bytes
        drop(isl)
    return 0
`,
		},
		{
			name: "catch expression result cleanup",
			src: `
enum ReadError:
    case failed

func choose(xs: borrow []u8, fail: Bool) -> borrow []u8 throws ReadError:
    if fail:
        throw ReadError.failed
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let chosen: []u8 = catch choose(bytes, false):
        case ReadError.failed:
            bytes
        drop(isl)
    return 0
`,
		},
		{
			name:       "implicit optional aggregate payload cleanup",
			autoNative: true,
			src: `
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let maybe: Box? = box
        drop(isl)
    return 0
`,
		},
		{
			name:       "direct implicit optional aggregate payload cleanup",
			autoNative: true,
			src: `
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: Box? = Box(bytes: bytes)
        drop(isl)
    return 0
`,
		},
		{
			name:       "aggregate field owner rebind cleanup",
			autoNative: true,
			src: `
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        var box: Box = Box(bytes: first_bytes)
        box.bytes = second_bytes
        drop(second)
        drop(first)
    return 0
`,
		},
		{
			name:       "borrowed return alias cleanup",
			autoNative: true,
			src: `
func view(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let alias: []u8 = view(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name:       "function-valued borrowed return alias cleanup",
			autoNative: true,
			src: `
func view(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let cb: fn(borrow []u8) -> borrow []u8 = view
        let alias: []u8 = cb(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name:       "struct borrowed return leaf cleanup",
			autoNative: true,
			src: `
struct Box:
    bytes: []u8

func wrap(xs: borrow []u8) -> borrow Box:
    return Box(bytes: xs.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = wrap(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name:       "aggregate argument borrowed return cleanup",
			autoNative: true,
			src: `
struct Box:
    bytes: []u8

func identity(box: borrow Box) -> borrow Box:
    return box

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let result: Box = identity(box)
        drop(isl)
    return 0
`,
		},
		{
			name:       "function value aggregate argument borrowed return cleanup",
			autoNative: true,
			src: `
struct Box:
    bytes: []u8

func view(box: borrow Box) -> borrow []u8:
    return box.bytes.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let cb: fn(borrow Box) -> borrow []u8 = view
        let alias: []u8 = cb(box)
        drop(isl)
    return 0
`,
		},
		{
			name: "function value aggregate borrowed return cleanup",
			src: `
struct Box:
    bytes: []u8

func identity(box: borrow Box) -> borrow Box:
    return box

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let cb: fn(borrow Box) -> borrow Box = identity
        let result: Box = cb(box)
        drop(isl)
    return 0
`,
		},
		{
			name:       "multi leaf borrowed return sibling precision",
			autoNative: true,
			src: `
struct Pair:
    left: []u8
    right: []u8

func pair(first: borrow []u8, second: borrow []u8) -> borrow Pair:
    return Pair(left: first.borrow(), right: second.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let result: Pair = pair(first_bytes, second_bytes)
        drop(first)
        let value: Int = result.right[0]
        drop(second)
        return value
`,
		},
		{
			name:       "borrowed aggregate return source leaf reorder",
			autoNative: true,
			src: `
struct Pair:
    left: []u8
    right: []u8

func swap(pair: borrow Pair) -> borrow Pair:
    return Pair(left: pair.right.borrow(), right: pair.left.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let pair: Pair = Pair(left: first_bytes, right: second_bytes)
        let result: Pair = swap(pair)
        drop(first)
        let value: Int = result.left[0]
        drop(second)
        return value
`,
		},
		{
			name: "borrowed enum return owner token follows active case",
			src: `
enum Choice:
    case first([]u8)
    case second([]u8)

func choose(
    flag: Bool,
    first: borrow []u8,
    second: borrow []u8
) -> borrow Choice:
    if flag:
        return Choice.first(first.borrow())
    return Choice.second(second.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let result: Choice = choose(false, first_bytes, second_bytes)
        drop(first)
        match result:
            case Choice.first(unused):
                drop(second)
                return 1
            case Choice.second(view):
                let value: Int = view.len - 1
                drop(second)
                return value
    return 2
`,
		},
		{
			name: "enum borrowed return payload cleanup",
			src: `
enum MaybeBytes:
    case some([]u8)
    case empty

func wrap(xs: borrow []u8) -> borrow MaybeBytes:
    return MaybeBytes.some(xs.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: MaybeBytes = wrap(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name: "optional aggregate borrowed return cleanup",
			src: `
struct Box:
    bytes: []u8

func maybe(xs: borrow []u8) -> borrow Box?:
    return Box(bytes: xs.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let value: Box? = maybe(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name: "optional borrowed return nonzero parameter cleanup",
			src: `
func maybe(dummy: borrow []u8, xs: borrow []u8) -> borrow []u8?:
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let value: []u8? = maybe(first_bytes, second_bytes)
        drop(second)
        drop(first)
    return 0
`,
		},
		{
			name: "inout whole aggregate sibling precision",
			src: `
struct Pair:
    left: []u8
    right: []u8

func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0

func main() -> Int
uses alloc, capability, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let src: Pair = Pair(left: first_bytes, right: second_bytes)
        let initial_left: []u8 = make_u8(1)
        let initial_right: []u8 = make_u8(1)
        let raw_mem: cap.mem = core.cap_mem()
        let raw_left: []u8 = core.raw_slice_u8_from_parts(
            initial_left.ptr, initial_left.len, raw_mem
        )
        let raw_right: []u8 = core.raw_slice_u8_from_parts(
            initial_right.ptr, initial_right.len, raw_mem
        )
        var out: Pair = Pair(left: raw_left, right: raw_right)
        move(src, out)
        drop(first)
        let value: Int = out.right[0]
        drop(second)
        return value
`,
		},
		{
			name:       "simultaneous inout slice owner swap cleanup",
			autoNative: true,
			src: `
func swap(left: inout []u8, right: inout []u8) -> Int:
    let temporary: []u8 = left
    left = right
    right = temporary
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        var left: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        var right: []u8 = core.island_make_u8(second, 1)
        swap(left, right)
        drop(first)
        drop(second)
    return 0
`,
		},
		{
			name:       "consume island helper invalidates dependent slice",
			autoNative: true,
			src: `
func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        dispose(isl)
    return 0
`,
		},
		{
			name: "function value consume island invalidates dependent slice",
			src: `
func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let cb: fn(consume island) -> Int = dispose
        cb(isl)
    return 0
`,
		},
		{
			name:       "derived slice cleanup",
			autoNative: true,
			src: `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 2)
        let view: []u8 = bytes.window(0, 1)
        drop(isl)
    return 0
`,
		},
		{
			name:       "branch-sensitive slice owner cleanup",
			autoNative: true,
			src: `
func cleanup(flag: Bool) -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        var alias: []u8 = first_bytes
        if flag:
            alias = second_bytes
        drop(second)
        drop(first)
        return 0

func main() -> Int
uses alloc, islands, mem:
    return cleanup(false) + cleanup(true)
`,
		},
		{
			autoRefusal: "lower: canonical release lowering main unsupported " +
				"non-leaf assignment release",

			name: "slice owner survives island handle rebind",
			src: `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var owner: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(owner, 1)
        let old: island = owner
        owner = core.island_new(16)
        drop(owner)
        let result: Int = bytes.len
        drop(old)
        return result - 1
`,
		},
		{
			name:       "reachable deferred drop",
			autoNative: true,
			src: `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        if true:
            defer:
                drop(isl)
    return 0
`,
		},
		{
			name:       "unreachable deferred drop",
			autoNative: true,
			src: `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        if false:
            defer:
                drop(isl)
    return 0
`,
		},
		{
			name:       "deferred drop before early return",
			autoNative: true,
			src: `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        defer:
            drop(isl)
        return 0
    return 1
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, lowered := checkAndLowerIslandSourceForTest(t, tc.src)
			requireLoweredIslandInstrKinds(
				t,
				lowered,
				ir.IRIslandNew,
				ir.IRIslandFree,
			)
			if tc.autoNative {
				requireIslandAutoNativeV2(t, tc.src,
					BuildOptions{Jobs: 1, IslandsDebug: true}, 0, "")
				return
			}
			if tc.autoRefusal != "" {
				requireIslandAutoRefusalV2(t, tc.src,
					BuildOptions{Jobs: 1, IslandsDebug: true}, tc.autoRefusal)
				return
			}
			requireIslandPhysicalBindingDiagnostic(
				t,
				tc.src,
				BuildOptions{Jobs: 1, IslandsDebug: true},
			)
		})
	}
}

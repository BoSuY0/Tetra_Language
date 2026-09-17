package compiler

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	loopProbeAllocateCount = iota
	loopProbeBeginCount
	loopProbeFinishCount
	loopProbeReuseCount
	loopProbeLastFinishedPointer
)

// The probes call the unchanged native provider. Only the source object's
// three call relocations are redirected to test-only, compiler-generated IR
// wrappers. This observes executed operations without a production test hook.
func TestLinuxX64LoopLocalOwnedLifecycleCountsAndReuse(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range []struct {
		name       string
		iterations int
		wantCount  int
		wantReuse  int
		wantExit   int
	}{
		{"zero-iterations", 0, 0, 0, 0},
		{"repeated-reuse", 128, 128, 127, 0},
		{"reject-wrong-count", 128, 129, 127, 21},
		{"reject-wrong-reuse", 128, 128, 126, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := buildLoopLifecycleProbeForTest(t, tc.iterations, tc.wantCount, tc.wantReuse)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, path).CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("native lifecycle probe timed out: %v; output=%q", ctx.Err(), output)
			}
			exitCode := 0
			if err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatalf("run native lifecycle probe: %v; output=%q", err, output)
				}
				exitCode = exit.ExitCode()
			}
			if exitCode != tc.wantExit {
				t.Fatalf("native lifecycle probe exit=%d, want %d; output=%q",
					exitCode, tc.wantExit, output)
			}
		})
	}
}

func buildLoopLifecycleProbeForTest(t *testing.T, iterations, wantCount, wantReuse int) string {
	t.Helper()
	source := fmt.Sprintf(`
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let bytes: []u8 = core.make_u8(16)
        drop(bytes)
        index = index + 1
    return index - %d
`, iterations, iterations)
	parsed, err := Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	opt := BuildOptions{Jobs: 1, MemoryRuntimeV2: true}
	state, err := buildMemoryStateForTarget(checked, "linux-x64", opt)
	if err != nil {
		t.Fatal(err)
	}
	lowered, err := lowerMemoryStateForBuild(checked, state, "linux-x64", opt, nil)
	if err != nil {
		t.Fatal(err)
	}
	userObject, err := CodegenObjectLinuxX64(lowered.Program.Funcs)
	if err != nil {
		t.Fatal(err)
	}
	userObject.Module = "loop-probe-source"
	wrappers := []struct {
		provider string
		name     string
		args     int
		counter  int
	}{
		{runtimeabi.MemoryRuntimeAllocateV2Symbol, "__test_loop_allocate", 5, loopProbeAllocateCount},
		{runtimeabi.MemoryRuntimeDropBeginV2Symbol, "__test_loop_begin", 4, loopProbeBeginCount},
		{runtimeabi.MemoryRuntimeDropFinishV2Symbol, "__test_loop_finish", 4, loopProbeFinishCount},
	}
	var probeFuncs []ir.IRFunc
	for _, wrapper := range wrappers {
		contract, found := runtimeabi.MemoryRuntimeV2SymbolContractForName(wrapper.provider)
		if !found || contract.ParamSlots != wrapper.args || contract.ReturnSlots != 1 {
			t.Fatalf("probe signature disagrees with provider contract for %s", wrapper.provider)
		}
		rewritten := 0
		for i := range userObject.Relocs {
			if userObject.Relocs[i].Name == wrapper.provider {
				userObject.Relocs[i].Name = wrapper.name
				rewritten++
			}
		}
		if rewritten != 1 {
			t.Fatalf("source has %d %s relocations, want one loop call", rewritten, wrapper.provider)
		}
		probeFuncs = append(probeFuncs, loopLifecycleWrapperForTest(
			wrapper.name, wrapper.provider, wrapper.args, wrapper.counter,
		))
	}
	probeFuncs = append(probeFuncs, loopLifecycleVerifyMainForTest(
		checked.MainName, wantCount, wantReuse,
	))
	data := make([][]byte, loopProbeLastFinishedPointer+1)
	for i := range data {
		data[i] = make([]byte, 8)
	}
	probeObject, err := linux_x64.CodegenObjectLinuxX64WithOptionsAndDataPrefix(
		probeFuncs, data, x64.CodegenOptions{},
	)
	if err != nil {
		t.Fatal(err)
	}
	probeObject.Module = "loop-probe-counters"
	entry, binding, err := buildruntime.BuildMemoryRuntimeV2EntryFuncs("__test_loop_verify_main")
	if err != nil {
		t.Fatal(err)
	}
	entryObject, err := CodegenObjectLinuxX64([]ir.IRFunc{entry, binding})
	if err != nil {
		t.Fatal(err)
	}
	entryObject.Module = "loop-probe-entry"
	provider, err := buildruntime.BuildEmbeddedMemoryRuntimeV2FullObject("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{userObject, probeObject, entryObject, provider},
		buildruntime.MemoryRuntimeV2EntrySymbol,
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "loop-lifecycle-probe")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	return path
}

func loopLifecycleWrapperForTest(name, provider string, args, counter int) ir.IRFunc {
	fn := ir.IRFunc{Name: name, ParamSlots: args, LocalSlots: args + 1, ReturnSlots: 1}
	for i := 0; i < args; i++ {
		fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: i})
	}
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRCall, Name: provider, ArgSlots: args, RetSlots: 1},
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: args},
	)
	fn.Instrs = append(fn.Instrs, loopProbeIncrementForTest(counter)...)
	if counter == loopProbeBeginCount {
		// Live allocation pointers cannot be zero. Thus a zero-initialized
		// previous pointer cannot count as reuse on the first iteration.
		fn.Instrs = append(fn.Instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
			ir.IRInstr{Kind: ir.IRLoadGlobal, Local: loopProbeLastFinishedPointer},
			ir.IRInstr{Kind: ir.IRCmpEqI64},
			ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 1},
		)
		fn.Instrs = append(fn.Instrs, loopProbeIncrementForTest(loopProbeReuseCount)...)
		fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRLabel, Label: 1})
	}
	if counter == loopProbeFinishCount {
		fn.Instrs = append(fn.Instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
			ir.IRInstr{Kind: ir.IRStoreGlobal, Local: loopProbeLastFinishedPointer},
		)
	}
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: args},
		ir.IRInstr{Kind: ir.IRReturn},
	)
	return fn
}

func loopProbeIncrementForTest(counter int) []ir.IRInstr {
	return []ir.IRInstr{
		{Kind: ir.IRLoadGlobal, Local: counter},
		{Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRAddI32},
		{Kind: ir.IRStoreGlobal, Local: counter},
	}
}

func loopLifecycleVerifyMainForTest(mainName string, wantCount, wantReuse int) ir.IRFunc {
	fn := ir.IRFunc{
		Name: "__test_loop_verify_main", LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRCall, Name: mainName, RetSlots: 1},
			{Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRConstI32, Imm: 20},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 1},
		},
	}
	for counter, want := range []int{wantCount, wantCount, wantCount, wantReuse} {
		label := counter + 2
		fn.Instrs = append(fn.Instrs,
			ir.IRInstr{Kind: ir.IRLoadGlobal, Local: counter},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(want)},
			ir.IRInstr{Kind: ir.IRCmpNeI32},
			ir.IRInstr{Kind: ir.IRJmpIfZero, Label: label},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(21 + counter)},
			ir.IRInstr{Kind: ir.IRReturn},
			ir.IRInstr{Kind: ir.IRLabel, Label: label},
		)
	}
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRConstI32},
		ir.IRInstr{Kind: ir.IRReturn},
	)
	return fn
}

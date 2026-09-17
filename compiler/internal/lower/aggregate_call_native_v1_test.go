package lower

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestAggregateCallMetadataNativePreservesEveryPhysicalInput(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native forwarding probe requires linux/amd64")
	}
	f, forward := compositeForwardingIRV1(t)
	if err := f.validateIR(forward); err != nil {
		t.Fatal(err)
	}
	// These are inert numeric sentinels, never freed or dereferenced. This probe
	// proves native value/token/state transport, not allocation cleanup itself.
	for selected := 0; selected < 7; selected++ {
		t.Run(string(rune('0'+selected)), func(t *testing.T) {
			main := ir.IRFunc{Name: "main", LocalSlots: 1, ReturnSlots: 1}
			for input := 0; input < 7; input++ {
				main.Instrs = append(main.Instrs, aggregateWideSentinelV1(input, 0)...)
			}
			main.Instrs = append(main.Instrs,
				ir.IRInstr{Kind: ir.IRCall, Name: "forward", ArgSlots: 7, RetSlots: 1},
				ir.IRInstr{Kind: ir.IRReturn})
			dispose := ir.IRFunc{
				Name: "dispose", ParamSlots: 7, LocalSlots: 8, ReturnSlots: 1,
				Instrs: []ir.IRInstr{{Kind: ir.IRLoadLocal, Local: selected}},
			}
			dispose.Instrs = append(dispose.Instrs, aggregateWideSentinelV1(selected, 7)...)
			dispose.Instrs = append(dispose.Instrs,
				ir.IRInstr{Kind: ir.IRCmpEqI64}, ir.IRInstr{Kind: ir.IRReturn})
			funcs := []ir.IRFunc{main, forward, dispose}
			assertNativeAggregateProbeV1(t, funcs)
		})
	}
}

func TestAggregateDropStateNativePreservesConstantWords(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native drop-state probe requires linux/amd64")
	}
	for _, value := range []uint64{0, 1, 1 << 31, 1 << 32, 1 << 63, ^uint64(0), 0xa5a5a5a5a5a5a5a5} {
		t.Run(fmt.Sprintf("%016x", value), func(t *testing.T) {
			l := &lowerer{localSlots: 1}
			instrs := l.canonicalMetadataInputIRV1(canonicalMetadataInputV1{
				constant: true, value: value,
			}, frontend.Position{})
			instrs = append(instrs,
				ir.IRInstr{Kind: ir.IRStoreLocal, Local: 0},
				ir.IRInstr{Kind: ir.IRConstI32, Imm: 1})
			// Check each bit against an independent i32 oracle. Comparing two
			// identically truncated u64 constants could otherwise hide a defect.
			for bit := 0; bit < 64; bit++ {
				instrs = append(instrs,
					ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
					ir.IRInstr{Kind: ir.IRTestBitI64, Imm: int32(bit)},
					ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(value >> bit & 1)},
					ir.IRInstr{Kind: ir.IRCmpEqI32}, ir.IRInstr{Kind: ir.IRMulI32})
			}
			instrs = append(instrs, ir.IRInstr{Kind: ir.IRReturn})
			assertNativeAggregateProbeV1(t, []ir.IRFunc{{
				Name: "main", LocalSlots: l.localSlots, ReturnSlots: 1, Instrs: instrs,
			}})
		})
	}
}

func assertNativeAggregateProbeV1(t *testing.T, funcs []ir.IRFunc) {
	t.Helper()
	for _, optimized := range []bool{false, true} {
		assertNativeAggregateProbeOptionsV1(t, funcs, x64.CodegenOptions{ReleaseOptimize: optimized})
	}
}

func assertNativeAggregateProbeOptionsV1(
	t *testing.T, funcs []ir.IRFunc, options x64.CodegenOptions,
) {
	t.Helper()
	assertNativeAggregateResultV1(t, funcs, options, 1)
}

func assertNativeAggregateResultV1(
	t *testing.T, funcs []ir.IRFunc, options x64.CodegenOptions, wantExit int,
	extraObjects ...*tobj.Object,
) {
	t.Helper()
	gotExit, output, runErr := buildAndRunNativeAggregateV1(t, funcs, options, extraObjects...)
	_, ok := runErr.(*exec.ExitError)
	if runErr != nil && !ok || gotExit != wantExit || len(output) != 0 {
		t.Fatalf("native aggregate probe: output=%q error=%v", output, runErr)
	}
}

// assertNativeAggregateFatalV1 runs the aggregate program expecting the
// successor exit path to abort fatally (exit 70) with exactly wantOutput,
// e.g. a leaked allocation caught by the freeze transaction.
func assertNativeAggregateFatalV1(
	t *testing.T, funcs []ir.IRFunc, options x64.CodegenOptions, wantOutput string,
	extraObjects ...*tobj.Object,
) {
	t.Helper()
	gotExit, output, runErr := buildAndRunNativeAggregateV1(t, funcs, options, extraObjects...)
	exit, ok := runErr.(*exec.ExitError)
	if !ok || exit.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("native aggregate fatal probe: exit=%d error=%v output=%q",
			gotExit, runErr, output)
	}
	if string(output) != wantOutput {
		t.Fatalf("native aggregate fatal probe output=%q, want %q", output, wantOutput)
	}
}

// buildAndRunNativeAggregateV1 verifies, codegens, links and runs the
// aggregate program, returning the observed exit code, combined output and
// the raw exec error.
func buildAndRunNativeAggregateV1(
	t *testing.T, funcs []ir.IRFunc, options x64.CodegenOptions,
	extraObjects ...*tobj.Object,
) (int, []byte, error) {
	t.Helper()
	funcs = withProcessBindingAccessorV1(funcs)
	for _, fn := range funcs {
		if err := VerifyFunc(fn); err != nil {
			t.Fatal(err)
		}
	}
	obj, err := linux_x64.CodegenObjectLinuxX64WithOptions(funcs, options)
	if err != nil {
		t.Fatal(err)
	}
	variant, err := options.TargetFeatureCacheDiscriminator()
	if err != nil {
		t.Fatal(err)
	}
	obj.CodegenCacheVariant = variant
	image, err := linker.LinkLinuxX64(append([]*tobj.Object{obj}, extraObjects...), "main")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "aggregate-probe.bin")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, runErr := exec.CommandContext(ctx, path).CombinedOutput()
	gotExit := 0
	if exit, ok := runErr.(*exec.ExitError); ok {
		gotExit = exit.ExitCode()
	}
	return gotExit, output, runErr
}

// withProcessBindingAccessorV1 adds the memory runtime v2 process-binding
// accessor that every allocate and drop site calls, unless the probe already
// defines it. The entry object exports it in real programs.
func withProcessBindingAccessorV1(funcs []ir.IRFunc) []ir.IRFunc {
	for _, fn := range funcs {
		if fn.Name == runtimeabi.MemoryRuntimeV2ProcessBindingSymbol {
			return funcs
		}
	}
	return append(append([]ir.IRFunc(nil), funcs...), aggregateProcessBindingV1())
}

func aggregateWideSentinelV1(index, scratch int) []ir.IRInstr {
	return []ir.IRInstr{{Kind: ir.IRConstU64, ImmU64: 0x8123456789abcdef + uint64(index)}}
}

func TestAggregateDropStateUsesRegisterWidthNotPointerWidth(t *testing.T) {
	const value = uint64(0x8123456789abcdef)
	obj, err := linux_x64.CodegenObjectLinuxX64WithOptions([]ir.IRFunc{{
		Name: "main", ReturnSlots: 1,
		Instrs: []ir.IRInstr{{Kind: ir.IRConstU64, ImmU64: value}, {Kind: ir.IRReturn}},
	}}, x64.CodegenOptions{PointerWidthBits: 32, NativeIntWidthBits: 32, RegisterWidthBits: 64})
	if err != nil {
		t.Fatal(err)
	}
	encoding := make([]byte, 10)
	encoding[0], encoding[1] = 0x48, 0xba // mov rdx, imm64
	binary.LittleEndian.PutUint64(encoding[2:], value)
	if !bytes.Contains(obj.Code, encoding) {
		t.Fatal("32-bit pointer mode truncated a 64-bit register constant")
	}
}

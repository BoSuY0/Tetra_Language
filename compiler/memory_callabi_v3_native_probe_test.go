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
	v3ProbeDomain    = uint64(0x8123456789abcdef)
	v3ProbeAuthority = uint64(0xfedcba9876543210)
)

// These are transport probes. Wrappers first authenticate two independent
// 64-bit sentinels, then substitute the real process binding and call the
// unchanged native provider. They do not claim source-level child creation.
func TestLinuxX64InheritedMemoryProviderBindingTransport(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name     string
		provider int
		field    int
		wantExit int
	}{
		{"exact-pair", -1, -1, 0},
		{"allocate-domain", 0, 0, 2},
		{"allocate-authority", 0, 1, 2},
		{"begin-domain", 1, 0, 2},
		{"begin-authority", 1, 1, 2},
		{"finish-domain", 2, 0, 2},
		{"finish-authority", 2, 1, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := buildInheritedMemoryProviderProbe(t, test.provider, test.field)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, path).CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("provider transport timed out: %v", ctx.Err())
			}
			exitCode := 0
			if err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				exitCode = exit.ExitCode()
			}
			if exitCode != test.wantExit || len(output) != 0 {
				t.Fatalf("provider transport exit=%d want=%d output=%q",
					exitCode, test.wantExit, output)
			}
		})
	}
}

func buildInheritedMemoryProviderProbe(t *testing.T, badProvider, badField int) string {
	t.Helper()
	return buildInheritedMemoryProviderProbeSource(t, `
func child(size: Int) -> Int uses alloc, mem:
    let bytes: []u8 = make_u8(size)
    let result: Int = bytes.len
    drop(bytes)
    return result

func main() -> Int uses alloc, mem:
    return child(4097) - 4097
`, badProvider, badField, [3]int{1, 1, 1}, 1)
}

func TestLinuxX64InheritedMemoryEarlyReturnCleanupObserved(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name     string
		early    bool
		count    int32
		wantExit int
	}{
		{"early-exactly-once", true, 1, 0},
		{"final-exactly-once", false, 1, 0},
		{"early-wrong-zero-count", true, 0, 21},
		{"final-wrong-double-count", false, 2, 21},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := 4098
			if test.early {
				result = 4097
			}
			source := fmt.Sprintf(`
func child(size: Int, early: Bool) -> Int uses alloc, mem:
    let bytes: []u8 = make_u8(size)
    if early:
        return bytes.len
    return bytes.len + 1

func main() -> Int uses alloc, mem:
    return child(4097, %t) - %d
`, test.early, result)
			path := buildInheritedMemoryProviderProbeSource(t, source, -1, -1,
				[3]int{1, 2, 2}, test.count)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, path).CombinedOutput()
			if ctx.Err() != nil {
				t.Fatal(ctx.Err())
			}
			exitCode := 0
			if err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				exitCode = exit.ExitCode()
			}
			if exitCode != test.wantExit || len(output) != 0 {
				t.Fatalf("cleanup count probe exit=%d want=%d output=%q", exitCode, test.wantExit, output)
			}
		})
	}
}

func buildInheritedMemoryProviderProbeSource(
	t *testing.T, source string, badProvider, badField int, sites [3]int, calls int32,
) string {
	t.Helper()
	parsed, err := Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	options := BuildOptions{Jobs: 1, MemoryRuntimeV2: true, InheritedMemoryCallABIV3: true}
	state, err := buildMemoryStateForTarget(checked, "linux-x64", options)
	if err != nil {
		t.Fatal(err)
	}
	lowered, err := lowerMemoryStateForBuild(checked, state, "linux-x64", options, nil)
	if err != nil {
		t.Fatal(err)
	}
	userObject, err := CodegenObjectLinuxX64(lowered.Program.Funcs)
	if err != nil {
		t.Fatal(err)
	}
	userObject.Module = "inherited-memory-probe-source"
	for _, reloc := range userObject.Relocs {
		if reloc.Name == runtimeabi.MemoryRuntimeV2ProcessBindingSymbol {
			t.Fatal("source allocation or cleanup obtained the process binding")
		}
	}
	providers := []string{
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	}
	var wrappers []ir.IRFunc
	for index, provider := range providers {
		name := "__test_inherited" + provider
		count := 0
		for i := range userObject.Relocs {
			if userObject.Relocs[i].Name == provider {
				userObject.Relocs[i].Name = name
				count++
			}
		}
		if count != sites[index] {
			t.Fatalf("provider %s has %d source call sites", provider, count)
		}
		field := -1
		if index == badProvider {
			field = badField
		}
		args := 4
		if index == 0 {
			args = 5
		}
		wrappers = append(wrappers, inheritedMemoryProviderWrapper(name, provider, args, index, field))
	}
	verify := ir.IRFunc{Name: "__test_inherited_main", ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstU64, ImmU64: v3ProbeDomain},
			{Kind: ir.IRConstU64, ImmU64: v3ProbeAuthority},
			{Kind: ir.IRCall, Name: checked.MainName, ArgSlots: 2, RetSlots: 1},
			{Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRConstI32, Imm: 20}, {Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 1},
		},
	}
	for index := range providers {
		verify.Instrs = append(verify.Instrs,
			ir.IRInstr{Kind: ir.IRLoadGlobal, Local: index},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: calls},
			ir.IRInstr{Kind: ir.IRCmpEqI32},
			ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 9})
	}
	verify.Instrs = append(verify.Instrs,
		ir.IRInstr{Kind: ir.IRConstI32}, ir.IRInstr{Kind: ir.IRReturn},
		ir.IRInstr{Kind: ir.IRLabel, Label: 9},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 21}, ir.IRInstr{Kind: ir.IRReturn})
	wrappers = append(wrappers, verify)
	probeObject, err := linux_x64.CodegenObjectLinuxX64WithOptionsAndDataPrefix(
		wrappers, [][]byte{make([]byte, 8), make([]byte, 8), make([]byte, 8)}, x64.CodegenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	probeObject.Module = "inherited-memory-probe-observers"
	entry, binding, err := buildruntime.BuildMemoryRuntimeV2EntryFuncs(verify.Name)
	if err != nil {
		t.Fatal(err)
	}
	entryObject, err := CodegenObjectLinuxX64([]ir.IRFunc{entry, binding})
	if err != nil {
		t.Fatal(err)
	}
	entryObject.Module = "inherited-memory-probe-entry"
	providerObject, err := buildruntime.BuildEmbeddedMemoryRuntimeV2FullObject("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{userObject, probeObject, entryObject, providerObject},
		buildruntime.MemoryRuntimeV2EntrySymbol)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "inherited-memory-probe")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	return path
}

func inheritedMemoryProviderWrapper(name, provider string, args, counter, badField int) ir.IRFunc {
	fn := ir.IRFunc{Name: name, ParamSlots: args, LocalSlots: args + 1, ReturnSlots: 1}
	for field, expected := range []uint64{v3ProbeDomain, v3ProbeAuthority} {
		if field == badField {
			expected ^= 1 << 63
		}
		fn.Instrs = append(fn.Instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: field + 2},
			ir.IRInstr{Kind: ir.IRConstU64, ImmU64: expected},
			ir.IRInstr{Kind: ir.IRCmpEqI64},
			ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 9})
	}
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1},
		ir.IRInstr{Kind: ir.IRCall, Name: runtimeabi.MemoryRuntimeV2ProcessBindingSymbol, RetSlots: 2})
	if args == 5 {
		fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 4})
	}
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRCall, Name: provider, ArgSlots: args, RetSlots: 1},
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: args})
	fn.Instrs = append(fn.Instrs, loopProbeIncrementForTest(counter)...)
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: args}, ir.IRInstr{Kind: ir.IRReturn},
		ir.IRInstr{Kind: ir.IRLabel, Label: 9},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 1}, ir.IRInstr{Kind: ir.IRReturn})
	return fn
}

package x64core

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os/exec"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
)

// These tests exercise the physical adapter, selected native runtimes and
// standalone entry. They do not bypass the source admission gate in production.
func TestIslandCapabilityNativeLifecycle(t *testing.T) {
	for _, kind := range []ir.IRInstrKind{
		ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32,
	} {
		for _, debug := range []bool{false, true} {
			for _, odd := range []bool{false, true} {
				t.Run(fmt.Sprintf("kind-%d-debug-%t-odd-%t", kind, debug, odd), func(t *testing.T) {
					fn := islandCapabilityNativeFunctionForTest(t)
					fn.Instrs = islandCapabilityLifecycleIRForTest(kind, odd, 3)
					runIslandCapabilityNativeForTest(t, fn, debug, 0, "")
				})
			}
		}
	}
}

func TestIslandCapabilityNativeEmptyStillAuthenticatesOwner(t *testing.T) {
	for _, debug := range []bool{false, true} {
		fn := islandCapabilityNativeFunctionForTest(t)
		fn.Instrs = islandCapabilityLifecycleIRForTest(ir.IRIslandMakeSliceU8, true, 0)
		fn.Instrs[1].Imm = 0 // capacity, below the odd-depth sentinel
		runIslandCapabilityNativeForTest(t, fn, debug, 0, "")
		fn = islandCapabilityNativeFunctionForTest(t)
		fn.Instrs = []ir.IRInstr{
			{Kind: ir.IRConstI64, Imm64: 0}, {Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRIslandMakeSliceU8},
			{Kind: ir.IRStoreLocal, Local: 5}, {Kind: ir.IRStoreLocal, Local: 4},
			{Kind: ir.IRConstI32}, {Kind: ir.IRReturn},
		}
		// Empty construction cannot skip runtime capability validation.
		runIslandCapabilityNativeForTest(t, fn, debug, 70, "island_make_invalid\n")
	}
}

func TestIslandCapabilityNativeSizeFailures(t *testing.T) {
	for _, test := range []struct {
		name   string
		kind   ir.IRInstrKind
		length uint64
	}{
		{"negative", ir.IRIslandMakeSliceU8, ^uint64(0)},
		{"negative-i32", ir.IRIslandMakeSliceU8, 0xffff_ffff},
		{"u16-overflow", ir.IRIslandMakeSliceU16, 1 << 30},
		{"i32-overflow", ir.IRIslandMakeSliceI32, 1 << 29},
		{"u64-wrap", ir.IRIslandMakeSliceI32, 1 << 62},
		{"capacity", ir.IRIslandMakeSliceU8, 65},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := islandCapabilityNativeFunctionForTest(t)
			fn.Instrs = []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 64}, islandCapabilityNewIRForTest(),
				{Kind: ir.IRConstI64, Imm64: test.length}, {Kind: test.kind},
				{Kind: ir.IRStoreLocal, Local: 5}, {Kind: ir.IRStoreLocal, Local: 4},
				{Kind: ir.IRConstI32}, {Kind: ir.IRReturn},
			}
			runIslandCapabilityNativeForTest(t, fn, false, 70, "island_resource_exhausted\n")
		})
	}
}

func islandCapabilityNewIRForTest() ir.IRInstr {
	return ir.IRInstr{Kind: ir.IRIslandNew, RequiresMemDomain: true,
		MemoryDomainLocal: 0, AllocatorAuthorityLocal: 1}
}

func islandCapabilityNativeFunctionForTest(t *testing.T) ir.IRFunc {
	t.Helper()
	digest := sha256.Sum256([]byte("island-capability-native-main"))
	owners, err := callabi.NewOwnerTokenABIContractV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	physical, err := callabi.DeriveLinuxX64CallABIV3(callabi.LinuxX64CallABIRequestV3{
		ResultValueSlots: 1, OwnerTokens: owners, RequiresMemDomain: true,
		LogicalFunctionContractDigest: tobj.FormatContractDigest(digest),
	})
	if err != nil {
		t.Fatal(err)
	}
	return ir.IRFunc{Name: "main", ParamSlots: 2, LocalSlots: 8, ReturnSlots: 1,
		RequiresMemDomain: true, MemoryDomainLocal: 0, AllocatorAuthorityLocal: 1,
		ContractDigest: tobj.FormatContractDigest(digest), CallABIDigest: physical.PhysicalDigest}
}

func islandCapabilityLifecycleIRForTest(kind ir.IRInstrKind, odd bool, length int32) []ir.IRInstr {
	var code []ir.IRInstr
	emit := func(in ...ir.IRInstr) { code = append(code, in...) }
	sentinel := func() {
		if odd {
			emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: 0x1234_5678_90ab_cdef})
		}
	}
	checkSentinel := func() {
		if odd {
			emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: 0x1234_5678_90ab_cdef},
				ir.IRInstr{Kind: ir.IRCmpEqI64}, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 99})
		}
	}
	sentinel()
	emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 64}, islandCapabilityNewIRForTest(),
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2})
	checkSentinel()
	makeSlice := func() {
		sentinel()
		emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2}, ir.IRInstr{Kind: ir.IRConstI32, Imm: length},
			ir.IRInstr{Kind: kind}, ir.IRInstr{Kind: ir.IRStoreLocal, Local: 5},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: 4})
		checkSentinel()
		emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 5}, ir.IRInstr{Kind: ir.IRConstI32, Imm: length},
			ir.IRInstr{Kind: ir.IRCmpEqI32}, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 99})
	}
	makeSlice()
	load, store := ir.IRIndexLoadU8, ir.IRIndexStoreU8
	if kind == ir.IRIslandMakeSliceU16 {
		load, store = ir.IRIndexLoadU16, ir.IRIndexStoreU16
	} else if kind == ir.IRIslandMakeSliceI32 {
		load, store = ir.IRIndexLoadI32, ir.IRIndexStoreI32
	}
	index := func() {
		emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 4}, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 5},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: length - 1})
	}
	if length > 0 {
		index()
		emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 23}, ir.IRInstr{Kind: store})
	}
	emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2}, ir.IRInstr{Kind: ir.IRStoreLocal, Local: 3})
	sentinel()
	emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2}, ir.IRInstr{Kind: ir.IRIslandReset},
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2})
	checkSentinel()
	emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2}, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 3},
		ir.IRInstr{Kind: ir.IRSubI64}, ir.IRInstr{Kind: ir.IRConstI64, Imm64: 1 << 16},
		ir.IRInstr{Kind: ir.IRCmpEqI64}, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 99})
	makeSlice()
	if length > 0 {
		index()
		emit(ir.IRInstr{Kind: load}, ir.IRInstr{Kind: ir.IRConstI32},
			ir.IRInstr{Kind: ir.IRCmpEqI32}, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 99})
	}
	sentinel()
	emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2}, ir.IRInstr{Kind: ir.IRIslandFree})
	checkSentinel()
	emit(ir.IRInstr{Kind: ir.IRConstI32}, ir.IRInstr{Kind: ir.IRReturn},
		ir.IRInstr{Kind: ir.IRLabel, Label: 99}, ir.IRInstr{Kind: ir.IRConstI32, Imm: 71},
		ir.IRInstr{Kind: ir.IRReturn})
	return code
}

func runIslandCapabilityNativeForTest(
	t *testing.T, fn ir.IRFunc, debug bool, wantStatus int, wantOutput string,
) {
	t.Helper()
	object, err := x64obj.BuildObject([]ir.IRFunc{fn}, NewEmitFunc(x64abi.LinuxSysV()),
		x64.CodegenOptions{IslandsDebug: debug, ReleaseOptimize: true}, x64obj.Options{})
	if err != nil {
		t.Fatal(err)
	}
	object.Target, object.Module = "linux-x64", "fixture.island.capability"
	profile, err := tobj.DeriveObjectRequirementsV1(object.Target, []ir.IRFunc{fn})
	if err != nil {
		t.Fatal(err)
	}
	object.RequirementProfile = &profile
	objects, err := memrt.SelectProvider("linux-x64", []*tobj.Object{object})
	if err != nil {
		t.Fatal(err)
	}
	image, err := linker.LinkLinuxX64RuntimeTrustAutoV1(objects, "main")
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/island-capability"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	output, err := command.CombinedOutput()
	if command.ProcessState == nil || command.ProcessState.ExitCode() != wantStatus ||
		string(output) != wantOutput {
		t.Fatalf("native status=%v error=%v output=%q, want status=%d output=%q",
			command.ProcessState, err, output, wantStatus, wantOutput)
	}
}

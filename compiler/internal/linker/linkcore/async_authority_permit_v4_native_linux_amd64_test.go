package linkcore

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// The native P3 tests run the replayed scalar Int leaf of async_smoke caller.
// Every leaf edge is patched only through BindAsyncSourceCodeV3, against stub
// objects that carry the real C v4 closed definers' symbol ABI metadata.

const (
	asyncAuthorityNativeCellDataV3       = 0
	asyncAuthorityNativeFrameDataV3      = 128
	asyncAuthorityNativeLedgerDataV3     = 512
	asyncAuthorityNativeQueryCountDataV3 = 600
	// The usable-bytes word holds the whole allocation: frame plus result cell.
	asyncAuthorityNativeFrameBytesDataV3 = 608
	asyncAuthorityNativeDataBytesV3      = 704
)

const (
	asyncAuthorityNativeGenerationV3 = 7
	asyncAuthorityNativeTokenV3      = 0xabc
	asyncAuthorityNativeDomainV3     = 0x111
	asyncAuthorityNativeAuthorityV3  = 0x222
	asyncAuthorityNativeOwnerV3      = 1
	asyncAuthorityNativeOwnerGenV3   = 2
	asyncAuthorityNativeTaskRowV3    = 0x500000
	asyncAuthorityNativeMappingV3    = 1
	// asyncAuthorityNativeValueV3 is the awaited Int each fixed resume passes.
	asyncAuthorityNativeValueV3 = 0x5eed00000000002a
)

// asyncAuthorityNativeAwaitedValuesV3 are the Int values the leaf must carry
// from the resume input through the frame result cell to its return.
var asyncAuthorityNativeAwaitedValuesV3 = []int64{
	0, 1, -1, 42, -1 << 63, 1<<63 - 1,
}

type asyncAuthorityNativeScenarioV3 uint8

const (
	asyncAuthorityNativeGateV3 asyncAuthorityNativeScenarioV3 = iota + 1
	asyncAuthorityNativeResumeV3
	asyncAuthorityNativeCancelV3
	asyncAuthorityNativeDestroyV3
	asyncAuthorityNativeResumeValuesV3
)

// The P61 entry symbol is a closed gate: it never runs the async body.
func TestAsyncAuthorityPermitV4NativeEntryGateRefuses(t *testing.T) {
	t.Parallel()
	asyncAuthorityNativeRunV3(t, asyncAuthorityNativeGateV3)
}

// Entry suspends, a stale handle and a double resume are refused, resume
// completes with the retained authority pair, and destroy then releases the
// frame last. A claim after release is refused.
func TestAsyncAuthorityPermitV4NativeResumeCompletesThenReleases(t *testing.T) {
	t.Parallel()
	asyncAuthorityNativeRunV3(t, asyncAuthorityNativeResumeV3)
}

// Cancel before resume finalizes and releases the frame last.
func TestAsyncAuthorityPermitV4NativeCancelBeforeResumeFinalizes(t *testing.T) {
	t.Parallel()
	asyncAuthorityNativeRunV3(t, asyncAuthorityNativeCancelV3)
}

// Destroy finalizes only a resumed frame (see the resume test). Destroy of a
// suspended frame is refused without side effects, and cancel then finalizes.
func TestAsyncAuthorityPermitV4NativeDestroyBeforeResumeRefuses(t *testing.T) {
	t.Parallel()
	asyncAuthorityNativeRunV3(t, asyncAuthorityNativeDestroyV3)
}

// Resume returns each awaited Int it committed to the frame result cell, and
// destroy scrubs the cell before the frame is released.
func TestAsyncAuthorityPermitV4NativeResumeReturnsAwaitedInt(t *testing.T) {
	t.Parallel()
	asyncAuthorityNativeRunV3(t, asyncAuthorityNativeResumeValuesV3)
}

type asyncAuthorityNativePatchV3 struct {
	at     int
	target int
	call   string
}

type asyncAuthorityNativeEmitterV3 struct {
	e              *x64.Emitter
	patches        []asyncAuthorityNativePatchV3
	statusFailures []int
	dataFailures   []int
}

func asyncAuthorityNativeRunV3(t *testing.T, scenario asyncAuthorityNativeScenarioV3) {
	t.Helper()
	image := asyncAuthorityNativeImageV3(t, scenario)
	path := filepath.Join(t.TempDir(), fmt.Sprintf("async-authority-native-v3-%d", scenario))
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", "-c", "ulimit -v 1600000; exec \"$1\"", "sh", path)
	output, err := command.CombinedOutput()
	if command.ProcessState == nil || ctx.Err() != nil ||
		command.ProcessState.ExitCode() != 0 || len(output) != 0 {
		t.Fatalf("native async leaf scenario %d: %v/%v, output %q",
			scenario, err, ctx.Err(), output)
	}
}

func asyncAuthorityNativeImageV3(
	t *testing.T,
	scenario asyncAuthorityNativeScenarioV3,
) *elf.Image {
	t.Helper()
	certificate := asyncAuthorityCertificateForTestV3(t)
	leaf, err := actors.BuildAsyncSourceLeafV3(certificate)
	if err != nil {
		t.Fatal(err)
	}
	origin, err := CaptureAsyncSourceOriginV3(leaf, certificate)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := execkernel.BuildAsyncFrameNativeContractFromP1V3(certificate, 0)
	if err != nil {
		t.Fatal(err)
	}
	frameBytes := contract.FrameBytesV3()
	allocationBytes := contract.AllocationBytesV3()
	if frameBytes == 0 || frameBytes%8 != 0 || allocationBytes%8 != 0 ||
		allocationBytes > asyncAuthorityNativeLedgerDataV3-asyncAuthorityNativeFrameDataV3 {
		t.Fatalf("scalar frame bytes %d do not fit the harness", frameBytes)
	}
	operations := leaf.EntryV3().OperationsV3()
	if len(operations) != 1 {
		t.Fatalf("scalar leaf has %d operations", len(operations))
	}
	object := origin.ObjectV3()
	symbols := map[string]int{}
	for _, symbol := range object.Symbols {
		symbols[symbol.Name] = int(symbol.Offset)
	}
	if symbols[origin.EntrySymbolV3()] != 0 {
		t.Fatal("P61 entry symbol is not the leaf gate")
	}

	main := asyncAuthorityNativeMainV3(
		t, scenario, operations[0], origin.EntrySymbolV3(), frameBytes,
	)
	code := append([]byte(nil), main.e.Buf...)
	patches := append([]asyncAuthorityNativePatchV3(nil), main.patches...)
	asyncAuthorityNativeAlignV3(&code)
	sourceAt := len(code)
	code = append(code, object.Code...)
	for name, offset := range symbols {
		symbols[name] = sourceAt + offset
	}

	definer := asyncAuthorityDefinerForTestV3(newTaskAuthorityFinalFixtureV4(t).input)
	stubs := map[string]*asyncAuthorityNativeEmitterV3{
		runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol: asyncAuthorityNativeQueryStubV3(),
		runtimeabi.MemoryRuntimeDropBeginV2Symbol:         asyncAuthorityNativeDropBeginStubV3(),
		runtimeabi.MemoryRuntimeDropFinishV2Symbol: asyncAuthorityNativeDropFinishStubV3(
			allocationBytes,
		),
	}
	var targets []AsyncSourcePatchTargetV3
	for _, name := range []string{
		runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		stub := stubs[name]
		asyncAuthorityNativeAlignV3(&code)
		base := len(code)
		code = append(code, stub.e.Buf...)
		for _, patch := range stub.patches {
			patch.at += base
			patches = append(patches, patch)
		}
		targets = append(targets, AsyncSourcePatchTargetV3{
			Name:       name,
			Object:     asyncAuthorityNativeStubObjectV3(t, definer(name), name, stub.e.Buf),
			CodeOffset: base,
		})
	}

	data := make([]byte, asyncAuthorityNativeDataBytesV3)
	binary.LittleEndian.PutUint64(
		data[asyncAuthorityNativeFrameBytesDataV3:asyncAuthorityNativeFrameBytesDataV3+8],
		uint64(allocationBytes),
	)
	layout := elf.LinuxX64LayoutV8(len(code), 0, len(data), false)
	dataFromCode := layout.DataOffset - layout.CodeOffset
	for _, patch := range patches {
		target := dataFromCode + patch.target
		if patch.call != "" {
			offset, ok := symbols[patch.call]
			if !ok {
				t.Fatalf("leaf symbol %q is absent", patch.call)
			}
			target = offset
		}
		asyncAuthorityNativePatchRelV3(t, code, patch.at, target)
	}
	binding, err := BindAsyncSourceCodeV3(origin, code, sourceAt, targets)
	if err != nil {
		t.Fatal(err)
	}
	if err := binding.VerifyV3(); err != nil {
		t.Fatal(err)
	}
	if len(binding.PatchesV3()) != len(object.Relocs) || !bytes.Equal(binding.code, code) {
		t.Fatal("bound comparison image is not the image that runs")
	}
	return &elf.Image{Code: code, Data: data}
}

// asyncAuthorityNativeStubObjectV3 gives a stub the exact symbol ABI metadata
// of the real closed C definer of name.
func asyncAuthorityNativeStubObjectV3(
	t *testing.T,
	real *tobj.Object,
	name string,
	code []byte,
) *tobj.Object {
	t.Helper()
	if real == nil {
		t.Fatalf("no unique closed C definer of %q", name)
	}
	for _, symbol := range real.Symbols {
		if symbol.Name == name && symbol.Section == tobj.SymbolSectionCodeV1 {
			symbol.Offset = 0
			return &tobj.Object{
				Target:             real.Target,
				Module:             real.Module,
				CompilerVersion:    real.CompilerVersion,
				RequirementProfile: real.RequirementProfile,
				Code:               append([]byte(nil), code...),
				Symbols:            []tobj.Symbol{symbol},
			}
		}
	}
	t.Fatalf("closed C definer lost %q", name)
	return nil
}

func asyncAuthorityNativeMainV3(
	t *testing.T,
	scenario asyncAuthorityNativeScenarioV3,
	op actorprogram.AsyncSourceOperationV3,
	entrySymbol string,
	frameBytes uint32,
) *asyncAuthorityNativeEmitterV3 {
	t.Helper()
	a := &asyncAuthorityNativeEmitterV3{e: &x64.Emitter{}}
	cell := asyncAuthorityNativeFrameDataV3 + int(frameBytes)
	if scenario == asyncAuthorityNativeResumeValuesV3 {
		for index, value := range asyncAuthorityNativeAwaitedValuesV3 {
			if index > 0 {
				a.resetV3()
			}
			a.suspendV3(op.SuspendSymbol)
			a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
			a.claimValueV3(op.ResumeSymbol, asyncAuthorityNativeGenerationV3, uint64(value))
			a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
			a.expectResultV3(
				asyncAuthorityNativeDomainV3,
				asyncAuthorityNativeAuthorityV3,
				uint64(value),
			)
			a.expectDataV3(cell+runtimeabi.AsyncFrameResultValueOffsetV3, uint64(value))
			a.expectDataV3(
				cell+runtimeabi.AsyncFrameResultCommitOffsetV3,
				runtimeabi.AsyncFrameResultCommittedV3,
			)
			a.expectDataV3(
				asyncAuthorityNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
				runtimeabi.PackAsyncFrameNativeStateV3(runtimeabi.AsyncFrameNativeRunningV3, 1),
			)
			a.claimV3(op.DestroySymbol, asyncAuthorityNativeGenerationV3)
			a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
			a.expectTerminalV3(3)
			a.expectDataV3(cell+runtimeabi.AsyncFrameResultValueOffsetV3, 0)
			a.expectDataV3(cell+runtimeabi.AsyncFrameResultCommitOffsetV3, 0)
		}
		a.exitV3()
		return a
	}
	if scenario == asyncAuthorityNativeGateV3 {
		a.callV3(entrySymbol)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
		a.expectDataV3(asyncAuthorityNativeQueryCountDataV3, 0)
		a.expectDataV3(
			asyncAuthorityNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
			0,
		)
		a.exitV3()
		return a
	}
	a.suspendV3(op.SuspendSymbol)
	a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
	a.expectDataV3(asyncAuthorityNativeQueryCountDataV3, 1)
	a.expectStateV3(runtimeabi.AsyncFrameNativeSuspendedV3)
	switch scenario {
	case asyncAuthorityNativeResumeV3:
		a.claimV3(op.ResumeSymbol, asyncAuthorityNativeGenerationV3+1)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeStaleLeaseV3)
		a.expectPairV3(0, 0)
		a.expectStateV3(runtimeabi.AsyncFrameNativeSuspendedV3)
		a.claimV3(op.ResumeSymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectPairV3(asyncAuthorityNativeDomainV3, asyncAuthorityNativeAuthorityV3)
		a.claimV3(op.ResumeSymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
		a.expectPairV3(0, 0)
		a.claimV3(op.DestroySymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectTerminalV3(3)
		a.claimV3(op.ResumeSymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
		a.claimV3(op.DestroySymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
		a.expectTerminalV3(3)
	case asyncAuthorityNativeCancelV3:
		a.claimV3(op.CancelSymbol, asyncAuthorityNativeGenerationV3+1)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeStaleLeaseV3)
		a.expectStateV3(runtimeabi.AsyncFrameNativeSuspendedV3)
		a.claimV3(op.CancelSymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectTerminalV3(2)
		a.claimV3(op.ResumeSymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
		a.claimV3(op.CancelSymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
		a.expectTerminalV3(2)
	case asyncAuthorityNativeDestroyV3:
		a.claimV3(op.DestroySymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
		a.expectDataV3(asyncAuthorityNativeQueryCountDataV3, 1)
		a.expectDataV3(asyncAuthorityNativeLedgerDataV3, 0)
		a.expectStateV3(runtimeabi.AsyncFrameNativeSuspendedV3)
		a.claimV3(op.CancelSymbol, asyncAuthorityNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectTerminalV3(2)
	default:
		t.Fatal("unknown native async leaf scenario")
	}
	a.exitV3()
	return a
}

func (a *asyncAuthorityNativeEmitterV3) suspendV3(symbol string) {
	a.dataAddressV3(asyncAuthorityNativeCellDataV3, 7)
	a.dataAddressV3(asyncAuthorityNativeFrameDataV3, 6)
	asyncAuthorityNativeImmV3(a.e, 2, asyncAuthorityNativeTokenV3)
	a.frameBytesV3()
	asyncAuthorityNativeImmV3(a.e, 8, asyncAuthorityNativeGenerationV3)
	asyncAuthorityNativeImmV3(a.e, 9, asyncAuthorityNativeOwnerV3)
	a.e.SubRspImm32(48)
	for index, value := range []uint64{
		asyncAuthorityNativeOwnerGenV3,
		asyncAuthorityNativeTaskRowV3,
		asyncAuthorityNativeMappingV3,
		asyncAuthorityNativeDomainV3,
		asyncAuthorityNativeAuthorityV3,
	} {
		asyncAuthorityNativeImmV3(a.e, 0, value)
		asyncAuthorityNativeStoreV3(a.e, 4, int32(index*8), 0)
	}
	a.callV3(symbol)
	a.e.AddRspImm32(48)
}

func (a *asyncAuthorityNativeEmitterV3) claimV3(symbol string, generation uint64) {
	a.claimValueV3(symbol, generation, asyncAuthorityNativeValueV3)
}

// claimValueV3 calls one leaf claim operation; r8 carries the awaited Int,
// which only resume reads.
func (a *asyncAuthorityNativeEmitterV3) claimValueV3(
	symbol string,
	generation uint64,
	value uint64,
) {
	a.dataAddressV3(asyncAuthorityNativeCellDataV3, 7)
	asyncAuthorityNativeImmV3(a.e, 6, generation)
	asyncAuthorityNativeImmV3(a.e, 2, asyncAuthorityNativeDomainV3)
	asyncAuthorityNativeImmV3(a.e, 1, asyncAuthorityNativeAuthorityV3)
	asyncAuthorityNativeImmV3(a.e, 8, value)
	a.callV3(symbol)
}

// resetV3 returns the retained claim cell to VIRGIN and clears the ledger and
// query count, so main can suspend a fresh frame in the scrubbed storage.
func (a *asyncAuthorityNativeEmitterV3) resetV3() {
	a.dataAddressV3(asyncAuthorityNativeCellDataV3, 7)
	a.e.Emit(0x31, 0xc0)
	a.e.MovEcxImm32(runtimeabi.AsyncFrameNativeClaimBytesV3 / 8)
	a.e.Emit(0xfc, 0xf3, 0x48, 0xab)
	for _, target := range []int{
		asyncAuthorityNativeLedgerDataV3,
		asyncAuthorityNativeQueryCountDataV3,
	} {
		a.dataAddressV3(target, 10)
		asyncAuthorityNativeStoreV3(a.e, 10, 0, 0)
	}
}

func (a *asyncAuthorityNativeEmitterV3) callV3(symbol string) {
	a.patches = append(a.patches, asyncAuthorityNativePatchV3{
		at: a.e.CallRel32(), call: symbol,
	})
}

func (a *asyncAuthorityNativeEmitterV3) dataAddressV3(target, reg int) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	a.e.Emit(rex, 0x8d, byte(0x05|((reg&7)<<3)), 0, 0, 0, 0)
	a.patches = append(a.patches, asyncAuthorityNativePatchV3{
		at: len(a.e.Buf) - 4, target: target,
	})
}

func (a *asyncAuthorityNativeEmitterV3) expectStatusV3(
	status runtimeabi.AsyncFrameNativeStatusV3,
) {
	a.e.CmpEaxImm32(int32(status))
	a.statusFailures = append(a.statusFailures, a.e.JnzRel32())
}

// expectPairV3 checks the resume returns: OK returns the authority pair and
// the fixed awaited Int; a refused resume returns three zeros.
func (a *asyncAuthorityNativeEmitterV3) expectPairV3(domain, authority uint64) {
	value := uint64(0)
	if domain != 0 {
		value = asyncAuthorityNativeValueV3
	}
	a.expectResultV3(domain, authority, value)
}

func (a *asyncAuthorityNativeEmitterV3) expectResultV3(domain, authority, value uint64) {
	for _, check := range [][2]uint64{{2, domain}, {8, authority}, {9, value}} {
		asyncAuthorityNativeImmV3(a.e, 1, check[1])
		asyncAuthorityNativeCmpV3(a.e, int(check[0]), 1)
		a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	}
}

func (a *asyncAuthorityNativeEmitterV3) expectDataV3(target int, value uint64) {
	a.dataAddressV3(target, 10)
	asyncAuthorityNativeLoadV3(a.e, 0, 10, 0)
	asyncAuthorityNativeImmV3(a.e, 1, value)
	asyncAuthorityNativeCmpV3(a.e, 0, 1)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
}

func (a *asyncAuthorityNativeEmitterV3) expectStateV3(state runtimeabi.AsyncFrameNativeStateV3) {
	a.expectDataV3(
		asyncAuthorityNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(state, 0),
	)
}

// expectTerminalV3 pins that the frame was released exactly once and last:
// drop begin (100) precedes drop finish (101) and nothing follows.
func (a *asyncAuthorityNativeEmitterV3) expectTerminalV3(queryCount uint64) {
	a.expectDataV3(asyncAuthorityNativeQueryCountDataV3, queryCount)
	a.expectLedgerV3()
	a.expectStateV3(runtimeabi.AsyncFrameNativeReleasedV3)
}

func (a *asyncAuthorityNativeEmitterV3) expectLedgerV3() {
	a.expectDataV3(asyncAuthorityNativeLedgerDataV3, 2)
	a.expectDataV3(asyncAuthorityNativeLedgerDataV3+8, 100)
	a.expectDataV3(asyncAuthorityNativeLedgerDataV3+16, 101)
}

// frameBytesV3 loads rcx from the frame-bytes word that main reads; the value
// is the scalar contract's, patched into the data image by the caller.
func (a *asyncAuthorityNativeEmitterV3) frameBytesV3() {
	a.dataAddressV3(asyncAuthorityNativeFrameBytesDataV3, 10)
	asyncAuthorityNativeLoadV3(a.e, 1, 10, 0)
}

func (a *asyncAuthorityNativeEmitterV3) exitV3() {
	a.e.MovEdiImm32(0)
	a.e.MovEaxImm32(60)
	a.e.Syscall()
	statusFailure := len(a.e.Buf)
	a.e.Emit(0x89, 0xc7, 0x83, 0xc7, 0x20)
	a.e.MovEaxImm32(60)
	a.e.Syscall()
	dataFailure := len(a.e.Buf)
	a.e.MovEdiImm32(1)
	a.e.MovEaxImm32(60)
	a.e.Syscall()
	a.patchFailuresV3(a.statusFailures, statusFailure)
	a.patchFailuresV3(a.dataFailures, dataFailure)
}

func (a *asyncAuthorityNativeEmitterV3) patchFailuresV3(sites []int, target int) {
	for _, at := range sites {
		if err := x64.PatchRel32(a.e.Buf, at, target); err != nil {
			panic(err)
		}
	}
}

// stubReturnV3 ends a stub: success returns zero, any failed check returns
// the P2 corrupt status, which the leaf reports to main.
func (a *asyncAuthorityNativeEmitterV3) stubReturnV3() {
	a.e.MovEaxImm32(0)
	a.e.Ret()
	failure := len(a.e.Buf)
	a.e.MovEaxImm32(uint32(runtimeabi.AsyncFrameNativeCorruptV3))
	a.e.Ret()
	a.patchFailuresV3(a.dataFailures, failure)
}

func asyncAuthorityNativeQueryStubV3() *asyncAuthorityNativeEmitterV3 {
	a := &asyncAuthorityNativeEmitterV3{e: &x64.Emitter{}}
	for _, check := range [][2]uint64{
		{7, asyncAuthorityNativeDomainV3},
		{6, asyncAuthorityNativeAuthorityV3},
		{2, uint64(runtimeabi.MemoryDomainOwnerTaskV2)},
		{1, asyncAuthorityNativeOwnerV3},
		{8, asyncAuthorityNativeOwnerGenV3},
		{9, asyncAuthorityNativeTaskRowV3},
	} {
		asyncAuthorityNativeImmV3(a.e, 0, check[1])
		asyncAuthorityNativeCmpV3(a.e, int(check[0]), 0)
		a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	}
	asyncAuthorityNativeLoadV3(a.e, 0, 4, 8)
	asyncAuthorityNativeImmV3(a.e, 1, asyncAuthorityNativeMappingV3)
	asyncAuthorityNativeCmpV3(a.e, 0, 1)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	a.dataAddressV3(asyncAuthorityNativeQueryCountDataV3, 10)
	asyncAuthorityNativeLoadV3(a.e, 0, 10, 0)
	a.e.Emit(0x48, 0x83, 0xc0, 0x01)
	asyncAuthorityNativeStoreV3(a.e, 10, 0, 0)
	a.stubReturnV3()
	return a
}

func asyncAuthorityNativeDropArgsV3(a *asyncAuthorityNativeEmitterV3) {
	a.dataAddressV3(asyncAuthorityNativeFrameDataV3, 10)
	asyncAuthorityNativeCmpV3(a.e, 7, 10)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	for _, check := range [][2]uint64{
		{6, asyncAuthorityNativeTokenV3},
		{2, asyncAuthorityNativeDomainV3},
		{1, asyncAuthorityNativeAuthorityV3},
	} {
		asyncAuthorityNativeImmV3(a.e, 0, check[1])
		asyncAuthorityNativeCmpV3(a.e, int(check[0]), 0)
		a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	}
}

func asyncAuthorityNativeDropBeginStubV3() *asyncAuthorityNativeEmitterV3 {
	a := &asyncAuthorityNativeEmitterV3{e: &x64.Emitter{}}
	asyncAuthorityNativeDropArgsV3(a)
	a.expectDataV3(asyncAuthorityNativeLedgerDataV3, 0)
	asyncAuthorityNativeLogV3(a, 100)
	a.stubReturnV3()
	return a
}

// The finish stub proves release order: the claim is FINALIZING, the whole
// allocation, result cell included, is already zero, and drop begin is the
// only earlier ledger record.
func asyncAuthorityNativeDropFinishStubV3(
	allocationBytes uint32,
) *asyncAuthorityNativeEmitterV3 {
	a := &asyncAuthorityNativeEmitterV3{e: &x64.Emitter{}}
	asyncAuthorityNativeDropArgsV3(a)
	a.expectStateV3(runtimeabi.AsyncFrameNativeFinalizingV3)
	a.e.Emit(0x31, 0xc0)
	a.e.MovEcxImm32(allocationBytes / 8)
	a.e.Emit(0xfc, 0xf3, 0x48, 0xaf)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	a.expectDataV3(asyncAuthorityNativeLedgerDataV3, 1)
	asyncAuthorityNativeLogV3(a, 101)
	a.stubReturnV3()
	return a
}

func asyncAuthorityNativeLogV3(a *asyncAuthorityNativeEmitterV3, marker uint64) {
	a.dataAddressV3(asyncAuthorityNativeLedgerDataV3, 10)
	asyncAuthorityNativeLoadV3(a.e, 0, 10, 0)
	asyncAuthorityNativeRRV3(a.e, 0x89, 11, 0)
	a.e.Emit(0x49, 0xc1, 0xe3, 3)
	asyncAuthorityNativeRRV3(a.e, 0x01, 11, 10)
	asyncAuthorityNativeImmV3(a.e, 1, marker)
	asyncAuthorityNativeStoreV3(a.e, 11, 8, 1)
	a.e.Emit(0x48, 0x83, 0xc0, 0x01)
	asyncAuthorityNativeStoreV3(a.e, 10, 0, 0)
}

func asyncAuthorityNativeImmV3(e *x64.Emitter, reg int, value uint64) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	e.Emit(rex, byte(0xb8|(reg&7)))
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.Emit(raw[:]...)
}

func asyncAuthorityNativeMemV3(e *x64.Emitter, op byte, reg, base int, disp int32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	if base >= 8 {
		rex |= 1
	}
	e.Emit(rex, op, byte(0x80|((reg&7)<<3)|(base&7)))
	if base&7 == 4 {
		e.Emit(0x24)
	}
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(disp))
	e.Emit(raw[:]...)
}

func asyncAuthorityNativeLoadV3(e *x64.Emitter, reg, base int, disp int32) {
	asyncAuthorityNativeMemV3(e, 0x8b, reg, base, disp)
}

func asyncAuthorityNativeStoreV3(e *x64.Emitter, base int, disp int32, reg int) {
	asyncAuthorityNativeMemV3(e, 0x89, reg, base, disp)
}

func asyncAuthorityNativeRRV3(e *x64.Emitter, op byte, dst, src int) {
	rex := byte(0x48)
	if src >= 8 {
		rex |= 4
	}
	if dst >= 8 {
		rex |= 1
	}
	e.Emit(rex, op, byte(0xc0|((src&7)<<3)|(dst&7)))
}

func asyncAuthorityNativeCmpV3(e *x64.Emitter, lhs, rhs int) {
	asyncAuthorityNativeRRV3(e, 0x39, lhs, rhs)
}

func asyncAuthorityNativeAlignV3(code *[]byte) {
	for len(*code)%16 != 0 {
		*code = append(*code, 0x90)
	}
}

func asyncAuthorityNativePatchRelV3(t *testing.T, code []byte, at, target int) {
	t.Helper()
	delta := int64(target) - int64(at+4)
	if at < 0 || at+4 > len(code) || delta < -1<<31 || delta > 1<<31-1 {
		t.Fatal("native async leaf displacement is out of range")
	}
	binary.LittleEndian.PutUint32(code[at:at+4], uint32(int32(delta)))
}

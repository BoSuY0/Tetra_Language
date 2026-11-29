package execkernel

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	asyncFrameNativeCellDataV3        = 0
	asyncFrameNativeFrameDataV3       = 128
	asyncFrameNativeLedgerDataV3      = 512
	asyncFrameNativeQueryCountDataV3  = 600
	asyncFrameNativeQueryModeDataV3   = 608
	asyncFrameNativeRaceStatusDataV3  = 616
	asyncFrameNativeExpectedOpDataV3  = 624
	asyncFrameNativeReturnsDataV3     = 632
	asyncFrameNativeFatalMarkerDataV3 = 680
	asyncFrameNativeDataBytesV3       = 704
)

const (
	asyncFrameNativeGenerationV3 = 7
	asyncFrameNativeTokenV3      = 0xabc
	asyncFrameNativeDomainV3     = 0x111
	asyncFrameNativeAuthorityV3  = 0x222
	asyncFrameNativeOwnerV3      = 1
	asyncFrameNativeOwnerGenV3   = 2
	asyncFrameNativeTaskRowV3    = 0x500000
	asyncFrameNativeMappingV3    = 1
	// asyncFrameNativeResumeValueV3 is the awaited Int every resume passes;
	// an OK resume must return it and a refused one must return zero.
	asyncFrameNativeResumeValueV3 = 0x5eed00000000002a
)

type asyncFrameNativeScenarioV3 uint8

const (
	asyncFrameNativeStaleV3 asyncFrameNativeScenarioV3 = iota + 1
	asyncFrameNativeDoubleV3
	asyncFrameNativeRaceV3
	asyncFrameNativeRollbackV3
	asyncFrameNativeReleaseOrderV3
	asyncFrameNativeDropFinishFailureV3
	asyncFrameNativeSuspendRollbackV3
	asyncFrameNativeDropBeginFailureV3
)

func TestAsyncFrameNativeV3StaleHandleFailsClosed(t *testing.T) {
	asyncFrameNativeRunScenarioV3(t, asyncFrameNativeStaleV3)
}

func TestAsyncFrameNativeV3DoubleClaimFailsClosed(t *testing.T) {
	asyncFrameNativeRunScenarioV3(t, asyncFrameNativeDoubleV3)
}

func TestAsyncFrameNativeV3ResumeCancelRaceFailsClosed(t *testing.T) {
	asyncFrameNativeRunScenarioV3(t, asyncFrameNativeRaceV3)
}

func TestAsyncFrameNativeV3AuthorityFailureRollsBack(t *testing.T) {
	asyncFrameNativeRunScenarioV3(t, asyncFrameNativeRollbackV3)
}

func TestAsyncFrameNativeV3ReleasesFrameAfterPayloads(t *testing.T) {
	asyncFrameNativeRunScenarioV3(t, asyncFrameNativeReleaseOrderV3)
}

func TestAsyncFrameNativeV3DropFinishFailureTerminates(t *testing.T) {
	asyncFrameNativeRunScenarioV3(t, asyncFrameNativeDropFinishFailureV3)
}

func TestAsyncFrameNativeV3SuspendAuthorityFailureRollsBack(t *testing.T) {
	asyncFrameNativeRunScenarioV3(t, asyncFrameNativeSuspendRollbackV3)
}

func TestAsyncFrameNativeV3DropBeginFailurePoisonsClaim(t *testing.T) {
	asyncFrameNativeRunScenarioV3(t, asyncFrameNativeDropBeginFailureV3)
}

type asyncFrameNativeCallPatchV3 struct {
	at     int
	target string
}

type asyncFrameNativeDataPatchV3 struct {
	at     int
	target int
}

type asyncFrameNativeFragmentV3 struct {
	code  []byte
	calls []asyncFrameNativeCallPatchV3
	data  []asyncFrameNativeDataPatchV3
}

type asyncFrameNativeTestEmitterV3 struct {
	e              *x64.Emitter
	calls          []asyncFrameNativeCallPatchV3
	data           []asyncFrameNativeDataPatchV3
	statusFailures []int
	dataFailures   []int
}

func asyncFrameNativeRunScenarioV3(
	t *testing.T,
	scenario asyncFrameNativeScenarioV3,
) {
	t.Helper()
	image := asyncFrameNativeImageV3(t, scenario)
	path := filepath.Join(t.TempDir(), fmt.Sprintf("async-frame-native-v3-%d", scenario))
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(
		ctx,
		"sh",
		"-c",
		"ulimit -v 1600000; exec \"$1\"",
		"sh",
		path,
	)
	output, err := command.CombinedOutput()
	wantExit := 0
	wantOutput := ""
	if scenario == asyncFrameNativeDropFinishFailureV3 {
		wantExit = 70
		wantOutput = "F"
	}
	if command.ProcessState == nil || ctx.Err() != nil ||
		command.ProcessState.ExitCode() != wantExit || string(output) != wantOutput {
		t.Fatalf("native async frame scenario %d: %v/%v, output %q", scenario, err, ctx.Err(), output)
	}
}

func asyncFrameNativeImageV3(
	t *testing.T,
	scenario asyncFrameNativeScenarioV3,
) *elf.Image {
	t.Helper()
	contract := asyncFrameNativeContractForExecTestV3(t, 3)
	mode := uint64(0)
	expectedOperation := runtimeabi.AsyncFrameNativeOperationDestroyV3
	switch scenario {
	case asyncFrameNativeDoubleV3:
		expectedOperation = runtimeabi.AsyncFrameNativeOperationFailV3
	case asyncFrameNativeRaceV3:
		mode = 2
	case asyncFrameNativeRollbackV3:
		mode = 1
	case asyncFrameNativeReleaseOrderV3:
		expectedOperation = runtimeabi.AsyncFrameNativeOperationCancelV3
	case asyncFrameNativeDropFinishFailureV3:
		mode = 3
		expectedOperation = runtimeabi.AsyncFrameNativeOperationCancelV3
	case asyncFrameNativeSuspendRollbackV3:
		mode = 4
	case asyncFrameNativeDropBeginFailureV3:
		mode = 5
		expectedOperation = runtimeabi.AsyncFrameNativeOperationCancelV3
	}
	data := asyncFrameNativeDataV3(asyncFrameNativeDataBytesV3, 3, mode, expectedOperation)
	main := asyncFrameNativeMainV3(t, contract, scenario)
	return asyncFrameNativeLinkV3(t, contract, main, data)
}

// asyncFrameNativeDataV3 lays out the harness data: the claim cell, the frame
// with entryCount live entries, the ledger, and the stub control words.
func asyncFrameNativeDataV3(
	size int,
	entryCount uint32,
	mode uint64,
	expectedOperation runtimeabi.AsyncFrameNativeOperationV3,
) []byte {
	data := make([]byte, size)
	for index := uint32(0); index < entryCount; index++ {
		offset, _ := runtimeabi.AsyncFrameNativeEntryOffsetV3(index)
		base := asyncFrameNativeFrameDataV3 + int(offset)
		binary.LittleEndian.PutUint64(data[base:base+8], 1)
		binary.LittleEndian.PutUint64(data[base+8:base+16], uint64(0x600000+index*16))
		binary.LittleEndian.PutUint64(data[base+16:base+24], uint64(21+index))
		binary.LittleEndian.PutUint64(data[base+24:base+32], uint64(31+index))
	}
	binary.LittleEndian.PutUint64(
		data[asyncFrameNativeQueryModeDataV3:asyncFrameNativeQueryModeDataV3+8],
		mode,
	)
	binary.LittleEndian.PutUint64(
		data[asyncFrameNativeExpectedOpDataV3:asyncFrameNativeExpectedOpDataV3+8],
		uint64(expectedOperation),
	)
	data[asyncFrameNativeFatalMarkerDataV3] = 'F'
	return data
}

// asyncFrameNativeLinkV3 links main, the P2 object and the four stubs, and
// resolves every call and data displacement.
func asyncFrameNativeLinkV3(
	t *testing.T,
	contract runtimeabi.AsyncFrameNativeContractV3,
	main asyncFrameNativeFragmentV3,
	data []byte,
) *elf.Image {
	t.Helper()
	object, err := BuildAsyncFrameNativeObjectV3(contract)
	if err != nil {
		t.Fatal(err)
	}
	code := append([]byte(nil), main.code...)
	calls := append([]asyncFrameNativeCallPatchV3(nil), main.calls...)
	dataPatches := append([]asyncFrameNativeDataPatchV3(nil), main.data...)
	asyncFrameNativeAlignV3(&code)
	objectBase := len(code)
	code = append(code, object.Code...)
	symbols := make(map[string]int)
	for _, symbol := range object.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			symbols[symbol.Name] = objectBase + int(symbol.Offset)
		}
	}
	for _, reloc := range object.Relocs {
		if reloc.Kind != tobj.RelocCallRel32 {
			t.Fatalf("native async frame relocation kind %d", reloc.Kind)
		}
		calls = append(calls, asyncFrameNativeCallPatchV3{
			at: objectBase + int(reloc.At), target: reloc.Name,
		})
	}
	stubs := []struct {
		name     string
		fragment asyncFrameNativeFragmentV3
	}{
		{runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol,
			asyncFrameNativeQueryStubV3()},
		{runtimeabi.AsyncFrameNativeCleanupEntryV3Symbol,
			asyncFrameNativeCleanupStubV3()},
		{runtimeabi.MemoryRuntimeDropBeginV2Symbol,
			asyncFrameNativeDropBeginStubV3()},
		{runtimeabi.MemoryRuntimeDropFinishV2Symbol,
			asyncFrameNativeDropFinishStubV3(contract.AllocationBytesV3())},
	}
	for _, stub := range stubs {
		asyncFrameNativeAlignV3(&code)
		base := len(code)
		symbols[stub.name] = base
		code = append(code, stub.fragment.code...)
		for _, call := range stub.fragment.calls {
			calls = append(calls, asyncFrameNativeCallPatchV3{
				at: base + call.at, target: call.target,
			})
		}
		for _, patch := range stub.fragment.data {
			dataPatches = append(dataPatches, asyncFrameNativeDataPatchV3{
				at: base + patch.at, target: patch.target,
			})
		}
	}
	for _, call := range calls {
		target, ok := symbols[call.target]
		if !ok {
			t.Fatalf("native async frame target %q is absent", call.target)
		}
		asyncFrameNativePatchRelV3(t, code, call.at, target)
	}
	layout := elf.LinuxX64LayoutV8(len(code), 0, len(data), false)
	dataFromCode := layout.DataOffset - layout.CodeOffset
	for _, patch := range dataPatches {
		asyncFrameNativePatchRelV3(t, code, patch.at, dataFromCode+patch.target)
	}
	return &elf.Image{Code: code, Data: data}
}

func asyncFrameNativeMainV3(
	t *testing.T,
	contract runtimeabi.AsyncFrameNativeContractV3,
	scenario asyncFrameNativeScenarioV3,
) asyncFrameNativeFragmentV3 {
	t.Helper()
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	a.suspendV3(contract.AllocationBytesV3())
	if scenario == asyncFrameNativeSuspendRollbackV3 {
		a.expectStatusV3(runtimeabi.AsyncFrameNativeIdentityMismatchV3)
		a.expectDataV3(asyncFrameNativeQueryCountDataV3, 1)
		a.expectDataV3(
			asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
			runtimeabi.PackAsyncFrameNativeStateV3(
				runtimeabi.AsyncFrameNativeVirginV3,
				0,
			),
		)
		a.expectDataV3(
			asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimHeaderOffsetV3,
			0,
		)
		a.expectDataV3(
			asyncFrameNativeFrameDataV3+runtimeabi.AsyncFrameHeaderOffsetV3,
			0,
		)
		a.exitV3()
		return asyncFrameNativeFragmentV3{
			code: a.e.Buf, calls: a.calls, data: a.data,
		}
	}
	a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
	switch scenario {
	case asyncFrameNativeStaleV3:
		a.claimCallV3(runtimeabi.AsyncFrameNativeResumeV3Symbol,
			asyncFrameNativeGenerationV3+1)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeStaleLeaseV3)
		a.expectResumePairV3(0, 0)
		a.expectDataV3(asyncFrameNativeQueryCountDataV3, 1)
		a.expectDataV3(
			asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
			runtimeabi.PackAsyncFrameNativeStateV3(
				runtimeabi.AsyncFrameNativeSuspendedV3,
				0,
			),
		)
	case asyncFrameNativeDoubleV3:
		a.claimCallV3(runtimeabi.AsyncFrameNativeResumeV3Symbol,
			asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectResumePairV3(asyncFrameNativeDomainV3, asyncFrameNativeAuthorityV3)
		a.claimCallV3(runtimeabi.AsyncFrameNativeResumeV3Symbol,
			asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
		a.expectResumePairV3(0, 0)
		a.claimCallV3(runtimeabi.AsyncFrameNativeFailV3Symbol,
			asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectTerminalV3(3)
	case asyncFrameNativeRaceV3:
		a.claimCallV3(runtimeabi.AsyncFrameNativeResumeV3Symbol,
			asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectResumePairV3(asyncFrameNativeDomainV3, asyncFrameNativeAuthorityV3)
		a.expectDataV3(
			asyncFrameNativeRaceStatusDataV3,
			uint64(runtimeabi.AsyncFrameNativeInvalidStateV3),
		)
		a.claimCallV3(runtimeabi.AsyncFrameNativeDestroyV3Symbol,
			asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectTerminalV3(3)
	case asyncFrameNativeRollbackV3:
		a.claimCallV3(runtimeabi.AsyncFrameNativeResumeV3Symbol,
			asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeIdentityMismatchV3)
		a.expectResumePairV3(0, 0)
		a.expectDataV3(
			asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
			runtimeabi.PackAsyncFrameNativeStateV3(
				runtimeabi.AsyncFrameNativeSuspendedV3,
				0,
			),
		)
		a.claimCallV3(runtimeabi.AsyncFrameNativeResumeV3Symbol,
			asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectResumePairV3(asyncFrameNativeDomainV3, asyncFrameNativeAuthorityV3)
		a.claimCallV3(runtimeabi.AsyncFrameNativeDestroyV3Symbol,
			asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectTerminalV3(4)
	case asyncFrameNativeReleaseOrderV3:
		a.claimCallV3(runtimeabi.AsyncFrameNativeCancelV3Symbol,
			asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectTerminalV3(2)
	case asyncFrameNativeDropFinishFailureV3:
		a.claimCallV3(runtimeabi.AsyncFrameNativeCancelV3Symbol,
			asyncFrameNativeGenerationV3)
		// A return from the post-begin failure path is itself a test failure:
		// exitV3 below exits zero, while this scenario requires fatal exit 70.
	case asyncFrameNativeDropBeginFailureV3:
		a.claimCallV3(runtimeabi.AsyncFrameNativeCancelV3Symbol,
			asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeRollbackFailedV3)
		a.expectDataV3(asyncFrameNativeQueryCountDataV3, 2)
		a.expectDataV3(asyncFrameNativeLedgerDataV3, 3)
		for index, value := range []uint64{3, 2, 1} {
			a.expectDataV3(asyncFrameNativeLedgerDataV3+8+index*8, value)
		}
		a.expectDataV3(
			asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
			runtimeabi.PackAsyncFrameNativeStateV3(
				runtimeabi.AsyncFrameNativePoisonedV3,
				0,
			),
		)
		a.expectDataV3(
			asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimLastStatusOffsetV3,
			uint64(runtimeabi.AsyncFrameNativeRollbackFailedV3),
		)
		a.expectDataV3(
			asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimAllocationTokenOffsetV3,
			asyncFrameNativeTokenV3,
		)
	default:
		t.Fatal("unknown native async frame scenario")
	}
	a.exitV3()
	return asyncFrameNativeFragmentV3{
		code: a.e.Buf, calls: a.calls, data: a.data,
	}
}

// suspendV3 passes the whole allocation, frame plus result cell, as usable.
func (a *asyncFrameNativeTestEmitterV3) suspendV3(usable uint32) {
	a.dataAddressV3(asyncFrameNativeCellDataV3, 7)
	a.dataAddressV3(asyncFrameNativeFrameDataV3, 6)
	asyncFrameNativeImmV3(a.e, 2, asyncFrameNativeTokenV3)
	asyncFrameNativeImmV3(a.e, 1, uint64(usable))
	asyncFrameNativeImmV3(a.e, 8, asyncFrameNativeGenerationV3)
	asyncFrameNativeImmV3(a.e, 9, asyncFrameNativeOwnerV3)
	a.e.SubRspImm32(48)
	asyncFrameNativeImmV3(a.e, 0, asyncFrameNativeOwnerGenV3)
	asyncFrameNativeStoreV3(a.e, 4, 0, 0)
	asyncFrameNativeImmV3(a.e, 0, asyncFrameNativeTaskRowV3)
	asyncFrameNativeStoreV3(a.e, 4, 8, 0)
	asyncFrameNativeImmV3(a.e, 0, asyncFrameNativeMappingV3)
	asyncFrameNativeStoreV3(a.e, 4, 16, 0)
	asyncFrameNativeImmV3(a.e, 0, asyncFrameNativeDomainV3)
	asyncFrameNativeStoreV3(a.e, 4, 24, 0)
	asyncFrameNativeImmV3(a.e, 0, asyncFrameNativeAuthorityV3)
	asyncFrameNativeStoreV3(a.e, 4, 32, 0)
	a.callV3(runtimeabi.AsyncFrameNativeSuspendV3Symbol)
	a.e.AddRspImm32(48)
}

func (a *asyncFrameNativeTestEmitterV3) claimCallV3(name string, generation uint64) {
	a.claimValueCallV3(
		name,
		generation,
		asyncFrameNativeDomainV3,
		asyncFrameNativeResumeValueV3,
	)
}

// claimValueCallV3 calls one claim operation. r8 carries the awaited Int,
// which only resume reads.
func (a *asyncFrameNativeTestEmitterV3) claimValueCallV3(
	name string,
	generation uint64,
	domain uint64,
	value uint64,
) {
	a.dataAddressV3(asyncFrameNativeCellDataV3, 7)
	asyncFrameNativeImmV3(a.e, 6, generation)
	asyncFrameNativeImmV3(a.e, 2, domain)
	asyncFrameNativeImmV3(a.e, 1, asyncFrameNativeAuthorityV3)
	asyncFrameNativeImmV3(a.e, 8, value)
	a.callV3(name)
}

func (a *asyncFrameNativeTestEmitterV3) callV3(name string) {
	a.calls = append(a.calls, asyncFrameNativeCallPatchV3{
		at: a.e.CallRel32(), target: name,
	})
}

func (a *asyncFrameNativeTestEmitterV3) dataAddressV3(target, reg int) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	a.e.Emit(rex, 0x8d, byte(0x05|((reg&7)<<3)), 0, 0, 0, 0)
	a.data = append(a.data, asyncFrameNativeDataPatchV3{
		at: len(a.e.Buf) - 4, target: target,
	})
}

func (a *asyncFrameNativeTestEmitterV3) expectStatusV3(
	status runtimeabi.AsyncFrameNativeStatusV3,
) {
	a.e.CmpEaxImm32(int32(status))
	a.statusFailures = append(a.statusFailures, a.e.JnzRel32())
}

// expectResumePairV3 checks the resume returns: an OK resume returns the
// authority pair and the awaited Int; a refused one returns three zeros.
func (a *asyncFrameNativeTestEmitterV3) expectResumePairV3(domain, authority uint64) {
	value := uint64(0)
	if domain != 0 {
		value = asyncFrameNativeResumeValueV3
	}
	a.expectResumeV3(domain, authority, value)
}

func (a *asyncFrameNativeTestEmitterV3) expectResumeV3(domain, authority, value uint64) {
	for _, check := range [][2]uint64{{2, domain}, {8, authority}, {9, value}} {
		asyncFrameNativeImmV3(a.e, 1, check[1])
		asyncFrameNativeCmpV3(a.e, int(check[0]), 1)
		a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	}
}

func (a *asyncFrameNativeTestEmitterV3) expectDataV3(target int, value uint64) {
	a.dataAddressV3(target, 10)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	asyncFrameNativeImmV3(a.e, 1, value)
	asyncFrameNativeCmpV3(a.e, 0, 1)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
}

func (a *asyncFrameNativeTestEmitterV3) expectTerminalV3(queryCount uint64) {
	a.expectReleaseLogV3(queryCount)
	a.expectDataV3(
		asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(
			runtimeabi.AsyncFrameNativeReleasedV3,
			0,
		),
	)
}

func (a *asyncFrameNativeTestEmitterV3) expectReleaseLogV3(queryCount uint64) {
	a.expectDataV3(asyncFrameNativeQueryCountDataV3, queryCount)
	a.expectDataV3(asyncFrameNativeLedgerDataV3, 5)
	for index, value := range []uint64{3, 2, 1, 100, 101} {
		a.expectDataV3(asyncFrameNativeLedgerDataV3+8+index*8, value)
	}
}

// exitV3 ends main with exit_group, so a run with worker threads ends whole.
func (a *asyncFrameNativeTestEmitterV3) exitV3() {
	a.e.MovEdiImm32(0)
	a.e.MovEaxImm32(231)
	a.e.Syscall()
	statusFailure := len(a.e.Buf)
	a.e.Emit(0x89, 0xc7, 0x83, 0xc7, 0x20)
	a.e.MovEaxImm32(231)
	a.e.Syscall()
	dataFailure := len(a.e.Buf)
	a.e.MovEdiImm32(1)
	a.e.MovEaxImm32(231)
	a.e.Syscall()
	for _, at := range a.statusFailures {
		if err := x64.PatchRel32(a.e.Buf, at, statusFailure); err != nil {
			panic(err)
		}
	}
	for _, at := range a.dataFailures {
		if err := x64.PatchRel32(a.e.Buf, at, dataFailure); err != nil {
			panic(err)
		}
	}
}

func asyncFrameNativeQueryStubV3() asyncFrameNativeFragmentV3 {
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	for reg, value := range map[int]uint64{
		7: asyncFrameNativeDomainV3,
		6: asyncFrameNativeAuthorityV3,
		2: uint64(runtimeabi.MemoryDomainOwnerTaskV2),
		1: asyncFrameNativeOwnerV3,
		8: asyncFrameNativeOwnerGenV3,
		9: asyncFrameNativeTaskRowV3,
	} {
		asyncFrameNativeImmV3(a.e, 0, value)
		asyncFrameNativeCmpV3(a.e, reg, 0)
		a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	}
	asyncFrameNativeLoadV3(a.e, 0, 4, 8)
	asyncFrameNativeImmV3(a.e, 1, asyncFrameNativeMappingV3)
	asyncFrameNativeCmpV3(a.e, 0, 1)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	a.dataAddressV3(asyncFrameNativeQueryCountDataV3, 10)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	a.e.Emit(0x48, 0x83, 0xc0, 0x01)
	asyncFrameNativeStoreV3(a.e, 10, 0, 0)
	asyncFrameNativeMovV3(a.e, 11, 0)
	a.dataAddressV3(asyncFrameNativeQueryModeDataV3, 10)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	asyncFrameNativeImmV3(a.e, 1, 4)
	asyncFrameNativeCmpV3(a.e, 0, 1)
	notSuspendRollback := a.e.JnzRel32()
	asyncFrameNativeImmV3(a.e, 1, 1)
	asyncFrameNativeCmpV3(a.e, 11, 1)
	notFirstSuspend := a.e.JnzRel32()
	a.e.MovEaxImm32(uint32(runtimeabi.AsyncFrameNativeIdentityMismatchV3))
	a.e.Ret()
	continueAfterSuspend := len(a.e.Buf)
	if err := x64.PatchRel32(a.e.Buf, notSuspendRollback, continueAfterSuspend); err != nil {
		panic(err)
	}
	if err := x64.PatchRel32(a.e.Buf, notFirstSuspend, continueAfterSuspend); err != nil {
		panic(err)
	}
	asyncFrameNativeImmV3(a.e, 1, 1)
	asyncFrameNativeCmpV3(a.e, 0, 1)
	notRollback := a.e.JnzRel32()
	asyncFrameNativeImmV3(a.e, 1, 2)
	asyncFrameNativeCmpV3(a.e, 11, 1)
	notFirstRollback := a.e.JnzRel32()
	a.e.MovEaxImm32(uint32(runtimeabi.AsyncFrameNativeIdentityMismatchV3))
	a.e.Ret()
	continueAt := len(a.e.Buf)
	if err := x64.PatchRel32(a.e.Buf, notRollback, continueAt); err != nil {
		panic(err)
	}
	if err := x64.PatchRel32(a.e.Buf, notFirstRollback, continueAt); err != nil {
		panic(err)
	}
	asyncFrameNativeImmV3(a.e, 1, 2)
	asyncFrameNativeCmpV3(a.e, 0, 1)
	notRace := a.e.JnzRel32()
	asyncFrameNativeImmV3(a.e, 1, 2)
	asyncFrameNativeCmpV3(a.e, 11, 1)
	notFirstRace := a.e.JnzRel32()
	a.dataAddressV3(asyncFrameNativeCellDataV3, 7)
	asyncFrameNativeImmV3(a.e, 6, asyncFrameNativeGenerationV3)
	asyncFrameNativeImmV3(a.e, 2, asyncFrameNativeDomainV3)
	asyncFrameNativeImmV3(a.e, 1, asyncFrameNativeAuthorityV3)
	a.e.SubRspImm32(8)
	a.callV3(runtimeabi.AsyncFrameNativeCancelV3Symbol)
	a.e.AddRspImm32(8)
	a.dataAddressV3(asyncFrameNativeRaceStatusDataV3, 10)
	asyncFrameNativeStoreV3(a.e, 10, 0, 0)
	raceContinue := len(a.e.Buf)
	if err := x64.PatchRel32(a.e.Buf, notRace, raceContinue); err != nil {
		panic(err)
	}
	if err := x64.PatchRel32(a.e.Buf, notFirstRace, raceContinue); err != nil {
		panic(err)
	}
	a.e.MovEaxImm32(0)
	a.e.Ret()
	failure := len(a.e.Buf)
	a.e.MovEaxImm32(uint32(runtimeabi.AsyncFrameNativeIdentityMismatchV3))
	a.e.Ret()
	for _, at := range a.dataFailures {
		if err := x64.PatchRel32(a.e.Buf, at, failure); err != nil {
			panic(err)
		}
	}
	return asyncFrameNativeFragmentV3{
		code: a.e.Buf, calls: a.calls, data: a.data,
	}
}

func asyncFrameNativeCleanupStubV3() asyncFrameNativeFragmentV3 {
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	a.dataAddressV3(asyncFrameNativeExpectedOpDataV3, 10)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	asyncFrameNativeCmpV3(a.e, 2, 0)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	a.dataAddressV3(asyncFrameNativeLedgerDataV3, 10)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	asyncFrameNativeMovV3(a.e, 11, 0)
	asyncFrameNativeShiftLeftV3(a.e, 11, 3)
	asyncFrameNativeAddV3(a.e, 11, 10)
	asyncFrameNativeMovV3(a.e, 2, 6)
	a.e.Emit(0x48, 0x83, 0xc2, 0x01)
	asyncFrameNativeStoreV3(a.e, 11, 8, 2)
	a.e.Emit(0x48, 0x83, 0xc0, 0x01)
	asyncFrameNativeStoreV3(a.e, 10, 0, 0)
	asyncFrameNativeMovV3(a.e, 11, 6)
	asyncFrameNativeShiftLeftV3(a.e, 11, 5)
	asyncFrameNativeAddV3(a.e, 11, 7)
	a.e.Emit(0x31, 0xc0)
	asyncFrameNativeStoreV3(
		a.e,
		11,
		runtimeabi.AsyncFrameNativeHeaderBytesV3,
		0,
	)
	a.e.Ret()
	failure := len(a.e.Buf)
	a.e.MovEaxImm32(uint32(runtimeabi.AsyncFrameNativeCorruptV3))
	a.e.Ret()
	for _, at := range a.dataFailures {
		if err := x64.PatchRel32(a.e.Buf, at, failure); err != nil {
			panic(err)
		}
	}
	return asyncFrameNativeFragmentV3{code: a.e.Buf, data: a.data}
}

func asyncFrameNativeDropBeginStubV3() asyncFrameNativeFragmentV3 {
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	asyncFrameNativeValidateDropArgsV3(a)
	a.dataAddressV3(asyncFrameNativeQueryModeDataV3, 10)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	asyncFrameNativeImmV3(a.e, 1, 5)
	asyncFrameNativeCmpV3(a.e, 0, 1)
	beginOK := a.e.JnzRel32()
	a.e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	a.e.Ret()
	if err := x64.PatchRel32(a.e.Buf, beginOK, len(a.e.Buf)); err != nil {
		panic(err)
	}
	asyncFrameNativeLogMarkerV3(a, 100)
	a.e.MovEaxImm32(0)
	a.e.Ret()
	asyncFrameNativeFinishStubFailuresV3(a)
	return asyncFrameNativeFragmentV3{code: a.e.Buf, data: a.data}
}

// The finish stub proves the whole allocation, result cell included, is zero
// when the frame is released.
func asyncFrameNativeDropFinishStubV3(allocationBytes uint32) asyncFrameNativeFragmentV3 {
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	asyncFrameNativeValidateDropArgsV3(a)
	a.dataAddressV3(
		asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		10,
	)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	asyncFrameNativeImmV3(
		a.e,
		1,
		runtimeabi.PackAsyncFrameNativeStateV3(
			runtimeabi.AsyncFrameNativeFinalizingV3,
			0,
		),
	)
	asyncFrameNativeCmpV3(a.e, 0, 1)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	a.e.Emit(0x31, 0xc0)
	a.e.MovEcxImm32(allocationBytes / 8)
	a.e.Emit(0xfc, 0xf3, 0x48, 0xaf)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	asyncFrameNativeLogMarkerV3(a, 101)
	a.expectDataV3(asyncFrameNativeLedgerDataV3, 5)
	for index, value := range []uint64{3, 2, 1, 100, 101} {
		a.expectDataV3(asyncFrameNativeLedgerDataV3+8+index*8, value)
	}
	a.dataAddressV3(asyncFrameNativeQueryModeDataV3, 10)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	asyncFrameNativeImmV3(a.e, 1, 3)
	asyncFrameNativeCmpV3(a.e, 0, 1)
	finishOK := a.e.JnzRel32()
	a.dataAddressV3(asyncFrameNativeFatalMarkerDataV3, 6)
	a.e.MovEdiImm32(1)
	a.e.MovEdxImm32(1)
	a.e.MovEaxImm32(1)
	a.e.Syscall()
	a.e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	a.e.Ret()
	if err := x64.PatchRel32(a.e.Buf, finishOK, len(a.e.Buf)); err != nil {
		panic(err)
	}
	a.e.MovEaxImm32(0)
	a.e.Ret()
	asyncFrameNativeFinishStubFailuresV3(a)
	return asyncFrameNativeFragmentV3{code: a.e.Buf, data: a.data}
}

func asyncFrameNativeValidateDropArgsV3(a *asyncFrameNativeTestEmitterV3) {
	a.dataAddressV3(asyncFrameNativeFrameDataV3, 10)
	asyncFrameNativeCmpV3(a.e, 7, 10)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	for reg, value := range map[int]uint64{
		6: asyncFrameNativeTokenV3,
		2: asyncFrameNativeDomainV3,
		1: asyncFrameNativeAuthorityV3,
	} {
		asyncFrameNativeImmV3(a.e, 0, value)
		asyncFrameNativeCmpV3(a.e, reg, 0)
		a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	}
}

func asyncFrameNativeLogMarkerV3(a *asyncFrameNativeTestEmitterV3, marker uint64) {
	a.dataAddressV3(asyncFrameNativeLedgerDataV3, 10)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	asyncFrameNativeMovV3(a.e, 11, 0)
	asyncFrameNativeShiftLeftV3(a.e, 11, 3)
	asyncFrameNativeAddV3(a.e, 11, 10)
	asyncFrameNativeImmV3(a.e, 1, marker)
	asyncFrameNativeStoreV3(a.e, 11, 8, 1)
	a.e.Emit(0x48, 0x83, 0xc0, 0x01)
	asyncFrameNativeStoreV3(a.e, 10, 0, 0)
}

func asyncFrameNativeFinishStubFailuresV3(a *asyncFrameNativeTestEmitterV3) {
	failure := len(a.e.Buf)
	a.e.MovEaxImm32(uint32(runtimeabi.AsyncFrameNativeCorruptV3))
	a.e.Ret()
	for _, at := range a.dataFailures {
		if err := x64.PatchRel32(a.e.Buf, at, failure); err != nil {
			panic(err)
		}
	}
}

func asyncFrameNativeImmV3(e *x64.Emitter, reg int, value uint64) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	e.Emit(rex, byte(0xb8|(reg&7)))
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.Emit(raw[:]...)
}

func asyncFrameNativeMemV3(
	e *x64.Emitter,
	op byte,
	reg int,
	base int,
	disp int32,
) {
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

func asyncFrameNativeLoadV3(e *x64.Emitter, reg, base int, disp int32) {
	asyncFrameNativeMemV3(e, 0x8b, reg, base, disp)
}

func asyncFrameNativeStoreV3(e *x64.Emitter, base int, disp int32, reg int) {
	asyncFrameNativeMemV3(e, 0x89, reg, base, disp)
}

func asyncFrameNativeRRV3(e *x64.Emitter, op byte, dst, src int) {
	rex := byte(0x48)
	if src >= 8 {
		rex |= 4
	}
	if dst >= 8 {
		rex |= 1
	}
	e.Emit(rex, op, byte(0xc0|((src&7)<<3)|(dst&7)))
}

func asyncFrameNativeMovV3(e *x64.Emitter, dst, src int) {
	asyncFrameNativeRRV3(e, 0x89, dst, src)
}

func asyncFrameNativeCmpV3(e *x64.Emitter, lhs, rhs int) {
	asyncFrameNativeRRV3(e, 0x39, lhs, rhs)
}

func asyncFrameNativeAddV3(e *x64.Emitter, dst, src int) {
	asyncFrameNativeRRV3(e, 0x01, dst, src)
}

func asyncFrameNativeShiftLeftV3(e *x64.Emitter, reg int, shift byte) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	e.Emit(rex, 0xc1, byte(0xe0|(reg&7)), shift)
}

func asyncFrameNativeAlignV3(code *[]byte) {
	for len(*code)%16 != 0 {
		*code = append(*code, 0x90)
	}
}

func asyncFrameNativePatchRelV3(t *testing.T, code []byte, at, target int) {
	t.Helper()
	delta := int64(target) - int64(at+4)
	if at < 0 || at+4 > len(code) || delta < -1<<31 || delta > 1<<31-1 {
		t.Fatal("native async frame displacement is out of range")
	}
	binary.LittleEndian.PutUint32(code[at:at+4], uint32(int32(delta)))
}

func asyncFrameNativeProofDigestV3(value string) [32]byte {
	return sha256.Sum256([]byte(value))
}

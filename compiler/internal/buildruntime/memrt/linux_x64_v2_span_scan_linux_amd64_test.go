//go:build linux && amd64

package memrt

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/rand"
	"os/exec"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	spanScanTableLocalForTest  int32 = -8
	spanScanRecordLocalForTest int32 = -16
	spanScanCountLocalForTest  int32 = -24
	spanScanChunkForTest             = 200
	spanScanMmapFailureForTest       = 255
	// 1280-byte blocks give 51 records per small span: three whole scan
	// groups and a three-record remainder.
	spanScanNeighborClassForTest = 1280
)

type spanScanWriteForTest struct {
	index int
	value uint64
}

type spanScanScenarioForTest struct {
	count   int
	current int
	base    uint64
	writes  []spanScanWriteForTest
}

// wantOccupied is the reference model: a span is occupied when any record
// other than the current one, below the block count, has a nonzero state
// dword. The generation in the high dword never matters.
func (s spanScanScenarioForTest) wantOccupied() bool {
	table := s.table()
	for index := 0; index < s.count; index++ {
		if index != s.current && uint32(table[index]) != 0 {
			return true
		}
	}
	return false
}

func (s spanScanScenarioForTest) table() []uint64 {
	table := make([]uint64, linuxX64MemorySpanBlockRecordsPerSpan)
	for index := range table {
		table[index] = s.base
	}
	for _, write := range s.writes {
		table[write.index] = write.value
	}
	return table
}

func TestLinuxX64SpanCacheScanGroupGeometryIsExact(t *testing.T) {
	// The scan masks with a sign-extended imm8 of -128 and addresses each
	// group record with an 8-bit displacement, so the group must stay
	// exactly 128 bytes of 8-byte records.
	if spanRecordScanGroupBytes != 128 || linuxX64MemorySpanBlockRecordBytes != 8 {
		t.Fatalf(
			"scan group = %d bytes of %d-byte records, want 128 of 8",
			spanRecordScanGroupBytes,
			linuxX64MemorySpanBlockRecordBytes,
		)
	}
}

func TestLinuxX64SpanScanProviderContractsAndObjectDigests(t *testing.T) {
	validateProvider := func(object *tobj.Object) error {
		_, err := ValidateProviderObject(object)
		return err
	}
	for _, test := range []struct {
		name     string
		build    func() (*tobj.Object, error)
		validate func(*tobj.Object) error
	}{
		{"v1", BuildLinuxX64Object, validateProvider},
		{"v2-full", BuildLinuxX64V2FullObject, validateProvider},
		{"maintenance", BuildLinuxX64MaintenanceObject, ValidateMaintenanceObject},
		{"surface-maintenance", BuildLinuxX64SurfaceMaintenanceObject, ValidateMaintenanceObject},
		{"actor-maintenance", func() (*tobj.Object, error) {
			return BuildLinuxX64ActorMaintenanceObject(false)
		}, ValidateMaintenanceObject},
		{"actor-surface-maintenance", func() (*tobj.Object, error) {
			return BuildLinuxX64ActorMaintenanceObject(true)
		}, ValidateMaintenanceObject},
	} {
		t.Run(test.name, func(t *testing.T) {
			object, err := test.build()
			if err != nil {
				t.Fatal(err)
			}
			if err := test.validate(object); err != nil {
				t.Fatal(err)
			}
			wire, err := tobj.MarshalObject(object)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("span-scan-object %s bytes=%d sha256=%x", test.name, len(wire), sha256.Sum256(wire))
			if test.name == "v2-full" {
				instructions, fields := spanScanProviderInstructionInventoryForTest(t, object)
				t.Logf("full-provider-geometry code_bytes=%d bridge=%x "+
					"instructions=%d pc_fields=%d relocations=%d",
					len(object.Code), object.Code[89:94], instructions, fields, len(object.Relocs))
			}
		})
	}
}

// Recompute source geometry for exact trusted-unit restamps. This checks every
// reachable instruction from every Code symbol without changing any validator.
func spanScanProviderInstructionInventoryForTest(t *testing.T, object *tobj.Object) (int, int) {
	t.Helper()
	work := make([]int, 0, len(object.Symbols))
	for _, symbol := range object.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			work = append(work, int(symbol.Offset))
		}
	}
	seen := make(map[int]bool)
	byteOwner := make([]int, len(object.Code))
	for index := range byteOwner {
		byteOwner[index] = -1
	}
	fields := 0
	for len(work) != 0 {
		at := work[len(work)-1]
		work = work[:len(work)-1]
		if at < 0 || at >= len(object.Code) {
			t.Fatalf("source control leaves Code at %d", at)
		}
		if seen[at] {
			continue
		}
		if byteOwner[at] >= 0 && byteOwner[at] != at {
			t.Fatalf("source control enters instruction %d at %d", byteOwner[at], at)
		}
		seen[at] = true
		inst, err := x64decode.Decode(object.Code[at:])
		if err != nil || inst.Len < 1 || inst.Len > 15 || at+inst.Len > len(object.Code) {
			t.Fatalf("source instruction %d: %+v, %v", at, inst, err)
		}
		next := at + inst.Len
		for position := at; position < next; position++ {
			if byteOwner[position] >= 0 && byteOwner[position] != at {
				t.Fatalf("source instructions overlap at %d", position)
			}
			byteOwner[position] = at
		}
		if inst.PCRel != 0 {
			field := at + inst.PCRelOff
			if inst.PCRelOff < 0 || inst.PCRel < 1 || field+inst.PCRel > next {
				t.Fatalf("malformed source PC-relative field at %d", at)
			}
			fields++
		}
		if rel, direct := inst.Args[0].Relative(); direct {
			work = append(work, next+int(rel))
		}
		if inst.Op != x64decode.OpJMP && inst.Op != x64decode.OpRET &&
			inst.Op != x64decode.OpUD2 && inst.Op != x64decode.OpHLT && next < len(object.Code) {
			work = append(work, next)
		}
	}
	return len(seen), fields
}

func TestLinuxX64SpanCacheScanMatchesReferenceModel(t *testing.T) {
	scenarios := spanScanScenariosForTest()
	occupied := 0
	for _, scenario := range scenarios {
		if scenario.wantOccupied() {
			occupied++
		}
	}
	if occupied == 0 || occupied == len(scenarios) {
		t.Fatalf("scenario set is one-sided: %d of %d occupied", occupied, len(scenarios))
	}
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	candidate = addLifecycleRootProbeForTest(candidate)
	for start := 0; start < len(scenarios); start += spanScanChunkForTest {
		end := min(start+spanScanChunkForTest, len(scenarios))
		runSpanScanChunkForTest(
			t,
			candidate,
			scenarios[start:end],
			fmt.Sprintf("span-scan-%d", start),
		)
	}
}

func TestLinuxX64SpanCacheReleaseKeepsSpanUnderLiveNeighbor(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	runWorkerNativeMainForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		spanScanLiveNeighborObjectForTest(),
		"span-scan-live-neighbor",
	)
}

func spanScanScenariosForTest() []spanScanScenarioForTest {
	const freeWithGeneration = uint64(9) << 32
	const currentValue = uint64(5)<<32 |
		uint64(linuxX64MemoryDirectStateDropping|linuxX64MemoryDirectStateRemoteLeased)
	states := []uint64{
		uint64(linuxX64MemoryDirectStateLive),
		uint64(linuxX64MemoryDirectStateDropping),
		uint64(linuxX64MemoryDirectStateRemotePending),
		uint64(linuxX64MemoryDirectStateDropping | linuxX64MemoryDirectStateRemoteLeased),
		0x80000000,
		0x00000100,
	}
	scenario := func(count, current int, base uint64) spanScanScenarioForTest {
		writes := []spanScanWriteForTest{{current, currentValue}}
		// Records at and past the block count are outside the span and
		// must never be read as neighbors.
		if count < linuxX64MemorySpanBlockRecordsPerSpan {
			writes = append(
				writes,
				spanScanWriteForTest{count, uint64(linuxX64MemoryDirectStateLive)},
				spanScanWriteForTest{
					linuxX64MemorySpanBlockRecordsPerSpan - 1,
					uint64(linuxX64MemoryDirectStateLive),
				},
			)
		}
		return spanScanScenarioForTest{count: count, current: current, base: base, writes: writes}
	}
	inRange := func(count, current int, values ...int) []int {
		seen := map[int]bool{}
		result := make([]int, 0, len(values))
		for _, value := range values {
			if value < 0 || value >= count || value == current || seen[value] {
				continue
			}
			seen[value] = true
			result = append(result, value)
		}
		return result
	}

	scenarios := make([]spanScanScenarioForTest, 0, 640)
	stateIndex := 0
	for _, count := range []int{1, 2, 15, 16, 17, 33, 51, 63, 1365, 2048, 4096} {
		currents := inRange(count, -1, 0, count-1, count/2, 15, 16, 17)
		for _, current := range currents {
			for _, base := range []uint64{0, freeWithGeneration} {
				scenarios = append(scenarios, scenario(count, current, base))
			}
			lives := inRange(
				count, current,
				0, current-1, current+1, count-1, count-2, count-17,
				15, 16, 127, 128,
			)
			for _, live := range lives {
				occupied := scenario(count, current, freeWithGeneration)
				occupied.writes = append(
					occupied.writes,
					spanScanWriteForTest{live, uint64(stateIndex+1)<<32 | states[stateIndex%len(states)]},
				)
				stateIndex++
				scenarios = append(scenarios, occupied)
			}
		}
	}

	random := rand.New(rand.NewSource(0x5ca9))
	blockCounts := make([]int, 0, 45)
	for _, sizeClass := range runtimeabi.WorkerSpanHeapV2SizeClasses() {
		spanBytes := runtimeabi.WorkerSpanHeapV2SmallSpanBytes
		if sizeClass > runtimeabi.WorkerSpanHeapV2SmallMaxBytes {
			spanBytes = runtimeabi.WorkerSpanHeapV2MediumSpanBytes
		}
		stride := (sizeClass + runtimeabi.WorkerSpanHeapV2Alignment - 1) &^
			(runtimeabi.WorkerSpanHeapV2Alignment - 1)
		blockCounts = append(blockCounts, int(uint64(spanBytes)/stride))
	}
	for range 120 {
		count := blockCounts[random.Intn(len(blockCounts))]
		current := random.Intn(count)
		base := uint64(0)
		if random.Intn(2) == 1 {
			base = freeWithGeneration
		}
		randomScenario := scenario(count, current, base)
		for range random.Intn(3) {
			live := random.Intn(count)
			if live == current {
				continue
			}
			randomScenario.writes = append(
				randomScenario.writes,
				spanScanWriteForTest{live, states[random.Intn(len(states))]},
			)
		}
		scenarios = append(scenarios, randomScenario)
	}
	return scenarios
}

func runSpanScanChunkForTest(
	t *testing.T,
	candidate *tobj.Object,
	scenarios []spanScanScenarioForTest,
	name string,
) {
	t.Helper()
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		candidate,
		spanScanScenarioObjectForTest(scenarios),
		name,
	)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if err == nil {
		return
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code := exitErr.ExitCode()
		if code >= 1 && code <= len(scenarios) {
			scenario := scenarios[code-1]
			t.Fatalf(
				"%s: native scan disagrees with the model for count=%d current=%d "+
					"base=%#x writes=%v (model occupied=%v)",
				name,
				scenario.count,
				scenario.current,
				scenario.base,
				scenario.writes,
				scenario.wantOccupied(),
			)
		}
	}
	t.Fatalf("%s: %v; output=%q", name, err, output)
}

// spanScanScenarioObjectForTest runs the production scan once per scenario
// over one mmapped 4096-record table and exits with the 1-based index of the
// first scenario whose answer differs from the reference model.
func spanScanScenarioObjectForTest(scenarios []spanScanScenarioForTest) *tobj.Object {
	if len(scenarios) >= spanScanMmapFailureForTest {
		panic("too many span scan scenarios for one exit status")
	}
	e := &x64.Emitter{}
	doneJumps := make([]int, 0, len(scenarios)+1)
	emitWorkerTestPrologue(e)
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(32)
	emitLifecycleMmapForTest(
		e,
		linuxX64MemorySpanBlockRecordsPerSpan*linuxX64MemorySpanBlockRecordBytes,
	)
	emitLifecycleMmapCheckForTest(e, spanScanMmapFailureForTest, &doneJumps)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	for index, scenario := range scenarios {
		emitSpanScanScenarioForTest(e, scenario, uint32(index+1), &doneJumps)
	}
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.Leave()
	emitWorkerTestRestoreAndReturn(e)
	return memoryRuntimeMainObjectForTest(e.Buf, nil)
}

func emitSpanScanScenarioForTest(
	e *x64.Emitter,
	scenario spanScanScenarioForTest,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.Emit(0xb9)             // mov ecx, records
	emitWorkerUint32ForTest(e, linuxX64MemorySpanBlockRecordsPerSpan)
	e.MovRaxImm64(scenario.base)
	e.Emit(0xf3, 0x48, 0xab) // rep stosq
	for _, write := range scenario.writes {
		e.MovRaxImm64(write.value)
		e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
		e.AddRdiImm32(int32(write.index * linuxX64MemorySpanBlockRecordBytes))
		e.MovMem64RdiDispRax(0)
	}
	e.Emit(0x4c, 0x89, 0xe0) // mov rax, r12
	e.MovMem64RbpDispRax(spanScanTableLocalForTest)
	e.AddRaxImm32(int32(scenario.current * linuxX64MemorySpanBlockRecordBytes))
	e.MovMem64RbpDispRax(spanScanRecordLocalForTest)
	e.MovEaxImm32(uint32(scenario.count))
	e.MovMem64RbpDispRax(spanScanCountLocalForTest)

	occupied := emitSpanOtherRecordsOccupiedScan(
		e,
		spanScanTableLocalForTest,
		spanScanRecordLocalForTest,
		spanScanCountLocalForTest,
	)
	if scenario.wantOccupied() {
		emitLifecycleFailureForTest(e, failureCode, doneJumps)
		nextAt := len(e.Buf)
		for _, jump := range occupied {
			patchMemoryRuntimeJump(e, jump, nextAt)
		}
		return
	}
	emptyAt := e.JmpRel32()
	occupiedAt := len(e.Buf)
	for _, jump := range occupied {
		patchMemoryRuntimeJump(e, jump, occupiedAt)
	}
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
}

// spanScanLiveNeighborObjectForTest fills one 51-block span, then releases
// every block but one through the real drop path. The kept block holds a
// marker byte that must survive each release: a wrong empty verdict would
// madvise and PROT_NONE the span under it. The first round keeps the last
// block (upper range, both its group and remainder parts); the second keeps
// block zero (lower range).
func spanScanLiveNeighborObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 512)
	doneJumps := make([]int, 0, 512)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(32)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2111, 0x5511, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 3, &doneJumps)
	e.MovR15Rax()

	blocks := int(runtimeabi.WorkerSpanHeapV2SmallSpanBytes / spanScanNeighborClassForTest)
	keepLast := make([]int, 0, blocks-1)
	keepFirst := make([]int, 0, blocks-1)
	for index := 0; index < blocks-1; index++ {
		keepLast = append(keepLast, index)
		keepFirst = append(keepFirst, blocks-1-index)
	}
	emitSpanScanNeighborRoundForTest(e, &relocs, blocks, blocks-1, keepLast, 10, &doneJumps)
	emitSpanScanNeighborRoundForTest(e, &relocs, blocks, 0, keepFirst, 20, &doneJumps)
	emitDirectRootQwordCheckForTest(
		e, uint32(linuxX64MemoryRootLiveCountOffset), 0, 30, &doneJumps,
	)
	emitDirectDetachAndShutdownForTest(e, &relocs, 31, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitSpanScanNeighborRoundForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	blocks int,
	keep int,
	order []int,
	failureCode uint32,
	doneJumps *[]int,
) {
	for index := 0; index < blocks; index++ {
		emitDirectAllocateForTest(e, relocs, spanScanNeighborClassForTest, 16)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode, doneJumps,
		)
		e.Emit(0x48, 0x8b, 0x04, 0x24) // mov rax, [rsp]
		e.Emit(0xc6, 0x00, 0x5a)       // mov byte [rax], 0x5a
		emitRemoteStoreSharedRecordForTest(e, index)
	}
	// Every block must come from the same span, or the round proves nothing.
	e.Emit(0x49, 0x8b, 0x87) // mov rax, [r15+last payload]
	emitWorkerUint32ForTest(e, uint32((blocks-1)*16))
	e.Emit(0x49, 0x2b, 0x07) // sub rax, [r15]
	e.CmpRaxImm32(int32((blocks - 1) * spanScanNeighborClassForTest))
	sameSpanAt := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode+1, doneJumps)
	patchMemoryRuntimeJump(e, sameSpanAt, len(e.Buf))

	for _, index := range order {
		emitRemoteLoadSharedRecordForTest(e, index)
		emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode+2, doneJumps,
		)
		emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
		emitLifecycleStatusCheckForTest(
			e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode+3, doneJumps,
		)
		e.Emit(0x49, 0x8b, 0x87) // mov rax, [r15+kept payload]
		emitWorkerUint32ForTest(e, uint32(keep*16))
		e.Emit(0x80, 0x38, 0x5a) // cmp byte [rax], 0x5a
		markerAt := e.JzRel32()
		emitLifecycleFailureForTest(e, failureCode+4, doneJumps)
		patchMemoryRuntimeJump(e, markerAt, len(e.Buf))
	}
	emitRemoteLoadSharedRecordForTest(e, keep)
	emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode+5, doneJumps,
	)
	emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(
		e, runtimeabi.MemoryRuntimeV2StatusOK, failureCode+6, doneJumps,
	)
}

//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	childDomainFixtureArenaV2     = uint64(0x10000000)
	childDomainFixtureCounterV2   = uint64(0x20000000)
	childDomainFixtureMessageV2   = uint64(0x30000000)
	childDomainFixtureGenV2       = uint64(0x20000000b)
	childDomainFixtureMappingV2   = uint64(0x100000007)
	childDomainFixtureDomainV2    = uint64(0x0000000300000005)
	childDomainFixtureAuthorityV2 = uint64(0x0000000700000009)
	childDomainFixtureProcessV2   = runtimeabi.MemoryProcessRootDomainHandleV2
)

// childDomainFakeV2 replaces the three Memory providers with argument-checking
// fakes so the provider-refusal and process-pair paths can be forced.
type childDomainFakeV2 struct {
	kind        actorprogram.EntryKindV1
	entry       string
	handle      uint64
	generation  uint64
	row         []byte
	openStatus  uint64
	outPair     [2]uint64
	slotPair    [2]uint64
	queryStatus uint64
	closeStatus uint64
	closeClears bool
	fatal       bool
	want        [3]uint64 // RAX, RDX, RCX
	wantRow     []byte
	wantCalls   [3]uint64 // open, query, close
}

func childDomainFixtureRowV2(kind actorprogram.EntryKindV1, handle uint64, state uint64) []byte {
	row := make([]byte, 896)
	put := func(offset int, value uint64) {
		binary.LittleEndian.PutUint64(row[offset:], value)
	}
	put(0, childDomainFixtureGenV2)
	put(8, uint64(41)<<16|1)
	put(280, uint64(kind-1))
	put(640, uint64(3)<<8|state)
	put(648, childDomainFixtureGenV2)
	if state == childDomainRequestedV2 {
		put(8, uint64(41)<<16|0x1c7)
		put(464, childDomainFixtureDomainV2)
		put(472, childDomainFixtureAuthorityV2)
		put(656, handle)
		put(664, childDomainFixtureGenV2)
		for offset := 832; offset < 896; offset += 8 {
			put(offset, 0x5a5a5a5a00000000|uint64(offset)) // digest bytes
		}
	}
	return row
}

func childDomainOpenFakeV2(
	kind actorprogram.EntryKindV1, handle uint64, name string,
) childDomainFakeV2 {
	reserved := uint64(1)
	if kind == actorprogram.EntryKindTaskV1 {
		reserved = 6
	}
	f := childDomainFakeV2{
		kind: kind, entry: "open", handle: handle, generation: childDomainFixtureGenV2,
		row:       childDomainFixtureRowV2(kind, handle, reserved),
		outPair:   [2]uint64{childDomainFixtureDomainV2, childDomainFixtureAuthorityV2},
		slotPair:  [2]uint64{childDomainFixtureDomainV2, childDomainFixtureAuthorityV2},
		want:      [3]uint64{0, childDomainFixtureDomainV2, childDomainFixtureAuthorityV2},
		wantCalls: [3]uint64{1, 1, 0},
	}
	f.wantRow = append([]byte(nil), f.row...)
	binary.LittleEndian.PutUint64(f.wantRow[464:], childDomainFixtureDomainV2)
	binary.LittleEndian.PutUint64(f.wantRow[472:], childDomainFixtureAuthorityV2)
	stale := func() {
		f.outPair, f.slotPair = [2]uint64{}, [2]uint64{}
		f.want = [3]uint64{uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle), 0, 0}
		f.wantRow, f.wantCalls = nil, [3]uint64{}
	}
	switch name {
	case "ok":
	case "provider_refused":
		f.openStatus, f.outPair, f.slotPair = 4, [2]uint64{}, [2]uint64{}
		f.want, f.wantRow, f.wantCalls = [3]uint64{4, 0, 0}, nil, [3]uint64{1, 0, 0}
	case "process_pair":
		f.outPair = [2]uint64{childDomainFixtureProcessV2, childDomainFixtureProcessV2}
		f.slotPair = f.outPair
		f.fatal, f.wantCalls = true, [3]uint64{1, 0, 0}
	case "process_authority_half":
		f.outPair[1], f.slotPair[1] = childDomainFixtureProcessV2, childDomainFixtureProcessV2
		f.fatal, f.wantCalls = true, [3]uint64{1, 0, 0}
	case "zero_authority_half":
		f.outPair[1], f.slotPair[1] = 0, 0
		f.fatal, f.wantCalls = true, [3]uint64{1, 0, 0}
	case "slot_differs":
		f.slotPair[1]++
		f.fatal, f.wantCalls = true, [3]uint64{1, 0, 0}
	case "refused_but_published":
		f.openStatus, f.outPair = 15, [2]uint64{}
		f.fatal, f.wantCalls = true, [3]uint64{1, 0, 0}
	case "refused_but_returned":
		f.openStatus, f.slotPair = 15, [2]uint64{}
		f.fatal, f.wantCalls = true, [3]uint64{1, 0, 0}
	case "query_refused":
		f.queryStatus, f.fatal = uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle), true
	case "stale_generation":
		stale()
		f.generation++
	case "already_bound":
		stale()
		binary.LittleEndian.PutUint64(f.row[472:], childDomainFixtureAuthorityV2)
	case "not_reserved":
		stale()
		binary.LittleEndian.PutUint64(f.row[640:], uint64(3)<<8|(reserved+1))
	case "zero_epoch":
		stale()
		binary.LittleEndian.PutUint64(f.row[640:], reserved)
	case "not_initializing":
		stale()
		binary.LittleEndian.PutUint64(f.row[8:], uint64(41)<<16|2)
	case "foreign_variant":
		stale()
		binary.LittleEndian.PutUint64(f.row[280:], uint64(2-kind))
	case "union_generation":
		stale()
		binary.LittleEndian.PutUint64(f.row[648:], childDomainFixtureGenV2+1)
	case "handle_zero", "handle_overflow":
		stale()
		f.want[0] = uint64(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		f.handle = 0
		if name == "handle_overflow" {
			f.handle = 4097
		}
	case "allocation_record":
		f.outPair, f.slotPair = [2]uint64{}, [2]uint64{}
		offset := 640 + 56
		if kind == actorprogram.EntryKindTaskV1 {
			offset = 640 + 120
		}
		binary.LittleEndian.PutUint64(f.row[offset:], 1)
		f.fatal, f.wantCalls = true, [3]uint64{}
	default:
		panic(name)
	}
	return f
}

func childDomainCloseFakeV2(
	kind actorprogram.EntryKindV1, handle uint64, name string,
) childDomainFakeV2 {
	f := childDomainFakeV2{
		kind: kind, entry: "close", handle: handle, generation: childDomainFixtureGenV2,
		row:         childDomainFixtureRowV2(kind, handle, childDomainRequestedV2),
		closeClears: true, wantCalls: [3]uint64{0, 0, 1},
	}
	f.wantRow = make([]byte, 896)
	copy(f.wantRow, f.row[:640])
	binary.LittleEndian.PutUint64(f.wantRow[464:], 0)
	binary.LittleEndian.PutUint64(f.wantRow[472:], 0)
	binary.LittleEndian.PutUint64(f.wantRow[640:], uint64(3)<<8)
	retry := func(status runtimeabi.MemoryRuntimeV2StatusCode) {
		f.closeStatus, f.closeClears = uint64(status), false
		f.want, f.wantRow = [3]uint64{uint64(status), 0, 0}, nil
	}
	stale := func() {
		f.want = [3]uint64{uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle), 0, 0}
		f.wantRow, f.wantCalls = nil, [3]uint64{}
	}
	switch name {
	case "ok":
	case "not_empty_retry":
		retry(runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty)
	case "busy_retry":
		retry(runtimeabi.MemoryRuntimeV2StatusBusy)
	case "stale_status":
		f.closeStatus, f.closeClears, f.fatal = 10, false, true
	case "detail_status":
		f.closeStatus = uint64(1)<<32 | uint64(runtimeabi.MemoryRuntimeV2StatusBusy)
		f.closeClears, f.fatal = false, true
	case "ok_pair_retained":
		f.closeClears, f.fatal = false, true
	case "retry_pair_cleared":
		f.closeStatus, f.fatal = uint64(runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty), true
	case "process_pair":
		binary.LittleEndian.PutUint64(f.row[464:], childDomainFixtureProcessV2)
		binary.LittleEndian.PutUint64(f.row[472:], childDomainFixtureProcessV2)
		f.fatal, f.wantCalls = true, [3]uint64{}
	case "mixed_pair":
		binary.LittleEndian.PutUint64(f.row[472:], 0)
		f.fatal, f.wantCalls = true, [3]uint64{}
	case "zero_pair":
		binary.LittleEndian.PutUint64(f.row[464:], 0)
		binary.LittleEndian.PutUint64(f.row[472:], 0)
		f.fatal, f.wantCalls = true, [3]uint64{}
	case "allocation_record":
		binary.LittleEndian.PutUint64(f.row[640+88:], 1)
		f.fatal, f.wantCalls = true, [3]uint64{}
	case "already_claimed":
		stale()
		binary.LittleEndian.PutUint64(f.row[640:], uint64(3)<<8|childDomainClaimedV2)
	case "stale_generation":
		stale()
		f.generation++
	case "foreign_ref":
		stale()
		binary.LittleEndian.PutUint64(f.row[656:], handle+1)
	default:
		panic(name)
	}
	return f
}

func childDomainRollbackFakeV2(
	kind actorprogram.EntryKindV1, handle uint64, name string,
) childDomainFakeV2 {
	state := uint64(1)
	if kind == actorprogram.EntryKindTaskV1 {
		state = 6
	}
	if name == "rolling_back" {
		state = 12
	}
	f := childDomainFakeV2{
		kind: kind, entry: "rollback", handle: handle, generation: childDomainFixtureGenV2,
		row:         childDomainFixtureRowV2(kind, handle, state),
		closeClears: true, wantCalls: [3]uint64{0, 0, 1},
	}
	binary.LittleEndian.PutUint64(f.row[464:], childDomainFixtureDomainV2)
	binary.LittleEndian.PutUint64(f.row[472:], childDomainFixtureAuthorityV2)
	binary.LittleEndian.PutUint64(f.row[656:], handle)
	f.wantRow = make([]byte, 896)
	copy(f.wantRow, f.row[:640])
	binary.LittleEndian.PutUint64(f.wantRow[464:], 0)
	binary.LittleEndian.PutUint64(f.wantRow[472:], 0)
	binary.LittleEndian.PutUint64(f.wantRow[640:], uint64(3)<<8)
	switch name {
	case "ok", "rolling_back":
	case "busy_is_fatal":
		f.closeStatus, f.closeClears, f.fatal = 15, false, true
	case "zero_pair":
		binary.LittleEndian.PutUint64(f.row[464:], 0)
		binary.LittleEndian.PutUint64(f.row[472:], 0)
		f.want = [3]uint64{uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle), 0, 0}
		f.wantRow, f.wantCalls = nil, [3]uint64{}
	case "process_pair":
		binary.LittleEndian.PutUint64(f.row[464:], childDomainFixtureProcessV2)
		binary.LittleEndian.PutUint64(f.row[472:], childDomainFixtureProcessV2)
		f.fatal, f.wantCalls = true, [3]uint64{}
	default:
		panic(name)
	}
	return f
}

func TestChildDomainBindingV2NativeOpen(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		for _, name := range []string{
			"ok", "provider_refused", "process_pair", "process_authority_half",
			"zero_authority_half", "slot_differs", "refused_but_published",
			"refused_but_returned", "query_refused", "stale_generation", "already_bound",
			"not_reserved", "zero_epoch", "not_initializing", "foreign_variant",
			"union_generation", "handle_zero", "handle_overflow", "allocation_record",
		} {
			for _, handle := range []uint64{1, 4} {
				t.Run(fmt.Sprintf("kind%d_%s_handle%d", kind, name, handle), func(t *testing.T) {
					runChildDomainFakeV2(t, childDomainOpenFakeV2(kind, handle, name))
				})
			}
		}
	}
}

func TestChildDomainBindingV2NativeTerminalClose(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		for _, name := range []string{
			"ok", "not_empty_retry", "busy_retry", "stale_status", "detail_status",
			"ok_pair_retained", "retry_pair_cleared", "process_pair", "mixed_pair",
			"zero_pair", "allocation_record", "already_claimed", "stale_generation",
			"foreign_ref",
		} {
			t.Run(fmt.Sprintf("kind%d_%s", kind, name), func(t *testing.T) {
				runChildDomainFakeV2(t, childDomainCloseFakeV2(kind, 4, name))
			})
		}
	}
}

func TestChildDomainBindingV2NativeRollbackClose(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		for _, name := range []string{"ok", "busy_is_fatal", "zero_pair", "process_pair"} {
			t.Run(fmt.Sprintf("kind%d_%s", kind, name), func(t *testing.T) {
				runChildDomainFakeV2(t, childDomainRollbackFakeV2(kind, 1, name))
			})
		}
	}
	runChildDomainFakeV2(t, childDomainRollbackFakeV2(1, 1, "rolling_back"))
	task := childDomainRollbackFakeV2(2, 1, "ok")
	binary.LittleEndian.PutUint64(task.row[640:], uint64(3)<<8|12) // Actor-only state
	task.want = [3]uint64{uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle), 0, 0}
	task.wantRow, task.wantCalls = nil, [3]uint64{}
	runChildDomainFakeV2(t, task)
}

func runChildDomainFakeV2(t *testing.T, f childDomainFakeV2) {
	t.Helper()
	body, err := BuildChildDomainBindingV2(f.kind)
	if err != nil {
		t.Fatal(err)
	}
	ownerKind := runtimeabi.MemoryDomainOwnerActorV2
	domainKind, budget := runtimeabi.MemoryDomainActorV2, runtimeabi.MemoryActorBudgetBytesV2
	if f.kind == actorprogram.EntryKindTaskV1 {
		ownerKind = runtimeabi.MemoryDomainOwnerTaskV2
		domainKind, budget = runtimeabi.MemoryDomainTaskV2, runtimeabi.MemoryTaskBudgetBytesV2
	}
	rowHandle := f.handle
	if rowHandle == 0 || rowHandle > 4 {
		rowHandle = 1
	}
	rowAddress := childDomainFixtureArenaV2 + (rowHandle-1)*896
	arena := make([]byte, 4096)
	copy(arena[(rowHandle-1)*896:], f.row)
	wantRow := f.wantRow
	if wantRow == nil {
		wantRow = f.row
	}
	initialPair := [2]uint64{
		binary.LittleEndian.Uint64(f.row[464:]), binary.LittleEndian.Uint64(f.row[472:]),
	}
	e := &nativeEmitterV2{}
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(reg, 0x1928374655aa0000+uint64(reg))
	}
	e.imm64(regDI, childDomainFixtureArenaV2)
	e.imm64(regSI, f.handle)
	e.imm64(regDX, f.generation)
	e.imm64(regCX, childDomainFixtureMappingV2)
	e.branch("helper_"+f.entry, 0xe8)
	if f.fatal {
		e.branch("failure", 0xe9)
	}
	e.mov(regR8, regCX)
	e.mov(9, regDX)
	emitValidatorProbeEqualV2(e, regAX, f.want[0])
	emitValidatorProbeEqualV2(e, 9, f.want[1])
	emitValidatorProbeEqualV2(e, regR8, f.want[2])
	e.cmp(regSP, 3)
	e.branch("failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		emitValidatorProbeEqualV2(e, reg, 0x1928374655aa0000+uint64(reg))
	}
	emitChildDomainFixtureCountsV2(e, f.wantCalls)
	e.imm64(regSI, rowAddress)
	for offset := 0; offset < 896; offset += 8 {
		e.load(regAX, regSI, offset)
		emitValidatorProbeEqualV2(e, regAX, binary.LittleEndian.Uint64(wantRow[offset:]))
	}
	e.imm32(regDI, 0)
	e.branch("exit", 0xe9)
	e.label("failure")
	e.imm32(regDI, 99)
	e.label("exit")
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)

	e.label("open")
	e.mov(10, regCX)
	for _, arg := range []struct {
		reg   int
		value uint64
	}{
		{regDI, childDomainFixtureProcessV2},
		{regSI, runtimeabi.MemoryProcessRootAllocatorAuthorityV1},
		{regDX, uint64(domainKind)}, {10, uint64(ownerKind)},
		{regR8, f.handle}, {9, f.generation},
	} {
		emitValidatorProbeEqualV2(e, arg.reg, arg.value)
	}
	e.load(regAX, regSP, 8)
	emitValidatorProbeEqualV2(e, regAX, budget)
	e.load(11, regSP, 16)
	for _, offset := range []int{0, 8} {
		e.load(regAX, 11, offset)
		emitValidatorProbeEqualV2(e, regAX, 0)
	}
	emitChildDomainFixtureCallV2(e, 0)
	if f.outPair != [2]uint64{} {
		for index, value := range f.outPair {
			e.imm64(regAX, value)
			e.store(11, index*8, regAX)
		}
	}
	if f.slotPair != [2]uint64{} {
		e.imm64(regSI, rowAddress)
		for index, value := range f.slotPair {
			e.imm64(regAX, value)
			e.store(regSI, 464+index*8, regAX)
		}
	}
	emitChildDomainFixtureReturnV2(e, f.openStatus)

	e.label("query")
	e.mov(10, regCX)
	for _, arg := range []struct {
		reg   int
		value uint64
	}{
		{regDI, f.outPair[0]}, {regSI, f.outPair[1]}, {regDX, uint64(ownerKind)},
		{10, f.handle}, {regR8, f.generation}, {9, rowAddress},
	} {
		emitValidatorProbeEqualV2(e, arg.reg, arg.value)
	}
	e.load(regAX, regSP, 8)
	emitValidatorProbeEqualV2(e, regAX, childDomainFixtureMappingV2)
	emitChildDomainFixtureCallV2(e, 8)
	emitChildDomainFixtureReturnV2(e, f.queryStatus)

	e.label("close")
	e.mov(10, regCX)
	for _, arg := range []struct {
		reg   int
		value uint64
	}{
		{regDI, initialPair[0]}, {regSI, initialPair[1]}, {regDX, uint64(ownerKind)},
		{10, f.handle}, {regR8, f.generation},
	} {
		emitValidatorProbeEqualV2(e, arg.reg, arg.value)
	}
	control := binary.LittleEndian.Uint64(f.row[640:])
	if f.entry == "close" {
		control++ // the provider observes the claimed lease
	}
	e.imm64(regSI, rowAddress)
	e.load(regAX, regSI, 640)
	emitValidatorProbeEqualV2(e, regAX, control)
	emitChildDomainFixtureCallV2(e, 16)
	if f.closeClears {
		e.imm64(regSI, rowAddress)
		e.imm32(regAX, 0)
		e.store(regSI, 472, regAX)
		e.store(regSI, 464, regAX)
	}
	emitChildDomainFixtureReturnV2(e, f.closeStatus)

	e.label("fatal_check")
	emitChildDomainFixtureCountsV2(e, f.wantCalls)
	e.branch("fatal", 0xe9)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("fatal")
	fatal, err := BuildFatalV2(0x401000+uint64(len(e.code)), childDomainFixtureMessageV2)
	if err != nil {
		t.Fatal(err)
	}
	e.code = append(e.code, fatal.Code...)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	helperStart := len(e.code)
	e.labels["helper_open"] = helperStart + int(body.OpenOffset)
	e.labels["helper_rollback"] = helperStart + int(body.RollbackOffset)
	e.labels["helper_close"] = helperStart + int(body.CloseOffset)
	e.code = append(e.code, body.Code...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	for _, relocation := range []struct {
		offset uint32
		label  string
	}{
		{body.DomainOpenRel32, "open"}, {body.QueryRel32, "query"},
		{body.DomainCloseRel32, "close"}, {body.FatalRel32, "fatal_check"},
	} {
		at := helperStart + int(relocation.offset)
		delta := int64(e.labels[relocation.label]) - int64(at+4)
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			t.Fatal("fixture rel32 exceeds range")
		}
		binary.LittleEndian.PutUint32(code[at:at+4], uint32(int32(delta)))
	}
	payloads := []nativePayloadForTestV2{
		{childDomainFixtureArenaV2, arena},
		{childDomainFixtureCounterV2, make([]byte, 24)},
		{childDomainFixtureMessageV2, fatal.Message},
	}
	image := nativeSegmentsELFForTestV2(code, payloads)
	for index := 0; index < 2; index++ {
		binary.LittleEndian.PutUint32(image[64+(index+1)*56+4:], 6) // fixture-only RW
	}
	path := filepath.Join(t.TempDir(), "child-domain")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	status := 0
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			status = exit.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	wantStatus, wantOutput := 0, []byte(nil)
	if f.fatal {
		wantStatus, wantOutput = 70, fatal.Message
	}
	if ctx.Err() != nil || status != wantStatus || !bytes.Equal(output, wantOutput) {
		t.Fatalf("child domain status=%d want=%d timeout=%v output=%q", status,
			wantStatus, ctx.Err(), output)
	}
}

// emitChildDomainFixtureCallV2 checks SysV entry alignment and counts a call.
func emitChildDomainFixtureCallV2(e *nativeEmitterV2, counter int) {
	e.mov(regAX, regSP)
	e.arithmetic(4, regAX, 15)
	emitValidatorProbeEqualV2(e, regAX, 8)
	e.imm64(regSI, childDomainFixtureCounterV2)
	e.load(regAX, regSI, counter)
	e.arithmetic(0, regAX, 1)
	e.store(regSI, counter, regAX)
}

// emitChildDomainFixtureReturnV2 destroys every volatile register, then
// returns status.
func emitChildDomainFixtureReturnV2(e *nativeEmitterV2, status uint64) {
	for _, reg := range []int{regCX, regDX, regSI, regDI, regR8, 9, 10, 11} {
		e.imm64(reg, 0xdeadcafe12340000+uint64(reg))
	}
	e.imm64(regAX, status)
	e.emit(0xc3)
}

func emitChildDomainFixtureCountsV2(e *nativeEmitterV2, want [3]uint64) {
	e.imm64(regSI, childDomainFixtureCounterV2)
	for index, value := range want {
		e.load(regAX, regSI, index*8)
		emitValidatorProbeEqualV2(e, regAX, value)
	}
}

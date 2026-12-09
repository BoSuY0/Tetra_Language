//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"encoding/binary"
	"testing"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/runtime/runtimeabi"
)

// (10) A stale generation is refused for join and drop, nothing written.
func TestTaskResultTransportJoinRefusesStaleGenerationNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, last := range []trOpV2{
		trJoinOpV2(trGenerationV2+1, 64),
		{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2 + 1}},
	} {
		ops := append(trChainV2(trEntriesV2(), 24), last)
		in := trFixtureV2(ops)
		trValueV2(in, 2, 24)
		out := trRunOKV2(t, path, in)
		if status, _ := trStatusV2(out, len(ops)-1); status !=
			uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle) {
			t.Fatalf("op %d status %d", last.kind, status)
		}
		trPrefixV2(t, path, ops, out)
	}
}

// (11) A second join or a drop after CONSUMED is refused, nothing written.
func TestTaskResultTransportJoinAfterConsumedNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, last := range []trOpV2{
		trJoinOpV2(trGenerationV2, 64),
		{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}},
	} {
		ops := append(trChainV2(trEntriesV2(), 24), trJoinOpV2(trGenerationV2, 64), last)
		in := trFixtureV2(ops)
		trValueV2(in, 2, 24)
		out := trRunOKV2(t, path, in)
		trAllOKV2(t, out, len(ops)-1)
		if status, _ := trStatusV2(out, len(ops)-1); status !=
			uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle) {
			t.Fatalf("op %d status %d", last.kind, status)
		}
		trPrefixV2(t, path, ops, out)
	}
}

// (12) The activation sizes the result envelope from the per-task-type
// constant: 3 entries and 200 bytes begin OK where the legacy 40-byte
// envelope returns BufferTooSmall.
func TestTaskResultTransportSpawnSizedEnvelopeNativeV2(t *testing.T) {
	path := trProgramV2(t)
	size, err := runtimeabi.TaskResultEnvelopeBytesV2(3, 200)
	if err != nil || size != 64+3*48+200 {
		t.Fatalf("envelope bytes %d, %v", size, err)
	}
	for _, scenario := range []struct {
		name     string
		envelope uint64
		status   runtimeabi.MemoryRuntimeV2StatusCode
		usable   uint64
	}{
		{"sized", uint64(size), runtimeabi.MemoryRuntimeV2StatusOK, uint64(size)},
		{"legacy", 0, runtimeabi.MemoryRuntimeV2StatusBufferTooSmall, ownerResultBytesV1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ops := []trOpV2{
				{kind: trOpActivateV2, args: [6]uint64{trRecordV2(), trSlotV2, 1, 0,
					scenario.envelope}},
				{kind: trOpBeginV2, args: [6]uint64{trSlotV2, 1, 3, 200}},
			}
			in := make([]byte, trFixtureBytesV2)
			fresh := trFixtureV2(ops)
			copy(in[:trSchedV2], fresh[:trSchedV2])
			trPutV2(in, trSchedV2+schedActorsPtrOff, trFixtureBaseV2+trActorsV2)
			binary.LittleEndian.PutUint32(in[trSchedV2+schedCurrentIdxOff:], trSlotV2)
			out := trRunOKV2(t, path, in)
			if status, _ := trStatusV2(out, 0); status != 0 {
				t.Fatalf("activation status %d", status)
			}
			row := trRowV2()
			if got := trGetV2(out, row+rowTaskResultLenV1); got != scenario.usable ||
				trGetV2(out, trAllocBytesV2+8) != scenario.usable ||
				trGetV2(out, row+rowResultUsableV2) != scenario.usable {
				t.Fatalf("result envelope %d bytes, want %d", got, scenario.usable)
			}
			if status, _ := trStatusV2(out, 1); status != uint64(scenario.status) {
				t.Fatalf("begin status %d, want %d", status, scenario.status)
			}
		})
	}
}

// (13) A v2-published Task passes the legacy terminal block without owner
// fatal 78 and without the worker-return reclaim; a Task whose header is zero
// still runs the legacy block.
func TestTaskResultTransportLegacyTerminalGateNativeV2(t *testing.T) {
	path := trProgramV2(t)
	terminal := trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}}
	ops := trChainV2(trEntriesV2(), 24)
	in := trFixtureV2(ops)
	out := trRunOKV2(t, path, in)
	trAllOKV2(t, out, len(ops))
	row := trRowV2()
	state, _, _ := DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
	result, _, _, _ := DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
	record := int(trRecordV2() - trFixtureBaseV2)
	if state != ActorTaskOwnedTaskResultOwnedV1 || result != TaskResultReadyV1 ||
		trGetV2(out, row+rowLifecycleV1)&0xffff != lcClosedV1 ||
		binary.LittleEndian.Uint32(out[record+ownerRecordPhaseOffV1:]) != 2 ||
		trGetV2(out, trReclaimCallsV2) != 0 ||
		binary.LittleEndian.Uint32(out[trResultV2:]) !=
			runtimeabi.TaskResultTransportV2StatePublished {
		t.Fatalf("gated terminal: state %v completion %v reclaim %d", state, result,
			trGetV2(out, trReclaimCallsV2))
	}
	legacy := trFixtureV2([]trOpV2{terminal})
	out = trRunOKV2(t, path, legacy)
	state, _, _ = DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
	result, _, _, _ = DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
	if state != ActorTaskOwnedTaskResultOwnedV1 || result != TaskResultReadyV1 ||
		trGetV2(out, trReclaimCallsV2) != 1 {
		t.Fatalf("legacy terminal: state %v completion %v reclaim %d", state, result,
			trGetV2(out, trReclaimCallsV2))
	}
}

// (14) The sized spawn wrapper hands its esi envelope bytes to activation in
// r8d; every other spawn wrapper hands 0, which activation maps to the legacy
// 40 bytes (actor_runtime_v1.md:431-433, :450-452).
func TestTaskResultTransportSpawnWrapperEnvelopeArgV2(t *testing.T) {
	for _, scenario := range []struct {
		task, typed, sized bool
		want               []byte
	}{
		{true, false, true, []byte{0x44, 0x8b, 0x44, 0x24, 0x10}}, // mov r8d,[rsp+16]
		{true, false, false, []byte{0x45, 0x31, 0xc0}},            // xor r8d,r8d
		{false, true, false, []byte{0x45, 0x31, 0xc0}},
	} {
		e := &x64.Emitter{}
		var calls []callPatch
		b := newOwnerMemoryEmitterV1(e, &calls)
		b.emitSpawnWrapper("wrapper", scenario.task, scenario.typed, scenario.sized)
		found := false
		for _, patch := range calls {
			if patch.name != ownerActivateSymbolV1 {
				continue
			}
			found = true
			start := patch.at - 1 - len(scenario.want)
			if start < 0 {
				t.Fatalf("%+v: activate call at %d", scenario, patch.at)
			}
			if !bytes.Equal(e.Buf[start:patch.at-1], scenario.want) ||
				e.Buf[patch.at-1] != 0xe8 {
				t.Fatalf("%+v: bytes before activate % x, want % x", scenario,
					e.Buf[start:patch.at], scenario.want)
			}
		}
		if !found {
			t.Fatalf("%+v: no activate call", scenario)
		}
	}
}

// trConsumeOpV2 runs the legacy __tetra_task_owner_consume_v1 on the test
// record in the given mode.
func trConsumeOpV2(mode uint64) trOpV2 {
	return trOpV2{kind: trOpConsumeV2, args: [6]uint64{trRecordV2(), mode}}
}

// (15) Legacy consume in DROP mode on a v2-published Task delegates to
// __tetra_task_result_drop_v2: the same end state as the direct drop, no
// reclaim and no legacy slot copy into the record.
func TestTaskResultTransportLegacyConsumeDropDelegatesNativeV2(t *testing.T) {
	path := trProgramV2(t)
	entries := trEntriesV2()
	var outs [2][]byte
	for index, last := range []trOpV2{
		{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}},
		trConsumeOpV2(ownerConsumeDropV1),
	} {
		ops := append(trChainV2(entries, 24), last)
		in := trFixtureV2(ops)
		for at := 0; at < 512; at++ {
			in[trEntryDataV2+at] = 0xee
		}
		trValueV2(in, len(entries), 24)
		out := trRunOKV2(t, path, in)
		trAllOKV2(t, out, len(ops))
		// Mask the last op's kind and arguments; everything else must agree.
		at := trOpsV2 + (len(ops)-1)*trOpBytesV2
		copy(out[at:at+64], make([]byte, 64))
		outs[index] = out
	}
	if !bytes.Equal(outs[0], outs[1]) {
		for index := range outs[0] {
			if outs[0][index] != outs[1][index] {
				t.Fatalf("consume DROP differs from drop_v2 at offset %d: %#x -> %#x",
					index, outs[0][index], outs[1][index])
			}
		}
	}
	out := outs[1]
	record := int(trRecordV2() - trFixtureBaseV2)
	payload := trFixtureBaseV2 + trPayloadV2
	result := trFixtureBaseV2 + trResultV2
	order := []uint64{payload, entries[1].PayloadPointer, entries[0].PayloadPointer, result}
	for index, want := range order {
		if got := trGetV2(out, trBeginLogV2+8*index); got != want {
			t.Fatalf("release %d = %#x, want %#x", index, got, want)
		}
	}
	state, _, _, _ := DecodeTaskCompletionWordV1(trGetV2(out, trRowV2()+rowCompletionV1))
	if state != TaskResultConsumedV1 || trGetV2(out, trReclaimCallsV2) != 0 ||
		!bytes.Equal(out[record+ownerLegacyExitOffV1:record+ownerLegacySlotsOffV1+
			4*maxActorStateSlots], make([]byte, ownerLegacySlotsOffV1+
			4*maxActorStateSlots-ownerLegacyExitOffV1)) {
		t.Fatalf("completion %v reclaim %d or legacy slots written", state,
			trGetV2(out, trReclaimCallsV2))
	}
}

// (16) Legacy consume in JOIN mode on a v2-published Task is owner fatal C7
// before any mutation: the state at the fatal is the published one.
func TestTaskResultTransportLegacyConsumeJoinFatalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	ops := append(trChainV2(trEntriesV2(), 24), trConsumeOpV2(ownerConsumeJoinV1))
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	trPutV2(in, trDumpOnFatalV2, 1)
	exit, out, stderr := trRunV2(t, path, in)
	if exit != 70 || stderr != OwnerMemoryFatalMarkerV1+"C7\n" || len(out) != trFixtureBytesV2 {
		t.Fatalf("exit=%d stdout=%d bytes stderr=%q", exit, len(out), stderr)
	}
	published := trFixtureV2(ops[:len(ops)-1])
	trValueV2(published, 2, 24)
	trPutV2(published, trDumpOnFatalV2, 1)
	first := trRunOKV2(t, path, published)
	row := trRowV2()
	record := int(trRecordV2() - trFixtureBaseV2)
	for _, span := range [][2]int{
		{row, row + rowBytesV1}, {record, record + 1<<actorSizeShift},
		{trResultV2, trResultV2 + trResultCapV2}, {trEntryDataV2, trEntryDataV2 + 512},
		{trBeginCallsV2, trBeginCallsV2 + 16}, {trReclaimCallsV2, trReclaimCallsV2 + 8},
	} {
		if !bytes.Equal(out[span[0]:span[1]], first[span[0]:span[1]]) {
			t.Fatalf("consume JOIN changed [%d,%d) before the fatal", span[0], span[1])
		}
	}
}

// (17) A legacy Task (no v2 header) consumed in DROP mode keeps the old path:
// the worker-return reclaim runs, as in the legacy half of the gate test.
func TestTaskResultTransportLegacyConsumeUntouchedNativeV2(t *testing.T) {
	path := trProgramV2(t)
	terminal := trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}}
	ops := []trOpV2{terminal, trConsumeOpV2(ownerConsumeDropV1)}
	out := trRunOKV2(t, path, trFixtureV2(ops))
	trAllOKV2(t, out, len(ops))
	// The terminal's worker-return reclaim is 1; the legacy consume adds its
	// own, then frees the slot.
	row := trRowV2()
	if calls := trGetV2(out, trReclaimCallsV2); calls != 2 ||
		trGetV2(out, row+rowLifecycleV1)&0xffff != lcFreeV1 ||
		trGetV2(out, row+rowSlotFlagsV1) != 0 || trGetV2(out, trMoveCallsV2) != 0 {
		t.Fatalf("legacy consume: reclaim calls %d lifecycle %#x", calls,
			trGetV2(out, row+rowLifecycleV1))
	}
}

// trClosedAfterV2 runs the published chain, the given v2 consume and then two
// legacy DROP consumes: the first is the physical close by the cleanup owner
// (actor_runtime_v1.md:470-480), the second takes the out exit.
func trClosedAfterV2(t *testing.T, consumed trOpV2) {
	t.Helper()
	path := trProgramV2(t)
	ops := append(trChainV2(trEntriesV2(), 24), consumed)
	before := trFixtureV2(ops)
	trValueV2(before, 2, 24)
	consumedOut := trRunOKV2(t, path, before)
	trAllOKV2(t, consumedOut, len(ops))
	ops = append(ops, trConsumeOpV2(ownerConsumeDropV1), trConsumeOpV2(ownerConsumeDropV1))
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	out := trRunOKV2(t, path, in)
	trAllOKV2(t, out, len(ops))
	row := trRowV2()
	record := int(trRecordV2() - trFixtureBaseV2)
	scope := trActorsV2 // scope owner index 0
	state, _, ok := DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
	if !ok || state != ActorTaskOwnedEmptyV1 ||
		trGetV2(out, row+rowLifecycleV1)&0xffff != lcFreeV1 ||
		trGetV2(out, row+rowSlotFlagsV1) != 0 {
		t.Fatalf("row after close: owned %v lifecycle %#x flags %d", state,
			trGetV2(out, row+rowLifecycleV1), trGetV2(out, row+rowSlotFlagsV1))
	}
	wantClose := []uint64{trDomainV2, trAuthorityV2,
		uint64(runtimeabi.MemoryDomainOwnerTaskV2), trSlotV2 + 1, trGenerationV2}
	for index, want := range wantClose {
		if got := trGetV2(out, trCloseArgsV2+8*index); got != want {
			t.Fatalf("domain_close arg %d = %#x, want %#x", index, got, want)
		}
	}
	if trGetV2(out, trCloseCallsV2) != 1 || trGetV2(out, trReclaimCallsV2) != 0 ||
		trGetV2(out, scope+ownerRecordLeaseOffV1) != 0 ||
		trGetV2(out, record+ownerRecordRowOffV1) != 0 ||
		!bytes.Equal(out[record+ownerRecordRowOffV1:record+ownerRecordLeaseOffV1],
			make([]byte, ownerRecordLeaseOffV1-ownerRecordRowOffV1)) {
		t.Fatalf("close calls %d reclaim %d lease %#x or record not cleared",
			trGetV2(out, trCloseCallsV2), trGetV2(out, trReclaimCallsV2),
			trGetV2(out, scope+ownerRecordLeaseOffV1))
	}
	// The consume itself released and dropped nothing more.
	for _, cell := range []int{trBeginCallsV2, trFinishCallsV2, trMoveCallsV2} {
		if trGetV2(out, cell) != trGetV2(consumedOut, cell) {
			t.Fatalf("consume changed the call counter at %d", cell)
		}
	}
	// Owned DOMAIN_CLOSE_REQUESTED without CONSUMED is not the consumed case:
	// it keeps the legacy path, which fails at union(10, 11) (owner fatal 88).
	other := append([]byte(nil), consumedOut...)
	copy(other[trOpsV2:trOpsV2+2*trOpBytesV2], make([]byte, 2*trOpBytesV2))
	trPutV2(other, trOpCountV2, 1)
	consume := trConsumeOpV2(ownerConsumeDropV1)
	trPutV2(other, trOpsV2, consume.kind)
	trPutV2(other, trOpsV2+8, consume.args[0])
	trPutV2(other, trOpsV2+16, consume.args[1])
	word := trGetV2(other, row+rowCompletionV1)
	trPutV2(other, row+rowCompletionV1, word&^7|uint64(TaskResultReadyV1))
	if exit, _, stderr := trRunV2(t, path, other); exit != 70 ||
		stderr != OwnerMemoryFatalMarkerV1+"88\n" {
		t.Fatalf("owned 13 with READY: exit=%d stderr=%q", exit, stderr)
	}
}

// (18) After drop_v2, the legacy DROP consume physically closes the Task.
func TestTaskResultTransportLegacyConsumeClosesAfterDropNativeV2(t *testing.T) {
	trClosedAfterV2(t, trOpV2{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}})
}

// (19) After join_v2, the legacy DROP consume physically closes the Task.
func TestTaskResultTransportLegacyConsumeClosesAfterJoinNativeV2(t *testing.T) {
	trClosedAfterV2(t, trJoinOpV2(trGenerationV2, 64))
}

// (20) After drop_v2, a legacy JOIN consume is owner fatal C7 before any
// mutation: the state at the fatal is the consumed one.
func TestTaskResultTransportLegacyConsumeJoinAfterConsumedFatalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	drop := trOpV2{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}}
	ops := append(trChainV2(trEntriesV2(), 24), drop, trConsumeOpV2(ownerConsumeJoinV1))
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	trPutV2(in, trDumpOnFatalV2, 1)
	exit, out, stderr := trRunV2(t, path, in)
	if exit != 70 || stderr != OwnerMemoryFatalMarkerV1+"C7\n" || len(out) != trFixtureBytesV2 {
		t.Fatalf("exit=%d stdout=%d bytes stderr=%q", exit, len(out), stderr)
	}
	consumed := trFixtureV2(ops[:len(ops)-1])
	trValueV2(consumed, 2, 24)
	trPutV2(consumed, trDumpOnFatalV2, 1)
	first := trRunOKV2(t, path, consumed)
	row := trRowV2()
	record := int(trRecordV2() - trFixtureBaseV2)
	for _, span := range [][2]int{
		{row, row + rowBytesV1}, {record, record + 1<<actorSizeShift},
		{trActorsV2, trActorsV2 + 1<<actorSizeShift}, {trCloseCallsV2, trCloseCallsV2 + 8},
		{trBeginCallsV2, trBeginCallsV2 + 16}, {trReclaimCallsV2, trReclaimCallsV2 + 8},
	} {
		if !bytes.Equal(out[span[0]:span[1]], first[span[0]:span[1]]) {
			t.Fatalf("consume JOIN changed [%d,%d) before the fatal", span[0], span[1])
		}
	}
}

// trFatalV2 runs fixture and requires owner fatal site (two hex digits).
func trFatalV2(t *testing.T, path string, fixture []byte, site string) []byte {
	t.Helper()
	exit, out, stderr := trRunV2(t, path, fixture)
	if exit != 70 || stderr != OwnerMemoryFatalMarkerV1+site+"\n" {
		t.Fatalf("want fatal %s: exit=%d stdout=%d bytes stderr=%q", site, exit, len(out),
			stderr)
	}
	return out
}

// trAfterV2 is the output of ops as a new fixture that runs only next.
func trAfterV2(t *testing.T, path string, ops []trOpV2, next trOpV2) []byte {
	t.Helper()
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	out := trRunOKV2(t, path, in)
	trAllOKV2(t, out, len(ops))
	fixture := append([]byte(nil), out...)
	copy(fixture[trOpsV2:trOpsV2+len(ops)*trOpBytesV2], make([]byte, len(ops)*trOpBytesV2))
	trPutV2(fixture, trOpCountV2, 1)
	trPutV2(fixture, trOpsV2, next.kind)
	for arg, value := range next.args {
		trPutV2(fixture, trOpsV2+8+8*arg, value)
	}
	return fixture
}

// trLegacyExitTwoV2 is a legacy Task: a 40-byte result envelope and exit
// code 2, which the legacy terminal copies to result+0.
func trLegacyExitTwoV2(ops []trOpV2) []byte {
	in := trFixtureV2(ops)
	trPutV2(in, trRowV2()+rowTaskResultLenV1, ownerResultBytesV1)
	record := int(trRecordV2() - trFixtureBaseV2)
	binary.LittleEndian.PutUint32(in[record+ownerLegacyExitOffV1:], 2)
	return in
}

// (21) A legacy Task that exits 2 holds 2 at result+0, the PUBLISHED value of
// a v2 header; its 40-byte envelope keeps consume DROP on the legacy path.
func TestTaskResultTransportLegacyExitTwoConsumeNativeV2(t *testing.T) {
	path := trProgramV2(t)
	terminal := trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}}
	ops := []trOpV2{terminal, trConsumeOpV2(ownerConsumeDropV1)}
	out := trRunOKV2(t, path, trLegacyExitTwoV2(ops))
	trAllOKV2(t, out, len(ops))
	row := trRowV2()
	// The terminal's worker-return reclaim is 1; the legacy consume adds one.
	if calls := trGetV2(out, trReclaimCallsV2); calls != 2 ||
		trGetV2(out, row+rowLifecycleV1)&0xffff != lcFreeV1 ||
		trGetV2(out, row+rowSlotFlagsV1) != 0 || trGetV2(out, trMoveCallsV2) != 0 ||
		binary.LittleEndian.Uint32(out[trResultV2:]) != 2 {
		t.Fatalf("exit-2 legacy consume: reclaim calls %d lifecycle %#x", calls,
			trGetV2(out, row+rowLifecycleV1))
	}
}

// (22) The same legacy Task through the terminal runs the legacy publication
// (it is TASK_OWNED there). The gate's envelope-size term is pinned by an
// owned-10 row with a 40-byte envelope and 2 at result+0: it is not a v2
// transport, so the legacy block runs and fails at union(8, 9) (fatal 78).
func TestTaskResultTransportLegacyExitTwoTerminalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	terminal := trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}}
	out := trRunOKV2(t, path, trLegacyExitTwoV2([]trOpV2{terminal}))
	trAllOKV2(t, out, 1)
	row := trRowV2()
	state, _, _ := DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
	result, _, _, _ := DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
	if state != ActorTaskOwnedTaskResultOwnedV1 || result != TaskResultReadyV1 ||
		trGetV2(out, trReclaimCallsV2) != 1 || binary.LittleEndian.Uint32(out[trResultV2:]) != 2 {
		t.Fatalf("exit-2 legacy terminal: state %v completion %v reclaim %d", state, result,
			trGetV2(out, trReclaimCallsV2))
	}
	gate := trLegacyExitTwoV2([]trOpV2{terminal})
	control, _ := EncodeActorTaskOwnedControlV1(ActorTaskOwnedTaskResultOwnedV1, 1)
	trPutV2(gate, row+rowOwnedControlV1, control)
	binary.LittleEndian.PutUint32(gate[trResultV2:], 2)
	trFatalV2(t, path, gate, "78")
}

// (23) publish turns a PARKED waiter into SNAPSHOTTING with RESULT_READY, as
// PublishTaskResultReadyV1 does (task_scope_result_v1.go:259-262).
func TestTaskResultTransportPublishParkedSnapshotsNativeV2(t *testing.T) {
	ops := trChainV2(trEntriesV2(), 24)
	ops = ops[:len(ops)-1]
	in := trFixtureV2(ops)
	parked, _ := EncodeTaskCompletionWordV1(TaskResultEmptyV1, TaskWaitParkedV1, 1)
	trPutV2(in, trRowV2()+rowCompletionV1, parked)
	out := trRunOKV2(t, trProgramV2(t), in)
	trAllOKV2(t, out, len(ops))
	state, wait, epoch, ok := DecodeTaskCompletionWordV1(trGetV2(out, trRowV2()+rowCompletionV1))
	if !ok || state != TaskResultReadyV1 || wait != TaskWaitSnapshottingV1 || epoch != 1 {
		t.Fatalf("completion %v/%v/%d, want READY/SNAPSHOTTING/1", state, wait, epoch)
	}
}

// (24) domain_move BUSY or BUDGET_EXCEEDED restores RESULT_READY and returns
// the raw status: nothing is claimed, dropped or copied.
func TestTaskResultTransportJoinMoveRefusalRestoresNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, status := range []runtimeabi.MemoryRuntimeV2StatusCode{
		runtimeabi.MemoryRuntimeV2StatusBusy, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded,
	} {
		ops := append(trChainV2(trEntriesV2(), 24), trJoinOpV2(trGenerationV2, 64))
		in := trFixtureV2(ops)
		trValueV2(in, 2, 24)
		trPutV2(in, trMoveStatusV2, uint64(status))
		out := trRunOKV2(t, path, in)
		trAllOKV2(t, out, len(ops)-1)
		row := trRowV2()
		got, rdx := trStatusV2(out, len(ops)-1)
		result, wait, _, _ := DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
		state, _, _ := DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
		if got != uint64(status) || rdx != 0 || result != TaskResultReadyV1 ||
			wait != TaskWaitIdleV1 || state != ActorTaskOwnedTaskResultOwnedV1 ||
			trGetV2(out, trMoveCallsV2) != 1 || trGetV2(out, trBeginCallsV2) != 1 ||
			!bytes.Equal(out[trOutputV2:trOutputV2+64], in[trOutputV2:trOutputV2+64]) {
			t.Fatalf("status %d: got %d rdx %d completion %v owned %v", status, got, rdx,
				result, state)
		}
	}
}

// (25) Any other domain_move status is owner fatal c0.
func TestTaskResultTransportJoinMoveRawFatalNativeV2(t *testing.T) {
	ops := append(trChainV2(trEntriesV2(), 24), trJoinOpV2(trGenerationV2, 64))
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	trPutV2(in, trMoveStatusV2, uint64(runtimeabi.MemoryRuntimeV2StatusInvalidArgument))
	trFatalV2(t, trProgramV2(t), in, "C0")
}

// (26) Activation refuses an envelope size below the v2 header or above the
// v2 maximum with owner fatal 07 before any mutation.
func TestTaskResultTransportActivateSizeFatalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, size := range []uint64{63, ownerResultEnvelopeMaxV2 + 1} {
		in := trFixtureV2([]trOpV2{{kind: trOpActivateV2,
			args: [6]uint64{trRecordV2(), trSlotV2, 1, 0, size}}})
		trPutV2(in, trDumpOnFatalV2, 1)
		if out := trFatalV2(t, path, in, "07"); !bytes.Equal(out, in) {
			t.Fatalf("size %d: activation mutated the fixture before fatal 07", size)
		}
	}
}

// (27) An unmarked predecessor result keeps its original publication gate.
// Missing storage or an OPEN header cannot be mistaken for a ready result.
func TestTaskResultTransportTerminalGateTermsNativeV2(t *testing.T) {
	path := trProgramV2(t)
	terminal := trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}}
	row := trRowV2()
	control, _ := EncodeActorTaskOwnedControlV1(ActorTaskOwnedTaskResultOwnedV1, 1)
	noResult := trFixtureV2([]trOpV2{terminal})
	trPutV2(noResult, row+rowOwnedControlV1, control)
	trPutV2(noResult, row+rowTaskResultV1, 0)
	trFatalV2(t, path, noResult, "78")
	open := trFixtureV2([]trOpV2{terminal})
	trPutV2(open, row+rowOwnedControlV1, control)
	binary.LittleEndian.PutUint32(open[trResultV2:], runtimeabi.TaskResultTransportV2StateOpen)
	trFatalV2(t, path, open, "78")
}

// (28) A non-zero drop_v2 status under consume DROP is owner fatal c8: the
// published header's generation no longer matches, so drop_v2 returns Stale.
func TestTaskResultTransportLegacyConsumeDropStatusFatalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	fixture := trAfterV2(t, path, trChainV2(trEntriesV2(), 24), trConsumeOpV2(ownerConsumeDropV1))
	trPutV2(fixture, trResultV2+32, trGenerationV2+1)
	trFatalV2(t, path, fixture, "C8")
}

// (29) Owned DOMAIN_CLOSE_REQUESTED and CONSUMED with a result record still
// set is not the v2-consumed case: the legacy DROP path runs and fails at
// completion READY -> DROP_CLAIMED (fatal 87).
func TestTaskResultTransportLegacyConsumeClosedNeedsNoResultNativeV2(t *testing.T) {
	path := trProgramV2(t)
	drop := trOpV2{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}}
	fixture := trAfterV2(t, path, append(trChainV2(trEntriesV2(), 24), drop),
		trConsumeOpV2(ownerConsumeDropV1))
	trPutV2(fixture, trRowV2()+rowTaskResultV1, trFixtureBaseV2+trResultV2)
	trFatalV2(t, path, fixture, "87")
}

// (30) begin refuses a TASK_OWNED region whose completion is not EMPTY.
func TestTaskResultTransportBeginRefusesNonEmptyCompletionNativeV2(t *testing.T) {
	in := trFixtureV2([]trOpV2{{kind: trOpBeginV2,
		args: [6]uint64{trSlotV2, trGenerationV2, 0, 8}}})
	ready, _ := EncodeTaskCompletionWordV1(TaskResultReadyV1, TaskWaitIdleV1, 1)
	trPutV2(in, trRowV2()+rowCompletionV1, ready)
	out := trRunOKV2(t, trProgramV2(t), in)
	if status, _ := trStatusV2(out, 0); status !=
		uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle) {
		t.Fatalf("status %d", status)
	}
	trUnchangedV2(t, in, out, 1)
}

// (31) A consume mode other than JOIN_CLAIMED or DROP_CLAIMED is owner fatal
// c9 at entry, so the internal 0x106 marker cannot come from a caller.
func TestTaskResultTransportLegacyConsumeModeFatalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, mode := range []uint64{0x100 | ownerConsumeDropV1, 0} {
		in := trFixtureV2([]trOpV2{trConsumeOpV2(mode)})
		trPutV2(in, trDumpOnFatalV2, 1)
		if out := trFatalV2(t, path, in, "C9"); !bytes.Equal(out, in) {
			t.Fatalf("mode %#x: consume mutated the fixture before fatal c9", mode)
		}
	}
}

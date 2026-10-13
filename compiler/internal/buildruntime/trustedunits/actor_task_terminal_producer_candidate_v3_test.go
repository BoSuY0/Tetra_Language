package trustedunits

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorsrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func actorTerminalTestIdentityV3(t *testing.T) (actorTerminalIdentityV3,
	*runtimeabi.ActorTaskMemoryIdentityCatalogV2, *runtimeabi.MemoryActorChildBindingCatalogV2,
) {
	t.Helper()
	// The corrected shared fixture reads all13 exact authored leaves AND the
	// two real Kernel parent witnesses required by the current binding API.
	identity, bindings := actorKernelScopeIdentityFixtureV3(t)
	closed, err := actorTerminalIdentityForV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	return closed, identity, bindings
}

func TestActorTaskTerminalProducerCandidateV3ClosedBody(t *testing.T) {
	closed, identity, bindings := actorTerminalTestIdentityV3(t)
	object, err := BuildActorTaskTerminalProducerCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorTaskTerminalProducerCandidateV3(object, identity, bindings); err != nil {
		t.Fatal(err)
	}
	if len(object.Data) != 16384 || !bytes.Equal(object.Data, make([]byte, 16384)) ||
		object.BSSBytes != 0 ||
		object.RequirementProfile == nil {
		t.Fatal("terminal source does not own the fixed virgin scratch")
	}
	code, err := buildActorTerminalCodeV3(closed)
	if err != nil {
		t.Fatal(err)
	}
	if code.scan <= 0 || code.streamInit <= code.scan || code.streamUpdate <= code.streamInit ||
		code.streamFinal <= code.streamUpdate ||
		!bytes.Equal(object.Code[:10], []byte{0x48, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatal("meaningful scan/stream body or closed missing-getter entry absent")
	}
	positions := make(map[string]uint32)
	for _, symbol := range object.Symbols {
		positions[symbol.Name] = symbol.Offset
	}
	if _, ok := positions[ActorTaskTerminalNativeSymbolV3]; !ok {
		t.Fatal("noarg status entry absent")
	}
	if _, ok := positions[ActorTaskTerminalScratchSymbolV3]; !ok {
		t.Fatal("own scratch symbol absent")
	}
	counts := map[string]int{}
	for _, reloc := range object.Relocs {
		if reloc.Kind != tobj.RelocCallRel32 {
			continue
		}
		counts[reloc.Name]++
		var operation string
		switch reloc.Name {
		case "__rtm_actor_child_prepare_v2":
			operation = "prepare"
		case "__rtm_actor_child_unmap_once_v2":
			operation = "unmap"
		case "__rtm_actor_child_release_charge_v2":
			operation = "release"
		default:
			t.Fatalf("unexpected public service or external getter: %s", reloc.Name)
		}
		if reloc.At == 0 || object.Code[reloc.At-1] != 0xe8 {
			t.Fatal("receiver label has no actual E8")
		}
		found := false
		for kind := 1; kind <= 6; kind++ {
			if positions[actorTerminalReturnNameV3(operation, kind)] == reloc.At+4 {
				found = true
			}
		}
		if !found {
			t.Fatal("terminal return label is not its actual E8 continuation")
		}
	}
	for _, name := range []string{
		"__rtm_actor_child_prepare_v2",
		"__rtm_actor_child_unmap_once_v2",
		"__rtm_actor_child_release_charge_v2",
	} {
		if counts[name] != 6 {
			t.Fatal("one of six authentic receiver edges was dropped")
		}
	}
	for _, edit := range []func(*tobj.Object){
		func(o *tobj.Object) { o.Code[2] = 1 },
		func(o *tobj.Object) { o.Data[4736+124] = 2 },
		func(o *tobj.Object) { o.Data[5504+36] = 1 },
		func(o *tobj.Object) { o.Data[13568] = 1 },
		func(o *tobj.Object) { o.Relocs[0].Name = "caller-source" },
		func(o *tobj.Object) { o.Symbols[len(o.Symbols)-1].Offset++ },
	} {
		candidate, err := BuildActorTaskTerminalProducerCandidateV3(identity, bindings)
		if err != nil {
			t.Fatal(err)
		}
		edit(candidate)
		if ValidateActorTaskTerminalProducerCandidateV3(candidate, identity, bindings) == nil {
			t.Fatal("substituted source/gate/receipt accepted")
		}
	}
}

func actorTerminalReturnNameV3(operation string, kind int) string {
	const digits = "0123456789"
	return "__rtm_actor_child_" + operation + "_return_0" + string(digits[kind]) + "_v3"
}

func TestActorTaskTerminalProducerCandidateV3ExactRanges(t *testing.T) {
	closed, _, _ := actorTerminalTestIdentityV3(t)
	var rank5 uint64
	for _, r := range actorTerminalRangesV3() {
		if _, err := actorTerminalRangeEndV3(r, closed.child[r.child-1].Extent); err != nil {
			t.Fatal(err)
		}
		if r.rank == 5 {
			rank5 += uint64(r.count)
		}
		for _, edit := range []func(*actorTerminalRangeV3){
			func(r *actorTerminalRangeV3) { r.count = 0 }, func(r *actorTerminalRangeV3) { r.stride = 0 },
			func(
				r *actorTerminalRangeV3,
			) {
				r.stride = 4097
			}, func(r *actorTerminalRangeV3) { r.offset = ^uint32(0) },
			func(r *actorTerminalRangeV3) { r.count = ^uint32(0) },
		} {
			bad := r
			edit(&bad)
			if _, err := actorTerminalRangeEndV3(bad, closed.child[r.child-1].Extent); err == nil {
				t.Fatal("bad range accepted")
			}
		}
	}
	if rank5 != 41234 {
		t.Fatal("rank5 source record omitted")
	}
	if actorTerminalCensusResultsV3 < actorTerminalHashWorkingV3+6*32 ||
		actorTerminalStreamContextV3+actorTerminalStreamBytesV3 > 13504 ||
		actorTerminalScanFrameV3%16 != 8 {
		t.Fatal("working state aliases content hashes/sidecar control or native stack ABI")
	}
}

func actorTerminalValidGeometryFixtureV3(
	closed actorTerminalIdentityV3,
) actorTerminalGeometryFixtureV3 {
	var f actorTerminalGeometryFixtureV3
	put := func(row []byte, at int, v uint64) { binary.LittleEndian.PutUint64(row[at:], v) }
	f.bridgeAddress = 0x10001000
	f.coordinatorAddress = 0x10001100
	f.scratchAddress = 0x10002000
	put(f.bridge[:], 0, 2)
	put(f.bridge[:], 8, 0x40000000)
	put(f.bridge[:], 16, 3670016)
	put(f.bridge[:], 24, 0x100000009)
	put(f.bridge[:], 32, 0x50000000)
	put(f.bridge[:], 40, 0x100000008)
	put(f.bridge[:], 48, 0x100000005)
	put(f.bridge[:], 56, 0x700000004)
	put(f.bridge[:], 64, 0x100000001)
	put(f.bridge[:], 72, 0x888800001)
	copy(f.bridge[80:112], closed.actorLayout[:])
	put(f.coordinator[:], 0, 4)
	put(f.coordinator[:], 8, 0x100000008)
	put(f.coordinator[:], 16, 0x100000005)
	put(f.coordinator[:], 24, 0x700000004)
	copy(f.coordinator[32:], closed.runtime[:])
	put(f.runtimeRow[:], 0, uint64(2)<<32|2)
	put(f.runtimeRow[:], 8, 0x100000008)
	put(f.runtimeRow[:], 16, 0x100000005)
	put(f.runtimeRow[:], 24, 0x700000004)
	copy(f.runtimeRow[32:], closed.runtime[:])
	for kind := 0; kind < 6; kind++ {
		f.sourceAddress[kind] = 0x10000000 + 128*uint64(kind)
		r := f.sources[kind][:]
		generation := uint64(1)<<32 | uint64(kind+1)
		put(r, 0, 0x60000000+0x08000000*uint64(kind))
		put(r, 8, closed.child[kind].Extent)
		put(r, 16, generation)
		put(r, 24, generation<<3|uint64(kind+1))
		put(r, 32, 0x100000005)
		put(r, 40, 0x700000004)
		put(r, 48, uint64(kind+1)|uint64(closed.child[kind].GroupRank)<<32)
		put(r, 56, uint64(closed.child[kind].EntryKind))
		put(r, 64, 3)
		put(r, 72, 0x100000008)
		copy(r[80:112], closed.source[kind][:])
	}
	return f
}

func TestActorTaskTerminalProducerCandidateV3GeometryGuards(t *testing.T) {
	closed, _, _ := actorTerminalTestIdentityV3(t)
	valid := actorTerminalValidGeometryFixtureV3(closed)
	if !actorTerminalGeometryValidV3(valid, closed) {
		t.Fatal("valid arithmetic fixture refused")
	}
	for _, test := range []struct {
		name string
		edit func(*actorTerminalGeometryFixtureV3)
	}{
		{
			"source-alias",
			func(f *actorTerminalGeometryFixtureV3) { f.sourceAddress[5] = f.sourceAddress[0] },
		},
		{"source-unaligned", func(f *actorTerminalGeometryFixtureV3) { f.sourceAddress[5]++ }},
		{"scratch-wrap", func(f *actorTerminalGeometryFixtureV3) { f.scratchAddress = ^uint64(63) }},
		{
			"runtime-actor-alias",
			func(f *actorTerminalGeometryFixtureV3) { copy(f.bridge[32:40], f.bridge[8:16]) },
		},
		{
			"mapping-pair-alias",
			func(f *actorTerminalGeometryFixtureV3) { copy(f.sources[5][:8], f.sources[4][:8]) },
		},
		{"mapping-data-alias", func(f *actorTerminalGeometryFixtureV3) {
			binary.LittleEndian.PutUint64(f.sources[4][:8], f.bridgeAddress)
		}},
		{"map-wrap", func(f *actorTerminalGeometryFixtureV3) {
			binary.LittleEndian.PutUint64(f.sources[4][:8], ^uint64(4095))
		}},
		{"map-canonical-limit", func(f *actorTerminalGeometryFixtureV3) {
			binary.LittleEndian.PutUint64(f.sources[4][:8], actorTerminalUserLimitV3)
		}},
		{"map-generation-upper", func(f *actorTerminalGeometryFixtureV3) { f.sources[4][20] ^= 1 }},
		{"owner-generation-upper", func(f *actorTerminalGeometryFixtureV3) { f.sources[4][76] ^= 1 }},
		{"runtime-generation-upper", func(f *actorTerminalGeometryFixtureV3) { f.runtimeRow[12] ^= 1 }},
		{"runtime-parent-digest", func(f *actorTerminalGeometryFixtureV3) { f.runtimeRow[32] ^= 1 }},
		{"coordinator-phase", func(f *actorTerminalGeometryFixtureV3) { f.coordinator[0] = 3 }},
		{"source-created", func(f *actorTerminalGeometryFixtureV3) { f.sources[4][64] = 2 }},
		{"source-layout", func(f *actorTerminalGeometryFixtureV3) { f.sources[4][80] ^= 1 }},
		{"wrong-kind", func(f *actorTerminalGeometryFixtureV3) { f.sources[4][48] = 6 }},
		{"wrong-rank", func(f *actorTerminalGeometryFixtureV3) { f.sources[4][52] = 4 }},
		{"wrong-entry", func(f *actorTerminalGeometryFixtureV3) { f.sources[4][56] = 2 }},
		{"reserved-output", func(f *actorTerminalGeometryFixtureV3) { f.sources[4][60] = 1 }},
		{"reserved-source", func(f *actorTerminalGeometryFixtureV3) { f.sources[4][127] = 1 }},
		{"wrong-full-extent", func(f *actorTerminalGeometryFixtureV3) { f.sources[4][9] ^= 1 }},
		{
			"full-parent-generation-zero",
			func(f *actorTerminalGeometryFixtureV3) { clear(f.bridge[24:32]) },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := valid
			test.edit(&bad)
			if actorTerminalGeometryValidV3(bad, closed) {
				t.Fatal("mutated geometry accepted")
			}
		})
	}
}

func actorTerminalValidRowFixtureV3(kind actorTerminalPredicateV3) []byte {
	length := 64
	if kind == actorTerminalDeadlineNodeV3 {
		length = 128
	}
	if kind == actorTerminalDeadlineHeapV3 {
		length = 4
	}
	if kind == actorTerminalDeadlineHeaderV3 {
		length = 4096
	}
	row := make([]byte, length)
	put := func(at int, value uint64) { binary.LittleEndian.PutUint64(row[at:], value) }
	switch kind {
	case actorTerminalSidecarV3:
		put(0, 0x100000007)
		put(8, 0x100000009)
	case actorTerminalScopeBindingV3:
		put(0, 37<<16)
	case actorTerminalDeadlineNodeV3:
		put(0, 9<<8)
		put(8, 0x100000005)
		put(48, 0x100000005)
		put(88, 57<<16)
	case actorTerminalDeadlineHeaderV3:
		put(0, 81<<16|4)
		put(40, 100)
		layout := runtimeabi.ExecutionKernelLayoutDigestBytesV1()
		copy(row[56:88], layout[:])
		put(1144, uint64(0x00080800)<<32|0xffffffff)
		put(1160, 87)
		put(1168, 87)
		put(1176, 13<<16)
	}
	return row
}

type actorTerminalRowMutationV3 struct {
	name  string
	kind  actorTerminalPredicateV3
	at    int
	value uint64
	width int
}

func actorTerminalRowMutationsV3() []actorTerminalRowMutationV3 {
	return []actorTerminalRowMutationV3{
		{"sidecar-zero-generation", actorTerminalSidecarV3, 0, 0, 8},
		{"sidecar-zero-map-instance-generation", actorTerminalSidecarV3, 8, 0, 8},
		{"sidecar-context", actorTerminalSidecarV3, 16, 1, 8},
		{"sidecar-token", actorTerminalSidecarV3, 48, 1, 8},
		{"sidecar-active-no-token", actorTerminalSidecarV3, 56, 3, 8},
		{"sidecar-flags", actorTerminalSidecarV3, 56, 1 << 32, 8},
		{"event-first", actorTerminalSystemEventV3, 0, 1, 8},
		{"event-last", actorTerminalSystemEventV3, 56, 1, 8},
		{"scope-zero-generation", actorTerminalScopeBindingV3, 0, 0, 8},
		{"scope-reserved", actorTerminalScopeBindingV3, 0, 37<<16 | 1<<8, 8},
		{"scope-bound", actorTerminalScopeBindingV3, 0, 37<<16 | 2, 8},
		{"scope-retired-before-max", actorTerminalScopeBindingV3, 0, 37<<16 | 6, 8},
		{"scope-live-ref", actorTerminalScopeBindingV3, 40, 7, 8},
		{"scope-linked", actorTerminalScopeBindingV3, 56, 7, 8},
		{"node-zero-epoch", actorTerminalDeadlineNodeV3, 0, 0, 8},
		{"node-bound", actorTerminalDeadlineNodeV3, 0, 9<<8 | 2, 8},
		{"node-quiesced-not-consumed", actorTerminalDeadlineNodeV3, 0, 9<<8 | 4, 8},
		{"node-retired-before-max", actorTerminalDeadlineNodeV3, 0, 9<<8 | 5, 8},
		{"node-zero-request", actorTerminalDeadlineNodeV3, 8, 0, 8},
		{"node-armed", actorTerminalDeadlineNodeV3, 8, 0x100000007, 8},
		{"node-not-applied", actorTerminalDeadlineNodeV3, 48, 0x200000005, 8},
		{"node-owner-lane", actorTerminalDeadlineNodeV3, 16, 1, 8},
		{"node-pending-heap", actorTerminalDeadlineNodeV3, 72, 1, 8},
		{"node-event-ack", actorTerminalDeadlineNodeV3, 80, 1, 8},
		{"node-completion-zero", actorTerminalDeadlineNodeV3, 88, 0, 8},
		{"node-completion-ready", actorTerminalDeadlineNodeV3, 88, 57<<16 | 2, 8},
		{"node-completion-reserved", actorTerminalDeadlineNodeV3, 88, 57<<16 | 1<<8, 8},
		{"node-completion-payload", actorTerminalDeadlineNodeV3, 104, 1, 8},
		{"node-unbound-owner", actorTerminalDeadlineNodeV3, 120, 1, 8},
		{"heap-owner", actorTerminalDeadlineHeapV3, 0, 1, 4},
		{"header-ready-is-not-terminal", actorTerminalDeadlineHeaderV3, 0, 81<<16 | 2, 8},
		{"header-quiescing-is-not-terminal", actorTerminalDeadlineHeaderV3, 0, 81<<16 | 3, 8},
		{"header-zero-generation", actorTerminalDeadlineHeaderV3, 0, 4, 8},
		{"header-state-reserved", actorTerminalDeadlineHeaderV3, 0, 81<<16 | 0x104, 8},
		{"header-timerfd", actorTerminalDeadlineHeaderV3, 8, 1, 8},
		{"header-registration", actorTerminalDeadlineHeaderV3, 16, 1, 8},
		{"header-heap-count", actorTerminalDeadlineHeaderV3, 24, 1, 8},
		{"header-programmed-deadline", actorTerminalDeadlineHeaderV3, 32, 1, 8},
		{"header-zero-program-sequence", actorTerminalDeadlineHeaderV3, 40, 0, 8},
		{"header-cursor", actorTerminalDeadlineHeaderV3, 48, 1, 8},
		{"header-layout", actorTerminalDeadlineHeaderV3, 56, 0, 8},
		{"header-dirty", actorTerminalDeadlineHeaderV3, 88, 1, 8},
		{"header-last-ready", actorTerminalDeadlineHeaderV3, 1120, 1, 8},
		{"header-controlfd", actorTerminalDeadlineHeaderV3, 1128, 1, 8},
		{"header-control-registration", actorTerminalDeadlineHeaderV3, 1136, 1, 8},
		{"header-raw-fd", actorTerminalDeadlineHeaderV3, 1144, uint64(0x00080800) << 32, 8},
		{"header-bad-flags", actorTerminalDeadlineHeaderV3, 1144, uint64(0x00080801)<<32 | 0xffffffff, 8},
		{"header-backlog", actorTerminalDeadlineHeaderV3, 1152, 8, 8},
		{"header-undrained-wake", actorTerminalDeadlineHeaderV3, 1168, 86, 8},
		{"header-zero-wake", actorTerminalDeadlineHeaderV3, 1160, 0, 8},
		{"header-draining", actorTerminalDeadlineHeaderV3, 1176, 13<<16 | 1, 8},
		{"header-worker-retained", actorTerminalDeadlineHeaderV3, 1176, 13<<16 | 1<<8, 8},
		{"header-zero-drain-generation", actorTerminalDeadlineHeaderV3, 1176, 0, 8},
		{"header-retired-before-max", actorTerminalDeadlineHeaderV3, 1176, 13<<16 | 2, 8},
		{"header-tail", actorTerminalDeadlineHeaderV3, 4088, 1, 8},
	}
}

func TestActorTaskTerminalProducerCandidateV3ActualEndpointPredicates(t *testing.T) {
	for kind := actorTerminalSidecarV3; kind <= actorTerminalDeadlineHeaderV3; kind++ {
		row := actorTerminalValidRowFixtureV3(kind)
		if !actorTerminalRowValidV3(kind, row, 0x100000009) {
			t.Fatalf("valid source fixture %d refused", kind)
		}
		if actorTerminalRowValidV3(kind, row[:len(row)-1], 0x100000009) {
			t.Fatal("short source row accepted")
		}
	}
	for _, mutation := range actorTerminalRowMutationsV3() {
		t.Run(mutation.name, func(t *testing.T) {
			row := actorTerminalValidRowFixtureV3(mutation.kind)
			if mutation.width == 4 {
				binary.LittleEndian.PutUint32(row[mutation.at:], uint32(mutation.value))
			} else {
				binary.LittleEndian.PutUint64(row[mutation.at:], mutation.value)
			}
			if actorTerminalRowValidV3(mutation.kind, row, 0x100000009) {
				t.Fatal("nonterminal source accepted")
			}
		})
	}
	retired := actorTerminalValidRowFixtureV3(actorTerminalScopeBindingV3)
	binary.LittleEndian.PutUint64(retired, ^uint64(0)&^uint64(0xffff)|6)
	if !actorTerminalRowValidV3(actorTerminalScopeBindingV3, retired, 0) {
		t.Fatal("legitimate exhausted scope row refused")
	}
	retired = actorTerminalValidRowFixtureV3(actorTerminalDeadlineNodeV3)
	binary.LittleEndian.PutUint64(retired, ^uint64(0)&^uint64(0xff)|5)
	binary.LittleEndian.PutUint64(retired[88:], ^uint64(0)&^uint64(0xffff)|5)
	binary.LittleEndian.PutUint64(retired[120:], 0x10000000f)
	if !actorTerminalRowValidV3(actorTerminalDeadlineNodeV3, retired, 0) {
		t.Fatal("retained exhausted owner/completion evidence refused")
	}
	clear(retired[120:])
	if actorTerminalRowValidV3(actorTerminalDeadlineNodeV3, retired, 0) {
		t.Fatal("retired owner evidence was discarded")
	}
	// Reuse changes the row generations while its child arena stays mapped at
	// the exact same full generation. The actual current model transition is
	// used below; injected CLOSED is byte-fixture state, never native FD/SSP,
	// owner-join or frozen-source evidence.
	for _, row := range [][]byte{
		actorTerminalRecycledSidecarFixtureV3(t),
		actorTerminalClosedSidecarFixtureV3(t),
	} {
		if binary.LittleEndian.Uint64(row[0:8]) != 2 ||
			binary.LittleEndian.Uint64(row[8:16]) != 0x10000000a ||
			!actorTerminalRowValidV3(actorTerminalSidecarV3, row, 0x100000009) {
			t.Fatal("legitimate full-generation sidecar successor refused in unchanged arena")
		}
		if actorTerminalRowValidV3(actorTerminalSidecarV3, row, 0) {
			t.Fatal("absent arena generation accepted")
		}
		full := sha256.Sum256(row)
		truncated := append([]byte(nil), row...)
		binary.LittleEndian.PutUint64(truncated[8:], uint64(uint32(binary.LittleEndian.Uint64(row[8:]))))
		if full == sha256.Sum256(truncated) {
			t.Fatal("full row map-instance generation omitted from source hash")
		}
	}
}

func actorTerminalRecycledSidecarFixtureV3(t *testing.T) []byte {
	t.Helper()
	const arenaGeneration = uint64(0x100000009)
	arena, err := actorsrt.NewActorShadowContextArenaV1(arenaGeneration)
	if err != nil {
		t.Fatal(err)
	}
	row, err := arena.LookupV1(0, 1, arenaGeneration, 0)
	if err != nil {
		t.Fatal(err)
	}
	row.StateFlags.Store(uint64(actorsrt.ActorShadowClosedV1))
	if err := actorsrt.ValidateActorShadowContextV1(row, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := actorsrt.RecycleActorShadowContextV1(row); err != nil {
		t.Fatal(err)
	}
	if _, err := arena.LookupV1(0, 2, arenaGeneration+1, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := arena.LookupV1(0, 2, arenaGeneration, 0); err == nil {
		t.Fatal("old row map-instance identity survived real recycle")
	}
	wire := make([]byte, 64)
	for _, field := range []struct {
		at    int
		value uint64
	}{
		{0, row.SlotGeneration}, {8, row.MapInstanceGeneration}, {16, row.ContextGeneration},
		{24, row.ShadowBase}, {32, row.ShadowExtent}, {40, row.SavedSSP}, {48, row.RestoreTokenAddr}, {
			56,
			row.StateFlags.Load(),
		},
	} {
		binary.LittleEndian.PutUint64(wire[field.at:], field.value)
	}
	return wire
}

func actorTerminalClosedSidecarFixtureV3(t *testing.T) []byte {
	t.Helper()
	wire := actorTerminalRecycledSidecarFixtureV3(t)
	// ValidateActorShadowContextV1 requires zero payload and nonzero distinct
	// full generations for both terminal states. No native close is supplied.
	binary.LittleEndian.PutUint64(wire[56:], uint64(actorsrt.ActorShadowClosedV1))
	return wire
}

func actorTerminalCensusRecordFixtureV3(r actorTerminalRangeV3, ordinal, parentGeneration uint64,
	group [32]byte, row []byte,
) [128]byte {
	var record [128]byte
	binary.LittleEndian.PutUint32(record[0:], 1)
	binary.LittleEndian.PutUint32(record[4:], 128)
	binary.LittleEndian.PutUint32(record[8:], r.rank)
	binary.LittleEndian.PutUint32(record[12:], r.entry)
	binary.LittleEndian.PutUint64(record[16:], ordinal)
	binary.LittleEndian.PutUint32(record[24:], r.stride)
	binary.LittleEndian.PutUint32(record[28:], r.entry)
	copy(record[32:64], group[:])
	source := sha256.Sum256(row)
	copy(record[64:96], source[:])
	binary.LittleEndian.PutUint64(record[96:], parentGeneration)
	return record
}

func actorTerminalCensusPrefixFixtureV3(h hash.Hash, r actorTerminalRangeV3) {
	h.Write([]byte(actorTerminalCensusDomainV3))
	var header [16]byte
	binary.LittleEndian.PutUint32(header[0:], r.rank)
	binary.LittleEndian.PutUint32(header[4:], r.entry)
	binary.LittleEndian.PutUint64(header[8:], uint64(r.count))
	h.Write(header[:])
}

func TestActorTaskTerminalProducerCandidateV3ExactCensusRecordFixture(t *testing.T) {
	closed, _, _ := actorTerminalTestIdentityV3(t)
	r := actorTerminalRangesV3()[2]
	row := actorTerminalValidRowFixtureV3(r.predicate)
	parentGeneration := uint64(0x100000009)
	record := actorTerminalCensusRecordFixtureV3(r, 33023, parentGeneration, closed.kernelScope, row)
	if binary.LittleEndian.Uint64(record[96:]) != parentGeneration ||
		!bytes.Equal(
			record[32:64],
			closed.kernelScope[:],
		) || !bytes.Equal(record[104:], make([]byte, 24)) ||
		binary.LittleEndian.Uint32(
			record[28:],
		) != r.entry || binary.LittleEndian.Uint64(record[16:]) != 33023 {
		t.Fatal("census identity/full parent generation/zero counts differ")
	}
	source := sha256.Sum256(row)
	if !bytes.Equal(record[64:96], source[:]) {
		t.Fatal("census source digest is not exact source bytes")
	}
	// Changing a retained source generation changes the source hash. Child
	// generation must not replace the full ACTOR_TASK snapshot generation.
	row[4] ^= 1
	changed := actorTerminalCensusRecordFixtureV3(r, 33023, parentGeneration, closed.kernelScope, row)
	if bytes.Equal(changed[:], record[:]) {
		t.Fatal("retained full source generation was omitted")
	}
}

func actorTerminalCompositeFixtureV3(generation uint64) []byte {
	row := make([]byte, 896)
	for _, field := range []struct {
		at    int
		value uint64
	}{
		{0, generation}, {8, generation << 16}, {96, generation << 4},
		{360, generation << 8}, {512, generation}, {640, generation << 8},
	} {
		binary.LittleEndian.PutUint64(row[field.at:], field.value)
	}
	return row
}

func TestActorTaskTerminalProducerCandidateV3CompositeEndpoints(t *testing.T) {
	for _, test := range []struct {
		name  string
		at    int
		value uint64
		valid bool
	}{
		{"free", 8, 7 << 16, true},
		{"retired-empty-owner", 8, 7<<16 | 9, true},
		{"never-used-owner", 640, 0, true},
		{"zero-slot-generation", 0, 0, false},
		{"zero-activation-generation", 8, 0, false},
		{"live-actor", 8, 7<<16 | 4, false},
		{"lifecycle-reserved", 8, 7<<16 | 16, false},
		{"zero-waiter-generation", 96, 0, false},
		{"wait-target", 96, 7<<4 | 1, false},
		{"zero-completion-epoch", 360, 0, false},
		{"unconsumed-result", 360, 7<<8 | 2, false},
		{"zero-join-generation", 512, 0, false},
		{"join-wait-target", 520, 1, false},
		{"owned-region-live", 640, 7<<8 | 1, false},
		{"free-with-retired-owner", 640, ^uint64(255) | 15, false},
		{"mailbox-first", 16, 1, false},
		{"mailbox-last", 352, 1, false},
		{"result-transfer", 368, 1, false},
		{"owner-domain-pair", 648, 1, false},
		{"owner-tail", 888, 1, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			row := actorTerminalCompositeFixtureV3(7)
			binary.LittleEndian.PutUint64(row[test.at:], test.value)
			if got := actorTerminalCompositeValidV3(row); got != test.valid {
				t.Fatalf("composite fixture verdict = %v, want %v", got, test.valid)
			}
			if actorTerminalCompositeValidV3(row[:895]) {
				t.Fatal("short composite accepted")
			}
			if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
				_, status := actorTerminalLogicalProbeV3(t, "logical_row_composite", row, 11, 13)
				if (status == 0) != test.valid {
					t.Fatalf("native composite verdict = %d, want valid=%v", status, test.valid)
				}
			}
		})
	}
	retired := actorTerminalCompositeFixtureV3(7)
	binary.LittleEndian.PutUint64(retired[8:], 7<<16|9)
	binary.LittleEndian.PutUint64(retired[640:], ^uint64(255)|15)
	if !actorTerminalCompositeValidV3(retired) {
		t.Fatal("max-epoch retired owner with retired Actor refused")
	}
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		_, status := actorTerminalLogicalProbeV3(t, "logical_row_composite", retired, 11, 13)
		if status != 0 {
			t.Fatal("native max-epoch retired owner refused")
		}
	}
}

func TestActorTaskTerminalProducerCandidateV3CompositeLogicalNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native linux-x64 fixture")
	}
	closed, _, _ := actorTerminalTestIdentityV3(t)
	const parent = uint64(0x100000009)
	for _, actors := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("reclaimed-actors-%d", actors), func(t *testing.T) {
			source := make([]byte, 4096*896)
			for ordinal := 0; ordinal < 4096; ordinal++ {
				generation := uint64(1)
				if ordinal < actors {
					generation = 0x100000002
				}
				copy(source[ordinal*896:], actorTerminalCompositeFixtureV3(generation))
			}
			// These are terminal byte fixtures after modeled reclamation. They
			// are not evidence that a native Actor ran, joined or was reclaimed.
			for _, r := range actorTerminalLogicalRangesV3() {
				if r.rank != 1 {
					continue
				}
				scratch, status := actorTerminalLogicalProbeV3(t, actorTerminalLogicalLabelV3(r),
					source, parent, 0x20000000b)
				if status != 0 {
					t.Fatalf("native logical census %d refused: %d", r.entry, status)
				}
				want := actorTerminalLogicalEntryFixtureV3(r, parent, closed.core, source)
				at := actorTerminalInventoryOffsetV3(r.rank, r.entry)
				if !bytes.Equal(scratch[at:at+128], want[:]) {
					t.Fatalf("entry %d differs from independent census frame", r.entry)
				}
				if !bytes.Equal(scratch[5504:6272], make([]byte, 768)) {
					t.Fatal("partial census published a group receipt")
				}
			}
		})
	}
	for _, test := range []struct {
		name   string
		parent uint64
		change bool
	}{
		{"changed-last-record", parent, true}, {"zero-parent-generation", 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := bytes.Repeat(actorTerminalCompositeFixtureV3(1), 4096)
			if test.change {
				binary.LittleEndian.PutUint64(source[len(source)-8:], 1)
			}
			r := actorTerminalLogicalRangesV3()[0]
			scratch, status := actorTerminalLogicalProbeV3(t, actorTerminalLogicalLabelV3(r),
				source, test.parent, 19)
			at := actorTerminalInventoryOffsetV3(r.rank, r.entry)
			if status != 1 || binary.LittleEndian.Uint32(scratch[at+124:]) != 0 {
				t.Fatal("invalid source staged a finalized inventory entry")
			}
		})
	}
}

func actorTerminalLogicalEntryFixtureV3(r actorTerminalLogicalRangeV3, parent uint64,
	group [32]byte, source []byte,
) [128]byte {
	h := sha256.New()
	rangeFixture := actorTerminalRangeV3{
		rank: r.rank, entry: r.entry, count: r.count, stride: r.stride,
	}
	actorTerminalCensusPrefixFixtureV3(h, rangeFixture)
	for ordinal := uint32(0); ordinal < r.count; ordinal++ {
		at := int(ordinal) * int(r.stride)
		record := actorTerminalCensusRecordFixtureV3(rangeFixture, uint64(ordinal), parent,
			group, source[at:at+int(r.stride)])
		h.Write(record[:])
	}
	var entry [128]byte
	binary.LittleEndian.PutUint32(entry[0:], 1)
	binary.LittleEndian.PutUint32(entry[4:], 128)
	binary.LittleEndian.PutUint32(entry[8:], r.rank)
	binary.LittleEndian.PutUint32(entry[12:], r.entry)
	binary.LittleEndian.PutUint32(entry[20:], 4)
	binary.LittleEndian.PutUint64(entry[24:], parent)
	binary.LittleEndian.PutUint64(entry[40:], uint64(r.count))
	copy(entry[48:80], group[:])
	copy(entry[80:112], h.Sum(nil))
	binary.LittleEndian.PutUint32(entry[124:], 1)
	return entry
}

// This isolated ELF driver mprotects its own fixture pages before the private
// byte helper runs. It does not bind the public entry or a native origin getter.
func actorTerminalLogicalProbeV3(t *testing.T, label string, source []byte,
	parentGeneration, mappingGeneration uint64,
) ([]byte, uint64) {
	t.Helper()
	closed, _, _ := actorTerminalTestIdentityV3(t)
	candidate, err := buildActorTerminalCodeV3(closed)
	if err != nil {
		t.Fatal(err)
	}
	const sourceBase = uint64(0x10000000)
	const scratchBase = uint64(0x30000000)
	g := &runtimeTrustedGateEmitterV1{labels: make(map[string]int)}
	x := runtimeTrustedSHA256X64EmitterV1{gate: g}
	x.groupImm32(true, 4, 4, ^uint32(63))
	x.sub64Imm32(4, 16)
	x.mov32Imm(0, 10)
	appendRuntimeTrustedMov64ImmV1(x, 7, sourceBase)
	x.mov32Imm(6, uint32((len(source)+4095)&^4095))
	x.mov32Imm(2, 1)
	g.code = append(g.code, 0x0f, 0x05)
	x.cmp64Imm8(0, 0)
	g.jne("fixture_failure")
	for _, reg := range []int{3, 5, 12, 13, 14, 15} {
		appendRuntimeTrustedMov64ImmV1(x, reg, 0x5a00000000000000+uint64(reg))
	}
	g.call("public_entry")
	actorTerminalEqualLiteralV3(x, 0, uint64(runtimeabi.MemoryRuntimeV2StatusBusy), "fixture_failure")
	appendRuntimeTrustedMov64ImmV1(x, 7, sourceBase)
	appendRuntimeTrustedMov64ImmV1(x, 6, scratchBase)
	appendRuntimeTrustedMov64ImmV1(x, 2, parentGeneration)
	appendRuntimeTrustedMov64ImmV1(x, 1, mappingGeneration)
	g.call("fixture_helper")
	x.store64(4, 0, 0)
	for _, reg := range []int{3, 5, 12, 13, 14, 15} {
		actorTerminalEqualLiteralV3(x, reg, 0x5a00000000000000+uint64(reg), "fixture_failure")
	}
	x.mov32Imm(0, 1)
	x.mov32Imm(7, 1)
	x.mov64(6, 4)
	x.mov32Imm(2, 8)
	g.code = append(g.code, 0x0f, 0x05)
	x.mov32Imm(0, 1)
	x.mov32Imm(7, 1)
	appendRuntimeTrustedMov64ImmV1(x, 6, scratchBase)
	x.mov32Imm(2, actorTerminalScratchBytesV3)
	g.code = append(g.code, 0x0f, 0x05)
	x.mov32Imm(0, 231)
	x.xor32(7, 7)
	g.code = append(g.code, 0x0f, 0x05, 0x0f, 0x0b)
	g.label("fixture_failure")
	x.mov32Imm(0, 231)
	x.mov32Imm(7, 99)
	g.code = append(g.code, 0x0f, 0x05, 0x0f, 0x0b)
	helper, exists := candidate.g.labels[label]
	if !exists {
		t.Fatalf("native helper absent: %s", label)
	}
	g.labels["fixture_helper"] = len(g.code) + helper
	g.labels["public_entry"] = len(g.code)
	g.code = append(g.code, candidate.g.code...)
	if err := g.patch(); err != nil {
		t.Fatal(err)
	}
	image := actorTerminalFixtureELFV3(g.code, source, sourceBase, scratchBase)
	directory := t.TempDir()
	path := filepath.Join(directory, "terminal-logical-census")
	if err := os.WriteFile(path, image, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", "-c", "ulimit -v 1600000; exec \"$1\"", "sh", path)
	output, err := command.CombinedOutput()
	if err != nil || len(output) != 8+actorTerminalScratchBytesV3 {
		t.Fatalf("native census fixture: %v, output bytes=%d, context=%v", err, len(output), ctx.Err())
	}
	return output[8:], binary.LittleEndian.Uint64(output[:8])
}

func actorTerminalFixtureELFV3(code, source []byte, sourceBase, scratchBase uint64) []byte {
	align := func(n int) int { return (n + 4095) &^ 4095 }
	codeEnd := 4096 + len(code)
	sourceAt := align(codeEnd)
	scratchAt := sourceAt + align(len(source))
	image := make([]byte, scratchAt+actorTerminalScratchBytesV3)
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:], 2)
	binary.LittleEndian.PutUint16(image[18:], 62)
	binary.LittleEndian.PutUint32(image[20:], 1)
	binary.LittleEndian.PutUint64(image[24:], 0x401000)
	binary.LittleEndian.PutUint64(image[32:], 64)
	binary.LittleEndian.PutUint16(image[52:], 64)
	binary.LittleEndian.PutUint16(image[54:], 56)
	binary.LittleEndian.PutUint16(image[56:], 3)
	for i, segment := range []struct {
		offset int
		base   uint64
		size   int
		flags  uint32
	}{
		{0, 0x400000, codeEnd, 5},
		{sourceAt, sourceBase, align(len(source)), 6},
		{scratchAt, scratchBase, actorTerminalScratchBytesV3, 6},
	} {
		at := 64 + i*56
		binary.LittleEndian.PutUint32(image[at:], 1)
		binary.LittleEndian.PutUint32(image[at+4:], segment.flags)
		binary.LittleEndian.PutUint64(image[at+8:], uint64(segment.offset))
		binary.LittleEndian.PutUint64(image[at+16:], segment.base)
		binary.LittleEndian.PutUint64(image[at+24:], segment.base)
		binary.LittleEndian.PutUint64(image[at+32:], uint64(segment.size))
		binary.LittleEndian.PutUint64(image[at+40:], uint64(segment.size))
		binary.LittleEndian.PutUint64(image[at+48:], 4096)
	}
	copy(image[4096:], code)
	copy(image[sourceAt:], source)
	return image
}

func actorTerminalRelationFixtureV3(entry uint32, closedActor bool) []byte {
	sizes := map[uint32]int{3: 128, 4: 128, 5: 128, 6: 128, 7: 32, 8: 64, 9: 192, 10: 64}
	row := make([]byte, sizes[entry])
	put := func(at int, value uint64) { binary.LittleEndian.PutUint64(row[at:], value) }
	switch entry {
	case 3:
		if closedActor {
			for _, field := range []struct {
				at    int
				value uint64
			}{
				{0, uint64(2)<<32 | 2}, {8, 0x100000003}, {32, 0x200000005},
				{48, 0x40000000}, {56, 1}, {64, 7}, {72, 11},
			} {
				put(field.at, field.value)
			}
		}
	case 4, 5, 6:
		put(0, uint64(1)<<32|uint64(entry-3)<<4)
		if entry == 4 {
			put(112, ^uint64(0))
		}
		if entry == 5 {
			put(80, ^uint64(0))
		}
		if entry == 6 {
			put(80, uint64(^uint32(0)))
		}
	case 7, 8, 9:
		put(0, uint64(1)<<32)
	}
	return row
}

func TestActorTaskTerminalProducerCandidateV3RelationEndpoints(t *testing.T) {
	for _, test := range []struct {
		name          string
		entry         uint32
		at            int
		value         uint64
		closed, valid bool
	}{
		{"unused-root", 3, 0, 0, false, true},
		{"closed-root", 3, 0, uint64(2)<<32 | 2, true, true},
		{"root-creators", 3, 0, uint64(2)<<32 | 6, true, false},
		{"root-live-count", 3, 16, 1, true, false},
		{"root-remote-lease", 3, 80, 1, true, false},
		{"initial-link-NONE", 4, 112, ^uint64(0), false, true},
		{"initial-monitor-NONE", 5, 80, ^uint64(0), false, true},
		{"initial-watch-NONE", 6, 80, uint64(^uint32(0)), false, true},
		{"wrong-link-kind", 4, 0, uint64(1)<<32 | 0x20, false, false},
		{"live-link", 4, 0, uint64(1)<<32 | 0x12, false, false},
		{"monitor-credit", 5, 64, 1, false, false},
		{"watch-route", 6, 88, 1, false, false},
		{"credit-zero-generation", 7, 0, 0, false, false},
		{"credit-queued", 7, 0, uint64(1)<<32 | 4, false, false},
		{"credit-retired", 7, 0, uint64(^uint32(0))<<32 | 7, false, true},
		{"credit-premature-retirement", 7, 0, uint64(1)<<32 | 7, false, false},
		{"claim-tombstone", 8, 0, uint64(1)<<32 | 3, false, true},
		{"claim-live", 8, 0, uint64(1)<<32 | 2, false, false},
		{"claim-retired", 8, 0, uint64(^uint32(0))<<32 | 4, false, true},
		{"registry-unbound", 9, 0, uint64(1)<<32 | 2, false, true},
		{"registry-bound", 9, 0, uint64(1)<<32 | 4, false, false},
		{"registry-owner", 9, 136, 1, false, false},
		{"event-live", 10, 0, 1, false, false},
		{"event-tail", 10, 56, 1, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			row := actorTerminalRelationFixtureV3(test.entry, test.closed)
			binary.LittleEndian.PutUint64(row[test.at:], test.value)
			if actorTerminalRelationRowValidV3(test.entry, row) != test.valid ||
				actorTerminalRelationRowValidV3(test.entry, row[:len(row)-1]) {
				t.Fatal("relation fixture verdict or source-size check differs")
			}
			if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
				_, status := actorTerminalLogicalProbeV3(t,
					fmt.Sprintf("logical_row_relation_%d", test.entry), row, 11, 13)
				if (status == 0) != test.valid {
					t.Fatalf("native relation verdict=%d, want valid=%v", status, test.valid)
				}
			}
		})
	}
	for _, entry := range []uint32{4, 5, 6} {
		row := actorTerminalRelationFixtureV3(entry, false)
		clear(row[8:])
		binary.LittleEndian.PutUint64(row, uint64(2)<<32|uint64(entry-3)<<4)
		if !actorTerminalRelationRowValidV3(entry, row) {
			t.Fatal("model-scrubbed successor relation refused")
		}
		binary.LittleEndian.PutUint64(row, uint64(^uint32(0))<<32|uint64(entry-3)<<4|7)
		if !actorTerminalRelationRowValidV3(entry, row) {
			t.Fatal("scrubbed exhausted relation refused")
		}
	}
	retired := actorTerminalRelationFixtureV3(9, false)
	binary.LittleEndian.PutUint64(retired, uint64(1)<<32|6)
	binary.LittleEndian.PutUint64(retired[8:], ^uint64(0))
	if !actorTerminalRelationRowValidV3(9, retired) {
		t.Fatal("exhausted binding with retained record generation refused")
	}
}

func TestActorTaskTerminalProducerCandidateV3RelationLogicalNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native linux-x64 fixture")
	}
	closed, _, _ := actorTerminalTestIdentityV3(t)
	const parent = uint64(0x100000009)
	for _, actors := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("closed-actor-fixtures-%d", actors), func(t *testing.T) {
			var scanned uint64
			for _, r := range actorTerminalRelationsRangesV3() {
				source := bytes.Repeat(actorTerminalRelationFixtureV3(r.entry, false), int(r.count))
				if r.entry == 3 {
					for ordinal := 0; ordinal < actors; ordinal++ {
						copy(source[ordinal*128:], actorTerminalRelationFixtureV3(3, true))
					}
				}
				scratch, status := actorTerminalLogicalProbeV3(t, actorTerminalLogicalLabelV3(r),
					source, parent, 0x20000000b)
				if status != 0 {
					t.Fatalf("rank-3 entry %d refused: %d", r.entry, status)
				}
				want := actorTerminalLogicalEntryFixtureV3(r, parent, closed.relations, source)
				at := actorTerminalInventoryOffsetV3(r.rank, r.entry)
				if !bytes.Equal(scratch[at:at+128], want[:]) {
					t.Fatalf("rank-3 entry %d differs from independent census", r.entry)
				}
				scanned += uint64(r.count)
			}
			if scanned != 794624 {
				t.Fatal("rank-3 logical source coverage differs")
			}
		})
	}
	r := actorTerminalRelationsRangesV3()[6]
	source := bytes.Repeat(actorTerminalRelationFixtureV3(r.entry, false), int(r.count))
	binary.LittleEndian.PutUint64(source[len(source)-8:], 1)
	scratch, status := actorTerminalLogicalProbeV3(
		t, actorTerminalLogicalLabelV3(r), source, parent, 19,
	)
	at := actorTerminalInventoryOffsetV3(r.rank, r.entry)
	if status != 1 || binary.LittleEndian.Uint32(scratch[at+124:]) != 0 {
		t.Fatal("changed last registry record finalized a census")
	}
}

func actorTerminalScopeFixtureV3(entry uint32, ordinal, epoch uint64) []byte {
	sizes := map[uint32]int{2: 256, 3: 320, 4: 192, 5: 576}
	row := make([]byte, sizes[entry])
	put := func(at int, value uint64) { binary.LittleEndian.PutUint64(row[at:], value) }
	switch entry {
	case 2:
		put(0, epoch<<16|4)
		put(8, ordinal+1)
		put(16, 0x100000009)
		put(120, 1)
		if ordinal == 4096 {
			put(120, 3)
			put(168, epoch<<4)
		}
		digest := sha256.Sum256([]byte("detached-scope-owner-contract-fixture"))
		copy(row[192:224], digest[:])
	case 3:
		put(0, epoch<<8)
		put(8, epoch)
	case 4:
		put(0, epoch<<12)
	case 5:
		if ordinal == 4096 {
			put(0, 0x100000009)
		}
	}
	return row
}

func TestActorTaskTerminalProducerCandidateV3ScopeEndpoints(t *testing.T) {
	for _, test := range []struct {
		name    string
		entry   uint32
		ordinal uint64
		at      int
		value   uint64
		valid   bool
	}{
		{"closed-owner", 2, 0, 0, 3<<16 | 4, true},
		{"EMPTY-owner-contract-refusal", 2, 0, 0, 3 << 16, false},
		{"active-owner", 2, 0, 0, 3<<16 | 2, false},
		{"owner-wait-target", 2, 0, 80, 1, false},
		{"owner-live-bitmap", 2, 0, 24, 1, false},
		{"owner-retired-bitmap", 2, 0, 32, 0xffffffff, true},
		{"owner-bitmap-overflow", 2, 0, 32, uint64(1) << 32, false},
		{"coordinator-closed", 2, 4096, 0, 3<<16 | 4, true},
		{"coordinator-armed", 2, 4096, 168, 3<<4 | 1, false},
		{"coordinator-deadline", 2, 4096, 136, 1, false},
		{"scope-open", 3, 0, 0, 3<<8 | 2, false},
		{"scope-canceling", 3, 0, 0, 3<<8 | 3, false},
		{"scope-publisher", 3, 0, 88, 1, false},
		{"scope-generation-mismatch", 3, 0, 8, 4, false},
		{"membership-live", 4, 0, 0, 3<<12 | 2, false},
		{"membership-result-owner", 4, 0, 0, 3<<12 | 0x80, false},
		{"membership-parent", 4, 0, 16, 1, false},
		{"membership-retired", 4, 0, 0, ^uint64(4095) | 8, true},
		{"completion-empty", 5, 0, 0, 0, true},
		{"completion-stale-owner", 5, 0, 0, 1, false},
		{"completion-pending", 5, 0, 16, 1, false},
		{"coordinator-completion", 5, 4096, 8, 17, true},
		{"coordinator-completion-zero-owner", 5, 4096, 0, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			row := actorTerminalScopeFixtureV3(test.entry, test.ordinal, 3)
			binary.LittleEndian.PutUint64(row[test.at:], test.value)
			if actorTerminalScopeRowValidV3(test.entry, row, test.ordinal) != test.valid ||
				actorTerminalScopeRowValidV3(test.entry, row[:len(row)-1], test.ordinal) {
				t.Fatal("scope fixture verdict or source-size check differs")
			}
			if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
				_, status := actorTerminalLogicalProbeV3(t,
					fmt.Sprintf("logical_row_scope_%d", test.entry), row, test.ordinal, 13)
				if (status == 0) != test.valid {
					t.Fatalf("native scope verdict=%d", status)
				}
			}
		})
	}
}

func TestActorTaskTerminalProducerCandidateV3ScopeLogicalNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native linux-x64 fixture")
	}
	closed, _, _ := actorTerminalTestIdentityV3(t)
	const parent = uint64(0x100000009)
	// These are source-byte fixtures for drained close/cancel successors.
	// EMPTY owners from the current real unbind path are refused above; this
	// fixture cannot supply the missing authentic CLOSED-owner publication.
	for _, test := range []struct {
		name  string
		epoch uint64
	}{
		{"close-successor-fixture", 2}, {"cancel-successor-fixture", 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			var scanned uint64
			for _, r := range actorTerminalScopeRangesV3() {
				if r.rank != 2 {
					continue
				}
				source := make([]byte, int(r.count)*int(r.stride))
				for ordinal := uint32(0); ordinal < r.count; ordinal++ {
					copy(source[int(ordinal)*int(r.stride):],
						actorTerminalScopeFixtureV3(r.entry, uint64(ordinal), test.epoch))
				}
				scratch, status := actorTerminalLogicalProbeV3(t, actorTerminalLogicalLabelV3(r),
					source, parent, 0x20000000b)
				if status != 0 {
					t.Fatalf("rank-2 entry %d refused: %d", r.entry, status)
				}
				want := actorTerminalLogicalEntryFixtureV3(r, parent, closed.scope, source)
				at := actorTerminalInventoryOffsetV3(r.rank, r.entry)
				if !bytes.Equal(scratch[at:at+128], want[:]) {
					t.Fatalf("rank-2 entry %d differs from independent census", r.entry)
				}
				scanned += uint64(r.count)
			}
			if scanned != 143394 {
				t.Fatal("rank-2 logical source coverage differs")
			}
		})
	}
}

func TestActorTaskTerminalProducerCandidateV3KernelScopeLogicalNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native linux-x64 fixture")
	}
	closed, _, _ := actorTerminalTestIdentityV3(t)
	const parent = uint64(0x100000009)
	// These distinct retained epochs model consumed endpoints. They do not
	// assert that a live timer fired or that its ACK/unmap protocol ran.
	for _, route := range []struct {
		name  string
		epoch uint64
	}{
		{"deadline-fire-consumed-fixture", 3}, {"deadline-abort-consumed-fixture", 7},
	} {
		t.Run(route.name, func(t *testing.T) {
			var scanned uint64
			for _, r := range actorTerminalScopeRangesV3() {
				if r.rank != 5 {
					continue
				}
				predicates := map[uint32]actorTerminalPredicateV3{
					3: actorTerminalScopeBindingV3, 4: actorTerminalDeadlineNodeV3,
					5: actorTerminalDeadlineHeapV3, 6: actorTerminalDeadlineHeaderV3,
				}
				row := actorTerminalValidRowFixtureV3(predicates[r.entry])
				if r.entry == 4 {
					binary.LittleEndian.PutUint64(row[8:], route.epoch<<32|5)
					binary.LittleEndian.PutUint64(row[48:], route.epoch<<32|5)
					binary.LittleEndian.PutUint64(row[88:], (57+route.epoch)<<16)
				}
				if r.entry == 6 {
					binary.LittleEndian.PutUint64(row[40:], 100+route.epoch)
					binary.LittleEndian.PutUint64(row[1160:], 87+route.epoch)
					binary.LittleEndian.PutUint64(row[1168:], 87+route.epoch)
				}
				source := bytes.Repeat(row, int(r.count))
				scratch, status := actorTerminalLogicalProbeV3(t, actorTerminalLogicalLabelV3(r),
					source, parent, 0x20000000b)
				if status != 0 {
					t.Fatalf("rank-5 entry %d refused: %d", r.entry, status)
				}
				want := actorTerminalLogicalEntryFixtureV3(r, parent, closed.kernelScope, source)
				at := actorTerminalInventoryOffsetV3(r.rank, r.entry)
				if !bytes.Equal(scratch[at:at+128], want[:]) {
					t.Fatalf("rank-5 entry %d differs from independent census", r.entry)
				}
				scanned += uint64(r.count)
			}
			if scanned != 41234 {
				t.Fatal("rank-5 logical source coverage differs")
			}
		})
	}
}

func TestActorTaskTerminalProducerCandidateV3ChildSizesRemainExact(t *testing.T) {
	closed, _, _ := actorTerminalTestIdentityV3(t)
	for _, test := range []struct {
		name  string
		kind  int
		bytes uint64
	}{
		{"structured", 2, 46153728}, {"KernelScope", 5, 2113536}, {"Deadline", 6, 548864},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := actorTerminalValidGeometryFixtureV3(closed)
			if closed.child[test.kind-1].Extent != test.bytes ||
				!actorTerminalGeometryValidV3(fixture, closed) {
				t.Fatal("exact child extent refused")
			}
			binary.LittleEndian.PutUint64(fixture.sources[test.kind-1][8:], test.bytes-4096)
			if actorTerminalGeometryValidV3(fixture, closed) {
				t.Fatal("mismatched child extent accepted")
			}
		})
	}
}

func actorTerminalKernelActorFixtureV3(
	entry uint32, state runtimeabi.ActivationTicketStateV1,
) []byte {
	if entry == 5 {
		row := make([]byte, 16)
		binary.LittleEndian.PutUint64(row, 4096)
		return row
	}
	row := make([]byte, 192)
	generation := uint32(7)
	if state == runtimeabi.ActivationTicketRetiredV1 {
		generation = runtimeabi.ActivationTerminalFirstV1
	}
	control, _ := runtimeabi.PackKernelTicketControlV1(
		runtimeabi.TicketKindActivationV1, state, generation,
	)
	binary.LittleEndian.PutUint64(row, control)
	cancel := uint64(generation) << 32
	if state == runtimeabi.ActivationTicketDormantV1 {
		binary.LittleEndian.PutUint64(row[16:], runtimeabi.EncodeKernelHandleV1(3, 1))
		binary.LittleEndian.PutUint64(row[24:], 0x100000009)
		digest := runtimeabi.ActivationDescriptorDigestBytesV1()
		copy(row[32:], digest[:])
	}
	if state == runtimeabi.ActivationTicketRetiredV1 {
		cancel |= uint64(runtimeabi.CancelReasonShutdownV1)
	}
	binary.LittleEndian.PutUint64(row[168:], cancel)
	return row
}

func TestActorTaskTerminalProducerCandidateV3KernelActorEndpoints(t *testing.T) {
	for _, test := range []struct {
		name    string
		entry   uint32
		state   runtimeabi.ActivationTicketStateV1
		ordinal uint64
		at      int
		value   uint64
		valid   bool
	}{
		{"unbound", 2, runtimeabi.ActivationTicketUnboundV1, 0, 8, 0, true},
		{"dormant", 2, runtimeabi.ActivationTicketDormantV1, 0, 8, 0, true},
		{"retired-scrubbed", 2, runtimeabi.ActivationTicketRetiredV1, 0, 8, 0, true},
		{"reserving", 2, runtimeabi.ActivationTicketReservingV1, 0, 8, 0, false},
		{"published", 2, runtimeabi.ActivationTicketPublishedV1, 0, 8, 0, false},
		{"claimed", 2, runtimeabi.ActivationTicketClaimedV1, 0, 8, 0, false},
		{"binding", 2, runtimeabi.ActivationTicketBindingV1, 0, 8, 0, false},
		{"unbinding", 2, runtimeabi.ActivationTicketUnbindingV1, 0, 8, 0, false},
		{"physical-batch-partition", 2, runtimeabi.ActivationTicketUnboundV1, 4096, 8, 0, false},
		{"kind-mismatch", 2, runtimeabi.ActivationTicketUnboundV1, 0, 0, 7<<32 | 2, false},
		{"zero-generation", 2, runtimeabi.ActivationTicketUnboundV1, 0, 0, 1, false},
		{"flags", 2, runtimeabi.ActivationTicketDormantV1, 0, 8, 1, false},
		{"descriptor", 2, runtimeabi.ActivationTicketDormantV1, 0, 64, 1, false},
		{"result", 2, runtimeabi.ActivationTicketDormantV1, 0, 160, 1, false},
		{"stale-cancel", 2, runtimeabi.ActivationTicketDormantV1, 0, 168, 6 << 32, false},
		{"live-cancel", 2, runtimeabi.ActivationTicketDormantV1, 0, 168, 7<<32 | 1, false},
		{"reserved-tail", 2, runtimeabi.ActivationTicketDormantV1, 0, 184, 1, false},
		{"domain-zero-generation", 2, runtimeabi.ActivationTicketDormantV1, 0, 16, 1, false},
		{"domain-zero-slot", 2, runtimeabi.ActivationTicketDormantV1, 0, 16, 3 << 32, false},
		{"domain-out-of-range", 2, runtimeabi.ActivationTicketDormantV1, 0, 16, 3<<32 | 17, false},
		{"owner-zero-generation", 2, runtimeabi.ActivationTicketDormantV1, 0, 24, 0, false},
		{"descriptor-digest", 2, runtimeabi.ActivationTicketDormantV1, 0, 32, 0, false},
		{"unbound-owner", 2, runtimeabi.ActivationTicketUnboundV1, 0, 24, 1, false},
		{
			"retired-before-reserve", 2, runtimeabi.ActivationTicketRetiredV1, 0, 0,
			7<<32 | 5<<16 | 1, false,
		},
		{"retired-owner-needs-proof", 2, runtimeabi.ActivationTicketRetiredV1, 0, 24, 1, false},
		{
			"retired-without-shutdown", 2, runtimeabi.ActivationTicketRetiredV1, 0, 168,
			uint64(runtimeabi.ActivationTerminalFirstV1) << 32, false,
		},
		{"queue-cell-zero-index-nonzero-sequence", 5, 0, 0, 0, 4096, true},
		{"queue-cell-zero-sequence", 5, 0, 0, 0, 0, false},
		{"queue-cell-live-handle", 5, 0, 0, 8, 7<<32 | 1, false},
		{"queue-cell-out-of-range", 5, 0, 4096, 8, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			row := actorTerminalKernelActorFixtureV3(test.entry, test.state)
			binary.LittleEndian.PutUint64(row[test.at:], test.value)
			if actorTerminalKernelActorRowValidV3(test.entry, row, test.ordinal) != test.valid ||
				actorTerminalKernelActorRowValidV3(test.entry, row[:len(row)-1], test.ordinal) {
				t.Fatal("Kernel Actor endpoint or size verdict differs")
			}
			if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
				predicate := "activation_ticket"
				if test.entry == 5 {
					predicate = "global_queue"
				}
				_, status := actorTerminalLogicalProbeV3(t, "logical_row_"+predicate, row, test.ordinal, 13)
				if (status == 0) != test.valid {
					t.Fatalf("native Kernel Actor verdict=%d", status)
				}
			}
		})
	}
}

func actorTerminalTicketBytesV3(slot *runtimeabi.KernelTicketSlotV1) []byte {
	row := make([]byte, 192)
	for _, field := range []struct {
		at    int
		value uint64
	}{
		{0, slot.Control.Load()}, {16, slot.DomainHandle}, {24, slot.OwnerGeneration},
		{160, slot.ResultEpoch.Load()}, {168, slot.CancelWord.Load()},
	} {
		binary.LittleEndian.PutUint64(row[field.at:], field.value)
	}
	binary.LittleEndian.PutUint32(row[8:], slot.Flags.Load())
	binary.LittleEndian.PutUint32(row[12:], slot.ReservedZero0)
	copy(row[32:], slot.DescriptorContractDigest[:])
	copy(row[64:], slot.DescriptorStorage[:])
	copy(row[176:], slot.ReservedZero2[:])
	return row
}

func TestActorTaskTerminalProducerCandidateV3KernelActorModeledTurnsNativeCensus(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native linux-x64 fixture")
	}
	closed, _, _ := actorTerminalTestIdentityV3(t)
	const parent = uint64(0x100000009)
	// Only the census executes natively. Turns use the Go ticket model; the
	// queue below is a read-only endpoint fixture, not a native queue producer.
	for _, turns := range []int{1, 1000} {
		t.Run(fmt.Sprintf("modeled-turns-%d", turns), func(t *testing.T) {
			ticket, err := runtimeabi.NewKernelTicketV1(0)
			if err != nil {
				t.Fatal(err)
			}
			domain := runtimeabi.EncodeKernelHandleV1(3, 1)
			digest := runtimeabi.ActivationDescriptorDigestBytesV1()
			if err := ticket.BindActivationV1(domain, parent, digest); err != nil {
				t.Fatal(err)
			}
			header := runtimeabi.ExecJobHeaderV1{
				ABIVersion:  runtimeabi.ExecutionKernelABIVersionV1,
				HeaderBytes: runtimeabi.ExecJobHeaderBytesV1,
				EntryID:     0x1000, DomainHandle: domain, DescriptorGeneration: parent,
				DescriptorContractDigest: digest, LaneCount: 1,
			}
			for turn := 0; turn < turns; turn++ {
				handle, err := ticket.ReserveActivationV1(header)
				if err != nil {
					t.Fatal(err)
				}
				if err := ticket.PublishActivationV1(handle); err != nil {
					t.Fatal(err)
				}
				if err := ticket.ClaimActivationV1(handle); err != nil {
					t.Fatal(err)
				}
				if err := ticket.CompleteActivationV1(handle); err != nil {
					t.Fatal(err)
				}
			}
			_, state, generation, ok := runtimeabi.UnpackKernelTicketControlV1(ticket.Slot.Control.Load())
			if !ok || state != uint16(runtimeabi.ActivationTicketDormantV1) ||
				generation != uint32(turns+1) {
				t.Fatal("modeled claims did not reach the recycled endpoint")
			}
			for _, r := range actorTerminalKernelActorRangesV3() {
				source := bytes.Repeat(actorTerminalKernelActorFixtureV3(r.entry,
					runtimeabi.ActivationTicketUnboundV1), int(r.count))
				if r.entry == 2 {
					copy(source, actorTerminalTicketBytesV3(&ticket.Slot))
				}
				if r.entry == 5 {
					for ordinal := uint32(0); ordinal < r.count; ordinal++ {
						binary.LittleEndian.PutUint64(source[int(ordinal)*16:], uint64(turns)+uint64(ordinal)+1)
					}
				}
				scratch, status := actorTerminalLogicalProbeV3(
					t, actorTerminalLogicalLabelV3(r), source, parent, 13,
				)
				want := actorTerminalLogicalEntryFixtureV3(r, parent, closed.kernelActor, source)
				at := actorTerminalInventoryOffsetV3(r.rank, r.entry)
				if status != 0 || !bytes.Equal(scratch[at:at+128], want[:]) {
					t.Fatalf("native rank-4 entry %d refused or differs from independent census: %d",
						r.entry, status)
				}
				// A late pending ticket or a zero ring sequence leaves the
				// entry unpublished; it cannot be mistaken for shutdown.
				if r.entry == 2 {
					pending, _ := runtimeabi.PackKernelTicketControlV1(runtimeabi.TicketKindActivationV1,
						runtimeabi.ActivationTicketPublishedV1, 7)
					binary.LittleEndian.PutUint64(source[len(source)-192:], pending)
				} else {
					clear(source[:8])
				}
				scratch, status = actorTerminalLogicalProbeV3(
					t, actorTerminalLogicalLabelV3(r), source, parent, 13,
				)
				if status == 0 || binary.LittleEndian.Uint32(scratch[at+124:]) != 0 {
					t.Fatal("pending/zero-sequence source published an inventory")
				}
			}
		})
	}
}

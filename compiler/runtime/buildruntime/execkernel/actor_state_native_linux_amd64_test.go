//go:build linux && amd64

package execkernel

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"syscall"
	"testing"
	"time"
)

// These fixtures run the unselected Actor state V2 native Code in static ELF
// executables with logging provider stubs. The Go-model differential tests
// live in actorsrt/actor_state_native_v2_linux_amd64_test.go; this file holds
// the native-only routes the model cannot reach (provider stub failures) and
// the multi-thread drop race.
const (
	snfMappingV2  = uint64(0x1100000)
	snfLogV2      = uint64(0x1200000)
	snfOpsV2      = uint64(0x1300000)
	snfEnvV2      = uint64(0x1310000)
	snfTemplateV2 = uint64(0x1320000)
	snfStackV2    = uint64(0x1800000)
	snfResultsV2  = uint64(0x2000000)

	snfRootV2       = uint64(0x1300000_0000)
	snfTokenV2      = uint64(7)
	snfGenerationV2 = uint64(5)
	snfDomainV2     = uint64(0xd0)
	snfAuthorityV2  = uint64(0xa0)
	snfStateBytesV2 = uint64(16)

	snfBorrowV2  = 0x400
	snfInoutV2   = 0x600
	snfDropV2    = 0x800
	snfSourceV2  = 0xc00
	snfDestV2    = 0xd00
	snfLogMaxV2  = 120
	snfLogSizeV2 = 8 + 64*snfLogMaxV2

	// Control words: saved RSP, the injected stub index plus one, its RAX,
	// and a flag that makes ALLOC return the zero allocation.
	snfInjectV2    = 8
	snfStatusV2    = 16
	snfZeroAllocV2 = 24

	// Race control words and the 256-byte per-round result row.
	snfRaceRoundV2 = 8
	snfRaceDoneV2  = 16
	snfRaceBadV2   = 24
	snfRaceReadyV2 = 32
	snfRaceRowV2   = 256
	snfRaceRouteV2 = 128
	snfRaceStackV2 = 16384
)

var snfStubNamesV2 = []string{
	"DOMAIN_CHECK", "CHARGE", "ALLOC", "WRITE", "DROP_BEGIN", "ZERO_RANGE",
	"ZERO_ALL", "DROP_FINISH", "RELEASE", "CLOSE", "TICKET", "SLOT_RELEASE", "READ",
}

type snfCallV2 struct {
	stub int
	args [6]uint64
}

func (call snfCallV2) String() string {
	return fmt.Sprintf("%s%x", snfStubNamesV2[call.stub], call.args)
}

type snfConfigV2 struct {
	inject    int // stub index + 1, or 0
	status    uint64
	zeroAlloc bool
	fault     uint64
	reason    uint64
	dropFault uint64
	steps     []string
}

type snfOutcomeV2 struct {
	record  []byte
	ops     []byte
	calls   []snfCallV2
	results [][2]uint64
}

func snfDigestsV2() ([32]byte, [32]byte) {
	return sha256.Sum256([]byte("snf runtime descriptor")),
		sha256.Sum256([]byte("snf state descriptor"))
}

// snfReservedRecordV2 is an ACTOR_RESERVED foundation at ordinal 0:
// INITIALIZING(g), the bound domain and authority and owned control
// ACTOR_RESERVED at epoch 5 with the owner generation in the payload.
func snfReservedRecordV2() []byte {
	mapping := make([]byte, 4096)
	asnTestPutV1(mapping, snSlotGenerationV2, snfGenerationV2)
	asnTestPutV1(mapping, snLifecycleV2, snfGenerationV2<<16|1)
	asnTestPutV1(mapping, snDomainV2, snfDomainV2)
	asnTestPutV1(mapping, snAuthorityV2, snfAuthorityV2)
	asnTestPutV1(mapping, snControlV2, 5<<8|snOwnedActorReservedV2)
	asnTestPutV1(mapping, snPayloadV2, snfGenerationV2)
	return mapping
}

func snfEnvV2Bytes() []byte {
	runtimeDigest, stateDigest := snfDigestsV2()
	env := make([]byte, 4096)
	copy(env[ActorStateNativeEnvRuntimeDigestV2:], runtimeDigest[:])
	copy(env[ActorStateNativeEnvStateDigestV2:], stateDigest[:])
	asnTestPutV1(env, ActorStateNativeEnvStateBytesV2, snfStateBytesV2)
	asnTestPutV1(env, ActorStateNativeEnvAlignmentV2, 8)
	asnTestPutV1(env, ActorStateNativeEnvDropCountV2, 2)
	asnTestPutV1(env, ActorStateNativeEnvDropFieldsV2, snfEnvV2+0x800)
	for index, offset := range []uint64{0, 8} {
		asnTestPutV1(env, 0x800+16*index, offset)
		asnTestPutV1(env, 0x800+16*index+8, 8)
	}
	return env
}

// snfHandleV2 writes the handle PUBLISH returns for the fixture allocation.
func snfHandleV2(raw []byte, at int) {
	runtimeDigest, _ := snfDigestsV2()
	asnTestPutV1(raw, at+ActorStateNativeHandleOrdinalV2, 0)
	asnTestPutV1(raw, at+ActorStateNativeHandleGenerationV2, snfGenerationV2)
	asnTestPutV1(raw, at+ActorStateNativeHandleRootV2, snfRootV2)
	asnTestPutV1(raw, at+ActorStateNativeHandleTokenV2, snfTokenV2)
	asnTestPutV1(raw, at+ActorStateNativeHandleBytesV2, snfStateBytesV2)
	copy(raw[at+ActorStateNativeHandleDigestV2:], runtimeDigest[:])
	asnTestPutV1(raw, at+ActorStateNativeHandleMoveCountV2, 1)
}

// snfLogStubV2 appends {index, RDI, RSI, RDX, RCX, R8, R9} to the log. ALLOC
// writes {root, token, RDI, RDX, RCX} to [R8]. The injected stub returns the
// control status; every other call returns 0.
func snfLogStubV2(e *kernelTurnEmitterV2, index int) {
	e.align16()
	e.label(fmt.Sprintf("snf.stub%d", index))
	e.imm64(tR11, snfLogV2)
	e.load(tR10, tR11, 0)
	e.movRR(tRAX, tR10)
	e.shift(4, tRAX, 6)
	e.regOp(0x01, true, tRAX, tR11)
	e.storeImm(true, tRAX, 8, int32(index))
	for slot, reg := range []int{tRDI, tRSI, tRDX, tRCX, tR8, tR9} {
		e.store(tRAX, 16+8*slot, reg)
	}
	e.arith(0, true, tR10, 1)
	e.store(tR11, 0, tR10)
	if index == ActorStateNativeStubAllocV2 {
		e.imm64(tR11, asnTestControlV1)
		e.cmpMemZero(tR11, snfZeroAllocV2)
		e.jcc(ccNE, "snf.alloc_done")
		e.imm64(tRAX, snfRootV2)
		e.store(tR8, 0, tRAX)
		e.storeImm(true, tR8, 8, int32(snfTokenV2))
		e.store(tR8, 16, tRDI)
		e.store(tR8, 24, tRDX)
		e.store(tR8, 32, tRCX)
		e.label("snf.alloc_done")
	}
	e.imm64(tR11, asnTestControlV1)
	e.cmpMemImm(tR11, snfInjectV2, int32(index+1))
	e.jcc(ccNE, fmt.Sprintf("snf.ok%d", index))
	e.load(tRAX, tR11, snfStatusV2)
	asnRet(e)
	e.label(fmt.Sprintf("snf.ok%d", index))
	asnXor32(e, tRAX)
	asnRet(e)
}

func snfLinkV2(t *testing.T, e *kernelTurnEmitterV2, env []byte) []byte {
	t.Helper()
	code, err := BuildActorStateNativeCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorStateNativeCodeV2(code); err != nil {
		t.Fatal(err)
	}
	e.align16()
	start := len(e.code)
	e.labels["st.publish"] = start + int(code.PublishOffset)
	e.labels["st.borrow"] = start + int(code.BorrowOffset)
	e.labels["st.inout"] = start + int(code.InoutOffset)
	e.labels["st.drop"] = start + int(code.DropOffset)
	e.code = append(e.code, code.Code...)
	raw, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < ActorStateNativeStubCountV2; index++ {
		label, ok := e.labels[fmt.Sprintf("snf.stub%d", index)]
		if !ok {
			t.Fatalf("stub %d is not linked", index)
		}
		asnTestPutV1(env, ActorStateNativeEnvStubsV2+8*index, asnTestCodeV1+uint64(label))
	}
	return raw
}

// snfRunV2 calls each step from one thread on the reserved foundation (or
// on start when it is set) and returns the record, the operation blocks, the
// stub log and each step's RAX and RDX. "life7" stores CLEANUP_RUNNING.
func snfRunV2(t *testing.T, config snfConfigV2, start []byte) snfOutcomeV2 {
	t.Helper()
	mapping := snfReservedRecordV2()
	if start != nil {
		copy(mapping, start)
	}
	ops := make([]byte, 4096)
	asnTestPutV1(ops, ActorStateNativePublishGenerationV2, snfGenerationV2)
	asnTestPutV1(ops, ActorStateNativePublishDomainV2, snfDomainV2)
	asnTestPutV1(ops, ActorStateNativePublishAuthorityV2, snfAuthorityV2)
	asnTestPutV1(ops, ActorStateNativePublishFaultV2, config.fault)
	asnTestPutV1(ops, ActorStateNativePublishInitialV2, snfOpsV2+snfSourceV2)
	for _, block := range []int{snfBorrowV2, snfInoutV2, snfDropV2} {
		snfHandleV2(ops, block)
	}
	asnTestPutV1(ops, snfBorrowV2+ActorStateNativeBorrowDestinationV2, snfOpsV2+snfDestV2)
	asnTestPutV1(ops, snfInoutV2+ActorStateNativeInoutOffsetV2, 8)
	asnTestPutV1(ops, snfInoutV2+ActorStateNativeInoutSourceV2, snfOpsV2+snfSourceV2)
	asnTestPutV1(ops, snfInoutV2+ActorStateNativeInoutLengthV2, 1)
	asnTestPutV1(ops, snfDropV2+ActorStateNativeDropReasonV2, config.reason)
	asnTestPutV1(ops, snfDropV2+ActorStateNativeDropFaultV2, config.dropFault)
	control := make([]byte, 4096)
	asnTestPutV1(control, snfInjectV2, uint64(config.inject))
	asnTestPutV1(control, snfStatusV2, config.status)
	if config.zeroAlloc {
		asnTestPutV1(control, snfZeroAllocV2, 1)
	}
	env := snfEnvV2Bytes()
	log := make([]byte, 8192)
	results := make([]byte, 4096)
	e := &kernelTurnEmitterV2{labels: map[string]int{}}
	e.imm64(tR11, asnTestControlV1)
	e.store(tR11, 0, tRSP)
	for _, reg := range asnTestCalleeV1 {
		e.imm64(reg, asnTestMagicV1(reg))
	}
	for index, step := range config.steps {
		e.imm64(tR11, snfResultsV2+uint64(index)*16)
		if step == "life7" {
			e.imm64(tR10, snfMappingV2)
			e.storeImm(true, tR10, snLifecycleV2, int32(snfGenerationV2<<16|0x200|0x1c0|7))
			e.storeImm(true, tR11, 0, 0)
			e.storeImm(true, tR11, 8, 0)
			continue
		}
		block := map[string]uint64{
			"publish": 0, "borrow": snfBorrowV2, "inout": snfInoutV2, "drop": snfDropV2,
		}[step]
		e.imm64(tRDI, snfMappingV2)
		e.imm32(tRSI, 0)
		e.imm64(tRDX, snfOpsV2+block)
		e.imm64(tRCX, snfEnvV2)
		e.call("st." + step)
		e.imm64(tR11, snfResultsV2+uint64(index)*16)
		e.store(tR11, 0, tRAX)
		e.store(tR11, 8, tRDX)
	}
	dumps := []asnTestRegionV1{
		{snfMappingV2, mapping}, {snfOpsV2, ops}, {snfLogV2, log}, {snfResultsV2, results},
	}
	asnTestEpilogueV1(e, dumps)
	for index := 0; index < ActorStateNativeStubCountV2; index++ {
		snfLogStubV2(e, index)
	}
	raw := snfLinkV2(t, e, env)
	data := []asnTestRegionV1{
		{asnTestControlV1, control}, {snfMappingV2, mapping}, {snfOpsV2, ops},
		{snfEnvV2, env}, {snfLogV2, log}, {snfResultsV2, results},
	}
	out := asnTestExecV1(t, raw, data, dumps, 20*time.Second)
	outcome := snfOutcomeV2{record: out[0][:compositeRecordBytesV1], ops: out[1]}
	count := int(asnTestGetV1(out[2], 0))
	if count > snfLogMaxV2 {
		t.Fatalf("stub log overflow: %d calls", count)
	}
	for index := 0; index < count; index++ {
		entry := 8 + 64*index
		call := snfCallV2{stub: int(asnTestGetV1(out[2], entry))}
		for arg := range call.args {
			call.args[arg] = asnTestGetV1(out[2], entry+8+8*arg)
		}
		outcome.calls = append(outcome.calls, call)
	}
	for index := range config.steps {
		outcome.results = append(outcome.results,
			[2]uint64{asnTestGetV1(out[3], index*16), asnTestGetV1(out[3], index*16+8)})
	}
	return outcome
}

func snfStubsV2(calls []snfCallV2) []int {
	stubs := make([]int, 0, len(calls))
	for _, call := range calls {
		stubs = append(stubs, call.stub)
	}
	return stubs
}

func snfCountV2(calls []snfCallV2, stub int) int {
	count := 0
	for _, call := range calls {
		if call.stub == stub {
			count++
		}
	}
	return count
}

func snfEqualStubsV2(got []snfCallV2, want ...int) bool {
	stubs := snfStubsV2(got)
	if len(stubs) != len(want) {
		return false
	}
	for index := range want {
		if stubs[index] != want[index] {
			return false
		}
	}
	return true
}

func snfControlV2(record []byte) uint64 { return asnTestGetV1(record, snControlV2) }

const (
	snfDCV2  = ActorStateNativeStubDomainCheckV2
	snfChV2  = ActorStateNativeStubChargeV2
	snfAlV2  = ActorStateNativeStubAllocV2
	snfWrV2  = ActorStateNativeStubWriteV2
	snfDBV2  = ActorStateNativeStubDropBeginV2
	snfZRV2  = ActorStateNativeStubZeroRangeV2
	snfZAV2  = ActorStateNativeStubZeroAllV2
	snfDFV2  = ActorStateNativeStubDropFinishV2
	snfReV2  = ActorStateNativeStubReleaseV2
	snfClV2  = ActorStateNativeStubCloseV2
	snfTkV2  = ActorStateNativeStubTicketV2
	snfSRV2  = ActorStateNativeStubSlotReleaseV2
	snfRdV2  = ActorStateNativeStubReadV2
	snfEpoch = uint64(5) << 8
)

// TestActorStateNativeV2LifecycleBalancesBirthsAndReleases runs one full
// PUBLISH, BORROW, INOUT, CLEANUP_RUNNING, DROP, DROP, BORROW chain and
// checks one charge, one allocation, one drop and one release.
func TestActorStateNativeV2LifecycleBalancesBirthsAndReleases(t *testing.T) {
	for reason := uint64(1); reason <= 4; reason++ {
		for dropFault := uint64(0); dropFault <= 1; dropFault++ {
			out := snfRunV2(t, snfConfigV2{
				reason: reason, dropFault: dropFault,
				steps: []string{"publish", "borrow", "inout", "life7", "drop", "drop", "borrow"},
			}, nil)
			want := [][2]uint64{
				{ActorStateNativeDoneV2, snfRootV2}, {ActorStateNativeDoneV2, snfRootV2},
				{ActorStateNativeDoneV2, snfRootV2}, {0, 0},
				{ActorStateNativeDoneV2, dropFault}, {ActorStateNativeRefusedV2, 0},
				{ActorStateNativeRefusedV2, 0},
			}
			if fmt.Sprint(out.results) != fmt.Sprint(want) {
				t.Fatalf("reason %d fault %d: routes %x, want %x",
					reason, dropFault, out.results, want)
			}
			if !snfEqualStubsV2(out.calls, snfDCV2, snfChV2, snfAlV2, snfWrV2, snfRdV2,
				snfWrV2, snfDBV2, snfZRV2, snfZRV2, snfZAV2, snfDFV2, snfReV2) {
				t.Fatalf("reason %d fault %d: stub log %v", reason, dropFault, out.calls)
			}
			// Reverse field order: offset 8 first, then offset 0.
			if out.calls[7].args[4] != 8 || out.calls[8].args[4] != 0 ||
				out.calls[9].args[4] != snfStateBytesV2 {
				t.Fatalf("drop field order %v", out.calls[7:10])
			}
			births := snfCountV2(out.calls, snfAlV2)
			if births != 1 || snfCountV2(out.calls, snfDFV2) != births ||
				snfCountV2(out.calls, snfChV2) != snfCountV2(out.calls, snfReV2) {
				t.Fatalf("births and releases do not balance: %v", out.calls)
			}
			if snfControlV2(out.record) != snfEpoch|snOwnedCloseReqV2 ||
				asnTestGetV1(out.record, snTypedRootV2) != 0 ||
				asnTestGetV1(out.record, snMetaPayloadPtrV2) != 0 {
				t.Fatalf("terminal record control %#x", snfControlV2(out.record))
			}
			got := out.ops[ActorStateNativePublishHandleV2:ActorStateNativePublishBytesV2]
			wantHandle := make([]byte, ActorStateNativePublishBytesV2)
			snfHandleV2(wantHandle, ActorStateNativePublishHandleV2)
			if !bytes.Equal(got, wantHandle[ActorStateNativePublishHandleV2:]) {
				t.Fatalf("published handle %x", got)
			}
		}
	}
}

// TestActorStateNativeV2ProviderFailureRoutes covers the stub failures the
// Go model cannot inject: a provider failure where the model returns without
// rollback is FAILED(stub); one inside rollback is CORRUPT.
func TestActorStateNativeV2ProviderFailureRoutes(t *testing.T) {
	reserved := snfReservedRecordV2()[:compositeRecordBytesV1]
	tests := []struct {
		name      string
		config    snfConfigV2
		route     [2]uint64
		stubs     []int
		control   uint64
		unchanged bool
	}{
		{"domain check refuses", snfConfigV2{inject: snfDCV2 + 1, status: 1},
			[2]uint64{ActorStateNativeRefusedV2, 0}, []int{snfDCV2},
			snfEpoch | snOwnedActorReservedV2, true},
		{"charge rolls back", snfConfigV2{inject: snfChV2 + 1, status: 1},
			[2]uint64{ActorStateNativeRolledBackV2, 0x11},
			[]int{snfDCV2, snfChV2, snfClV2, snfTkV2, snfSRV2}, snfEpoch, false},
		{"alloc capacity rolls back", snfConfigV2{inject: snfAlV2 + 1, status: 1},
			[2]uint64{ActorStateNativeRolledBackV2, 0x12},
			[]int{snfDCV2, snfChV2, snfAlV2, snfReV2, snfClV2, snfTkV2, snfSRV2}, snfEpoch, false},
		{"alloc other status fails", snfConfigV2{inject: snfAlV2 + 1, status: 2},
			[2]uint64{ActorStateNativeFailedV2, snfAlV2},
			[]int{snfDCV2, snfChV2, snfAlV2}, snfEpoch | snOwnedActorReservedV2, false},
		{"zero allocation fails", snfConfigV2{zeroAlloc: true},
			[2]uint64{ActorStateNativeFailedV2, snfAlV2},
			[]int{snfDCV2, snfChV2, snfAlV2}, snfEpoch | snOwnedActorReservedV2, false},
		{"write fails", snfConfigV2{inject: snfWrV2 + 1, status: 1},
			[2]uint64{ActorStateNativeFailedV2, snfWrV2},
			[]int{snfDCV2, snfChV2, snfAlV2, snfWrV2}, snfEpoch | snOwnedInitializingV2, false},
		{"rollback drop_begin is corrupt", snfConfigV2{fault: 2, inject: snfDBV2 + 1, status: 1},
			[2]uint64{ActorStateNativeCorruptV2, 0},
			[]int{snfDCV2, snfChV2, snfAlV2, snfDBV2}, snfEpoch | snOwnedRollingBackV2, false},
		{"rollback release is corrupt", snfConfigV2{fault: 4, inject: snfReV2 + 1, status: 1},
			[2]uint64{ActorStateNativeCorruptV2, 0},
			[]int{snfDCV2, snfChV2, snfReV2}, snfEpoch | snOwnedActorReservedV2, false},
		{"rollback close is corrupt", snfConfigV2{fault: 1, inject: snfClV2 + 1, status: 1},
			[2]uint64{ActorStateNativeCorruptV2, 0},
			[]int{snfDCV2, snfClV2}, snfEpoch | snOwnedActorReservedV2, false},
		{"rollback ticket is corrupt", snfConfigV2{fault: 3, inject: snfTkV2 + 1, status: 1},
			[2]uint64{ActorStateNativeCorruptV2, 0},
			[]int{snfDCV2, snfChV2, snfAlV2, snfWrV2, snfDBV2, snfZAV2, snfDFV2, snfReV2,
				snfClV2, snfTkV2}, snfEpoch | snOwnedRollingBackV2, false},
		{"rollback slot release is corrupt", snfConfigV2{fault: 1, inject: snfSRV2 + 1, status: 1},
			[2]uint64{ActorStateNativeCorruptV2, 0},
			[]int{snfDCV2, snfClV2, snfTkV2, snfSRV2}, snfEpoch, false},
	}
	for _, test := range tests {
		test.config.steps = []string{"publish"}
		out := snfRunV2(t, test.config, nil)
		if out.results[0] != test.route {
			t.Fatalf("%s: route %x, want %x", test.name, out.results[0], test.route)
		}
		if !snfEqualStubsV2(out.calls, test.stubs...) {
			t.Fatalf("%s: stub log %v, want %v", test.name, out.calls, test.stubs)
		}
		if snfControlV2(out.record) != test.control {
			t.Fatalf("%s: control %#x, want %#x", test.name, snfControlV2(out.record),
				test.control)
		}
		if test.unchanged && !bytes.Equal(out.record, reserved) {
			t.Fatalf("%s: refused PUBLISH changed the record", test.name)
		}
	}
	published := snfRunV2(t, snfConfigV2{steps: []string{"publish", "life7"}}, nil).record
	for _, test := range []struct {
		name  string
		stub  int
		steps []string
		ctl   uint64
	}{
		{"borrow read", snfRdV2, []string{"borrow"}, snOwnedActorOwnedV2},
		{"inout write", snfWrV2, []string{"inout"}, snOwnedActorOwnedV2},
		{"drop_begin", snfDBV2, []string{"drop"}, snOwnedDroppingV2},
		{"zero_range", snfZRV2, []string{"drop"}, snOwnedDroppingV2},
		{"zero_all", snfZAV2, []string{"drop"}, snOwnedDroppingV2},
		{"drop_finish", snfDFV2, []string{"drop"}, snOwnedDroppingV2},
		{"release", snfReV2, []string{"drop"}, snOwnedDroppingV2},
	} {
		out := snfRunV2(t, snfConfigV2{
			inject: test.stub + 1, status: 1, reason: 1,
			steps: append(test.steps, test.steps[0]),
		}, published)
		if out.results[0] != [2]uint64{ActorStateNativeFailedV2, uint64(test.stub)} {
			t.Fatalf("%s: route %x", test.name, out.results[0])
		}
		if snfControlV2(out.record) != snfEpoch|test.ctl {
			t.Fatalf("%s: control %#x", test.name, snfControlV2(out.record))
		}
		// A drop that failed mid-protocol is never retried by a second dropper.
		if test.steps[0] == "drop" && out.results[1][0] != ActorStateNativeRefusedV2 {
			t.Fatalf("%s: second drop route %x", test.name, out.results[1])
		}
	}
}

// A zero wake count waits only while the word still equals the value in RDX.
func snfRaceFutexV2(e *kernelTurnEmitterV2, offset int, wakeCount uint32) {
	const waitPrivate, wakePrivate = 128, 129
	e.imm64(tRDI, asnTestControlV1+uint64(offset))
	if wakeCount == 0 {
		e.imm32(tRSI, waitPrivate)
		e.imm32(tR10, 0)
	} else {
		e.imm32(tRSI, wakePrivate)
		e.imm32(tRDX, wakeCount)
	}
	e.imm32(tRAX, syscall.SYS_FUTEX)
	e.emit(0x0f, 0x05)
}

func snfRaceWaitForCountV2(e *kernelTurnEmitterV2, label string, offset, threads int) {
	e.label(label)
	e.imm64(tR11, asnTestControlV1)
	e.load(tRDX, tR11, offset)
	e.imul(tRCX, tR14, int32(threads))
	asnCmp(e, tRDX, tRCX)
	e.jcc(ccE, label+".done")
	snfRaceFutexV2(e, offset, 0)
	e.jmp(label)
	e.label(label + ".done")
}

// Publish each new round only after every worker is ready to race. Park the
// coordinator and workers between rounds so they do not starve one another.
func runActorStateNativeRaceV2(
	t *testing.T, threads int, rounds uint64, template []byte,
) (control, record, results []byte) {
	t.Helper()
	mapping := make([]byte, 4096)
	ops := make([]byte, 4096)
	snfHandleV2(ops, snfDropV2)
	asnTestPutV1(ops, snfDropV2+ActorStateNativeDropReasonV2, 1)
	env := snfEnvV2Bytes()
	results = make([]byte, int(rounds)*snfRaceRowV2)
	e := &kernelTurnEmitterV2{labels: map[string]int{}}
	e.imm64(tR11, asnTestControlV1)
	e.store(tR11, 0, tRSP)
	for index := 0; index < threads; index++ {
		e.imm32(tR12, uint32(index))
		e.imm32(tRAX, 56)
		e.imm32(tRDI, 0x50f00) // VM|FS|FILES|SIGHAND|THREAD|SYSVSEM
		e.imm64(tRSI, snfStackV2+uint64(index+1)*snfRaceStackV2-64)
		e.imm32(tRDX, 0)
		e.imm32(tR10, 0)
		e.imm32(tR8, 0)
		e.emit(0x0f, 0x05)
		asnTest(e, tRAX)
		e.jcc(ccE, "thread")
		e.jcc(0x8c, "failure") // jl: clone failed
	}
	e.imm32(tR14, 0)
	e.label("main.round")
	e.arith(0, true, tR14, 1)
	snfRaceWaitForCountV2(e, "main.ready", snfRaceReadyV2, threads)
	e.imm64(tRSI, snfTemplateV2)
	e.imm64(tRDI, snfMappingV2)
	for word := 0; word < compositeRecordBytesV1; word += 8 {
		e.load(tRAX, tRSI, word)
		e.store(tRDI, word, tRAX)
	}
	e.imm64(tR11, asnTestControlV1)
	e.store(tR11, snfRaceRoundV2, tR14)
	snfRaceFutexV2(e, snfRaceRoundV2, uint32(threads))
	snfRaceWaitForCountV2(e, "main.wait", snfRaceDoneV2, threads)
	e.arith(7, true, tR14, int32(rounds))
	e.jcc(ccB, "main.round")
	for _, reg := range asnTestCalleeV1 {
		e.imm64(reg, asnTestMagicV1(reg))
	}
	controlRegion := make([]byte, 4096)
	dumps := []asnTestRegionV1{
		{asnTestControlV1, controlRegion}, {snfMappingV2, mapping}, {snfResultsV2, results},
	}
	asnTestEpilogueV1(e, dumps)

	// Thread: R12 index, R14 last round; RBX, RBP and R15 hold magic.
	e.label("thread")
	for _, reg := range []int{tRBX, tRBP, tR15} {
		e.imm64(reg, asnTestMagicV1(reg))
	}
	e.imm32(tR14, 0)
	e.label("t.ready")
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, snfRaceReadyV2)
	snfRaceFutexV2(e, snfRaceReadyV2, 1)
	e.label("t.wait")
	e.imm64(tR11, asnTestControlV1)
	e.load(tRAX, tR11, snfRaceRoundV2)
	asnCmp(e, tRAX, tR14)
	e.jcc(ccNE, "t.go")
	e.movRR(tRDX, tR14)
	snfRaceFutexV2(e, snfRaceRoundV2, 0)
	e.jmp("t.wait")
	e.label("t.go")
	e.movRR(tR14, tRAX)
	e.imm64(tRDI, snfMappingV2)
	e.imm32(tRSI, 0)
	e.imm64(tRDX, snfOpsV2+snfDropV2)
	e.imm64(tRCX, snfEnvV2)
	e.call("st.drop")
	e.imm64(tR10, asnTestControlV1)
	for index, reg := range []int{tRBX, tRBP, tR15} {
		e.imm64(tR11, asnTestMagicV1(reg))
		e.regOp(0x39, true, reg, tR11)
		e.jcc(ccE, fmt.Sprintf("t.kept%d", index))
		e.lockInc(tR10, snfRaceBadV2)
		e.label(fmt.Sprintf("t.kept%d", index))
	}
	e.movRR(tRCX, tR14)
	e.arith(5, true, tRCX, 1)
	e.shift(4, tRCX, 8)
	e.imm64(tR11, snfResultsV2)
	e.regOp(0x01, true, tRCX, tR11)
	e.movRR(tR11, tR12)
	e.shift(4, tR11, 3)
	e.regOp(0x01, true, tRCX, tR11)
	e.store(tRCX, snfRaceRouteV2, tRAX)
	e.lockInc(tR10, snfRaceDoneV2)
	snfRaceFutexV2(e, snfRaceDoneV2, 1)
	e.arith(7, true, tR14, int32(rounds))
	e.jcc(ccB, "t.ready")
	e.imm32(tRAX, 60) // exit this thread only
	e.imm32(tRDI, 0)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	// Counting stubs: results[(round-1)*256 + 8*index] += 1.
	for index := 0; index < ActorStateNativeStubCountV2; index++ {
		e.align16()
		e.label(fmt.Sprintf("snf.stub%d", index))
		e.imm64(tR11, asnTestControlV1)
		e.load(tR10, tR11, snfRaceRoundV2)
		e.arith(5, true, tR10, 1)
		e.shift(4, tR10, 8)
		e.imm64(tR11, snfResultsV2)
		e.regOp(0x01, true, tR10, tR11)
		e.lockInc(tR10, 8*index)
		asnXor32(e, tRAX)
		asnRet(e)
	}
	raw := snfLinkV2(t, e, env)
	data := []asnTestRegionV1{
		{asnTestControlV1, controlRegion}, {snfMappingV2, mapping}, {snfOpsV2, ops},
		{snfEnvV2, env}, {snfTemplateV2, template}, {snfResultsV2, results},
		{snfStackV2, make([]byte, threads*snfRaceStackV2)},
	}
	out := asnTestExecV1(t, raw, data, dumps, 120*time.Second)
	return out[0], out[1][:compositeRecordBytesV1], out[2]
}

func TestActorStateNativeV2RaceSingleDropper(t *testing.T) {
	cleanup := snfRunV2(t, snfConfigV2{steps: []string{"publish", "life7"}}, nil).record
	expected := snfRunV2(t, snfConfigV2{reason: 1, steps: []string{"drop"}}, cleanup)
	if expected.results[0] != [2]uint64{ActorStateNativeDoneV2, 0} {
		t.Fatalf("single-thread drop route %x", expected.results[0])
	}
	template := make([]byte, 4096)
	copy(template, cleanup)
	for _, threads := range []int{4, 8} {
		const rounds = 10_000
		control, record, results := runActorStateNativeRaceV2(t, threads, rounds, template)
		if bad := asnTestGetV1(control, snfRaceBadV2); bad != 0 {
			t.Fatalf("%d threads: %d calls clobbered a callee-saved register", threads, bad)
		}
		if done := asnTestGetV1(control, snfRaceDoneV2); done != uint64(threads)*rounds {
			t.Fatalf("%d threads: %d calls finished", threads, done)
		}
		if ready := asnTestGetV1(control, snfRaceReadyV2); ready != uint64(threads)*rounds {
			t.Fatalf("%d threads: %d worker arrivals recorded", threads, ready)
		}
		wantCounts := map[int]uint64{
			snfDBV2: 1, snfZRV2: 2, snfZAV2: 1, snfDFV2: 1, snfReV2: 1,
		}
		winners := make([]int, threads)
		for round := 0; round < rounds; round++ {
			row := results[round*snfRaceRowV2:]
			for stub := 0; stub < ActorStateNativeStubCountV2; stub++ {
				if got := asnTestGetV1(row, 8*stub); got != wantCounts[stub] {
					t.Fatalf("%d threads: round %d calls %s %d times, want %d",
						threads, round, snfStubNamesV2[stub], got, wantCounts[stub])
				}
			}
			done := 0
			for thread := 0; thread < threads; thread++ {
				switch route := asnTestGetV1(row, snfRaceRouteV2+8*thread); route {
				case ActorStateNativeDoneV2:
					done++
					winners[thread]++
				case ActorStateNativeRefusedV2:
				default:
					t.Fatalf("%d threads: round %d thread %d route %d",
						threads, round, thread, route)
				}
			}
			if done != 1 {
				t.Fatalf("%d threads: round %d has %d droppers", threads, round, done)
			}
		}
		if !bytes.Equal(record, expected.record) {
			t.Fatalf("%d threads: final record differs from the single-thread drop", threads)
		}
		t.Logf("Actor state drop race: threads=%d rounds=%d drops=%d refusals=%d winners=%v",
			threads, rounds, rounds, uint64(threads-1)*rounds, winners)
	}
}

func TestActorStateNativeV2LogArgumentsFollowTheModelABI(t *testing.T) {
	out := snfRunV2(t, snfConfigV2{reason: 2,
		steps: []string{"publish", "borrow", "inout", "life7", "drop"}}, nil)
	block := snfOpsV2
	want := []snfCallV2{
		{snfDCV2, [6]uint64{0, snfGenerationV2, snfDomainV2, snfAuthorityV2}},
		{snfChV2, [6]uint64{snfStateBytesV2}},
		{snfAlV2, [6]uint64{snfStateBytesV2, 8, snfDomainV2, snfAuthorityV2,
			block + ActorStateNativePublishAllocationV2}},
		{snfWrV2, [6]uint64{snfRootV2, snfTokenV2, 0, block + snfSourceV2, snfStateBytesV2}},
		{snfRdV2, [6]uint64{snfRootV2, snfTokenV2, 0, block + snfDestV2, snfStateBytesV2}},
		{snfWrV2, [6]uint64{snfRootV2, snfTokenV2, 8, block + snfSourceV2, 1}},
		{snfDBV2, [6]uint64{snfRootV2, snfTokenV2, snfDomainV2, snfAuthorityV2}},
		{snfZRV2, [6]uint64{snfRootV2, snfTokenV2, snfDomainV2, snfAuthorityV2, 8, 8}},
		{snfZRV2, [6]uint64{snfRootV2, snfTokenV2, snfDomainV2, snfAuthorityV2, 0, 8}},
		{snfZAV2, [6]uint64{snfRootV2, snfTokenV2, snfDomainV2, snfAuthorityV2,
			snfStateBytesV2}},
		{snfDFV2, [6]uint64{snfRootV2, snfTokenV2, snfDomainV2, snfAuthorityV2}},
		{snfReV2, [6]uint64{snfStateBytesV2}},
	}
	argc := []int{4, 1, 5, 5, 4, 6, 5, 4, 1, 4, 2, 2, 5}
	if len(out.calls) != len(want) {
		t.Fatalf("stub log %v", out.calls)
	}
	for index, call := range want {
		got := out.calls[index]
		if got.stub != call.stub {
			t.Fatalf("call %d = %v, want %v", index, got, call)
		}
		for arg := 0; arg < argc[call.stub]; arg++ {
			if got.args[arg] != call.args[arg] {
				t.Fatalf("call %d = %v, want %v", index, got, call)
			}
		}
	}
}

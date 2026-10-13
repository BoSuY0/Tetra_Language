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
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	turnCompositionMappingV2 = uint64(0x18000000)
	turnCompositionArenaV2   = uint64(0x20000000)
	turnCompositionRunV2     = uint64(0x5151)
	turnCompositionReadyV2   = uint64(0x6161)
	turnCompositionFatalV2   = 71
)

// turnCompositionFixtureV2 is the validator fixture rewound to the state the
// native producer leaves before the claim: ticket PUBLISHED, lifecycle
// SCHEDULED|QUEUED at the preclaim generation, GLOBAL queue kind and no
// current Actor. The validator fixture itself is the exact post-claim state.
func turnCompositionFixtureV2(
	t *testing.T, kind actorprogram.EntryKindV1, ordinal, physical uint64,
) (validatorFixtureV2, validatorFixtureV2) {
	t.Helper()
	post := newValidatorFixtureV2(t, kind, ordinal, physical)
	activationPutV2(post.slot, 32, 65536)
	activationPutV2(post.slot, 272, turnCompositionRunV2)
	activationPutV2(post.slot, 432, 0x99)
	pre := post
	pre.slot = append([]byte(nil), post.slot...)
	pre.ticket = append([]byte(nil), post.ticket...)
	pre.extraPayloads = append([]nativePayloadForTestV2(nil), post.extraPayloads...)
	rows := append([]byte(nil), post.extraPayloads[2].data...)
	pre.extraPayloads[2].data = rows
	preclaim := binary.LittleEndian.Uint64(post.ticket[88:96])
	activationPutV2(pre.slot, 8, preclaim<<16|0x13)
	activationPutV2(pre.slot, 272, 3)
	binary.LittleEndian.PutUint32(pre.slot[444:], execkernel.KernelActorQueueGlobalV2)
	control, ok := runtimeabi.PackKernelTicketControlV1(runtimeabi.TicketKindActivationV1,
		runtimeabi.ActivationTicketPublishedV1, 77)
	if !ok {
		t.Fatal("invalid fixture ticket")
	}
	activationPutV2(pre.ticket, 0, control)
	local := post.workerAddress - pre.extraPayloads[2].base
	if binary.LittleEndian.Uint64(rows[local+40:]) != post.slotAddress {
		t.Fatal("fixture WorkerLocal is not the post-claim row")
	}
	activationPutV2(rows, int(local)+40, 0)
	return pre, post
}

// runTurnValidatorNativeV2 claims the pre-claim fixture with the native turn
// Code, then enters the real validator once or twice. The turn FATAL role is
// a distinct exit, so a 70 can only come from the validator FATAL path.
func runTurnValidatorNativeV2(t *testing.T, pre, post validatorFixtureV2) {
	t.Helper()
	turn, err := execkernel.BuildKernelActorTurnCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	body, err := BuildValidatorV2(pre.kind)
	if err != nil {
		t.Fatal(err)
	}
	e := &nativeEmitterV2{}
	e.imm64(regSI, pre.fsBase)
	e.imm32(regDI, 0x1002)
	e.imm32(regAX, 158)
	e.emit(0x0f, 0x05)
	e.register(0x85, true, regAX, regAX)
	e.branch("failure", 0x0f, 0x85)
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(reg, 0x1928374655aa0000+uint64(reg))
	}
	e.imm64(15, pre.workerAddress)
	e.arithmetic(5, regSP, 8)
	e.imm64(regAX, turnCompositionReadyV2)
	e.emit(0x50)
	handle := binary.LittleEndian.Uint64(pre.slot[176:184])
	for _, arg := range []struct {
		reg   int
		value uint64
	}{
		{regDI, pre.workerAddress}, {regSI, handle}, {regDX, turnCompositionMappingV2},
		{regCX, turnCompositionArenaV2}, {regR8, execkernel.KernelActorQueueGlobalV2},
		{9, turnCompositionRunV2},
	} {
		e.imm64(arg.reg, arg.value)
	}
	e.branch("claim", 0xe8)
	e.arithmetic(0, regSP, 16)
	emitValidatorProbeEqualV2(e, regAX, execkernel.KernelActorTurnFreshV2)
	emitValidatorProbeEqualV2(e, regDX, 0)
	emitValidatorProbeEqualV2(e, 15, pre.workerAddress)
	e.cmp(regSP, 3)
	e.branch("failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14} {
		emitValidatorProbeEqualV2(e, reg, 0x1928374655aa0000+uint64(reg))
	}
	e.emit(0x9c, 0x58)
	e.arithmetic(4, regAX, 1<<10)
	e.branch("failure", 0x0f, 0x85)
	e.branch("validator", 0xe8)
	if pre.secondCall {
		e.branch("validator", 0xe8)
	}
	if !pre.valid {
		e.branch("failure", 0xe9)
	}
	for _, field := range []struct {
		reg   int
		value uint64
	}{{regAX, uint64(pre.program)}, {10, pre.slotAddress}, {11, 0x30000000 + 128},
		{15, pre.workerAddress}} {
		emitValidatorProbeEqualV2(e, field.reg, field.value)
	}
	e.cmp(regSP, 3)
	e.branch("failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14} {
		emitValidatorProbeEqualV2(e, reg, 0x1928374655aa0000+uint64(reg))
	}
	e.emit(0x9c, 0x58)
	e.arithmetic(4, regAX, 1<<10)
	e.branch("failure", 0x0f, 0x85)
	// The claim produced exactly the validator's input state. The validator
	// then changed only dispatch_count 0->1, and the ticket stays CLAIMED.
	for offset := 0; offset < len(post.slot); offset += 8 {
		want := binary.LittleEndian.Uint64(post.slot[offset : offset+8])
		if offset == 264 {
			want = 1
		}
		e.load(regAX, 10, offset)
		emitValidatorProbeEqualV2(e, regAX, want)
	}
	e.imm64(11, post.ticketAddress)
	for offset := 0; offset < len(post.ticket); offset += 8 {
		e.load(regAX, 11, offset)
		emitValidatorProbeEqualV2(e, regAX, binary.LittleEndian.Uint64(post.ticket[offset:]))
	}
	e.imm64(11, post.workerAddress)
	e.load(regAX, 11, 40)
	emitValidatorProbeEqualV2(e, regAX, post.slotAddress)
	e.imm64(regCX, validatorFixtureCounterV2)
	e.load(regAX, regCX, 0)
	emitValidatorProbeEqualV2(e, regAX, pre.wantQueries)
	e.imm32(regDI, 0)
	e.branch("exit", 0xe9)
	e.label("failure")
	e.imm32(regDI, 99)
	e.branch("exit", 0xe9)
	e.label("turn_fatal")
	e.imm32(regDI, turnCompositionFatalV2)
	e.label("exit")
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("query")
	emitValidatorFixtureQueryV2(e, pre)
	e.label("fatal_check")
	e.imm64(regCX, validatorFixtureCounterV2)
	e.load(regAX, regCX, 0)
	emitValidatorProbeEqualV2(e, regAX, pre.wantQueries)
	e.imm64(regCX, pre.slotAddress)
	e.load(regAX, regCX, 264)
	emitValidatorProbeEqualV2(e, regAX, pre.wantFatalDispatch)
	e.branch("fatal", 0xe9)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("fatal")
	fatal, err := BuildFatalV2(0x401000+uint64(len(e.code)), validatorFixtureMessageV2)
	if err != nil {
		t.Fatal(err)
	}
	e.code = append(e.code, fatal.Code...)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("validator")
	bodyStart := len(e.code)
	e.code = append(e.code, body.Code...)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	turnStart := len(e.code)
	e.labels["claim"] = turnStart + int(turn.ClaimOffset)
	e.code = append(e.code, turn.Code...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	for _, relocation := range []struct {
		at     int
		target uint64
	}{
		{bodyStart + int(body.LocatorRel32), activationFixtureLocatorV2},
		{bodyStart + int(body.QueryRel32), 0x401000 + uint64(e.labels["query"])},
		{bodyStart + int(body.FatalRel32), 0x401000 + uint64(e.labels["fatal_check"])},
		{turnStart + int(turn.FatalRel32), 0x401000 + uint64(e.labels["turn_fatal"])},
	} {
		delta := int64(relocation.target) - int64(0x401000+relocation.at+4)
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			t.Fatal("fixture rel32 exceeds range")
		}
		binary.LittleEndian.PutUint32(code[relocation.at:], uint32(int32(delta)))
	}
	payloads := []nativePayloadForTestV2{
		{activationFixtureLocatorV2, pre.page}, {pre.slotAddress, pre.slot},
		{pre.ticketAddress, pre.ticket}, {0x30000000, pre.registry},
		{validatorFixtureCounterV2, make([]byte, 8)}, {validatorFixtureMessageV2, fatal.Message},
	}
	payloads = append(payloads, pre.extraPayloads...)
	image := nativeSegmentsELFForTestV2(code, payloads)
	// The claim writes the slot, ticket and WorkerLocal. Fixture-only RW.
	writable := []uint64{pre.slotAddress, pre.ticketAddress, validatorFixtureCounterV2,
		pre.extraPayloads[2].base}
	for index, payload := range payloads {
		for _, base := range writable {
			if payload.base == base {
				binary.LittleEndian.PutUint32(image[64+(index+1)*56+4:], 6)
			}
		}
	}
	path := filepath.Join(t.TempDir(), "turn-validator")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	status := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		status = exit.ExitCode()
	}
	wantStatus, wantOutput := 70, fatal.Message
	if pre.valid {
		wantStatus, wantOutput = 0, nil
	}
	if ctx.Err() != nil || status != wantStatus || !bytes.Equal(output, wantOutput) {
		t.Fatalf("turn+validator status=%d want=%d timeout=%v output=%q", status,
			wantStatus, ctx.Err(), output)
	}
}

// The native producer leaves dispatch_count 0 on a FRESH claim. The validator
// alone publishes 0->1 after one exact query.
func TestActorTurnV2NativeFreshClaimFeedsValidatorPublication(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		for _, ordinal := range []uint64{0, 4095} {
			for _, physical := range []uint64{1, 64} {
				t.Run(fmt.Sprintf("kind%d_slot%d_worker%d", kind, ordinal, physical),
					func(t *testing.T) {
						pre, post := turnCompositionFixtureV2(t, kind, ordinal, physical)
						runTurnValidatorNativeV2(t, pre, post)
					})
			}
		}
	}
}

// A second validator entry after the native claim is a FATAL exit 70 with the
// exact 38-byte message, before any second query.
func TestActorTurnV2NativeSecondValidatorEntryIsFatal(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			pre, post := turnCompositionFixtureV2(t, kind, 4095, 64)
			pre.valid, pre.secondCall, pre.wantFatalDispatch = false, true, 1
			if len(FatalMessageV2) != 38 {
				t.Fatalf("FATAL message is %d bytes", len(FatalMessageV2))
			}
			runTurnValidatorNativeV2(t, pre, post)
		})
	}
}

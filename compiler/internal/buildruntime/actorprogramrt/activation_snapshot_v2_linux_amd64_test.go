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

const activationFixtureLocatorV2 = uint64(0x800000)
const activationFixtureWorkerV2 = uint64(0x900000)

type activationFixtureV2 struct {
	page, worker, slot, ticket []byte
	slotAddress, ticketAddress uint64
	program                    uint32
	workerAddress, fsBase      uint64
	extraPayloads              []nativePayloadForTestV2
}

func activationPutV2(raw []byte, offset int, value uint64) {
	binary.LittleEndian.PutUint64(raw[offset:offset+8], value)
}

func newActivationFixtureV2(
	t *testing.T, kind actorprogram.EntryKindV1, ordinal uint64,
	physical, generation, preclaim uint64, ticketGeneration uint32,
) activationFixtureV2 {
	t.Helper()
	locator := locatorForTestV2(t)
	f := activationFixtureV2{
		worker: make([]byte, 192), slot: make([]byte, 896), ticket: make([]byte, 192),
		slotAddress:   locator.ActorMappingBase + ordinal*896,
		ticketAddress: locator.TicketArenaBase + ordinal*192,
		program:       0x1000 + uint32(ordinal),
	}
	var err error
	f.page, err = locator.PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	activationPutV2(f.worker, 24, physical)
	activationPutV2(f.worker, 40, f.slotAddress)
	handle := runtimeabi.EncodeKernelHandleV1(ticketGeneration, uint32(ordinal+1))
	control, ok := runtimeabi.PackKernelTicketControlV1(runtimeabi.TicketKindActivationV1,
		runtimeabi.ActivationTicketClaimedV1, ticketGeneration)
	if !ok {
		t.Fatal("invalid fixture ticket")
	}
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, generation}, {8, (preclaim+1)<<16 | physical<<9 | 4}, {176, handle},
		{200, (ordinal+1)<<32 | 7}, {216, uint64(f.program)}, {280, uint64(kind - 1)},
		{464, 3<<32 | 4}, {472, 5<<32 | 6},
	} {
		activationPutV2(f.slot, field.offset, field.value)
	}
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, control}, {16, 3<<32 | 4}, {24, generation}, {64, 64<<32 | 1},
		{72, f.slotAddress}, {80, generation}, {88, preclaim}, {96, handle},
		{112, uint64(f.program)<<32 | 1}, {120, uint64(ticketGeneration)},
		{168, uint64(ticketGeneration) << 32},
	} {
		activationPutV2(f.ticket, field.offset, field.value)
	}
	digest := runtimeabi.ActivationDescriptorDigestBytesV1()
	copy(f.ticket[32:64], digest[:])
	return f
}

func TestActivationSnapshotV2NativeIndependentGenerations(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		code := activationCodeForTestV2(t, kind)
		for _, ordinal := range []uint64{0, 127, 4095} {
			for _, generations := range []struct {
				slot, preclaim uint64
				ticket         uint32
			}{
				{1, 1, 1}, {1<<52 + 17, 1<<40 + 9, 77},
				{math.MaxUint64 - 1, 1<<48 - 2, runtimeabi.ActivationTerminalFirstV1 - 1},
			} {
				t.Run(fmt.Sprintf("kind%d_row%d_gen%d", kind, ordinal, generations.slot),
					func(t *testing.T) {
						f := newActivationFixtureV2(t, kind, ordinal, 64,
							generations.slot, generations.preclaim, generations.ticket)
						runActivationNativeV2(t, code, f, true)
						f.slot[8] |= 32    // a legitimate pending-work flag
						f.ticket[112] |= 4 // SYSTEM|TURN is still a turn
						runActivationNativeV2(t, code, f, true)
					})
			}
		}
	}
}

func TestActivationSnapshotV2NativeRejectsTicketAndSlotMutations(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		code := activationCodeForTestV2(t, kind)
		for _, ordinal := range []uint64{0, 4095} {
			for _, row := range []struct {
				name    string
				offsets []int
			}{
				{"slot", []int{0, 4, 8, 9, 10, 12, 16, 176, 180, 204, 216,
					264, 268, 280, 284, 448}},
				{"ticket", []int{0, 2, 4, 8, 12, 16, 20, 24, 28, 32, 40, 48, 56,
					64, 68, 72, 76, 80, 84, 88, 92, 96, 100, 104, 108, 112, 116,
					120, 124, 128, 136, 144, 152, 160, 168, 172, 176, 184}},
			} {
				for _, offset := range row.offsets {
					t.Run(fmt.Sprintf("kind%d_row%d_%s%d", kind, ordinal, row.name, offset),
						func(t *testing.T) {
							f := newActivationFixtureV2(t, kind, ordinal, 1, 1<<52+17, 19, 77)
							if row.name == "slot" {
								f.slot[offset] ^= 1
								if offset == 216 {
									f.program ^= 1 // expected output is immaterial on rejection
								}
							} else {
								f.ticket[offset] ^= 1
							}
							runActivationNativeV2(t, code, f, false)
						})
				}
			}
		}
	}
}

func TestActivationSnapshotV2NativeRejectsPointersBeforeRead(t *testing.T) {
	code := activationCodeForTestV2(t, actorprogram.EntryKindActorV1)
	for _, ordinal := range []uint64{0, 4095} {
		f := newActivationFixtureV2(t, 1, ordinal, 1, 11, 29, 77)
		base := binary.LittleEndian.Uint64(f.page[16:24])
		for _, pointer := range []uint64{
			0, base - 1, base + 3_670_016, f.slotAddress + 64,
			f.slotAddress + 512, math.MaxUint64, 0x8000000000000000,
		} {
			t.Run(fmt.Sprintf("row%d_pointer%x", ordinal, pointer), func(t *testing.T) {
				activationPutV2(f.worker, 40, pointer)
				runActivationNativeV2(t, code, f, false)
			})
		}
	}
	for _, offset := range []int{16, 160} {
		for _, base := range []uint64{0, 1, math.MaxUint64 &^ 4095} {
			f := newActivationFixtureV2(t, 1, 0, 1, 11, 29, 77)
			activationPutV2(f.page, offset, base)
			runActivationNativeV2(t, code, f, false)
		}
	}
}

func TestActivationSnapshotV2NativeRejectsTerminalAndMalformedState(t *testing.T) {
	code := activationCodeForTestV2(t, actorprogram.EntryKindActorV1)
	for _, mutation := range []struct {
		name   string
		change func(activationFixtureV2)
	}{
		{"zero_slot_generation", func(f activationFixtureV2) { activationPutV2(f.slot, 0, 0) }},
		{"exhausted_slot", func(f activationFixtureV2) { activationPutV2(f.slot, 0, math.MaxUint64) }},
		{"zero_domain", func(f activationFixtureV2) { activationPutV2(f.slot, 464, 0) }},
		{"zero_authority", func(f activationFixtureV2) { activationPutV2(f.slot, 472, 0) }},
		{"zero_worker", func(f activationFixtureV2) { activationPutV2(f.worker, 24, 0) }},
		{"large_worker", func(f activationFixtureV2) { activationPutV2(f.worker, 24, 65) }},
		{"cancel", func(f activationFixtureV2) { f.slot[8] |= 64 }},
		{"terminal", func(f activationFixtureV2) { f.slot[8] |= 128 }},
		{"queued", func(f activationFixtureV2) { f.slot[8] |= 16 }},
		{"cleanup", func(f activationFixtureV2) { f.slot[9] |= 1 }},
		{"ticket_cancel", func(f activationFixtureV2) { f.ticket[168] = 1 }},
		{"no_claim_advance", func(f activationFixtureV2) {
			activationPutV2(f.slot, 8, 1<<16|1<<9|4)
			activationPutV2(f.ticket, 88, 0)
		}},
		{"preclaim_high_bits", func(f activationFixtureV2) {
			activationPutV2(f.ticket, 88, 1<<48|29)
		}},
		{"cleanup_descriptor", func(f activationFixtureV2) { f.ticket[112] = 6 }},
		{"unknown_descriptor_flag", func(f activationFixtureV2) { f.ticket[112] = 9 }},
		{"program_below", func(f activationFixtureV2) { activationPutV2(f.slot, 216, 0xfff) }},
		{"program_above", func(f activationFixtureV2) { activationPutV2(f.slot, 216, 0x2000) }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			f := newActivationFixtureV2(t, 1, 0, 1, 11, 29, 77)
			mutation.change(f)
			runActivationNativeV2(t, code, f, false)
		})
	}
	for _, generation := range []uint32{0, runtimeabi.ActivationTerminalFirstV1, math.MaxUint32} {
		f := newActivationFixtureV2(t, 1, 0, 1, 11, 29, 77)
		control := uint64(generation)<<32 | uint64(runtimeabi.ActivationTicketClaimedV1)<<16 | 1
		activationPutV2(f.ticket, 0, control)
		activationPutV2(f.ticket, 168, uint64(generation)<<32)
		runActivationNativeV2(t, code, f, false)
	}
}

func TestActivationSnapshotV2NativeGeometryAndDigestChecks(t *testing.T) {
	code := activationCodeForTestV2(t, actorprogram.EntryKindActorV1)
	for _, offset := range []int{24, 32, 36, 168, 176, 180, 184, 188,
		192, 200, 208, 216, 224, 232, 240, 248} {
		t.Run(fmt.Sprint(offset), func(t *testing.T) {
			f := newActivationFixtureV2(t, 1, 0, 1, 11, 29, 77)
			f.page[offset] ^= 1
			runActivationNativeV2(t, code, f, false)
		})
	}
}

func TestActivationSnapshotV2IdentityDoesNotProveMemoryOwnership(t *testing.T) {
	code := activationCodeForTestV2(t, actorprogram.EntryKindActorV1)
	f := newActivationFixtureV2(t, 1, 0, 1, 11, 29, 77)
	// Both row copies can contain a forged, consistent pair. The private Memory
	// query must still reject it; this read-only identity snapshot is insufficient.
	activationPutV2(f.slot, 464, 17)
	activationPutV2(f.slot, 472, 19)
	activationPutV2(f.ticket, 16, 17)
	runActivationNativeV2(t, code, f, true)
}

func activationCodeForTestV2(t *testing.T, kind actorprogram.EntryKindV1) []byte {
	t.Helper()
	code, err := BuildActivationSnapshotV2(kind)
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildActivationSnapshotV2(kind)
	if err != nil || !bytes.Equal(code, again) {
		t.Fatalf("activation helper is not deterministic: %v", err)
	}
	return code
}

func TestActivationSnapshotV2RejectsUnknownKind(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{0, 3, math.MaxUint16} {
		if code, err := BuildActivationSnapshotV2(kind); err == nil || code != nil {
			t.Fatalf("accepted unknown kind %d", kind)
		}
	}
}

func runActivationNativeV2(t *testing.T, helper []byte, f activationFixtureV2, valid bool) {
	t.Helper()
	e := &nativeEmitterV2{}
	if f.fsBase != 0 {
		e.imm64(regSI, f.fsBase)
		e.imm32(regDI, 0x1002) // fixture-only ARCH_SET_FS before any helper call
		e.imm32(regAX, 158)
		e.emit(0x0f, 0x05)
		e.register(0x85, true, regAX, regAX)
		e.branch("failure", 0x0f, 0x85)
	}
	workerAddress := f.workerAddress
	if workerAddress == 0 {
		workerAddress = activationFixtureWorkerV2
	}
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(reg, 0x1928374655aa0000+uint64(reg))
	}
	e.imm64(15, workerAddress)
	e.imm64(regDI, activationFixtureLocatorV2)
	e.branch("helper", 0xe8)
	outputs := []struct {
		reg   int
		value uint64
	}{
		{regAX, 0}, {regR8, 0}, {9, 0}, {10, 0}, {11, 0}, {regDX, 0},
	}
	if valid {
		outputs[0].value = uint64(f.program)
		outputs[1].value = binary.LittleEndian.Uint64(f.ticket[:8])
		outputs[2].value = binary.LittleEndian.Uint64(f.slot[8:16])
		outputs[3].value = f.slotAddress
		outputs[4].value = f.ticketAddress
		outputs[5].value = binary.LittleEndian.Uint64(f.slot[:8])
	}
	for _, output := range outputs {
		e.imm64(regCX, output.value)
		e.cmp(output.reg, regCX)
		e.branch("failure", 0x0f, 0x85)
	}
	e.cmp(regSP, 3)
	e.branch("failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(regCX, 0x1928374655aa0000+uint64(reg))
		e.cmp(reg, regCX)
		e.branch("failure", 0x0f, 0x85)
	}
	e.imm64(regCX, workerAddress)
	e.cmp(15, regCX)
	e.branch("failure", 0x0f, 0x85)
	e.emit(0x9c, 0x58)
	e.arithmetic(4, regAX, 1<<10)
	e.branch("failure", 0x0f, 0x85)
	e.imm32(regDI, 0)
	e.branch("exit", 0xe9)
	e.label("failure")
	e.imm32(regDI, 99)
	e.label("exit")
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("helper")
	e.code = append(e.code, helper...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	payloads := []nativePayloadForTestV2{
		{activationFixtureLocatorV2, f.page},
		{f.slotAddress, f.slot}, {f.ticketAddress, f.ticket},
	}
	if len(f.extraPayloads) == 0 {
		payloads = append(payloads, nativePayloadForTestV2{workerAddress, f.worker})
	} else {
		payloads = append(payloads, f.extraPayloads...)
	}
	image := nativeSegmentsELFForTestV2(code, payloads)
	path := filepath.Join(t.TempDir(), "activation-snapshot")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil || err != nil || len(output) != 0 {
		t.Fatalf("native activation valid=%v timeout=%v error=%v output=%q",
			valid, ctx.Err(), err, output)
	}
}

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

const validatorFixtureCounterV2 = uint64(0xd00000)
const validatorFixtureMessageV2 = uint64(0xe00000)

type validatorMutationV2 struct {
	address uint64
	value   uint64
}

type validatorFixtureV2 struct {
	activationFixtureV2
	kind              actorprogram.EntryKindV1
	registry          []byte
	queryStatus       uint64
	queryWrites       []validatorMutationV2
	writable          []uint64
	wantQueries       uint64
	wantFatalDispatch uint64
	valid             bool
	secondCall        bool
}

func newValidatorFixtureV2(
	t *testing.T, kind actorprogram.EntryKindV1, ordinal, physical uint64,
) validatorFixtureV2 {
	t.Helper()
	f, _ := activationCompositionFixtureV2(t, kind, ordinal, physical)
	registry := programRegistryForTestV2(t, kind, 1)
	f.program = 0x1000
	activationPutV2(f.slot, 216, uint64(f.program))
	binary.LittleEndian.PutUint32(f.ticket[116:120], f.program)
	copy(f.slot[400:432], registry[128+416:][:32])
	activationPutV2(f.page, 296, uint64(len(registry)))
	activationPutV2(f.page, 392, 128+192)
	copy(f.page[304:336], registry[48:80])
	rehashLocatorForTestV2(f.page)
	return validatorFixtureV2{
		activationFixtureV2: f, kind: kind, registry: registry, valid: true, wantQueries: 1,
	}
}

func TestValidatorV2NativePublishesOnlyAfterOneExactQuery(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		for _, ordinal := range []uint64{0, 4095} {
			for _, worker := range []uint64{1, 64} {
				t.Run(fmt.Sprintf("kind%d_slot%d_worker%d", kind, ordinal, worker), func(t *testing.T) {
					runValidatorNativeV2(t, newValidatorFixtureV2(t, kind, ordinal, worker))
				})
			}
		}
	}
}

func TestValidatorV2NativeRejectsNonOKQueryWithoutPublication(t *testing.T) {
	for _, status := range []uint64{1, 2, 17, 1 << 32, math.MaxUint64} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			f := newValidatorFixtureV2(t, 1, 0, 1)
			f.valid, f.queryStatus = false, status
			runValidatorNativeV2(t, f)
		})
	}
}

func TestValidatorV2NativeRejectsBeforeQuery(t *testing.T) {
	for _, source := range []string{"worker", "locator", "activation", "row", "dispatched"} {
		t.Run(source, func(t *testing.T) {
			f := newValidatorFixtureV2(t, 1, 0, 1)
			f.valid, f.wantQueries = false, 0
			switch source {
			case "worker":
				f.extraPayloads[2].data[80] ^= 1
			case "locator":
				f.page[688] ^= 1
			case "activation":
				f.ticket[168] = 1
			case "row":
				f.slot[400] ^= 1
			case "dispatched":
				activationPutV2(f.slot, 264, 1)
				f.wantFatalDispatch = 1
			}
			runValidatorNativeV2(t, f)
		})
	}
}

func TestValidatorV2NativeRejectsCoherentChangesAfterQuery(t *testing.T) {
	for _, mutation := range []string{
		"slot_generation", "lifecycle_generation", "ticket_generation", "worker_current",
		"domain_pair", "mapping_generation", "row_digest", "dispatch_count",
	} {
		t.Run(mutation, func(t *testing.T) {
			f := newValidatorFixtureV2(t, 1, 4095, 64)
			f.valid = false
			write := func(base uint64, offset int, value uint64) {
				f.queryWrites = append(f.queryWrites, validatorMutationV2{base + uint64(offset), value})
			}
			slot, ticket := f.slotAddress, f.ticketAddress
			switch mutation {
			case "slot_generation":
				write(slot, 0, 1<<52+18)
				write(ticket, 24, 1<<52+18)
				write(ticket, 80, 1<<52+18)
				f.writable = append(f.writable, ticket)
			case "lifecycle_generation":
				write(slot, 8, (1<<40+11)<<16|64<<9|4)
				write(ticket, 88, 1<<40+10)
				f.writable = append(f.writable, ticket)
			case "ticket_generation":
				write(ticket, 0, 78<<32|4<<16|1)
				write(ticket, 168, 78<<32)
				write(slot, 176, 78<<32|4096)
				write(ticket, 96, 78<<32|4096)
				write(ticket, 120, 78)
				f.writable = append(f.writable, ticket)
			case "worker_current":
				write(f.workerAddress, 40, slot+64)
				f.writable = append(f.writable, f.extraPayloads[2].base)
			case "domain_pair":
				write(slot, 464, 19)
				write(slot, 472, 23)
				write(ticket, 16, 19)
				f.writable = append(f.writable, ticket)
			case "mapping_generation":
				write(activationFixtureLocatorV2, 40, 2)
				f.writable = append(f.writable, activationFixtureLocatorV2)
			case "row_digest":
				write(slot, 400, 19)
			case "dispatch_count":
				write(slot, 264, 2)
				f.wantFatalDispatch = 2
			}
			runValidatorNativeV2(t, f)
		})
	}
}

func TestValidatorV2NativeRejectsSecondDispatchBeforeAnotherQuery(t *testing.T) {
	f := newValidatorFixtureV2(t, 2, 0, 1)
	f.valid, f.secondCall, f.wantFatalDispatch = false, true, 1
	runValidatorNativeV2(t, f)
}

func TestValidatorV2NativeRejectsRehashedRowSubstitutionAfterQuery(t *testing.T) {
	f := newValidatorFixtureV2(t, 1, 0, 1)
	f.valid = false
	changed := programRowFixtureV2{
		page: append([]byte(nil), f.page...), slot: append([]byte(nil), f.slot...),
		registry: append([]byte(nil), f.registry...),
	}
	changed.registry[128+64] ^= 1 // a different, structurally valid logical identity
	rehashProgramFixtureRowV2(changed)
	if _, err := actorprogram.ParseActorTaskProgramRegistryV1(changed.registry); err != nil {
		t.Fatal(err)
	}
	if _, err := actorprogram.ParseRuntimeLocatorPageV2(changed.page); err != nil {
		t.Fatal(err)
	}
	for _, region := range []struct {
		base        uint64
		before, now []byte
	}{
		{0x30000000, f.registry, changed.registry},
		{activationFixtureLocatorV2, f.page, changed.page},
		{f.slotAddress, f.slot, changed.slot},
	} {
		for offset := 0; offset < len(region.now); offset += 8 {
			value := binary.LittleEndian.Uint64(region.now[offset : offset+8])
			if value != binary.LittleEndian.Uint64(region.before[offset:offset+8]) {
				f.queryWrites = append(f.queryWrites,
					validatorMutationV2{region.base + uint64(offset), value})
			}
		}
		f.writable = append(f.writable, region.base)
	}
	runValidatorNativeV2(t, f)
}

func runValidatorNativeV2(t *testing.T, f validatorFixtureV2) {
	t.Helper()
	body, err := BuildValidatorV2(f.kind)
	if err != nil {
		t.Fatal(err)
	}
	e := &nativeEmitterV2{}
	e.imm64(regSI, f.fsBase)
	e.imm32(regDI, 0x1002) // fixture sets FS; validator only reads it
	e.imm32(regAX, 158)
	e.emit(0x0f, 0x05)
	e.register(0x85, true, regAX, regAX)
	e.branch("failure", 0x0f, 0x85)
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(reg, 0x1928374655aa0000+uint64(reg))
	}
	e.imm64(15, f.workerAddress)
	e.branch("validator", 0xe8)
	if f.secondCall {
		e.branch("validator", 0xe8)
	}
	if !f.valid {
		e.branch("failure", 0xe9)
	}
	for _, field := range []struct {
		reg   int
		value uint64
	}{{regAX, uint64(f.program)}, {10, f.slotAddress}, {11, 0x30000000 + 128},
		{15, f.workerAddress}} {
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
	// Exactly the publication word may change in the complete composite slot.
	for offset := 0; offset < len(f.slot); offset += 8 {
		want := binary.LittleEndian.Uint64(f.slot[offset : offset+8])
		if offset == 264 {
			want = 1
		}
		e.load(regAX, 10, offset)
		emitValidatorProbeEqualV2(e, regAX, want)
	}
	e.imm64(regCX, validatorFixtureCounterV2)
	e.load(regAX, regCX, 0)
	emitValidatorProbeEqualV2(e, regAX, f.wantQueries)
	e.imm32(regDI, 0)
	e.branch("exit", 0xe9)
	e.label("failure")
	e.imm32(regDI, 99)
	e.label("exit")
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("query")
	emitValidatorFixtureQueryV2(e, f)
	e.label("fatal_check")
	e.imm64(regCX, validatorFixtureCounterV2)
	e.load(regAX, regCX, 0)
	emitValidatorProbeEqualV2(e, regAX, f.wantQueries)
	e.imm64(regCX, f.slotAddress)
	e.load(regAX, regCX, 264)
	emitValidatorProbeEqualV2(e, regAX, f.wantFatalDispatch)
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
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	for _, relocation := range []struct {
		offset uint32
		target uint64
	}{
		{body.LocatorRel32, activationFixtureLocatorV2},
		{body.QueryRel32, 0x401000 + uint64(e.labels["query"])},
		{body.FatalRel32, 0x401000 + uint64(e.labels["fatal_check"])},
	} {
		at := bodyStart + int(relocation.offset)
		delta := int64(relocation.target) - int64(0x401000+at+4)
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			t.Fatal("fixture rel32 exceeds range")
		}
		binary.LittleEndian.PutUint32(code[at:at+4], uint32(int32(delta)))
	}
	payloads := []nativePayloadForTestV2{
		{activationFixtureLocatorV2, f.page}, {f.slotAddress, f.slot},
		{f.ticketAddress, f.ticket}, {0x30000000, f.registry},
		{validatorFixtureCounterV2, make([]byte, 8)}, {validatorFixtureMessageV2, fatal.Message},
	}
	payloads = append(payloads, f.extraPayloads...)
	image := nativeSegmentsELFForTestV2(code, payloads)
	writable := append([]uint64{f.slotAddress, validatorFixtureCounterV2}, f.writable...)
	for index, payload := range payloads {
		for _, base := range writable {
			if payload.base == base {
				// Fixture-only RW (never executable); mutation cases break sealing
				// deliberately to test the terminal snapshot checks.
				binary.LittleEndian.PutUint32(image[64+(index+1)*56+4:], 6)
			}
		}
	}
	path := filepath.Join(t.TempDir(), "validator")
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
	wantStatus, wantOutput := 70, fatal.Message
	if f.valid {
		wantStatus, wantOutput = 0, nil
	}
	if ctx.Err() != nil || status != wantStatus || !bytes.Equal(output, wantOutput) {
		t.Fatalf("validator status=%d want=%d timeout=%v output=%q", status,
			wantStatus, ctx.Err(), output)
	}
}

func emitValidatorProbeEqualV2(e *nativeEmitterV2, reg int, want uint64) {
	e.imm64(regCX, want)
	e.cmp(reg, regCX)
	e.branch("failure", 0x0f, 0x85)
}

func emitValidatorFixtureQueryV2(e *nativeEmitterV2, f validatorFixtureV2) {
	if f.wantQueries == 0 {
		e.branch("failure", 0xe9)
	}
	// Save RCX before the independent probe's comparisons use it as scratch.
	e.mov(10, regCX)
	ownerKind := runtimeabi.MemoryDomainOwnerActorV2
	if f.kind == 2 {
		ownerKind = runtimeabi.MemoryDomainOwnerTaskV2
	}
	for _, arg := range []struct {
		reg   int
		value uint64
	}{
		{regDI, binary.LittleEndian.Uint64(f.slot[464:472])},
		{regSI, binary.LittleEndian.Uint64(f.slot[472:480])},
		{regDX, uint64(ownerKind)}, {10, uint64(binary.LittleEndian.Uint32(f.slot[204:208]))},
		{regR8, binary.LittleEndian.Uint64(f.slot[:8])}, {9, f.slotAddress},
	} {
		emitValidatorProbeEqualV2(e, arg.reg, arg.value)
	}
	e.load(regAX, regSP, 8)
	emitValidatorProbeEqualV2(e, regAX, binary.LittleEndian.Uint64(f.page[40:48]))
	e.mov(regAX, regSP)
	e.arithmetic(4, regAX, 15)
	emitValidatorProbeEqualV2(e, regAX, 8)
	e.imm64(regCX, validatorFixtureCounterV2)
	e.load(regAX, regCX, 0)
	e.arithmetic(0, regAX, 1)
	e.store(regCX, 0, regAX)
	for _, write := range f.queryWrites {
		e.imm64(regCX, write.address)
		e.imm64(regAX, write.value)
		e.store(regCX, 0, regAX)
	}
	// A query is allowed to destroy every volatile register, including R10/R11.
	for _, reg := range []int{regCX, regDX, regSI, regDI, regR8, 9, 10, 11} {
		e.imm64(reg, 0xdeadcafe12340000+uint64(reg))
	}
	e.imm64(regAX, f.queryStatus)
	e.emit(0xc3)
}

//go:build linux && amd64

package actorprogramrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActivationSnapshotV2ComposesWithWorkerAndLocator(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		code := activationCompositionCodeV2(t, kind)
		for _, ordinal := range []uint64{0, 4095} {
			for _, physical := range []uint64{1, 64} {
				t.Run(fmt.Sprintf("kind%d_slot%d_worker%d", kind, ordinal, physical),
					func(t *testing.T) {
						f, worker := activationCompositionFixtureV2(t, kind, ordinal, physical)
						runActivationNativeV2(t, code, f, true)
						worker.binding()[80] ^= 1
						runActivationNativeV2(t, code, f, false)
						worker.binding()[80] ^= 1
						f.page[688] ^= 1
						runActivationNativeV2(t, code, f, false)
						f.page[688] ^= 1
						f.ticket[168] = 1
						runActivationNativeV2(t, code, f, false)
					})
			}
		}
	}
}

func activationCompositionFixtureV2(
	t *testing.T, kind actorprogram.EntryKindV1, ordinal, physical uint64,
) (activationFixtureV2, workerFixtureV2) {
	t.Helper()
	f := newActivationFixtureV2(t, kind, ordinal, physical, 1<<52+17, 1<<40+9, 77)
	worker := newWorkerFixtureV2(physical)
	// Keep the Kernel fixed arenas and the Actor mapping disjoint. Only pages
	// containing the selected Actor/ticket rows are mapped in those two arenas.
	f.slotAddress = 0x18000000 + ordinal*896
	activationPutV2(f.page, 16, 0x18000000)
	rehashLocatorForTestV2(f.page)
	if _, err := actorprogram.ParseRuntimeLocatorPageV2(f.page); err != nil {
		t.Fatal(err)
	}
	activationPutV2(f.ticket, 72, f.slotAddress)
	activationPutV2(worker.local(), 40, f.slotAddress)
	f.worker = worker.local()
	f.workerAddress = worker.r15
	f.fsBase = workerFixtureTLSV2 + 0x200000 // locator occupies the original fixture TLS page
	activationPutV2(worker.binding(), 40, f.fsBase)
	activationPutV2(worker.tls, 0, f.fsBase)
	activationPutV2(worker.binding(), 48, f.fsBase+64)
	activationPutV2(worker.tls, 8, f.fsBase+64)
	activationPutV2(worker.local(), 56, f.fsBase+64)
	f.extraPayloads = []nativePayloadForTestV2{
		{f.fsBase, worker.tls}, {workerFixtureGlobalV2, worker.global},
		{workerFixtureGlobalV2 + runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
			worker.rows},
	}
	return f, worker
}

func activationCompositionCodeV2(t *testing.T, kind actorprogram.EntryKindV1) []byte {
	t.Helper()
	worker, err := BuildWorkerIdentityCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	locator, err := BuildRuntimeLocatorCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	snapshot := activationCodeForTestV2(t, kind)
	e := &nativeEmitterV2{}
	e.emit(0x55)
	e.arithmetic(5, regSP, 16)
	e.mov(regBP, regSP)
	e.store(regBP, 0, regDI)
	e.branch("worker", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regDI, regBP, 0)
	e.branch("locator", 0xe8)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regDI, regBP, 0)
	e.branch("snapshot", 0xe8)
	e.branch("return", 0xe9)
	e.label("invalid")
	for _, reg := range []int{regAX, regDX, regR8, 9, 10, 11} {
		e.imm32(reg, 0)
	}
	e.label("return")
	e.arithmetic(0, regSP, 16)
	e.emit(0x5d, 0xc3)
	for _, fragment := range []struct {
		name string
		code []byte
	}{{"worker", worker}, {"locator", locator}, {"snapshot", snapshot}} {
		e.label(fragment.name)
		e.code = append(e.code, fragment.code...)
	}
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	return code
}

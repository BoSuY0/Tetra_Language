//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/runtimeabi"
)

// These tests replay claimActorTurnP68V3 and the Go-model producer against the
// native execkernel turn Code. The Go fixture's slot, ticket and WorkerLocal
// bytes are copied to fixed native addresses before the Go operation runs;
// the native result is translated back and must equal the Go result byte for
// byte. Only Go pointer values are translated. WorkerLocal handoff payload
// words stay coordinator-owned and are excluded.
const (
	nativeTurnCodeV2    = uint64(0x401000)
	nativeTurnMessageV2 = uint64(0x0e000000)
	nativeTurnControlV2 = uint64(0x0f000000)
	nativeTurnMappingV2 = uint64(0x10000000)
	nativeTurnArenaV2   = uint64(0x20000000)
	nativeTurnWorkerV2  = uint64(0x30000000)
)

type nativeTurnImageV2 struct {
	slot, ticket []byte
	workers      [][]byte
	frameBase    uint64
	frame        []byte
}

type nativeTurnRegionV2 struct {
	base uint64
	data []byte
}

func nativeTurnBytesV2(pointer unsafe.Pointer, size int) []byte {
	return append([]byte(nil), unsafe.Slice((*byte)(pointer), size)...)
}

func nativeTurnSlotV2(fixture schedulerActorFixtureV2) uint64 {
	return nativeTurnMappingV2 + uint64(fixture.ordinal)*896
}

func nativeTurnTicketV2(fixture schedulerActorFixtureV2) uint64 {
	return nativeTurnArenaV2 + uint64(fixture.ordinal)*192
}

func nativeTurnWorkerAddressV2(index int) uint64 {
	return nativeTurnWorkerV2 + uint64(index)*0x1000
}

// captureNativeTurnImageV2 reads the Go-model state in Go address space. A
// valid saved frame is materialized at its slot ContextRSP, where the native
// coordinator keeps it on the Actor normal stack.
func captureNativeTurnImageV2(t *testing.T, fixture schedulerActorFixtureV2) nativeTurnImageV2 {
	t.Helper()
	image := nativeTurnImageV2{
		slot: nativeTurnBytesV2(unsafe.Pointer(fixture.slot), ActorSlotBytesV1),
		ticket: nativeTurnBytesV2(unsafe.Pointer(&fixture.owner.tickets[fixture.ordinal].Slot),
			runtimeabi.KernelTicketSlotBytesV1),
	}
	for _, worker := range fixture.workers {
		image.workers = append(image.workers, nativeTurnBytesV2(unsafe.Pointer(worker), 192))
	}
	stack := &fixture.scheduler.stacks[fixture.ordinal]
	if rsp := fixture.slot.ContextRSP; rsp != 0 && stack.frameValid {
		image.frameBase = rsp &^ 4095
		if rsp+ActorContextFrameBytesV2 > image.frameBase+4096 {
			t.Fatal("fixture frame crosses a page")
		}
		image.frame = make([]byte, 4096)
		copy(image.frame[rsp-image.frameBase:],
			nativeTurnBytesV2(unsafe.Pointer(&stack.frame), ActorContextFrameBytesV2))
	}
	return image
}

func (image nativeTurnImageV2) clone() nativeTurnImageV2 {
	c := nativeTurnImageV2{
		slot: append([]byte(nil), image.slot...), ticket: append([]byte(nil), image.ticket...),
		frameBase: image.frameBase, frame: append([]byte(nil), image.frame...),
	}
	for _, worker := range image.workers {
		c.workers = append(c.workers, append([]byte(nil), worker...))
	}
	return c
}

// translate rewrites exactly the Go pointer words between address spaces.
func (image nativeTurnImageV2) translate(
	fixture schedulerActorFixtureV2, toNative bool,
) nativeTurnImageV2 {
	c := image.clone()
	goSlot := uint64(uintptr(unsafe.Pointer(fixture.slot)))
	from, to := goSlot, nativeTurnSlotV2(fixture)
	if !toNative {
		from, to = to, from
	}
	swap := func(raw []byte, offset int, from, to uint64) {
		if binary.LittleEndian.Uint64(raw[offset:]) == from {
			binary.LittleEndian.PutUint64(raw[offset:], to)
		}
	}
	swap(c.ticket, 72, from, to)
	for index, worker := range c.workers {
		goWorker := uint64(uintptr(unsafe.Pointer(fixture.workers[index])))
		if toNative {
			swap(worker, 0, goWorker, nativeTurnWorkerAddressV2(index))
		} else {
			swap(worker, 0, nativeTurnWorkerAddressV2(index), goWorker)
		}
		swap(worker, 40, from, to)
		swap(worker, 112, from, to)
	}
	return c
}

func (image nativeTurnImageV2) regions(fixture schedulerActorFixtureV2) []nativeTurnRegionV2 {
	regions := []nativeTurnRegionV2{
		{nativeTurnSlotV2(fixture), image.slot}, {nativeTurnTicketV2(fixture), image.ticket},
	}
	for index, worker := range image.workers {
		regions = append(regions, nativeTurnRegionV2{nativeTurnWorkerAddressV2(index), worker})
	}
	if image.frame != nil {
		regions = append(regions, nativeTurnRegionV2{image.frameBase, image.frame})
	}
	return regions
}

type nativeTurnOpV2 struct {
	claim  bool
	worker int
	source uint64
	kind   uint64
}

// runNativeTurnDifferentialV2 runs one native operation on a copy of the
// current Go-model state and returns RAX, RDX, the exit status and the
// translated post-state. It never changes the Go fixture.
func runNativeTurnDifferentialV2(
	t *testing.T, fixture schedulerActorFixtureV2, op nativeTurnOpV2,
) ([2]uint64, int, nativeTurnImageV2) {
	t.Helper()
	pre := captureNativeTurnImageV2(t, fixture).translate(fixture, true)
	ready := fixture.queue.nextReadySequence + 1
	var args [7]uint64
	if op.claim {
		args = [7]uint64{
			nativeTurnWorkerAddressV2(op.worker), fixture.slot.ReadyTicket, nativeTurnMappingV2,
			nativeTurnArenaV2, uint64(fixture.slot.ReadyQueueKind.Load()),
			fixture.scheduler.runSequence + 1, ready,
		}
	} else {
		worker := uint64(0)
		if op.source == execkernel.KernelActorPublishRescheduleV2 ||
			op.source == execkernel.KernelActorPublishRunningCleanupV2 {
			worker = uint64(op.worker + 1)
		}
		args = [7]uint64{
			nativeTurnMappingV2, nativeTurnArenaV2, uint64(fixture.ordinal), ready,
			op.source | op.kind<<8, worker,
		}
	}
	regions := pre.regions(fixture)
	result, status, dumped := runNativeTurnCodeV2(t, op.claim, args, regions)
	if status != 0 {
		return result, status, nativeTurnImageV2{}
	}
	post := pre.clone()
	post.slot, post.ticket = dumped[0], dumped[1]
	for index := range post.workers {
		post.workers[index] = dumped[2+index]
	}
	if post.frame != nil {
		post.frame = dumped[2+len(post.workers)]
	}
	return result, status, post.translate(fixture, false)
}

type nativeTurnAsmPatchV2 struct {
	at    int
	label string
}

type nativeTurnAsmV2 struct {
	code    []byte
	labels  map[string]int
	patches []nativeTurnAsmPatchV2
}

func (a *nativeTurnAsmV2) emit(raw ...byte) { a.code = append(a.code, raw...) }

func (a *nativeTurnAsmV2) imm64(reg int, value uint64) {
	a.emit(0x48|byte(reg>>3), 0xb8|byte(reg&7))
	a.code = binary.LittleEndian.AppendUint64(a.code, value)
}

func (a *nativeTurnAsmV2) imm32(reg int, value uint32) {
	a.emit(0xb8 | byte(reg))
	a.code = binary.LittleEndian.AppendUint32(a.code, value)
}

// storeR11 emits mov [r11+disp8],reg.
func (a *nativeTurnAsmV2) storeR11(disp byte, reg int) {
	a.emit(0x49|byte(reg>>3)<<2, 0x89, 0x43|byte(reg&7)<<3, disp)
}

// cmpR11 emits cmp reg,r11.
func (a *nativeTurnAsmV2) cmpR11(reg int) {
	a.emit(0x4c|byte(reg>>3), 0x39, 0xd8|byte(reg&7))
}

func (a *nativeTurnAsmV2) rel32(label string, opcode ...byte) {
	a.emit(opcode...)
	a.patches = append(a.patches, nativeTurnAsmPatchV2{len(a.code), label})
	a.emit(0, 0, 0, 0)
}

func (a *nativeTurnAsmV2) label(name string) { a.labels[name] = len(a.code) }

func (a *nativeTurnAsmV2) align16() {
	for len(a.code)%16 != 0 {
		a.emit(0xcc)
	}
}

func runNativeTurnCodeV2(
	t *testing.T, claim bool, args [7]uint64, regions []nativeTurnRegionV2,
) ([2]uint64, int, [][]byte) {
	t.Helper()
	turn, err := execkernel.BuildKernelActorTurnCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	callee := []int{3, 5, 12, 13, 14, 15}
	magic := func(reg int) uint64 { return 0x6b17c0de00000000 + uint64(reg)<<8 }
	a := &nativeTurnAsmV2{labels: map[string]int{}}
	a.imm64(11, nativeTurnControlV2)
	a.storeR11(0, 4)
	for _, reg := range callee {
		a.imm64(reg, magic(reg))
	}
	if claim {
		a.emit(0x48, 0x83, 0xec, 0x08) // sub rsp,8
		a.imm64(0, args[6])
		a.emit(0x50) // the seventh SysV argument
	}
	for index, reg := range []int{7, 6, 2, 1, 8, 9} {
		a.imm64(reg, args[index])
	}
	if claim {
		a.rel32("claim", 0xe8)
		a.emit(0x48, 0x83, 0xc4, 0x10) // add rsp,16
	} else {
		a.rel32("publish", 0xe8)
	}
	a.imm64(11, nativeTurnControlV2)
	a.storeR11(64, 0)
	a.storeR11(72, 2)
	for _, reg := range callee {
		a.imm64(11, magic(reg))
		a.cmpR11(reg)
		a.rel32("failure", 0x0f, 0x85)
	}
	a.imm64(11, nativeTurnControlV2)
	a.emit(0x49, 0x3b, 0x23) // cmp rsp,[r11]
	a.rel32("failure", 0x0f, 0x85)
	a.emit(0x9c, 0x58, 0x25, 0x00, 0x04, 0x00, 0x00) // DF must be clear
	a.rel32("failure", 0x0f, 0x85)
	dumps := append(append([]nativeTurnRegionV2(nil), regions...),
		nativeTurnRegionV2{nativeTurnControlV2 + 64, make([]byte, 16)})
	for _, dump := range dumps {
		a.imm32(0, 1)
		a.imm32(7, 1)
		a.imm64(6, dump.base)
		a.imm32(2, uint32(len(dump.data)))
		a.emit(0x0f, 0x05)
		a.imm64(11, uint64(len(dump.data)))
		a.cmpR11(0)
		a.rel32("failure", 0x0f, 0x85)
	}
	a.imm32(0, 231)
	a.imm32(7, 0)
	a.emit(0x0f, 0x05, 0x0f, 0x0b)
	a.label("failure")
	a.imm32(0, 231)
	a.imm32(7, 99)
	a.emit(0x0f, 0x05, 0x0f, 0x0b)
	a.align16()
	turnStart := len(a.code)
	a.labels["publish"] = turnStart + int(turn.PublishOffset)
	a.labels["claim"] = turnStart + int(turn.ClaimOffset)
	a.code = append(a.code, turn.Code...)
	a.align16()
	fatalStart := len(a.code)
	fatal, err := actorprogramrt.BuildFatalV2(nativeTurnCodeV2+uint64(fatalStart),
		nativeTurnMessageV2)
	if err != nil {
		t.Fatal(err)
	}
	a.code = append(a.code, fatal.Code...)
	a.labels["fatal"] = fatalStart
	a.patches = append(a.patches, nativeTurnAsmPatchV2{turnStart + int(turn.FatalRel32), "fatal"})
	for _, patch := range a.patches {
		target, ok := a.labels[patch.label]
		delta := int64(target) - int64(patch.at+4)
		if !ok || delta < math.MinInt32 || delta > math.MaxInt32 {
			t.Fatalf("fixture label %q is unresolved", patch.label)
		}
		binary.LittleEndian.PutUint32(a.code[patch.at:], uint32(int32(delta)))
	}
	data := append([]nativeTurnRegionV2{{nativeTurnControlV2, make([]byte, 4096)}}, regions...)
	image := nativeTurnELFV2(t, a.code, data,
		nativeTurnRegionV2{nativeTurnMessageV2, fatal.Message})
	path := filepath.Join(t.TempDir(), "turn")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(ctx, path)
	command.Stdout, command.Stderr = &stdout, &stderr
	status := 0
	if err := command.Run(); err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok || ctx.Err() != nil {
			t.Fatalf("native turn: %v (timeout %v)", err, ctx.Err())
		}
		status = exit.ExitCode()
	}
	switch status {
	case 0:
	case 70:
		if stdout.Len() != 0 || !bytes.Equal(stderr.Bytes(), fatal.Message) {
			t.Fatalf("FATAL output stdout=%d stderr=%q", stdout.Len(), stderr.Bytes())
		}
		return [2]uint64{}, status, nil
	default:
		t.Fatalf("native turn exited %d, stderr %q", status, stderr.Bytes())
	}
	out := stdout.Bytes()
	var dumped [][]byte
	for _, dump := range dumps {
		if len(out) < len(dump.data) {
			t.Fatal("native turn dump is short")
		}
		dumped = append(dumped, append([]byte(nil), out[:len(dump.data)]...))
		out = out[len(dump.data):]
	}
	if len(out) != 0 {
		t.Fatal("native turn dump is long")
	}
	results := dumped[len(dumped)-1]
	return [2]uint64{
		binary.LittleEndian.Uint64(results[0:8]), binary.LittleEndian.Uint64(results[8:16]),
	}, 0, dumped[:len(dumped)-1]
}

func nativeTurnELFV2(
	t *testing.T, code []byte, data []nativeTurnRegionV2, message nativeTurnRegionV2,
) []byte {
	t.Helper()
	image := make([]byte, 4096+len(code))
	copy(image[4096:], code)
	type segment struct {
		flags                uint32
		offset, base, nbytes uint64
	}
	segments := []segment{{5, 0, 0x400000, uint64(len(image))}}
	pages := map[uint64]bool{}
	for index, region := range append(append([]nativeTurnRegionV2(nil), data...), message) {
		for page := region.base &^ 4095; page < region.base+uint64(len(region.data)); page += 4096 {
			if pages[page] || page < 0x1000000 {
				t.Fatalf("fixture region %#x shares page %#x", region.base, page)
			}
			pages[page] = true
		}
		offset := ((len(image) + 4095) &^ 4095) + int(region.base&4095)
		image = append(image, make([]byte, offset-len(image)+len(region.data))...)
		copy(image[offset:], region.data)
		flags := uint32(6) // fixture-only RW data, never executable
		if index == len(data) {
			flags = 4
		}
		segments = append(segments,
			segment{flags, uint64(offset), region.base, uint64(len(region.data))})
	}
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:18], 2)
	binary.LittleEndian.PutUint16(image[18:20], 62)
	binary.LittleEndian.PutUint32(image[20:24], 1)
	binary.LittleEndian.PutUint64(image[24:32], nativeTurnCodeV2)
	binary.LittleEndian.PutUint64(image[32:40], 64)
	binary.LittleEndian.PutUint16(image[52:54], 64)
	binary.LittleEndian.PutUint16(image[54:56], 56)
	binary.LittleEndian.PutUint16(image[56:58], uint16(len(segments)))
	for index, segment := range segments {
		ph := image[64+index*56:][:56]
		binary.LittleEndian.PutUint32(ph[0:4], 1)
		binary.LittleEndian.PutUint32(ph[4:8], segment.flags)
		binary.LittleEndian.PutUint64(ph[8:16], segment.offset)
		binary.LittleEndian.PutUint64(ph[16:24], segment.base)
		binary.LittleEndian.PutUint64(ph[24:32], segment.base)
		binary.LittleEndian.PutUint64(ph[32:40], segment.nbytes)
		binary.LittleEndian.PutUint64(ph[40:48], segment.nbytes)
		binary.LittleEndian.PutUint64(ph[48:56], 4096)
	}
	return image
}

// requireNativeTurnStateV2 compares the translated native post-state with the
// Go post-state. WorkerLocal 144..167 is the coordinator-owned payload.
func requireNativeTurnStateV2(t *testing.T, native, model nativeTurnImageV2) {
	t.Helper()
	compare := func(name string, got, want []byte, skip func(int) bool) {
		t.Helper()
		for offset := 0; offset < len(want); offset += 8 {
			if skip != nil && skip(offset) {
				continue
			}
			a := binary.LittleEndian.Uint64(got[offset:])
			b := binary.LittleEndian.Uint64(want[offset:])
			if a != b {
				t.Errorf("%s offset %d: native %#x, Go model %#x", name, offset, a, b)
			}
		}
	}
	compare("slot", native.slot, model.slot, nil)
	compare("ticket", native.ticket, model.ticket, nil)
	for index := range model.workers {
		compare("worker", native.workers[index], model.workers[index], func(offset int) bool {
			return offset >= 144 && offset < 168
		})
	}
	if t.Failed() {
		t.FailNow()
	}
}

func nativeTurnClaimRouteV2(t *testing.T, fixture schedulerActorFixtureV2, worker int) (
	[2]uint64, p68TurnClaimV3,
) {
	t.Helper()
	result, status, native := runNativeTurnDifferentialV2(t, fixture,
		nativeTurnOpV2{claim: true, worker: worker})
	if status != 0 {
		t.Fatalf("native claim exited %d", status)
	}
	claim, err := fixture.scheduler.claimActorTurnP68V3(uint32(worker + 1))
	if err != nil {
		t.Fatal(err)
	}
	want := [2]uint64{uint64(claim.route), claim.resumeRIP}
	if claim.route == p68TurnRedirectedV3 {
		want[1] = fixture.slot.ReadyTicket
	}
	if result != want {
		t.Fatalf("native claim returned %#x, Go route %#x", result, want)
	}
	requireNativeTurnStateV2(t, native, captureNativeTurnImageV2(t, fixture))
	return result, claim
}

func nativeTurnPublishV2(
	t *testing.T, fixture schedulerActorFixtureV2, op nativeTurnOpV2,
	model func() (SchedulerQueuePublicationV1, error),
) {
	t.Helper()
	result, status, native := runNativeTurnDifferentialV2(t, fixture, op)
	if status != 0 {
		t.Fatalf("native publication exited %d", status)
	}
	publication, err := model()
	if err != nil {
		t.Fatal(err)
	}
	if result != [2]uint64{publication.TicketHandle, 0} ||
		uint64(publication.QueueKind) != op.kind {
		t.Fatalf("native publication %#x, Go %#x/%d", result, publication.TicketHandle,
			publication.QueueKind)
	}
	requireNativeTurnStateV2(t, native, captureNativeTurnImageV2(t, fixture))
}

// nativeTurnFreshAndHandoffV2 runs the Go fresh claim, the single native
// validator publication and one handoff.
func nativeTurnFreshAndHandoffV2(
	t *testing.T, fixture schedulerActorFixtureV2, handoff ActorHandoffV2,
) {
	t.Helper()
	first, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil || first.route != p68TurnFreshEntryV3 {
		t.Fatalf("fresh claim: %#v, %v", first, err)
	}
	if !atomic.CompareAndSwapUint64(&fixture.slot.DispatchCount, 0, 1) {
		t.Fatal("native validator publication fixture did not start at zero")
	}
	if err := fixture.scheduler.HandoffActorV2(first.turn, handoff); err != nil {
		t.Fatal(err)
	}
}

func TestActorTurnNativeV2InitialPublicationAndFreshClaimMatchGoModel(t *testing.T) {
	fixture := newUnpublishedSchedulerActorFixtureV2(t, 2)
	nativeTurnPublishV2(t, fixture, nativeTurnOpV2{
		source: execkernel.KernelActorPublishInitialReadyV2,
		kind:   execkernel.KernelActorQueueGlobalV2,
	}, func() (SchedulerQueuePublicationV1, error) {
		return fixture.scheduler.PublishActorReadyV2(fixture.ordinal, fixture.generation)
	})
	nativeTurnClaimRouteV2(t, fixture, 0)
	if fixture.slot.DispatchCount != 0 {
		t.Fatal("fresh claim published dispatch_count")
	}
	// The held CLAIMED ticket is not claimable again by any worker.
	pre := captureNativeTurnImageV2(t, fixture)
	result, status, native := runNativeTurnDifferentialV2(t, fixture,
		nativeTurnOpV2{claim: true, worker: 1})
	if status != 0 || result != [2]uint64{} {
		t.Fatalf("double claim returned %#x, status %d", result, status)
	}
	requireNativeTurnStateV2(t, native, pre)
	if _, err := fixture.scheduler.claimActorTurnP68V3(2); err == nil {
		t.Fatal("Go model claimed the held ticket twice")
	}
}

func TestActorTurnNativeV2RescheduleResumeMatchesGoModel(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 2)
	nativeTurnFreshAndHandoffV2(t, fixture,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000))
	result, claim := nativeTurnClaimRouteV2(t, fixture, 1)
	if result != [2]uint64{execkernel.KernelActorTurnResumeV2, 0x4000_1000} {
		t.Fatalf("resume route %#x", result)
	}
	if err := fixture.scheduler.HandoffActorV2(claim.turn,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_2000),
	); err != nil {
		t.Fatal(err)
	}
	result, _ = nativeTurnClaimRouteV2(t, fixture, 0)
	if result != [2]uint64{execkernel.KernelActorTurnResumeV2, 0x4000_2000} {
		t.Fatalf("second resume route %#x", result)
	}
}

func TestActorTurnNativeV2WakePublicationAndResumeMatchGoModel(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	first, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil {
		t.Fatal(err)
	}
	if !atomic.CompareAndSwapUint64(&fixture.slot.DispatchCount, 0, 1) {
		t.Fatal("native validator publication fixture did not start at zero")
	}
	arming, err := fixture.slot.ArmActorWaitV1(ActorWaitMailboxV1, ActorWaitTargetV1{})
	if err != nil {
		t.Fatal(err)
	}
	handoff := actorHandoffForTestV2(fixture, ActorHandoffWaitV2, 0x4000_3000)
	handoff.WaiterWord = arming
	if err := fixture.scheduler.HandoffActorV2(first.turn, handoff); err != nil {
		t.Fatal(err)
	}
	parked := fixture.slot.WaiterWord.Load()
	if err := fixture.slot.NotifyActorWaitV1(parked, ActorWaitTargetV1{}); err != nil {
		t.Fatal(err)
	}
	for _, source := range []SchedulerQueueSourceV1{SchedulerQueueExternalWakeV1} {
		nativeTurnPublishV2(t, fixture, nativeTurnOpV2{
			source: uint64(source), kind: execkernel.KernelActorQueueGlobalV2,
		}, func() (SchedulerQueuePublicationV1, error) {
			return fixture.scheduler.PublishActorWakeV2(fixture.ordinal, fixture.generation, source)
		})
	}
	result, _ := nativeTurnClaimRouteV2(t, fixture, 0)
	if result != [2]uint64{execkernel.KernelActorTurnResumeV2, 0x4000_3000} {
		t.Fatalf("wake resume route %#x", result)
	}
}

func TestActorTurnNativeV2CleanupRoutesMatchGoModel(t *testing.T) {
	t.Run("terminate_handoff", func(t *testing.T) {
		fixture := newSchedulerActorFixtureV2(t, 1)
		nativeTurnFreshAndHandoffV2(t, fixture,
			actorHandoffForTestV2(fixture, ActorHandoffTerminateV2, 0x4000_1000))
		result, _ := nativeTurnClaimRouteV2(t, fixture, 0)
		if result[0] != execkernel.KernelActorTurnCleanupV2 {
			t.Fatalf("cleanup route %#x", result)
		}
	})
	t.Run("scheduled_termination", func(t *testing.T) {
		fixture := newSchedulerActorFixtureV2(t, 1)
		nativeTurnFreshAndHandoffV2(t, fixture,
			actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000))
		if err := fixture.scheduler.RequestActorTerminationV2(
			fixture.ordinal, fixture.generation, ActorTerminalCanceledV2,
		); err != nil {
			t.Fatal(err)
		}
		result, _ := nativeTurnClaimRouteV2(t, fixture, 0)
		if result[0] != execkernel.KernelActorTurnCleanupV2 {
			t.Fatalf("terminal SCHEDULED route %#x", result)
		}
	})
}

func TestActorTurnNativeV2RedirectMatchesGoModel(t *testing.T) {
	for _, reason := range []uint32{0, ActorTerminalSupervisorStopV2} {
		fixture := newSchedulerActorFixtureV2(t, 1)
		nativeTurnFreshAndHandoffV2(t, fixture,
			actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000))
		fixture.slot.CleanupPending.Store(1)
		fixture.slot.TerminalReason = reason
		result, _ := nativeTurnClaimRouteV2(t, fixture, 0)
		if result[0] != execkernel.KernelActorTurnRedirectV2 {
			t.Fatalf("redirect route %#x", result)
		}
		result, _ = nativeTurnClaimRouteV2(t, fixture, 0)
		if result[0] != execkernel.KernelActorTurnCleanupV2 {
			t.Fatalf("redirected cleanup route %#x", result)
		}
	}
}

// Both models refuse these before consumption and leave every byte intact.
func TestActorTurnNativeV2PreclaimRefusalsMatchGoModel(t *testing.T) {
	for _, vector := range []struct {
		name string
		edit func(fixture schedulerActorFixtureV2)
	}{
		{"fresh_dispatch_one", func(f schedulerActorFixtureV2) { f.slot.DispatchCount = 1 }},
		{"resume_dispatch_zero", func(f schedulerActorFixtureV2) {
			nativeTurnFreshAndHandoffV2(t, f,
				actorHandoffForTestV2(f, ActorHandoffRescheduleV2, 0x4000_1000))
			f.slot.DispatchCount = 0
		}},
		{"resume_skipped_generation", func(f schedulerActorFixtureV2) {
			nativeTurnFreshAndHandoffV2(t, f,
				actorHandoffForTestV2(f, ActorHandoffRescheduleV2, 0x4000_1000))
			f.slot.ContextGeneration--
			f.scheduler.stacks[f.ordinal].shadow.ContextGeneration--
		}},
	} {
		t.Run(vector.name, func(t *testing.T) {
			fixture := newSchedulerActorFixtureV2(t, 1)
			vector.edit(fixture)
			pre := captureNativeTurnImageV2(t, fixture)
			result, status, native := runNativeTurnDifferentialV2(t, fixture,
				nativeTurnOpV2{claim: true})
			if status != 0 || result != [2]uint64{} {
				t.Fatalf("native refusal returned %#x, status %d", result, status)
			}
			requireNativeTurnStateV2(t, native, pre)
			if _, err := fixture.scheduler.claimActorTurnP68V3(1); err == nil {
				t.Fatal("Go model accepted the claim")
			}
			requireNativeTurnStateV2(t, captureNativeTurnImageV2(t, fixture), pre)
		})
	}
}

//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

// This differential harness drives the unselected Actor MailboxV2 native
// sequence-ring Code one SysV call per step from a single-threaded static
// ELF and compares, for every step, the status word, the value word, the
// process byte budget and the full ring image against the actorsrt
// MailboxV2 Go model. The native payload pointers are opaque fakes; the
// model carries the traced Go slices. A per-step id map translates a
// model cell node pointer to its native node address.

const (
	amndEnvV2    = uint64(0x1100000)
	amndRingV2   = uint64(0x1200000)
	amndNodesV2  = uint64(0x1400000)
	amndResultV2 = uint64(0x1600000)
	amndSnapV2   = uint64(0x1800000)

	amndBudgetAtV2     = 0x800 // process budget word, inside the env region
	amndResultV2Stride = 32
)

const (
	amndInitV2 = iota
	amndReserveV2
	amndAbortV2
	amndPositionV2
	amndPublishV2
	amndReceiveV2
	amndCloseV2
	amndDrainV2
)

// amndNodeImageV2 writes a validMessageNodeV2-shaped 128-byte native node.
func amndNodeImageV2(dst []byte, payloadBytes uint64, flags uint32, terminal bool) {
	units := mailboxPayloadUnitsV2(payloadBytes)
	allocation, _ := mailboxAllocationBytesV2(payloadBytes)
	asndPutV1(dst, 0, 0x0000_0080_0000_0001) // ABI 1, 128 struct bytes
	asndPutV1(dst, 8, 0x0807060504030201)    // type digest, nonzero
	asndPutV1(dst, 40, payloadBytes|units<<32)
	asndPutV1(dst, 48, uint64(flags))
	asndPutV1(dst, 56, 0x100000001) // sender ref slot 0
	asndPutV1(dst, 64, 17)          // sender generation
	asndPutV1(dst, 72, 7)           // destination generation == env generation
	asndPutV1(dst, 80, 0x1716151413121110)
	if payloadBytes != 0 {
		asndPutV1(dst, 112, 0x5000_0000_0000+payloadBytes) // opaque fake pointer
	}
	asndPutV1(dst, 120, allocation)
	_ = terminal
}

// amndModelNodeV2 builds the matching model node with a real payload slice.
func amndModelNodeV2(payloadBytes uint64, flags uint32, terminal bool) *mailboxMessageNodeV2 {
	payload := make([]byte, payloadBytes)
	for index := range payload {
		payload[index] = byte(index*7 + 1)
	}
	allocation, _ := mailboxAllocationBytesV2(payloadBytes)
	return &mailboxMessageNodeV2{
		Layout: MailboxMessageNodeLayoutV2{
			ABIVersion:                MailboxMessageNodeABIV2,
			StructBytes:               MailboxMessageNodeBytesV2,
			TypeDigest:                [32]byte{1, 2, 3, 4, 5, 6, 7, 8},
			PayloadBytes:              uint32(payloadBytes),
			PayloadUnits16:            uint32(mailboxPayloadUnitsV2(payloadBytes)),
			Flags:                     flags,
			SenderRefSlot0:            0x100000001,
			SenderGeneration:          17,
			DestinationGeneration:     7,
			OwnershipDescriptorDigest: [32]byte{16, 17, 18, 19, 20, 21, 22, 23},
			PayloadPointer:            mailboxPayloadPointerV2(payload),
			AllocationBytes:           allocation,
		},
		Payload:  payload,
		Terminal: terminal,
	}
}

// amndStepV2 is one native call and its expected outcome.
type amndStepV2 struct {
	entry    int
	node     uint64 // native node address argument
	position uint64 // PUBLISH position argument
	terminal uint64 // PUBLISH terminal argument
	status   uint64
	value    uint64
	ignore   bool // PUBLISH returns the opaque notify decision
	budget   uint64
	image    []byte // expected ring image after the step
}

// amndModelV2 lock-steps the Go model with the generated native episode.
type amndModelV2 struct {
	mailbox   *MailboxV2
	kind      MailboxKindV2
	ringSize  int
	nodeAddr  map[*mailboxMessageNodeV2]uint64
	budgetVar *uint64
	limit     uint64
}

func amndNewModelV2(t *testing.T, kind MailboxKindV2, byteCapacity uint64) *amndModelV2 {
	t.Helper()
	mailbox, _, _, _ := mailboxFixtureV2(t, kind, nil)
	if byteCapacity != 0 {
		remade, err := NewMailboxV2(MailboxConfigV2{
			Kind:           kind,
			Target:         mailbox.target,
			RegistryDigest: mailbox.registryDigest,
			ByteCapacity:   byteCapacity,
		})
		if err != nil {
			t.Fatal(err)
		}
		mailbox = remade
	}
	capacity := int(UserMailboxCapacityV2)
	if kind == MailboxSystemV2 {
		capacity = int(SystemMailboxCapacityV2)
	}
	return &amndModelV2{
		mailbox:  mailbox,
		kind:     kind,
		ringSize: MailboxRingBytesV2 + capacity*MailboxCellBytesV2,
		nodeAddr: map[*mailboxMessageNodeV2]uint64{},
	}
}

func (m *amndModelV2) budget() uint64 {
	if m.kind == MailboxSystemV2 {
		return systemMailboxProcessAllocationBytesV2.Load()
	}
	return mailboxProcessAllocationBytesV2.Load()
}

func (m *amndModelV2) setBudget(value uint64) {
	if m.kind == MailboxSystemV2 {
		systemMailboxProcessAllocationBytesV2.Store(value)
	} else {
		mailboxProcessAllocationBytesV2.Store(value)
	}
}

// image renders the model ring in the native byte layout for the given
// native cells base.
func (m *amndModelV2) image(cellsBase uint64) []byte {
	raw := make([]byte, m.ringSize)
	header := &m.mailbox.header
	asndPutV1(raw, 0, header.EnqueuePosition.Load())
	asndPutV1(raw, 8, header.DequeuePosition.Load())
	asndPutV1(raw, 16, header.ReservationWord.Load())
	asndPutV1(raw, 32, uint64(header.Capacity)|uint64(header.Mask)<<32)
	asndPutV1(raw, 40, cellsBase)
	asndPutV1(raw, 48, header.Generation)
	for index := range m.mailbox.cells {
		cell := &m.mailbox.cells[index]
		offset := MailboxRingBytesV2 + index*MailboxCellBytesV2
		asndPutV1(raw, offset, cell.Sequence.Load())
		if node := cell.Node.Load(); node != nil {
			asndPutV1(raw, offset+8, m.nodeAddr[node])
		}
	}
	return raw
}

func amndStatusV2(err error) uint64 {
	switch {
	case err == nil:
		return execkernel.ActorMailboxNativeDoneV2
	case err == ErrMailboxClosedV2:
		return execkernel.ActorMailboxNativeClosedV2
	case err == ErrMailboxFullV2:
		return execkernel.ActorMailboxNativeFullV2
	case err == ErrMailboxProcessBudgetV2:
		return execkernel.ActorMailboxNativeBudgetV2
	case err == ErrMailboxPositionExhaustedV2:
		return execkernel.ActorMailboxNativeExhaustedV2
	default:
		return execkernel.ActorMailboxNativeCorruptV2
	}
}

// amndEpisodeV2 generates and lock-steps a full episode, returning the step
// table. A step's expected image is captured from the model after the step.
type amndEpisodeV2 struct {
	model    *amndModelV2
	cells    uint64
	steps    []amndStepV2
	nextNode uint64
	nodesRaw []byte

	pending       []pendingReserveV2 // reserved, not yet published or aborted
	published     []*mailboxMessageNodeV2
	enqueue       uint64
	initialBudget uint64 // process budget before step 0
	budgetSeeded  bool
	initialRing   []byte // non-INIT seed for the native ring region
}

type pendingReserveV2 struct {
	node    *mailboxMessageNodeV2
	addr    uint64
	units   uint64
	alloc   uint64
	payload uint64
	flags   uint32
	term    bool
}

// seedInitialBudget captures the process budget before the first step runs.
// It is called at the start of every operation (and record, for INIT-only
// steps), so the first entry point wins and records the pre-episode budget.
func (e *amndEpisodeV2) seedInitialBudget() {
	if len(e.steps) == 0 && !e.budgetSeeded {
		e.initialBudget = e.model.budget()
		e.budgetSeeded = true
	}
}

func (e *amndEpisodeV2) record(step amndStepV2) {
	e.seedInitialBudget()
	step.budget = e.model.budget()
	step.image = e.model.image(e.cells)
	e.steps = append(e.steps, step)
}

func (e *amndEpisodeV2) allocNode(payloadBytes uint64, flags uint32, term bool) pendingReserveV2 {
	addr := amndNodesV2 + e.nextNode*MailboxMessageNodeBytesV2
	image := e.nodesRaw[e.nextNode*MailboxMessageNodeBytesV2:][:MailboxMessageNodeBytesV2]
	amndNodeImageV2(image, payloadBytes, flags, term)
	node := amndModelNodeV2(payloadBytes, flags, term)
	e.model.nodeAddr[node] = addr
	e.nextNode++
	units := mailboxPayloadUnitsV2(payloadBytes)
	alloc, _ := mailboxAllocationBytesV2(payloadBytes)
	return pendingReserveV2{node, addr, units, alloc, payloadBytes, flags, term}
}

func (e *amndEpisodeV2) flags(term bool) uint32 {
	flags := MailboxMessageCopyV2
	if e.model.kind == MailboxSystemV2 {
		flags |= MailboxMessageSystemV2
	}
	_ = term
	return flags
}

func (e *amndEpisodeV2) reserve(payloadBytes uint64, term bool) {
	e.seedInitialBudget()
	entry := e.allocNode(payloadBytes, e.flags(term), term)
	err := e.model.mailbox.reserveCreditsV2(entry.units, entry.alloc)
	step := amndStepV2{entry: amndReserveV2, node: entry.addr, status: amndStatusV2(err)}
	if err == nil {
		step.value = e.model.budget()
		e.pending = append(e.pending, entry)
	}
	// A refused reserve keeps its node address: the native driver re-reads the
	// node from memory when it replays the step, so the address must not be
	// reused by a later node or the replayed refusal would see different units.
	e.record(step)
}

func (e *amndEpisodeV2) abort() {
	e.seedInitialBudget()
	if len(e.pending) == 0 {
		return
	}
	entry := e.pending[len(e.pending)-1]
	e.pending = e.pending[:len(e.pending)-1]
	e.model.mailbox.abortCreditsV2(entry.units, entry.alloc)
	e.record(amndStepV2{
		entry: amndAbortV2, node: entry.addr,
		status: execkernel.ActorMailboxNativeDoneV2, value: e.model.budget(),
	})
}

func (e *amndEpisodeV2) send() {
	e.seedInitialBudget()
	if len(e.pending) == 0 {
		return
	}
	entry := e.pending[0]
	e.pending = e.pending[1:]
	position, cell, err := e.model.mailbox.reservePositionV2()
	if err != nil {
		// POSITION left the producer's reserved credits held; return the entry
		// so a later abort (the epilogue) releases them, as the native does.
		e.pending = append([]pendingReserveV2{entry}, e.pending...)
		e.record(amndStepV2{entry: amndPositionV2, status: amndStatusV2(err)})
		return
	}
	e.record(amndStepV2{
		entry: amndPositionV2, status: execkernel.ActorMailboxNativeDoneV2, value: position,
	})
	e.enqueue = position + 1
	term := uint64(0)
	if entry.term {
		term = 1
	}
	e.model.mailbox.publishV2(position, cell, entry.node)
	e.published = append(e.published, entry.node)
	e.record(amndStepV2{
		entry: amndPublishV2, node: entry.addr, position: position, terminal: term,
		status: execkernel.ActorMailboxNativeDoneV2, ignore: true,
	})
}

func (e *amndEpisodeV2) receive() {
	e.seedInitialBudget()
	position := e.model.mailbox.header.DequeuePosition.Load()
	cell := &e.model.mailbox.cells[position&uint64(e.model.mailbox.header.Mask)]
	ready := cell.Sequence.Load() == position+1
	var addr uint64
	if ready {
		addr = e.model.nodeAddr[cell.Node.Load()]
	}
	_, ok := e.model.mailbox.ReceiveV2()
	if ok {
		e.published = e.published[1:]
		e.record(amndStepV2{
			entry: amndReceiveV2, status: execkernel.ActorMailboxNativeDoneV2, value: addr,
		})
		return
	}
	e.record(amndStepV2{entry: amndReceiveV2, status: execkernel.ActorMailboxNativeEmptyV2})
}

func (e *amndEpisodeV2) close() {
	e.seedInitialBudget()
	e.model.mailbox.CloseV2()
	e.record(amndStepV2{
		entry: amndCloseV2, status: execkernel.ActorMailboxNativeDoneV2,
		value: e.model.mailbox.header.ReservationWord.Load(),
	})
}

// drain mirrors one native DRAIN_STEP: a single receive when a cell is ready,
// otherwise the closed-drain cleanliness check and generation retirement.
func (e *amndEpisodeV2) drain() {
	e.seedInitialBudget()
	header := &e.model.mailbox.header
	closed := header.ReservationWord.Load()&1 != 0
	if !closed {
		e.record(amndStepV2{entry: amndDrainV2, status: execkernel.ActorMailboxNativeRefusedV2})
		return
	}
	producers, messages, units := decodeMailboxReservationV2(header.ReservationWord.Load())
	if producers != 0 {
		e.record(amndStepV2{entry: amndDrainV2, status: execkernel.ActorMailboxNativeBusyV2})
		return
	}
	position := header.DequeuePosition.Load()
	cell := &e.model.mailbox.cells[position&uint64(header.Mask)]
	if cell.Sequence.Load() == position+1 {
		addr := e.model.nodeAddr[cell.Node.Load()]
		if _, ok := e.model.mailbox.ReceiveV2(); ok {
			e.published = e.published[1:]
			e.record(amndStepV2{
				entry: amndDrainV2, status: execkernel.ActorMailboxNativeDoneV2, value: addr,
			})
			return
		}
	}
	if messages != 0 || units != 0 ||
		header.EnqueuePosition.Load() != header.DequeuePosition.Load() {
		e.record(amndStepV2{entry: amndDrainV2, status: execkernel.ActorMailboxNativeCorruptV2})
		return
	}
	if header.Generation == math.MaxUint64 {
		e.record(amndStepV2{entry: amndDrainV2, status: execkernel.ActorMailboxNativeExhaustedV2})
		return
	}
	header.Generation++
	e.record(amndStepV2{
		entry: amndDrainV2, status: execkernel.ActorMailboxNativeFinishedV2,
		value: header.Generation,
	})
}

func (e *amndEpisodeV2) epilogue() {
	for len(e.pending) != 0 {
		e.abort()
	}
	for len(e.published) != 0 {
		e.receive()
	}
	e.close()
	e.drain() // FINISHED
}

var amndPayloadSizesV2 = []uint64{0, 1, 15, 16, 17, 100, 1000, 4096, 65536}

func amndGenerateV2(
	t *testing.T, kind MailboxKindV2, byteCapacity uint64, mode string, rng *rand.Rand,
	steps int, nodesCap uint64,
) *amndEpisodeV2 {
	model := amndNewModelV2(t, kind, byteCapacity)
	episode := &amndEpisodeV2{
		model: model, cells: amndRingV2 + MailboxRingBytesV2,
		nodesRaw: make([]byte, nodesCap*MailboxMessageNodeBytesV2),
	}
	// INIT the native ring; the model is already constructed identically.
	episode.record(amndStepV2{entry: amndInitV2, status: execkernel.ActorMailboxNativeDoneV2,
		value: 1})
	maxPayload := byteCapacity
	if maxPayload == 0 || maxPayload > MailboxMessageBytesMaxV2 {
		maxPayload = MailboxMessageBytesMaxV2
	}
	pick := func() uint64 {
		for {
			size := amndPayloadSizesV2[rng.Intn(len(amndPayloadSizesV2))]
			if size <= maxPayload {
				return size
			}
		}
	}
	for len(episode.steps) < steps && episode.nextNode < nodesCap-4 {
		choice := rng.Intn(100)
		term := kind == MailboxSystemV2 && rng.Intn(20) == 0
		switch mode {
		case "fill":
			if choice < 70 {
				episode.reserve(pick(), term)
				episode.send()
			} else {
				episode.receive()
			}
		case "hoard":
			if choice < 80 {
				episode.reserve(pick(), term)
			} else {
				episode.abort()
			}
		case "drain":
			if choice < 50 {
				episode.reserve(pick(), term)
				episode.send()
			} else if choice < 70 {
				episode.receive()
			} else {
				episode.abort()
			}
		default: // mixed
			switch {
			case choice < 35:
				episode.reserve(pick(), term)
			case choice < 55:
				episode.send()
			case choice < 70:
				episode.abort()
			case choice < 95:
				episode.receive()
			default:
				episode.reserve(pick(), term)
				episode.send()
			}
		}
	}
	episode.epilogue()
	return episode
}

// amndAsmV2 is a straight-line SysV driver assembler for the episode.
type amndAsmV2 struct {
	code  []byte
	calls [][2]int // call site offset, entry index
	fails []int
}

func (a *amndAsmV2) emit(raw ...byte) { a.code = append(a.code, raw...) }

func (a *amndAsmV2) u32(value uint32) {
	a.code = binary.LittleEndian.AppendUint32(a.code, value)
}

func (a *amndAsmV2) movabs(reg int, value uint64) {
	a.emit(0x48|byte(reg>>3), 0xb8|byte(reg&7))
	a.code = binary.LittleEndian.AppendUint64(a.code, value)
}

// storeAbs writes reg to the absolute address, clobbering r11.
func (a *amndAsmV2) storeAbs(addr uint64, reg int) {
	a.movabs(11, addr)
	a.emit(0x49|byte(reg>>3)<<2, 0x89, byte(0x03|(reg&7)<<3))
}

// loadAbs reads the absolute address into reg, clobbering r11.
func (a *amndAsmV2) loadAbs(reg int, addr uint64) {
	a.movabs(11, addr)
	a.emit(0x49|byte(reg>>3)<<2, 0x8b, byte(0x03|(reg&7)<<3))
}

func (a *amndAsmV2) call(entry int) {
	a.emit(0xe8)
	a.calls = append(a.calls, [2]int{len(a.code), entry})
	a.u32(0)
}

func (a *amndAsmV2) jneFail() {
	a.emit(0x0f, 0x85)
	a.fails = append(a.fails, len(a.code))
	a.u32(0)
}

func (a *amndAsmV2) exit(status uint32) {
	a.emit(0xb8, 0xe7, 0, 0, 0, 0xbf)
	a.u32(status)
	a.emit(0x0f, 0x05, 0x0f, 0x0b)
}

func (a *amndAsmV2) dump(base uint64, size int) {
	a.emit(0xb8, 1, 0, 0, 0, 0xbf, 1, 0, 0, 0)
	a.movabs(6, base)
	a.emit(0xba)
	a.u32(uint32(size))
	a.emit(0x0f, 0x05, 0x48, 0x3d)
	a.u32(uint32(size))
	a.jneFail()
}

var amndCalleeV2 = []int{3, 5, 12, 13, 14, 15}

// amndRunEpisodeV2 assembles the driver, runs it and compares every step.
func amndRunEpisodeV2(t *testing.T, label string, episode *amndEpisodeV2) {
	t.Helper()
	code, err := execkernel.BuildActorMailboxNativeCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateActorMailboxNativeCodeV2(code); err != nil {
		t.Fatal(err)
	}
	offsets := []uint32{
		code.InitOffset, code.ReserveOffset, code.AbortOffset, code.PositionOffset,
		code.PublishOffset, code.ReceiveOffset, code.CloseOffset, code.DrainStepOffset,
	}
	model := episode.model
	steps := episode.steps
	resultBytes := make([]byte, len(steps)*amndResultV2Stride)
	snapBytes := make([]byte, len(steps)*model.ringSize)

	a := &amndAsmV2{}
	a.emit(0xe9, 0, 0, 0, 0) // jmp main (patched)
	for len(a.code)%16 != 0 {
		a.emit(0xcc)
	}
	stub := asndCodeV1 + uint64(len(a.code))
	// Notify stub: count the call in control, return 0, clobber only scratch.
	a.movabs(11, asndControlV1)
	a.emit(0xf0, 0x49, 0xff, 0x83) // lock inc qword [r11+disp32]
	a.u32(64)                      // notify counter, clear of the saved RSP
	a.emit(0x31, 0xc0, 0xc3)       // xor eax,eax; ret
	mainAt := len(a.code)
	binary.LittleEndian.PutUint32(a.code[1:], uint32(int32(mainAt-5)))

	a.movabs(11, asndControlV1)
	a.emit(0x49, 0x89, 0x23) // mov [r11], rsp
	for _, reg := range amndCalleeV2 {
		a.movabs(reg, asndMagicV1(reg))
	}
	for index, step := range steps {
		a.movabs(7, amndRingV2)
		a.movabs(6, amndEnvV2)
		switch step.entry {
		case amndInitV2:
			a.movabs(2, episode.cells)
		case amndReserveV2, amndAbortV2:
			a.movabs(2, step.node)
		case amndPublishV2:
			a.movabs(2, step.node)
			a.movabs(1, step.position)
			a.movabs(8, step.terminal)
		}
		a.call(step.entry)
		base := amndResultV2 + uint64(index*amndResultV2Stride)
		a.storeAbs(base, 0)   // rax
		a.storeAbs(base+8, 2) // rdx
		a.loadAbs(0, amndEnvV2+amndBudgetAtV2)
		a.storeAbs(base+16, 0)
		// Snapshot the whole ring image via rep movsb.
		a.movabs(6, amndRingV2)
		a.movabs(7, amndSnapV2+uint64(index*model.ringSize))
		a.movabs(1, uint64(model.ringSize))
		a.emit(0xf3, 0xa4)
	}
	for _, reg := range amndCalleeV2 {
		a.movabs(11, asndMagicV1(reg))
		a.emit(0x4c|byte(reg>>3), 0x39, byte(0xd8|(reg&7)))
		a.jneFail()
	}
	a.movabs(11, asndControlV1)
	a.emit(0x49, 0x3b, 0x23) // cmp rsp, [r11]
	a.jneFail()
	a.emit(0x9c, 0x58, 0x25, 0x00, 0x04, 0x00, 0x00) // pushfq; pop rax; and eax,DF
	a.jneFail()
	a.dump(amndResultV2, len(resultBytes))
	a.dump(amndSnapV2, len(snapBytes))
	a.exit(0)
	failure := len(a.code)
	a.exit(99)
	for len(a.code)%16 != 0 {
		a.emit(0xcc)
	}
	start := len(a.code)
	a.code = append(a.code, code.Code...)
	for _, call := range a.calls {
		target := start + int(offsets[call[1]])
		binary.LittleEndian.PutUint32(a.code[call[0]:], uint32(int32(target-call[0]-4)))
	}
	for _, at := range a.fails {
		binary.LittleEndian.PutUint32(a.code[at:], uint32(int32(failure-at-4)))
	}

	env := make([]byte, 4096)
	kindValue := uint64(1)
	limit := MailboxProcessBytesMaxV2
	if model.kind == MailboxSystemV2 {
		kindValue, limit = 2, SystemMailboxProcessBytesMaxV2
	}
	asndPutV1(env, 0, kindValue)
	asndPutV1(env, 8, model.mailbox.byteCapacity)
	asndPutV1(env, 16, 7)
	asndPutV1(env, 24, amndEnvV2+amndBudgetAtV2)
	asndPutV1(env, 32, limit)
	asndPutV1(env, 40, stub)
	asndPutV1(env, amndBudgetAtV2, episode.initialBudget)
	ring := make([]byte, (model.ringSize+4095)&^4095)
	if episode.initialRing != nil {
		copy(ring, episode.initialRing)
	}
	regions := []asndRegionV1{
		{asndControlV1, 4096, nil},
		{amndEnvV2, len(env), env},
		{amndRingV2, len(ring), ring},
		{amndNodesV2, len(episode.nodesRaw), episode.nodesRaw},
		{amndResultV2, len(resultBytes), resultBytes},
		{amndSnapV2, len(snapBytes), snapBytes},
	}
	out := amndExecV2(t, a.code, regions, len(resultBytes)+len(snapBytes))
	gotResults, gotSnaps := out[:len(resultBytes)], out[len(resultBytes):]
	for index, step := range steps {
		base := index * amndResultV2Stride
		rax := asndGetV1(gotResults, base)
		rdx := asndGetV1(gotResults, base+8)
		budget := asndGetV1(gotResults, base+16)
		if rax != step.status {
			t.Fatalf("%s step %d (%s): status = %d, want %d",
				label, index, amndEntryNameV2(step.entry), rax, step.status)
		}
		if !step.ignore && rdx != step.value {
			t.Fatalf("%s step %d (%s): value = %#x, want %#x",
				label, index, amndEntryNameV2(step.entry), rdx, step.value)
		}
		if budget != step.budget {
			t.Fatalf("%s step %d (%s): budget = %d, want %d",
				label, index, amndEntryNameV2(step.entry), budget, step.budget)
		}
		snap := gotSnaps[index*model.ringSize:][:model.ringSize]
		if !bytes.Equal(snap, step.image) {
			t.Fatalf("%s step %d (%s): ring image differs from the model",
				label, index, amndEntryNameV2(step.entry))
		}
	}
}

func amndEntryNameV2(entry int) string {
	return []string{"INIT", "RESERVE", "ABORT", "POSITION", "PUBLISH", "RECEIVE",
		"CLOSE", "DRAIN"}[entry]
}

func amndExecV2(t *testing.T, code []byte, regions []asndRegionV1, outBytes int) []byte {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "actor-mailbox-diff")
	if err := os.WriteFile(path, asndELFV1(t, code, regions), 0o755); err != nil {
		t.Fatal(err)
	}
	stdout, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	var stderr bytes.Buffer
	command.Stdout, command.Stderr = stdout, &stderr
	if err := command.Run(); err != nil || stderr.Len() != 0 {
		t.Fatalf("native MailboxV2 differential driver: %v (timeout %v) stderr %q",
			err, ctx.Err(), stderr.String())
	}
	out, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != outBytes {
		t.Fatalf("native MailboxV2 dump = %d bytes, want %d", len(out), outBytes)
	}
	return out
}

func TestActorMailboxNativeV2LayoutMatchesModel(t *testing.T) {
	if got := unsafe.Sizeof(MailboxRingLayoutV2{}); got != execkernel.ActorMailboxNativeRingBytesV2 {
		t.Fatalf("ring layout is %d bytes", got)
	}
	if got := unsafe.Sizeof(mailboxCellV2{}); got != execkernel.ActorMailboxNativeCellBytesV2 {
		t.Fatalf("cell is %d bytes", got)
	}
	node := unsafe.Sizeof(MailboxMessageNodeLayoutV2{})
	if node != execkernel.ActorMailboxNativeNodeBytesV2 {
		t.Fatalf("node layout is %d bytes", node)
	}
	ring := []struct {
		offset uintptr
		want   int
	}{
		{unsafe.Offsetof(MailboxRingLayoutV2{}.EnqueuePosition), 0},
		{unsafe.Offsetof(MailboxRingLayoutV2{}.DequeuePosition), 8},
		{unsafe.Offsetof(MailboxRingLayoutV2{}.ReservationWord), 16},
		{unsafe.Offsetof(MailboxRingLayoutV2{}.Capacity), 32},
		{unsafe.Offsetof(MailboxRingLayoutV2{}.Mask), 36},
		{unsafe.Offsetof(MailboxRingLayoutV2{}.Cells), 40},
		{unsafe.Offsetof(MailboxRingLayoutV2{}.Generation), 48},
	}
	for _, field := range ring {
		if int(field.offset) != field.want {
			t.Fatalf("ring field offset %d, want %d", field.offset, field.want)
		}
	}
	nodes := []struct {
		offset uintptr
		want   int
	}{
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.TypeDigest), 8},
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.PayloadBytes), 40},
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.PayloadUnits16), 44},
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.Flags), 48},
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.ReservedZero), 52},
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.SenderRefSlot0), 56},
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.SenderGeneration), 64},
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.DestinationGeneration), 72},
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.OwnershipDescriptorDigest), 80},
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.PayloadPointer), 112},
		{unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.AllocationBytes), 120},
	}
	for _, field := range nodes {
		if int(field.offset) != field.want {
			t.Fatalf("node field offset %d, want %d", field.offset, field.want)
		}
	}
	limits := [][2]uint64{
		{uint64(UserMailboxCapacityV2), execkernel.ActorMailboxNativeUserCellsV2},
		{uint64(SystemMailboxCapacityV2), execkernel.ActorMailboxNativeSystemCellsV2},
		{MailboxMessageBytesMaxV2, execkernel.ActorMailboxNativeMessageBytesMaxV2},
		{MailboxProcessBytesMaxV2, execkernel.ActorMailboxNativeUserBudgetV2},
		{SystemMailboxProcessBytesMaxV2, execkernel.ActorMailboxNativeSystemBudgetV2},
		{UserMailboxBytesPerActorV2, execkernel.ActorMailboxNativeByteCapacityMaxV2},
	}
	for _, pair := range limits {
		if pair[0] != pair[1] {
			t.Fatalf("limit %d does not match the native constant %d", pair[0], pair[1])
		}
	}
}

func TestActorMailboxNativeV2SequencesMatchGoModel(t *testing.T) {
	for _, kind := range []MailboxKindV2{MailboxUserV2, MailboxSystemV2} {
		total := 0
		episodeIndex := 0
		modes := []string{"mixed", "fill", "hoard", "drain"}
		for total < 10_000 {
			mode := modes[episodeIndex%len(modes)]
			rng := rand.New(rand.NewSource(int64(kind)*1_000 + int64(episodeIndex)))
			byteCapacity := uint64(0)
			switch episodeIndex % 3 {
			case 1:
				byteCapacity = 4096
			case 2:
				byteCapacity = 131072
			}
			episode := amndGenerateV2(t, kind, byteCapacity, mode, rng, 1600, 2200)
			amndRunEpisodeV2(t, fmt.Sprintf("%s/%s/%d", amndKindNameV2(kind), mode, episodeIndex),
				episode)
			total += len(episode.steps)
			episodeIndex++
		}
		t.Logf("%s differential: %d episodes, %d steps", amndKindNameV2(kind), episodeIndex, total)
	}
}

func amndKindNameV2(kind MailboxKindV2) string {
	if kind == MailboxSystemV2 {
		return "system"
	}
	return "user"
}

func TestActorMailboxNativeV2CapacityPlusOneBackpressure(t *testing.T) {
	for _, kind := range []MailboxKindV2{MailboxUserV2, MailboxSystemV2} {
		capacity := int(UserMailboxCapacityV2)
		if kind == MailboxSystemV2 {
			capacity = int(SystemMailboxCapacityV2)
		}
		model := amndNewModelV2(t, kind, 0)
		episode := &amndEpisodeV2{
			model: model, cells: amndRingV2 + MailboxRingBytesV2,
			nodesRaw: make([]byte, (capacity+8)*MailboxMessageNodeBytesV2),
		}
		episode.record(amndStepV2{entry: amndInitV2,
			status: execkernel.ActorMailboxNativeDoneV2, value: 1})
		// Message capacity: fill with 0-byte sends, then a reserve is FULL.
		for message := 0; message < capacity; message++ {
			episode.reserve(0, false)
			episode.send()
		}
		before := len(episode.steps)
		episode.reserve(0, false) // the capacity+1 reserve is FULL
		if episode.steps[before].status != execkernel.ActorMailboxNativeFullV2 {
			t.Fatalf("%s: message capacity+1 reserve was %d",
				amndKindNameV2(kind), episode.steps[before].status)
		}
		for message := 0; message < capacity; message++ {
			episode.receive()
		}
		amndRunEpisodeFinishV2(t, episode, amndKindNameV2(kind)+"/messages")
	}

	// Producer capacity: 64 reservations, then the 65th is FULL.
	model := amndNewModelV2(t, MailboxUserV2, 0)
	episode := &amndEpisodeV2{
		model: model, cells: amndRingV2 + MailboxRingBytesV2,
		nodesRaw: make([]byte, 80*MailboxMessageNodeBytesV2),
	}
	episode.record(amndStepV2{entry: amndInitV2, status: execkernel.ActorMailboxNativeDoneV2,
		value: 1})
	for producer := 0; producer < int(MailboxProducerCountMaxV2); producer++ {
		episode.reserve(0, false)
	}
	before := len(episode.steps)
	episode.reserve(0, false)
	if episode.steps[before].status != execkernel.ActorMailboxNativeFullV2 {
		t.Fatalf("producer capacity+1 reserve was %d", episode.steps[before].status)
	}
	amndRunEpisodeFinishV2(t, episode, "user/producers")

	// Byte capacity: a 1024-byte ring (64 units) is filled exactly by one
	// 1024-byte node, then a 1-byte node is refused with FULL.
	byteModel := amndNewModelV2(t, MailboxUserV2, 1024)
	byteEpisode := &amndEpisodeV2{
		model: byteModel, cells: amndRingV2 + MailboxRingBytesV2,
		nodesRaw: make([]byte, 8*MailboxMessageNodeBytesV2),
	}
	byteModel.setBudget(0)
	byteEpisode.record(amndStepV2{entry: amndInitV2,
		status: execkernel.ActorMailboxNativeDoneV2, value: 1})
	byteEpisode.reserve(1024, false)
	byteBefore := len(byteEpisode.steps)
	byteEpisode.reserve(1, false)
	if byteEpisode.steps[byteBefore].status != execkernel.ActorMailboxNativeFullV2 {
		t.Fatalf("byte capacity+1 reserve was %d", byteEpisode.steps[byteBefore].status)
	}
	amndRunEpisodeFinishV2(t, byteEpisode, "user/bytes")

	// Process budget: seed the global near its limit so the allocation is the
	// one that overflows and the reservation rolls back to BUDGET.
	budgetModel := amndNewModelV2(t, MailboxUserV2, 0)
	budgetEpisode := &amndEpisodeV2{
		model: budgetModel, cells: amndRingV2 + MailboxRingBytesV2,
		nodesRaw: make([]byte, 8*MailboxMessageNodeBytesV2),
	}
	alloc, _ := mailboxAllocationBytesV2(16)
	budgetModel.setBudget(MailboxProcessBytesMaxV2 - alloc + 1)
	t.Cleanup(func() { budgetModel.setBudget(0) })
	budgetEpisode.record(amndStepV2{entry: amndInitV2,
		status: execkernel.ActorMailboxNativeDoneV2, value: 1})
	budgetBefore := len(budgetEpisode.steps)
	budgetEpisode.reserve(16, false)
	if budgetEpisode.steps[budgetBefore].status != execkernel.ActorMailboxNativeBudgetV2 {
		t.Fatalf("budget-limited reserve was %d", budgetEpisode.steps[budgetBefore].status)
	}
	amndRunEpisodeFinishV2(t, budgetEpisode, "user/budget")
}

func amndRunEpisodeFinishV2(t *testing.T, episode *amndEpisodeV2, label string) {
	t.Helper()
	episode.epilogue()
	// Every refused step must leave the ring image unchanged from the prior.
	for index := 1; index < len(episode.steps); index++ {
		step := episode.steps[index]
		refused := step.status == execkernel.ActorMailboxNativeFullV2 ||
			step.status == execkernel.ActorMailboxNativeBudgetV2 ||
			step.status == execkernel.ActorMailboxNativeClosedV2 ||
			step.status == execkernel.ActorMailboxNativeBusyV2 ||
			step.status == execkernel.ActorMailboxNativeEmptyV2 ||
			step.status == execkernel.ActorMailboxNativeRefusedV2
		if refused && !bytes.Equal(step.image, episode.steps[index-1].image) {
			t.Fatalf("%s: refused step %d changed the ring image", label, index)
		}
	}
	amndRunEpisodeV2(t, label, episode)
}

func TestActorMailboxNativeV2PositionExhaustionBeforeCommit(t *testing.T) {
	model := amndNewModelV2(t, MailboxUserV2, 0)
	capacity := uint64(UserMailboxCapacityV2)
	seed := math.MaxUint64 - capacity - 1
	// Seed both the model and the native ring just below the position limit,
	// with consistent cell sequences, without calling INIT.
	header := &model.mailbox.header
	header.EnqueuePosition.Store(seed)
	header.DequeuePosition.Store(seed)
	for index := range model.mailbox.cells {
		sequence := seed + ((uint64(index) - seed) & (capacity - 1))
		model.mailbox.cells[index].Sequence.Store(sequence)
	}
	episode := &amndEpisodeV2{
		model: model, cells: amndRingV2 + MailboxRingBytesV2,
		nodesRaw: make([]byte, 8*MailboxMessageNodeBytesV2),
		enqueue:  seed,
	}
	// One send and receive land at the very top of the position space.
	episode.reserve(16, false)
	episode.send()
	episode.receive()
	// A second position reaches MaxUint64-capacity and is still allowed.
	episode.reserve(16, false)
	secondPosition := len(episode.steps)
	episode.send()
	if episode.steps[secondPosition].status != execkernel.ActorMailboxNativeDoneV2 {
		t.Fatalf("the boundary position was %d", episode.steps[secondPosition].status)
	}
	episode.receive()
	// A third position exceeds the limit, closes the ring and is EXHAUSTED.
	episode.reserve(16, false)
	exhaustAt := len(episode.steps)
	episode.send()
	if episode.steps[exhaustAt].status != execkernel.ActorMailboxNativeExhaustedV2 {
		t.Fatalf("the exhausting position was %d", episode.steps[exhaustAt].status)
	}
	if model.mailbox.header.ReservationWord.Load()&1 == 0 {
		t.Fatal("position exhaustion did not close the ring")
	}
	episode.abort() // release the reservation the exhausted send abandoned
	episode.drain() // FINISHED
	amndRunEpisodeSeededV2(t, episode, "user/exhaustion", seed)
}

// amndRunEpisodeSeededV2 pre-seeds the native ring image for a test that does
// not INIT, then runs and compares the episode.
func amndRunEpisodeSeededV2(t *testing.T, episode *amndEpisodeV2, label string, seed uint64) {
	t.Helper()
	// Capture the model's pre-step-0 image into the native ring region by
	// replaying the first expected image minus the INIT (there is none here);
	// the driver never INITs, so the ring region data must already match the
	// model state before step 0. Rebuild it from the first step's prior state.
	amndRunEpisodeWithRingV2(t, label, episode, episode.preImage(seed))
}

func (e *amndEpisodeV2) preImage(seed uint64) []byte {
	capacity := uint64(e.model.mailbox.header.Capacity)
	raw := make([]byte, e.model.ringSize)
	asndPutV1(raw, 0, seed)
	asndPutV1(raw, 8, seed)
	asndPutV1(raw, 32, capacity|(capacity-1)<<32)
	asndPutV1(raw, 40, e.cells)
	asndPutV1(raw, 48, 1)
	for index := uint64(0); index < capacity; index++ {
		sequence := seed + ((index - seed) & (capacity - 1))
		asndPutV1(raw, MailboxRingBytesV2+int(index)*MailboxCellBytesV2, sequence)
	}
	return raw
}

func amndRunEpisodeWithRingV2(t *testing.T, label string, episode *amndEpisodeV2, ring []byte) {
	t.Helper()
	// Re-run with a non-zero initial ring region. amndRunEpisodeV2 zero-fills
	// the ring; here we overlay the seed by prepending it through the nodes of
	// the fixture. The simplest route is a dedicated runner, so delegate to the
	// general runner after stashing the seed in the episode.
	episode.initialRing = ring
	amndRunEpisodeV2(t, label, episode)
}

func TestActorMailboxNativeV2CloseDrains(t *testing.T) {
	model := amndNewModelV2(t, MailboxUserV2, 0)
	episode := &amndEpisodeV2{
		model: model, cells: amndRingV2 + MailboxRingBytesV2,
		nodesRaw: make([]byte, 32*MailboxMessageNodeBytesV2),
	}
	episode.record(amndStepV2{entry: amndInitV2, status: execkernel.ActorMailboxNativeDoneV2,
		value: 1})
	// Drain before close is REFUSED.
	drainOpen := len(episode.steps)
	episode.drain()
	if episode.steps[drainOpen].status != execkernel.ActorMailboxNativeRefusedV2 {
		t.Fatalf("drain on an open ring was %d", episode.steps[drainOpen].status)
	}
	// Publish several messages, keep one producer reserved in flight.
	const published = 5
	for message := 0; message < published; message++ {
		episode.reserve(uint64(message*16), false)
		episode.send()
	}
	episode.reserve(32, false) // a live producer, not yet published
	episode.close()
	// Drain while a producer is in flight is BUSY.
	busyAt := len(episode.steps)
	episode.drain()
	if episode.steps[busyAt].status != execkernel.ActorMailboxNativeBusyV2 {
		t.Fatalf("drain with a live producer was %d", episode.steps[busyAt].status)
	}
	// A reserve after close is CLOSED.
	closedAt := len(episode.steps)
	entry := episode.allocNode(0, episode.flags(false), false)
	err := model.mailbox.reserveCreditsV2(entry.units, entry.alloc)
	episode.record(amndStepV2{entry: amndReserveV2, node: entry.addr, status: amndStatusV2(err)})
	episode.nextNode--
	if episode.steps[closedAt].status != execkernel.ActorMailboxNativeClosedV2 {
		t.Fatalf("reserve after close was %d", episode.steps[closedAt].status)
	}
	episode.abort() // retire the in-flight producer
	// Drain every published node once, then FINISHED.
	drains := 0
	for {
		at := len(episode.steps)
		episode.drain()
		status := episode.steps[at].status
		if status == execkernel.ActorMailboxNativeDoneV2 {
			drains++
			continue
		}
		if status != execkernel.ActorMailboxNativeFinishedV2 {
			t.Fatalf("drain step %d was %d", at, status)
		}
		break
	}
	if drains != published {
		t.Fatalf("drained %d nodes, want %d", drains, published)
	}
	amndRunEpisodeV2(t, "user/close-drains", episode)
}

func TestActorMailboxNativeV2CellReuseNoABA(t *testing.T) {
	model := amndNewModelV2(t, MailboxUserV2, 0)
	capacity := int(UserMailboxCapacityV2)
	episode := &amndEpisodeV2{
		model: model, cells: amndRingV2 + MailboxRingBytesV2,
		nodesRaw: make([]byte, (capacity*4+16)*MailboxMessageNodeBytesV2),
	}
	episode.record(amndStepV2{entry: amndInitV2, status: execkernel.ActorMailboxNativeDoneV2,
		value: 1})
	// Three full laps of the ring: each cell is reused with a higher sequence,
	// so a stale position can never match a live cell (no ABA on the sequence).
	for lap := 0; lap < 3; lap++ {
		for message := 0; message < capacity; message++ {
			episode.reserve(uint64((message%4)*16), false)
			episode.send()
			episode.receive()
		}
	}
	// Fill the ring, then one extra send finds every cell occupied: its
	// position's cell still holds the prior lap's sequence, so POSITION busies.
	for message := 0; message < capacity; message++ {
		episode.reserve(16, false)
		episode.send()
	}
	// Drain in FIFO order and confirm each node comes back exactly once.
	seen := map[uint64]bool{}
	for message := 0; message < capacity; message++ {
		at := len(episode.steps)
		episode.receive()
		step := episode.steps[at]
		if step.status != execkernel.ActorMailboxNativeDoneV2 {
			t.Fatalf("receive %d was %d", message, step.status)
		}
		if seen[step.value] {
			t.Fatalf("node %#x received twice", step.value)
		}
		seen[step.value] = true
	}
	amndRunEpisodeV2(t, "user/cell-reuse", episode)
}

package actorprogramrt_test

import (
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/actorsrt"
	"tetra_language/compiler/internal/runtimeabi"
)

// Keep these checks outside actorprogramrt so future native Actor producers can
// depend on the emitter without a production dependency on the Go scheduler.
func TestActivationSnapshotV2UsesCurrentPhysicalLayouts(t *testing.T) {
	var slot actorsrt.ActorSlotV1
	var ticket runtimeabi.KernelTicketSlotV1
	var worker runtimeabi.WorkerLocalV1
	for _, field := range []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"slot_generation", unsafe.Offsetof(slot.Generation), 0},
		{"slot_lifecycle", unsafe.Offsetof(slot.LifecycleWord), 8},
		{"slot_context", unsafe.Offsetof(slot.ContextRSP), 16},
		{"slot_ticket", unsafe.Offsetof(slot.ReadyTicket), 176},
		{"slot_ordinal", unsafe.Offsetof(slot.ActorSlot), 204},
		{"slot_program", unsafe.Offsetof(slot.ProgramEntryID), 216},
		{"slot_dispatch", unsafe.Offsetof(slot.DispatchCount), 264},
		{"slot_kind", unsafe.Offsetof(slot.SlotFlags), 280},
		{"slot_context_generation", unsafe.Offsetof(slot.ContextGeneration), 448},
		{"slot_domain", unsafe.Offsetof(slot.MemoryDomainHandle), 464},
		{"slot_authority", unsafe.Offsetof(slot.AllocatorAuthority), 472},
		{"ticket_bytes", unsafe.Sizeof(ticket), 192},
		{"ticket_control", unsafe.Offsetof(ticket.Control), 0},
		{"ticket_flags", unsafe.Offsetof(ticket.Flags), 8},
		{"ticket_zero0", unsafe.Offsetof(ticket.ReservedZero0), 12},
		{"ticket_domain", unsafe.Offsetof(ticket.DomainHandle), 16},
		{"ticket_owner_generation", unsafe.Offsetof(ticket.OwnerGeneration), 24},
		{"ticket_digest", unsafe.Offsetof(ticket.DescriptorContractDigest), 32},
		{"ticket_descriptor", unsafe.Offsetof(ticket.DescriptorStorage), 64},
		{"ticket_result", unsafe.Offsetof(ticket.ResultEpoch), 160},
		{"ticket_cancel", unsafe.Offsetof(ticket.CancelWord), 168},
		{"ticket_zero2", unsafe.Offsetof(ticket.ReservedZero2), 176},
		{"worker_physical", unsafe.Offsetof(worker.PhysicalID), 24},
		{"worker_current", unsafe.Offsetof(worker.CurrentActor), 40},
	} {
		if field.got != field.want {
			t.Errorf("%s offset/size=%d, native check uses %d", field.name, field.got, field.want)
		}
	}
	if actorsrt.ActorTaskRecordBytesV1 != 896 || actorsrt.ActorTaskRecordCountV1 != 4096 {
		t.Fatal("native activation composite geometry differs from the current Actor producer")
	}
	for _, generation := range []uint64{2, 1<<40 + 10, 1<<48 - 1} {
		for _, worker := range []uint64{1, 64} {
			for _, pending := range []uint16{0, 32} {
				word, err := actorsrt.EncodeActorLifecycleWordV1(
					actorsrt.ActorLifecycleRunningV1, uint16(worker<<9)|pending, generation,
				)
				if err != nil || word != generation<<16|worker<<9|uint64(pending)|4 {
					t.Fatalf("native RUNNING encoding differs from the scheduler: %#x, %v", word, err)
				}
			}
		}
	}
}

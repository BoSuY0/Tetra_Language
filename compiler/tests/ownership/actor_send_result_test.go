package compiler_test

import (
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/actorsrt"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/testkit"
)

func TestActorSendResultOwnsExactlyOneMessageOnEveryOutcome(t *testing.T) {
	program, err := compiler.Parse([]byte(`
struct Message:
    value: Int

func inspect(result: SendResult<Message>) -> Int:
    return 0

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	resultType := checked.Types["SendResult<Message>"]
	if resultType == nil || !resultType.CompilerOwned || !resultType.OwnerReturnSum {
		t.Fatalf("SendResult<Message> ownership = %#v", resultType)
	}
	if payloads := resultType.CaseMap["not_sent"].PayloadTypes; len(payloads) != 3 ||
		payloads[0] != "SendFailure" || payloads[1] != "i32" || payloads[2] != "Message" {
		t.Fatalf("SendResult.not_sent payloads = %#v", payloads)
	}
	if payloads := resultType.CaseMap["delivery_indeterminate"].PayloadTypes; len(payloads) != 1 ||
		payloads[0] != "Message" {
		t.Fatalf("SendResult.delivery_indeterminate payloads = %#v", payloads)
	}
	for _, row := range []string{
		"SendStatusV1|SENT=0|MAILBOX_FULL=1|MESSAGE_TOO_LARGE=2|TARGET_EXITED=3",
		"flags|send_HAS_RETURNED=1",
	} {
		if !strings.Contains(physicalabi.ActorLanguagePhysicalABIPreimageV1, row) {
			t.Fatalf("physical Actor send ABI lacks %q", row)
		}
	}
}

func TestActorSendResultIsAvailableInsideANamedModule(t *testing.T) {
	testkit.RequireFileSemanticCheckOK(t, `
module app.actor_probe

struct Message:
    value: Int

func inspect(result: SendResult<Message>) -> Int:
    return 0

func main() -> Int:
    return 0
`)
}

func TestActorSendResultReturnsTheByteIdenticalRuntimeOwnerOnBackpressure(t *testing.T) {
	slot := &actorsrt.ActorSlotV1{
		Generation:         11,
		MemoryDomainHandle: 0x101,
		AllocatorAuthority: 0x202,
	}
	lifecycle, err := actorsrt.EncodeActorLifecycleWordV1(
		actorsrt.ActorLifecycleRunningV1,
		1<<9,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	slot.LifecycleWord.Store(lifecycle)
	idle, err := actorsrt.EncodeActorWaiterWordV1(
		actorsrt.ActorWaitIdleV1,
		actorsrt.ActorWaitNoneV1,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	slot.WaiterWord.Store(idle)
	target := actorsrt.MailboxTargetV2{
		Slot:               slot,
		Generation:         slot.Generation,
		MemoryDomainHandle: slot.MemoryDomainHandle,
		AllocatorAuthority: slot.AllocatorAuthority,
	}
	registry := [32]byte{1}
	mailbox, err := actorsrt.NewMailboxV2(actorsrt.MailboxConfigV2{
		Kind:           actorsrt.MailboxUserV2,
		Target:         target,
		RegistryDigest: registry,
	})
	if err != nil {
		t.Fatal(err)
	}
	copyDescriptor := actorsrt.MailboxDescriptorV2{
		RegistryDigest:            registry,
		TypeDigest:                [32]byte{2},
		OwnershipDescriptorDigest: [32]byte{3},
		SenderRefSlot0:            0x100000001,
		SenderGeneration:          13,
		TransferMode:              actorsrt.MailboxTransferCopyV2,
	}
	for index := uint32(0); index < actorsrt.UserMailboxCapacityV2; index++ {
		if status := mailbox.SendCopyV2(
			target,
			copyDescriptor,
			[]byte{byte(index)},
		); status != actorsrt.SendStatusSentV1 {
			t.Fatalf("fill status at %d = %d", index, status)
		}
	}
	owner := actorsrt.NewMailboxPayloadOwnerV2([]byte("same-owner"))
	moveDescriptor := copyDescriptor
	moveDescriptor.TransferMode = actorsrt.MailboxTransferMoveV2
	result := mailbox.SendMoveV2(target, moveDescriptor, owner)
	if result.Status != actorsrt.SendStatusMailboxFullV1 || result.Returned != owner ||
		result.Returned.ConsumedV2() {
		t.Fatalf("backpressure result = %#v", result)
	}
	if payload, ok := result.Returned.BytesV2(); !ok || string(payload) != "same-owner" {
		t.Fatalf("returned owner bytes = %q, %v", payload, ok)
	}
	mailbox.CloseV2()
	if err := mailbox.DrainClosedV2(nil); err != nil {
		t.Fatal(err)
	}
}

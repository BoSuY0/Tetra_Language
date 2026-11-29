package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
)

func TestActorStateNativeV2ClosedConstructor(t *testing.T) {
	first, err := BuildActorStateNativeCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildActorStateNativeCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Code, second.Code) || first.PublishOffset != second.PublishOffset ||
		first.DropOffset != second.DropOffset {
		t.Fatal("Actor state native constructor is not deterministic")
	}
	sum := sha256.Sum256(first.Code)
	if got := hex.EncodeToString(sum[:]); got != ActorStateNativeCodeSHA256V2 {
		t.Fatalf("Actor state native Code digest = %s, pinned %s", got,
			ActorStateNativeCodeSHA256V2)
	}
	if err := ValidateActorStateNativeCodeV2(first); err != nil {
		t.Fatal(err)
	}
	offsets := []uint32{
		first.PublishOffset, first.BorrowOffset, first.InoutOffset, first.DropOffset,
		first.CompositeOffset, first.SHA256Offset,
	}
	for index, offset := range offsets {
		if offset%16 != 0 || int(offset) >= len(first.Code) ||
			(index > 0 && offset <= offsets[index-1]) {
			t.Fatalf("Actor state native offset %d = %d is not ordered and aligned",
				index, offset)
		}
	}
	if first.PublishOffset != 0 {
		t.Fatalf("PUBLISH offset = %d", first.PublishOffset)
	}
	composite, err := BuildKernelActorCompositeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	embedded := first.Code[first.CompositeOffset:]
	if !bytes.HasPrefix(embedded, composite.Code) {
		t.Fatal("Actor state native Code does not embed the composite Code unchanged")
	}
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(first.Code[first.SHA256Offset:], sha) {
		t.Fatal("Actor state native Code does not embed the owned SHA-256 Code unchanged")
	}
	for index := 0; index < len(first.Code); index += 97 {
		mutated := first
		mutated.Code = append([]byte(nil), first.Code...)
		mutated.Code[index] ^= 0x01
		if ValidateActorStateNativeCodeV2(mutated) == nil {
			t.Fatalf("mutated byte %d was admitted", index)
		}
	}
	short := first
	short.Code = first.Code[:len(first.Code)-1]
	if ValidateActorStateNativeCodeV2(short) == nil {
		t.Fatal("truncated Code was admitted")
	}
	moves := []func(*ActorStateNativeCodeV2){
		func(code *ActorStateNativeCodeV2) { code.PublishOffset += 16 },
		func(code *ActorStateNativeCodeV2) { code.BorrowOffset += 16 },
		func(code *ActorStateNativeCodeV2) { code.InoutOffset -= 16 },
		func(code *ActorStateNativeCodeV2) { code.DropOffset += 1 },
		func(code *ActorStateNativeCodeV2) { code.CompositeOffset += 16 },
		func(code *ActorStateNativeCodeV2) { code.SHA256Offset -= 16 },
		func(code *ActorStateNativeCodeV2) {
			code.BorrowOffset, code.InoutOffset = code.InoutOffset, code.BorrowOffset
		},
	}
	for index, move := range moves {
		moved := first
		moved.Code = append([]byte(nil), first.Code...)
		move(&moved)
		if ValidateActorStateNativeCodeV2(moved) == nil {
			t.Fatalf("moved entry %d was admitted", index)
		}
	}
}

func TestActorStateNativeV2StubAndBlockGeometry(t *testing.T) {
	if ActorStateNativeStubCountV2 != 13 ||
		ActorStateNativeEnvStubsV2+8*ActorStateNativeStubCountV2 != ActorStateNativeEnvBytesV2 {
		t.Fatal("Actor state native stub table geometry changed")
	}
	if ActorStateNativePublishHandleV2+ActorStateNativeHandleSizeV2 !=
		ActorStateNativePublishBytesV2 ||
		ActorStateNativePublishAllocationV2+40 != ActorStateNativePublishHandleV2 ||
		ActorStateNativeHandleDigestV2+32 != ActorStateNativeHandleMoveCountV2 {
		t.Fatal("Actor state native operation block geometry changed")
	}
	if snOwnerDomainV2 != "tetra.actor.actor-owned-region.v1\x00" ||
		snCallABIV2 != "tetra.actor.state-call-abi.v2\x00" {
		t.Fatal("Actor state native digest domains changed")
	}
}

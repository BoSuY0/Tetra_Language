package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestKernelMemrtRemoteRouteLayoutV1(t *testing.T) {
	if MemrtRemoteRouteCountV1 != 16_384 ||
		MemrtRemoteRouteBytesV1 != 64 ||
		MemrtRemoteRouteTableBytesV1 != 1_048_576 ||
		MemrtRemoteShardBytesV1 != 1_024 ||
		MemrtRemoteShardTableBytesV1 != 16_777_216 ||
		MemrtRemoteArenaBytesV1 != 17_825_792 ||
		MemrtRemoteLaneCountV1 != 9 || MemrtRemoteLaneBytesV1 != 64 {
		t.Fatal("remote-route constants do not match the active layout")
	}
	projection := MemrtRemoteRouteLayoutProjectionV1()
	digest := sha256.Sum256(projection)
	if got := hex.EncodeToString(digest[:]); got != MemoryRuntimeRemoteRouteLayoutDigestV1Hex {
		t.Fatalf("remote-route projection digest = %s", got)
	}
	if err := ValidateMemrtRemoteRouteLayoutProjectionV1(projection); err != nil {
		t.Fatalf("ValidateMemrtRemoteRouteLayoutProjectionV1: %v", err)
	}
	mutated := append([]byte(nil), projection...)
	mutated[len(mutated)/2] ^= 1
	if err := ValidateMemrtRemoteRouteLayoutProjectionV1(mutated); err == nil {
		t.Fatal("remote-route projection accepted a mutated byte")
	}
}

func TestKernelMemrtPublisherLeaseTransitionsV1(t *testing.T) {
	word, ok := EncodeMemrtRemoteRouteWordV1(MemrtRemoteRouteOpenV1, 62, 7)
	if !ok {
		t.Fatal("failed to encode an OPEN route")
	}
	acquired, status := AcquireMemrtRemotePublisherLeaseV1(word, 23, 17, true)
	if status != MemoryRuntimeV2StatusOK {
		t.Fatalf("publisher acquire = %d", status)
	}
	state, publishers, generation, ok := DecodeMemrtRemoteRouteWordV1(acquired)
	if !ok || state != MemrtRemoteRouteOpenV1 || publishers != 63 || generation != 7 {
		t.Fatalf("publisher acquire word = (%d,%d,%d,%v)", state, publishers, generation, ok)
	}
	_, fullStatus := AcquireMemrtRemotePublisherLeaseV1(acquired, 23, 17, true)
	if fullStatus != MemoryRuntimeV2StatusBusy {
		t.Fatalf("publisher acquire at 63 = %d", fullStatus)
	}
	_, ownerStatus := AcquireMemrtRemotePublisherLeaseV1(word, 17, 17, true)
	if ownerStatus != MemoryRuntimeV2StatusInvalidArgument {
		t.Fatalf("owner publisher acquire = %d", ownerStatus)
	}
	_, nonzeroSlotStatus := AcquireMemrtRemotePublisherLeaseV1(word, 23, 17, false)
	if nonzeroSlotStatus != MemoryRuntimeV2StatusBusy {
		t.Fatalf("nonzero publisher slot acquire = %d", nonzeroSlotStatus)
	}
	released, status := ReleaseMemrtRemotePublisherLeaseV1(acquired)
	if status != MemoryRuntimeV2StatusOK || released != word {
		t.Fatalf("publisher release = (%#x,%d), want (%#x,OK)", released, status, word)
	}
	openZero, _ := EncodeMemrtRemoteRouteWordV1(MemrtRemoteRouteOpenV1, 0, 7)
	closing, status := CloseMemrtRemoteRouteV1(openZero)
	if status != MemoryRuntimeV2StatusOK {
		t.Fatalf("route close = %d", status)
	}
	state, publishers, generation, ok = DecodeMemrtRemoteRouteWordV1(closing)
	if !ok || state != MemrtRemoteRouteClosingV1 || publishers != 0 || generation != 7 {
		t.Fatalf("route close word = (%d,%d,%d,%v)", state, publishers, generation, ok)
	}
}

func TestKernelMemrtRemoteFreeLaneClassificationV1(t *testing.T) {
	const stub = uint64(0x1000)
	if got, ok := ClassifyMemrtRemoteLaneV1(stub, stub, stub, 0, 0, 0); !ok ||
		got != MemrtRemoteLaneEmptyV1 {
		t.Fatalf("empty lane = (%d,%v)", got, ok)
	}
	if _, ok := ClassifyMemrtRemoteLaneV1(stub, stub, stub, 0, 1, 0); ok {
		t.Fatal("empty lane accepted a counted permanent stub")
	}
	if got, ok := ClassifyMemrtRemoteLaneV1(0x2000, 0x3000, stub, 0, 0, 0); !ok ||
		got != MemrtRemoteLaneGapV1 {
		t.Fatalf("gap lane = (%d,%v)", got, ok)
	}
	if got, ok := ClassifyMemrtRemoteLaneV1(0x2000, 0x3000, stub, 0x4000, 1, 17); !ok ||
		got != MemrtRemoteLaneReclaimableV1 {
		t.Fatalf("reclaimable lane = (%d,%v)", got, ok)
	}
}

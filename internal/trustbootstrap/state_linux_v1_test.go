//go:build linux && amd64

package trustbootstrap

import (
	"testing"
)

func TestLocatorRoundTripAndMutationRejection(t *testing.T) {
	locator := Locator{
		Generation:              1,
		ClusterUUID:             mustUUID(t, "497f9751-b5cf-4f4f-b382-fb3df67db90f"),
		PrivacyDomainUUID:       mustUUID(t, "c0ffee00-1234-4abc-8def-001122334455"),
		DeploymentUUID:          mustUUID(t, "11223344-5566-4788-99aa-bbccddeeff00"),
		NodeID:                  1,
		ClusterGenesisJCSSHA256: filled32(1),
		PrivacyGenesisJCSSHA256: filled32(2),
		ClusterOfflineRootKeyID: filled32(3),
		PrivacyOfflineRootKeyID: filled32(4),
	}
	raw, err := EncodeLocator(locator)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 256 {
		t.Fatalf("locator bytes = %d", len(raw))
	}
	if _, err := DecodeLocator(raw); err != nil {
		t.Fatal(err)
	}
	raw[80] ^= 1
	if _, err := DecodeLocator(raw); err == nil {
		t.Fatal("mutated locator was accepted")
	}
}

func TestAnchorStateSelectsMonotonicFloorAndRejectsEquivocation(t *testing.T) {
	slot0 := AnchorState{
		Kind:                    AnchorCluster,
		SlotIndex:               0,
		StateGeneration:         7,
		BootstrapEpoch:          4,
		BootstrapJCSSHA256:      filled32(1),
		BootstrapEnvelopeSHA256: filled32(2),
		PreviousJCSSHA256:       filled32(3),
		DomainBindingSHA256:     filled32(4),
	}
	slot1 := slot0
	slot1.SlotIndex = 1
	slot1.StateGeneration = 8
	file := make([]byte, 4096)
	copy(file[0:2048], mustEncodeSlot(t, slot0))
	copy(file[2048:4096], mustEncodeSlot(t, slot1))
	selected, err := SelectAnchorState(file, AnchorCluster)
	if err != nil {
		t.Fatal(err)
	}
	if selected.StateGeneration != 8 {
		t.Fatalf("generation = %d", selected.StateGeneration)
	}
	slot0.StateGeneration = 8
	copy(file[0:2048], mustEncodeSlot(t, slot0))
	if _, err := SelectAnchorState(file, AnchorCluster); err == nil {
		t.Fatal("same-generation equivocation was accepted")
	}
}

func TestProvisionRecoveryClassificationsAreClosed(t *testing.T) {
	for point := CrashBeforeStateWrite; point <= CrashAfterDirectorySync; point++ {
		result, err := SimulateProvisionTransaction(point)
		if err != nil {
			t.Fatal(err)
		}
		switch result {
		case RecoveryOldValid, RecoveryStateAheadFailClosed, RecoveryNewValid:
		default:
			t.Fatalf("crash point %d produced %q", point, result)
		}
	}
}

func mustUUID(t *testing.T, value string) [16]byte {
	t.Helper()
	result, err := ParseCanonicalUUIDv4(value)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func mustEncodeSlot(t *testing.T, state AnchorState) []byte {
	t.Helper()
	raw, err := EncodeAnchorSlot(state)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

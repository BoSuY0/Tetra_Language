package actorsrt

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"tetra_language/internal/strictjson"
)

func TestActorComponentLayoutContractsCanonicalV1(t *testing.T) {
	for name, raw := range map[string][]byte{
		"actor-shadow-context":    ActorShadowContextLayoutJSONV1(),
		"actor-shadow-lifecycle":  ActorShadowContextLifecycleJSONV1(),
		"actor-task-owned-region": ActorTaskOwnedRegionLayoutJSONV1(),
		"task-join-waiter":        TaskJoinWaiterLayoutJSONV1(),
	} {
		canonical, err := strictjson.Canonicalize(raw)
		if err != nil || !bytes.Equal(raw, canonical) {
			t.Fatalf("%s layout is not canonical JSON: %v", name, err)
		}
	}
}

func TestActorShadowContextLifecycleContractsMatchRepositoryV1(t *testing.T) {
	checks := []struct {
		path string
		want []byte
	}{
		{
			filepath.Join(
				"..", "..", "..", "docs", "contracts", "actors",
				"actor-shadow-context-layout.v1.json",
			),
			ActorShadowContextLayoutJSONV1(),
		},
		{
			filepath.Join(
				"..", "..", "..", "reports", "v1_0", "actors",
				"actor-shadow-context-lifecycle.json",
			),
			ActorShadowContextLifecycleJSONV1(),
		},
	}
	for _, check := range checks {
		got, err := os.ReadFile(check.path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, check.want) {
			t.Fatalf("Actor shadow artifact %s is stale", check.path)
		}
	}
}

func TestActorShadowContextLayoutAndAuthenticatedLookupV1(t *testing.T) {
	if unsafe.Sizeof(ActorShadowContextV1{}) != ActorShadowContextBytesV1 ||
		ActorShadowContextAlignV1 != 64 || unsafe.Offsetof(ActorShadowContextV1{}.StateFlags) != 56 {
		t.Fatal("ActorShadowContextV1 layout changed")
	}
	arena, err := NewActorShadowContextArenaV1(1)
	if err != nil {
		t.Fatal(err)
	}
	if arena.BaseV1()%ActorShadowContextAlignV1 != 0 || arena.BytesV1() != 262_144 {
		t.Fatalf("shadow arena = base %#x bytes %d", arena.BaseV1(), arena.BytesV1())
	}
	row, err := arena.LookupV1(0, 1, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if row.StateFlags.Load() != uint64(ActorShadowFreeV1) {
		t.Fatalf("bootstrap shadow state = %d", row.StateFlags.Load())
	}
	if _, err := arena.LookupV1(0, 2, 1, 0); err == nil {
		t.Fatal("shadow lookup accepted a substituted slot generation")
	}
	if _, err := arena.LookupV1(ActorTaskRecordCountV1, 1, 1, 0); err == nil {
		t.Fatal("shadow lookup accepted an out-of-range ordinal")
	}
}

func TestActorShadowContextTokenRulesAndGenerationRetirementV1(t *testing.T) {
	row := ActorShadowContextV1{
		SlotGeneration:        3,
		MapInstanceGeneration: 4,
		ContextGeneration:     5,
		ShadowBase:            0x1_0000_0000,
		ShadowExtent:          65_536,
		SavedSSP:              0x1_0000_8000,
		RestoreTokenAddr:      0x1_0000_7ff8,
	}
	row.StateFlags.Store(uint64(ActorShadowTokenReadyV1))
	if err := ValidateActorShadowContextV1(&row, row.SavedSSP|1, 0); err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorShadowContextV1(&row, row.SavedSSP|3, 0); err == nil {
		t.Fatal("accepted a restore token with bit one set")
	}
	row.SlotGeneration = math.MaxUint64
	row.MapInstanceGeneration = math.MaxUint64
	row.ContextGeneration = 0
	row.ShadowBase = 0
	row.ShadowExtent = 0
	row.SavedSSP = 0
	row.RestoreTokenAddr = 0
	row.StateFlags.Store(uint64(ActorShadowClosedV1))
	if err := RecycleActorShadowContextV1(&row); err == nil {
		t.Fatal("shadow generations wrapped")
	}
}

func TestP68RuntimeLocatorStorageIsFixedAlignedAndZeroV1(t *testing.T) {
	storage, err := NewP68RuntimeLocatorStorageV1()
	if err != nil {
		t.Fatal(err)
	}
	if storage.BaseV1()%P68RuntimeLocatorPageAlignV1 != 0 ||
		storage.BytesV1() != P68RuntimeLocatorPageBytesV1 ||
		storage.LogicalBytesV1() != P68RuntimeLocatorBytesV1 || !storage.AllZeroV1() {
		t.Fatalf("P68 locator storage = base %#x bytes %d logical %d zero %v",
			storage.BaseV1(), storage.BytesV1(), storage.LogicalBytesV1(), storage.AllZeroV1())
	}
}

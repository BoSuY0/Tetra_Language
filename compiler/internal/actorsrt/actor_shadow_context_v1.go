package actorsrt

import (
	"fmt"
	"math"
	"sync/atomic"
	"unsafe"
)

const (
	ActorShadowContextBytesV1             = 64
	ActorShadowContextAlignV1             = 64
	ActorShadowContextCountV1             = 4_096
	ActorShadowContextArenaBytesV1        = 262_144
	ActorShadowStackExtentBytesV1         = 65_536
	ActorShadowMinimumBaseV1       uint64 = 1 << 32

	P68RuntimeLocatorBytesV1     = 768
	P68RuntimeLocatorPageBytesV1 = 4_096
	P68RuntimeLocatorPageAlignV1 = 4_096

	ActorShadowContextLayoutDigestHexV1 = "89ca6d4fb28f06094bbe4d51ae0c21ee" +
		"d412d39953e4368e719189de1cbffba8"
)

const actorShadowContextLayoutJSONV1 = "" +
	"{\"align_bytes\":64,\"fields\":[{\"name\":\"slot_generation\",\"offset_bytes\":0,\"" +
	"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"map_instance_generation\",\"offset_by" +
	"tes\":8,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"context_generation\",\"offset" +
	"_bytes\":16,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"shadow_base\",\"offset_by" +
	"tes\":24,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"shadow_extent\",\"offset_byt" +
	"es\":32,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"saved_ssp\",\"offset_bytes\":4" +
	"0,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"restore_token_addr\",\"offset_byte" +
	"s\":48,\"size_bytes\":8,\"type\":\"u64\"},{\"name\":\"state_flags\",\"offset_bytes\":" +
	"56,\"size_bytes\":8,\"type\":\"atomic_u64\"}],\"layout_sha256\":\"89ca6d4fb28f060" +
	"94bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8\",\"mapping_bytes\":26214" +
	"4,\"row_count\":4096,\"schema\":\"tetra.actor.actor-shadow-context-layout.v1\"" +
	",\"size_bytes\":64,\"states\":[\"FREE\",\"PREPARING\",\"TOKEN_READY\",\"ACTIVE_NO_T" +
	"OKEN\",\"CLOSING\",\"CLOSED\"],\"target\":\"linux-x64-shstk\",\"version\":1}"

const actorShadowContextLifecycleJSONV1 = "" +
	"{\"admission_ready\":false,\"layout_sha256\":\"89ca6d4fb28f06094bbe4d51ae0c21" +
	"eed412d39953e4368e719189de1cbffba8\",\"mapping\":{\"align_bytes\":64,\"bytes\":" +
	"262144,\"row_bytes\":64,\"rows\":4096},\"p68_locator_storage\":{\"align_bytes\":" +
	"4096,\"logical_bytes\":768,\"page_bytes\":4096,\"startup_state\":\"ZERO_RESERVE" +
	"D\"},\"schema\":\"tetra.actor.actor-shadow-context-lifecycle.v1\",\"state_sequ" +
	"ence\":[\"FREE\",\"PREPARING\",\"TOKEN_READY\",\"ACTIVE_NO_TOKEN\",\"TOKEN_READY\"," +
	"\"CLOSING\",\"CLOSED\",\"FREE_SUCCESSOR_GENERATION\"],\"target\":\"linux-x64-shst" +
	"k\",\"version\":1}"

func ActorShadowContextLayoutJSONV1() []byte {
	return []byte(actorShadowContextLayoutJSONV1)
}

func ActorShadowContextLifecycleJSONV1() []byte {
	return []byte(actorShadowContextLifecycleJSONV1)
}

type ActorShadowStateV1 uint8

const (
	ActorShadowFreeV1 ActorShadowStateV1 = iota
	ActorShadowPreparingV1
	ActorShadowTokenReadyV1
	ActorShadowActiveNoTokenV1
	ActorShadowClosingV1
	ActorShadowClosedV1
)

type ActorShadowContextV1 struct {
	SlotGeneration        uint64
	MapInstanceGeneration uint64
	ContextGeneration     uint64
	ShadowBase            uint64
	ShadowExtent          uint64
	SavedSSP              uint64
	RestoreTokenAddr      uint64
	StateFlags            atomic.Uint64
}

var (
	_ [ActorShadowContextBytesV1 - int(unsafe.Sizeof(ActorShadowContextV1{}))]byte
	_ [int(unsafe.Sizeof(ActorShadowContextV1{})) - ActorShadowContextBytesV1]byte
	_ [56 - int(unsafe.Offsetof(ActorShadowContextV1{}.StateFlags))]byte
	_ [int(unsafe.Offsetof(ActorShadowContextV1{}.StateFlags)) - 56]byte
)

type ActorShadowContextArenaV1 struct {
	backing       []byte
	rows          []byte
	mapGeneration uint64
}

func NewActorShadowContextArenaV1(mapGeneration uint64) (*ActorShadowContextArenaV1, error) {
	if mapGeneration == 0 {
		return nil, fmt.Errorf("Actor shadow sidecar map generation is zero")
	}
	backing, rows, err := alignedBytesV1(ActorShadowContextArenaBytesV1, ActorShadowContextAlignV1)
	if err != nil {
		return nil, err
	}
	arena := &ActorShadowContextArenaV1{
		backing:       backing,
		rows:          rows,
		mapGeneration: mapGeneration,
	}
	for ordinal := uint32(0); ordinal < ActorShadowContextCountV1; ordinal++ {
		row := arena.rowUncheckedV1(ordinal)
		row.SlotGeneration = 1
		row.MapInstanceGeneration = mapGeneration
		row.StateFlags.Store(uint64(ActorShadowFreeV1))
	}
	return arena, nil
}

func (arena *ActorShadowContextArenaV1) BaseV1() uintptr {
	if arena == nil || len(arena.rows) == 0 {
		return 0
	}
	return uintptr(unsafe.Pointer(&arena.rows[0]))
}

func (arena *ActorShadowContextArenaV1) BytesV1() int {
	if arena == nil {
		return 0
	}
	return len(arena.rows)
}

func (arena *ActorShadowContextArenaV1) LookupV1(
	ordinal uint32,
	slotGeneration uint64,
	mapGeneration uint64,
	contextGeneration uint64,
) (*ActorShadowContextV1, error) {
	if arena == nil || ordinal >= ActorShadowContextCountV1 || slotGeneration == 0 ||
		mapGeneration == 0 {
		return nil, fmt.Errorf("Actor shadow sidecar lookup identity is invalid")
	}
	row := arena.rowUncheckedV1(ordinal)
	first := row.StateFlags.Load()
	if first>>8 != 0 || row.SlotGeneration != slotGeneration ||
		row.MapInstanceGeneration != mapGeneration || row.ContextGeneration != contextGeneration {
		return nil, fmt.Errorf("Actor shadow sidecar row identity mismatch")
	}
	if row.StateFlags.Load() != first {
		return nil, fmt.Errorf("Actor shadow sidecar state changed during lookup")
	}
	return row, nil
}

func (arena *ActorShadowContextArenaV1) advanceFreeRowGenerationV1(
	ordinal uint32,
	fromSlotGeneration uint64,
	toSlotGeneration uint64,
) error {
	if arena == nil || ordinal >= ActorShadowContextCountV1 || fromSlotGeneration == 0 ||
		toSlotGeneration != fromSlotGeneration+1 {
		return fmt.Errorf("Actor shadow FREE successor identity is invalid")
	}
	row := arena.rowUncheckedV1(ordinal)
	if row.StateFlags.Load() != uint64(ActorShadowFreeV1) ||
		row.SlotGeneration != fromSlotGeneration || row.MapInstanceGeneration == 0 ||
		row.MapInstanceGeneration == math.MaxUint64 || row.ContextGeneration != 0 ||
		!actorShadowPayloadZeroV1(row) {
		return fmt.Errorf("Actor shadow FREE successor row is not canonical")
	}
	row.SlotGeneration = toSlotGeneration
	row.MapInstanceGeneration++
	if row.StateFlags.Load() != uint64(ActorShadowFreeV1) {
		return fmt.Errorf("Actor shadow FREE state changed during successor publication")
	}
	return nil
}

func (arena *ActorShadowContextArenaV1) rowUncheckedV1(ordinal uint32) *ActorShadowContextV1 {
	offset := int(ordinal) * ActorShadowContextBytesV1
	return (*ActorShadowContextV1)(unsafe.Pointer(&arena.rows[offset]))
}

func ValidateActorShadowContextV1(
	row *ActorShadowContextV1,
	restoreTokenWord uint64,
	hardwareSSP uint64,
) error {
	if row == nil || row.SlotGeneration == 0 || row.MapInstanceGeneration == 0 {
		return fmt.Errorf("Actor shadow sidecar generation is invalid")
	}
	word := row.StateFlags.Load()
	if word>>8 != 0 || ActorShadowStateV1(word) > ActorShadowClosedV1 {
		return fmt.Errorf("Actor shadow sidecar state flags are invalid")
	}
	state := ActorShadowStateV1(word)
	switch state {
	case ActorShadowFreeV1, ActorShadowClosedV1:
		if row.ContextGeneration != 0 || !actorShadowPayloadZeroV1(row) ||
			restoreTokenWord != 0 || hardwareSSP != 0 {
			return fmt.Errorf("Actor shadow terminal row is not canonical")
		}
	case ActorShadowPreparingV1:
		if row.ContextGeneration == 0 || restoreTokenWord != 0 || hardwareSSP != 0 {
			return fmt.Errorf("Actor shadow PREPARING row is invalid")
		}
	case ActorShadowTokenReadyV1:
		if !validActorShadowRangeV1(row) || row.RestoreTokenAddr != row.SavedSSP-8 ||
			restoreTokenWord != row.SavedSSP|1 || restoreTokenWord&2 != 0 || hardwareSSP != 0 {
			return fmt.Errorf("Actor shadow restore token is invalid")
		}
	case ActorShadowActiveNoTokenV1:
		if !validActorShadowRangeV1(row) || row.RestoreTokenAddr != 0 || restoreTokenWord != 0 ||
			hardwareSSP <= row.ShadowBase || hardwareSSP > row.ShadowBase+row.ShadowExtent {
			return fmt.Errorf("Actor shadow ACTIVE_NO_TOKEN row is invalid")
		}
	case ActorShadowClosingV1:
		if !validActorShadowRangeV1(row) || hardwareSSP != 0 {
			return fmt.Errorf("Actor shadow CLOSING row is invalid")
		}
	}
	if row.StateFlags.Load() != word {
		return fmt.Errorf("Actor shadow state changed during validation")
	}
	return nil
}

func validActorShadowRangeV1(row *ActorShadowContextV1) bool {
	return row != nil && row.ContextGeneration != 0 &&
		row.ShadowBase >= ActorShadowMinimumBaseV1 && row.ShadowBase%4096 == 0 &&
		row.ShadowExtent == ActorShadowStackExtentBytesV1 &&
		row.ShadowBase <= math.MaxUint64-row.ShadowExtent &&
		row.SavedSSP > row.ShadowBase && row.SavedSSP <= row.ShadowBase+row.ShadowExtent &&
		row.SavedSSP%8 == 0
}

func actorShadowPayloadZeroV1(row *ActorShadowContextV1) bool {
	return row.ShadowBase == 0 && row.ShadowExtent == 0 && row.SavedSSP == 0 &&
		row.RestoreTokenAddr == 0
}

func RecycleActorShadowContextV1(row *ActorShadowContextV1) error {
	if row == nil || row.StateFlags.Load() != uint64(ActorShadowClosedV1) ||
		row.ContextGeneration != 0 || !actorShadowPayloadZeroV1(row) {
		return fmt.Errorf("Actor shadow row is not canonical CLOSED")
	}
	if row.SlotGeneration == math.MaxUint64 || row.MapInstanceGeneration == math.MaxUint64 {
		return fmt.Errorf("Actor shadow generation is exhausted")
	}
	row.SlotGeneration++
	row.MapInstanceGeneration++
	if !row.StateFlags.CompareAndSwap(uint64(ActorShadowClosedV1), uint64(ActorShadowFreeV1)) {
		return fmt.Errorf("Actor shadow CLOSED-to-FREE CAS lost")
	}
	return nil
}

func BeginActorShadowPrepareV1(row *ActorShadowContextV1, contextGeneration uint64) error {
	if row == nil || contextGeneration == 0 || row.ContextGeneration != 0 ||
		!actorShadowPayloadZeroV1(row) {
		return fmt.Errorf("Actor shadow prepare input is invalid")
	}
	if !row.StateFlags.CompareAndSwap(uint64(ActorShadowFreeV1), uint64(ActorShadowPreparingV1)) {
		return fmt.Errorf("Actor shadow FREE-to-PREPARING CAS lost")
	}
	row.ContextGeneration = contextGeneration
	return nil
}

func PublishActorShadowTokenV1(
	row *ActorShadowContextV1,
	base uint64,
	savedSSP uint64,
	restoreTokenWord uint64,
) error {
	if row == nil || row.StateFlags.Load() != uint64(ActorShadowPreparingV1) {
		return fmt.Errorf("Actor shadow row is not PREPARING")
	}
	row.ShadowBase = base
	row.ShadowExtent = ActorShadowStackExtentBytesV1
	row.SavedSSP = savedSSP
	row.RestoreTokenAddr = savedSSP - 8
	if err := ValidateActorShadowContextCandidateV1(row, restoreTokenWord); err != nil {
		row.ShadowBase = 0
		row.ShadowExtent = 0
		row.SavedSSP = 0
		row.RestoreTokenAddr = 0
		return err
	}
	if !row.StateFlags.CompareAndSwap(
		uint64(ActorShadowPreparingV1),
		uint64(ActorShadowTokenReadyV1),
	) {
		return fmt.Errorf("Actor shadow PREPARING-to-TOKEN_READY CAS lost")
	}
	return nil
}

func ValidateActorShadowContextCandidateV1(row *ActorShadowContextV1, token uint64) error {
	if !validActorShadowRangeV1(row) || row.RestoreTokenAddr != row.SavedSSP-8 ||
		token != row.SavedSSP|1 || token&2 != 0 {
		return fmt.Errorf("Actor shadow token candidate is invalid")
	}
	return nil
}

type P68RuntimeLocatorStorageV1 struct {
	backing []byte
	page    []byte
}

func NewP68RuntimeLocatorStorageV1() (*P68RuntimeLocatorStorageV1, error) {
	backing, page, err := alignedBytesV1(P68RuntimeLocatorPageBytesV1, P68RuntimeLocatorPageAlignV1)
	if err != nil {
		return nil, err
	}
	return &P68RuntimeLocatorStorageV1{backing: backing, page: page}, nil
}

func (storage *P68RuntimeLocatorStorageV1) BaseV1() uintptr {
	if storage == nil || len(storage.page) == 0 {
		return 0
	}
	return uintptr(unsafe.Pointer(&storage.page[0]))
}

func (storage *P68RuntimeLocatorStorageV1) BytesV1() int {
	if storage == nil {
		return 0
	}
	return len(storage.page)
}

func (storage *P68RuntimeLocatorStorageV1) LogicalBytesV1() int {
	if storage == nil {
		return 0
	}
	return P68RuntimeLocatorBytesV1
}

func (storage *P68RuntimeLocatorStorageV1) AllZeroV1() bool {
	if storage == nil || len(storage.page) != P68RuntimeLocatorPageBytesV1 {
		return false
	}
	for _, value := range storage.page {
		if value != 0 {
			return false
		}
	}
	return true
}

func alignedBytesV1(size int, alignment int) ([]byte, []byte, error) {
	if size <= 0 || alignment <= 0 || alignment&(alignment-1) != 0 {
		return nil, nil, fmt.Errorf("aligned storage shape is invalid")
	}
	backing := make([]byte, size+alignment-1)
	base := uintptr(unsafe.Pointer(&backing[0]))
	offset := int((-base) & uintptr(alignment-1))
	view := backing[offset : offset+size]
	if uintptr(unsafe.Pointer(&view[0]))%uintptr(alignment) != 0 {
		return nil, nil, fmt.Errorf("aligned storage base is not aligned")
	}
	return backing, view, nil
}

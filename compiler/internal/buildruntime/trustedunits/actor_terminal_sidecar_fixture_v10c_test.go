package trustedunits_test

import (
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/actorsrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
)

func init() {
	trustedunits.ActorTerminalSidecarFixtureV10c = actorTerminalSidecarFixtureV10c
}

func actorTerminalSidecarFixtureV10c(t *testing.T, closed bool) []byte {
	t.Helper()
	const arenaGeneration = uint64(0x100000009)
	arena, err := actorsrt.NewActorShadowContextArenaV1(arenaGeneration)
	if err != nil {
		t.Fatal(err)
	}
	row, err := arena.LookupV1(0, 1, arenaGeneration, 0)
	if err != nil {
		t.Fatal(err)
	}
	row.StateFlags.Store(uint64(actorsrt.ActorShadowClosedV1))
	if err := actorsrt.ValidateActorShadowContextV1(row, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := actorsrt.RecycleActorShadowContextV1(row); err != nil {
		t.Fatal(err)
	}
	if _, err := arena.LookupV1(0, 2, arenaGeneration+1, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := arena.LookupV1(0, 2, arenaGeneration, 0); err == nil {
		t.Fatal("old row map-instance identity survived real recycle")
	}
	wire := make([]byte, 64)
	for _, field := range []struct {
		at    int
		value uint64
	}{
		{0, row.SlotGeneration}, {8, row.MapInstanceGeneration}, {16, row.ContextGeneration},
		{24, row.ShadowBase}, {32, row.ShadowExtent}, {40, row.SavedSSP}, {48, row.RestoreTokenAddr},
		{56, row.StateFlags.Load()},
	} {
		binary.LittleEndian.PutUint64(wire[field.at:], field.value)
	}
	if closed {
		// Both terminal states require zero payload and distinct full generations.
		// This remains a model fixture, without a native close producer.
		binary.LittleEndian.PutUint64(wire[56:], uint64(actorsrt.ActorShadowClosedV1))
	}
	return wire
}

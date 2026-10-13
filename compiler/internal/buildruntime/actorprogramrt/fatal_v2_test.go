package actorprogramrt

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestFatalV2ExactMessageAndPlacement(t *testing.T) {
	for _, address := range []uint64{0x400000, 0x100000000} {
		message := address + 0x1000
		fatal, err := BuildFatalV2(address, message)
		if err != nil {
			t.Fatal(err)
		}
		if len(fatal.Code) != 39 || len(fatal.Message) != 38 ||
			string(fatal.Message) != "tetra: actor/task dispatch corruption\n" {
			t.Fatal("fatal role bytes or exact diagnostic changed")
		}
		displacement := int32(binary.LittleEndian.Uint32(fatal.Code[14:18]))
		if uint64(int64(address+18)+int64(displacement)) != message {
			t.Fatal("fatal message LEA does not resolve to the supplied placement")
		}
		again, err := BuildFatalV2(address, message)
		if err != nil || !bytes.Equal(again.Code, fatal.Code) ||
			!bytes.Equal(again.Message, fatal.Message) {
			t.Fatalf("fatal constructor is not deterministic: %v", err)
		}
		fatal.Code[0] ^= 1
		fatal.Message[0] ^= 1
		if bytes.Equal(again.Code, fatal.Code) || bytes.Equal(again.Message, fatal.Message) {
			t.Fatal("fatal instances share mutable storage")
		}
	}
}

func TestFatalV2PlacementBoundaries(t *testing.T) {
	const address = uint64(0x100000000)
	for _, delta := range []int64{math.MinInt32, math.MaxInt32} {
		if _, err := BuildFatalV2(address, uint64(int64(address+18)+delta)); err != nil {
			t.Fatalf("valid signed rel32 boundary %d: %v", delta, err)
		}
	}
	for _, pair := range [][2]uint64{
		{0, 0x800000}, {0x400001, 0x800000}, {0x400000, 0},
		{math.MaxUint64 &^ 15, 0x800000}, {0x400000, math.MaxUint64 - 37},
		{address, address + 18 + math.MaxInt32 + 1},
		{address, address + 18 - (1 << 31) - 1},
	} {
		if _, err := BuildFatalV2(pair[0], pair[1]); err == nil {
			t.Fatalf("accepted invalid fatal placement %#x/%#x", pair[0], pair[1])
		}
	}
}

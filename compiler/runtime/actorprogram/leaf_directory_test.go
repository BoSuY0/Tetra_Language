package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"testing"
)

// Fixtures encode no source state or Memory operation. Payload acceptance
// cannot make these synthetic leaves eligible for production injection.
func leafCodesForTestV2(registry RegistryV1, leafBase, registryBase uint64) []LeafCodeV2 {
	result := make([]LeafCodeV2, len(registry.Rows))
	for i, row := range registry.Rows {
		code := []byte{0x4c, 0x8d, 0x1d, 0, 0, 0, 0, 0xb8, 0, 0, 0, 0, 0xc3}
		rel, err := DirectRel32V2(leafBase+uint64(i*16+7),
			registryBase+uint64(HeaderBytesV1+i*RowBytesV1))
		if err != nil {
			panic(err)
		}
		binary.LittleEndian.PutUint32(code[3:7], uint32(rel))
		if row.Kind == EntryKindActorV1 {
			binary.LittleEndian.PutUint32(code[8:12], row.EntryID)
		}
		result[i] = LeafCodeV2{EntryID: row.EntryID, Code: code,
			RelocationManifestDigest: sha256.Sum256([]byte(fmt.Sprintf("fixture-%d", row.EntryID))),
		}
	}
	return result
}

func TestLeafDirectoryV2RoundTripAndVersionIsolation(t *testing.T) {
	for _, kinds := range [][]EntryKindV1{nil, {1}, {2}, {1, 2, 1},
		repeatedDispatchKindsV2(MaxRowsV1, 2)} {
		registry := dispatchRegistryForKindsV2(t, kinds)
		leaves := leafCodesForTestV2(registry, 0x400000, 0x20000000)
		d, err := BuildLeafDirectoryV2(registry, 0x400000, 0x20000000, leaves)
		if err != nil {
			t.Fatal(err)
		}
		again, err := ParseLeafDirectoryV2(d.Bytes, d.Code, registry, 0x400000, 0x20000000)
		if err != nil || !reflect.DeepEqual(d, again) {
			t.Fatalf("round trip: %v", err)
		}
		input := append([]byte("tetra.actor-task-program-leaf-directory.byte-bound.linux-x64.v2\x00"),
			d.Bytes...)
		zeroBytesV1(input[len(input)-len(d.Bytes)+48 : len(input)-len(d.Bytes)+80])
		if sha256.Sum256(input) != d.Digest {
			t.Fatal("independent domain/self-zero digest mismatch")
		}
		legacy := make([]LeafCodeV1, len(leaves))
		for i, leaf := range leaves {
			legacy[i] = LeafCodeV1(leaf)
		}
		old, err := BuildLeafDirectoryV1(registry, 0x400000, 0x20000000, legacy)
		if err != nil {
			t.Fatal(err)
		}
		if old.Digest == d.Digest {
			t.Fatal("predecessor and successor identities collide")
		}
		if _, err := ParseLeafDirectoryV2(old.Bytes, old.Code, registry,
			0x400000, 0x20000000); err == nil {
			t.Fatal("successor accepted predecessor")
		}
		if _, err := parseLeafDirectoryV1(d.Bytes, d.Code, registry,
			0x400000, 0x20000000); err == nil {
			t.Fatal("predecessor accepted successor")
		}
		for i, row := range d.Rows {
			found, ok := d.Row(row.EntryID)
			if !ok || found != row || row.LeafOffset != uint64(i*16) {
				t.Fatal("row lookup or dense geometry mismatch")
			}
			abi, _ := leafCallABIDigestV3(row.EntryKind)
			if row.LeafCallABIDigest != abi {
				t.Fatal("successor leaf ABI missing")
			}
		}
		if _, ok := d.Row(0); ok {
			t.Fatal("found nonexistent row")
		}
		if len(leaves) != 0 {
			clone := d.Clone()
			leaves[0].Code[0] ^= 1
			clone.Bytes[0] ^= 1
			clone.Code[0] ^= 1
			clone.Rows[0].EntryID++
			if !reflect.DeepEqual(d, again) {
				t.Fatal("input or clone aliases the directory")
			}
		}
	}
}

func TestLeafDirectoryV2RejectsByteAndRehashedMutations(t *testing.T) {
	r := dispatchRegistryForKindsV2(t, []EntryKindV1{1, 2})
	d, err := BuildLeafDirectoryV2(r, 0x400000, 0x20000000,
		leafCodesForTestV2(r, 0x400000, 0x20000000))
	if err != nil {
		t.Fatal(err)
	}
	parse := func(d LeafDirectoryV2) error {
		_, err := ParseLeafDirectoryV2(d.Bytes, d.Code, r, 0x400000, 0x20000000)
		return err
	}
	for _, part := range []string{"directory", "code"} {
		count := len(d.Bytes)
		if part == "code" {
			count = len(d.Code)
		}
		for at := 0; at < count; at++ {
			bad := d.Clone()
			if part == "directory" {
				bad.Bytes[at] ^= 1
			} else {
				bad.Code[at] ^= 1
			}
			if parse(bad) == nil {
				t.Fatalf("accepted %s byte %d", part, at)
			}
		}
	}
	for _, offset := range []int{0, 8, 12, 16, 20, 24, 28, 32, 40, 44, 80, 120,
		128, 132, 134, 136, 144, 148, 152, 156, 160, 192, 224, 255, 256} {
		bad := d.Clone()
		bad.Bytes[offset] ^= 1
		rehashLeafV2ForTest(bad.Bytes)
		if parse(bad) == nil {
			t.Fatalf("accepted rehashed field %d", offset)
		}
	}
	for i, row := range d.Rows {
		bad := d.Clone()
		old, _ := leafCallABIDigestV2(row.EntryKind)
		copy(bad.Bytes[128+i*192+96:], old[:])
		rehashLeafV2ForTest(bad.Bytes)
		if parse(bad) == nil {
			t.Fatal("accepted rehashed predecessor ABI")
		}
	}
	bad := d.Clone()
	bad.Code[3] ^= 1
	hash := sha256.Sum256(bad.Code[:13])
	copy(bad.Bytes[128+128:], hash[:])
	rehashLeafV2ForTest(bad.Bytes)
	if parse(bad) == nil {
		t.Fatal("accepted rehashed wrong row LEA")
	}
	for _, size := range []int{0, 7, 127, len(d.Bytes) - 1, len(d.Bytes) + 1} {
		bad := d.Clone()
		bad.Bytes = make([]byte, size)
		copy(bad.Bytes, d.Bytes)
		if parse(bad) == nil {
			t.Fatalf("accepted directory size %d", size)
		}
	}
}

func rehashLeafV2ForTest(raw []byte) {
	zeroBytesV1(raw[48:80])
	digest := sha256.Sum256(append([]byte(LeafDirectoryContentDomainV2), raw...))
	copy(raw[48:80], digest[:])
}

func TestLeafDirectoryV2BoundsAndPayloadLimit(t *testing.T) {
	r := dispatchRegistryForKindsV2(t, []EntryKindV1{1})
	for _, size := range []int{7, 65536, 0, 6, 65537} {
		leaves := leafCodesForTestV2(r, 0x400000, 0x20000000)
		code := bytes.Repeat([]byte{0x90}, size)
		copy(code, leaves[0].Code)
		leaves[0].Code = code
		_, err := BuildLeafDirectoryV2(r, 0x400000, 0x20000000, leaves)
		if (err == nil) != (size >= 7 && size <= 65536) {
			t.Fatalf("Code extent %d: %v", size, err)
		}
	}
	leaves := leafCodesForTestV2(r, 0x400000, 0x20000000)
	for _, addresses := range [][2]uint64{{0, 0x20000000}, {1, 0x20000000},
		{0x400000, 0}, {0x400000, 1}, {0x400000, 0x400000},
		{math.MaxUint64 &^ 15, 0x20000000}, {0x400000, math.MaxUint64 &^ 63}} {
		if _, err := BuildLeafDirectoryV2(r, addresses[0], addresses[1], leaves); err == nil {
			t.Fatalf("accepted invalid placement %x", addresses)
		}
	}
	leaves[0].EntryID++
	if _, err := BuildLeafDirectoryV2(r, 0x400000, 0x20000000, leaves); err == nil {
		t.Fatal("accepted wrong dense ID")
	}
	if _, err := BuildLeafDirectoryV2(r, 0x400000, 0x20000000, nil); err == nil {
		t.Fatal("accepted missing leaf")
	}
	// Bytes with a valid row LEA but no source body are valid directory payloads.
	// Neither construction nor parsing authenticates execution semantics.
	leaves = leafCodesForTestV2(r, 0x400000, 0x20000000)
	leaves[0].Code = leaves[0].Code[:7]
	if _, err := BuildLeafDirectoryV2(r, 0x400000, 0x20000000, leaves); err != nil {
		t.Fatalf("payload parser incorrectly claims source semantics: %v", err)
	}
}

package semantics

import (
	"math/rand"
	"testing"
)

// checkOwnedStringConcatPointerSetV15 checks the shape add relies on.
func checkOwnedStringConcatPointerSetV15(
	t *testing.T, set *ownedStringConcatPointerSetV15, want map[uintptr]bool,
) {
	t.Helper()
	size := len(set.slots)
	if size&(size-1) != 0 {
		t.Fatalf("table has %d slots, not a power of two", size)
	}
	if size != 0 && set.shift != uint(64-len(fmtBitsOwnedStringConcatV15(size))) {
		t.Fatalf("shift %d does not match %d slots", set.shift, size)
	}
	if set.count*2 > size {
		t.Fatalf("%d of %d slots are taken, more than half", set.count, size)
	}
	held := 0
	for _, pointer := range set.slots {
		if pointer == 0 {
			continue
		}
		held++
		if !want[pointer] {
			t.Fatalf("table holds %#x, which was never added", pointer)
		}
	}
	if set.zero {
		held++
	}
	if held != len(want) || set.zero != want[0] {
		t.Fatalf("set holds %d addresses (zero: %v), want %d", held, set.zero, len(want))
	}
	for pointer := range want {
		if set.add(pointer) {
			t.Fatalf("%#x was added but reported absent again", pointer)
		}
	}
}

// fmtBitsOwnedStringConcatV15 returns one byte per bit of log2(size).
func fmtBitsOwnedStringConcatV15(size int) []byte {
	var bits []byte
	for ; size > 1; size >>= 1 {
		bits = append(bits, 1)
	}
	return bits
}

func TestOwnedStringConcatPointerSetMatchesMapV15(t *testing.T) {
	random := rand.New(rand.NewSource(15))
	for round := 0; round < 300; round++ {
		var set ownedStringConcatPointerSetV15
		want := map[uintptr]bool{}
		var added []uintptr
		base := uintptr(0xc000000000) + uintptr(random.Intn(1<<20))*8
		steps := random.Intn(4000)
		for step := 0; step < steps; step++ {
			var pointer uintptr
			switch random.Intn(7) {
			case 0:
				pointer = 0
			case 1:
				pointer = base + uintptr(random.Intn(64))*8
			case 2:
				pointer = base + uintptr(random.Intn(steps))*16
			case 3:
				pointer = uintptr(random.Uint64())
			case 4:
				pointer = uintptr(random.Intn(1<<12)) << 52
			case 5:
				pointer = uintptr(random.Intn(1 << 12))
			default:
				if len(added) != 0 {
					pointer = added[random.Intn(len(added))]
				}
			}
			absent := !want[pointer]
			if got := set.add(pointer); got != absent {
				t.Fatalf("round %d step %d: add(%#x) = %v, want %v",
					round, step, pointer, got, absent)
			}
			want[pointer] = true
			added = append(added, pointer)
		}
		checkOwnedStringConcatPointerSetV15(t, &set, want)
	}
}

// Addresses that all start at one slot must still be told apart, at the
// first slot and at the last one, where the search wraps around.
func TestOwnedStringConcatPointerSetCollidingAddressesV15(t *testing.T) {
	// inverse * hash == 1, so inverse*n hashes to n.
	inverse := uint64(ownedStringConcatPointerSetHashV15)
	for step := 0; step < 6; step++ {
		inverse *= 2 - ownedStringConcatPointerSetHashV15*inverse
	}
	if inverse*ownedStringConcatPointerSetHashV15 != 1 {
		t.Fatal("no inverse of the hash multiplier")
	}
	for name, hashOf := range map[string]func(uint64) uint64{
		"first slot": func(n uint64) uint64 { return n + 1 },
		"last slot":  func(n uint64) uint64 { return ^n },
	} {
		t.Run(name, func(t *testing.T) {
			var set ownedStringConcatPointerSetV15
			want := map[uintptr]bool{}
			for n := uint64(0); n < 3000; n++ {
				pointer := uintptr(inverse * hashOf(n))
				if !set.add(pointer) {
					t.Fatalf("new address %#x reported present", pointer)
				}
				if set.add(pointer) {
					t.Fatalf("address %#x reported absent twice", pointer)
				}
				want[pointer] = true
			}
			checkOwnedStringConcatPointerSetV15(t, &set, want)
		})
	}
}

func TestOwnedStringConcatPointerSetZeroAddressV15(t *testing.T) {
	var set ownedStringConcatPointerSetV15
	if !set.add(0) || set.add(0) {
		t.Fatal("the zero address must be absent once and present after")
	}
	if len(set.slots) != 0 {
		t.Fatal("the zero address took a slot")
	}
	if !set.add(8) || set.add(0) || set.add(8) {
		t.Fatal("the zero address and a held address must both stay present")
	}
	if len(set.slots) != 1<<ownedStringConcatPointerSetStartBitsV15 {
		t.Fatalf("first table has %d slots", len(set.slots))
	}
}

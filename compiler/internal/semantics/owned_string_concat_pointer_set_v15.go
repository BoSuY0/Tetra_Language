package semantics

// ownedStringConcatPointerSetV15 is the set of node addresses a V15 syntax
// walker has entered. The zero value is an empty set. One call both asks
// whether an address is new and records it; a map takes a lookup and an
// insert for that, and the walkers ask once for every node of every file on
// each build.
type ownedStringConcatPointerSetV15 struct {
	// slots is an open-addressed table. Its length is zero or a power of two,
	// a zero slot is empty, and at most half the slots are taken.
	slots []uintptr
	count int
	// shift turns a 64-bit hash into a slot index: 64 - log2(len(slots)).
	shift uint
	// zero records the address zero, which no slot can hold.
	zero bool
}

const (
	ownedStringConcatPointerSetStartBitsV15 = 6
	// The 64-bit golden-ratio multiplier spreads addresses, whose low bits
	// are equal, over the high bits the slot index is taken from.
	ownedStringConcatPointerSetHashV15 = 0x9E3779B97F4A7C15
)

// add puts pointer in the set and reports whether it was absent.
func (s *ownedStringConcatPointerSetV15) add(pointer uintptr) bool {
	if pointer == 0 {
		absent := !s.zero
		s.zero = true
		return absent
	}
	if s.count*2 >= len(s.slots) {
		s.grow()
	}
	mask := uint64(len(s.slots) - 1)
	at := uint64(pointer) * ownedStringConcatPointerSetHashV15 >> s.shift
	for {
		switch s.slots[at] {
		case 0:
			s.slots[at] = pointer
			s.count++
			return true
		case pointer:
			return false
		}
		at = (at + 1) & mask
	}
}

// grow doubles the table and places every held address again.
func (s *ownedStringConcatPointerSetV15) grow() {
	held := s.slots
	bits := uint(ownedStringConcatPointerSetStartBitsV15)
	if len(held) != 0 {
		bits = 64 - s.shift + 1
	}
	s.slots = make([]uintptr, 1<<bits)
	s.shift = 64 - bits
	mask := uint64(len(s.slots) - 1)
	for _, pointer := range held {
		if pointer == 0 {
			continue
		}
		at := uint64(pointer) * ownedStringConcatPointerSetHashV15 >> s.shift
		for s.slots[at] != 0 {
			at = (at + 1) & mask
		}
		s.slots[at] = pointer
	}
}

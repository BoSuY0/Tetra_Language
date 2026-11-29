package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

// A String payload born inline is copied as one adjacent payload pair
// (local+1, then local) and then the presence slot; a slice payload keeps the
// plain slot-order copy. The checker accepts only the order it was built for.
func TestOptionalRootSlotCopyV16Order(t *testing.T) {
	to := canonicalReleaseBinding{local: 5, slots: 3}
	from := canonicalReleaseBinding{
		binding: releasecontract.ReleaseBindingV1{TypeName: "str"}, local: 5, slots: 2,
	}
	if !optionalRootPairedSlotCopyV16(from, to) {
		t.Fatal("String payload is not paired")
	}
	from.binding.TypeName = "[]u8"
	if optionalRootPairedSlotCopyV16(from, to) {
		t.Fatal("slice payload is paired")
	}
	locals := func(instrs []ir.IRInstr) []int {
		out := make([]int, len(instrs))
		for index, instr := range instrs {
			out[index] = instr.Local
		}
		return out
	}
	paired := optionalRootSlotCopyV16(40, 5, 3, true)
	if got, want := locals(paired), []int{40, 41, 6, 5, 42, 7}; !equalInts(got, want) {
		t.Fatalf("paired copy locals = %v, want %v", got, want)
	}
	if paired[2].Kind != ir.IRStoreLocal || paired[3].Kind != ir.IRStoreLocal {
		t.Fatal("paired payload stores are not adjacent")
	}
	plain := optionalRootSlotCopyV16(40, 5, 3, false)
	if got, want := locals(plain), []int{40, 5, 41, 6, 42, 7}; !equalInts(got, want) {
		t.Fatalf("plain copy locals = %v, want %v", got, want)
	}
	fn := ir.IRFunc{Instrs: paired}
	if !optionalRootSlotCopyAtV16(fn, 0, 40, to, true) {
		t.Fatal("paired copy refused")
	}
	if optionalRootSlotCopyAtV16(fn, 0, 40, to, false) {
		t.Fatal("paired copy accepted as plain")
	}
	if optionalRootSlotCopyAtV16(ir.IRFunc{Instrs: paired[:5]}, 0, 40, to, true) {
		t.Fatal("truncated copy accepted")
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const rawLoanSourceV1 = `
func exercise() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let m = core.cap_mem()
        let a = core.memrt_allocator(m)
        let v = try core.allocate_raw(raw.Layout{bytes: 19, alignment: 8}, a, m)
        let address = core.borrow_raw(v)
        let alias = address
        let before = core.load_i32(alias, m)
        let written = core.store_i32(alias, 17, m)
        let byte_written = core.store_u8(address, 19, m)
        let byte_read = core.load_u8(address, m)
        let value = core.load_i32(address, m)
        return value
func main() -> Int:
    return 0
`

// Source-bound loan groups must not route provider allocations through legacy
// header-based memory instructions, even when a pointer alias is involved.
func TestRawBorrowV1NativeSourceAdmission(t *testing.T) {
	result := lowerRawAllocationTextV1(t, rawLoanSourceV1)
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	counts := map[ir.IRInstrKind]int{}
	for _, instr := range fn.Instrs {
		counts[instr.Kind]++
		if instr.Kind.IsRawScalarAccessV1() && instr.RawLoanGroupV1 == "" {
			t.Fatal("source scalar access has no native loan instruction group")
		}
	}
	legacy := counts[ir.IRMemReadI32] + counts[ir.IRMemWriteI32] +
		counts[ir.IRMemReadU8] + counts[ir.IRMemWriteU8]
	if counts[ir.IRRawLoadI32V1] != 2 || counts[ir.IRRawLoadU8V1] != 1 ||
		counts[ir.IRRawStoreI32V1] != 1 || counts[ir.IRRawStoreU8V1] != 1 ||
		legacy != 0 {
		t.Fatalf("incomplete native raw loan access: %+v", counts)
	}
}

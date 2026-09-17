package semantics

import (
	"fmt"
	"strings"
	"testing"
)

func TestMemoryRawV1ScalarAccessBorrowsItsPointer(t *testing.T) {
	for _, access := range []struct {
		name string
		call string
	}{
		{"core.load_i32", "core.load_i32(address, mem)"},
		{"core.store_i32", "core.store_i32(address, 17, mem)"},
		{"core.load_u8", "core.load_u8(address, mem)"},
		{"core.store_u8", "core.store_u8(address, 17, mem)"},
	} {
		t.Run(access.name, func(t *testing.T) {
			source := fmt.Sprintf(`
func worker() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let allocation = try core.allocate_raw(raw.Layout{bytes: 8, alignment: 8}, allocator, mem)
        let address = core.borrow_raw(allocation)
        let observed = %s
        drop(allocation)
        drop(allocator)
    return 0
func main() -> Int:
    return 0
`, access.call)
			checked, err := checkMemoryRawSource(t, source)
			if err != nil {
				t.Fatalf("non-escaping scalar access rejected the lexical borrow: %v", err)
			}
			sig := checked.FuncSigs[access.name]
			if len(sig.ParamOwnership) == 0 || sig.ParamOwnership[0] != "borrow" ||
				sig.ReturnReleaseDescriptor != nil {
				t.Fatal("scalar access lost its borrowing contract or acquired ownership")
			}
			afterDrop := strings.Replace(source, "        let observed =",
				"        drop(allocation)\n        let observed =", 1)
			if _, err := checkMemoryRawSource(t, afterDrop); err == nil ||
				(!strings.Contains(err.Error(), "dropped") && !strings.Contains(err.Error(), "consumed") &&
					!strings.Contains(err.Error(), "finalized")) {
				t.Fatalf("scalar access outlived its allocation: %v", err)
			}
		})
	}
}

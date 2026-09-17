package semantics

import (
	"strings"
	"testing"
)

func TestMemoryRawV1RejectsBorrowedPointerArithmeticEscape(t *testing.T) {
	source := `
func inspect(value: borrow ptr) -> Int:
    return 0

func worker() -> Int throws raw.AllocateError
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let layout: raw.Layout = raw.Layout{bytes: 8, alignment: 8}
        let allocation: raw.Allocation = try core.allocate_raw(layout, allocator, mem)
        let address: ptr = core.borrow_raw(allocation)
        let derived: ptr = core.ptr_add(address, 1, mem)
        let after: Int = inspect(derived)
        drop(allocation)
        drop(allocator)
        return after
func main() -> Int:
    return 0
`
	// The current ptr_add signature is non-borrowing. Until that boundary is
	// explicitly implemented, it cannot erase raw lexical provenance.
	if _, err := checkMemoryRawSource(t, source); err == nil ||
		!strings.Contains(err.Error(), "non-borrow") {
		t.Fatalf("borrowed pointer crossed a non-borrow parameter: %v", err)
	}
}

func TestMemoryRawV1RejectsExtractedRejectedOwnerTransfer(t *testing.T) {
	source := `
func take(value: consume raw.Allocation) -> Int:
    drop(value)
    return 0

func worker(allocation: consume raw.Allocation, mem: cap.mem) -> Int uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        match result:
            case raw.FreeResult.freed:
                return 0
            case raw.FreeResult.rejected(returned, error):
                drop(returned)
                return 0
func main() -> Int:
    return 0
`
	if _, err := checkMemoryRawSource(t, source); err != nil {
		t.Fatalf("same-frame recovered owner cleanup must remain valid: %v", err)
	}
	source = strings.Replace(source, "drop(returned)", "let moved: Int = take(returned)", 1)
	if _, err := checkMemoryRawSource(t, source); err == nil {
		t.Fatal("pattern extraction erased the rejected owner's same-frame restriction")
	}
}

func TestMemoryRawV1RejectsRealiasedRejectedOwnerTransfer(t *testing.T) {
	source := `
func take(value: consume raw.Allocation) -> Int:
    drop(value)
    return 0

func worker(allocation: consume raw.Allocation, mem: cap.mem) -> Int uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        match result:
            case raw.FreeResult.freed:
                return 0
            case raw.FreeResult.rejected(returned, error):
                let moved: raw.Allocation = returned
                let moved_result: Int = take(moved)
                return moved_result
func main() -> Int:
    return 0
`
	if _, err := checkMemoryRawSource(t, source); err == nil ||
		!strings.Contains(err.Error(), "cannot escape or transfer") {
		t.Fatalf("realiased rejected owner escaped its call frame: %v", err)
	}
}

func TestMemoryRawV1RejectsWrappedRejectedOwnerTransfer(t *testing.T) {
	source := `
struct Holder:
    value: raw.Allocation

func take(value: consume raw.Allocation) -> Int:
    drop(value)
    return 0

func worker(allocation: consume raw.Allocation, mem: cap.mem) -> Int uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        match result:
            case raw.FreeResult.freed:
                return 0
            case raw.FreeResult.rejected(returned, error):
                let holder: Holder = Holder{value: returned}
                let holder_result: Int = take(holder.value)
                return holder_result
func main() -> Int:
    return 0
`
	if _, err := checkMemoryRawSource(t, source); err == nil ||
		!strings.Contains(err.Error(), "cannot escape or transfer") {
		t.Fatalf("wrapped rejected owner escaped its call frame: %v", err)
	}
}

func TestMemoryRawV1AllowsSameFrameRejectedOwnerRetry(t *testing.T) {
	source := `
func worker(allocation: consume raw.Allocation, mem: cap.mem) -> Int uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        match result:
            case raw.FreeResult.freed:
                return 0
            case raw.FreeResult.rejected(returned, error):
                let retry: raw.FreeResult = core.free_raw(returned, mem)
                match retry:
                    case raw.FreeResult.freed:
                        return 0
                    case raw.FreeResult.rejected(returned_again, error_again):
                        drop(returned_again)
                        return 0
func main() -> Int:
    return 0
`
	if _, err := checkMemoryRawSource(t, source); err != nil {
		t.Fatalf("same-frame rejected-owner cleanup retry must remain valid: %v", err)
	}
}

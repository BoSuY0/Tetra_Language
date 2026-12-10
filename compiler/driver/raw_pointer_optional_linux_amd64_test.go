package driver

import "testing"

func TestRawPointerOptionalStoragePreservesPresentPointerBits(t *testing.T) {
	const source = `
typealias Address = *const u8
typealias MaybeAddress = Address?
var storage: [32]u8

func check(expected: usize, value: MaybeAddress) -> Bool:
    if let some(p) = value:
        unsafe:
            return p as usize == expected
    return false

func same<T>(value: T) -> T:
    return value

func main() -> Int
uses link:
    if sizeof(MaybeAddress) != 16usize || sizeof(*mut MaybeAddress) != 8usize:
        return 1
    unsafe:
        let slot = storage.ptr as *mut MaybeAddress
        let zero: MaybeAddress = 0usize as Address
        let highest: usize = 18446744073709551615usize
        let all_bits: MaybeAddress = highest as Address
        let absent: MaybeAddress = none
        slot.write(same(zero))
        if !check(0usize, slot.read()):
            return 2
        slot.write(same(all_bits))
        if !check(highest, slot.read()):
            return 3
        slot.write(absent)
        let read = slot.read()
        if let some(_p) = read:
            return 4
    return 0
`
	if output, code := buildAndRun(t, source); code != 0 || output != "" {
		t.Fatalf("raw pointer optional round trip: exit %d, output %q", code, output)
	}
}

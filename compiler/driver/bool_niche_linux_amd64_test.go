package driver

import "testing"

func TestBoolSumRawStoragePreservesValuesAndNeighbors(t *testing.T) {
	const source = `
typealias Flag = Bool?

enum Status:
    case value(Bool)
    case empty

repr(C) struct Locked:
    flag: Flag
    next: u8

var buffer: [16]u8

func decode(flag: Flag) -> Int:
    match flag:
    case some(value):
        if value:
            return 2
        return 1
    case none:
        return 0

func main() -> Int
uses link:
    if sizeof(Flag) != 1usize || sizeof(Status) != 1usize || sizeof(Locked) != 3usize:
        return 1
    buffer[1] = 81
    unsafe:
        let slot = buffer.ptr as *mut Flag
        let on: Flag = true
        let off: Flag = false
        let missing: Flag = none
        slot.write(on)
        if decode(slot.read()) != 2 || buffer[1] != 81:
            return 2
        slot.write(off)
        if decode(slot.read()) != 1 || buffer[1] != 81:
            return 3
        slot.write(missing)
        if decode(slot.read()) != 0 || buffer[1] != 81:
            return 4
        let enum_slot = buffer.ptr as *mut Status
        enum_slot.write(Status.value(true))
        match enum_slot.read():
        case Status.value(value):
            if !value || buffer[1] != 81:
                return 5
        case _:
            return 6
        enum_slot.write(Status.empty)
        match enum_slot.read():
        case Status.empty:
            if buffer[1] != 81:
                return 7
        case _:
            return 8
        let locked = buffer.ptr as *mut Locked
        locked.write(Locked(flag: off, next: 62))
        let result = locked.read()
        if decode(result.flag) != 1 || result.next != 62 || buffer[2] != 62:
            return 9
    return 0
`
	if output, code := buildAndRun(t, source); code != 0 || output != "" {
		t.Fatalf("run Bool sums: exit %d, output %q", code, output)
	}
}

package stdlib_test

import (
	"runtime"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

const ownedChannelRingSource = `module app
import lib.core.capability as capabilities
import lib.core.sync.mpsc.ring as ring

func main() -> Int uses alloc, capability, io, mem:
    var queue = ring.new<String>(2)
    let memory = capabilities.mem()
    if ring.lock<String>(queue, memory) != 0:
        return 14
    let expected = ring.sequence<String>(queue, memory)
    let first = "a".copy()
    if !ring.push<String>(queue, first):
        return 1
    let second = "bb".copy()
    if !ring.push<String>(queue, second):
        return 2
    let rejected = "full".copy()
    if ring.push<String>(queue, rejected):
        return 3
    let one = ring.pop<String>(queue)
    if let value_one = one:
        if value_one.len != 1:
            return 4
    else:
        return 5
    let third = "ccc".copy()
    if !ring.push<String>(queue, third):
        return 6
    if !ring.close_send<String>(queue):
        return 7
    let closed = "closed".copy()
    if ring.push<String>(queue, closed):
        return 8
    let two = ring.pop<String>(queue)
    if let value_two = two:
        if value_two.len != 2:
            return 9
    else:
        return 10
    let three = ring.pop<String>(queue)
    if let value_three = three:
        if value_three.len != 3:
            return 11
    else:
        return 12
    let empty = ring.pop<String>(queue)
    if let ignored = empty:
        return 13
    let signalled = ring.notify<String>(queue, memory)
    let unlocked = ring.unlock<String>(queue, memory)
    if signalled != 0 || unlocked != 0:
        return 15
    if ring.sequence<String>(queue, memory) != expected + 1:
        return 16
    if ring.wait_change<String>(queue, expected, memory) != 0:
        return 17
    return ring.len<String>(queue)
`

func TestNativeOwnedChannelRing(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, ownedChannelRingSource, lane)
			if err != nil {
				t.Fatal(err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 7)
		})
	}
}

func TestNativeOwnedChannelRingDropsPendingMessages(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = `module app
import lib.core.sync.mpsc.ring as ring

struct Message:
    title: String
    data: []u8

func main() -> Int uses alloc, mem:
    var queue = ring.new<Message>(2)
    let first = Message(title: "one".copy(), data: core.make_u8(5))
    if !ring.push<Message>(queue, first):
        return 1
    let pending = Message(title: "pending".copy(), data: core.make_u8(7))
    if !ring.push<Message>(queue, pending):
        return 2
    ring.close_send<Message>(queue)
    let next = ring.pop<Message>(queue)
    if let message = next:
        if message.title.len != 3 || message.data.len != 5:
            return 3
        return 0
    return 4
`
	path, err := buildVectorFixture(t, source, "optimized")
	if err != nil {
		t.Fatal(err)
	}
	testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 6)
}

func TestNativeChannelRingSupportsPackedValues(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = `module app
import lib.core.sync.mpsc.ring as ring

func main() -> Int uses alloc, mem:
    var invalid = ring.new<Int>(-1)
    if ring.capacity<Int>(invalid) != 0 || ring.push<Int>(invalid, 69):
        return 1
    var queue = ring.new<Int>(1)
    if !ring.push<Int>(queue, 27):
        return 2
    ring.close_send<Int>(queue)
    if ring.push<Int>(queue, 93):
        return 3
    let next = ring.pop<Int>(queue)
    if let value = next:
        return value - 27
    return 4
`
	path, err := buildVectorFixture(t, source, "optimized")
	if err != nil {
		t.Fatal(err)
	}
	run(t, path, 0, "")
}

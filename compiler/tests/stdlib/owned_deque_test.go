package stdlib_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

func TestNativeOwnedDeque(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = `module app
import lib.core.collections.deque as deque
import lib.core.collections.storage as storage

struct Row:
    label: String
    bytes: []u8

func size_at(queue: borrow deque.VecDeque<String>, index: Int) -> Int uses mem:
    let selected = deque.get<String>(queue, index)
    if let item = selected:
        return item.len
    return -1

func exercise(grow: Bool) -> Int uses alloc, mem:
    var queue = deque.new<String>()
    let a: String = "a".copy()
    let b: String = "bb".copy()
    let c: String = "ccc".copy()
    let d: String = "dddd".copy()
    deque.push_front<String>(queue, a)
    deque.push_front<String>(queue, b)
    deque.push_back<String>(queue, c)
    deque.push_back<String>(queue, d)
    if deque.reserve<String>(queue, -1) || queue.len != 4:
        return 1
    if size_at(queue, 0) != 2 || size_at(queue, 3) != 4:
        return 2
    if !grow:
        if deque.clear<String>(queue) != 0 || queue.len != 0:
            return 8
        if size_at(queue, 0) != -1 || size_at(queue, -1) != -1:
            return 9
        let fresh: String = "reused".copy()
        if !deque.push_back<String>(queue, fresh):
            return 10
        return size_at(queue, 0) - 6
    let extra: String = "fives".copy()
    if !deque.push_front<String>(queue, extra) || queue.len != 5:
        return 3
    if size_at(queue, 0) != 5 || size_at(queue, 1) != 2 || size_at(queue, 2) != 1:
        return 4
    if size_at(queue, 3) != 3 || size_at(queue, 4) != 4 || size_at(queue, 5) != -1:
        return 5
    let tail = deque.pop_back<String>(queue)
    let head = deque.pop_front<String>(queue)
    if let end = tail:
        if end.len != 4 || end[0] != 100u8:
            return 6
    else:
        return 6
    if let front = head:
        if front.len != 5 || front[0] != 102u8:
            return 7
    else:
        return 7
    return queue.len - 3

func row_value() -> Row uses alloc, mem:
    var bytes = core.make_u8(1)
    bytes[0] = 73u8
    return Row(label: "row".copy(), bytes: bytes)

func records() -> Int uses alloc, mem:
    var queue = deque.new<Row>()
    let entry = row_value()
    deque.push_front<Row>(queue, entry)
    let selected = deque.pop_back<Row>(queue)
    if let row = selected:
        if row.label.len == 3 && row.bytes.len == 1 && row.bytes[0] == 73u8:
            return queue.len
    return 11

func byte_slices() -> Int uses alloc, mem:
    var queue = deque.new<[]u8>()
    let bytes = core.make_u8(4)
    deque.push_back<[]u8>(queue, bytes)
    let result = deque.pop_front<[]u8>(queue)
    let empty = deque.pop_front<[]u8>(queue)
    if let unexpected = empty:
        return 12
    if let item = result:
        return item.len - 4
    return 13

func grow_by_one() -> Int uses alloc, mem:
    var items = core.collection_new<String>(4)
    let a: String = "one".copy()
    let b: String = "four".copy()
    let c: String = "seven!!".copy()
    items[3] = a
    items[0] = b
    items[1] = c
    if storage.resize_ring<String>(items, 3, 3, 5) != 5:
        return 14
    if items[3].len != 3 || items[4].len != 4 || items[0].len != 7:
        return 15
    return 0

func main() -> Int uses alloc, mem:
    let growth = exercise(true)
    if growth != 0:
        return growth
    let cleared = exercise(false)
    if cleared != 0:
        return cleared
    let record = records()
    if record != 0:
        return record
    let bytes = byte_slices()
    if bytes != 0:
        return bytes
    return grow_by_one()
`
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			// Seven backings and 16 owned leaves. Clearing allocates no backing.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 7+16)
		})
	}
}

const dequePrepareSource = `module app
import lib.core.collections.deque as deque

func prepare(queue: inout deque.VecDeque<String>, spare: Int) -> Int
uses alloc, mem:
    if !deque.reserve<String>(queue, spare):
        return -1
    let cleared = deque.clear<String>(queue)
    return cleared
`

func TestNativeChainedDequeWriteback(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = dequePrepareSource + `
func main() -> Int uses alloc, mem:
    var queue = deque.new<String>()
    let initial = core.string_copy("start")
    if !deque.push_back<String>(queue, initial):
        return 1
    if prepare(queue, -1) != -1 || queue.len != 1:
        return 2
    if prepare(queue, 12) != 0 || queue.len != 0:
        return 3
    let next = core.string_copy("next")
    if !deque.push_back<String>(queue, next):
        return 4
    if prepare(queue, 0) != 0 || queue.len != 0:
        return 5
    let later = core.string_copy("end")
    if !deque.push_back<String>(queue, later):
        return 6
    let popped = deque.pop_back<String>(queue)
    if let item = popped:
        if item.len == 3:
            return 0
    return 7
`
	for _, lane := range []string{"normal", "optimized"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 2+3)
		})
	}
}

func TestOwnedDequeRejectsChangesWithLiveElement(t *testing.T) {
	const prefix = dequePrepareSource + `
func main() -> Int uses alloc, mem:
    var queue = deque.new<String>()
    let first: String = "owned".copy()
    deque.push_back<String>(queue, first)
    let view = deque.get<String>(queue, 0)
`
	const suffix = `    if let item = view:
        return item.len - 5
    return 1
`
	for _, row := range []struct{ name, mutation string }{
		{"reserve", "    deque.reserve<String>(queue, 4)\n"},
		{"pop", "    let taken = deque.pop_front<String>(queue)\n"},
		{"clear", "    deque.clear<String>(queue)\n"},
		{"chained writeback", "    prepare(queue, 4)\n"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := buildVectorFixture(t, prefix+row.mutation+suffix, "normal")
			want := "no disjoint-owner proof"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q, got %v", want, err)
			}
		})
	}
}

func TestNativeCollectionDropSpanChecksBounds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native span checks require Linux x86-64")
	}
	const source = `module app

func main() -> Int uses alloc, mem:
    var values = core.collection_new<String>(2)
    let label: String = "live".copy()
    values[1] = label
    core.__collection_drop_span_internal(values, START, COUNT)
    return values[1].len - 4
`
	for _, row := range []struct {
		name, start, count string
		exit               int
	}{
		{"drop preceding slot", "0", "1", 0},
		{"empty span at end", "2", "0", 0},
		{"negative start", "-1", "1", 1},
		{"negative count", "1", "-1", 1},
		{"start past end", "3", "0", 1},
		{"span past end", "1", "2", 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			body := strings.NewReplacer("START", row.start, "COUNT", row.count).Replace(source)
			path, err := buildVectorFixture(t, body, "normal")
			if err != nil {
				t.Fatal(err)
			}
			if row.exit == 0 {
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 2)
			} else {
				run(t, path, row.exit, "")
			}
		})
	}
}

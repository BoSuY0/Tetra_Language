package memory_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"tetra_language/compiler"
)

// collectionNestedStructCarrierPrefixV14 puts a struct whose field is an enum
// collection into a local `[]Bag` slot after one enum element was put into it.
const collectionNestedStructCarrierPrefixV14 = `enum Packet:
    case text(String)
    case empty
struct Bag:
    values: []Packet
    mark: Int
func step(i: Int) -> Int uses alloc, mem:
    var bags: []Bag = core.collection_new<Bag>(2)
    var values: []Packet = core.collection_new<Packet>(2)
    let packet: Packet = Packet.text("abc".copy())
    values[0] = packet
    let bag: Bag = Bag(values: values, mark: 3)
    bags[0] = bag
`

// collectionNestedStructCarrierRowsV14 take a struct carrier element out of a
// local `[]Bag` and then take an enum element out of its collection field.
var collectionNestedStructCarrierRowsV14 = []nativeLaneRowV13{
	{"recursive_enum_collections_02", 3, collectionNestedStructCarrierPrefixV14 +
		`    let moved: Bag = bags[0]
    let value: Packet = moved.values[0]
    match value:
    case Packet.text(text):
        return text.len + moved.mark - 6
    case Packet.empty:
        return 1
` + collectionNestedLoopMainV13},
	{"struct_carrier_put_back", 3, collectionNestedStructCarrierPrefixV14 +
		`    let moved: Bag = bags[0]
    bags[1] = moved
    let again: Bag = bags[1]
    let value: Packet = again.values[0]
    match value:
    case Packet.text(text):
        return text.len + again.mark - 6
    case Packet.empty:
        return 1
` + collectionNestedLoopMainV13},
	{"struct_carrier_untouched_field", 3, collectionNestedStructCarrierPrefixV14 +
		`    let moved: Bag = bags[0]
    return moved.mark - 3
` + collectionNestedLoopMainV13},
	{"struct_carrier_two_fields", 5, `enum Packet:
    case text(String)
    case empty
struct Pair:
    left: []Packet
    right: []Packet
    mark: Int
func step(i: Int) -> Int uses alloc, mem:
    var pairs: []Pair = core.collection_new<Pair>(2)
    var left: []Packet = core.collection_new<Packet>(2)
    var right: []Packet = core.collection_new<Packet>(2)
    let a: Packet = Packet.text("abc".copy())
    let b: Packet = Packet.text("de".copy())
    left[0] = a
    right[1] = b
    let pair: Pair = Pair(left: left, right: right, mark: 1)
    pairs[0] = pair
    let moved: Pair = pairs[0]
    let x: Packet = moved.right[1]
    match x:
    case Packet.text(text):
        return text.len + moved.mark - 3
    case Packet.empty:
        return 1
` + collectionNestedLoopMainV13},
}

func TestCollectionNestedStructCarrierNativeV14(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, collectionNestedStructCarrierRowsV14)
}

// TestCollectionNestedStructCarrierRefusalV14 keeps v2 refusing reads that
// alias a carrier slot and moves of a struct carrier field.
func TestCollectionNestedStructCarrierRefusalV14(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, body, diagnostic string }{
		{"aliasing_field_read", `    let view: []Packet = bags[0].values
    return 0
`, "nested collection field extraction requires a proved element take"},
		{"aliasing_element_take", `    let value: Packet = bags[0].values[0]
    match value:
    case Packet.text(text):
        return text.len - 3
    case Packet.empty:
        return 1
`, "nested collection index requires a locally initialized stable slot"},
		{"partial_field_move", `    let moved: Bag = bags[0]
    let view: []Packet = moved.values
    return 0
`, "nested collection field extraction requires a proved element take"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "main.tetra")
			source := strings.ReplaceAll(
				collectionNestedStructCarrierPrefixV14+test.body+collectionNestedLoopMainV13,
				"ITERATIONS", "8",
			)
			if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := compiler.BuildFileWithStatsOpt(
				input, filepath.Join(dir, "program"), "linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("v2 build = %v; want %q", err, test.diagnostic)
			}
		})
	}
}

// collectionNestedStructCarrierEdgeRowsV15 cover the edge paths of the V14
// struct carrier slots: a take in one branch arm only, and throws before and
// after the take with the catch in the caller. Each iteration births the
// carrier collection, the enum collection and one String payload.
var collectionNestedStructCarrierEdgeRowsV15 = []nativeLaneRowV13{
	{"take_in_branch", 3, collectionNestedStructCarrierPrefixV14 + `    if i > 500:
        let moved: Bag = bags[0]
        return moved.mark - 3
    return 0
` + collectionNestedLoopMainV13},
	{"throw_after_put", 3, `enum Packet:
    case text(String)
    case empty
struct Bag:
    values: []Packet
    mark: Int
enum Failure:
    case stopped
func run(i: Int) -> Int throws Failure uses alloc, mem:
    var bags: []Bag = core.collection_new<Bag>(2)
    var values: []Packet = core.collection_new<Packet>(2)
    let packet: Packet = Packet.text("abc".copy())
    values[0] = packet
    let bag: Bag = Bag(values: values, mark: 3)
    bags[0] = bag
    if i % 2 == 0:
        throw Failure.stopped
    let moved: Bag = bags[0]
    if i % 3 == 0:
        throw Failure.stopped
    let value: Packet = moved.values[0]
    match value:
    case Packet.text(text):
        return text.len - 3
    case Packet.empty:
        return 1
func step(i: Int) -> Int uses alloc, mem:
    return catch run(i):
    case Failure.stopped:
        0
` + collectionNestedLoopMainV13},
}

func TestCollectionNestedStructCarrierEdgeNativeV15(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, collectionNestedStructCarrierEdgeRowsV15)
}

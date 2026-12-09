package memory_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler"
)

// collectionNestedMatchTakeRowsV13 take an inner collection out of its outer
// owner, take the enum element out of the inner one and match on it. Row _04
// also replaces the inner element twice before the move.
var collectionNestedMatchTakeRowsV13 = []nativeLaneRowV13{
	{"recursive_enum_collections_01", 3, `enum Packet:
    case bytes([]u8)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][]Packet = core.collection_new<[]Packet>(2)
    var inner: []Packet = core.collection_new<Packet>(2)
    let packet: Packet = Packet.bytes(core.make_u8(4096))
    inner[0] = packet
    outer[0] = inner
    let moved: []Packet = outer[0]
    let value: Packet = moved[0]
    match value:
    case Packet.bytes(bytes):
        return bytes.len - 4096
    case Packet.empty:
        return 1
` + collectionNestedLoopMainV13},
	{"recursive_enum_collections_04", 4, `enum Packet:
    case bytes([]u8)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][]Packet = core.collection_new<[]Packet>(2)
    var inner: []Packet = core.collection_new<Packet>(2)
    inner[0] = Packet.bytes(core.make_u8(4096))
    inner[0] = Packet.empty
    inner[0] = Packet.bytes(core.make_u8(4096))
    outer[0] = inner
    let moved: []Packet = outer[0]
    let value: Packet = moved[0]
    match value:
    case Packet.bytes(bytes):
        return bytes.len - 4096
    case Packet.empty:
        return 1
` + collectionNestedLoopMainV13},
}

// collectionNestedMatchArmRowsV13 put or drop a nested owner inside match arms.
// The arms keep different slots, so the outer release walks whichever slot
// the taken arm filled.
var collectionNestedMatchArmRowsV13 = []nativeLaneRowV13{
	{"nested_match_arm_puts", 2, `enum Mode:
    case fill
    case skip
func pick(i: Int) -> Mode:
    if i % 2 == 0:
        return Mode.fill
    return Mode.skip
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][]u8 = core.collection_new<[]u8>(2)
    let mode: Mode = pick(i)
    match mode:
    case Mode.fill:
        let inner: []u8 = core.make_u8(64)
        outer[0] = inner
    case Mode.skip:
        let other: []u8 = core.make_u8(32)
        outer[1] = other
    return outer.len - 2
` + collectionNestedLoopMainV13},
	{"nested_match_arm_enum_puts", 2, `enum Mode:
    case fill
    case skip
enum Packet:
    case bytes([]u8)
    case empty
func pick(i: Int) -> Mode:
    if i % 2 == 0:
        return Mode.fill
    return Mode.skip
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][]Packet = core.collection_new<[]Packet>(2)
    let mode: Mode = pick(i)
    match mode:
    case Mode.fill:
        let inner: []Packet = core.collection_new<Packet>(2)
        outer[0] = inner
    case Mode.skip:
        let other: []Packet = core.collection_new<Packet>(2)
        outer[1] = other
    return outer.len - 2
` + collectionNestedLoopMainV13},
	{"nested_match_payload_put", 2, `enum Node:
    case blob([]u8)
    case vacant
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][]u8 = core.collection_new<[]u8>(2)
    let node: Node = Node.blob(core.make_u8(64))
    match node:
    case Node.blob(chunk):
        outer[0] = chunk
    case Node.vacant:
        return 1
    return outer.len - 2
` + collectionNestedLoopMainV13},
	{"nested_match_arm_move_or_drop", 2, `enum Mode:
    case fill
    case skip
func pick(i: Int) -> Mode:
    if i % 2 == 0:
        return Mode.fill
    return Mode.skip
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][]u8 = core.collection_new<[]u8>(2)
    let inner: []u8 = core.make_u8(64)
    let mode: Mode = pick(i)
    match mode:
    case Mode.fill:
        outer[0] = inner
    case Mode.skip:
        drop(inner)
    return outer.len - 2
` + collectionNestedLoopMainV13},
}

func TestCollectionNestedMatchArmNativeV13(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, collectionNestedMatchArmRowsV13)
}

func TestCollectionNestedMatchTakeNativeV13(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, collectionNestedMatchTakeRowsV13)
}

// collectionNestedMatchArmMoveOrKeepV13 moves an owned inner collection in one
// arm only. The other arm neither moves nor drops it, so v2 must refuse it.
const collectionNestedMatchArmMoveOrKeepV13 = `enum Mode:
    case fill
    case skip
func pick(i: Int) -> Mode:
    if i % 2 == 0:
        return Mode.fill
    return Mode.skip
func step(i: Int) -> Int uses alloc, mem:
    var outer: [][]u8 = core.collection_new<[]u8>(2)
    let inner: []u8 = core.make_u8(64)
    let mode: Mode = pick(i)
    var kept: Int = 0
    match mode:
    case Mode.fill:
        outer[0] = inner
    case Mode.skip:
        kept = inner.len - 64
    return outer.len - 2 + kept
` + collectionNestedLoopMainV13

func TestCollectionNestedMatchArmRefusalV13(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	source := strings.ReplaceAll(collectionNestedMatchArmMoveOrKeepV13, "ITERATIONS", "8")
	if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		input, filepath.Join(dir, "program"), "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	)
	const want = "owned allocation 'inner' is not released on every path"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("v2 build = %v; want %q", err, want)
	}
}

package memory_test

import "testing"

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

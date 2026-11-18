package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const collectionNestedConsumedObservationSourceV12 = `enum Packet:
    case bytes([]u8)
    case empty
func main() -> Int uses alloc, mem:
    var outer: [][][]Packet = core.collection_new<[][]Packet>(2)
    var middle: [][]Packet = core.collection_new<[]Packet>(2)
    var inner: []Packet = core.collection_new<Packet>(2)
    let packet: Packet = Packet.bytes(core.make_u8(8))
    inner[0] = packet
    middle[0] = inner
    outer[0] = middle
    return outer.len + middle.len + inner.len - 6
`

const collectionNestedOptionalObservationSourceV12 = `enum Packet:
    case text(String)
    case empty
enum Envelope:
    case packet(Packet?)
    case empty
func main() -> Int uses alloc, mem:
    var outer: [][]Envelope = core.collection_new<[]Envelope>(2)
    var inner: []Envelope = core.collection_new<Envelope>(2)
    let packet: Packet = Packet.text("abc".copy())
    let maybe: Packet? = packet
    inner[0] = Envelope.packet(maybe)
    outer[0] = inner
    return outer.len + inner.len - 4
`

const collectionNestedThrowingObservationSourceV12 = `enum Fault:
    case failed
enum Packet:
    case bytes([]u8)
    case empty
func work(i: Int) -> Int throws Fault uses alloc, mem:
    var outer: [][]Packet = core.collection_new<[]Packet>(1)
    var inner: []Packet = core.collection_new<Packet>(1)
    inner[0] = Packet.bytes(core.make_u8(8))
    outer[0] = inner
    if i % 3 == 0:
        throw Fault.failed
    return outer.len + inner.len - 2
func main() -> Int uses alloc, mem:
    return catch work(1):
    case Fault.failed:
        1
`

func checkCollectionNestedConsumedObservationV12(
	t *testing.T,
	source string,
	explicit bool,
) error {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "nested-consumed-observation-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     explicit,
	})
	return err
}

func TestCollectionNestedConsumedLengthAdmissionV12(t *testing.T) {
	for _, source := range []string{
		collectionNestedConsumedObservationSourceV12,
		collectionNestedOptionalObservationSourceV12,
		collectionNestedThrowingObservationSourceV12,
	} {
		if err := checkCollectionNestedConsumedObservationV12(t, source, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkCollectionNestedConsumedObservationV12(
		t, collectionNestedConsumedObservationSourceV12, false,
	); err == nil || !strings.Contains(err.Error(), "slice element type '[][]Packet'") {
		t.Fatalf("default lane check = %v", err)
	}
}

func TestCollectionNestedOptionalOwnerMovesOnceV12(t *testing.T) {
	reused := strings.Replace(
		collectionNestedOptionalObservationSourceV12,
		"    outer[0] = inner\n",
		"    inner[1] = Envelope.packet(maybe)\n    outer[0] = inner\n",
		1,
	)
	err := checkCollectionNestedConsumedObservationV12(t, reused, true)
	if err == nil || !strings.Contains(err.Error(), "used after consume") {
		t.Fatalf("optional owner reuse check = %v", err)
	}
}

func TestCollectionNestedConsumedLengthRequiresLiveSinkV12(t *testing.T) {
	dropped := strings.Replace(
		collectionNestedConsumedObservationSourceV12,
		"    return outer.len + middle.len + inner.len - 6\n",
		"    drop(outer)\n    return middle.len\n",
		1,
	)
	err := checkCollectionNestedConsumedObservationV12(t, dropped, true)
	if err == nil || !strings.Contains(err.Error(), "used after consume") {
		t.Fatalf("dropped sink check = %v", err)
	}
}

func TestCollectionNestedConsumedLengthRejectsPayloadReuseV12(t *testing.T) {
	payload := strings.Replace(
		collectionNestedConsumedObservationSourceV12,
		"    return outer.len + middle.len + inner.len - 6\n",
		"    let moved: [][]Packet = outer[0]\n    return middle.len + moved.len\n",
		1,
	)
	err := checkCollectionNestedConsumedObservationV12(t, payload, true)
	if err == nil || !strings.Contains(err.Error(), "used after consume") {
		t.Fatalf("payload reuse check = %v", err)
	}
}

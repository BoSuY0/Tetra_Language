package semantics

import (
	"reflect"
	"strings"
	"testing"
)

const actorPayloadConsumeSourceV1 = `
struct Box:
    bytes: []u8
func transmit(target: ActorRef<Box>, value: consume Box) -> SendResult<Box> uses actors:
    return send_typed(target, value)
func sender(target: ActorRef<Box>, bytes: consume []u8) -> SendResult<Box> uses actors:
    let box = Box(bytes: bytes)
    return transmit(target, box)
func main() -> Int:
    return 0
`

func TestActorStaticABIPayloadConsumeContract(t *testing.T) {
	checked, err := checkActorStaticABISource(t, actorPayloadConsumeSourceV1)
	if err != nil {
		t.Fatal(err)
	}
	sig := checked.FuncSigs["transmit"]
	derived, supported, err := aggregateAllocationReleaseV1("Box", checked.Types)
	if err != nil || !supported || len(sig.ParamReleaseDescriptors) != 2 ||
		!reflect.DeepEqual(sig.ParamReleaseDescriptors[1], derived.Root) {
		t.Fatalf("payload lost its canonical consume root: %+v, %v", sig, err)
	}
	if sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatal("payload contract silently removed the aggregate native cleanup quarantine")
	}
}

func TestActorStaticABIPayloadConsumeGenericWrapper(t *testing.T) {
	source := strings.Replace(actorPayloadConsumeSourceV1,
		"func transmit(target: ActorRef<Box>, value: consume Box) -> SendResult<Box>",
		"func transmit<T>(target: ActorRef<T>, value: consume T) -> SendResult<T>", 1)
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIPayloadConsumeRejectsBorrowedConstructor(t *testing.T) {
	source := strings.Replace(actorPayloadConsumeSourceV1,
		"Box(bytes: bytes)", "Box(bytes: bytes.borrow())", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil {
		t.Fatal("borrowed message acquired declared consume allocation authority")
	}
}

func TestActorStaticABIPayloadConsumeCannotUseUnqualifiedInput(t *testing.T) {
	source := strings.Replace(actorPayloadConsumeSourceV1, "value: consume Box", "value: Box", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil {
		t.Fatal("an ordinary Box parameter acquired owning allocation authority")
	}
}

func TestActorStaticABIPayloadConsumeDirectDrop(t *testing.T) {
	checked, err := checkActorStaticABISource(t, `
struct Box:
    bytes: []u8
func dispose(box: consume Box) -> Int uses mem:
    drop(box.bytes)
    return 0
func main() -> Int uses alloc, mem:
    let bytes = core.make_u8(1)
    let box = Box(bytes: bytes)
    return dispose(box)
`)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dispose", "main"} {
		if checked.FuncSigs[name].ReleaseLifecycleUnsupported !=
			ReleaseLifecycleUnsupportedAggregateTransferV1 {
			t.Fatalf("non-actor %s lost its aggregate cleanup quarantine", name)
		}
	}
}

func TestActorStaticABIPayloadConsumeOptional(t *testing.T) {
	for _, value := range []string{"bytes", "none"} {
		source := `
func dispose(value: consume []u8?) -> Int uses mem:
    if let bytes = value:
        drop(bytes)
    return 0
func main() -> Int uses alloc, mem:
    let bytes = core.make_u8(1)
    let maybe: []u8? = VALUE
    return dispose(maybe)
`
		source = strings.Replace(source, "VALUE", value, 1)
		if _, err := checkActorStaticABISource(t, source); err != nil {
			t.Fatalf("optional %s: %v", value, err)
		}
	}
}

func TestActorStaticABIPayloadConsumeEnum(t *testing.T) {
	for _, value := range []string{"Message.data(bytes)", "Message.empty"} {
		source := `
enum Message:
    case data([]u8)
    case empty
func dispose(value: consume Message) -> Int uses mem:
    match value:
        case Message.data(bytes):
            drop(bytes)
            return 1
        case Message.empty:
            return 0
func main() -> Int uses alloc, mem:
    let bytes = core.make_u8(1)
    let message = VALUE
    return dispose(message)
`
		source = strings.Replace(source, "VALUE", value, 1)
		if _, err := checkActorStaticABISource(t, source); err != nil {
			t.Fatalf("enum %s: %v", value, err)
		}
	}
}

func TestActorStaticABIPayloadConsumeCallbackNeedsABI(t *testing.T) {
	source := `
struct Box:
    bytes: []u8
func dispose(value: consume Box) -> Int uses mem:
    drop(value.bytes)
    return 0
func invoke(bytes: consume []u8, dispose: fn(consume Box) -> Int uses mem) -> Int uses mem:
    let box = Box(bytes: bytes)
    return dispose(box)
func main() -> Int:
    return 0
`
	if _, err := checkActorStaticABISource(t, source); err == nil ||
		!strings.Contains(err.Error(), "authenticated function-type release ABI") {
		t.Fatalf("callback borrowed an unrelated aggregate cleanup contract: %v", err)
	}
}

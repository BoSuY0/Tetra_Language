package semantics

import (
	"strings"
	"testing"
)

const actorReturnedSliceSourceV1 = `
func transmit(target: ActorRef<[]u8>, value: consume []u8) -> Int uses actors, mem:
    let result = send_typed(target, value)
    match result:
        case SendResult<[]u8>.sent:
            return 0
        case SendResult<[]u8>.not_sent(reason, detail, returned):
            drop(returned)
            return detail
        case SendResult<[]u8>.delivery_indeterminate(returned):
            drop(returned)
            return 1
func main() -> Int:
    return 0
`

func TestActorStaticABIReturnedSliceOwnsAllocation(t *testing.T) {
	for _, slice := range []string{"[]u8", "[]u16", "[]i32", "[]bool"} {
		source := strings.ReplaceAll(actorReturnedSliceSourceV1, "[]u8", slice)
		if _, err := checkActorStaticABISource(t, source); err != nil {
			t.Fatalf("%s returned ownership: %v", slice, err)
		}
	}
}

func TestActorStaticABIReturnedSliceCannotBeDroppedTwice(t *testing.T) {
	source := strings.Replace(actorReturnedSliceSourceV1, "            drop(returned)",
		"            drop(returned)\n            drop(returned)", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil ||
		!strings.Contains(err.Error(), "consum") {
		t.Fatalf("returned allocation was dropped twice: %v", err)
	}
}

func TestActorStaticABIReturnedSliceDoesNotRestoreInput(t *testing.T) {
	source := strings.Replace(actorReturnedSliceSourceV1, "            drop(returned)",
		"            drop(value)", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil ||
		!strings.Contains(err.Error(), "consum") {
		t.Fatalf("failed send revived consumed input: %v", err)
	}
}

func TestActorStaticABIReturnedSliceBorrowedConstructorIsNotOwner(t *testing.T) {
	source := strings.Replace(actorReturnedSliceSourceV1, "value: consume []u8",
		"value: borrow []u8", 1)
	source = strings.Replace(source, "send_typed(target, value)",
		"SendResult<[]u8>.delivery_indeterminate(value.borrow())", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil ||
		!strings.Contains(err.Error(), "owned allocation") {
		t.Fatalf("source result constructor invented allocation authority: %v", err)
	}
}

func TestActorStaticABIReturnedSliceAliasesKeepAuthority(t *testing.T) {
	source := strings.Replace(actorReturnedSliceSourceV1, "    match result:",
		"    let duplicate = result\n    match duplicate:", 1)
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIReturnedSliceDirectMatchKeepsAuthority(t *testing.T) {
	source := strings.Replace(actorReturnedSliceSourceV1,
		"    let result = send_typed(target, value)\n    match result:",
		"    match send_typed(target, value):", 1)
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIReturnedSliceNestedStruct(t *testing.T) {
	source := `
struct Box:
    bytes: []u8
func transmit(target: ActorRef<Box>, source: consume []u8) -> Int uses actors, mem:
    let box = Box(bytes: source)
    let result = send_typed(target, box)
    match result:
        case SendResult<Box>.sent:
            return 0
        case SendResult<Box>.not_sent(reason, detail, returned):
            drop(returned.bytes)
            return detail
        case SendResult<Box>.delivery_indeterminate(returned):
            drop(returned.bytes)
            return 1
func main() -> Int:
    return 0
`
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
	misuse := strings.Replace(source, "            drop(returned.bytes)",
		"            drop(source)", 1)
	if _, err := checkActorStaticABISource(t, misuse); err == nil ||
		!strings.Contains(err.Error(), "consum") {
		t.Fatalf("aggregate send did not invalidate source allocation alias: %v", err)
	}
}

func TestActorStaticABIReturnedSliceAliasesCannotDuplicateOwner(t *testing.T) {
	first := `
    let result = send_typed(target, value)
    let duplicate = result
    match duplicate:
        case SendResult<[]u8>.sent:
            let ignored = 0
        case SendResult<[]u8>.not_sent(reason, detail, returned):
            drop(returned)
        case SendResult<[]u8>.delivery_indeterminate(returned):
            drop(returned)
`
	source := strings.Replace(actorReturnedSliceSourceV1,
		"    let result = send_typed(target, value)\n", first, 1)
	if _, err := checkActorStaticABISource(t, source); err == nil ||
		!strings.Contains(err.Error(), "consum") {
		t.Fatalf("result alias allowed a second allocation release: %v", err)
	}
}

func TestActorStaticABIReturnedSliceOverwrittenWithBorrowedResult(t *testing.T) {
	source := strings.Replace(actorReturnedSliceSourceV1,
		"value: consume []u8", "value: consume []u8, view: borrow []u8", 1)
	source = strings.Replace(source, "    let result = send_typed(target, value)",
		"    var result = send_typed(target, value)\n"+
			"    result = SendResult<[]u8>.delivery_indeterminate(view.borrow())", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil {
		t.Fatal("borrowed overwrite retained allocation release authority")
	}
}

func TestActorStaticABIReturnedSliceNestedOptional(t *testing.T) {
	source := `
func transmit(target: ActorRef<[]u8?>, value: consume []u8) -> Int uses actors, mem:
    let maybe: []u8? = value
    let result = send_typed(target, maybe)
    match result:
        case SendResult<[]u8?>.sent:
            return 0
        case SendResult<[]u8?>.not_sent(reason, detail, returned):
            if let bytes = returned:
                drop(bytes)
            return detail
        case SendResult<[]u8?>.delivery_indeterminate(returned):
            if let bytes = returned:
                drop(bytes)
            return 1
func main() -> Int:
    return 0
`
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
	misuse := strings.Replace(source, "                drop(bytes)",
		"                drop(value)", 1)
	if _, err := checkActorStaticABISource(t, misuse); err == nil ||
		!strings.Contains(err.Error(), "consum") {
		t.Fatalf("optional send did not invalidate source allocation: %v", err)
	}
}

func TestActorStaticABIReturnedSliceNestedEnum(t *testing.T) {
	source := `
enum Message:
    case data([]u8)
    case empty
func transmit(target: ActorRef<Message>, value: consume []u8) -> Int uses actors, mem:
    let message = Message.data(value)
    let result = send_typed(target, message)
    match result:
        case SendResult<Message>.sent:
            return 0
        case SendResult<Message>.not_sent(reason, detail, returned):
            match returned:
                case Message.data(bytes):
                    drop(bytes)
                case Message.empty:
                    let ignored = 0
            return detail
        case SendResult<Message>.delivery_indeterminate(returned):
            match returned:
                case Message.data(bytes):
                    drop(bytes)
                case Message.empty:
                    let ignored_indeterminate = 0
            return 1
func main() -> Int:
    return 0
`
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIReturnedSliceConditionalDropJoinsOwnership(t *testing.T) {
	source := strings.Replace(actorReturnedSliceSourceV1,
		"value: consume []u8", "value: consume []u8, release: Bool", 1)
	source = strings.Replace(source, "            drop(returned)",
		"            if release:\n                drop(returned)\n"+
			"            let observed = returned.len", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil ||
		!strings.Contains(err.Error(), "consum") {
		t.Fatalf("conditional drop did not join allocation ownership: %v", err)
	}
}

func TestActorStaticABIReturnedSliceMoveSurvivesSourceReassignment(t *testing.T) {
	source := strings.Replace(actorReturnedSliceSourceV1,
		"value: consume []u8", "value: consume []u8, next: consume []u8", 1)
	source = strings.Replace(source, "    let result = send_typed(target, value)", `
    var result = send_typed(target, value)
    let moved = result
    result = send_typed(target, next)
    match moved:
        case SendResult<[]u8>.sent:
            let saw_sent = 0
        case SendResult<[]u8>.not_sent(reason, detail, bytes):
            drop(bytes)
        case SendResult<[]u8>.delivery_indeterminate(bytes):
            drop(bytes)
`, 1)
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatalf("moving the old result affected the new result allocation: %v", err)
	}
}

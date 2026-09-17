package semantics

import (
	"reflect"
	"strings"
	"testing"
)

const actorConsumeResultSourceV1 = `
func dispose(result: consume SendResult<[]u8>) -> Int uses mem:
    match result:
        case SendResult<[]u8>.sent:
            return 0
        case SendResult<[]u8>.not_sent(reason, detail, returned):
            drop(returned)
            return detail
        case SendResult<[]u8>.delivery_indeterminate(returned):
            drop(returned)
            return 1
func transmit(target: ActorRef<[]u8>, value: consume []u8) -> Int uses actors, mem:
    let result = send_typed(target, value)
    return dispose(result)
func main() -> Int:
    return 0
`

func TestActorStaticABIConsumeResultRelease(t *testing.T) {
	checked, err := checkActorStaticABISource(t, actorConsumeResultSourceV1)
	if err != nil {
		t.Fatal(err)
	}
	sig := checked.FuncSigs["dispose"]
	derived, supported, err := actorResultReleaseV1(sig.ParamTypes[0], checked.Types)
	if err != nil || !supported || len(sig.ParamReleaseDescriptors) != 1 ||
		!reflect.DeepEqual(sig.ParamReleaseDescriptors[0], derived.Root) {
		t.Fatalf("consume declaration lost its exact release contract: %+v, %v", sig, err)
	}
}

func TestActorStaticABIConsumeResultRejectsBorrowedPayload(t *testing.T) {
	source := strings.Replace(actorConsumeResultSourceV1,
		"let result = send_typed(target, value)",
		"let result = SendResult<[]u8>.delivery_indeterminate(value.borrow())", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil {
		t.Fatal("borrowed constructor payload acquired incoming allocation authority")
	}
}

func TestActorStaticABIConsumeResultConstructors(t *testing.T) {
	for _, constructor := range []string{
		"SendResult<[]u8>.sent",
		"SendResult<[]u8>.delivery_indeterminate(value)",
		"SendResult<[]u8>.not_sent(SendFailure.mailbox_full, 0, value)",
	} {
		t.Run(constructor, func(t *testing.T) {
			source := strings.Replace(actorConsumeResultSourceV1,
				"send_typed(target, value)", constructor, 1)
			if _, err := checkActorStaticABISource(t, source); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestActorStaticABIConsumeResultGeneric(t *testing.T) {
	source := strings.Replace(actorConsumeResultSourceV1,
		"func dispose(result: consume SendResult<[]u8>)", "func dispose<T>(result: consume T)", 1)
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIConsumeResultConsumesConstructorSource(t *testing.T) {
	source := strings.Replace(actorConsumeResultSourceV1,
		"send_typed(target, value)", "SendResult<[]u8>.delivery_indeterminate(value)", 1)
	source = strings.Replace(source, "return dispose(result)",
		"let first = dispose(result)\n    drop(value)\n    return first", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil {
		t.Fatal("consuming the aggregate left its owning constructor source usable")
	}
}

func TestActorStaticABIConsumeResultControlFlow(t *testing.T) {
	for name, body := range map[string]string{
		"branch reuse": "if value.len > 0:\n        let first = dispose(result)\n" +
			"    return dispose(result)",
		"loop reuse": "while value.len > 0:\n        let first = dispose(result)\n    return 0",
		"borrow overwrite": "result = " +
			"SendResult<[]u8>.delivery_indeterminate(value.borrow())\n    return dispose(result)",
	} {
		t.Run(name, func(t *testing.T) {
			source := strings.Replace(actorConsumeResultSourceV1,
				"let result = send_typed(target, value)",
				"var result = SendResult<[]u8>.sent", 1)
			source = strings.Replace(source, "return dispose(result)", body, 1)
			if _, err := checkActorStaticABISource(t, source); err == nil {
				t.Fatal("control flow restored unavailable allocation authority")
			}
		})
	}
}

func TestActorStaticABIConsumeResultRejectsReuse(t *testing.T) {
	source := strings.Replace(actorConsumeResultSourceV1, "return dispose(result)",
		"let first = dispose(result)\n    return dispose(result)", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil {
		t.Fatal("consumed aggregate was accepted a second time")
	}
}

func TestActorStaticABIConsumeResultBorrowCannotDrop(t *testing.T) {
	source := strings.Replace(actorConsumeResultSourceV1,
		"result: consume", "result: borrow", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil {
		t.Fatal("borrow declaration acquired cleanup authority")
	}
}

func TestActorStaticABIConsumeResultCallbackRequiresABI(t *testing.T) {
	source := strings.Replace(actorConsumeResultSourceV1,
		"value: consume []u8) -> Int uses actors, mem:",
		"value: consume []u8, dispose: fn(consume SendResult<[]u8>) -> Int uses mem) -> "+
			"Int uses actors, mem:", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil ||
		!strings.Contains(err.Error(), "authenticated function-type release ABI") {
		t.Fatalf("callback borrowed the named function's consume contract: %v", err)
	}
}

func TestActorStaticABIConsumeResultImportedContract(t *testing.T) {
	checked, err := checkActorStaticABISource(t, actorConsumeResultSourceV1)
	if err != nil {
		t.Fatal(err)
	}
	sig := checked.FuncSigs["dispose"]
	sig.ReleaseContractLocal = false
	if _, err := actorConsumeReleaseRootV1(sig, 0, checked.Types); err != nil {
		t.Fatal(err)
	}
	sig.ParamReleaseDescriptors = nil
	if _, err := actorConsumeReleaseRootV1(sig, 0, checked.Types); err == nil {
		t.Fatal("imported consume declaration minted a missing contract")
	}
	wrong, err := deriveSemanticOwnedAllocationSliceDescriptor("[]u8")
	if err != nil {
		t.Fatal(err)
	}
	sig.ParamReleaseDescriptors = cloneSemanticReleaseRefs(nil, 1)
	sig.ParamReleaseDescriptors[0] = wrong.Root
	for _, local := range []bool{false, true} {
		sig.ReleaseContractLocal = local
		if _, err := actorConsumeReleaseRootV1(sig, 0, checked.Types); err == nil {
			t.Fatalf("local=%v accepted a mismatched aggregate descriptor", local)
		}
	}
}

func TestActorStaticABIConsumeResultRequiresUniqueLeaves(t *testing.T) {
	source := `
struct Pair:
    first: []u8
    second: []u8
func dispose(result: consume SendResult<Pair>) -> Int uses mem:
    match result:
        case SendResult<Pair>.sent:
            return 0
        case SendResult<Pair>.not_sent(reason, detail, returned):
            drop(returned.first)
            drop(returned.second)
            return detail
        case SendResult<Pair>.delivery_indeterminate(returned):
            drop(returned.first)
            drop(returned.second)
            return 1
func transmit(value: consume []u8, other: consume []u8) -> Int uses mem:
    let pair = Pair(first: value, second: other)
    let result = SendResult<Pair>.delivery_indeterminate(pair)
    return dispose(result)
func main() -> Int:
    return 0
`
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
	duplicate := strings.Replace(source, "second: other)", "second: value)", 1)
	if _, err := checkActorStaticABISource(t, duplicate); err == nil ||
		!strings.Contains(err.Error(), "owned allocation authority") {
		t.Fatalf("two live cleanup leaves acquired the same allocation: %v", err)
	}
}

func TestActorStaticABIConsumeResultLeafExclusivity(t *testing.T) {
	for _, row := range []struct {
		left, right string
		coexist     bool
	}{
		{"$case1.payload0", "$case2.payload0", false},
		{"$case1.payload0.$case0.payload0", "$case1.payload0.$case1.payload0", false},
		{"$case1.payload0.first", "$case1.payload0.second", true},
		{"first.$case0.payload0", "second.$case1.payload0", true},
	} {
		if got := allocationLeavesCanCoexistV1(row.left, row.right); got != row.coexist {
			t.Errorf("%s, %s: coexist=%v, want %v", row.left, row.right, got, row.coexist)
		}
	}
}

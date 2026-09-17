package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func actorWrappedSliceSourceV1(wrapper string) string {
	return wrapper + strings.Replace(actorReturnedSliceSourceV1,
		"send_typed(target, value)", "wrapped(target, value)", 1)
}

func TestActorStaticABIAggregateReleaseAcrossFunction(t *testing.T) {
	source := actorWrappedSliceSourceV1(`
func wrapped(target: ActorRef<[]u8>, value: consume []u8) -> SendResult<[]u8> uses actors:
    return send_typed(target, value)
`)
	checked, err := checkActorStaticABISource(t, source)
	if err != nil {
		t.Fatal(err)
	}
	ref := checked.FuncSigs["wrapped"].ReturnReleaseDescriptor
	if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete {
		t.Fatal("wrapper lacks an authenticated aggregate release root")
	}
	for _, descriptor := range checked.ReleaseDescriptors {
		if descriptor.ID != ref.DescriptorID {
			continue
		}
		if descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			descriptor.Layout.Arity != 3 || len(descriptor.Children) != 2 {
			t.Fatalf("SendResult cleanup lost variant structure: %+v", descriptor)
		}
		for _, child := range descriptor.Children {
			if len(child.Guards) != 1 ||
				child.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq {
				t.Fatalf("failure cleanup lacks an active-variant guard: %+v", child)
			}
		}
		return
	}
	t.Fatal("wrapper release root is absent from the descriptor pool")
}

func TestActorStaticABIAggregateReleaseAcrossRecursiveWrapper(t *testing.T) {
	source := actorWrappedSliceSourceV1(`
func wrapped(target: ActorRef<[]u8>, value: consume []u8) -> SendResult<[]u8> uses actors:
    return recursive(target, value, 1)
func recursive(target: ActorRef<[]u8>, value: consume []u8, depth: Int) ->
SendResult<[]u8> uses actors:
    if depth <= 0:
        return send_typed(target, value)
    return recursive(target, value, depth - 1)
`)
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIAggregateReleaseRejectsBorrowedWrapper(t *testing.T) {
	source := actorWrappedSliceSourceV1(`
func wrapped(target: ActorRef<[]u8>, value: borrow []u8) -> borrow SendResult<[]u8>:
    return SendResult<[]u8>.delivery_indeterminate(value.borrow())
`)
	if _, err := checkActorStaticABISource(t, source); err == nil {
		t.Fatal("borrowed wrapper acquired allocation cleanup authority")
	}
}

func TestActorStaticABIAggregateReleaseInactiveVariantNeedsNoOwner(t *testing.T) {
	source := actorWrappedSliceSourceV1(`
func wrapped(target: ActorRef<[]u8>, value: consume []u8) -> SendResult<[]u8>
uses actors, mem:
    if value.len == 0:
        drop(value)
        return SendResult<[]u8>.sent
    return send_typed(target, value)
`)
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIAggregateReleaseUnknownInputCannotMintContract(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
struct Box:
    bytes: []u8
func wrapped(target: ActorRef<Box>, value: Box) -> SendResult<Box> uses actors:
    return send_typed(target, value)
func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "owned allocation authority") {
		t.Fatalf("unproved aggregate input minted an owning result contract: %v", err)
	}
}

func TestActorStaticABIAggregateReleaseRejectsBorrowedReturnBranch(t *testing.T) {
	source := actorWrappedSliceSourceV1(`
func wrapped(target: ActorRef<[]u8>, value: consume []u8) -> SendResult<[]u8> uses actors:
    if value.len == 0:
        return SendResult<[]u8>.delivery_indeterminate(value.borrow())
    return send_typed(target, value)
`)
	if _, err := checkActorStaticABISource(t, source); err == nil {
		t.Fatal("one borrowed return branch acquired an owning aggregate contract")
	}
}

func TestActorStaticABIAggregateReleaseAcrossGenericWrapper(t *testing.T) {
	source := actorWrappedSliceSourceV1(`
func wrapped<M>(target: ActorRef<M>, value: consume M) -> SendResult<M> uses actors:
    return send_typed(target, value)
`)
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIAggregateReleaseBindsCheckedLayout(t *testing.T) {
	root := func(field, padding string) string {
		t.Helper()
		checked, err := checkActorStaticABISource(t, padding+
			"struct Box:\n    "+field+": []u8\nfunc main() -> Int:\n    return 0\n")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ensureTypeInfo("SendResult<Box>", checked.Types); err != nil {
			t.Fatal(err)
		}
		derived, supported, err := actorResultReleaseV1("SendResult<Box>", checked.Types)
		if err != nil || !supported || derived.Root == nil {
			t.Fatalf("derive checked layout: supported=%v, error=%v", supported, err)
		}
		return derived.Root.DescriptorID
	}
	first := root("bytes", "")
	if first != root("bytes", "\n\n") {
		t.Fatal("source positions changed the release contract")
	}
	if first == root("renamed", "") {
		t.Fatal("equal slot counts erased a changed payload layout")
	}
}

func TestActorStaticABIAggregateReleaseRejectsMismatchedDescriptor(t *testing.T) {
	checked, err := checkActorStaticABISource(t, actorWrappedSliceSourceV1(`
func wrapped(target: ActorRef<[]u8>, value: consume []u8) -> SendResult<[]u8> uses actors:
    return send_typed(target, value)
`))
	if err != nil {
		t.Fatal(err)
	}
	sig := checked.FuncSigs["wrapped"]
	sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(sig.ParamReleaseDescriptors[1])
	checked.FuncSigs["wrapped"] = sig
	if actorResultHasReleaseContractV1(sig, checked.Types) {
		t.Fatal("a slice descriptor was accepted as an enum release contract")
	}
	if err := populateActorResultReleaseContractsV1(checked); err == nil ||
		!strings.Contains(err.Error(), "ACTV1013") {
		t.Fatalf("mismatched aggregate release root was accepted: %v", err)
	}
}

func TestActorStaticABIAggregateReleaseCannotUseShadowedFunctionContract(t *testing.T) {
	source := strings.Replace(actorReturnedSliceSourceV1,
		"func transmit(target: ActorRef<[]u8>, value: consume []u8) -> Int uses actors, mem:",
		"func inspect(wrapped: fn() -> SendResult<[]u8>) -> Int uses mem:", 1)
	source = strings.Replace(source, "send_typed(target, value)", "wrapped()", 1)
	source = `
func wrapped() -> SendResult<[]u8> uses alloc, mem:
    let value = core.make_u8(1)
    return SendResult<[]u8>.delivery_indeterminate(value)
` + source
	if _, err := checkActorStaticABISource(t, source); err == nil ||
		!strings.Contains(err.Error(), "owned allocation authority") {
		t.Fatalf("callback borrowed the unrelated named function's release contract: %v", err)
	}
}

func TestActorStaticABIAggregateReleaseFunctionValueNeedsItsOwnABI(t *testing.T) {
	source := actorWrappedSliceSourceV1(`
func wrapped(target: ActorRef<[]u8>, value: consume []u8) -> SendResult<[]u8> uses actors:
    return send_typed(target, value)
`)
	source = strings.Replace(source, "    let result = wrapped(target, value)",
		"    let callback: fn(ActorRef<[]u8>, consume []u8) -> "+
			"SendResult<[]u8> uses actors = wrapped\n"+
			"    let result = callback(target, value)", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil || !strings.Contains(
		err.Error(), "authenticated function-type release ABI",
	) {
		t.Fatalf("aggregate contract bypassed the existing function-value ABI boundary: %v", err)
	}
}

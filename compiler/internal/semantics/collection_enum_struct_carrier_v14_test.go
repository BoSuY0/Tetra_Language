package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// collectionEnumStructCarrierPrefixV14 puts a struct whose field is an enum
// collection into a local `[]Bag` slot after one enum element was put into it.
const collectionEnumStructCarrierPrefixV14 = `enum Packet:
    case text(String)
    case empty
struct Bag:
    values: []Packet
    mark: Int
func main() -> Int uses alloc, mem:
    var bags: []Bag = core.collection_new<Bag>(2)
    var values: []Packet = core.collection_new<Packet>(2)
    let packet: Packet = Packet.text("abc".copy())
    values[0] = packet
    let bag: Bag = Bag(values: values, mark: 3)
    bags[0] = bag
`

const collectionEnumStructCarrierMatchV14 = `    match value:
    case Packet.text(text):
        return text.len - 3
    case Packet.empty:
        return 1
`

func checkCollectionEnumStructCarrierV14(t *testing.T, source string) error {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "enum-struct-carrier.tetra")
	if err != nil {
		t.Fatal(err)
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	return err
}

func TestCollectionEnumStructCarrierV14(t *testing.T) {
	prefix := collectionEnumStructCarrierPrefixV14
	for _, test := range []struct{ name, body, diagnostic string }{
		{"take_then_field_take", `    let moved: Bag = bags[0]
    let value: Packet = moved.values[0]
` + collectionEnumStructCarrierMatchV14, ""},
		{"take_scalar_field", `    let moved: Bag = bags[0]
    return moved.mark - 3
`, ""},
		{"put_back_then_take", `    let moved: Bag = bags[0]
    bags[1] = moved
    let again: Bag = bags[1]
    let value: Packet = again.values[0]
` + collectionEnumStructCarrierMatchV14, ""},
		{"put_back_same_slot", `    let moved: Bag = bags[0]
    bags[0] = moved
    let again: Bag = bags[0]
    let value: Packet = again.values[0]
` + collectionEnumStructCarrierMatchV14, ""},
		{"aliasing_field_read", `    let view: []Packet = bags[0].values
    return 0
`, "nested collection field extraction requires a proved element take"},
		{"aliasing_element_take", `    let value: Packet = bags[0].values[0]
` + collectionEnumStructCarrierMatchV14,
			"nested collection index requires a locally initialized stable slot"},
		{"partial_field_move", `    let moved: Bag = bags[0]
    let view: []Packet = moved.values
    return 0
`, "nested collection field extraction requires a proved element take"},
		{"put_back_after_field_take", `    let moved: Bag = bags[0]
    let value: Packet = moved.values[0]
    bags[1] = moved
` + collectionEnumStructCarrierMatchV14,
			"collection element take requires unaliased collection ownership"},
		{"second_take_of_slot", `    let moved: Bag = bags[0]
    let again: Bag = bags[0]
    let value: Packet = again.values[0]
` + collectionEnumStructCarrierMatchV14,
			"nested collection index requires a locally initialized stable slot"},
		{"header_read_before_take", `    let count: Int = bags.len
    let moved: Bag = bags[0]
    let value: Packet = moved.values[0]
` + collectionEnumStructCarrierMatchV14,
			"enum collection take requires a locally initialized stable slot"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkCollectionEnumStructCarrierV14(t, prefix+test.body)
			if test.diagnostic == "" {
				if err != nil {
					t.Fatalf("check: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v; want %q", err, test.diagnostic)
			}
		})
	}
}

func TestCollectionEnumStructCarrierTypeRuleV14(t *testing.T) {
	source := `enum Packet:
    case text(String)
    case empty
struct Bag:
    values: []Packet
    mark: Int
struct Flagged:
    values: []Packet
    on: Bool
struct Plain:
    mark: Int
func main() -> Int uses alloc, mem:
    var bags: []Bag = core.collection_new<Bag>(1)
    var flagged: []Flagged = core.collection_new<Flagged>(1)
    let plain: Plain = Plain(mark: 1)
    return bags.len + flagged.len + plain.mark - 3
`
	file, err := frontend.ParseFile([]byte(source), "enum-struct-carrier-type.tetra")
	if err != nil {
		t.Fatal(err)
	}
	program, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"Bag": true, "Flagged": true, "Plain": false, "[]Packet": false,
	} {
		if got := CollectionEnumStructCarrierV14(name, program.Types); got != want {
			t.Fatalf("CollectionEnumStructCarrierV14(%s) = %t; want %t", name, got, want)
		}
	}
}

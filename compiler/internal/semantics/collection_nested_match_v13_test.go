package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func checkCollectionNestedMatchV13(t *testing.T, source string) error {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "nested-collection-match.tetra")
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

func TestCollectionNestedMatchStatementV13(t *testing.T) {
	enumPrefix := `enum Packet:
    case bytes([]u8)
    case empty
func main() -> Int uses alloc, mem:
    var outer: [][]Packet = core.collection_new<[]Packet>(2)
    var inner: []Packet = core.collection_new<Packet>(2)
    let packet: Packet = Packet.bytes(core.make_u8(64))
    inner[0] = packet
    outer[0] = inner
`
	modePrefix := `enum Mode:
    case fill
    case skip
enum Packet:
    case bytes([]u8)
    case empty
func pick(i: Int) -> Mode:
    if i == 0:
        return Mode.fill
    return Mode.skip
func main() -> Int uses alloc, mem:
    var outer: [][]Packet = core.collection_new<[]Packet>(2)
    let mode: Mode = pick(0)
`
	takePrefix := enumPrefix + `    let moved: []Packet = outer[0]
    let value: Packet = moved[0]
    match value:
    case Packet.bytes(bytes):
`
	for _, test := range []struct{ name, source, diagnostic string }{
		{"take_then_match", enumPrefix + `    let moved: []Packet = outer[0]
    let value: Packet = moved[0]
    match value:
    case Packet.bytes(bytes):
        return bytes.len - 64
    case Packet.empty:
        return 1
`, ""},
		{"arm_join_drops_one_sided_slot", enumPrefix + `    let moved: []Packet = outer[0]
    let value: Packet = moved[0]
    match value:
    case Packet.bytes(bytes):
        moved[0] = value
    case Packet.empty:
        let other: Int = 0
    let again: Packet = moved[0]
    return 0
`, "locally initialized stable slot"},
		{"arm_take_consumes_after_match", enumPrefix + `    let value: Packet = Packet.empty
    match value:
    case Packet.bytes(bytes):
        let moved: []Packet = outer[0]
    case Packet.empty:
        let kept: Int = 0
    let again: []Packet = outer[0]
    return 0
`, "locally initialized stable slot"},
		{"arm_local_puts", modePrefix + `    match mode:
    case Mode.fill:
        let inner: []Packet = core.collection_new<Packet>(2)
        outer[0] = inner
    case Mode.skip:
        let other: []Packet = core.collection_new<Packet>(2)
        outer[1] = other
    return outer.len - 2
`, ""},
		{"view_let", takePrefix + `        let copied: []u8 = bytes
        return copied.len
    case Packet.empty:
        return 1
`, "match payload view 'bytes' cannot move ownership"},
		{"view_drop", takePrefix + `        drop(bytes)
    case Packet.empty:
        return 1
    return 0
`, "match payload view 'bytes' cannot move ownership"},
		{"view_return_scalar", takePrefix + `        let size: Int = bytes.len
        return size - 64
    case Packet.empty:
        return 1
`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkCollectionNestedMatchV13(t, test.source)
			if test.diagnostic == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v; want %q", err, test.diagnostic)
			}
		})
	}
}

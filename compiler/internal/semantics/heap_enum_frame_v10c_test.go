package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestHeapEnumFrameRefusalsV10c(t *testing.T) {
	prefix := `enum Packet:
    case bytes([]u8)
    case empty
`
	for _, row := range []struct{ name, source, want string }{
		{"borrowed_payload", `func observe(xs: borrow []u8) -> Int:
    var value: Packet = Packet.bytes(xs)
    if true:
        value = Packet.empty
    return 0
func main() -> Int:
    return 0
`, "guarded enum frame active leaf 'bytes.0' requires owned allocation authority"},
		{"literal_string_payload", `enum TextPacket:
    case text(String)
    case empty
func main() -> Int:
    var value: TextPacket = TextPacket.text("hello")
    if true:
        value = TextPacket.empty
    return 0
`, "guarded enum frame active leaf 'text.0' requires owned allocation authority"},
		{"partial_payload", `func make() -> []u8 uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(8))
    if true:
        value = Packet.bytes(core.make_u8(16))
    match value:
    case Packet.bytes(a):
        return a
    case Packet.empty:
        return core.make_u8(0)
func main() -> Int:
    return 0
`, "guarded enum frame payload move requires partial-root drop-state proof"},
		{"whole_return", `func make() -> Packet uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(8))
    if true:
        value = Packet.empty
    return value
func main() -> Int:
    return 0
`, "guarded enum frame return or explicit drop requires its whole-root exit proof"},
		{"explicit_drop", `func main() -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(8))
    if true:
        value = Packet.empty
    drop(value)
    return 0
`, "guarded enum frame return or explicit drop requires its whole-root exit proof"},
		{"stale_view", `func main() -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(8))
    match value:
    case Packet.bytes(a):
        value = Packet.empty
        return a.len
    case Packet.empty:
        return 0
`, "consumed"},
	} {
		t.Run(row.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(prefix+row.source), "enum-frame.tetra")
			if err != nil {
				t.Fatal(err)
			}
			_, err = CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("check-time refusal = %v, want %q", err, row.want)
			}
		})
	}
}

func TestHeapEnumFramePredecessorSelectionV10c(t *testing.T) {
	for _, row := range []struct{ name, birth, replacement string }{
		{"producer", "make()", "    if true:\n        value = Packet.empty\n"},
		{"borrowed", "source", "    if true:\n        value = Packet.empty\n"},
		{"straight_line", "Packet.empty", "    value = Packet.bytes(core.make_u8(8))\n"},
	} {
		t.Run(row.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(`enum Packet:
    case bytes([]u8)
    case empty
func observe(source: borrow Packet) -> Int uses alloc, mem:
    var value: Packet = `+row.birth+"\n"+row.replacement+"    return 0\n"),
				"enum-predecessor.tetra")
			if err != nil {
				t.Fatal(err)
			}
			if len(heapEnumFrameDeclarationsV10c(file.Funcs[0])) != 0 {
				t.Fatal("constructor extension selected a predecessor root")
			}
		})
	}
}

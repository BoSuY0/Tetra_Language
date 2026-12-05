package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestExhaustiveMatchRejectsAnInvalidTag(t *testing.T) {
	fn := lowerCallableFunc(t, `
enum Message:
    case data(Int)
    case empty

func read(value: Message) -> Int:
    match value:
        case Message.data(payload):
            return payload
        case Message.empty:
            return 0

func main() -> Int:
    return read(Message.empty)
`, "read")
	if got := countInstrKind(fn, ir.IRTrap); got != 1 {
		t.Fatalf("exhaustive dispatch has %d invalid-tag traps; want 1", got)
	}
}

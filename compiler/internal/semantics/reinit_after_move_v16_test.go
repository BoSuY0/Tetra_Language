package semantics

import (
	"strings"
	"testing"
)

const reinitStringSwapV16 = `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    var b: String = "cde".copy()
    let t: String = a
    a = b
    b = t
    return a.len - b.len - 1
func main() -> Int uses alloc, mem:
    return step(1)
`

func TestReinitAfterMoveV16Admitted(t *testing.T) {
	for _, row := range []struct{ name, source string }{
		{"string_swap", reinitStringSwapV16},
		{"bytes_swap", `func step(i: Int) -> Int uses alloc, mem:
    var a: []u8 = core.make_u8(16)
    var b: []u8 = core.make_u8(8)
    let t: []u8 = a
    a = b
    b = t
    return a.len + b.len - 24
func main() -> Int uses alloc, mem:
    return step(1)
`},
		{"loop_body_reinit", `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    var j: Int = 0
    while j < 3:
        var b: String = "cde".copy()
        let t: String = a
        a = b
        j = j + t.len
    return a.len - 3
func main() -> Int uses alloc, mem:
    return step(1)
`},
		{"reinit_then_early_return", `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    var b: String = "cde".copy()
    let t: String = a
    a = b
    if i > 0:
        return a.len - 3
    return t.len + a.len - 5
func main() -> Int uses alloc, mem:
    return step(1)
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			if _, _, err := checkGlobalRootsSourceV7(t, row.source, true, true); err != nil {
				t.Fatalf("check: %v", err)
			}
		})
	}
}

func TestReinitAfterMoveV16Refusals(t *testing.T) {
	const consumed = "cannot use consumed value 'a'"
	for _, row := range []struct {
		name, source, diagnostic string
		explicit                 bool
	}{
		{"auto_candidate_without_explicit_v2", reinitStringSwapV16, consumed, false},
		{"maybe_consumed_join", `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    var b: String = "cde".copy()
    if i > 3:
        let t: String = a
    a = b
    return a.len
func main() -> Int uses alloc, mem:
    return step(1)
`, "may have been consumed after ownership join", true},
		{"borrowed_param_source", `func take(b: String) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    let t: String = a
    a = b
    return t.len + a.len
func main() -> Int uses alloc, mem:
    let s: String = "cde".copy()
    return take(s) - 5
`, consumed, true},
		{"call_source", `func mk() -> String uses alloc, mem:
    return "cde".copy()
func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    let t: String = a
    a = mk()
    return t.len + a.len - 5
func main() -> Int uses alloc, mem:
    return step(1)
`, consumed, true},
		{"use_without_reinit", `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    let t: String = a
    return a.len + t.len
func main() -> Int uses alloc, mem:
    return step(1)
`, consumed, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, _, err := checkGlobalRootsSourceV7(t, row.source, row.explicit, true)
			if err == nil || !strings.Contains(err.Error(), row.diagnostic) {
				t.Fatalf("check = %v, want %q", err, row.diagnostic)
			}
		})
	}
}

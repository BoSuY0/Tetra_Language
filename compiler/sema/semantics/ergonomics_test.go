package semantics

import (
	"strings"
	"testing"
)

func TestErgonomicsOptionalGuardAndRange(t *testing.T) {
	checked := checkMatchExprInferenceSource(t, `
struct Server:
    port: i64

struct Config:
    server: Server?

extension Server:
    func shifted(self: borrow Server, delta: i64) -> i64:
        return self.port + delta

func main() -> Int:
    let cfg: Config? = Config(server: Server(port: 5i64))
    let port = cfg?.server?.shifted(1i64) ?? 8080
    guard let server = cfg?.server else:
        return 1
    let range: IntRange = 0..=2
    var total = 0
    for i in range:
        total += i
    return total + (server.port - port) as Int
`)
	locals := checked.Funcs[checked.MainIndex].Locals
	for name, want := range map[string]string{"port": "i64", "range": "IntRange", "i": "i32"} {
		if got := locals[name].TypeName; got != want {
			t.Errorf("%s has type %q, want %q", name, got, want)
		}
	}
}

func TestErgonomicsSemanticDiagnostics(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"guard fallthrough", "guard let n = value else: expect true\n    return n",
			"guard else block must exit"},
		{"bad left operand", "return 7 ?? 3", "'??' requires an optional value"},
		{"bad chaining receiver", "return 7?.value ?? 3", "'?.' requires an optional value"},
		{"bad fallback", "let n = value ?? \"no\"\n    return 1",
			"match expression case type mismatch"},
		{"guard scope", "guard let n = value else: return n\n    return n", "out of scope"},
		{"bad bound", "let range = false..<3\n    return 0", "type mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "func main() -> Int:\n    let value: Int? = none\n    " + tc.body + "\n"
			if err := checkMatchExprInferenceError(t, src); !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestErgonomicCallDiagnostics(t *testing.T) {
	for _, tc := range []struct{ name, declaration, call, want string }{
		{
			"unused invalid default", "func f(port: u16 = 65536) -> u16:\n    return port\n",
			"0", "return type mismatch",
		},
		{
			"missing argument", "func f(x: Int, y: Int = 7) -> Int:\n    return x + y\n",
			"f(y: 9)", "missing argument 'x'",
		},
		{
			"duplicate argument", "func f(x: Int = 1, y: Int = 7) -> Int:\n    return x + y\n",
			"f(x: 3, x: 9)", "duplicate",
		},
		{
			"wrong closure result", "func f(cb: fn(Int) -> Int) -> Int:\n    return cb(1)\n",
			`f { "wrong" }`, "return type mismatch",
		},
		{
			"non-callable parameter", "func f(n: Int) -> Int:\n    return n\n",
			"f { 7 }", "trailing closure requires a function parameter",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.declaration + "\nfunc main() -> Int:\n    return " + tc.call + "\n"
			err := checkMatchExprInferenceError(t, src)
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestErgonomicOptionalMethodChecksInout(t *testing.T) {
	src := `
struct Counter:
    value: Int

extension Counter:
    func change(self: inout Counter) -> Int:
        self.value = 2
        return self.value

func main() -> Int:
    let counter: Counter? = Counter(value: 1)
    return counter?.change() ?? 0
`
	err := checkMatchExprInferenceError(t, src)
	if !strings.Contains(err.Error(), "inout") {
		t.Fatalf("expected inout diagnostic for the borrowed payload, got %v", err)
	}
}

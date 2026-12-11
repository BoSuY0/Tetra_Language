package frontend

import (
	"strings"
	"testing"
)

func TestErgonomicExpressionsAndStatements(t *testing.T) {
	for _, source := range []string{
		`func f(name: String, n: Int) -> String:
    return "Hello, \(name)! count=\(n + 1)"
`,
		`func f(cfg: Config?) -> Int:
    return cfg?.server?.port ?? 8080
`,
		`func f(value: Int?) -> Int:
    guard let unwrapped = value else: return 0
    return unwrapped
`,
		`func connect(host: String, port: u16 = 443, tls: Bool = true) -> u16:
    return port

func f() -> u16:
    return connect("example", tls: false)
`,
		`func f(n: Int) -> Int:
    var sum = 0
    let interval = 0..<n
    for i in 0..=n:
        sum += i
    return apply(sum) { it * 2 }
`,
	} {
		if _, err := Parse([]byte(source)); err != nil {
			t.Errorf("Parse(%s): %v", source, err)
		}
	}
}

func TestInterpolationDiagnostics(t *testing.T) {
	for _, input := range []string{`"\()"`, `"\(3 + )"`, `"\(3"`} {
		_, err := Parse([]byte("func f() -> String:\n    return " + input + "\n"))
		if err == nil || !strings.Contains(err.Error(), "interpolation") {
			t.Errorf("Parse(%s) = %v, want an interpolation diagnostic", input, err)
		}
	}
}

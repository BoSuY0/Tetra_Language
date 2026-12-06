package stdlib_test

import (
	"runtime"
	"strings"
	"testing"
)

func TestNativeJSONStream(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the stream fixture uses the Linux x86-64 ABI")
	}
	program := buildOwnedIOFixture(t, "json_stream.tetra")
	valid := " \r\t" + `["a\"}[", {"emoji":"☀"}, true]` + "\n-12.50e+2\n" +
		`"\uD83D\uDE00"` + "\t null"
	for _, tc := range []struct {
		name  string
		input string
	}{
		{"ByteChunks", "r" + valid},
		{"ReadAhead", "w" + valid},
		{"MissingSeparator", "s[]{}"},
		{"MalformedEscape", `s"\uD83D0111"`},
		{"MismatchedContainer", `s[{"a":1]]`},
		{"TooFewDocumentBytes", `c"nine bytes"`},
		{"TooFewTokens", "t[1,2]"},
		{"ReadFailure", `i{"a":`},
		{"DepthLimit", "d" + strings.Repeat("[", 129)},
	} {
		t.Run(tc.name, func(t *testing.T) { run(t, program, 0, tc.input) })
	}
}

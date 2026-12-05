package compiler

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestCollectionOptionalFormatterRoundTripV4(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ source, formatted, lsp string }{
		{"[]([]u8?)", "[]([]u8?)", "[]([]u8?)"},
		{"[][]u8?", "[][]u8?", "[][]u8?"},
		{"[](Int?)", "[](Int?)", "[](i32?)"},
		{"[]u8?", "[]u8?", "[]u8?"},
	} {
		t.Run(test.source, func(t *testing.T) {
			program, err := frontend.Parse([]byte(
				"func f(x: " + test.source + ") -> Int:\n    return 0\n",
			))
			if err != nil {
				t.Fatal(err)
			}
			ref := program.Funcs[0].Params[0].Type
			text := formatTypeRef(ref)
			if text != test.formatted || formatLSPTypeRef(ref) != test.lsp {
				t.Fatalf("format=%q lsp=%q", text, formatLSPTypeRef(ref))
			}
			roundTrip, err := frontend.Parse([]byte(
				"func f(x: " + text + ") -> Int:\n    return 0\n",
			))
			if err != nil || formatTypeRef(roundTrip.Funcs[0].Params[0].Type) != text {
				t.Fatalf("grouped type did not round trip: %v", err)
			}
		})
	}
}

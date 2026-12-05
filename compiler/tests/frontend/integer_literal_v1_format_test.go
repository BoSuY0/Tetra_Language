package compiler_test

import (
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

func TestIntegerLiteralV1FormatterPreservesBaseAndCanonicalizesSpelling(t *testing.T) {
	source := []byte("func values() -> Int:\n" +
		"    let a: Int = 000_42\n" +
		"    let b: i64 = 0x000AbCi64\n" +
		"    let c: u32 = 0b00000101u32\n" +
		"    let d: Int = 000\n" +
		"    let e: i64 = 0x000i64\n" +
		"    let f: u32 = 0b000u32\n" +
		"    let g: Int = 18446744073709551615\n" +
		"    let h: i64 = 0xFFFFFFFFFFFFFFFFi64\n" +
		"    let i: u32 = 0b1111111111111111111111111111111111111111111111111111111111111111u32\n" +
		"    return a\n")
	want := "func values() -> Int:\n" +
		"    let a: Int = 42\n" +
		"    let b: i64 = 0xabci64\n" +
		"    let c: u32 = 0b101u32\n" +
		"    let d: Int = 0\n" +
		"    let e: i64 = 0x0i64\n" +
		"    let f: u32 = 0b0u32\n" +
		"    let g: Int = 18446744073709551615\n" +
		"    let h: i64 = 0xffffffffffffffffi64\n" +
		"    let i: u32 = 0b1111111111111111111111111111111111111111111111111111111111111111u32\n" +
		"    return a\n"
	formatted, err := compiler.FormatSource(source, "integer_literals.tetra")
	if err != nil {
		t.Fatal(err)
	}
	if string(formatted) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", formatted, want)
	}
	again, err := compiler.FormatSource(formatted, "integer_literals.tetra")
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != want {
		t.Fatal("integer literal formatting is not idempotent")
	}
}

func TestIntegerLiteralV1PublicDiagnosticsRejectForbiddenSpellings(t *testing.T) {
	for _, test := range []struct {
		literal string
		message string
	}{
		{"18446744073709551616", "exceeds UINT64_MAX"},
		{"1__0", "digit separator must appear between digits"},
		{"1I64", "suffix must be lowercase i64"},
	} {
		source := []byte("func main() -> Int:\n    return " + test.literal + "\n")
		_, err := compiler.ParseFile(source, "integer_literals.tetra")
		if err == nil || !strings.Contains(err.Error(), test.message) {
			t.Fatalf("literal %q error = %v, want %q", test.literal, err, test.message)
		}
	}
}

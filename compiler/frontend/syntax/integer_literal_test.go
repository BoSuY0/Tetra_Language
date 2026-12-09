package frontend

import (
	"reflect"
	"strings"
	"testing"
)

func TestIntegerLiteralV1ParsesExactMagnitudeAndCanonicalSpelling(t *testing.T) {
	tests := []struct {
		source    string
		base      uint8
		magnitude uint64
		suffix    IntegerLiteralSuffixV1
		canonical string
	}{
		{source: "0", base: 10, canonical: "0"},
		{source: "000", base: 10, canonical: "0"},
		{source: "00042", base: 10, magnitude: 42, canonical: "42"},
		{source: "1_000", base: 10, magnitude: 1000, canonical: "1000"},
		{
			source: "0xFF_00u16", base: 16, magnitude: 0xff00,
			suffix: IntegerLiteralSuffixU16, canonical: "0xff00u16",
		},
		{source: "0b1_0", base: 2, magnitude: 2, canonical: "0b10"},
		{source: "1u64", base: 10, magnitude: 1, suffix: IntegerLiteralSuffixU64, canonical: "1u64"},
		{source: "0x0", base: 16, canonical: "0x0"},
		{source: "0x000A", base: 16, magnitude: 10, canonical: "0xa"},
		{source: "0b0", base: 2, canonical: "0b0"},
		{source: "0b00101", base: 2, magnitude: 5, canonical: "0b101"},
		{
			source:    "18446744073709551615",
			base:      10,
			magnitude: ^uint64(0),
			canonical: "18446744073709551615",
		},
		{
			source:    "0xffffffffffffffffi64",
			base:      16,
			magnitude: ^uint64(0),
			suffix:    IntegerLiteralSuffixI64,
			canonical: "0xffffffffffffffffi64",
		},
		{
			source:    "0xFFFFFFFFFFFFFFFF",
			base:      16,
			magnitude: ^uint64(0),
			canonical: "0xffffffffffffffff",
		},
		{
			source:    "0b1111111111111111111111111111111111111111111111111111111111111111u32",
			base:      2,
			magnitude: ^uint64(0),
			suffix:    IntegerLiteralSuffixU32,
			canonical: "0b1111111111111111111111111111111111111111111111111111111111111111u32",
		},
		{
			source:    "0b00000000000000000000000000000001u32",
			base:      2,
			magnitude: 1,
			suffix:    IntegerLiteralSuffixU32,
			canonical: "0b1u32",
		},
	}
	for _, test := range tests {
		t.Run(test.source, func(t *testing.T) {
			expr, err := parseExpr(test.source)
			if err != nil {
				t.Fatal(err)
			}
			number, ok := expr.(*NumberExpr)
			if !ok {
				t.Fatalf("expression = %T, want *NumberExpr", expr)
			}
			literal := number.Literal
			if literal.BaseU8 != test.base || literal.MagnitudeU64 != test.magnitude ||
				literal.Suffix != test.suffix ||
				literal.OriginalSpellingForDiagnosticsOnly != test.source {
				t.Fatalf("literal = %#v", literal)
			}
			if got := literal.CanonicalSpelling(); got != test.canonical {
				t.Fatalf("canonical spelling = %q, want %q", got, test.canonical)
			}
		})
	}
}

func TestIntegerLiteralV1UnaryMinusRemainsSeparate(t *testing.T) {
	for _, source := range []string{"-2147483648", "-0x8000000000000000i64"} {
		expr, err := parseExpr(source)
		if err != nil {
			t.Fatal(err)
		}
		unary, ok := expr.(*UnaryExpr)
		if !ok || unary.Op != TokenMinus {
			t.Fatalf("%s expression = %#v, want unary minus", source, expr)
		}
		if _, ok := unary.X.(*NumberExpr); !ok {
			t.Fatalf("%s operand = %T, want *NumberExpr", source, unary.X)
		}
	}
	if _, exists := reflect.TypeOf(NumberExpr{}).FieldByName("Value"); exists {
		t.Fatal("NumberExpr retains forbidden int32 compatibility field Value")
	}
}

func TestIntegerLiteralV1ASTShapeIsTargetIndependent(t *testing.T) {
	numberType := reflect.TypeOf(NumberExpr{})
	if numberType.NumField() != 2 || numberType.Field(0).Name != "At" ||
		numberType.Field(1).Name != "Literal" ||
		numberType.Field(1).Type != reflect.TypeOf(IntegerLiteralV1{}) {
		t.Fatalf("NumberExpr shape = %v, want only At and IntegerLiteralV1", numberType)
	}
	literalType := reflect.TypeOf(IntegerLiteralV1{})
	want := []struct {
		name   string
		typeOf reflect.Type
	}{
		{name: "BaseU8", typeOf: reflect.TypeOf(uint8(0))},
		{name: "MagnitudeU64", typeOf: reflect.TypeOf(uint64(0))},
		{name: "Suffix", typeOf: reflect.TypeOf(IntegerLiteralSuffixV1(0))},
		{name: "OriginalSpellingForDiagnosticsOnly", typeOf: reflect.TypeOf("")},
	}
	if literalType.NumField() != len(want) {
		t.Fatalf("IntegerLiteralV1 field count = %d, want %d", literalType.NumField(), len(want))
	}
	for index, field := range want {
		got := literalType.Field(index)
		if got.Name != field.name || got.Type != field.typeOf {
			t.Fatalf(
				"IntegerLiteralV1 field[%d] = %s %v, want %s %v",
				index,
				got.Name,
				got.Type,
				field.name,
				field.typeOf,
			)
		}
	}
}

func TestIntegerLiteralV1RejectsClosedLexicalBoundary(t *testing.T) {
	tests := []struct {
		source  string
		message string
	}{
		{"18446744073709551616", "exceeds UINT64_MAX"},
		{"0x10000000000000000", "exceeds UINT64_MAX"},
		{
			"0b10000000000000000000000000000000000000000000000000000000000000000",
			"exceeds UINT64_MAX",
		},
		{"1__0", "digit separator must appear between digits"},
		{"0x_10", "digit separator must appear between digits"},
		{"0b1_", "digit separator must appear between digits"},
		{"1I64", "suffix must be lowercase i64"},
		{"1U32", "suffix must be lowercase u32"},
		{"1u128", "invalid integer literal suffix"},
		{"0x", "requires at least one hexadecimal digit"},
		{"0b", "requires at least one binary digit"},
		{"0X1", "prefix must be lowercase 0x or 0b"},
		{"0B1", "prefix must be lowercase 0x or 0b"},
		{"0b2", "invalid binary digit"},
		{"0xg", "invalid hexadecimal digit"},
	}
	for _, test := range tests {
		t.Run(test.source, func(t *testing.T) {
			_, err := parseExpr(test.source)
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("error = %v, want %q", err, test.message)
			}
		})
	}
}

func TestIntegerLiteralV1OriginalSpellingIsNotSemanticIdentity(t *testing.T) {
	left, err := parseExpr("00042u32")
	if err != nil {
		t.Fatal(err)
	}
	right, err := parseExpr("42u32")
	if err != nil {
		t.Fatal(err)
	}
	leftLiteral := left.(*NumberExpr).Literal
	rightLiteral := right.(*NumberExpr).Literal
	if leftLiteral.SemanticIdentity() != rightLiteral.SemanticIdentity() {
		t.Fatalf("semantic identities differ: %#v vs %#v", leftLiteral, rightLiteral)
	}
}

func TestIntegerLiteralV1CacheIdentityExcludesSpellingAndBase(t *testing.T) {
	sources := [][]byte{
		[]byte("func main() -> u32:\n    return 00042u32 // 0x2a stays comment text\n"),
		[]byte("func main() -> u32:\n    return 0x02Au32 // 0x2a stays comment text\n"),
		[]byte("func main() -> u32:\n    return 0b00101010u32 // 0x2a stays comment text\n"),
	}
	var want string
	for index, source := range sources {
		identity, err := IntegerLiteralCacheIdentityV1(source, "cache.tetra")
		if err != nil {
			t.Fatal(err)
		}
		if index == 0 {
			want = string(identity)
			continue
		}
		if string(identity) != want {
			t.Fatalf("cache identity differs:\n%s\nwant:\n%s", identity, want)
		}
	}
	if !strings.Contains(want, "return 42u32") ||
		!strings.Contains(want, "// 0x2a stays comment text") {
		t.Fatalf("unexpected cache identity source:\n%s", want)
	}

	differentSuffix, err := IntegerLiteralCacheIdentityV1(
		[]byte("func main() -> i64:\n    return 42i64 // 0x2a stays comment text\n"),
		"cache.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	if string(differentSuffix) == want {
		t.Fatal("distinct suffix disappeared from cache identity")
	}
}

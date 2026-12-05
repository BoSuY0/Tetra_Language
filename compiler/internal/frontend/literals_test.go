package frontend

import (
	"math"
	"strings"
	"testing"
)

func TestScalarLiteralForms(t *testing.T) {
	float, err := parseExpr("1_234.5e-2f32")
	if err != nil {
		t.Fatal(err)
	}
	num := float.(*FloatExpr)
	if !num.F32 || uint32(num.Bits) != math.Float32bits(12.345) {
		t.Fatalf("literal = %#v, want 12.345f32", num)
	}
	for _, src := range []string{"'ab'", "'\\u{d800}'", "'\\u{110000}'", "1e-_9", "1e+999f64"} {
		if _, err := parseExpr(src); err == nil {
			t.Errorf("accepted invalid literal %s", src)
		}
	}
	src := "func content() -> String:\n    return \"\"\"first  \n  /* literal */\nlast\"\"\"\n"
	file, err := ParseFile([]byte(src), "multiline.tetra")
	if err != nil {
		t.Fatal(err)
	}
	lit := file.Funcs[0].Body[0].(*ReturnStmt).Value.(*StringLitExpr)
	if got, want := string(lit.Value), "first  \n  /* literal */\nlast"; got != want {
		t.Fatalf("multiline literal = %q, want %q", got, want)
	}
}

func TestCastAndShiftDoNotConsumeTypeDelimiters(t *testing.T) {
	src := "func proof(value: Box<Box<Int>>, bits: Int) -> Bool:\n" +
		"    return bits as i32 < 8 && (bits >> 1 & 3) != 0\n"
	file, err := ParseFile([]byte(src), "delimiters.tetra")
	if err != nil {
		t.Fatal(err)
	}
	param := file.Funcs[0].Params[0].Type
	if inner := param.TypeArgs[0].TypeArgs[0].Name; inner != "Int" {
		t.Fatalf("nested type argument = %q, want Int", inner)
	}
	root := file.Funcs[0].Body[0].(*ReturnStmt).Value.(*BinaryExpr)
	left, right := root.Left.(*BinaryExpr), root.Right.(*BinaryExpr)
	if root.Op != TokenAmpAmp || left.Op != TokenLess || right.Op != TokenBangEq ||
		left.Left.(*CallExpr).Name != CastCall || right.Left.(*BinaryExpr).Op != TokenAmp {
		t.Fatalf("wrong cast or shift precedence in %s: %#v", strings.TrimSpace(src), root)
	}
}

package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/ir/model"
)

func TestScalarRecordReplacementKeepsEffectsAndRespectsLayout(t *testing.T) {
	const source = `module rows

REPRstruct Sample:
    skipped: Int
    evaluated: Int
    wanted: Int

var calls: Int = 0

func effect(value: Int) -> Int:
    calls = calls + value
    return value

func whole(value: Sample) -> Int:
    return value.skipped

pub func main() -> Int:
    let sample = Sample(wanted: effect(2), skipped: 88731, evaluated: effect(1))
    let result = (effect(3), 88733)
    return VALUE + result.0
`
	for _, tc := range []struct {
		name, repr, value string
		retainRecord      bool
	}{
		{"only fields", "", "sample.wanted", false},
		{"whole record", "", "whole(sample)", true},
		{"locked record", "repr(C) ", "sample.wanted", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.NewReplacer("REPR", tc.repr, "VALUE", tc.value).Replace(source)
			program := lowerLayoutFixture(t, body, Options{ScalarRecordLowering: true}, nil)
			main := findIRFunc(t, program.Program, "rows.main")
			record, tuple := false, false
			effect := 0
			for _, in := range main.Instrs {
				if in.Kind == ir.IRConstI32 {
					record = record || in.Imm == 88731
					tuple = tuple || in.Imm == 88733
				}
				if in.Kind == ir.IRCall && in.Name == "rows.effect" {
					effect++
				}
			}
			if record != tc.retainRecord || tuple || effect != 3 {
				t.Fatalf("record constant=%v, tuple constant=%v, effect calls=%d",
					record, tuple, effect)
			}
		})
	}
}

package plir

import "testing"

// ownedStringReturnRowsV16 are branchy owned String producers whose returns
// each birth the one `$return` owner: two fresh copies, and a fresh copy
// beside a concatenation.
var ownedStringReturnRowsV16 = []struct {
	name   string
	source string
}{
	{"copy_returns", `func mk(n: Int) -> String uses alloc, mem:
    if n == 0:
        return "x".copy()
    return "ab".copy()
func main() -> Int uses alloc, mem:
    let s: String = mk(1)
    let t: String = mk(0)
    return s.len + t.len - 3
`},
	{"concat_return", `func mk(n: Int) -> String uses alloc, mem:
    if n == 0:
        return "x".copy()
    let a: String = "a".copy()
    let b: String = "b".copy()
    return a + b
func main() -> Int uses alloc, mem:
    let s: String = mk(1)
    let t: String = mk(0)
    return s.len + t.len - 3
`},
}

// TestOwnedStringReturnBirthsOnEveryReturnV16 proves each return of a branchy
// owned String producer births the `$return` owner under its own release
// binding, so no second return leaves a fresh String unbound.
func TestOwnedStringReturnBirthsOnEveryReturnV16(t *testing.T) {
	for _, row := range ownedStringReturnRowsV16 {
		t.Run(row.name, func(t *testing.T) {
			program, err := ownedStringProgramV16(t, row.source)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			fn := ownedStringFunctionV16(t, program, "mk")
			produced := map[string]bool{}
			for _, op := range fn.Ops {
				if len(op.Outputs) != 1 || op.Outputs[0] != "alloc_intent:$return" {
					continue
				}
				for _, use := range op.ReleaseUses {
					if use.Role == ReleaseUseProduce {
						produced[use.BindingID] = true
					}
				}
			}
			bound := 0
			for _, binding := range fn.ReleaseBindings {
				if produced[binding.ID] && binding.TypeName == "str" {
					bound++
				}
			}
			if len(produced) != 2 || bound != 2 {
				t.Fatalf("return births produce=%v bound=%d, want two bound births",
					produced, bound)
			}
		})
	}
}

package plir

import (
	"strings"
	"testing"
)

const globalOwnedNamedSlicePLIRV12 = `module app.main
var storage: []u8 = fill()
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func replace() -> Int uses alloc, mem:
    let next: []u8 = fill()
    storage = next
    return storage.len - 8
func main() -> Int uses alloc, mem:
    return replace()
`

const globalOwnedFieldPLIRV12 = `module app.main
struct Box:
    data: []u8
var storage: Box = Box(data: fill())
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func replace() -> Int uses alloc, mem:
    let next: []u8 = fill()
    storage.data = next
    return storage.data.len - 8
func main() -> Int uses alloc, mem:
    return replace()
`

func TestGlobalOwnedResidueV12PLIR(t *testing.T) {
	emptyString := strings.Replace(globalOwnedImageStringSourceV12("forward"),
		`var storage: String = "image"`, "var storage: String", 1)
	namedString := strings.Replace(globalOwnedImageStringSourceV12("forward"),
		"    storage = fresh()", "    let next: String = fresh()\n    storage = next", 1)
	for _, row := range []struct{ name, source string }{
		{"empty_string", emptyString},
		{"named_string", namedString},
		{"named_slice", globalOwnedNamedSlicePLIRV12},
		{"single_field", globalOwnedFieldPLIRV12},
	} {
		t.Run(row.name, func(t *testing.T) {
			program, err := FromCheckedProgram(checkedGlobalWritebackV10(t, row.source))
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGlobalOwnedResidueV12FieldNeedsInoutAuthority(t *testing.T) {
	checked := checkedGlobalWritebackV10(t, globalOwnedFieldPLIRV12)
	changed := false
	for index := range checked.Funcs {
		fn := &checked.Funcs[index]
		if strings.HasSuffix(fn.Name, ".replace") {
			param := len(fn.Decl.Params) - 1
			fn.Decl.Params[param].Ownership = "borrow"
			sig := checked.FuncSigs[fn.Name]
			sig.ParamOwnership[param] = "borrow"
			checked.FuncSigs[fn.Name] = sig
			changed = true
		}
	}
	if !changed {
		t.Fatal("replacement frame is missing")
	}
	if _, err := FromCheckedProgram(checked); err == nil {
		t.Fatal("field replacement acquired authority without its inout parameter")
	}
}

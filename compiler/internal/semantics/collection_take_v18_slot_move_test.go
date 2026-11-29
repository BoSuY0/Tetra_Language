package semantics

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const collectionTakeV18Prefix = `struct Box:
    data: []u8
func fill(k: Int) -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(16)
    bytes[0] = k
    return bytes
func boxes() -> []Box uses alloc, mem:
    var xs: []Box = core.collection_new<Box>(4)
    let a: Box = Box(data: fill(4))
    let b: Box = Box(data: fill(2))
    let c: Box = Box(data: fill(3))
    let d: Box = Box(data: fill(1))
    xs[0] = a
    xs[1] = b
    xs[2] = c
    xs[3] = d
    return xs
`

const collectionTakeV18Step = "func step(i: Int, b: Int, c: Int, f: Bool) -> Int uses alloc, mem:\n"

const collectionTakeV18Main = `func main() -> Int uses alloc, mem:
    return step(0, 1, 2, true)
`

func checkCollectionTakeV18(t *testing.T, step string, explicit bool) (*frontend.FileAST, error) {
	t.Helper()
	source := collectionTakeV18Prefix + step + collectionTakeV18Main
	file, err := frontend.ParseFile([]byte(source), "collection-take-v18.tetra")
	if err != nil {
		t.Fatal(err)
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: explicit,
	})
	return file, err
}

func collectionTakeV18MoveLets(file *frontend.FileAST) int {
	count := 0
	var walk func(value reflect.Value)
	walk = func(value reflect.Value) {
		switch value.Kind() {
		case reflect.Interface:
			if !value.IsNil() {
				walk(value.Elem())
			}
		case reflect.Pointer:
			if !value.IsNil() {
				if let, ok := value.Interface().(*frontend.LetStmt); ok &&
					strings.HasPrefix(let.Name, collectionSlotMovePrefixV18) {
					count++
				}
				walk(value.Elem())
			}
		case reflect.Struct:
			for i := 0; i < value.NumField(); i++ {
				if value.Type().Field(i).IsExported() {
					walk(value.Field(i))
				}
			}
		case reflect.Slice:
			for i := 0; i < value.Len(); i++ {
				walk(value.Index(i))
			}
		}
	}
	for _, fn := range file.Funcs {
		if fn.Name == "step" {
			walk(reflect.ValueOf(fn.Body))
		}
	}
	return count
}

func TestCollectionTakeV18AdmitsSlotMoves(t *testing.T) {
	for _, test := range []struct {
		name, step string
		moves      int
	}{
		{"literal swap through a temporary", collectionTakeV18Step + `    var xs: []Box = boxes()
    let t: Box = xs[0]
    xs[0] = xs[3]
    xs[3] = t
    return xs[0].data[0] - 1
`, 1},
		{"mutable index with a plus offset", collectionTakeV18Step + `    var xs: []Box = boxes()
    var j: Int = 0
    while j < 3:
        if xs[j].data[0] > xs[j + 1].data[0]:
            let t: Box = xs[j]
            xs[j] = xs[j + 1]
            xs[j + 1] = t
        j = j + 1
    return xs[3].data[0] - 4
`, 1},
		{"mutable index with a minus offset", collectionTakeV18Step + `    var xs: []Box = boxes()
    var j: Int = 3
    while j > 0:
        let t: Box = xs[j]
        xs[j] = xs[j - 1]
        xs[j - 1] = t
        j = j - 1
    return 0
`, 1},
		{"parameter index with an offset", collectionTakeV18Step + `    var xs: []Box = boxes()
    let t: Box = xs[b]
    xs[b] = xs[b + 1]
    xs[b + 1] = t
    return 0
`, 1},
		{"string rotation", collectionTakeV18Step + `    var xs: []String = core.collection_new<String>(3)
    let a: String = "a".copy()
    let s: String = "bb".copy()
    let u: String = "ccc".copy()
    xs[0] = a
    xs[1] = s
    xs[2] = u
    let t: String = xs[0]
    xs[0] = xs[1]
    xs[1] = xs[2]
    xs[2] = t
    return xs[0].len - 2
`, 2},
		{"move over a filled slot", collectionTakeV18Step + `    var xs: []Box = boxes()
    xs[0] = xs[3]
    return xs[0].data[0] - 1
`, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := checkCollectionTakeV18(t, test.step, true)
			if err != nil {
				t.Fatal(err)
			}
			if got := collectionTakeV18MoveLets(file); got != test.moves {
				t.Fatalf("slot-move temporaries = %d, want %d", got, test.moves)
			}
		})
	}
}

func TestCollectionTakeV18KeepsRefusals(t *testing.T) {
	for _, test := range []struct{ name, step, want string }{
		{"two symbolic indices may alias", collectionTakeV18Step + `    var xs: []Box = boxes()
    let t: Box = xs[b]
    xs[b] = xs[c]
    xs[c] = t
    return 0
`, collectionSymbolicAliasDiagnosticV2},
		{"symbolic hole and literal slot may alias", collectionTakeV18Step + `    var xs: []Box = boxes()
    let t: Box = xs[b]
    xs[b] = xs[0]
    xs[0] = t
    return 0
`, collectionSymbolicAliasDiagnosticV2},
		{"one name with one offset is one slot", collectionTakeV18Step + `    var xs: []Box = boxes()
    let t: Box = xs[b + 1]
    xs[b] = xs[b + 1]
    xs[b + 1] = t
    return 0
`, "collection element is already empty"},
		{"index mutated while its slot is empty", collectionTakeV18Step + `    var xs: []Box = boxes()
    var j: Int = 0
    let t: Box = xs[j]
    j = j + 1
    xs[j] = t
    return 0
`, collectionStableIndexDiagnosticV2},
		{"mutable index slot open at return", collectionTakeV18Step + `    var xs: []Box = boxes()
    var j: Int = 0
    let t: Box = xs[j]
    return t.data[0]
`, collectionStableIndexDiagnosticV2},
		{"mutable index in a closure function", collectionTakeV18Step + `    var xs: []Box = boxes()
    var j: Int = 0
    let g: fn() -> Int = fn() -> Int:
        return 1
    let t: Box = xs[j]
    xs[j] = xs[j + 1]
    xs[j + 1] = t
    return g()
`, collectionStableIndexDiagnosticV2},
		{"move from a taken slot", collectionTakeV18Step + `    var xs: []Box = boxes()
    let t: Box = xs[0]
    xs[1] = xs[0]
    xs[0] = t
    return 0
`, "collection element is already empty"},
		{"move from a maybe-empty slot", collectionTakeV18Step + `    var xs: []Box = boxes()
    if f:
        let t: Box = xs[0]
        xs[2] = t
    xs[1] = xs[0]
    return 0
`, "must be restored on every exit"},
		{"inout swap helper", `func swap(xs: inout []Box, a: Int, b: Int) -> Int:
    let t: Box = xs[a]
    xs[a] = xs[b]
    xs[b] = t
    return 0
` + collectionTakeV18Step + `    var xs: []Box = boxes()
    return swap(xs, 0, 3)
`, "collection element"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkCollectionTakeV18(t, test.step, true)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("check = %v, want %q", err, test.want)
			}
		})
	}
}

func TestCollectionTakeV18LeavesTheDefaultCheckUnchanged(t *testing.T) {
	file, _ := checkCollectionTakeV18(t, collectionTakeV18Step+`    var xs: []Box = boxes()
    let t: Box = xs[0]
    xs[0] = xs[3]
    xs[3] = t
    return 0
`, false)
	if got := collectionTakeV18MoveLets(file); got != 0 {
		t.Fatalf("default check slot-move temporaries = %d, want 0", got)
	}
}

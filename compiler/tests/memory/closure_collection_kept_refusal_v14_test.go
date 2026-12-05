package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

const closureCollectionRefusalHolderV14 = `struct Holder:
    cb: fn() -> Int
`

// Kept closure collection forms must stay refused on the explicit v2 lane
// with one stable diagnostic each.
var closureCollectionKeptRefusalRowsV14 = []struct {
	name   string
	source string
	want   string
}{
	{"leafless-read-after-take", `func main() -> Int uses alloc, mem:
    let k: Int = 3
    let callback: fn() -> Int = fn() -> Int:
        return k
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    let moved: Holder = values[0]
    let again: Holder = values[0]
    return moved.cb() + again.cb()
`, "enum collection take requires a locally initialized stable slot"},
	{"leafless-tag-only-function-element", `func main() -> Int uses alloc, mem:
    let callback: fn() -> Int = fn() -> Int:
        return 5
    var values: []fn() -> Int = core.collection_new<fn() -> Int>(1)
    values[0] = callback
    let call: fn() -> Int = values[0]
    return call() - 5
`, "requires an owning case and a tag"},
	{"owned-read-after-take", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    let moved: Holder = values[0]
    let again: Holder = values[0]
    return moved.cb() + again.cb()
`, "enum collection take requires a locally initialized stable slot"},
	{"aliasing-element-copy", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    var values: []Holder = core.collection_new<Holder>(2)
    values[0] = Holder(cb: callback)
    values[1] = values[0]
    return 0
`, "enum collection put requires a named case local"},
	{"aliasing-holder-twice", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder(cb: callback)
    var values: []Holder = core.collection_new<Holder>(2)
    values[0] = holder
    values[1] = holder
    return 0
`, "enum collection source 'holder' is used after consume"},
	{"escaping-borrowed-capture", `func keep(data: borrow []u8) -> Int uses alloc, mem:
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    return values[0].cb()
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    return keep(data) - 8
`, "slice element type 'Holder' is not supported"},
}

func TestClosureCollectionKeptRefusalsNativeV14(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("explicit memory runtime v2 builds require linux-x64")
	}
	for _, row := range closureCollectionKeptRefusalRowsV14 {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "main.tetra")
			source := closureCollectionRefusalHolderV14 + row.source
			if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, "program"),
				"linux-x64", compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("kept form was not refused with %q: %v", row.want, err)
			}
		})
	}
}

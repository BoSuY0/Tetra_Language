package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
)

// collectionFormsRowsV15 cover the V15 collection forms on the explicit V2
// successor: a call result put straight into a String slot, including an
// overwrite of a live slot, and `.copy()` of one String or []u8 element,
// which only reads the slot. Each count is the births of one iteration.
var collectionFormsRowsV15 = []nativeLaneRowV13{
	{"call_result_put", 4, `func step(i: Int) -> Int uses alloc, mem:
    var xs: []String = core.collection_new<String>(2)
    xs[0] = "a".copy()
    xs[0] = "bb".copy()
    xs[1] = "ccc".copy()
    return xs[0].len + xs[1].len - 5
` + collectionNestedLoopMainV13},
	{"element_copy_grow", 8, `func step(i: Int) -> Int uses alloc, mem:
    var small: []String = core.collection_new<String>(2)
    let a: String = "ab".copy()
    let b: String = "cd".copy()
    small[0] = a
    small[1] = b
    var big: []String = core.collection_new<String>(4)
    var k: Int = 0
    while k < 2:
        let c: String = small[k].copy()
        big[k] = c
        k = k + 1
    let e: String = "ef".copy()
    let g: String = "gh".copy()
    big[2] = e
    big[3] = g
    return big[3].len + big[0].len - 4
` + collectionNestedLoopMainV13},
	{"element_copy_keeps_slot", 4, `func step(i: Int) -> Int uses alloc, mem:
    var small: []String = core.collection_new<String>(2)
    let a: String = "ab".copy()
    let b: String = "cde".copy()
    small[0] = a
    small[1] = b
    let c: String = small[1].copy()
    return c.len + small[1].len + small[0].len - 8
` + collectionNestedLoopMainV13},
	{"byte_element_copy", 3, `func step(i: Int) -> Int uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let a: []u8 = core.make_u8(64)
    xs[0] = a
    let c: []u8 = xs[0].copy()
    return c.len + xs[0].len - 128
` + collectionNestedLoopMainV13},
}

func TestCollectionFormsNativeV15(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, collectionFormsRowsV15)
}

// collectionFormsKeptRefusalRowsV15 are the neighbours the V15 forms do not
// admit. A whole collection still has no `.copy()`; a consumed value is not
// usable (a reinitialization after a whole move is admitted by V16 and has
// its own rows in reinit_after_move_v16_test.go); a reinit after a
// branch-joined maybe-consume is refused for its own reason; and a call put
// whose call names the index local keeps its PLIR refusal.
var collectionFormsKeptRefusalRowsV15 = []struct{ name, source, want string }{
	{"whole_collection_copy", `func step(i: Int) -> Int uses alloc, mem:
    var small: []String = core.collection_new<String>(2)
    let a: String = "ab".copy()
    small[0] = a
    let whole: []String = small.copy()
    return whole.len - 2
`, "view method 'copy' expects []u8, []u16, []i32, []bool, or String receiver, got '[]str'"},
	{"consumed_use_without_reinit", `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    let t: String = a
    return a.len + t.len - 4
`, "cannot use consumed value 'a'"},
	{"branch_joined_maybe_consumed_reinit", `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    if i > 0:
        let t: String = a
        if t.len != 2:
            return 1
    a = "cd".copy()
    return a.len - 2
`, "may have been consumed after ownership join"},
	{"call_put_naming_index", `func make(k: Int) -> String uses alloc, mem:
    return "ab".copy()
func step(i: Int) -> Int uses alloc, mem:
    var xs: []String = core.collection_new<String>(2)
    var k: Int = 0
    xs[k] = make(k)
    return xs[0].len - 2
`, "collection put transfers 0 owned leaves, want 1"},
}

func TestCollectionFormsKeptRefusalsV15(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("explicit memory runtime v2 builds require linux-x64")
	}
	for _, row := range collectionFormsKeptRefusalRowsV15 {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "main.tetra")
			source := row.source + `func main() -> Int uses alloc, mem:
    return step(1)
`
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

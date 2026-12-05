package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// A []Msg whose enum payload is a struct with one or more direct owned fields
// (a String, an owned slice, or several). Each iteration births the collection
// backing plus every owned field of the stored payload, and the traced run
// releases each exactly once, with flat RSS across the iteration gap.
func collectionEnumStructPayloadRowsV19() []struct {
	name   string
	births int
	source string
} {
	type row = struct {
		name   string
		births int
		source string
	}
	return []row{
		{"direct-string", 2, `struct Named:
    name: String
    id: Int
enum Msg:
    case named(Named)
    case empty
func nlen(m: borrow Msg) -> Int:
    match m:
    case Msg.named(n):
        return n.name.len + n.id
    case Msg.empty:
        return 0
func step(i: Int) -> Int uses alloc, mem:
    var xs: []Msg = core.collection_new<Msg>(2)
    let a: Msg = Msg.named(Named(name: "ab".copy(), id: 1))
    let b: Msg = Msg.empty
    xs[0] = a
    xs[1] = b
    return nlen(xs[0]) + nlen(xs[1]) - 3
`},
		{"two-string", 3, `struct Pair2:
    a: String
    b: String
enum Kv:
    case kv(Pair2)
    case none_kv
func klen(m: borrow Kv) -> Int:
    match m:
    case Kv.kv(p):
        return p.a.len + p.b.len
    case Kv.none_kv:
        return 0
func step(i: Int) -> Int uses alloc, mem:
    var xs: []Kv = core.collection_new<Kv>(2)
    let a: Kv = Kv.kv(Pair2(a: "ab".copy(), b: "cde".copy()))
    let b: Kv = Kv.none_kv
    xs[0] = a
    xs[1] = b
    return klen(xs[0]) + klen(xs[1]) - 5
`},
		{"owned-slice-field", 2, `struct Buf:
    data: []u8
    id: Int
enum Msg:
    case buf(Buf)
    case empty
func mk() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(16)
    bytes[0] = 3
    return bytes
func blen(m: borrow Msg) -> Int:
    match m:
    case Msg.buf(b):
        return b.data.len + b.id
    case Msg.empty:
        return 0
func step(i: Int) -> Int uses alloc, mem:
    var xs: []Msg = core.collection_new<Msg>(2)
    let a: Msg = Msg.buf(Buf(data: mk(), id: 1))
    let b: Msg = Msg.empty
    xs[0] = a
    xs[1] = b
    return blen(xs[0]) + blen(xs[1]) - 17
`},
	}
}

const collectionEnumStructPayloadMainV19 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

func TestCollectionEnumStructPayloadNativeV19(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native enum collection struct payload evidence requires linux-x64")
	}
	for _, row := range collectionEnumStructPayloadRowsV19() {
		t.Run(row.name, func(t *testing.T) {
			build := func(iterations int, explicit bool) int64 {
				t.Helper()
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				binary := filepath.Join(dir, "program")
				source := row.source + strings.ReplaceAll(collectionEnumStructPayloadMainV19,
					"ITERATIONS", strconv.Itoa(iterations))
				if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
				stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
					compiler.BuildOptions{
						Jobs: 1, MemoryRuntimeV2: explicit, EmitMemoryReport: true,
					})
				if err != nil {
					t.Fatalf("build %d explicit=%v: %v", iterations, explicit, err)
				}
				if stats.MemoryRuntimeSelection == nil ||
					stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
					t.Fatalf("selected another route: %+v", stats.MemoryRuntimeSelection)
				}
				if !explicit {
					output, runErr := testkit.NativeCombinedOutput(binary)
					if runErr != nil || len(output) != 0 {
						t.Fatalf("default result: error=%v output=%q", runErr, output)
					}
					return 0
				}
				return testkit.RequireGlobalOwnedNativePeakRSSV8(
					t, binary, uint64(row.births*iterations))
			}
			_ = build(1000, false)
			// Every row carries an owned payload field (String or slice), so the
			// per-syscall ptrace trace stays under its 30s cap at 4000 like the
			// other traced owned rows. The flat-RSS-to-20000 evidence is the
			// fresh-process probe kit, recorded in the lane final.md.
			var peaks [2]int64
			for index, iterations := range []int{1000, 4000} {
				peaks[index] = build(iterations, true)
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("enum collection struct payload RSS grows with iterations: %v KiB", peaks)
			}
			t.Logf("peaks %v KiB", peaks)
		})
	}
}

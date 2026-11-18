package semantics_test

import (
	"strings"
	"testing"
)

// A []Msg whose enum payload is a struct with a direct owned field (a String,
// an owned slice, or several of them) gets an independent owner claim per field
// and an exact element release. A nested owned field (a struct field of a
// struct field) and a guarded field (optional) stay refused with a stable text.

const collectionEnumStructPayloadMainV19 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 10:
        bad = bad + step(i)
        i = i + 1
    return bad
`

func TestCollectionEnumStructPayloadAdmissionsV19(t *testing.T) {
	for _, row := range []struct{ name, source string }{
		{"direct-string", `struct Named:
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
` + collectionEnumStructPayloadMainV19},
		{"two-string", `struct Pair2:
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
` + collectionEnumStructPayloadMainV19},
		{"owned-slice-field", `struct Buf:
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
` + collectionEnumStructPayloadMainV19},
	} {
		t.Run(row.name, func(t *testing.T) {
			if err := closureCollectionTransportCheckV16(t, row.source); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCollectionEnumStructPayloadRefusalsV19(t *testing.T) {
	const claim = "enum collection struct payload field"
	const guarded = "enum collection struct payload requires unguarded owned field claims"
	for _, row := range []struct{ name, source, want string }{
		{"nested-string", `struct Inner:
    s: String
struct Named:
    inner: Inner
    id: Int
enum Msg:
    case named(Named)
    case empty
func nlen(m: borrow Msg) -> Int:
    match m:
    case Msg.named(n):
        return n.inner.s.len + n.id
    case Msg.empty:
        return 0
func step(i: Int) -> Int uses alloc, mem:
    var xs: []Msg = core.collection_new<Msg>(2)
    let a: Msg = Msg.named(Named(inner: Inner(s: "ab".copy()), id: 1))
    let b: Msg = Msg.empty
    xs[0] = a
    xs[1] = b
    return nlen(xs[0]) + nlen(xs[1]) - 3
` + collectionEnumStructPayloadMainV19, claim},
		{"optional-field", `struct Named:
    name: String?
    id: Int
enum Msg:
    case named(Named)
    case empty
func step(i: Int) -> Int uses alloc, mem:
    var xs: []Msg = core.collection_new<Msg>(2)
    let a: Msg = Msg.named(Named(name: "ab".copy(), id: 1))
    let b: Msg = Msg.empty
    xs[0] = a
    xs[1] = b
    return i
` + collectionEnumStructPayloadMainV19, guarded},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := closureCollectionTransportCheckV16(t, row.source)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("error=%v, want %q", err, row.want)
			}
		})
	}
}

package memory_test

import "testing"

const ownedStringConcatPreludeV15 = `func mk() -> String uses alloc, mem:
    return "xy".copy()
func eat(s: consume String) -> Int uses alloc, mem:
    return s.len
`

// ownedStringConcatRowsV15 cover the V15 String `+` operand forms and the
// consume String temporaries. Each row lists its births per iteration: one per
// String, the hoisted call results and inner concatenations included. The
// concatenating functions stay straight-line: the PLIR release dataflow still
// refuses a String `+` let in a function with branches.
var ownedStringConcatRowsV15 = []nativeLaneRowV13{
	{"literal_pair", 1, `func step(i: Int) -> Int uses alloc, mem:
    let s: String = "ab" + "cd"
    return s.len - 4
` + collectionNestedLoopMainV13},
	{"call_operand", 3, ownedStringConcatPreludeV15 + `func step(i: Int) -> Int uses alloc, mem:
    let a: String = "ab".copy()
    let s: String = a + mk()
    return s.len - 4
` + collectionNestedLoopMainV13},
	{"chain", 6, ownedStringConcatPreludeV15 + `func step(i: Int) -> Int uses alloc, mem:
    let a: String = "ab".copy()
    let s: String = a + mk() + "q" + mk()
    return s.len - 7
` + collectionNestedLoopMainV13},
	{"return_chain", 4, ownedStringConcatPreludeV15 + `
func join(a: consume String) -> String uses alloc, mem:
    return a + mk() + "!"
func step(i: Int) -> Int uses alloc, mem:
    let s: String = join("ab".copy())
    return s.len - 5
` + collectionNestedLoopMainV13},
	{"borrowed_params", 4, `func join(a: String, b: String) -> Int uses alloc, mem:
    let t: String = a + b + "!"
    return t.len
func step(i: Int) -> Int uses alloc, mem:
    let x: String = "ab".copy()
    let y: String = "cde".copy()
    return join(x, y) - 6
` + collectionNestedLoopMainV13},
	{"consume_temporaries", 2, ownedStringConcatPreludeV15 + `
func step(i: Int) -> Int uses alloc, mem:
    let n: Int = eat("abc".copy()) + eat(mk())
    return n - 5
` + collectionNestedLoopMainV13},
}

func TestOwnedStringConcatNativeV15(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, ownedStringConcatRowsV15)
}

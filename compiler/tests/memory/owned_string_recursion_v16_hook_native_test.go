package memory_test

import "testing"

// ownedStringRecursionRowsV16 need the V16 checker hooks: the recursion
// contract of a terminating String producer, and the fresh String return of a
// borrowed-param concatenation. Each row lists its births per iteration.
var ownedStringRecursionRowsV16 = []nativeLaneRowV13{
	{"recursion_build", 9, `func rep(n: Int) -> String uses alloc, mem:
    if n == 0:
        return "x".copy()
    let rest: String = rep(n - 1)
    let tail: String = "y".copy()
    return rest + tail
func step(i: Int) -> Int uses alloc, mem:
    let text: String = rep(4)
    return text.len - 5
` + collectionNestedLoopMainV13},
	{"borrowed_params_return", 4, `func join(a: String, b: String) -> String uses alloc, mem:
    return a + b + "!"
func step(i: Int) -> Int uses alloc, mem:
    let x: String = "ab".copy()
    let y: String = "cde".copy()
    let s: String = join(x, y)
    return s.len - 6
` + collectionNestedLoopMainV13},
}

func TestOwnedStringRecursionNativeV16(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, ownedStringRecursionRowsV16)
}

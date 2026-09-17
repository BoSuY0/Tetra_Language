package compiler

import (
	"fmt"
	"runtime"
	"testing"
)

func TestCanonicalAggregateInlineAllocationNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, optimized := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimized), func(t *testing.T) {
			assertCanonicalAggregateSourceNativeV1(t, `
struct Pair:
    left: []u8
    right: []u8
func consume_pair(value: consume Pair) -> Int:
    return value.left.len + value.right.len
func main() -> Int uses alloc, mem:
    let value: Pair = Pair(left: make_u8(1), right: make_u8(2))
    return consume_pair(value) - 3
`, optimized)
		})
	}
}

func TestCanonicalAggregateMultipleConsumeNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, optimized := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimized), func(t *testing.T) {
			assertCanonicalAggregateSourceNativeV1(t, `
struct Pair:
    left: []u8
    right: []u8
func consume_two(a: consume Pair, b: consume Pair) -> Int:
    return a.left.len + a.right.len + b.left.len + b.right.len
func forward(a: consume Pair, b: consume Pair) -> Int:
    return consume_two(a, b)
func main() -> Int uses alloc, mem:
    let first = Pair(left: make_u8(1), right: make_u8(2))
    let second = Pair(left: make_u8(3), right: make_u8(4))
    return forward(first, second) - 10
`, optimized)
		})
	}
}

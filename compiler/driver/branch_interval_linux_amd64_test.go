package driver

import (
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestBranchIntervalsPreserveSignedAndUnsignedBoundaries(t *testing.T) {
	const source = `
func signed_range(value: i32) -> Bool:
    if -41i32 <= value && value < 97i32:
        return true
    return false

func unsigned_tail(value: u64) -> Bool:
    if value > 18446744073709551610u64 && value <= 18446744073709551613u64:
        return true
    return false

func adjacent(value: i16) -> Bool:
    if value == -1i16 || value == 0i16:
        return true
    return false

func separated(value: i32) -> Bool:
    if value == 1i32 || value == 3i32:
        return true
    return false

func high_bit(value: i32) -> Bool:
    if value == -2147483648i32 || value == 0i32:
        return true
    return false

func two_bits(value: i32) -> Bool:
    if value == 1i32 || value == 7i32:
        return true
    return false

func main() -> Int:
    if signed_range(-2147483648) || signed_range(-42) || !signed_range(-41):
        return 1
    if !signed_range(96) || signed_range(97) || signed_range(2147483647):
        return 2
    if unsigned_tail(0u64) || unsigned_tail(18446744073709551610u64):
        return 3
    if !unsigned_tail(18446744073709551611u64) || !unsigned_tail(18446744073709551613u64):
        return 4
    if unsigned_tail(18446744073709551614u64) || unsigned_tail(18446744073709551615u64):
        return 5
    if adjacent(-2i16) || !adjacent(-1i16) || !adjacent(0i16) || adjacent(1i16):
        return 6
    if !separated(1) || separated(2) || !separated(3):
        return 7
    if !high_bit(-2147483648) || high_bit(-1) || !high_bit(0) || high_bit(1):
        return 8
    if !two_bits(1) || two_bits(3) || two_bits(5) || !two_bits(7):
        return 9
    return 0
`
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			opt := BuildOptions{Optimization: level}
			if output, code := buildAndRunWithOptions(t, source, opt); code != 0 || output != "" {
				t.Fatalf("integer branch: exit %d, output %q", code, output)
			}
		})
	}
}

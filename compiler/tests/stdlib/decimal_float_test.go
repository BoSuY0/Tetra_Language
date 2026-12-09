package stdlib_test

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNativeDecimalFloat(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the decimal fixture uses Linux x86-64 system I/O")
	}
	halfSubnormal := new(big.Int).Exp(big.NewInt(5), big.NewInt(1075), nil).String()
	aboveHalf := halfSubnormal + strings.Repeat("0", 80) + "1e-1156"
	valid := []string{
		"0", "-0", "+.5", "1.", "2e+3", "-04.9406564584124654e-324",
		"-1e-99999999999999999999", "0e99999999999999999999", "1.7976931348623157e308",
		"1.7976931348623158e308", "1.00000000000000011102230246251565404236316680908203125",
		"1.00000000000000033306690738754696212708950042724609375", "9007199254740993",
		halfSubnormal + "e-1075", aboveHalf,
	}
	invalid := []string{
		"", " ", "+", "-.", "1e", "1e--2", "1..2", "1+2", "1_2", "1 ", "１２", "NaN",
		"-Inf", "0x1p0", "1e99999999999999999999", "1.7976931348623159e308",
	}
	rng := rand.New(rand.NewPCG(8, 99))
	for range 512 {
		value := math.Float64frombits(rng.Uint64())
		if !math.IsNaN(value) && !math.IsInf(value, 0) {
			valid = append(valid, strconv.FormatFloat(value, 'g', -1, 64))
		}
	}
	for range 128 {
		digits := make([]byte, 8+rng.IntN(950))
		digits[0] = byte('1' + rng.IntN(9))
		for i := 1; i < len(digits); i++ {
			digits[i] = byte('0' + rng.IntN(10))
		}
		value := fmt.Sprintf("%se%d", digits, rng.IntN(632)-324-len(digits)+1)
		valid = append(valid, value)
	}
	var input strings.Builder
	for _, value := range append(valid, invalid...) {
		input.WriteString(value)
		input.WriteByte('\n')
	}
	path := build(t, "examples/cli/stdlib/decimal_values.tetra")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path)
	cmd.Stdin = strings.NewReader(input.String())
	out, err := cmd.Output()
	if n := (len(valid) + len(invalid)) * 9; err != nil || len(out) != n {
		t.Fatalf("native decimal results: %v, got %d bytes, want %d", err, len(out), n)
	}
	for _, value := range valid {
		want, err := strconv.ParseFloat(value, 64)
		if value == aboveHalf {
			want = math.SmallestNonzeroFloat64
		}
		got := binary.BigEndian.Uint64(out[1:9])
		if err != nil || out[0] != 1 || got != math.Float64bits(want) {
			t.Errorf("parse %.40q (length %d): status %d, bits %016x, want %016x (%v)",
				value, len(value), out[0], got, math.Float64bits(want), err)
		}
		out = out[9:]
	}
	for _, value := range invalid {
		if out[0] != 0 {
			t.Errorf("invalid parse accepted %q", value)
		}
		out = out[9:]
	}
}

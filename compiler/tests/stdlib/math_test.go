package stdlib_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"math/big"
	"math/rand/v2"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeMath(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the fixture uses Linux x86-64 system I/O")
	}
	input := []byte{}
	type sample struct {
		op       byte
		x, y     float64
		expected float64
	}
	var samples []sample
	add := func(op byte, x, y, expected float64) {
		input = append(input, op)
		input = binary.BigEndian.AppendUint64(input, math.Float64bits(x))
		input = binary.BigEndian.AppendUint64(input, math.Float64bits(y))
		samples = append(samples, sample{op, x, y, expected})
	}
	zero := math.Copysign(0, -1)
	inf := math.Inf(1)
	reference := newTrigReference(t)
	addTrig := func(value float64) {
		sine, cosine := reference(value)
		add(0, value, 0, sine)
		add(1, value, 0, cosine)
		add(2, value, 0, sine/cosine)
	}
	for _, x := range []float64{
		0, zero, math.SmallestNonzeroFloat64, math.MaxFloat64, inf, -inf, math.NaN(),
		1, -1, math.Nextafter(1, 0), math.Nextafter(1, 2), 1048576,
		math.Pi / 2, math.Nextafter(math.Pi/2, 1), math.Nextafter(math.Pi/2, 2),
		math.Pi * 32768, 1e27, -1e175, 1e284, 709, -744, -745, -746,
	} {
		addTrig(x)
		add(3, x, 0, math.Exp(x))
		add(4, x, 0, referenceLog(x))
	}
	for _, pair := range [][2]float64{
		{zero, -3}, {zero, 3}, {zero, 0.5}, {-8, 1.0 / 3}, {-1, inf}, {1, math.NaN()},
		{0.5, -1024}, {-2, 53}, {0, -inf}, {-inf, -7}, {math.NaN(), 0},
		{math.SmallestNonzeroFloat64, 0.5}, {2, 1000},
	} {
		add(5, pair[0], pair[1], math.Pow(pair[0], pair[1]))
	}
	add(5, math.Nextafter(1, 2), 1<<52, 2.718281828459045)
	rng := rand.New(rand.NewPCG(5, 3))
	for range 512 {
		x := math.Float64frombits(rng.Uint64())
		addTrig(x)
		x = math.Abs(x)
		add(4, x, 0, referenceLog(x))
		y := rng.Float64()*1456 - 746
		add(3, y, 0, math.Exp(y))
		z := rng.Float64()*2 + 0.125
		add(5, z, y, math.Pow(z, y))
	}
	program := build(t, "examples/cli/stdlib/math_values.tetra")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program)
	cmd.Stdin = bytes.NewReader(input)
	got, err := cmd.Output()
	if err != nil || len(got) != len(samples)*8 {
		t.Fatalf("native math results: %v, got %d bytes, want %d", err, len(got), len(samples)*8)
	}
	for _, sample := range samples {
		value := math.Float64frombits(binary.BigEndian.Uint64(got))
		got = got[8:]
		if !floatClose(value, sample.expected, sample.op == 5) {
			t.Errorf("op %d (%.17g, %.17g): got %.17g, want %.17g",
				sample.op, sample.x, sample.y, value, sample.expected)
		}
	}
}

func referenceLog(value float64) float64 {
	// Go's amd64 log needs a normal operand; the exact rescale handles subnormals.
	if value > 0 && value < 0x1p-1022 {
		return math.Log(value*0x1p54) - 54*math.Ln2
	}
	return math.Log(value)
}

func newTrigReference(t *testing.T) func(float64) (float64, float64) {
	t.Helper()
	// Use an independent decimal pi/2 and arbitrary precision quotient. This also
	// avoids cancellation in the standard library when the remainder is small.
	const decimal = "1.570796326794896619231321691639751442098584699687552910487472296153908203" +
		"14310449931401741267105853399107404325664115332354692230477529111586267970" +
		"40642405587251420513509692605527798223114744774651909822144054878329667230" +
		"64237824116893391582635600954572824283461730174305227163324106696803630124" +
		"57063686229350330315779408744076046048141462704585768218394629518000566526" +
		"52744102332606920734759707558047165286351828797959765460930586909663058965" +
		"5255927403723118"
	const precision = 1440
	halfPi, _, err := big.ParseFloat(decimal, 10, precision, big.ToNearestEven)
	if err != nil {
		t.Fatal(err)
	}
	return func(value float64) (float64, float64) {
		if math.Abs(value) <= math.Pi/4 || math.IsInf(value, 0) || math.IsNaN(value) {
			return math.Sincos(value)
		}
		newFloat := func() *big.Float { return new(big.Float).SetPrec(precision) }
		absolute := newFloat().SetFloat64(math.Abs(value))
		nearest := newFloat().Quo(absolute, halfPi)
		nearest.Add(nearest, newFloat().SetFloat64(0.5))
		multiple, _ := nearest.Int(nil)
		angle := newFloat().Mul(newFloat().SetInt(multiple), halfPi)
		angle.Sub(absolute, angle)
		theta, _ := angle.Float64()
		quadrant := int(multiple.Bit(0) | multiple.Bit(1)<<1)
		if value < 0 {
			theta = -theta
			quadrant = -quadrant & 3
		}
		left, right := math.Sincos(theta)
		switch quadrant {
		case 1:
			return right, -left
		case 2:
			return -left, -right
		case 3:
			return -right, left
		}
		return left, right
	}
}

func floatClose(got, want float64, power bool) bool {
	if math.IsNaN(want) {
		return math.IsNaN(got)
	}
	if got == want {
		return math.Signbit(got) == math.Signbit(want)
	}
	if math.IsInf(got, 0) || math.IsInf(want, 0) || math.Signbit(got) != math.Signbit(want) {
		return false
	}
	mean := math.Abs(want)
	step := math.Nextafter(mean, 0)
	ulp := max(mean-step, math.SmallestNonzeroFloat64)
	if power {
		return math.Abs(got-want) <= max(16*ulp, mean*3e-13)
	}
	return math.Abs(got-want) <= 8*ulp
}

func TestCoreMathCrossTargetObjects(t *testing.T) {
	for _, target := range []string{"macos-x64", "windows-x64"} {
		t.Run(target, func(t *testing.T) {
			fixture := testkit.RepoPath(t, "examples", "cli", "stdlib", "math_real.tetra")
			path := filepath.Join(t.TempDir(), "math.o")
			opt := compiler.BuildOptions{Jobs: 1, Emit: compiler.EmitNativeObject}
			if _, err := compiler.BuildFileWithStatsOpt(fixture, path, target, opt); err != nil {
				t.Fatal(err)
			}
			requireX64Object(t, path, target)
		})
	}
}

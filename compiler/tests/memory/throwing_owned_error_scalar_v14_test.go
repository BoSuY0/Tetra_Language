package memory

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

// throwingOwnedErrorScalarFamilyV14 is one admitted scalar or payload-free
// throw of a multi-variant owned error enum. mode renders the source mode
// expression, and modeAt evaluates it for one loop index.
type throwingOwnedErrorScalarFamilyV14 struct {
	name   string
	throws string
	relay  bool
	arms   string
	mode   func(fail bool) string
	modeAt func(index int, fail bool) int
}

// throwingOwnedErrorScalarSourceV14 inserts the scalar throws after the
// owned throw of the V14 frame. Mode 2 and 3 throw non-owning cases, so their
// iterations birth only the frame leaf and never the error leaf.
func throwingOwnedErrorScalarSourceV14(
	family throwingOwnedErrorScalarFamilyV14, iterations int, fail bool,
) string {
	frame := strings.Replace(throwingOwnedErrorMultiFrameV14,
		"    return fill()\n", family.throws+"    return fill()\n", 1)
	call := "step0"
	if family.relay {
		frame += `func step1(mode: Int) -> Int throws Fault uses alloc, mem:
    let n: Int = try step0(mode)
    return n
func step(mode: Int) -> Int throws Fault uses alloc, mem:
    let n: Int = try step1(mode)
    return n + 0
`
		call = "step"
	}
	return frame + throwingOwnedErrorMultiMainV14(
		iterations, family.mode(fail), call, family.arms,
	)
}

const (
	throwingOwnedErrorScalarCodeV14 = "    if mode == 2:\n        throw Fault.code(5)\n"
	throwingOwnedErrorScalarHaltV14 = "    if mode == 3:\n        throw Fault.halt\n"
	// The halt arm is zero only for mode 3 and the code arm only for the
	// payload 5, so a lost or rewritten tag selects a nonzero arm.
	throwingOwnedErrorScalarArmsV14 = `        case Fault.bytes(bytes):
            bytes.len - 8192
        case Fault.code(code):
            code - 5
        case Fault.halt:
            mode - 3`
)

func throwingOwnedErrorScalarFamiliesV14() []throwingOwnedErrorScalarFamilyV14 {
	cycle := func(period int) (func(bool) string, func(int, bool) int) {
		return func(fail bool) string {
				if fail {
					return fmt.Sprintf("index %% %d", period)
				}
				return "0"
			}, func(index int, fail bool) int {
				if fail {
					return index % period
				}
				return 0
			}
	}
	mode3, at3 := cycle(3)
	mode4, at4 := cycle(4)
	both := throwingOwnedErrorScalarCodeV14 + throwingOwnedErrorScalarHaltV14
	return []throwingOwnedErrorScalarFamilyV14{
		{
			name: "scalar_payload_throw", throws: throwingOwnedErrorScalarCodeV14,
			arms: throwingOwnedErrorScalarArmsV14, mode: mode3, modeAt: at3,
		},
		{
			name: "payload_free_throw",
			throws: strings.Replace(throwingOwnedErrorScalarHaltV14,
				"mode == 3", "mode == 2", 1),
			arms: `        case Fault.bytes(bytes):
            bytes.len - 8192
        case Fault.code(code):
            code + 9
        case Fault.halt:
            mode - 2`,
			mode: mode3, modeAt: at3,
		},
		{
			name: "scalar_and_payload_free", throws: both,
			arms: throwingOwnedErrorScalarArmsV14, mode: mode4, modeAt: at4,
		},
		{
			name: "scalar_default_arm", throws: both,
			arms: `        case Fault.bytes(bytes):
            bytes.len - 8192
        case _:
            0`,
			mode: mode4, modeAt: at4,
		},
		{
			name: "scalar_try_relay", throws: both, relay: true,
			arms: throwingOwnedErrorScalarArmsV14, mode: mode4, modeAt: at4,
		},
		{
			// Negative row: every iteration throws a non-owning case through
			// the owned tag-guarded catch cleanup. Only the frame leaf is
			// born, so one release of the zero error token breaks the
			// balance.
			name: "scalar_only_never_released", throws: both, relay: true,
			arms: throwingOwnedErrorScalarArmsV14,
			mode: func(fail bool) string {
				if fail {
					return "2 + index % 2"
				}
				return "2"
			},
			modeAt: func(index int, fail bool) int {
				if fail {
					return 2 + index%2
				}
				return 2
			},
		},
	}
}

// throwingOwnedErrorScalarBirthsV14 counts the frame leaf on every
// iteration and the result or owned error leaf only on modes 0 and 1.
func throwingOwnedErrorScalarBirthsV14(
	family throwingOwnedErrorScalarFamilyV14, iterations int, fail bool,
) uint64 {
	var births uint64
	for index := range iterations {
		births++
		if family.modeAt(index, fail) < 2 {
			births++
		}
	}
	return births
}

func TestThrowingOwnedErrorScalarThrowV14Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native scalar throw evidence requires linux-x64")
	}
	scratch := throwingOwnedErrorScratchV13(t)
	for _, family := range throwingOwnedErrorScalarFamiliesV14() {
		for _, fail := range []bool{false, true} {
			for _, v2 := range []bool{false, true} {
				name := fmt.Sprintf("%s/fail-%t/v2-%t", family.name, fail, v2)
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					var firstPeak int64
					for _, iterations := range []int{1000, 2000} {
						t.Run(strconv.Itoa(iterations), func(t *testing.T) {
							binary := throwingOwnedErrorBuildV14(t, scratch, family.name,
								throwingOwnedErrorScalarSourceV14(family, iterations, fail), v2)
							want := throwingOwnedErrorScalarBirthsV14(family, iterations, fail)
							peak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, binary, want)
							t.Logf("births=releases=%d peak=%d KiB", want, peak)
							if iterations == 1000 {
								firstPeak = peak
								return
							}
							if growth := peak - firstPeak; firstPeak > 0 && growth > 512 {
								t.Fatalf("exact RSS grew: 1000=%d 2000=%d KiB", firstPeak, peak)
							}
						})
					}
				})
			}
		}
	}
}

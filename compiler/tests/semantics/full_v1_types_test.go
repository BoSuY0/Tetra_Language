package compiler_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/testkit"
)

func requireMemoryCallABIV3Unsupported(
	t *testing.T,
	srcPath string,
	outPath string,
	target string,
	options compiler.BuildOptions,
) {
	t.Helper()
	_, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, target, options)
	want := `target "` + target +
		`" has no physical adapter for hidden Memory or owner-token CallABI v3`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("unsupported %s Memory CallABI v3 error = %v, want %q", target, err, want)
	}
	if _, statErr := os.Stat(outPath); !os.IsNotExist(statErr) {
		t.Fatalf(
			"unsupported %s Memory CallABI v3 wrote %s (stat error %v)",
			target,
			outPath,
			statErr,
		)
	}
}

func TestTypeFullV1ScalarLiteralRangesAndDirectMinima(t *testing.T) {
	t.Parallel()
	testkit.RequireCheckOK(t, `
func scalar_boundaries() -> Int:
    let int_max: Int = 2147483647
    let int_min: Int = -2147483648
    let i64_max: i64 = 9223372036854775807i64
    let i64_min: i64 = -9223372036854775808i64
    let u32_max: u32 = 4294967295u32
    if int_max < int_min:
        return 1
    if i64_max < i64_min:
        return 2
    if u32_max < 0u32:
        return 3
    return 0

func main() -> Int:
    return scalar_boundaries()
`)

	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "unsuffixed positive minimum magnitude is out of range",
			src:  "func main() -> Int:\n    return 2147483648\n",
			want: "exceeds Int range 0..2147483647",
		},
		{
			name: "i64 positive minimum magnitude is out of range",
			src:  "func main() -> Int:\n    let x: i64 = 9223372036854775808i64\n    return 0\n",
			want: "exceeds i64 range 0..9223372036854775807",
		},
		{
			name: "u32 plus one is out of range",
			src:  "func main() -> Int:\n    let x: u32 = 4294967296u32\n    return 0\n",
			want: "exceeds u32 range 0..4294967295",
		},
		{
			name: "u32 unary minus is forbidden",
			src:  "func main() -> Int:\n    let x: u32 = -1u32\n    return 0\n",
			want: "unary '-' is not defined for u32",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testkit.RequireCheckErrorContains(t, tc.src, tc.want)
		})
	}
}

func TestTypeFullV1ScalarOperatorsRejectMixedWidths(t *testing.T) {
	t.Parallel()
	for _, expr := range []string{
		"a + b",
		"a - b",
		"a * b",
		"a / b",
		"a % b",
		"a == b",
		"a < b",
	} {
		src := `
func bad(a: Int, b: i64) -> Int:
    if ` + expr + `:
        return 1
    return 0

func main() -> Int:
    return 0
`
		if !strings.Contains(expr, "==") && !strings.Contains(expr, "<") {
			src = `
func bad(a: Int, b: i64) -> Int:
    let value: Int = ` + expr + `
    return value

func main() -> Int:
    return 0
`
		}
		t.Run(
			strings.NewReplacer(" ", "_", "/", "divide", "%", "remainder").Replace(expr),
			func(t *testing.T) {
				testkit.RequireCheckErrorContains(t, src, "mixed scalar widths")
			},
		)
	}
	testkit.RequireCheckErrorContains(t, `
func main() -> Int:
    let narrow: Int = 1
    let wide: i64 = narrow
    return 0
`, "implicit numeric conversion")
}

func TestTypeFullV1ScalarArithmeticConversionsAndTrapRuntime(t *testing.T) {
	t.Parallel()
	src := `
func main() -> Int:
    let int_min: Int = -2147483648
    let i64_min: i64 = -9223372036854775808i64
    let u32_max: u32 = 4294967295u32
    if int_min / -1 != int_min:
        return 11
    if int_min % -1 != 0:
        return 12
    if i64_min / -1i64 != i64_min:
        return 13
    if i64_min % -1i64 != 0i64:
        return 14
    if u32_max + 1u32 != 0u32:
        return 15
    if 0u32 - 1u32 != u32_max:
        return 16
    if 2147483647 + 1 != int_min:
        return 17
    if core.i64_from_i32(-1) != -1i64:
        return 18
    if core.i64_from_u32(u32_max) != 4294967295i64:
        return 19
    let narrowed: Int? = core.i32_from_i64(2147483647i64)
    if let value = narrowed:
        if value != 2147483647:
            return 20
    else:
        return 21
    let rejected: Int? = core.i32_from_i64(2147483648i64)
    if rejected != none:
        return 22
    let unsigned: u32? = core.u32_from_i64(4294967295i64)
    if unsigned == none:
        return 23
    let negative: u32? = core.u32_from_i32(-1)
    if negative != none:
        return 24
    return 0
`
	trapSrc := `
func zero() -> Int:
    return 0

func main() -> Int:
    return 7 % zero()
`
	for name, opts := range map[string]compiler.BuildOptions{
		"unoptimized": {},
		"optimized":   {ReleaseOptimize: true},
	} {
		t.Run(name, func(t *testing.T) {
			stdout, exitCode := buildAndRunWithOptions(t, src, opts)
			if stdout != "" || exitCode != 0 {
				t.Fatalf("scalar boundary runtime = output %q exit %d", stdout, exitCode)
			}

			stdout, exitCode = buildAndRunWithOptions(t, trapSrc, opts)
			if stdout != "tetra: fatal scalar INTEGER_DIVIDE_BY_ZERO\n" {
				t.Fatalf("trap diagnostic = %q", stdout)
			}
			if exitCode != 70 {
				t.Fatalf("trap exit = %d, want 70", exitCode)
			}
		})
	}
}

func TestTypeFullV1ScalarCodegenBuildsAllSevenTargets(t *testing.T) {
	t.Parallel()
	src := `
func wide(a: i64, b: i64) -> i64:
    return (a + b) * 3i64 / 2i64 % 17i64

func unsigned(a: u32, b: u32) -> u32:
    return (a + b) * 3u32 / 2u32 % 17u32

func main() -> Int:
    if wide(-9223372036854775808i64, -1i64) == 0i64:
        return 1
    if unsigned(4294967295u32, 1u32) != 0u32:
        return 2
    return 0
`
	tmp := t.TempDir()
	entry := filepath.Join(tmp, "main.tetra")
	if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	for _, target := range []string{
		"linux-x64",
		"windows-x64",
		"macos-x64",
		"linux-x32",
		"linux-x86",
		"wasm32-wasi",
		"wasm32-web",
	} {
		t.Run(target, func(t *testing.T) {
			out := filepath.Join(tmp, "app-"+target)
			if _, err := compiler.BuildFileWithStatsOpt(
				entry,
				out,
				target,
				compiler.BuildOptions{Jobs: 1},
			); err != nil {
				t.Fatalf("build %s: %v", target, err)
			}
		})
	}
}

func TestCallableMemoryCallABIV3AuthenticatesHiddenBinding(t *testing.T) {
	t.Parallel()
	ownerTokens, err := callabi.NewOwnerTokenABIContractV1(nil)
	if err != nil {
		t.Fatalf("NewOwnerTokenABIContractV1: %v", err)
	}
	abi, err := callabi.DeriveLinuxX64CallABIV3(callabi.LinuxX64CallABIRequestV3{
		LogicalFunctionContractDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ParamLayouts: []callabi.LinuxX64ParamLayoutV2{{
			Mode:            callabi.LinuxX64ParamInputV2,
			InputValueSlots: 1,
		}},
		ParamValueSlots:   1,
		OwnerTokens:       ownerTokens,
		RequiresMemDomain: true,
	})
	if err != nil {
		t.Fatalf("DeriveLinuxX64CallABIV3: %v", err)
	}
	if abi.Schema != callabi.LinuxX64CallABISchemaV3 ||
		abi.MemoryDomainSlot != 0 || abi.AllocatorAuthoritySlot != 1 ||
		abi.SourceValueBaseSlot != 2 || abi.PhysicalParamSlots != 3 {
		t.Fatalf("CallABI v3 hidden order = %#v", abi)
	}
	if abi.LogicalDigest == abi.PhysicalDigest || abi.Digest != abi.PhysicalDigest {
		t.Fatalf("logical/physical digest namespaces are not distinct: %#v", abi)
	}

	expected := callabi.MemoryDomainBindingV1{DomainHandle: 0x101, AllocatorAuthority: 0x202}
	process := callabi.MemoryDomainBindingV1{DomainHandle: 0x303, AllocatorAuthority: 0x404}
	if err := callabi.AuthenticateMemoryDomainBindingV1(expected, expected, process); err != nil {
		t.Fatalf("authenticate exact binding: %v", err)
	}
	for name, supplied := range map[string]callabi.MemoryDomainBindingV1{
		"missing": {},
		"swapped": {
			DomainHandle:       expected.AllocatorAuthority,
			AllocatorAuthority: expected.DomainHandle,
		},
		"process root substitution": process,
	} {
		t.Run(name, func(t *testing.T) {
			if err := callabi.AuthenticateMemoryDomainBindingV1(expected, supplied, process); err == nil {
				t.Fatalf("accepted %s binding %#v", name, supplied)
			}
		})
	}
	if err := callabi.AuthenticateMemoryDomainBindingV1(process, process, process); err != nil {
		t.Fatalf("authenticate exact process entry binding: %v", err)
	}
}

func TestCallableExternalUsesMemExportRejectsBeforeLowering(t *testing.T) {
	t.Parallel()
	testkit.RequireCheckErrorContains(t, `
@export("ffi_allocating")
func allocating() -> Int
uses mem:
    return 0

func main() -> Int:
    return 0
`, "@export function with normalized 'uses mem' is forbidden by CallABI v3")
}

package memory_test

import (
	"runtime"
	"strings"
	"testing"
)

const structOptionalFieldSourceV3 = `struct S:
    data: []u8?
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func step() -> Int uses alloc, mem:
    let s: S = S(data: fill())
    if let d = s.data:
        return d.len - 1048576
    return 1
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + step()
        i = i + 1
    return bad
`

func TestStructOptionalFieldRunsV3(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, source string }{
		{"L20_present", structOptionalFieldSourceV3},
		{"absent", strings.Replace(strings.Replace(structOptionalFieldSourceV3,
			"S(data: fill())", "S(data: none)", 1), "    return 1\n", "    return 0\n", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(t, test.name, test.source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			if err := runUnderAddressSpaceCapV1(binary, 1600000); err != nil {
				t.Fatalf("1500 iterations under the address-space cap: %v", err)
			}
		})
	}
}

func TestStructOptionalFieldDefaultAndProducerBoundaryV3(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source, want string
		defaultLane        bool
	}{
		{"default_selects_v2", structOptionalFieldSourceV3, "", true},
		{"returned_struct_refused", `struct S:
    data: []u8?
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(16)
func make() -> S uses alloc, mem:
    return S(data: fill())
func main() -> Int uses alloc, mem:
    let s: S = make()
    if let d = s.data:
        return d.len - 16
    return 1
`, "owned optional struct return is not supported for 'S'", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var err error
			if test.defaultLane {
				var binaryPath string
				binaryPath, err = buildDefaultLaneSourceV1(t, test.name, test.source)
				if err != nil {
					t.Fatalf("selected V2 default build: %v", err)
				}
				if err := runUnderAddressSpaceCapV1(binaryPath, 1600000); err != nil {
					t.Fatalf("selected V2 default native result: %v", err)
				}
				return
			} else {
				_, err = buildBlockLocalSource(t, test.name, test.source)
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("build error = %v, want %q", err, test.want)
			}
			if !test.defaultLane && (strings.Contains(err.Error(), "plir:") ||
				strings.Contains(err.Error(), "lower:")) {
				t.Fatalf("unsupported returned struct reached a later compiler stage: %v", err)
			}
		})
	}
}

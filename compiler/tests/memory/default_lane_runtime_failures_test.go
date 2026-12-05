package memory_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
)

// The default lane's long-loop EXIT(2) family exhausts virtual memory without
// releasing owners. Keep its bounded correctness coverage separate from release
// admission. The four D3 throwing shapes must run on explicit V2.
func TestDefaultLaneRuntimeFailuresReducedOwners(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const oneOwnerResult = 65536 + 17 + 29
	const controlFlowRefusal = "release lifecycle unsupported: control flow"
	tests := []struct {
		name, source, call, v2Refusal string
		want                          int
	}{
		{
			name: "L22_generic_box",
			source: `
struct Holder<T>:
    value: T
func wrap<T>(x: consume T) -> Holder<T>:
    return Holder<T>(value: x)
func step() -> Int uses alloc, mem:
    let seed: []u8 = fill()
    let b: Holder<[]u8> = wrap(seed)
    return b.value.len + b.value[0] + b.value[65535]
`,
			call: "step()", want: oneOwnerResult,
		},
		{
			name: "L21_enum_struct_payload",
			source: `
struct Box:
    value: []u8
enum E:
    case b(Box)
    case none_
func step() -> Int uses alloc, mem:
    let e: E = E.b(Box(value: fill()))
    match e:
    case E.b(box):
        return box.value.len + box.value[0] + box.value[65535]
    case E.none_:
        return 1
`,
			call: "step()", want: oneOwnerResult,
		},
		{
			name: "L27_match_expression",
			source: `
enum Packet:
    case bytes([]u8)
    case empty
func step() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(fill())
    let n: Int = match p:
        case Packet.bytes(x):
            x.len + x[0] + x[65535]
        case Packet.empty:
            1
    return n
`,
			call: "step()", want: oneOwnerResult,
		},
		{
			name: "T05_catch_owned_result",
			source: `
func make(flag: Bool) -> []u8 throws Err uses alloc, mem:
    if flag:
        throw Err.failed
    return fill()
func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = catch make(flag):
    case Err.failed:
        fill()
    return xs.len + xs[0] + xs[65535]
`,
			call: "step(i % 3 == 0)", want: oneOwnerResult,
			v2Refusal: controlFlowRefusal,
		},
		{
			name: "T07_return_try_branch",
			source: `
func make(flag: Bool) -> []u8 throws Err uses alloc, mem:
    if flag:
        throw Err.failed
    return fill()
func pick(flag: Bool, alt: Bool) -> []u8 throws Err uses alloc, mem:
    if alt:
        return try make(flag)
    return fill()
func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = catch pick(flag, true):
    case Err.failed:
        fill()
    return xs.len + xs[0] + xs[65535]
`,
			call: "step(i % 3 == 0)", want: oneOwnerResult,
			v2Refusal: controlFlowRefusal,
		},
		{
			name: "T08_owners_across_throw",
			source: `
func work(flag: Bool) -> Int throws Err uses alloc, mem:
    let a: []u8 = fill()
    let b: []u8 = fill()
    if flag:
        throw Err.failed
    return a.len + b.len + a[0] + a[65535] + b[0] + b[65535]
func step(flag: Bool) -> Int uses alloc, mem:
    return catch work(flag):
    case Err.failed:
        131164
`,
			call: "step(i % 3 == 0)", want: 2 * oneOwnerResult,
		},
		{
			name: "T09_throwing_struct",
			source: `
struct Box:
    value: []u8
func work(flag: Bool) -> Box throws Err uses alloc, mem:
    let b: Box = Box(value: fill())
    if flag:
        throw Err.failed
    return b
func step(flag: Bool) -> Int uses alloc, mem:
    let b: Box = catch work(flag):
    case Err.failed:
        Box(value: fill())
    return b.value.len + b.value[0] + b.value[65535]
`,
			call: "step(i % 3 == 0)", want: oneOwnerResult,
		},
		{
			name: "T10_try_condition",
			source: `
func make(flag: Bool) -> []u8 throws Err uses alloc, mem:
    if flag:
        throw Err.failed
    return fill()
func run(flag: Bool) -> Int throws Err uses alloc, mem:
    let xs: []u8 = try make(flag)
    if xs.len > 0:
        return xs.len + xs[0] + xs[65535]
    return 1
func step(flag: Bool) -> Int uses alloc, mem:
    return catch run(flag):
    case Err.failed:
        65582
`,
			call: "step(i % 3 == 0)", want: oneOwnerResult,
			v2Refusal: controlFlowRefusal,
		},
		{
			name: "T11_throwing_enum",
			source: `
enum Packet:
    case bytes([]u8)
    case empty
func mk(flag: Bool) -> Packet throws Err uses alloc, mem:
    if flag:
        throw Err.failed
    return Packet.bytes(fill())
func run(flag: Bool) -> Int throws Err uses alloc, mem:
    let p: Packet = try mk(flag)
    match p:
    case Packet.bytes(x):
        return x.len + x[0] + x[65535]
    case Packet.empty:
        return 1
func step(flag: Bool) -> Int uses alloc, mem:
    return catch run(flag):
    case Err.failed:
        65582
`,
			call: "step(i % 3 == 0)", want: oneOwnerResult,
		},
		{
			name: "T12_throwing_optional",
			source: `
func mk(flag: Bool) -> []u8? throws Err uses alloc, mem:
    if flag:
        throw Err.failed
    return fill()
func run(flag: Bool) -> Int throws Err uses alloc, mem:
    let o: []u8? = try mk(flag)
    if let x = o:
        return x.len + x[0] + x[65535]
    return 1
func step(flag: Bool) -> Int uses alloc, mem:
    return catch run(flag):
    case Err.failed:
        65582
`,
			call: "step(i % 3 == 0)", want: oneOwnerResult,
		},
		{
			name: "T14_try_struct_field",
			source: `
struct Box:
    value: []u8
func make(flag: Bool) -> []u8 throws Err uses alloc, mem:
    if flag:
        throw Err.failed
    return fill()
func run(flag: Bool) -> Int throws Err uses alloc, mem:
    var b: Box = Box(value: fill())
    b.value = try make(flag)
    return b.value.len + b.value[0] + b.value[65535]
func step(flag: Bool) -> Int uses alloc, mem:
    return catch run(flag):
    case Err.failed:
        65582
`,
			call: "step(i % 3 == 0)", want: oneOwnerResult,
		},
	}
	for _, test := range tests {
		for _, explicitV2 := range []bool{false, true} {
			lane := "default"
			if explicitV2 {
				lane = "explicit_v2"
			}
			t.Run(test.name+"/"+lane, func(t *testing.T) {
				dir := t.TempDir()
				input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
				source := "enum Err:\n    case failed\n" + test.source +
					defaultLaneRuntimeFailureFill + `
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 9:
        let actual: Int = ` + test.call + `
        if actual != ` + strconv.Itoa(test.want) + `:
            return 37
        i = i + 1
    return 0
`
				if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
				options := compiler.BuildOptions{Jobs: 1}
				if explicitV2 {
					options.MemoryRuntimePolicy = compiler.MemoryRuntimeV2
				}
				_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options)
				if err != nil {
					if explicitV2 && test.v2Refusal != "" &&
						strings.Contains(err.Error(), test.v2Refusal) {
						t.Logf("existing explicit-V2 refusal: %v", err)
						return
					}
					t.Fatalf("build: %v", err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				command := exec.CommandContext(ctx, "sh", "-c",
					`ulimit -v 1600000 || exit 1; exec "$1"`, "default-lane-probe", output)
				if contents, err := command.CombinedOutput(); err != nil {
					t.Fatalf("native result: %v\n%s", err, contents)
				}
			})
		}
	}
}

const defaultLaneRuntimeFailureFill = `
func fill() -> []u8 uses alloc, mem:
    var xs: []u8 = core.make_u8(65536)
    xs[0] = 17
    xs[65535] = 29
    return xs
`

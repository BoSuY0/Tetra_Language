package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
)

const heapSumNativeFillV10c = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(65536)
    bytes[0] = 7
    bytes[65535] = 11
    return bytes
`

func TestHeapSumFrameNativeV10c(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	scratch := filepath.Join(root, ".cache", "heap-sum-frames-v10c")
	if session := os.Getenv("W3_SESSION"); session != "" {
		// W3 sessions may be nested labels such as "w13/lane".
		if !filepath.IsLocal(session) {
			t.Fatal("invalid test session")
		}
		scratch = filepath.Join(root, ".cache", "memory-w3-20261011", session,
			"w10c", "heap-sum-native-tests")
	}
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	packet := `enum Packet:
    case bytes([]u8)
    case empty
`
	for _, row := range []struct{ name, prefix, body string }{
		{"match_iflet_03", packet + `func count(p: consume Packet) -> Int:
    match p:
    case Packet.bytes(a):
        return a.len
    case Packet.empty:
        return 0
`, `    let p: Packet = Packet.bytes(fill())
    return count(p) - 65536
`},
		{"enum_payload_03", `enum Mixed:
    case pair(String, []u8)
    case empty
`, `    let value: Mixed = Mixed.pair("hello".copy(), fill())
    match value:
    case Mixed.pair(text, bytes):
        return text.len + bytes.len - 65541
    case Mixed.empty:
        return 1
`},
		{"enum_payload_04", packet, `    var packet: Packet = Packet.empty
    if i % 2 == 0:
        packet = Packet.bytes(fill())
    match packet:
    case Packet.bytes(a):
        return a.len - 65536
    case Packet.empty:
        return i % 2 - 1
`},
		{"enum_payload_05", packet + `func forward(value: consume Packet) -> Packet:
    return value
`, `    let first: Packet = Packet.bytes(fill())
    let second: Packet = forward(first)
    match second:
    case Packet.bytes(a):
        return a.len - 65536
    case Packet.empty:
        return 1
`},
		{"optional_sum_03", `func count(value: consume []u8?) -> Int:
    if let a = value:
        return a.len
    return 0
`, `    let value: []u8? = fill()
    return count(value) - 65536
`},
		{"optional_sum_06", `enum Either:
    case bytes([]u8)
    case text(String)
`, `    var value: Either = Either.text("hello".copy())
    if i % 2 == 0:
        value = Either.bytes(fill())
    match value:
    case Either.bytes(a):
        return a.len - 65536
    case Either.text(text):
        return text.len - 5
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, v2 := range []bool{false, true} {
				t.Run(fmt.Sprintf("v2-%v", v2), func(t *testing.T) {
					dir, err := os.MkdirTemp(scratch, row.name+"-")
					if err != nil {
						t.Fatal(err)
					}
					source := row.prefix + heapSumNativeFillV10c +
						"func step(i: Int) -> Int uses alloc, mem:\n" + row.body + `
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1000:
        if step(i) != 0:
            return 1
        i = i + 1
    return 0
`
					input, binary := filepath.Join(dir, "sum.tetra"), filepath.Join(dir, "sum")
					if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
						t.Fatal(err)
					}
					stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
						compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: v2, EmitMemoryReport: true})
					if err != nil {
						t.Fatal(err)
					}
					if stats.MemoryRuntimeSelection == nil ||
						stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
						t.Fatalf("sum frame selected another route: %+v", stats.MemoryRuntimeSelection)
					}
					runIsolatedNativeRSSV1(t, row.name, binary, 1600000, 64*1024)
				})
			}
		})
	}
}

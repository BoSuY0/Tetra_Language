package memory_test

import (
	"runtime"
	"testing"
)

func TestOptionalGenerationLastUseNativeV4(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, body string }{
		{"alias_rebinding", `    var o: []u8? = fill()
    if let view = o:
        var saved: []u8 = view
        o = none
        saved = fill()
        return saved[0] - 1
    return 1
`},
		{"consume_return_last_use", `    var o: []u8? = fill()
    if let view = o:
        let before: Int = view[0] - 1
        o = identity(o)
        return before
    return 1
`},
		{"one_iteration", `    var o: []u8? = fill()
    var bad: Int = 0
    if let view = o:
        for i in 0..<1:
            bad = view[0] - 1
            o = none
    return bad
`},
		{"zero_iterations", `    var o: []u8? = fill()
    if let view = o:
        for i in 0..<0:
            o = none
        return view[0] - 1
    return 1
`},
		{"absent_consume_return", `    var o: []u8? = none
    o = identity(o)
    if let view = o:
        return view[0]
    return 0
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := payloadViewNativePrefixV4 + `func identity(old: consume []u8?) -> []u8? uses mem:
    return old
func step() -> Int uses alloc, mem:
` + test.body + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 3000:
        bad = bad + step()
        i = i + 1
    return bad
`
			path := buildDeferExitProbeV2(t, source, "")
			runIsolatedNativeRSSV1(t, "v2", path, 1600000, 64*1024)
		})
	}
}

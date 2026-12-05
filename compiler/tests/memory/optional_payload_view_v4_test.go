package memory_test

import (
	"runtime"
	"testing"
)

const payloadViewNativePrefixV4 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(1048576)
    bytes[0] = 1
    return bytes
`

func TestOptionalPayloadViewLastUseNativeV4(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, body string }{
		{"last_use", `    var o: []u8? = fill()
    if let view = o:
        let before: Int = view[0] - 1
        o = none
        return before
    return 1
`},
		{"scope_end", `    var o: []u8? = fill()
    var before: Int = 1
    if let view = o:
        before = view[0] - 1
    o = fill()
    return before
`},
		{"sibling_rebinding", `    var o: []u8? = fill()
    var before: Int = 1
    if let view = o:
        before = view[0] - 1
    o = fill()
    if let view = o:
        return before + view[0] - 1
    return 1
`},
		{"early_return", `    var o: []u8? = fill()
    if let view = o:
        let before: Int = view[0] - 1
        o = none
        return before
        return view[0]
    return 1
`},
		{"loop_local_view", `    var o: []u8? = fill()
    var i: Int = 0
    var bad: Int = 0
    while i < 3:
        if let view = o:
            bad = bad + view[0] - 1
            o = fill()
        i = i + 1
    return bad
`},
		{"match_last_use", `    var o: []u8? = fill()
    match o:
    case some(view):
        let before: Int = view[0] - 1
        o = none
        return before
    case none:
        return 1
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := payloadViewNativePrefixV4 + "func step() -> Int uses alloc, mem:\n" +
				test.body + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + step()
        i = i + 1
    return bad
`
			path := buildDeferExitProbeV2(t, source, "")
			runIsolatedNativeRSSV1(t, "v2", path, 1600000, 64*1024)
		})
	}
}

package lower

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

const closureThrowingFrameSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb()
func main() -> Int:
    return 0
`

const closureThrowingStringFrameSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let text: String = "abcdef".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb()
func main() -> Int:
    return 0
`

func TestThrowingClosureFrameLowerV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{name: "slice-scope-exit", source: closureThrowingFrameSourceV12},
		{name: "string-scope-exit", source: closureThrowingStringFrameSourceV12},
	} {
		t.Run(row.name, func(t *testing.T) {
			lowerThrowingClosureFrameSourceV12(t, row.source)
		})
	}
}

func lowerThrowingClosureFrameSourceV12(t *testing.T, source string) {
	t.Helper()
	checked := checkThrowingClosureFrameSourceV12(t, source)
	if _, err := lowerTestProgramWithOptions(checked, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	}); err != nil {
		t.Fatal(err)
	}
}

func checkThrowingClosureFrameSourceV12(
	t *testing.T,
	source string,
) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(source),
		"closure-throwing-frame-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

// The wave 12 variant work admitted three shapes that the V12 near-miss test
// still refused. This successor keeps the same source mutations and pins the
// admission. A third observation and a second owned carrier stay closed.
func TestThrowingClosureFrameLowerFormerNearMissesV13(t *testing.T) {
	replace := func(source string, pairs ...string) string {
		for i := 0; i+1 < len(pairs); i += 2 {
			if !strings.Contains(source, pairs[i]) {
				t.Fatalf("source mutation anchor %q is missing", pairs[i])
			}
			source = strings.Replace(source, pairs[i], pairs[i+1], 1)
		}
		return source
	}
	base := closureThrowingFrameSourceV12
	multiField := replace(base,
		"    cb: fn() -> Int\n", "    cb: fn() -> Int\n    marker: Int\n",
		"Holder(cb: callback)", "Holder(cb: callback, marker: 1)",
	)
	ownerInput := replace(base,
		"func make(fail: Bool)", "func make(data: consume []u8, fail: Bool)",
		"    let data: []u8 = core.make_u8(64)\n", "",
		"    let holder: Holder = try make(fail)\n",
		"    let data: []u8 = core.make_u8(64)\n"+
			"    let holder: Holder = try make(data, fail)\n",
	)
	twoObservations := replace(base,
		"    return holder.cb()\n",
		"    let first: Int = holder.cb()\n"+
			"    let second: Int = holder.cb()\n"+
			"    return first + second\n",
	)
	for _, row := range []struct{ name, source string }{
		{name: "multi-field-frame", source: multiField},
		{name: "owner-input", source: ownerInput},
		{name: "two-observations", source: twoObservations},
	} {
		t.Run(row.name, func(t *testing.T) {
			lowerThrowingClosureFrameSourceV12(t, row.source)
		})
	}
}

func TestThrowingClosureFrameLowerRefusesNearMissesV13(t *testing.T) {
	base := closureThrowingFrameSourceV12
	three := strings.Replace(base, "    return holder.cb()\n",
		"    let first: Int = holder.cb()\n"+
			"    let second: Int = holder.cb()\n"+
			"    let third: Int = holder.cb()\n"+
			"    return first + second + third\n", 1)
	twoOwned := strings.Replace(base, "    cb: fn() -> Int\n",
		"    cb: fn() -> Int\n    other: fn() -> Int\n", 1)
	twoOwned = strings.Replace(twoOwned, "Holder(cb: callback)",
		"Holder(cb: callback, other: second)", 1)
	twoOwned = strings.Replace(twoOwned, "    let holder: Holder = Holder(",
		"    let more: []u8 = core.make_u8(8)\n"+
			"    let second: fn() -> Int = fn() -> Int:\n"+
			"        return more[0]\n"+
			"    let holder: Holder = Holder(", 1)
	for _, row := range []struct{ name, source, want string }{
		{
			name: "three-observations", source: three,
			want: "plir: call make hands back owned field \"cb\" of type " +
				"\"__v7_closure_erased_8c7614ae0acded2b6eb4589b\", which the " +
				"release plan cannot anchor an allocation on",
		},
		{
			name: "two-owned-carriers", source: twoOwned,
			want: "plir: throwing closure frame try lacks direct throwing call",
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			if row.source == base {
				t.Fatal("source mutation did not apply")
			}
			checked := checkThrowingClosureFrameSourceV12(t, row.source)
			_, err := lowerTestProgramWithOptions(checked, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true,
				PhysicalOwnerTokenABI: true,
			})
			if err == nil || err.Error() != row.want {
				t.Fatalf("near-miss diagnostic = %v, want %q", err, row.want)
			}
		})
	}
}

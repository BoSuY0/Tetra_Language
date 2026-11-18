package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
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

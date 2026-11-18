package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const closureThrowingMultiFieldSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
    marker: Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback, marker: 1)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb()
func main() -> Int:
    return 0
`

const closureThrowingOwnerInputSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(data: consume []u8, fail: Bool) -> Holder throws Failure uses alloc, mem:
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let holder: Holder = try make(data, fail)
    return holder.cb()
func main() -> Int:
    return 0
`

const closureThrowingSecondObservationSourceV12 = `enum Failure:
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
    let first: Int = holder.cb()
    let second: Int = holder.cb()
    return first + second
func main() -> Int:
    return 0
`

const closureThrowingGenericSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make<T>(tag: T, fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(0, fail)
    return holder.cb()
func main() -> Int:
    return 0
`

func TestThrowingClosureFrameMultiFieldV12(t *testing.T) {
	checked := checkClosureThrowingFrameSourceV12(
		t,
		closureThrowingMultiFieldSourceV12,
	)
	producer := checked.FuncSigs["make"]
	if !ThrowingClosureFrameProducerV12(producer, checked.Types) {
		t.Fatal("multi-field throwing closure producer was not proved")
	}
	field, proved := ThrowingClosureFrameCarrierV12(producer.ReturnType, checked.Types)
	if !proved || field.Name != "cb" || field.Offset != 0 {
		t.Fatalf("multi-field throwing carrier = %#v, proved=%v", field, proved)
	}
	for _, function := range checked.Funcs {
		if function.Name == "work" && !ThrowingClosureFrameCallerV12(function, checked) {
			t.Fatal("multi-field throwing closure caller was not proved")
		}
	}
	if checked.FuncSigs["work"].ReleaseLifecycleUnsupported != "" {
		t.Fatalf("multi-field caller signature = %#v", checked.FuncSigs["work"])
	}
}

func TestThrowingClosureFrameOwnerInputShapeV12(t *testing.T) {
	checked := checkClosureThrowingFrameSourceV12(t, closureThrowingOwnerInputSourceV12)
	producer := checked.FuncSigs["make"]
	if !ThrowingClosureFrameProducerV12(producer, checked.Types) ||
		!ThrowingClosureFrameOwnerInputV12(producer, checked.Types) {
		t.Fatalf("owner-input producer was not proved: %#v", producer)
	}
	proved := false
	for _, function := range checked.Funcs {
		if function.Name == "work" {
			proved = ThrowingClosureFrameCallerV12(function, checked)
		}
	}
	if !proved || checked.FuncSigs["work"].ReleaseLifecycleUnsupported != "" {
		t.Fatalf("owner-input caller was not admitted: %#v", checked.FuncSigs["work"])
	}
}

func TestThrowingClosureFrameSecondObservationV12(t *testing.T) {
	checked := checkClosureThrowingFrameSourceV12(
		t,
		closureThrowingSecondObservationSourceV12,
	)
	proved := false
	for _, function := range checked.Funcs {
		if function.Name == "work" {
			proved = ThrowingClosureFrameCallerV12(function, checked)
		}
	}
	if !proved || checked.FuncSigs["work"].ReleaseLifecycleUnsupported != "" {
		t.Fatalf("second observation was not admitted: %#v", checked.FuncSigs["work"])
	}
}

func TestThrowingClosureFrameRefusesThirdObservationV12(t *testing.T) {
	source := strings.Replace(
		closureThrowingSecondObservationSourceV12,
		"    return first + second\n",
		"    let third: Int = holder.cb()\n    return first + second + third\n",
		1,
	)
	checked := checkClosureThrowingFrameSourceV12(t, source)
	for _, function := range checked.Funcs {
		if function.Name == "work" && ThrowingClosureFrameCallerV12(function, checked) {
			t.Fatal("third observation unexpectedly entered the bounded frame")
		}
	}
}

func TestThrowingClosureFrameGenericInstanceV12(t *testing.T) {
	checked := checkClosureThrowingFrameSourceV12(t, closureThrowingGenericSourceV12)
	producers := 0
	for name, sig := range checked.FuncSigs {
		if !ThrowingClosureFrameProducerV12(sig, checked.Types) {
			continue
		}
		if sig.Generic {
			t.Fatalf("generic template %q gained concrete producer authority", name)
		}
		producers++
	}
	callers := 0
	for _, function := range checked.Funcs {
		if function.Name == "work" && ThrowingClosureFrameCallerV12(function, checked) {
			callers++
		}
	}
	if producers != 1 || callers != 1 ||
		checked.FuncSigs["work"].ReleaseLifecycleUnsupported != "" {
		t.Fatalf(
			"generic throwing frame producers=%d callers=%d work=%#v",
			producers,
			callers,
			checked.FuncSigs["work"],
		)
	}
}

// TestThrowingClosureFrameGenericCaptureRefusalV12 keeps generic captures
// out of the one admitted generic template. Each captured row reaches the
// managed-closure guard; the generic-struct row never gets that far because
// generic struct layout refuses the type parameter first, as it did at 10c.
func TestThrowingClosureFrameGenericCaptureRefusalV12(t *testing.T) {
	const guard = "generic, async, or semantic-clause managed closures are unsupported"
	for _, tc := range []struct {
		name, holder, closure, want string
	}{
		{
			name:   "captures-type-parameter-value",
			holder: "struct Holder:\n    cb: fn() -> Int\n",
			closure: "func make<T>(tag: T, fail: Bool) -> Holder throws Failure uses alloc, mem:\n" +
				"    let data: []u8 = core.make_u8(64)\n" +
				"    let callback: fn() -> Int = fn() -> Int:\n" +
				"        let copy: T = tag\n" +
				"        return data[0]\n",
			want: guard,
		},
		{
			name:   "captures-type-parameter-slice",
			holder: "struct Holder:\n    cb: fn() -> Int\n",
			closure: "func make<T>(tag: T, fail: Bool) -> Holder throws Failure uses alloc, mem:\n" +
				"    let data: []T = core.make_u8(64)\n" +
				"    let callback: fn() -> Int = fn() -> Int:\n" +
				"        return 0 + len(data)\n",
			want: guard,
		},
		{
			name:   "generic-holder-struct",
			holder: "struct Holder<T>:\n    cb: fn() -> T\n",
			closure: "func make<T>(tag: T, fail: Bool) -> Holder<T> throws Failure uses alloc, mem:\n" +
				"    let data: []u8 = core.make_u8(64)\n" +
				"    let callback: fn() -> T = fn() -> T:\n" +
				"        return tag\n",
			want: "unknown type 'T'",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			holderType := "Holder"
			if strings.Contains(tc.holder, "<T>") {
				holderType = "Holder<T>"
			}
			workType := "Holder"
			if holderType != "Holder" {
				workType = "Holder<Int>"
			}
			source := "enum Failure:\n    case failed\n" + tc.holder + tc.closure +
				"    let holder: " + holderType + " = " + holderType + "(cb: callback)\n" +
				"    if fail:\n        throw Failure.failed\n    return holder\n" +
				"func work(fail: Bool) -> Int throws Failure uses alloc, mem:\n" +
				"    let holder: " + workType + " = try make(0, fail)\n" +
				"    return holder.cb()\nfunc main() -> Int:\n    return 0\n"
			file, err := frontend.ParseFile([]byte(source), "generic-closure-refusal-v12.tetra")
			if err != nil {
				t.Fatal(err)
			}
			_, err = CheckWorldOpt(&module.World{
				EntryModule: file.Module,
				Files:       []*frontend.FileAST{file},
				ByModule:    map[string]*frontend.FileAST{file.Module: file},
			}, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true,
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("generic capture refusal = %v, want %q", err, tc.want)
			}
		})
	}
}

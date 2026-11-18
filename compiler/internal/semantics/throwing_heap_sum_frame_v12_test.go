package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const throwingHeapSumPrefixV12 = `enum Fault:
    case failed
enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
`

func checkThrowingHeapSumV12(t *testing.T, source string) (*CheckedProgram, *frontend.FileAST) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "throwing-heap-sum-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked, file
}

func checkedThrowingHeapSumFunctionV12(
	t *testing.T, checked *CheckedProgram, name string,
) *CheckedFunc {
	t.Helper()
	for index := range checked.Funcs {
		if checked.Funcs[index].Name == name {
			return &checked.Funcs[index]
		}
	}
	t.Fatalf("checked program has no %s function", name)
	return nil
}

func TestReviewThrowingHeapSumBorrowedReturnProducerV12(t *testing.T) {
	file, err := frontend.ParseFile([]byte(`enum Fault:
    case failed
enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func lend(value: borrow []u8, fail: Bool) -> borrow []u8 throws Fault:
    if fail:
        throw Fault.failed
    return value
func step(value: borrow []u8, fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try lend(value, fail))
    return 0
func main() -> Int:
    return 0
`), "borrowed-return-producer-v12.tetra")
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
	const want = "throwing heap sum frame V12: requires a checked synchronous owned producer"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("borrowed-return classification = %v, want %q", err, want)
	}
}

func TestThrowingHeapSumFrameStagesPrivateSourceV12(t *testing.T) {
	text := throwingHeapSumPrefixV12 +
		`func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(fail))
    return 0
func main() -> Int:
    return 0
`
	checked, source := checkThrowingHeapSumV12(t, text)
	var original *frontend.FuncDecl
	for _, fn := range source.Funcs {
		if fn.Name == "step" {
			original = fn
		}
	}
	if original == nil || len(original.Body) != 2 {
		t.Fatal("source fixture lost its direct constructor")
	}
	literal := original.Body[0].(*frontend.LetStmt).Value.(*frontend.CallExpr)
	if _, tried := literal.Args[1].(*frontend.TryExpr); !tried {
		t.Fatal("source constructor was changed in place")
	}
	for _, fn := range checked.Funcs {
		if fn.Name != "step" {
			continue
		}
		if fn.Decl == original || len(fn.Decl.Body) != 4 {
			t.Fatalf("checked frame was not privately staged: %#v", fn.Decl.Body)
		}
		for index := 0; index < 2; index++ {
			local, ok := fn.Decl.Body[index].(*frontend.LetStmt)
			if !ok || !strings.HasPrefix(local.Name, "$throwing_sum_v12_") {
				t.Fatalf("staged owner %d = %#v", index, fn.Decl.Body[index])
			}
		}
		return
	}
	t.Fatal("checked program has no staged step function")
}

func TestThrowingHeapSumFrameLeavesSingleOwnerStringEnumV12(t *testing.T) {
	checkThrowingHeapSumV12(t, `enum Fault:
    case failed
enum TextValue:
    case some(String)
    case empty
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "abc".copy()
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let value: TextValue = TextValue.some(try make(fail))
    match value:
    case TextValue.some(text):
        return text.len - 3
    case TextValue.empty:
        return 1
func main() -> Int:
    return 0
`)
}

func TestThrowingHeapSumFrameAnchorsConsumeArgumentV12(t *testing.T) {
	checked, _ := checkThrowingHeapSumV12(t, `enum Fault:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
func count(value: consume []u8) -> Int:
    return value.len
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    return count(try make(fail)) - 64
func main() -> Int:
    return 0
`)
	work := checkedThrowingHeapSumFunctionV12(t, checked, "work")
	if len(work.Decl.Body) != 2 {
		t.Fatalf("work body has %d statements, want anchor and return", len(work.Decl.Body))
	}
	anchor, ok := work.Decl.Body[0].(*frontend.LetStmt)
	if !ok || !strings.HasPrefix(anchor.Name, "$throwing_sum_v12_") {
		t.Fatalf("consume anchor = %#v", work.Decl.Body[0])
	}
	tried, ok := anchor.Value.(*frontend.TryExpr)
	if !ok {
		t.Fatalf("consume anchor value = %#v, want try", anchor.Value)
	}
	if call, ok := tried.X.(*frontend.CallExpr); !ok || call.Name != "make" {
		t.Fatalf("consume anchor producer = %#v", tried.X)
	}
	returned := work.Decl.Body[1].(*frontend.ReturnStmt)
	binary := returned.Value.(*frontend.BinaryExpr)
	consume := binary.Left.(*frontend.CallExpr)
	argument, ok := consume.Args[0].(*frontend.IdentExpr)
	if !ok || argument.Name != anchor.Name {
		t.Fatalf("consume argument = %#v, want %q", consume.Args[0], anchor.Name)
	}
}

func TestThrowingHeapSumFrameMarksOwnedStringCatchV12(t *testing.T) {
	checked, _ := checkThrowingHeapSumV12(t, `enum Fault:
    case failed
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "made".copy()
func work(fail: Bool) -> Int uses alloc, mem:
    let text: String = catch make(fail):
    case Fault.failed:
        "fallback".copy()
    return text.len
func main() -> Int:
    return 0
`)
	work := checkedThrowingHeapSumFunctionV12(t, checked, "work")
	decl := work.Decl.Body[0].(*frontend.LetStmt)
	catch, ok := decl.Value.(*frontend.CatchExpr)
	if !ok || !throwingOwnedStringCatchMarkerV12(catch.ResultLocal) {
		t.Fatalf("owned String catch = %#v", decl.Value)
	}
	if _, proved := ThrowingOwnedStringCatchV12(
		catch, checked.FuncSigs, checked.Types, work.Module, work.Imports,
	); !proved {
		t.Fatal("completed owned String catch proof is unavailable")
	}
}

func TestThrowingHeapSumFrameStagesOptionalReplacementV12(t *testing.T) {
	checked, _ := checkThrowingHeapSumV12(t, `enum Fault:
    case failed
struct Pair:
    first: []u8
    second: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    var frame: Pair? = Pair(first: fill(), second: fill())
    frame = Pair(first: fill(), second: try make(fail))
    if let value = frame:
        return value.first.len + value.second.len - 128
    return 1
func main() -> Int:
    return 0
`)
	work := checkedThrowingHeapSumFunctionV12(t, checked, "work")
	if len(work.Decl.Body) != 7 {
		t.Fatalf("work body has %d statements, want three staged owners", len(work.Decl.Body))
	}
	complete, ok := work.Decl.Body[3].(*frontend.LetStmt)
	if !ok || !strings.HasPrefix(complete.Name, "$throwing_sum_v12_") {
		t.Fatalf("complete replacement anchor = %#v", work.Decl.Body[3])
	}
	typeName, err := resolveTypeName(&complete.Type, work.Module, work.Imports)
	if err != nil || typeName != "Pair?" {
		t.Fatalf("complete replacement type = %q, %v", typeName, err)
	}
	replacement := work.Decl.Body[4].(*frontend.AssignStmt)
	value, ok := replacement.Value.(*frontend.IdentExpr)
	if !ok || value.Name != complete.Name {
		t.Fatalf("replacement value = %#v, want %q", replacement.Value, complete.Name)
	}
}

func TestThrowingHeapSumFrameStagesDirectNestedOwnerV12(t *testing.T) {
	checked, _ := checkThrowingHeapSumV12(t, `enum Fault:
    case failed
struct Inner:
    bytes: []u8
enum Frame:
    case packet([]u8, Inner, []u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.packet(
        fill(), Inner(bytes: fill()), try make(fail)
    )
    return 0
func main() -> Int:
    return 0
`)
	work := checkedThrowingHeapSumFunctionV12(t, checked, "work")
	if len(work.Decl.Body) != 6 {
		t.Fatalf("work body has %d statements, want four staged owners", len(work.Decl.Body))
	}
	nested, ok := work.Decl.Body[2].(*frontend.LetStmt)
	if !ok {
		t.Fatalf("nested anchor = %#v", work.Decl.Body[2])
	}
	typeName, err := resolveTypeName(&nested.Type, work.Module, work.Imports)
	if err != nil || typeName != "Inner" {
		t.Fatalf("nested anchor type = %q, %v", typeName, err)
	}
}

func TestThrowingHeapSumFrameOwnedErrorPropagationV12(t *testing.T) {
	checked, _ := checkThrowingHeapSumV12(t, `enum Fault:
    case bytes([]u8)
enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.bytes(fill())
    return fill()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(fail))
    return 0
func main() -> Int:
    return 0
`)
	makeFn := checkedThrowingHeapSumFunctionV12(t, checked, "make")
	stepFn := checkedThrowingHeapSumFunctionV12(t, checked, "step")
	if !CheckedThrowingOwnedErrorProducerV12(*makeFn, checked.FuncSigs, checked.Types) {
		t.Fatal("direct owned-error producer proof is absent")
	}
	if !CheckedThrowingOwnedErrorFrameV12(
		*stepFn, checked.FuncSigs, checked.Types, map[string]bool{"make": true},
	) {
		t.Fatal("staged owned-error propagation proof is absent")
	}
	for _, name := range []string{"make", "step"} {
		if reason := checked.FuncSigs[name].ReleaseLifecycleUnsupported; reason != "" {
			t.Fatalf("%s release quarantine = %q", name, reason)
		}
	}
}

func TestThrowingHeapSumFrameOwnedErrorNearMissesRefuseV12(t *testing.T) {
	const common = `enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
`
	const tail = `func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(fail))
    return 0
func main() -> Int:
    return 0
`
	for _, row := range []struct {
		name, prefix, fault, producer string
	}{
		{
			name: "String payload",
			fault: `enum Fault:
    case text(String)
`,
			producer: `func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.text("failed".copy())
    return fill()
`,
		},
		{
			name: "multiple slice leaves",
			fault: `enum Fault:
    case bytes([]u8, []u8)
`,
			producer: `func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.bytes(fill(), fill())
    return fill()
`,
		},
		{
			name:   "nested slice leaf",
			prefix: "struct Box:\n    bytes: []u8\n",
			fault: `enum Fault:
    case boxed(Box)
`,
			producer: `func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.boxed(Box(bytes: fill()))
    return fill()
`,
		},
		{
			name: "optional slice leaf",
			fault: `enum Fault:
    case bytes([]u8?)
`,
			producer: `func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    let payload: []u8? = fill()
    if fail:
        throw Fault.bytes(payload)
    return fill()
`,
		},
		{
			name: "nonfresh slice payload",
			fault: `enum Fault:
    case bytes([]u8)
`,
			producer: `func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    let payload: []u8 = fill()
    if fail:
        throw Fault.bytes(payload)
    return fill()
`,
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			file, err := frontend.ParseFile(
				[]byte(row.prefix+row.fault+common+row.producer+tail),
				"throwing-owned-error-near-miss-v12.tetra",
			)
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
			const want = "release-bearing errors require catch-path owner transport"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("check = %v, want %q", err, want)
			}
		})
	}
}

func TestCatchNoneUsesThrowingOptionalExpectedTypeV12(t *testing.T) {
	none := &frontend.NoneLitExpr{}
	got, err := inferCatchArmTypeV12(
		none, "[]u8?", nil, nil, nil,
		map[string]*TypeInfo{"[]u8?": {Kind: TypeOptional}}, "", nil,
	)
	if err != nil || got != "[]u8?" {
		t.Fatalf("none arm type = %q, %v", got, err)
	}

	source := `enum Fault:
    case failed
func make(fail: Bool) -> []u8? throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return core.make_u8(64)
func work(fail: Bool) -> Int uses alloc, mem:
    let value: []u8? = catch make(fail):
    case Fault.failed:
        none
    if let bytes = value:
        return bytes.len - 64
    return 0
func main() -> Int:
    return 0
`
	file, err := frontend.ParseFile([]byte(source), "catch-none-expected-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatalf("catch none check: %v", err)
	}
	work := checkedThrowingHeapSumFunctionV12(t, checked, "work")
	decl := work.Decl.Body[0].(*frontend.LetStmt)
	catch := decl.Value.(*frontend.CatchExpr)
	if catch.ResultType != "[]u8?" {
		t.Fatalf("catch result type = %q, want []u8?", catch.ResultType)
	}

	legacy, err := frontend.ParseFile([]byte(source), "catch-none-legacy-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: legacy.Module,
		Files:       []*frontend.FileAST{legacy},
		ByModule:    map[string]*frontend.FileAST{legacy.Module: legacy},
	}, CheckOptions{RequireMain: true})
	if err == nil || !strings.Contains(
		err.Error(), "throwing optional catch V12: owner transport requires selected V2 proof",
	) {
		t.Fatalf("legacy check = %v, want selected-V2 owner-transport refusal", err)
	}
	if strings.Contains(err.Error(), "no inferred optional type") {
		t.Fatalf("legacy catch still lacks its expected type: %v", err)
	}

	returnSource := `enum Fault:
    case failed
func make(fail: Bool) -> []u8? throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return core.make_u8(64)
func work(fail: Bool) -> []u8? uses alloc, mem:
    return catch make(fail):
    case Fault.failed:
        none
func main() -> Int:
    return 0
`
	wrapped, err := frontend.ParseFile(
		[]byte(returnSource), "catch-none-legacy-return-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: wrapped.Module,
		Files:       []*frontend.FileAST{wrapped},
		ByModule:    map[string]*frontend.FileAST{wrapped.Module: wrapped},
	}, CheckOptions{RequireMain: true})
	if err == nil || !strings.Contains(
		err.Error(), "throwing optional catch V12: owner transport requires selected V2 proof",
	) {
		t.Fatalf("legacy return catch = %v, want selected-V2 owner-transport refusal", err)
	}
}

func TestThrowingHeapSumFrameResultTransportV12(t *testing.T) {
	for _, row := range []struct {
		name, source, result string
		paths                []string
	}{
		{
			name:   "flat enum",
			result: "Packet",
			paths:  []string{"pair.0", "pair.1"},
			source: `enum Fault:
    case failed
enum Packet:
    case pair([]u8, []u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> Packet throws Fault uses alloc, mem:
    let left: []u8 = fill()
    let right: []u8 = fill()
    if fail:
        throw Fault.failed
    return Packet.pair(left, right)
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let value: Packet = try make(fail)
    match value:
    case Packet.pair(left, right):
        return left.len + right.len - 128
    case Packet.empty:
        return 1
func main() -> Int:
    return 0
`,
		},
		{
			name:   "optional flat struct",
			result: "Pair?",
			paths:  []string{"value.data", "value.text"},
			source: `enum Fault:
    case failed
struct Pair:
    data: []u8
    text: String
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> Pair? throws Fault uses alloc, mem:
    let pair: Pair = Pair(data: fill(), text: "abc".copy())
    if fail:
        throw Fault.failed
    let value: Pair? = pair
    return value
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let value: Pair? = try make(fail)
    if let pair = value:
        return pair.data.len + pair.text.len - 67
    return 1
func main() -> Int:
    return 0
`,
		},
		{
			name:   "optional String",
			result: "str?",
			paths:  []string{"value"},
			source: `enum Fault:
    case failed
func make(fail: Bool) -> String? throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    let text: String = "abc".copy()
    let value: String? = text
    return value
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let value: String? = try make(fail)
    if let text = value:
        return text.len - 3
    return 0
func main() -> Int:
    return 0
`,
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked, _ := checkThrowingHeapSumV12(t, row.source)
			sig, found := checked.FuncSigs["make"]
			if !found || !ThrowingHeapSumFrameProducerV12(sig, checked.Types) {
				t.Fatalf("throwing producer = (%t, %#v)", found, sig)
			}
			leaves, supported := ThrowingHeapSumFrameResultLeavesV12(
				row.result, checked.Types,
			)
			if !supported || len(leaves) != len(row.paths) {
				t.Fatalf("result leaves = (%#v, %t)", leaves, supported)
			}
			for index, path := range row.paths {
				if leaves[index].Path != path {
					t.Fatalf("leaf %d path = %q, want %q", index, leaves[index].Path, path)
				}
			}
		})
	}
}

func TestThrowingHeapSumFrameRefusalsV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "consume_producer",
			source: `enum Fault:
    case failed
enum Frame:
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(value: consume []u8, fail: Bool) -> []u8 throws Fault:
    if fail:
        throw Fault.failed
    return value
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let first: []u8 = fill()
    let frame: Frame = Frame.pair(first, try make(fill(), fail))
    return 0
func main() -> Int:
    return 0
`,
			want: "checked synchronous owned producer with read-only arguments",
		},
		{
			name: "effectful_scalar_sibling",
			source: `enum Fault:
    case failed
enum Frame:
    case packet([]u8, Int, []u8)
var ticks: Int = 0
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func stamp() -> Int:
    ticks = ticks + 1
    return ticks
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.packet(fill(), stamp(), try make(fail))
    return 0
func main() -> Int:
    return 0
`,
			want: "requires read-only scalar siblings",
		},
		{
			name: "nested_optional_owner",
			source: `enum Fault:
    case failed
struct Inner:
    bytes: []u8?
enum Frame:
    case packet([]u8, Inner, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.packet(
        fill(), Inner(bytes: none), try make(fail)
    )
    return 0
func main() -> Int:
    return 0
`,
			want: "requires direct owner leaves or direct nested structs",
		},
		{
			name: "nested_enum_owner",
			source: `enum Fault:
    case failed
enum Inner:
    case bytes([]u8)
    case empty
enum Frame:
    case packet([]u8, Inner, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.packet(
        fill(), Inner.bytes(fill()), try make(fail)
    )
    return 0
func main() -> Int:
    return 0
`,
			want: "requires direct owner leaves or direct nested structs",
		},
		{
			name: "nonfresh_String_catch_arm",
			source: `enum Fault:
    case failed
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "made".copy()
func work(fail: Bool) -> Int uses alloc, mem:
    let fallback: String = "fallback".copy()
    let text: String = catch make(fail):
    case Fault.failed:
        fallback
    return text.len
func main() -> Int:
    return 0
`,
			want: "String catch arms require direct fresh String births",
		},
		{
			name: "guarded_String_catch_arm",
			source: `enum Fault:
    case failed
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "made".copy()
func work(fail: Bool) -> Int uses alloc, mem:
    let text: String = catch make(fail):
    case Fault.failed if (fail):
        "first".copy()
    case _:
        "fallback".copy()
    return text.len
func main() -> Int:
    return 0
`,
			want: "String catch arms require direct fresh String births",
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(row.source), row.name+".tetra")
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
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("check = %v, want %q", err, row.want)
			}
		})
	}
}

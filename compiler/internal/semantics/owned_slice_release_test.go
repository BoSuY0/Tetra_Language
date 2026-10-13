package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
)

func TestOwnedAllocationSlicesCarryReleaseDescriptorsAndCanBeDropped(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func copied(source: borrow []u8) -> []u8
uses alloc, mem:
    return core.slice_copy_u8(source)

func dispose_bytes(value: consume []u8) -> Int:
    drop(value)
    return 0

func dispose_words(value: consume []u16) -> Int:
    drop(value)
    return 0

func dispose_ints(value: consume []i32) -> Int:
    drop(value)
    return 0

func dispose_bools(value: consume []bool) -> Int:
    drop(value)
    return 0

func main() -> Int
uses alloc, capability, mem:
    let bytes: []u8 = core.make_u8(4)
    let words: []u16 = core.make_u16(2)
    let ints: []i32 = core.make_i32(1)
    let bools: []bool = core.make_bool(1)
    let duplicate: []u8 = copied(bytes)
    drop(core.make_u8(0))
    drop(core.slice_copy_i32(ints))
    drop(duplicate)
    drop(ints)
    drop(bools)
    drop(words)
    drop(bytes)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}

	descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range checked.ReleaseDescriptors {
		if descriptor.Layout.Kind == releasecontract.ReleaseLayoutAllocation {
			descriptors[descriptor.Layout.ShapeID] = descriptor
		}
	}
	if len(descriptors) != 4 {
		t.Fatalf("owned slice descriptors = %#v, want u8/u16/i32/bool", descriptors)
	}
	for _, name := range []string{
		"dispose_bytes",
		"dispose_words",
		"dispose_ints",
		"dispose_bools",
	} {
		sig := checked.FuncSigs[name]
		if sig.ReleaseLifecycleUnsupported != "" {
			t.Fatalf(
				"%s exact slice release quarantine = %q, want canonical lifecycle",
				name,
				sig.ReleaseLifecycleUnsupported,
			)
		}
		if len(sig.ParamReleaseDescriptors) != 1 ||
			sig.ParamReleaseDescriptors[0] == nil {
			t.Fatalf("%s release params = %#v", name, sig.ParamReleaseDescriptors)
		}
	}
	if checked.FuncSigs["copied"].ReturnReleaseDescriptor == nil {
		t.Fatal("owned slice return has no release descriptor")
	}
}

func TestOwnedSliceLocalGenericConsumeGetsAuthenticatedReleaseDescriptor(
	t *testing.T,
) {
	program, err := frontend.Parse([]byte(`
func dispose<T>(tag: T, value: consume []u8) -> Int:
    drop(value)
    return 0

func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    return dispose(0, bytes)
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check local generic consume: %v", err)
	}
	sig := checked.FuncSigs["dispose"]
	if !sig.Generic || sig.GenericArity != 1 || !sig.ReleaseContractLocal {
		t.Fatalf("local generic signature provenance = %#v", sig)
	}
	if len(sig.ParamReleaseDescriptors) != 2 ||
		sig.ParamReleaseDescriptors[0] != nil ||
		sig.ParamReleaseDescriptors[1] == nil {
		t.Fatalf(
			"local generic release parameters = %#v",
			sig.ParamReleaseDescriptors,
		)
	}
}

func TestGenericOwnedSliceReturnRejectsShadowedBuiltinAliasAfterSpecialization(
	t *testing.T,
) {
	program, err := frontend.Parse([]byte(`
func borrowed_view(value: borrow []u8) -> borrow []u8:
    return value

func produce<T>(
    tag: T,
    make_u8: fn(borrow []u8) -> borrow []u8,
    fallback: borrow []u8
) -> []u8:
    return make_u8(fallback)

func main() -> Int
uses alloc, mem:
    let owner: []u8 = core.make_u8(1)
    let result: []u8 = produce(0, borrowed_view, owner)
    drop(result)
    drop(owner)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(program)
	if err == nil || !strings.Contains(
		err.Error(),
		"borrowed slice return requires '-> borrow []u8' or '.copy()'",
	) {
		t.Fatalf("shadowed builtin alias specialization error = %v", err)
	}
}

func TestGenericOwnedSliceReturnKeepsRealUnqualifiedBuiltinAfterRewrite(
	t *testing.T,
) {
	program, err := frontend.Parse([]byte(`
func produce<T>(tag: T) -> []u8
uses alloc, mem:
    return make_u8(1)

func main() -> Int
uses alloc, mem:
    let result: []u8 = produce(0)
    drop(result)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check unqualified builtin specialization: %v", err)
	}
	if checked.FuncSigs["produce__T_i32"].ReturnReleaseDescriptor == nil {
		t.Fatal("unqualified builtin specialization lost exact return authority")
	}
	foundCanonicalCall := false
	for _, checkedFn := range checked.Funcs {
		fn := checkedFn.Decl
		if checkedFn.Name != "produce__T_i32" || fn == nil || len(fn.Body) != 1 {
			continue
		}
		ret, ok := fn.Body[0].(*frontend.ReturnStmt)
		if !ok {
			continue
		}
		call, ok := ret.Value.(*frontend.CallExpr)
		foundCanonicalCall = ok && call.Name == "core.make_u8"
	}
	if !foundCanonicalCall {
		t.Fatal("unqualified builtin was not rewritten to canonical core.make_u8")
	}
}

func TestBorrowedIslandSliceReturnsAuthenticateParameterOwnerProvenance(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Box:
    bytes: []u8

func direct(owner: island, size: Int) -> borrow []u8
uses alloc, islands, mem:
    return core.island_make_u8(owner, size)

func chained(owner: island, size: Int) -> borrow []u8
uses alloc, islands, mem:
    return direct(owner, size)

func wrapped(owner: island, size: Int) -> borrow Box
uses alloc, islands, mem:
    return Box(bytes: chained(owner, size))

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	for _, test := range []struct {
		name string
		leaf string
	}{
		{name: "direct", leaf: ""},
		{name: "chained", leaf: ""},
		{name: "wrapped", leaf: "bytes"},
	} {
		summary := checked.FuncSigs[test.name].ReturnOwnerSummary[test.leaf]
		if len(summary) != 1 || summary[0].ParamIndex != 0 ||
			summary[0].ParamPath != "" {
			t.Fatalf(
				"%s ReturnOwnerSummary[%q] = %#v, want param 0",
				test.name,
				test.leaf,
				summary,
			)
		}
	}
}

func TestDropRejectsSlicesWithoutOwnedAllocationAuthority(t *testing.T) {
	tests := []struct {
		name        string
		source      string
		wantMessage string
	}{
		{
			name:        "borrowed parameter",
			wantMessage: "owned allocation",
			source: `
func bad(value: borrow []u8) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`,
		},
		{
			name:        "borrowed view",
			wantMessage: "owned allocation",
			source: `
func main() -> Int
uses alloc, mem:
    let owner: []u8 = core.make_u8(4)
    let view: []u8 = core.slice_borrow_u8(owner)
    drop(view)
    return 0
`,
		},
		{
			name:        "raw slice",
			wantMessage: "owned allocation",
			source: `
func main() -> Int
uses alloc, capability, mem:
    unsafe:
        let raw: ptr = core.__alloc_bytes_internal(4)
        let cap: cap.mem = core.cap_mem()
        let view: []u8 = core.raw_slice_u8_from_parts(raw, 4, cap)
        drop(view)
    return 0
`,
		},
		{
			name:        "island slice",
			wantMessage: "owned allocation",
			source: `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let view: []u8 = core.island_make_u8(owner, 4)
        drop(view)
        drop(owner)
    return 0
`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			_, err = Check(program)
			if err == nil || !strings.Contains(err.Error(), test.wantMessage) {
				t.Fatalf("Check error = %v, want %q", err, test.wantMessage)
			}
		})
	}
}

func TestConsumeOwnedSliceRejectsIslandBackedAuthority(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func sink(value: consume []u8) -> Int:
    drop(value)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(owner, 4)
        sink(bytes)
        drop(owner)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(program)
	if err == nil || !strings.Contains(
		err.Error(),
		"consume parameter of 'sink' requires owned allocation authority for 'bytes'",
	) {
		t.Fatalf("Check error = %v, want island-to-consume migration diagnostic", err)
	}
}

func TestFunctionValueOwnedSliceConsumeFailsClosedBeforeAuthority(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func sink(value: consume []u8) -> Int:
    drop(value)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(owner, 4)
        let callback: fn(consume []u8) -> Int = sink
        callback(bytes)
        drop(owner)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(program)
	if err == nil || !strings.Contains(
		err.Error(),
		"owned slice consume through function-typed call is unsupported",
	) {
		t.Fatalf("Check error = %v, want function-type release ABI diagnostic", err)
	}
}

func TestFunctionTypedOwnedSliceReturnFailsClosed(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "mutable local",
			source: `
func make_bytes() -> []u8
uses alloc, mem:
    return core.make_u8(1)

func main() -> Int
uses alloc, mem:
    var cb: fn() -> []u8 uses alloc, mem = make_bytes
    let bytes: []u8 = cb()
    return bytes.len - 1
`,
		},
		{
			name: "function parameter",
			source: `
func invoke(cb: fn() -> []u8 uses alloc, mem) -> Int
uses alloc, mem:
    let bytes: []u8 = cb()
    return bytes.len - 1

func main() -> Int:
    return 0
`,
		},
		{
			name: "struct field",
			source: `
struct Holder:
    cb: fn() -> []u8 uses alloc, mem

func invoke(holder: Holder) -> Int
uses alloc, mem:
    let bytes: []u8 = holder.cb()
    return bytes.len - 1

func main() -> Int:
    return 0
`,
		},
		{
			name: "mutable global",
			source: `
var cb: fn() -> []u8 uses alloc, mem = make_bytes

func make_bytes() -> []u8
uses alloc, mem:
    return core.make_u8(1)

func main() -> Int
uses alloc, mem:
    let bytes: []u8 = cb()
    return bytes.len - 1
`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.ParseFile(
				[]byte("module app.main\n"+test.source),
				"app/main.t4",
			)
			if err != nil {
				t.Fatalf("ParseFile: %v", err)
			}
			_, err = CheckWorldOpt(&module.World{
				EntryModule: program.Module,
				Files:       []*frontend.FileAST{program},
				ByModule:    map[string]*frontend.FileAST{program.Module: program},
			}, CheckOptions{RequireMain: true})
			if err == nil || !strings.Contains(
				err.Error(),
				"owned slice return through",
			) {
				t.Fatalf("Check error = %v, want function-type return rejection", err)
			}
		})
	}
}

func TestOwnedSliceThrowCarriesAuthenticatedReleaseDescriptor(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "direct rvalue",
			source: `
func fail() -> Int throws []u8
uses alloc, mem:
    throw core.make_u8(1)

func main() -> Int:
    return 0
`,
		},
		{
			name: "owned local",
			source: `
func fail() -> Int throws []u8
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    throw bytes

func main() -> Int:
    return 0
`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			checked, err := Check(program)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			sig := checked.FuncSigs["fail"]
			if sig.ThrowReleaseDescriptor == nil ||
				sig.ThrowReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete {
				t.Fatalf("throw release descriptor = %#v", sig.ThrowReleaseDescriptor)
			}
			found := false
			for _, descriptor := range checked.ReleaseDescriptors {
				if descriptor.ID == sig.ThrowReleaseDescriptor.DescriptorID {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf(
					"throw release root %q is absent from the pool",
					sig.ThrowReleaseDescriptor.DescriptorID,
				)
			}
		})
	}
}

func TestFunctionTypedOwnedSliceThrowUsesCanonicalDerivedReleaseABI(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func fail() -> Int throws []u8
uses alloc, mem:
    throw core.make_u8(1)

func invoke(cb: fn() -> Int throws []u8 uses alloc, mem) -> Int throws []u8
uses alloc, mem:
    return try cb()

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	for _, name := range []string{"fail", "invoke"} {
		if checked.FuncSigs[name].ThrowReleaseDescriptor == nil {
			t.Fatalf("%s has no authenticated throw release descriptor", name)
		}
	}
}

func TestOwnedAllocationSliceUnboundRvalueFailsClosed(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "ignored call",
			source: `
func main() -> Int
uses alloc, mem:
    core.make_u8(1)
    return 0
`,
		},
		{
			name: "print value",
			source: `
func main() -> Int
uses alloc, io, mem:
    print(core.make_u8(1))
    return 0
`,
		},
		{
			name: "collection iterable",
			source: `
func main() -> Int
uses alloc, mem:
    for value in core.make_u8(1):
        let observed: u8 = value
    return 0
`,
		},
		{
			name: "borrow argument",
			source: `
func observe(value: borrow []u8) -> Int:
    return value.len

func main() -> Int
uses alloc, mem:
    return observe(core.make_u8(1)) - 1
`,
		},
		{
			name: "index base",
			source: `
func main() -> Int
uses alloc, mem:
    let first: u8 = core.make_u8(1)[0]
    return first
`,
		},
		{
			name: "length projection",
			source: `
func main() -> Int
uses alloc, mem:
    return core.make_u8(1).len - 1
`,
		},
		{
			name: "unary projection",
			source: `
func main() -> Int
uses alloc, mem:
    return -core.make_u8(1).len + 1
`,
		},
		{
			name: "binary projection",
			source: `
func main() -> Int
uses alloc, mem:
    if core.make_u8(1).len == 1:
        return 0
    return 1
`,
		},
		{
			name: "nested allocator",
			source: `
func main() -> Int
uses alloc, mem:
    let copied: []u8 = core.slice_copy_u8(core.make_u8(1))
    drop(copied)
    return 0
`,
		},
		{
			name: "defer rvalue",
			source: `
func main() -> Int
uses alloc, mem:
    defer:
        core.make_u8(1)
    return 0
`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			_, err = Check(program)
			if err == nil || !strings.Contains(
				err.Error(),
				"owned allocation slice rvalue requires an ownership target",
			) {
				t.Fatalf("Check error = %v, want unbound-rvalue rejection", err)
			}
		})
	}
}

func TestMutableFunctionTypedGlobalOwnedSliceConsumeFailsClosed(t *testing.T) {
	program, err := frontend.ParseFile([]byte(`
module app.main

var callback: fn(consume []u8) -> Int = sink

func sink(value: consume []u8) -> Int:
    drop(value)
    return 0

func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    return callback(bytes)
`), "app/main.t4")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: program.Module,
		Files:       []*frontend.FileAST{program},
		ByModule:    map[string]*frontend.FileAST{program.Module: program},
	}, CheckOptions{RequireMain: true})
	if err == nil || !strings.Contains(
		err.Error(),
		"owned slice consume through function-typed call is unsupported",
	) {
		t.Fatalf("CheckWorld error = %v, want mutable-global consume rejection", err)
	}
}

func TestImmutableFunctionTypedGlobalOwnedSliceConsumeUsesDirectContract(
	t *testing.T,
) {
	program, err := frontend.ParseFile([]byte(`
module app.main

val callback: fn(consume []u8) -> Int = sink

func sink(value: consume []u8) -> Int:
    drop(value)
    return 0

func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    return callback(bytes)
`), "app/main.t4")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if _, err := CheckWorldOpt(&module.World{
		EntryModule: program.Module,
		Files:       []*frontend.FileAST{program},
		ByModule:    map[string]*frontend.FileAST{program.Module: program},
	}, CheckOptions{RequireMain: true}); err != nil {
		t.Fatalf("CheckWorldOpt immutable direct contract: %v", err)
	}
}

func TestAsyncOwnedReleaseLifecycleIsQuarantined(t *testing.T) {
	program, err := frontend.Parse([]byte(`
async func consume_only(value: consume []u8) -> Int:
    return value.len

async func local_owner() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    return bytes.len - 1

async func owned_return() -> []u8
uses alloc, mem:
    return core.make_u8(1)

async func explicit_drop(value: consume []u8) -> Int:
    drop(value)
    return 0

async func scalar() -> Int:
    return 0

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	for _, name := range []string{
		"consume_only",
		"local_owner",
		"owned_return",
		"explicit_drop",
	} {
		got := checked.FuncSigs[name].ReleaseLifecycleUnsupported
		if got != ReleaseLifecycleUnsupportedAsyncV1 {
			t.Fatalf("%s async release quarantine = %q", name, got)
		}
	}
	if got := checked.FuncSigs["scalar"].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("scalar async function quarantine = %q, want none", got)
	}
}

func TestOwnedAllocationSliceDropConsumesValue(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, io, mem:
    let bytes: []u8 = core.make_u8(4)
    drop(bytes)
    print(bytes.len)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(program)
	if err == nil || !strings.Contains(err.Error(), "cannot use consumed value") {
		t.Fatalf("Check error = %v, want use-after-drop rejection", err)
	}
}

func TestOwnedAllocationSliceLocalMoveConsumesSource(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, io, mem:
    let source: []u8 = core.make_u8(4)
    let moved: []u8 = source
    print(source.len)
    drop(moved)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(program)
	if err == nil || !strings.Contains(err.Error(), "cannot use consumed value 'source'") {
		t.Fatalf("Check error = %v, want source consumed by local ownership move", err)
	}
}

func TestOwnedAllocationSliceExplicitBorrowPreservesSource(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(4)
    let view: []u8 = source.borrow()
    let result: Int = source.len + view.len
    drop(source)
    return result - 8
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(program); err != nil {
		t.Fatalf("Check explicit borrow: %v", err)
	}
}

func TestOwnedAllocationSliceSelfAssignmentPreservesAuthority(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    var value: []u8 = core.make_u8(4)
    value = value
    drop(value)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(program); err != nil {
		t.Fatalf("Check self-assignment: %v", err)
	}
}

func TestOwnedAllocationSliceGlobalStoresFailClosed(t *testing.T) {
	tests := []struct {
		name string
		rhs  string
	}{
		{name: "local owned source", rhs: "source"},
		{name: "direct allocation", rhs: "core.make_u8(8)"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(`
module app.main

var stored: []u8

func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(4)
    stored = `+test.rhs+`
    return source.len - 4
`), "app/main.t4")
			if err != nil {
				t.Fatalf("ParseFile: %v", err)
			}
			_, err = CheckWorldOpt(&module.World{
				EntryModule: "app.main",
				Files:       []*frontend.FileAST{file},
				ByModule:    map[string]*frontend.FileAST{"app.main": file},
			}, CheckOptions{RequireMain: true})
			if err == nil || !strings.Contains(
				err.Error(),
				"owned slice global store to 'stored' is unsupported",
			) {
				t.Fatalf("CheckWorld error = %v, want global fail-closed diagnostic", err)
			}
		})
	}
}

func TestOwnedAllocationSliceInoutAssignmentsFailClosed(t *testing.T) {
	tests := []struct {
		name string
		rhs  string
	}{
		{name: "local owned source", rhs: "source"},
		{name: "direct allocation", rhs: "core.make_u8(8)"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(`
func store(out: inout []u8) -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(4)
    out = ` + test.rhs + `
    return source.len - 4

func main() -> Int:
    return 0
`))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			_, err = Check(program)
			if err == nil || !strings.Contains(
				err.Error(),
				"owned slice inout assignment to 'out' is unsupported",
			) {
				t.Fatalf("Check error = %v, want inout fail-closed diagnostic", err)
			}
		})
	}
}

func TestOwnedAllocationSliceDirectConsumeRvalueRemainsRejected(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func sink(value: consume []u8) -> Int:
    drop(value)
    return 0

func main() -> Int
uses alloc, mem:
    return sink(core.make_u8(4))
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(program)
	if err == nil || !strings.Contains(
		err.Error(),
		"consume argument for 'sink' must be a local value",
	) {
		t.Fatalf("Check error = %v, want direct consume rvalue rejection", err)
	}
}

func TestOwnedSliceOverwriteRejectsBorrowDerivedFromCurrentAllocation(
	t *testing.T,
) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "direct self borrow",
			source: `
func main() -> Int
uses alloc, mem:
    var value: []u8 = core.make_u8(4)
    value = value.borrow()
    return value.len - 4
`,
		},
		{
			name: "borrow alias",
			source: `
func main() -> Int
uses alloc, mem:
    var value: []u8 = core.make_u8(4)
    let view: []u8 = value.borrow()
    value = view
    return value.len - 4
`,
		},
		{
			name: "window alias",
			source: `
func main() -> Int
uses alloc, mem:
    var value: []u8 = core.make_u8(4)
    let view: []u8 = value.window(0, 1).borrow()
    value = view
    return value.len - 1
`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			_, err = Check(program)
			if err == nil || !strings.Contains(
				err.Error(),
				"owned slice overwrite would retain a borrow from the released allocation",
			) {
				t.Fatalf("Check error = %v, want dangling-overwrite rejection", err)
			}
		})
	}
}

func TestOwnedSliceSelfAssignmentRemainsNoOp(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    var value: []u8 = core.make_u8(4)
    value = value
    drop(value)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(program); err != nil {
		t.Fatalf("Check self assignment: %v", err)
	}
}

func TestOwnedSliceReleaseInvalidatesBorrowedViews(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "explicit drop",
			source: `
func main() -> Int
uses alloc, mem:
    let value: []u8 = core.make_u8(4)
    let view: []u8 = value.borrow()
    drop(value)
    return view.len
`,
		},
		{
			name: "transitive alias",
			source: `
func main() -> Int
uses alloc, mem:
    let value: []u8 = core.make_u8(4)
    let view: []u8 = value.borrow()
    let alias: []u8 = view
    drop(value)
    return alias.len
`,
		},
		{
			name: "owner overwrite",
			source: `
func main() -> Int
uses alloc, mem:
    var value: []u8 = core.make_u8(4)
    let view: []u8 = value.borrow()
    value = core.make_u8(2)
    return view.len
`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			_, err = Check(program)
			if err == nil || !strings.Contains(err.Error(), "cannot use consumed value") {
				t.Fatalf("Check error = %v, want borrowed-view invalidation", err)
			}
		})
	}
}

func TestOwnedSliceOverwriteDoesNotInvalidateUnrelatedBorrow(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    let first: []u8 = core.make_u8(4)
    var second: []u8 = core.make_u8(2)
    let view: []u8 = first.borrow()
    second = core.make_u8(3)
    let result: Int = view.len
    drop(second)
    drop(first)
    return result - 4
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(program); err != nil {
		t.Fatalf("Check unrelated borrow: %v", err)
	}
}

func TestOwnedAllocationSliceIndirectConsumeFailsClosed(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func sink(value: consume []u8) -> Int:
    drop(value)
    return 0

func main() -> Int
uses alloc, mem:
    let callback: fn(consume []u8) -> Int = sink
    let bytes: []u8 = core.make_u8(4)
    return callback(bytes)
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(program)
	if err == nil || !strings.Contains(
		err.Error(),
		"owned slice consume through function-typed call is unsupported",
	) {
		t.Fatalf("Check error = %v, want indirect consume ABI rejection", err)
	}
}

func TestOwnedAllocationSliceDropInDeferDefaultFailsClosed(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4)
    defer:
        drop(bytes)
    return bytes.len - 4
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(program)
	if err == nil || !strings.Contains(
		err.Error(),
		"owned allocation drop in defer requires cleanup-frame release lowering",
	) {
		t.Fatalf("Check error = %v, want defer release lowering rejection", err)
	}
}

func TestOwnedAllocationSliceDropInDeferCanonicalReservationsV1(t *testing.T) {
	const prelude = `
func sink(value: consume []u8) -> Int
uses alloc, mem:
    drop(value)
    return 0
`
	for _, test := range []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "read_before_cleanup",
			source: `
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4)
    defer:
        drop(bytes)
    return bytes.len - 4
`,
		},
		{
			name: "whole_aggregate_cleanup",
			source: `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4)
    let box: Box = Box(bytes: bytes)
    defer:
        drop(box)
    return box.bytes.len - 4
`,
		},
		{
			name: "duplicate_reservation",
			source: `
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4)
    defer:
        drop(bytes)
    defer:
        drop(bytes)
    return 0
`,
			want: "already scheduled for drop by defer",
		},
		{
			name: "explicit_drop_after_reservation",
			source: `
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4)
    defer:
        drop(bytes)
    drop(bytes)
    return 0
`,
			want: "defer cleanup captures value 'bytes'",
		},
		{
			name: "move_after_reservation",
			source: prelude + `
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4)
    defer:
        drop(bytes)
    return sink(bytes)
`,
			want: "defer cleanup captures value 'bytes'",
		},
		{
			name: "return_after_reservation",
			source: `
func make() -> []u8
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4)
    defer:
        drop(bytes)
    return bytes
func main() -> Int:
    return 0
`,
			want: "scheduled for drop by defer",
		},
		{
			name: "overwrite_after_reservation",
			source: `
func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(4)
    defer:
        drop(bytes)
    bytes = core.make_u8(8)
    return bytes.len - 8
`,
			want: "scheduled for drop by defer",
		},
		{
			name: "alias_drop_after_reservation",
			source: `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4)
    let box: Box = Box(bytes: bytes)
    defer:
        drop(box.bytes)
    drop(bytes)
    return 0
`,
			want: "defer cleanup captures value 'box.bytes'",
		},
		{
			name: "conditional_not_unconditional",
			source: `
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4)
    defer:
        if true:
            drop(bytes)
    return bytes.len - 4
`,
			want: "owned allocation drop in defer must be an unconditional top-level cleanup",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			_, err = checkReleaseDataflowLaneV1(program, true)
			if test.want == "" {
				if err != nil {
					t.Fatalf("canonical Check: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("canonical Check = %v, want %q", err, test.want)
			}
		})
	}
}

func TestOwnedSliceLocalAggregateFieldOverwriteQuarantinesWholeFunction(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    let initial: []u8 = core.make_u8(1)
    var box: Box = Box(bytes: initial)
    let replacement: []u8 = core.make_u8(2)
    box.bytes = replacement
    return initial.len + replacement.len + box.bytes.len - 5
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check local aggregate field quarantine: %v", err)
	}
	if checked.FuncSigs["main"].ReleaseLifecycleUnsupported !=
		ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf(
			"local aggregate field quarantine = %q",
			checked.FuncSigs["main"].ReleaseLifecycleUnsupported,
		)
	}
}

func TestOwnedSliceLocalAggregateFieldOverwriteAloneTriggersQuarantine(
	t *testing.T,
) {
	program, err := frontend.Parse([]byte(`
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    let initial: []u8 = core.make_u8(1)
    var box: Box = Box(bytes: initial.borrow())
    let replacement: []u8 = core.make_u8(2)
    box.bytes = replacement
    return initial.len + replacement.len + box.bytes.len - 5
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check isolated local aggregate overwrite quarantine: %v", err)
	}
	if checked.FuncSigs["main"].ReleaseLifecycleUnsupported !=
		ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf(
			"isolated local aggregate overwrite quarantine = %q",
			checked.FuncSigs["main"].ReleaseLifecycleUnsupported,
		)
	}
}

// Moving an allocation into an aggregate field leaves the source local
// readable: the field and the local name one allocation through an ownership
// alias, and it is the release that invalidates both, not the construction.
// This shape used to be quarantined for lack of a release plan; it now has one,
// so the marker must be clear.
func TestOwnedSliceAggregateConstructorPreservesSourceForPLIRMarker(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let box: Box = Box(bytes: source)
    return source.len + box.bytes.len - 2
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check aggregate source-preserving handoff: %v", err)
	}
	if checked.FuncSigs["main"].ReleaseLifecycleUnsupported != "" {
		t.Fatalf(
			"aggregate release quarantine = %q",
			checked.FuncSigs["main"].ReleaseLifecycleUnsupported,
		)
	}
}

// A field built by an allocation builtin called in place has no local to alias,
// but the allocation is born into the field's own storage, which the release
// plan anchors the binding on. The lifecycle is proven, so the marker is clear.
func TestOwnedSliceAggregateConstructorFromAllocationCallClearsPLIRMarker(
	t *testing.T,
) {
	program, err := frontend.Parse([]byte(`
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    let box: Box = Box(bytes: core.make_u8(1))
    return box.bytes.len - 1
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check aggregate call-built field: %v", err)
	}
	if checked.FuncSigs["main"].ReleaseLifecycleUnsupported != "" {
		t.Fatalf(
			"aggregate release quarantine = %q",
			checked.FuncSigs["main"].ReleaseLifecycleUnsupported,
		)
	}
}

// A field built from any other call has no birth the plan can anchor: the
// result arrives through a call boundary with no allocation intent of its own,
// so the quarantine still stands.
func TestOwnedSliceAggregateConstructorFromOpaqueCallKeepsPLIRMarker(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Box:
    bytes: []u8

func mk() -> []u8
uses alloc, mem:
    return core.make_u8(1)

func main() -> Int
uses alloc, mem:
    let box: Box = Box(bytes: mk())
    return box.bytes.len - 1
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check aggregate opaque-call field: %v", err)
	}
	if checked.FuncSigs["main"].ReleaseLifecycleUnsupported !=
		ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf(
			"aggregate release quarantine = %q",
			checked.FuncSigs["main"].ReleaseLifecycleUnsupported,
		)
	}
}

func TestOwnedSliceOptionalConstructionPreservesSourceForPLIRMarker(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let maybe: []u8? = source
    if let payload = maybe:
        return source.len + payload.len - 2
    return 1
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check optional source-preserving handoff: %v", err)
	}
	if checked.FuncSigs["main"].ReleaseLifecycleUnsupported !=
		ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf(
			"optional release quarantine = %q",
			checked.FuncSigs["main"].ReleaseLifecycleUnsupported,
		)
	}
}

func TestOwnedSliceEnumConstructionPreservesSourceForPLIRMarker(t *testing.T) {
	program, err := frontend.Parse([]byte(`
enum MaybeBytes:
    case some([]u8)
    case empty

func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let maybe: MaybeBytes = MaybeBytes.some(source)
    match maybe:
    case MaybeBytes.some(payload):
        return source.len + payload.len - 2
    case MaybeBytes.empty:
        return 1
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check enum source-preserving handoff: %v", err)
	}
	if checked.FuncSigs["main"].ReleaseLifecycleUnsupported !=
		ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf(
			"enum release quarantine = %q",
			checked.FuncSigs["main"].ReleaseLifecycleUnsupported,
		)
	}
}

func TestOwnedSliceGenericAggregateQuarantinePropagatesToCaller(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Box<T>:
    value: T

func wrap<T>(value: T) -> Box<T>:
    return Box<T>(value: value)

func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let box: Box<[]u8> = wrap(source)
    return source.len + box.value.len - 2
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !genericFunctionNeedsAggregateReleaseQuarantine(
		program.Funcs[0],
		nil,
		"",
		nil,
	) {
		t.Fatal("generic aggregate constructor was not discovered in the AST")
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check generic aggregate quarantine: %v", err)
	}
	if checked.FuncSigs["wrap"].ReleaseLifecycleUnsupported !=
		ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf(
			"wrap release quarantine = %q",
			checked.FuncSigs["wrap"].ReleaseLifecycleUnsupported,
		)
	}
	// The caller is clear from the eighteenth slice on. `wrap` does not
	// consume `source`, so `main` still holds the allocation it made, reads
	// it back through a binding that never moved, and releases it once; the
	// struct it received is an alias it never frees. Measured: this exact
	// program builds and exits zero on both lanes.
	if got := checked.FuncSigs["main"].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("main release quarantine = %q, want none", got)
	}
}

func TestUnknownSliceFieldStoreQuarantinePropagatesToCaller(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct TextBox:
    buffer: []u8

func store(box: inout TextBox, buffer: []u8) -> Int:
    box.buffer = buffer
    return 0

func caller(box: inout TextBox) -> Int
uses alloc, mem:
    let buffer: []u8 = core.make_u8(1)
    let status: Int = store(box, buffer)
    return status + buffer.len - 1

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check unknown slice field store quarantine: %v", err)
	}
	for _, name := range []string{"store", "caller"} {
		if checked.FuncSigs[name].ReleaseLifecycleUnsupported !=
			ReleaseLifecycleUnsupportedAggregateTransferV1 {
			t.Fatalf(
				"%s release quarantine = %q",
				name,
				checked.FuncSigs[name].ReleaseLifecycleUnsupported,
			)
		}
	}
}

func TestNestedOptionalAndArrayAggregateQuarantineIsRecursive(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Inner:
    bytes: []u8

struct Outer:
    inner: Inner

func nest(inner: Inner) -> Outer:
    return Outer(inner: inner)

func optional(inner: Inner) -> Inner?:
    return inner

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check recursive aggregate quarantine: %v", err)
	}
	for _, name := range []string{"nest", "optional"} {
		if checked.FuncSigs[name].ReleaseLifecycleUnsupported !=
			ReleaseLifecycleUnsupportedAggregateTransferV1 {
			t.Fatalf(
				"%s recursive release quarantine = %q",
				name,
				checked.FuncSigs[name].ReleaseLifecycleUnsupported,
			)
		}
	}
	arrayTypes := map[string]*TypeInfo{
		"[1][]u8": {
			Kind:     TypeArray,
			ElemType: "[]u8",
		},
	}
	if !typeContainsOwnedAllocationSlice("[1][]u8", arrayTypes, nil) {
		t.Fatal("array wrapper did not preserve the cleanup-capable leaf signal")
	}
}

func TestAggregateParameterSignatureQuarantineIsRecursive(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Box:
    bytes: []u8

struct Outer:
    box: Box

struct GenericBox<T>:
    value: T

func hand_back(box: Box) -> Box:
    return box

func branch(box: consume Outer, flag: Bool) -> Int:
    if flag:
        return box.box.bytes.len
    return 0

func generic_observe<T>(box: GenericBox<T>) -> Int:
    return 0

func generic_optional<T>(value: T) -> T?:
    return value

func borrowed(box: borrow Outer) -> Int:
    return box.box.bytes.len

func external(box: inout Outer) -> Int:
    return box.box.bytes.len

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check aggregate parameter signature quarantine: %v", err)
	}
	// This list used to open with `observe(box: Box) -> Int`, a frame that
	// reads a field out of the aggregate and returns a scalar. The
	// seventeenth slice cleared that shape: such a frame holds no release
	// at all, so pinning it as unsupported recorded a limitation as if it
	// were a contract. The parameter shape this test is about is unchanged
	// -- `hand_back` still takes the aggregate by value -- but it also
	// carries the allocation back out, which is what keeps it quarantined.
	for _, name := range []string{
		"hand_back",
		"branch",
		"generic_observe",
		"generic_optional",
	} {
		if checked.FuncSigs[name].ReleaseLifecycleUnsupported !=
			ReleaseLifecycleUnsupportedAggregateTransferV1 {
			t.Fatalf(
				"%s aggregate signature quarantine = %q",
				name,
				checked.FuncSigs[name].ReleaseLifecycleUnsupported,
			)
		}
	}
	for _, name := range []string{"borrowed", "external"} {
		if got := checked.FuncSigs[name].ReleaseLifecycleUnsupported; got != "" {
			t.Fatalf("%s external signature quarantine = %q, want none", name, got)
		}
	}
}

func TestProvenNonCleanupAggregateLeavesDoNotQuarantine(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Box:
    bytes: []u8

struct Outer:
    box: Box

enum MaybeBytes:
    case some([]u8)
    case empty

func borrowed(value: borrow []u8) -> Int:
    let box: Box = Box(bytes: value.borrow())
    return box.bytes.len

func nested(value: borrow []u8) -> Int:
    let outer: Outer = Outer(box: Box(bytes: value.borrow()))
    return outer.box.bytes.len

func optional(value: borrow []u8) -> Int:
    let maybe: []u8? = value.borrow()
    if let bytes = maybe:
        return bytes.len
    return 0

func enumerated(value: borrow []u8) -> Int:
    let maybe: MaybeBytes = MaybeBytes.some(value.borrow())
    match maybe:
    case MaybeBytes.some(bytes):
        return bytes.len
    case MaybeBytes.empty:
        return 0

func scoped() -> Int
uses alloc, islands, mem:
    island(64) as owner:
        let box: Box = Box(bytes: core.island_make_u8(owner, 1))
        return box.bytes.len
    return 0

func external() -> Int
uses alloc, capability, mem:
    unsafe:
        let raw: ptr = core.__alloc_bytes_internal(1)
        let cap: cap.mem = core.cap_mem()
        let box: Box = Box(bytes: core.raw_slice_u8_from_parts(raw, 1, cap))
        return box.bytes.len
    return 0

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check proven non-cleanup leaves: %v", err)
	}
	for _, name := range []string{
		"borrowed",
		"nested",
		"optional",
		"enumerated",
		"scoped",
		"external",
	} {
		if got := checked.FuncSigs[name].ReleaseLifecycleUnsupported; got != "" {
			t.Fatalf("%s release quarantine = %q, want none", name, got)
		}
	}
}

func TestOwnedSliceControlFlowQuarantinePropagatesToCaller(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func identity(value: Bool) -> Bool:
    return value

func branch(flag: Bool) -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let callback: fn(Bool) -> Bool = identity
    if callback(flag):
        drop(source)
    return 0

func caller(flag: Bool) -> Int
uses alloc, mem:
    return branch(flag)

func make_island() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(64)

func island_branch(value: inout island, flag: Bool) -> Int:
    if flag:
        return 1
    return 0

func island_wrapper(flag: Bool) -> Int
uses alloc, islands, mem:
    let value: island = make_island()
    if flag:
        return 1
    return 0

func island_wrapper_caller(flag: Bool) -> Int
uses alloc, islands, mem:
    return island_wrapper(flag)

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check control-flow release quarantine: %v", err)
	}
	for _, name := range []string{
		"branch",
		"caller",
		"island_branch",
		"island_wrapper",
		"island_wrapper_caller",
	} {
		if checked.FuncSigs[name].ReleaseLifecycleUnsupported !=
			ReleaseLifecycleUnsupportedControlFlowV1 {
			t.Fatalf(
				"%s control-flow release quarantine = %q",
				name,
				checked.FuncSigs[name].ReleaseLifecycleUnsupported,
			)
		}
	}
}

func TestOwnedSliceShortCircuitReleaseQuarantine(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func dispose(value: consume []u8) -> Bool
uses mem:
    drop(value)
    return true

func and_skipped() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let released: Bool = false && dispose(bytes)
    return 0

func and_taken() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let released: Bool = true && dispose(bytes)
    return 0

func or_skipped() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let released: Bool = true || dispose(bytes)
    return 0

func or_taken() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let released: Bool = false || dispose(bytes)
    return 0

func scalar(flag: Bool) -> Bool:
    let conjunction: Bool = flag && true
    return conjunction || false

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check short-circuit release quarantine: %v", err)
	}
	for _, name := range []string{
		"and_skipped",
		"and_taken",
		"or_skipped",
		"or_taken",
	} {
		if checked.FuncSigs[name].ReleaseLifecycleUnsupported != "" {
			t.Fatalf(
				"%s short-circuit release quarantine = %q",
				name,
				checked.FuncSigs[name].ReleaseLifecycleUnsupported,
			)
		}
	}
	if got := checked.FuncSigs["scalar"].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("scalar short-circuit release quarantine = %q, want none", got)
	}
}

func TestOwnedSliceRecursiveReturnGreatestFixedPoint(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func recursive(n: Int) -> []u8
uses alloc, mem:
    if n <= 0:
        return core.make_u8(1)
    return recursive(n - 1)

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if checked.FuncSigs["recursive"].ReturnReleaseDescriptor == nil {
		t.Fatal("recursive owned return was downgraded from the greatest fixed point")
	}
}

func TestOwnedSliceMutualRecursiveReturnGreatestFixedPoint(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func left(n: Int) -> []u8
uses alloc, mem:
    if n <= 0:
        return core.make_u8(1)
    return right(n - 1)

func right(n: Int) -> []u8
uses alloc, mem:
    return left(n)

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	for _, name := range []string{"left", "right"} {
		if checked.FuncSigs[name].ReturnReleaseDescriptor == nil {
			t.Fatalf("%s mutual recursive owned return was downgraded", name)
		}
	}
}

func TestOwnedSliceRecursiveBorrowedBranchDowngrades(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func maybe_owned(n: Int, fallback: borrow []u8) -> []u8
uses alloc, mem:
    if n < 0:
        return fallback.borrow()
    if n == 0:
        return core.make_u8(1)
    return maybe_owned(n - 1, fallback)

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(program)
	if err == nil || !strings.Contains(
		err.Error(),
		"owned slice return mixes owned allocation and borrowed authority",
	) {
		t.Fatalf("Check error = %v, want mixed-authority rejection", err)
	}
}

func TestThrowingOwnedReleaseLifecycleIsNoLongerCleanupFrameQuarantined(t *testing.T) {
	program, err := frontend.Parse([]byte(`
enum Failure:
    case failed

func scalar() -> Int throws Failure:
    return 0

func owned_return() -> []u8 throws Failure
uses alloc, mem:
    return core.make_u8(1)

func local_then_try() -> Int throws Failure
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let _: Int = try scalar()
    return bytes.len - 1

func caller() -> Int throws Failure
uses alloc, mem:
    let bytes: []u8 = try owned_return()
    drop(bytes)
    return 0

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	for _, name := range []string{"owned_return", "local_then_try", "caller"} {
		got := checked.FuncSigs[name].ReleaseLifecycleUnsupported
		if got != "" {
			t.Fatalf("%s throwing release quarantine = %q, want none", name, got)
		}
	}
	if got := checked.FuncSigs["scalar"].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("scalar throwing function quarantine = %q, want none", got)
	}
}

// A String copied with .copy() owns its bytes only on the canonical lane, so
// only there do the String boundaries carry release descriptors.
func TestCanonicalOwnedStringBoundariesCarryReleaseDescriptorsV1(t *testing.T) {
	const source = `
func make_text() -> String uses alloc, mem:
    return "abc".copy()
func sink(s: consume String) -> Int uses alloc, mem:
    return s.len - 3
func size(text: String) -> Int:
    return text.len
func main() -> Int uses alloc, mem:
    let s: String = make_text()
    let t: String = s.copy()
    drop(t)
    return sink(s) + size("lit") - 3
`
	for _, canonical := range []bool{false, true} {
		program, err := frontend.Parse([]byte(source))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		checked, err := checkReleaseDataflowLaneV1(program, canonical)
		if !canonical {
			if err == nil || !strings.Contains(err.Error(), "drop expects an owned value") {
				t.Fatalf("default lane: Check = %v, want the String drop refused", err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("canonical lane: Check: %v", err)
		}
		if checked.FuncSigs["make_text"].ReturnReleaseDescriptor == nil {
			t.Fatal("owned String return has no release descriptor")
		}
		params := checked.FuncSigs["sink"].ParamReleaseDescriptors
		if len(params) != 1 || params[0] == nil {
			t.Fatalf("consume String param descriptors = %#v", params)
		}
		// A plain String param borrows: literals reach it, and a descriptor
		// would make every caller bind a memory domain.
		params = checked.FuncSigs["size"].ParamReleaseDescriptors
		if len(params) == 1 && params[0] != nil {
			t.Fatalf("plain String param carries a release descriptor: %#v", params)
		}
	}
}

// The canonical lane refuses an owned String wherever it has no single owner
// to release it; the default lane never gives a String authority, so it keeps
// accepting every one of these programs.
func TestCanonicalOwnedStringWithoutOwnerIsRefusedV1(t *testing.T) {
	for _, test := range []struct {
		name, source, want string
	}{
		{"struct_field_rvalue", `
struct P:
    name: String
func main() -> Int uses alloc, mem:
    let p: P = P(name: "abc".copy())
    return p.name.len - 3
`, "owned String cannot be stored in field 'name'"},
		{"struct_field_local", `
struct P:
    name: String
func main() -> Int uses alloc, mem:
    let s: String = "abc".copy()
    let p: P = P(name: s)
    return p.name.len - 3
`, "owned String cannot be stored in field 'name'"},
		{"enum_payload", `
enum E:
    case text(String)
func main() -> Int uses alloc, mem:
    let e: E = E.text("abc".copy())
    return 0
`, "owned String cannot be stored in an enum payload of 'E.text'"},
		{"optional_let", `
func main() -> Int uses alloc, mem:
    let s: String? = "abc".copy()
    return 0
`, "owned String cannot be stored in 's' of type 'str?'"},
		{"literal_overwrite", `
func main() -> Int uses alloc, mem:
    var s: String = "abc".copy()
    s = "lit"
    return s.len - 3
`, "owned String 's' can only be overwritten with another owned String"},
		{"borrow_argument_rvalue", `
func size(s: borrow String) -> Int:
    return s.len
func main() -> Int uses alloc, mem:
    return size("abc".copy()) - 3
`, "owned String rvalue requires an ownership target"},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, canonical := range []bool{false, true} {
				program, err := frontend.Parse([]byte(test.source))
				if err != nil {
					t.Fatalf("Parse: %v", err)
				}
				_, err = checkReleaseDataflowLaneV1(program, canonical)
				if !canonical {
					if err != nil {
						t.Fatalf("default lane: Check = %v, want accepted", err)
					}
					continue
				}
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("canonical lane: Check = %v, want %q", err, test.want)
				}
			}
		})
	}
}

// A view returned by a borrow-returning call borrows the owner passed to it,
// so the view dies with that owner on the canonical lane.
func TestCanonicalBorrowReturnedViewDiesWithItsOwnerV1(t *testing.T) {
	const prelude = `
func view(b: borrow []u8) -> borrow []u8:
    return b
func main() -> Int uses alloc, mem:
    let b: []u8 = core.make_u8(3)
    let t: []u8 = view(b)
`
	for _, test := range []struct {
		name, body, want string
	}{
		{"use_before_drop", `
    let n: Int = t.len
    drop(b)
    return n - 3
`, ""},
		{"len_after_drop", `
    drop(b)
    return t.len - 3
`, "cannot use consumed value 't'"},
		{"index_after_drop", `
    drop(b)
    return t[0]
`, "cannot use consumed value 't'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(prelude + test.body))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			_, err = checkReleaseDataflowLaneV1(program, true)
			if test.want == "" {
				if err != nil {
					t.Fatalf("canonical lane: Check = %v, want accepted", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("canonical lane: Check = %v, want %q", err, test.want)
			}
		})
	}
}

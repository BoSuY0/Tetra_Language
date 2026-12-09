package semantics

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/syntax"
)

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

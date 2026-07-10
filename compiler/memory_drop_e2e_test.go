package compiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
)

const linuxX64OwnerTokenRelaySource = `
func pass(value: consume []u8) -> []u8:
    return value

func relay(value: consume []u8) -> []u8:
    let marker: Int = 7
    return pass(value)

func main() -> Int
uses alloc, mem:
    let original: []u8 = core.make_u8(1)
    let returned: []u8 = relay(original)
    return 0
`

func TestLinuxX64OwnedSliceSelfConsumeReturnTransportsHiddenOwnerToken(
	t *testing.T,
) {
	program, err := Parse([]byte(linuxX64OwnerTokenRelaySource))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if _, err := BuildPLIR(checked); err != nil {
		t.Fatalf("BuildPLIR after successful Check: %v", err)
	}
	state, err := buildMemoryStateForTarget(checked, "linux-x64")
	if err != nil {
		t.Fatalf("memory pipeline plan after successful Check: %v", err)
	}
	result, err := lowerMemoryStateForBuild(
		checked,
		state,
		"linux-x64",
		BuildOptions{Jobs: 1, PhysicalOwnerTokenABI: true},
		nil,
	)
	if err != nil {
		t.Fatalf("lower with physical hidden-owner-token ABI: %v", err)
	}
	if result == nil || result.Program == nil {
		t.Fatal("lower with physical hidden-owner-token ABI returned no IR program")
	}
	for _, name := range []string{"pass", "relay"} {
		fn := findIRFuncForMemoryTest(t, result.Program.Funcs, name)
		if fn.ParamSlots != 3 || fn.ReturnSlots != 3 {
			t.Fatalf(
				"%s physical ABI = %d params -> %d returns, want 3 -> 3",
				name,
				fn.ParamSlots,
				fn.ReturnSlots,
			)
		}
		if fn.CallABIDigest == "" || !fn.RequiresCallABIDigest {
			t.Fatalf("%s has no authenticated physical call ABI: %#v", name, fn)
		}
		if fn.CallABIDigest == callabi.LinuxX64CallABISchemaV2 {
			t.Fatalf("%s stored schema instead of call ABI digest", name)
		}
	}
	relay := findIRFuncForMemoryTest(t, result.Program.Funcs, "relay")
	if relay.LocalSlots < 4 {
		t.Fatalf("relay local frame did not shift past hidden token: %#v", relay)
	}
	assertPhysicalOwnerTokenCallForMemoryTest(t, relay, "pass")
	assertHiddenParamTokenIsNotOverwrittenForMemoryTest(
		t,
		findIRFuncForMemoryTest(t, result.Program.Funcs, "pass"),
		2,
	)
	assertCallResultTokenRelayedForMemoryTest(t, relay, "pass", 2)
	mainFn := findIRFuncForMemoryTest(t, result.Program.Funcs, "main")
	assertPhysicalOwnerTokenCallForMemoryTest(t, mainFn, "relay")

	obj, err := CodegenObjectLinuxX64(result.Program.Funcs)
	if err != nil {
		t.Fatalf("CodegenObjectLinuxX64: %v", err)
	}
	for _, name := range []string{"pass", "relay"} {
		found := false
		for _, symbol := range obj.Symbols {
			if symbol.Name != name {
				continue
			}
			found = true
			if !symbol.HasCallABIDigest || symbol.CallABIDigestString() == "" {
				t.Fatalf("TOBJ symbol %s has no call ABI digest: %#v", name, symbol)
			}
		}
		if !found {
			t.Fatalf("TOBJ has no symbol %q", name)
		}
	}
	macState, err := buildMemoryStateForTarget(checked, "macos-x64")
	if err != nil {
		t.Fatalf("macos memory pipeline: %v", err)
	}
	macResult, err := lowerMemoryStateForBuild(
		checked,
		macState,
		"macos-x64",
		BuildOptions{Jobs: 1, PhysicalOwnerTokenABI: true},
		nil,
	)
	if err != nil {
		t.Fatalf("macos target-neutral lowering: %v", err)
	}
	macPass := findIRFuncForMemoryTest(t, macResult.Program.Funcs, "pass")
	if macPass.ParamSlots != 2 || macPass.ReturnSlots != 2 ||
		macPass.CallABIDigest != "" {
		t.Fatalf("macos nonclaim gained linux owner-token ABI: %#v", macPass)
	}
}

func TestLinuxX64OwnedSliceOwnerTokenRelayRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "owner_token_relay.tetra")
	outputPath := filepath.Join(dir, "owner_token_relay")
	if err := os.WriteFile(sourcePath, []byte(linuxX64OwnerTokenRelaySource), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1, PhysicalOwnerTokenABI: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native owner-token relay: %v\n%s", err, output)
	}
}

func findIRFuncForMemoryTest(t *testing.T, funcs []ir.IRFunc, name string) ir.IRFunc {
	t.Helper()
	for _, fn := range funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("missing IR function %q", name)
	return ir.IRFunc{}
}

func assertPhysicalOwnerTokenCallForMemoryTest(
	t *testing.T,
	fn ir.IRFunc,
	target string,
) {
	t.Helper()
	for _, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != target {
			continue
		}
		if instr.ArgSlots != 3 || instr.RetSlots != 3 {
			t.Fatalf(
				"%s call to %s physical ABI = %d args -> %d returns, want 3 -> 3",
				fn.Name,
				target,
				instr.ArgSlots,
				instr.RetSlots,
			)
		}
		return
	}
	t.Fatalf("%s has no call to %s", fn.Name, target)
}

func assertHiddenParamTokenIsNotOverwrittenForMemoryTest(
	t *testing.T,
	fn ir.IRFunc,
	tokenLocal int,
) {
	t.Helper()
	loaded := false
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRStoreLocal && instr.Local == tokenLocal {
			t.Fatalf(
				"%s overwrites hidden owner-token parameter local %d at ir.%d: %#v",
				fn.Name,
				tokenLocal,
				index,
				fn.Instrs,
			)
		}
		if instr.Kind == ir.IRLoadLocal && instr.Local == tokenLocal {
			loaded = true
		}
	}
	if !loaded {
		t.Fatalf("%s never relays hidden owner-token parameter local %d", fn.Name, tokenLocal)
	}
}

func assertCallResultTokenRelayedForMemoryTest(
	t *testing.T,
	fn ir.IRFunc,
	target string,
	consumedTokenLocal int,
) {
	t.Helper()
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != target {
			continue
		}
		if index+1 >= len(fn.Instrs) || fn.Instrs[index+1].Kind != ir.IRStoreLocal {
			t.Fatalf("%s does not capture %s result token immediately", fn.Name, target)
		}
		captured := fn.Instrs[index+1].Local
		if captured == consumedTokenLocal {
			t.Fatalf("%s reused consumed input token local %d", fn.Name, captured)
		}
		for _, later := range fn.Instrs[index+2:] {
			if later.Kind == ir.IRLoadLocal && later.Local == captured {
				return
			}
		}
		t.Fatalf("%s never returns captured result token local %d", fn.Name, captured)
	}
	t.Fatalf("%s has no call to %s", fn.Name, target)
}

func TestLinuxX64ScopedIslandFinalizersRunExactlyOnce(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "drop with live slice",
			src: `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
    return 0
`,
		},
		{
			name: "legacy free migration path",
			src: `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        unsafe:
            free(isl)
    return 0
`,
		},
		{
			name: "aggregate slice leaf cleanup",
			src: `
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        drop(isl)
    return 0
`,
		},
		{
			name: "implicit optional slice payload cleanup",
			src: `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: []u8? = bytes
        drop(isl)
    return 0
`,
		},
		{
			name: "if-let payload alias cleanup",
			src: `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: []u8? = bytes
        if let view = maybe:
            let alias: []u8 = view
            drop(isl)
            return 0
        drop(isl)
    return 0
`,
		},
		{
			name: "enum slice payload cleanup",
			src: `
enum MaybeBytes:
    case some([]u8)
    case empty

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: MaybeBytes = MaybeBytes.some(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name: "enum match payload alias cleanup",
			src: `
enum MaybeBytes:
    case some([]u8)
    case empty

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: MaybeBytes = MaybeBytes.some(bytes)
        match maybe:
            case MaybeBytes.some(view):
                let alias: []u8 = view
                drop(isl)
                return 0
            case MaybeBytes.empty:
                drop(isl)
                return 0
`,
		},
		{
			name: "match expression result cleanup",
			src: `
enum Choice:
    case first
    case second

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let chosen: []u8 = match Choice.first:
        case Choice.first:
            bytes
        case Choice.second:
            bytes
        drop(isl)
    return 0
`,
		},
		{
			name: "nested field match expression cleanup",
			src: `
enum Choice:
    case first
    case second

struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let initial: []u8 = make_u8(1)
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        var box: Box = Box(bytes: initial.borrow())
        box.bytes = match Choice.first:
        case Choice.first:
            bytes
        case Choice.second:
            bytes
        drop(isl)
    return 0
`,
		},
		{
			name: "catch expression result cleanup",
			src: `
enum ReadError:
    case failed

func choose(xs: borrow []u8, fail: Bool) -> borrow []u8 throws ReadError:
    if fail:
        throw ReadError.failed
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let chosen: []u8 = catch choose(bytes, false):
        case ReadError.failed:
            bytes
        drop(isl)
    return 0
`,
		},
		{
			name: "implicit optional aggregate payload cleanup",
			src: `
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let maybe: Box? = box
        drop(isl)
    return 0
`,
		},
		{
			name: "direct implicit optional aggregate payload cleanup",
			src: `
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: Box? = Box(bytes: bytes)
        drop(isl)
    return 0
`,
		},
		{
			name: "aggregate field owner rebind cleanup",
			src: `
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        var box: Box = Box(bytes: first_bytes)
        box.bytes = second_bytes
        drop(second)
        drop(first)
    return 0
`,
		},
		{
			name: "borrowed return alias cleanup",
			src: `
func view(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let alias: []u8 = view(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name: "function-valued borrowed return alias cleanup",
			src: `
func view(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let cb: fn(borrow []u8) -> borrow []u8 = view
        let alias: []u8 = cb(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name: "struct borrowed return leaf cleanup",
			src: `
struct Box:
    bytes: []u8

func wrap(xs: borrow []u8) -> borrow Box:
    return Box(bytes: xs.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = wrap(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name: "aggregate argument borrowed return cleanup",
			src: `
struct Box:
    bytes: []u8

func identity(box: borrow Box) -> borrow Box:
    return box

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let result: Box = identity(box)
        drop(isl)
    return 0
`,
		},
		{
			name: "function value aggregate argument borrowed return cleanup",
			src: `
struct Box:
    bytes: []u8

func view(box: borrow Box) -> borrow []u8:
    return box.bytes.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let cb: fn(borrow Box) -> borrow []u8 = view
        let alias: []u8 = cb(box)
        drop(isl)
    return 0
`,
		},
		{
			name: "function value aggregate borrowed return cleanup",
			src: `
struct Box:
    bytes: []u8

func identity(box: borrow Box) -> borrow Box:
    return box

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let cb: fn(borrow Box) -> borrow Box = identity
        let result: Box = cb(box)
        drop(isl)
    return 0
`,
		},
		{
			name: "multi leaf borrowed return sibling precision",
			src: `
struct Pair:
    left: []u8
    right: []u8

func pair(first: borrow []u8, second: borrow []u8) -> borrow Pair:
    return Pair(left: first.borrow(), right: second.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let result: Pair = pair(first_bytes, second_bytes)
        drop(first)
        let value: Int = result.right[0]
        drop(second)
        return value
`,
		},
		{
			name: "borrowed aggregate return source leaf reorder",
			src: `
struct Pair:
    left: []u8
    right: []u8

func swap(pair: borrow Pair) -> borrow Pair:
    return Pair(left: pair.right.borrow(), right: pair.left.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let pair: Pair = Pair(left: first_bytes, right: second_bytes)
        let result: Pair = swap(pair)
        drop(first)
        let value: Int = result.left[0]
        drop(second)
        return value
`,
		},
		{
			name: "borrowed enum return owner token follows active case",
			src: `
enum Choice:
    case first([]u8)
    case second([]u8)

func choose(
    flag: Bool,
    first: borrow []u8,
    second: borrow []u8
) -> borrow Choice:
    if flag:
        return Choice.first(first.borrow())
    return Choice.second(second.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let result: Choice = choose(false, first_bytes, second_bytes)
        drop(first)
        match result:
            case Choice.first(unused):
                drop(second)
                return 1
            case Choice.second(view):
                let value: Int = view.len - 1
                drop(second)
                return value
    return 2
`,
		},
		{
			name: "enum borrowed return payload cleanup",
			src: `
enum MaybeBytes:
    case some([]u8)
    case empty

func wrap(xs: borrow []u8) -> borrow MaybeBytes:
    return MaybeBytes.some(xs.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: MaybeBytes = wrap(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name: "optional aggregate borrowed return cleanup",
			src: `
struct Box:
    bytes: []u8

func maybe(xs: borrow []u8) -> borrow Box?:
    return Box(bytes: xs.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let value: Box? = maybe(bytes)
        drop(isl)
    return 0
`,
		},
		{
			name: "optional borrowed return nonzero parameter cleanup",
			src: `
func maybe(dummy: borrow []u8, xs: borrow []u8) -> borrow []u8?:
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let value: []u8? = maybe(first_bytes, second_bytes)
        drop(second)
        drop(first)
    return 0
`,
		},
		{
			name: "inout whole aggregate sibling precision",
			src: `
struct Pair:
    left: []u8
    right: []u8

func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0

func main() -> Int
uses alloc, capability, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let src: Pair = Pair(left: first_bytes, right: second_bytes)
        let initial_left: []u8 = make_u8(1)
        let initial_right: []u8 = make_u8(1)
        let raw_mem: cap.mem = core.cap_mem()
        let raw_left: []u8 = core.raw_slice_u8_from_parts(
            initial_left.ptr, initial_left.len, raw_mem
        )
        let raw_right: []u8 = core.raw_slice_u8_from_parts(
            initial_right.ptr, initial_right.len, raw_mem
        )
        var out: Pair = Pair(left: raw_left, right: raw_right)
        move(src, out)
        drop(first)
        let value: Int = out.right[0]
        drop(second)
        return value
`,
		},
		{
			name: "simultaneous inout slice owner swap cleanup",
			src: `
func swap(left: inout []u8, right: inout []u8) -> Int:
    let temporary: []u8 = left
    left = right
    right = temporary
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        var left: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        var right: []u8 = core.island_make_u8(second, 1)
        swap(left, right)
        drop(first)
        drop(second)
    return 0
`,
		},
		{
			name: "consume island helper invalidates dependent slice",
			src: `
func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        dispose(isl)
    return 0
`,
		},
		{
			name: "function value consume island invalidates dependent slice",
			src: `
func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let cb: fn(consume island) -> Int = dispose
        cb(isl)
    return 0
`,
		},
		{
			name: "derived slice cleanup",
			src: `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 2)
        let view: []u8 = bytes.window(0, 1)
        drop(isl)
    return 0
`,
		},
		{
			name: "branch-sensitive slice owner cleanup",
			src: `
func cleanup(flag: Bool) -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        var alias: []u8 = first_bytes
        if flag:
            alias = second_bytes
        drop(second)
        drop(first)
        return 0

func main() -> Int
uses alloc, islands, mem:
    return cleanup(false) + cleanup(true)
`,
		},
		{
			name: "slice owner survives island handle rebind",
			src: `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var owner: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(owner, 1)
        let old: island = owner
        owner = core.island_new(16)
        drop(owner)
        let result: Int = bytes.len
        drop(old)
        return result - 1
`,
		},
		{
			name: "reachable deferred drop",
			src: `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        if true:
            defer:
                drop(isl)
    return 0
`,
		},
		{
			name: "unreachable deferred drop",
			src: `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        if false:
            defer:
                drop(isl)
    return 0
`,
		},
		{
			name: "deferred drop before early return",
			src: `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        defer:
            drop(isl)
        return 0
    return 1
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stdout, exitCode := buildAndRunWithOptions(
				t,
				tc.src,
				BuildOptions{Jobs: 1, IslandsDebug: true},
			)
			if stdout != "" || exitCode != 0 {
				t.Fatalf(
					"runtime stdout=%q exit=%d, want empty stdout and exit 0",
					stdout,
					exitCode,
				)
			}
		})
	}
}

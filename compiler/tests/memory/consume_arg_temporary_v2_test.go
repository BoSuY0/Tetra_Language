package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const consumeArgTemporaryPreludeV2 = `
enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Failure uses alloc, mem:
    if fail:
        throw Failure.failed
    return fill()
func take(xs: consume []u8) -> Int:
    return xs.len - 64
`

var consumeArgTemporaryCasesV2 = []struct {
	name, source string
}{
	{"direct", consumeArgTemporaryPreludeV2 + `
func main() -> Int uses alloc, mem:
    return take(fill())
`},
	{"builtin", consumeArgTemporaryPreludeV2 + `
func main() -> Int uses alloc, mem:
    return take(core.make_u8(64))
`},
	{"try", consumeArgTemporaryPreludeV2 + `
func run(fail: Bool) -> Int throws Failure uses alloc, mem:
    return take(try make(fail))
func main() -> Int uses alloc, mem:
    let a: Int = catch run(false):
        case Failure.failed:
            1
    let b: Int = catch run(true):
        case Failure.failed:
            0
    return a + b
`},
	{"two", consumeArgTemporaryPreludeV2 + `
func take2(a: consume []u8, b: consume []u8) -> Int:
    return a.len + b.len - 128
func main() -> Int uses alloc, mem:
    return take2(fill(), fill())
`},
	{"branches", consumeArgTemporaryPreludeV2 + `
func run(flag: Bool) -> Int uses alloc, mem:
    if flag:
        return take(fill())
    else:
        return take(fill())
func main() -> Int uses alloc, mem:
    return run(true) + run(false)
`},
	{"loop_body", consumeArgTemporaryPreludeV2 + `
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1500:
        let result: Int = take(fill())
        if result != 0:
            return 1
        i = i + 1
    return 0
`},
	{"aggregate", `
struct Box:
    data: []u8
` + consumeArgTemporaryPreludeV2 + `
func takeBox(box: consume Box) -> Int:
    return box.data.len - 64
func main() -> Int uses alloc, mem:
    return takeBox(Box(data: fill()))
`},
	{"aggregate_local_source", `
struct Box:
    data: []u8
` + consumeArgTemporaryPreludeV2 + `
func takeBox(box: consume Box) -> Int:
    return box.data.len - 64
func main() -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return takeBox(Box(data: xs))
`},
	{"enum", `
enum Packet:
    case bytes([]u8)
    case empty
` + consumeArgTemporaryPreludeV2 + `
func unpack(packet: consume Packet) -> []u8 uses alloc, mem:
    match packet:
        case Packet.bytes(xs):
            return xs
        case Packet.empty:
            return core.make_u8(0)
func main() -> Int uses alloc, mem:
    let xs: []u8 = unpack(Packet.bytes(fill()))
    return xs.len - 64
`},
	{"island", `
enum Failure:
    case failed
func make(fail: Bool) -> island throws Failure uses alloc, islands, mem:
    if fail:
        throw Failure.failed
    unsafe:
        return core.island_new(65536)
func take(owner: consume island) -> Int:
    return 0
func run(fail: Bool) -> Int throws Failure uses alloc, islands, mem:
    return take(try make(fail))
func main() -> Int uses alloc, islands, mem:
    let a: Int = catch run(false):
        case Failure.failed:
            1
    let b: Int = catch run(true):
        case Failure.failed:
            0
    return a + b
`},
	{"nested_throwing_consumer", consumeArgTemporaryPreludeV2 + `
func wrap(xs: consume []u8, fail: Bool) -> []u8 throws Failure uses alloc, mem:
    if fail:
        throw Failure.failed
    return xs
func run(fail: Bool) -> Int throws Failure uses alloc, mem:
    let xs: []u8 = try wrap(try make(false), fail)
    return xs.len - 64
func main() -> Int uses alloc, mem:
    let a: Int = catch run(false):
        case Failure.failed:
            1
    let b: Int = catch run(true):
        case Failure.failed:
            0
    return a + b
`},
	{"later_throw", consumeArgTemporaryPreludeV2 + `
func fail(flag: Bool) -> Int throws Failure:
    if flag:
        throw Failure.failed
    return 0
func take2(xs: consume []u8, value: Int) -> Int:
    return xs.len - 64 + value
func run(flag: Bool) -> Int throws Failure uses alloc, mem:
    return take2(fill(), try fail(flag))
func main() -> Int uses alloc, mem:
    let a: Int = catch run(false):
        case Failure.failed:
            1
    let b: Int = catch run(true):
        case Failure.failed:
            0
    return a + b
`},
	{"aggregate_then_throw", `
struct Box:
    data: []u8
` + consumeArgTemporaryPreludeV2 + `
func fail(flag: Bool) -> Int throws Failure:
    if flag:
        throw Failure.failed
    return 0
func takeBox(box: consume Box, value: Int) -> Int:
    return box.data.len - 64 + value
func run(flag: Bool) -> Int throws Failure uses alloc, mem:
    let xs: []u8 = fill()
    return takeBox(Box(data: xs), try fail(flag))
func main() -> Int uses alloc, mem:
    let a: Int = catch run(false):
        case Failure.failed:
            1
    let b: Int = catch run(true):
        case Failure.failed:
            0
    return a + b
`},
	{"island_then_throw", `
enum Failure:
    case failed
func make() -> island uses alloc, islands, mem:
    unsafe:
        return core.island_new(65536)
func fail(flag: Bool) -> Int throws Failure:
    if flag:
        throw Failure.failed
    return 0
func take(owner: consume island, value: Int) -> Int:
    return value
func run(flag: Bool) -> Int throws Failure uses alloc, islands, mem:
    return take(make(), try fail(flag))
func main() -> Int uses alloc, islands, mem:
    let a: Int = catch run(false):
        case Failure.failed:
            1
    let b: Int = catch run(true):
        case Failure.failed:
            0
    return a + b
`},
}

func checkConsumeArgTemporarySourceV2(
	source string, explicit bool,
) (*semantics.CheckedProgram, error) {
	file, err := frontend.ParseFile([]byte(source), "consume-arg-temporary-v2.tetra")
	if err != nil {
		return nil, err
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	return semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: explicit,
	})
}

func TestConsumeArgTemporaryCheckV2(t *testing.T) {
	for _, test := range consumeArgTemporaryCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkConsumeArgTemporarySourceV2(test.source, true)
			if err != nil {
				t.Fatal(err)
			}
			count := 0
			for _, fn := range checked.Funcs {
				count += len(fn.ConsumeArgTemporariesV2)
			}
			if count == 0 {
				t.Fatal("no consume argument temporary facts")
			}
			prog, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(prog); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestConsumeArgTemporaryDefaultRefusalV2(t *testing.T) {
	for _, test := range consumeArgTemporaryCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkConsumeArgTemporarySourceV2(test.source, false)
			if err == nil || !strings.Contains(err.Error(), "must be a local value") {
				t.Fatalf("default check = %v, want predecessor local-value refusal", err)
			}
		})
	}
}

func TestConsumeArgTemporaryNegativeV2(t *testing.T) {
	for _, test := range []struct {
		name, source, diagnostic string
	}{
		{"borrowed_result", consumeArgTemporaryPreludeV2 + `
func view(xs: borrow []u8) -> borrow []u8:
    return xs
func main() -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return take(view(xs))
`, "requires a direct owned result"},
		{"String", `
func take(xs: consume String) -> Int:
    return xs.len
func main() -> Int uses alloc, mem:
    return take("bytes".copy())
`, "cannot be an owned String"},
		{"aggregate_source_reuse", `
struct Box:
    data: []u8
` + consumeArgTemporaryPreludeV2 + `
func takeBox(box: consume Box) -> Int:
    return box.data.len - 64
func main() -> Int uses alloc, mem:
    let xs: []u8 = fill()
    let result: Int = takeBox(Box(data: xs))
    return xs.len + result
`, "consumed"},
		{"aggregate_source_double_consume", `
struct Box:
    data: []u8
` + consumeArgTemporaryPreludeV2 + `
func takeBox(box: consume Box, xs: consume []u8) -> Int:
    return 0
func main() -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return takeBox(Box(data: xs), xs)
`, "aliases another consumed argument"},
		{"aggregate_source_reuse_in_loop", `
struct Box:
    data: []u8
` + consumeArgTemporaryPreludeV2 + `
func takeBox(box: consume Box) -> Int:
    return 0
func main() -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var i: Int = 0
    while i < 2:
        let result: Int = takeBox(Box(data: xs))
        i = i + 1
    return 0
`, "consumed"},
		{"collection_field", `
struct Box:
    data: []u8
struct Bag:
    items: []Box
func take(bag: consume Bag) -> Int:
    return 0
func main() -> Int uses alloc, mem:
    let items: []Box = core.collection_new<Box>(1)
    return take(Bag(items: items))
`, "aggregate with a collection field cannot be returned, thrown or consumed"},
		{"collection_element_rvalue", `
struct Box:
    data: []u8
` + consumeArgTemporaryPreludeV2 + `
func takeBox(box: consume Box) -> Int:
    return 0
func main() -> Int uses alloc, mem:
    return takeBox(core.collection_new<Box>(1)[0])
`, "owned allocation slice rvalue requires an ownership target"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkConsumeArgTemporarySourceV2(test.source, true)
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v, want %q", err, test.diagnostic)
			}
		})
	}
}

func TestConsumeArgTemporaryNativeV2(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range consumeArgTemporaryCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
			if err := os.WriteFile(input, []byte(test.source), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
			runIsolatedNativeRSSV1(t, test.name, output, 1600000, 73728)
		})
	}
}

func TestConsumeArgTemporaryLoopV2(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, call, setup string }{
		{"direct", "take2(fill(), 0)", ""},
		{"throw_later", "take2(fill(), try fail(flag))", ""},
		{"two_then_throw", "take3(fill(), fill(), try fail(flag))", ""},
		{"second_owned_try", "takeTwo(fill(), try make(flag))", ""},
		{"aggregate_then_throw", "takeBox(Box(data: xs), try fail(flag))",
			"let xs: []u8 = fill()\n    "},
		{"island_then_throw", "takeIsland(makeIsland(), try fail(flag))", ""},
		{"same_frame", "take2(fill(), 0)", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			effects, islandFunctions := "alloc, mem", ""
			if test.name == "island_then_throw" {
				effects = "alloc, islands, mem"
				islandFunctions = `func makeIsland() -> island uses alloc, islands, mem:
    unsafe:
        return core.island_new(2097152)
func takeIsland(owner: consume island, value: Int) -> Int:
    return value
`
			}
			source := `struct Box:
    data: []u8
enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    var xs: []u8 = core.make_u8(2097152)
    var offset: Int = 0
    while offset < xs.len:
        xs[offset] = 17
        offset = offset + 4096
    return xs
func make(flag: Bool) -> []u8 throws Failure uses alloc, mem:
    if flag:
        throw Failure.failed
    return fill()
func fail(flag: Bool) -> Int throws Failure:
    if flag:
        throw Failure.failed
    return 0
func take2(xs: consume []u8, value: Int) -> Int:
    return xs[0] - 17 + value
func take3(xs: consume []u8, ys: consume []u8, value: Int) -> Int:
    return xs[0] + ys[0] - 34 + value
func takeTwo(xs: consume []u8, ys: consume []u8) -> Int:
    return xs[0] + ys[0] - 34
func takeBox(box: consume Box, value: Int) -> Int:
    return box.data[0] - 17 + value
` + islandFunctions + `func run(flag: Bool) -> Int throws Failure uses ` + effects + `:
    ` + test.setup + `return ` + test.call + `
func step(flag: Bool) -> Int uses ` + effects + `:
    return catch run(flag):
        case Failure.failed:
            0
func main() -> Int uses ` + effects + `:
    var i: Int = 0
    while i < 1500:
        if step(i % 3 == 0) != 0:
            return 1
        i = i + 1
    return 0
`
			if test.name == "same_frame" {
				source = strings.Replace(source, "if step(i % 3 == 0) != 0:",
					"let result: Int = take2(fill(), 0)\n        if result != 0:", 1)
			}
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
			if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
			runIsolatedNativeRSSV1(t, test.name, output, 1600000, 73728)
		})
	}
}

func TestConsumeArgTemporaryVerifierRejectsMutationV2(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*plir.Function) bool
	}{
		{"missing_consume", func(fn *plir.Function) bool {
			for index := range fn.Ops {
				if len(fn.Ops[index].ConsumeArgTemporariesV2) == 0 {
					continue
				}
				for use := range fn.Ops[index].ReleaseUses {
					if fn.Ops[index].ReleaseUses[use].Role == plir.ReleaseUseConsume {
						fn.Ops[index].ReleaseUses = append(fn.Ops[index].ReleaseUses[:use],
							fn.Ops[index].ReleaseUses[use+1:]...)
						return true
					}
				}
			}
			return false
		}},
		{"forged_argument", func(fn *plir.Function) bool {
			for index := range fn.Ops {
				if len(fn.Ops[index].ConsumeArgTemporariesV2) != 0 {
					fn.Ops[index].ConsumeArgTemporariesV2[0] = "$consume_arg_v2_forged"
					return true
				}
			}
			return false
		}},
		{"missing_error_cleanup", func(fn *plir.Function) bool {
			for index, action := range fn.CleanupPlan {
				if strings.HasPrefix(action.OwnerPath, "$consume_arg_v2_") &&
					strings.HasPrefix(action.Source, "try_error@") {
					fn.CleanupPlan = append(fn.CleanupPlan[:index], fn.CleanupPlan[index+1:]...)
					for order := range fn.CleanupPlan {
						fn.CleanupPlan[order].Order = order
					}
					fn.CleanupDigest, _ = plir.CleanupPlanDigest(fn.CleanupPlan)
					return true
				}
			}
			return false
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var source string
			for _, candidate := range consumeArgTemporaryCasesV2 {
				if candidate.name == "later_throw" {
					source = candidate.source
				}
			}
			checked, err := checkConsumeArgTemporarySourceV2(source, true)
			if err != nil {
				t.Fatal(err)
			}
			prog, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(prog); err != nil {
				t.Fatal(err)
			}
			changed := false
			for index := range prog.Funcs {
				if test.mutate(&prog.Funcs[index]) {
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("mutation target was absent")
			}
			if err := plir.VerifyProgram(prog); err == nil {
				t.Fatal("mutated temporary lifecycle was accepted")
			}
		})
	}
}

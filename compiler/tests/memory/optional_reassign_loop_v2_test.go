package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func optionalReassignmentSourceV2(reset string, iterations int) string {
	count := "3"
	if iterations == 1500 {
		count = "1500"
	}
	return deferExitFillV2 + `func step() -> Int uses alloc, mem:
    var o: []u8? = none
    var k: Int = 0
    while k < 3:
` + reset + `        o = fill()
        k = k + 1
    if let y = o:
        return y[0] - 1
    return 1
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ` + count + `:
        bad = bad + step()
        i = i + 1
    return bad
`
}

func TestOptionalRootReassignmentProofV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, reset string }{
		{"some_to_some", ""},
		{"none_then_some", "        o = none\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile(
				[]byte(optionalReassignmentSourceV2(test.reset, 3)), "optional-loop.tetra",
			)
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatalf("check: %v", err)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatalf("PLIR: %v", err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatalf("verify: %v\n%s", err, plir.FormatText(program))
			}
		})
	}
}

func TestOptionalRootReassignmentGenerationTerminalsV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, body string }{
		{"absent_scope_end", `    let x: []u8? = none
    return 0
`},
		{"explicit_drop", `    var x: []u8? = none
    x = core.make_u8(2)
    drop(x)
    return 0
`},
		{"branch_birth", `    var x: []u8? = none
    let n: Int = 3
    if n > 2:
        x = core.make_u8(4)
    return 0
`},
		{"branch_absent", `    var x: []u8? = none
    let n: Int = 0
    if n > 2:
        x = core.make_u8(4)
    return 0
`},
		{"move_then_none", `    var x: []u8? = none
    let n: Int = 3
    if n > 2:
        x = core.make_u8(4)
    x = core.make_u8(5)
    let moved: []u8? = x
    x = none
    drop(moved)
    return 0
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte("func main() -> Int uses alloc, mem:\n"+test.body),
				"optional-terminals.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatalf("check: %v", err)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatalf("PLIR: %v", err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatalf("verify: %v\n%s", err, plir.FormatText(program))
			}
			generations := 0
			for _, fn := range program.Funcs {
				for _, binding := range fn.ReleaseBindings {
					generations++
					terminal := false
					for _, op := range fn.Ops {
						for _, use := range op.ReleaseUses {
							terminal = terminal || use.BindingID == binding.ID && use.Role != plir.ReleaseUseProduce
						}
					}
					for _, action := range fn.CleanupPlan {
						terminal = terminal || action.ReleaseBindingID == binding.ID
					}
					if !terminal {
						t.Fatalf("root generation %s has no terminal", binding.ID)
					}
				}
			}
			if generations == 0 {
				t.Fatal("no ownership generations were verified")
			}
		})
	}
}

func TestOptionalRootReassignmentNativeV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, reset string }{
		{"some_to_some", ""},
		{"none_then_some", "        o = none\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := optionalReassignmentSourceV2(test.reset, 1500)
			path := buildDeferExitProbeV2(t, source, "")
			runIsolatedNativeRSSV1(t, "v2", path, 1600000, 64*1024)
		})
	}
}

func TestOptionalRootReassignmentExitEdgesV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, prefix, work string }{
		{"zero_iterations", "", `func step() -> Int uses alloc, mem:
    var o: []u8? = none
    var k: Int = 0
    while k < 0:
        o = fill()
        k = k + 1
    if let y = o:
        return 1
    return 0
`},
		{"zero_or_more_iterations", "", `func work(limit: Int) -> Int uses alloc, mem:
    var o: []u8? = none
    var k: Int = 0
    while k < limit:
        o = fill()
        k = k + 1
    if let y = o:
        return y[0] - 1
    return 0
func step() -> Int uses alloc, mem:
    return work(0) + work(3)
`},
		{"early_return", "", `func step() -> Int uses alloc, mem:
    var o: []u8? = none
    var k: Int = 0
    while k < 3:
        o = fill()
        if let y = o:
            return y[0] - 1
        k = k + 1
    return 1
`},
		{"break_to_outer_owner", "", `func step() -> Int uses alloc, mem:
    var o: []u8? = none
    var k: Int = 0
    while k < 3:
        o = fill()
        break
    if let y = o:
        return y[0] - 1
    return 1
`},
		{"continue_carries_owner", "", `func step() -> Int uses alloc, mem:
    var o: []u8? = none
    var k: Int = 0
    while k < 3:
        o = fill()
        k = k + 1
        continue
    if let y = o:
        return y[0] - 1
    return 1
`},
		{"final_none", "", `func step() -> Int uses alloc, mem:
    var o: []u8? = none
    var k: Int = 0
    while k < 3:
        o = fill()
        o = none
        k = k + 1
    if let y = o:
        return 1
    return 0
`},
		{"throw_exit", `enum Err:
    case failed
`, `func work() -> Int throws Err uses alloc, mem:
    var o: []u8? = none
    o = fill()
    throw Err.failed
func step() -> Int uses alloc, mem:
    return catch work():
    case Err.failed:
        0
`},
		{"block_fallthrough", "", `func step() -> Int uses alloc, mem:
    if true:
        var o: []u8? = none
        var k: Int = 0
        while k < 3:
            o = fill()
            k = k + 1
    return 0
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			source := test.prefix + deferExitFillV2 + test.work + `func main() -> Int uses alloc, mem:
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

func TestOptionalRootReassignmentFunctionFalloffRefusedV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, result, want string }{
		{"unproved_void_cleanup", "void", "release lifecycle unsupported: control flow"},
		{"scalar_missing_return", "Int", "function 'work' must end with return"},
	} {
		t.Run(test.name, func(t *testing.T) {
			buildDeferExitProbeV2(t, deferExitFillV2+`func work() -> `+test.result+` uses alloc, mem:
    var o: []u8? = none
    var k: Int = 0
    while k < 3:
        o = fill()
        k = k + 1
func main() -> Int uses alloc, mem:
    work()
    return 0
`, test.want)
		})
	}
}

func TestOptionalRootReassignmentSlotProofRefusesMutationV2(t *testing.T) {
	t.Parallel()
	for _, test := range []string{"non_none_entry", "missing_old_release", "wrong_payload_source"} {
		t.Run(test, func(t *testing.T) {
			file, err := frontend.ParseFile(
				[]byte(optionalReassignmentSourceV2("", 3)), "optional-slot.tetra",
			)
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			changed := false
			for f := range program.Funcs {
				fn := &program.Funcs[f]
				if fn.Name != "step" {
					continue
				}
				for i := range fn.Ops {
					op := &fn.Ops[i]
					_, empty, marked := plir.OptionalRootSlotOperationV2(*op)
					if !marked {
						continue
					}
					if test == "non_none_entry" && empty {
						op.Inputs[0] = "unproved_payload"
						changed = true
					} else if !empty && test == "wrong_payload_source" {
						op.Inputs[0] = "different_payload"
						changed = true
					} else if !empty && test == "missing_old_release" && i > 0 {
						fn.Ops[i-1].ReleaseUses = nil
						changed = true
					}
					if changed {
						break
					}
				}
			}
			if !changed {
				t.Fatal("optional slot operation was not exercised")
			}
			if err := plir.VerifyProgram(program); err == nil {
				t.Fatal("unproved optional slot mutation was accepted")
			}
		})
	}
}

func TestOptionalRootReassignmentStalePayloadRefusedV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, prefix, body string }{
		{"read_after_none", "", `    var o: []u8? = core.make_u8(2)
    if let y = o:
        o = none
        return y.len
`},
		{"saved_view_after_new_payload", "", `    var o: []u8? = core.make_u8(2)
    if let y = o:
        o = none
        o = core.make_u8(4)
        return y.len
`},
		{"rhs_mentions_root", `func replace(old: borrow []u8?) -> []u8 uses alloc, mem:
    return core.make_u8(8)
`, `    var o: []u8? = core.make_u8(1048576)
    if let y = o:
        o = replace(o)
        return y.len
`},
		{"reviewer_rhs_mentions_root", `func fill() -> []u8 uses alloc, mem:
    var x: []u8 = core.make_u8(1048576)
    x[0] = 7
    return x
func replace(old: borrow []u8?) -> []u8 uses alloc, mem:
    return core.make_u8(8)
`, `    var o: []u8? = fill()
    if let y = o:
        o = replace(o)
        return y[0] - 7
`},
		{"call_returns_argument", `func identity(old: borrow []u8?) -> borrow []u8? uses mem:
    return old
`, `    var o: []u8? = core.make_u8(1048576)
    if let y = o:
        o = identity(o)
        return y.len
`},
		{"field_of_root_rhs", `struct Holder:
    payload: []u8?
`, `    var box: Holder = Holder(payload: core.make_u8(1048576))
    if let y = box.payload:
        box = Holder(payload: box.payload)
        return y.len
`},
		{"field_target_iflet", `struct Holder:
    payload: []u8?
`, `    var box: Holder = Holder(payload: core.make_u8(1048576))
    if let y = box.payload:
        box.payload = none
        box.payload = core.make_u8(8)
        return y.len
`},
		{"field_target_match", `struct Holder:
    payload: []u8?
`, `    var box: Holder = Holder(payload: core.make_u8(1048576))
    match box.payload:
    case some(y):
        box.payload = none
        box.payload = core.make_u8(8)
        return y.len
    case none:
        return 0
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := test.prefix + `func main() -> Int uses alloc, mem:
` + test.body + `
    return 0
`
			want := "cannot use consumed value 'y.len'"
			if test.name == "reviewer_rhs_mentions_root" {
				want = "cannot use consumed value 'y'"
			}
			file, err := frontend.ParseFile([]byte(source), "optional-stale.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			_, err = semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("checker error = %v, want %q", err, want)
			}
			buildDeferExitProbeV2(t, source, want)
		})
	}
}

func TestOptionalRootFieldReplacementKeepsLoweringRefusalV2(t *testing.T) {
	t.Parallel()
	for _, rhs := range []string{"none", "core.make_u8(8)"} {
		t.Run(rhs, func(t *testing.T) {
			buildDeferExitProbeV2(t, `struct Holder:
    payload: []u8?
func main() -> Int uses alloc, mem:
    var box: Holder = Holder(payload: core.make_u8(1048576))
    box.payload = `+rhs+`
    return 0
`, "unsupported release lifecycle unsupported: aggregate transfer")
		})
	}
}

func TestOptionalRootReassignmentFreshPayloadV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, body string }{
		{"optional_root", `    var o: []u8? = fill()
    o = none
    o = fill()
    if let fresh = o:
        return fresh[0] - 1
    return 1
`},
		{"aggregate_root", `    var box: Box = Box(first: fill(), second: fill())
    box = Box(first: fill(), second: fill())
    return box.first[0] + box.second[0] - 2
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := `struct Box:
    first: []u8
    second: []u8
` + deferExitFillV2 + `func step() -> Int uses alloc, mem:
` + test.body + `func main() -> Int uses alloc, mem:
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

func TestOptionalRootReassignmentDefaultBoundaryV2(t *testing.T) {
	t.Parallel()
	for _, reset := range []string{"", "        o = none\n"} {
		dir := t.TempDir()
		input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "default")
		if err := os.WriteFile(input, []byte(optionalReassignmentSourceV2(reset, 3)), 0o644); err != nil {
			t.Fatal(err)
		}
		stats, err := compiler.BuildFileWithStatsOpt(
			input, output, "linux-x64", compiler.BuildOptions{Jobs: 1},
		)
		if err != nil {
			t.Fatalf("default build: %v", err)
		}
		if stats.MemoryRuntimeSelection == nil || stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
			t.Fatalf("default selection = %+v, want v2", stats.MemoryRuntimeSelection)
		}
		runIsolatedNativeRSSV1(t, t.Name(), output, 1600000, 64*1024)
		legacyPath := filepath.Join(dir, "legacy")
		_, err = compiler.BuildFileWithStatsOpt(
			input, legacyPath, "linux-x64",
			compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy},
		)
		if err != nil {
			t.Fatalf("legacy build: %v", err)
		}
		runIsolatedNativeRSSV1(t, t.Name()+"/legacy", legacyPath, 1600000, 64*1024)
	}
}

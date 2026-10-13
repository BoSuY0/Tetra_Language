package memory_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

// An owner consumed on one path into a join and kept on the other is released
// on the keeping path's edge into the join. Each program below runs that
// keeping path 1500 times with a fresh 1 MiB owner, so a missing release would
// hold 1500 MiB at once. The control program holds exactly that much live and
// is killed by the 1.6 GB cap, which is what makes the cap a leak detector.
const conditionalConsumeJoinPreludeV1 = `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func sink(xs: consume []u8) -> Int uses mem:
    return 0
`

// conditionalConsumeJoinStillRefusedV1 is the source refusal a shape keeps
// when no release can be placed on the path that holds the owner.
const conditionalConsumeJoinStillRefusedV1 = "is not released on every path"

func TestConditionalConsumeJoinReleasesTheKeepingPathNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	t.Run("control_holds_1500_MiB", func(t *testing.T) {
		binaryPath, err := buildBlockLocalSource(t, "hold", conditionalConsumeJoinPreludeV1+`
func hold(n: Int) -> Int uses alloc, mem:
    var xs: []u8 = fill()
    xs[0] = 1
    var r: Int = 0
    if n > 0:
        r = hold(n - 1)
    let v: u8 = xs[0]
    drop(xs)
    return r
func main() -> Int uses alloc, mem:
    return hold(1500)
`)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		if err := runUnderAddressSpaceCapV1(binaryPath, 1600000); err == nil {
			t.Fatal("1500 MiB held at once fit under the 1.6 GB cap, " +
				"so the cap cannot expose a leak")
		}
		if err := runUnderAddressSpaceCapV1(binaryPath, 4000000); err != nil {
			t.Fatalf("the control failed under a 4 GB cap too, "+
				"so its failure proves nothing: %v", err)
		}
	})
	for _, test := range []struct {
		name, source string
	}{
		{name: "L16_if_without_else", source: conditionalConsumeJoinPreludeV1 + `
func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = sink(xs)
    return r
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 3000:
        bad = bad + step(i % 2 == 0)
        i = i + 1
    return bad
`},
		{name: "L38_loop_body", source: conditionalConsumeJoinPreludeV1 + `
func step() -> Int uses alloc, mem:
    var k: Int = 0
    while k < 4:
        let xs: []u8 = fill()
        if k % 2 == 0:
            let r: Int = sink(xs)
        k = k + 1
    return 0
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 750:
        bad = bad + step()
        i = i + 1
    return bad
`},
		{name: "if_else_keeps_on_then", source: conditionalConsumeJoinPreludeV1 + `
func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = 0
    else:
        r = sink(xs)
    return r
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 3000:
        bad = bad + step(i % 2 == 0)
        i = i + 1
    return bad
`},
		{name: "struct_owner_if_without_else", source: `struct Pair:
    a: []u8
    n: Int
` + conditionalConsumeJoinPreludeV1 + `
func sinkp(p: consume Pair) -> Int uses mem:
    return 0
func step(flag: Bool) -> Int uses alloc, mem:
    let p: Pair = Pair(a: fill(), n: 3)
    var r: Int = 0
    if flag:
        r = sinkp(p)
    return r
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 3000:
        bad = bad + step(i % 2 == 0)
        i = i + 1
    return bad
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, test.name, test.source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			if runErr := runUnderAddressSpaceCapV1(binaryPath, 1600000); runErr != nil {
				t.Fatalf("1500 keeping-path iterations of 1 MiB under a 1.6 GB cap: %v", runErr)
			}
		})
	}
}

// The release on the keeping edge retires the owner on every path, so a read
// after the join is still refused. Every shape below keeps a positioned source
// refusal rather than fail later in lowering or at link time:
//   - An if whose condition lowering folds at compile time emits no arm
//     cleanup, so no release is placed on its arms.
//   - An Island owner is released through the closed Island source path,
//     whose link check rejects an arm release (a1-compiler-15).
//   - An owner consumed at a second site is beyond lowering's owner token,
//     which resolves one consume site; this holds whether the walk reaches
//     the other site before the join or after it, and for two catch arms.
//   - A guarded catch arm can fail into the next arm test, so a catch with
//     one places no release on its success edge.
func TestConditionalConsumeJoinKeepsItsNativeRefusals(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const catchPrelude = `enum Err:
    case failed
` + conditionalConsumeJoinPreludeV1
	const islandMain = `func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 6:
        if step(index % 2 == 0) != 0:
            return 1
        index = index + 1
    return 0
`
	for _, test := range []struct{ name, source, want string }{
		{"read_after_conditional_consume", conditionalConsumeJoinPreludeV1 +
			`func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = sink(xs)
    let v: u8 = xs[0]
    return r
func main() -> Int uses alloc, mem:
    return step(true)
`, "is used after release"},
		{"read_after_catch_consume", catchPrelude + `func fail(flag: Bool) -> Int throws Err:
    if flag:
        throw Err.failed
    return 0
func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    let r: Int = catch fail(flag):
    case Err.failed:
        sink(xs)
    let v: u8 = xs[0]
    return r
func main() -> Int uses alloc, mem:
    return step(true)
`, "is used after release"},
		{"compile_time_condition", conditionalConsumeJoinPreludeV1 +
			`func step() -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if core.surface_inspector_enabled():
        r = sink(xs)
    return r
func main() -> Int uses alloc, mem:
    return step()
`, ":8:5: owned allocation 'xs' " + conditionalConsumeJoinStillRefusedV1},
		{"island_owner", `func take(value: consume island) -> Int:
    return 0
func step(flag: Bool) -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(1500000000)
        var r: Int = 0
        if flag:
            r = take(owner)
        return r
` + islandMain, ":8:9: owned allocation 'owner' " + conditionalConsumeJoinStillRefusedV1},
		{"second_consume_before_join", conditionalConsumeJoinPreludeV1 +
			`func step(flag: Bool, g: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = sink(xs)
    else:
        if g:
            r = sink(xs)
    return r
func main() -> Int uses alloc, mem:
    return step(true, false)
`, ":8:5: owned allocation 'xs' " + conditionalConsumeJoinStillRefusedV1},
		{"second_consume_after_join", conditionalConsumeJoinPreludeV1 +
			`func step(flag: Bool, g: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        if g:
            r = sink(xs)
    else:
        r = sink(xs)
    return r
func main() -> Int uses alloc, mem:
    return step(true, false)
`, ":8:5: owned allocation 'xs' " + conditionalConsumeJoinStillRefusedV1},
		{"returning_consume_then_conditional_consume", conditionalConsumeJoinPreludeV1 +
			`func step(a: Bool, b: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    if a:
        return sink(xs)
    var r: Int = 0
    if b:
        r = sink(xs)
    return r
func main() -> Int uses alloc, mem:
    return step(false, true)
`, ":10:5: owned allocation 'xs' " + conditionalConsumeJoinStillRefusedV1},
		{"two_catch_arms_consume", `enum Err:
    case failed
    case other
` + conditionalConsumeJoinPreludeV1 + `func fail(flag: Bool) -> Int throws Err:
    if flag:
        throw Err.failed
    return 0
func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return catch fail(flag):
    case Err.failed:
        sink(xs)
    case Err.other:
        sink(xs)
func main() -> Int uses alloc, mem:
    return step(true)
`, ":14:12: owned allocation 'xs' " + conditionalConsumeJoinStillRefusedV1},
		{"guarded_catch_arm", catchPrelude + `func fail(flag: Bool) -> Int throws Err:
    if flag:
        throw Err.failed
    return 0
func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return catch fail(flag):
    case Err.failed if (flag):
        sink(xs)
    case _:
        0
func main() -> Int uses alloc, mem:
    return step(true)
`, ":13:12: owned allocation 'xs' " + conditionalConsumeJoinStillRefusedV1},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, test.name, test.source)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("build error = %v, want the source refusal %q", err, test.want)
			}
			for _, late := range []string{
				"lower:", "closed Island source", "cannot resolve physical owner token",
			} {
				if strings.Contains(err.Error(), late) {
					t.Fatalf("build error = %v, want the source refusal %q, not %q",
						err, test.want, late)
				}
			}
		})
	}
}

// conditionalConsumeCatchPreludeV1 declares a callee that returns for mode 0
// and throws a distinct error for modes 1 and 2.
const conditionalConsumeCatchPreludeV1 = `enum Err:
    case failed
    case other
` + conditionalConsumeJoinPreludeV1 + `func fail(mode: Int) -> Int throws Err:
    if mode == 1:
        throw Err.failed
    if mode == 2:
        throw Err.other
    return 0
`

// conditionalConsumeCatchLoopV1 calls step(i % modes) n times.
func conditionalConsumeCatchLoopV1(n, modes int) string {
	return fmt.Sprintf(`func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < %d:
        bad = bad + step(i %% %d)
        i = i + 1
    return bad
`, n, modes)
}

// An owner a catch arm consumes is released on the catch success edge, and on
// the edge of any other arm that keeps it. Each program runs every keeping
// path at least 1500 times with a fresh 1 MiB owner, so a missing release
// would hold 1500 MiB at once and is killed by the 1.6 GB cap (see the
// control above); a release the consuming path also ran would free the same
// owner twice. The default lane keeps each source refusal (decision D-02a).
func TestConditionalConsumeJoinReleasesTheCatchSuccessEdgeNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, source, refusal string }{
		// L14: the call throws on every other call, so 1500 calls return
		// through the success edge holding the owner.
		{"L14_catch_arm_consumes", `enum Err:
    case failed
` + conditionalConsumeJoinPreludeV1 + `func fail(flag: Bool) -> Int throws Err:
    if flag:
        throw Err.failed
    return 0
func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return catch fail(flag):
    case Err.failed:
        sink(xs)
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 3000:
        bad = bad + step(i % 2 == 0)
        i = i + 1
    return bad
`, ":13:12:"},
		// c03: the call always throws, so the arm consumes on every path and
		// the success edge release never runs.
		{"c03_arm_consumes_on_every_path", conditionalConsumeCatchPreludeV1 +
			`func sinkdrop(xs: consume []u8) -> Int uses alloc, mem:
    drop(xs)
    return 0
func step(mode: Int) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return catch fail(1):
    case _:
        sinkdrop(xs)
` + conditionalConsumeCatchLoopV1(3000, 2), ":19:12:"},
		{"success_on_every_path", conditionalConsumeCatchPreludeV1 +
			`func step(mode: Int) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return catch fail(0):
    case _:
        sink(xs)
` + conditionalConsumeCatchLoopV1(1500, 2), ":16:12:"},
		{"owner_born_in_loop_body", conditionalConsumeCatchPreludeV1 +
			`func step(mode: Int) -> Int uses alloc, mem:
    var k: Int = 0
    var bad: Int = 0
    while k < 2:
        let xs: []u8 = fill()
        let r: Int = catch fail(k):
        case _:
            sink(xs)
        bad = bad + r
        k = k + 1
    return bad
` + conditionalConsumeCatchLoopV1(1500, 1), ":18:24:"},
		{"keeping_arm", conditionalConsumeCatchPreludeV1 +
			`func step(mode: Int) -> Int uses alloc, mem:
    var xs: []u8 = fill()
    xs[1] = 3
    let r: Int = catch fail(mode):
    case Err.failed:
        sink(xs)
    case Err.other:
        xs.len - 1048576
    return r
` + conditionalConsumeCatchLoopV1(4500, 3), ":17:18:"},
		// Modes 0 (success edge) and 3 (if skipped) each keep the owner on
		// 1500 of the 6000 calls.
		{"catch_in_if_arm", conditionalConsumeCatchPreludeV1 +
			`func step(mode: Int) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if mode != 3:
        r = catch fail(mode):
        case _:
            sink(xs)
    return r
` + conditionalConsumeCatchLoopV1(6000, 4), ":17:5:"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildDefaultLaneSourceV1(t, test.name, test.source)
			want := test.name + ".tetra" + test.refusal + " owned allocation 'xs' " +
				conditionalConsumeJoinStillRefusedV1 + " (step)"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("default build error = %v, want the source refusal %q", err, want)
			}
			binaryPath, err := buildBlockLocalSource(t, test.name, test.source)
			if err != nil {
				t.Fatalf("explicit --memory-runtime-v2 build: %v", err)
			}
			if err := runUnderAddressSpaceCapV1(binaryPath, 1600000); err != nil {
				t.Fatalf("keeping paths of 1 MiB under a 1.6 GB cap: %v", err)
			}
		})
	}
}

// Decision D-02a: the join release belongs to the explicit --memory-runtime-v2
// lane only. The default lane sends these programs through the auto memory
// runtime route, which checks them with the canonical release rules as well,
// and each one keeps the source refusal it had before the join release
// existed, at the same position. The L15 control shows that the default lane
// does take that canonical route for this program family: its keeping path
// releases 1500 owners of 1 MiB under the 1.6 GB cap, which the legacy lane
// cannot.
func TestConditionalConsumeJoinIsExplicitV2OnlyNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const loop = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 3000:
        bad = bad + step(i % 2 == 0)
        i = i + 1
    return bad
`
	t.Run("L15_default_lane_control", func(t *testing.T) {
		source := conditionalConsumeJoinPreludeV1 + `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    if flag:
        return sink(xs)
    return 0
` + loop
		legacyPath, err := buildConditionalConsumeJoinSourceV1(t, "L15_legacy", source,
			compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
		if err != nil {
			t.Fatalf("legacy build: %v", err)
		}
		if err := runUnderAddressSpaceCapV1(legacyPath, 1600000); err == nil {
			t.Fatal("the legacy lane ran L15 under the 1.6 GB cap, " +
				"so the cap cannot tell the default lane's route apart")
		}
		defaultPath, err := buildDefaultLaneSourceV1(t, "L15_default", source)
		if err != nil {
			t.Fatalf("default build: %v", err)
		}
		if err := runUnderAddressSpaceCapV1(defaultPath, 1600000); err != nil {
			t.Fatalf("default lane L15 under the 1.6 GB cap: %v", err)
		}
	})
	explicitV2 := compiler.BuildOptions{
		Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeV2, MemoryRuntimeV2: true,
	}
	for _, test := range []struct{ name, source, refusal string }{
		{"L16_if_without_else", conditionalConsumeJoinPreludeV1 +
			`func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = sink(xs)
    return r
` + loop, ":8:5: owned allocation 'xs' " + conditionalConsumeJoinStillRefusedV1 + " (step)"},
		{"L38_loop_body", conditionalConsumeJoinPreludeV1 +
			`func step(flag: Bool) -> Int uses alloc, mem:
    var k: Int = 0
    while k < 4:
        let xs: []u8 = fill()
        if k % 2 == 0:
            let r: Int = sink(xs)
        k = k + 1
    return 0
` + strings.Replace(loop, "3000", "750", 1),
			":8:24: owned allocation 'xs' " + conditionalConsumeJoinStillRefusedV1 + " (step)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildDefaultLaneSourceV1(t, test.name, test.source)
			if want := test.name + ".tetra" + test.refusal; err == nil ||
				!strings.Contains(err.Error(), want) {
				t.Fatalf("default build error = %v, want the source refusal %q", err, want)
			}
			binaryPath, err := buildConditionalConsumeJoinSourceV1(
				t, test.name, test.source, explicitV2)
			if err != nil {
				t.Fatalf("explicit --memory-runtime-v2 build: %v", err)
			}
			if err := runUnderAddressSpaceCapV1(binaryPath, 1600000); err != nil {
				t.Fatalf("1500 keeping-path iterations of 1 MiB under a 1.6 GB cap: %v", err)
			}
		})
	}
}

// buildConditionalConsumeJoinSourceV1 compiles one program with opt and
// returns the binary path, or the build error.
func buildConditionalConsumeJoinSourceV1(
	t *testing.T, name, source string, opt compiler.BuildOptions,
) (string, error) {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, name+".tetra")
	binaryPath := filepath.Join(dir, name)
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(sourcePath, binaryPath, "linux-x64", opt)
	return binaryPath, err
}

// runUnderAddressSpaceCapV1 runs binaryPath with its address space capped at
// capKiB and reports a non-zero exit or a signal as an error with its output.
func runUnderAddressSpaceCapV1(binaryPath string, capKiB int) error {
	capped := exec.Command("sh", "-c", `ulimit -v "$1"; exec "$0"`, binaryPath,
		strconv.Itoa(capKiB))
	if output, err := capped.CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, output)
	}
	return nil
}

// The PLIR shape of the release: one owned_value cleanup action on the
// keeping arm's edge into the join, with the CFG the verifier accepts.
const conditionalConsumeJoinPLIRPreludeV1 = `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(16)
func sink(xs: consume []u8) -> Int uses mem:
    return 0
`

// conditionalConsumeJoinLaneV1 is the check option set of one PLIR case.
type conditionalConsumeJoinLaneV1 struct{ canonical, explicit bool }

var (
	// conditionalConsumeJoinExplicitV2 is a build that explicitly selected
	// --memory-runtime-v2, the only lane that admits the join release.
	conditionalConsumeJoinExplicitV2 = conditionalConsumeJoinLaneV1{canonical: true, explicit: true}
	// conditionalConsumeJoinAutoRoute is the default lane's auto memory-runtime
	// route: canonical release rules without an explicit V2 choice.
	conditionalConsumeJoinAutoRoute = conditionalConsumeJoinLaneV1{canonical: true}
	conditionalConsumeJoinLegacy    = conditionalConsumeJoinLaneV1{}
)

func conditionalConsumeJoinPLIRV1(
	t *testing.T, body string, lane conditionalConsumeJoinLaneV1,
) (*plir.Program, plir.Function) {
	t.Helper()
	return conditionalConsumeJoinPLIRSourceV1(t, conditionalConsumeJoinPLIRPreludeV1+body, lane)
}

// conditionalConsumeJoinPLIRSourceV1 checks declarations followed by a main
// that calls step(true) and returns the PLIR function step.
func conditionalConsumeJoinPLIRSourceV1(
	t *testing.T, declarations string, lane conditionalConsumeJoinLaneV1,
) (*plir.Program, plir.Function) {
	t.Helper()
	source := declarations + `
func main() -> Int uses alloc, mem:
    return step(true)
`
	file, err := frontend.ParseFile([]byte(source), "conditional-consume-join.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: lane.canonical,
		ExplicitMemoryRuntimeV2: lane.explicit,
	})
	if err != nil {
		t.Fatal(err)
	}
	prog, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	for _, fn := range prog.Funcs {
		if fn.Name == "step" {
			return prog, fn
		}
	}
	t.Fatal("no PLIR function step")
	return nil, plir.Function{}
}

// conditionalConsumeJoinReleasesV1 returns the cleanup actions of fn that
// release on an if edge, keyed by their edge name.
func conditionalConsumeJoinReleasesV1(fn plir.Function) map[string]plir.CleanupAction {
	out := map[string]plir.CleanupAction{}
	for _, action := range fn.CleanupPlan {
		edge, _, found := strings.Cut(action.Source, "@")
		if found && (edge == "if_then" || edge == "if_else") {
			out[edge] = action
		}
	}
	return out
}

func conditionalConsumeJoinBlockV1(t *testing.T, fn plir.Function, id string) plir.BasicBlock {
	t.Helper()
	for _, block := range fn.Blocks {
		if block.ID == id {
			return block
		}
	}
	t.Fatalf("no block %q in %s", id, fn.Name)
	return plir.BasicBlock{}
}

func conditionalConsumeJoinBindingV1(t *testing.T, fn plir.Function, value string) string {
	t.Helper()
	for _, binding := range fn.ReleaseBindings {
		if binding.ValueID == value {
			return binding.ID
		}
	}
	t.Fatalf("%s has no release binding for %q", fn.Name, value)
	return ""
}

func conditionalConsumeJoinHasEdgeV1(edges []string, want string) bool {
	for _, edge := range edges {
		if edge == want {
			return true
		}
	}
	return false
}

func TestConditionalConsumeJoinPLIRReleasesTheBypassEdgeV1(t *testing.T) {
	prog, fn := conditionalConsumeJoinPLIRV1(t, `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = sink(xs)
    return r
`, conditionalConsumeJoinExplicitV2)
	if err := plir.VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	releases := conditionalConsumeJoinReleasesV1(fn)
	action, found := releases["if_else"]
	if len(releases) != 1 || !found {
		t.Fatalf("join releases = %#v, want one if_else release", releases)
	}
	xs := conditionalConsumeJoinBindingV1(t, fn, "local:xs")
	if action.ReleaseBindingID != xs || action.OwnerPath != "xs" ||
		action.Kind != "owned_value" || action.AfterOp != "" {
		t.Fatalf("if_else release = %#v, want the entry of a block releasing %s", action, xs)
	}
	split := conditionalConsumeJoinBlockV1(t, fn, action.Block)
	if split.Kind != "if_else" || len(split.Ops) != 0 || len(split.Preds) != 1 ||
		len(split.Succs) != 1 {
		t.Fatalf("release block = %#v, want an empty else block on the bypass edge", split)
	}
	join := conditionalConsumeJoinBlockV1(t, fn, split.Succs[0])
	cond := conditionalConsumeJoinBlockV1(t, fn, split.Preds[0])
	if join.Kind != "if_join" || conditionalConsumeJoinHasEdgeV1(join.Preds, cond.ID) ||
		conditionalConsumeJoinHasEdgeV1(cond.Succs, join.ID) {
		t.Fatalf("bypass edge %s -> %s was not split: %#v %#v", cond.ID, join.ID, cond, join)
	}
}

func TestConditionalConsumeJoinPLIRReleasesTheKeepingArmV1(t *testing.T) {
	for _, test := range []struct {
		name, body, edge string
	}{
		{"else_keeps", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = sink(xs)
    else:
        r = 2
    return r
`, "if_else"},
		{"then_keeps", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = 2
    else:
        r = sink(xs)
    return r
`, "if_then"},
	} {
		t.Run(test.name, func(t *testing.T) {
			prog, fn := conditionalConsumeJoinPLIRV1(t, test.body, conditionalConsumeJoinExplicitV2)
			if err := plir.VerifyProgram(prog); err != nil {
				t.Fatalf("VerifyProgram: %v", err)
			}
			releases := conditionalConsumeJoinReleasesV1(fn)
			action, found := releases[test.edge]
			if len(releases) != 1 || !found {
				t.Fatalf("join releases = %#v, want one %s release", releases, test.edge)
			}
			arm := conditionalConsumeJoinBlockV1(t, fn, action.Block)
			if arm.Kind != test.edge || len(arm.Ops) == 0 ||
				action.AfterOp != arm.Ops[len(arm.Ops)-1] {
				t.Fatalf("release point = %s after %q, want the end of the %s arm %#v",
					action.Block, action.AfterOp, test.edge, arm)
			}
		})
	}
}

func TestConditionalConsumeJoinPLIRNestedAndLoopShapesV1(t *testing.T) {
	for _, test := range []struct {
		name, body string
		releases   int
	}{
		{"loop_body", `func step(flag: Bool) -> Int uses alloc, mem:
    var k: Int = 0
    while k < 4:
        let xs: []u8 = fill()
        if k % 2 == 0:
            let r: Int = sink(xs)
        k = k + 1
    return 0
`, 1},
		{"nested", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        if r == 0:
            r = sink(xs)
    return r
`, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			prog, fn := conditionalConsumeJoinPLIRV1(t, test.body, conditionalConsumeJoinExplicitV2)
			if err := plir.VerifyProgram(prog); err != nil {
				t.Fatalf("VerifyProgram: %v", err)
			}
			count := 0
			for _, action := range fn.CleanupPlan {
				if strings.HasPrefix(action.Source, "if_else@") {
					count++
				}
			}
			if count != test.releases {
				t.Fatalf("if_else releases = %d, want %d: %#v",
					count, test.releases, fn.CleanupPlan)
			}
		})
	}
}

// An owner consumed at a second site keeps its refusal, because lowering
// resolves the owner token of one consume site only. A site the walk has
// already passed stops the builder before it splits the inner bypass edge;
// one the walk reaches after the join makes the flush drop the release the
// inner join recorded.
func TestConditionalConsumeJoinPLIRDropsASecondConsumeSiteV1(t *testing.T) {
	for _, test := range []struct {
		name, body string
		// elses is the number of if_else blocks, or -1 to leave it unchecked.
		elses int
	}{
		{"before_join", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = sink(xs)
    else:
        if r == 0:
            r = sink(xs)
    return r
`, 1},
		{"after_join", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        if r == 0:
            r = sink(xs)
    else:
        r = sink(xs)
    return r
`, -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			prog, fn := conditionalConsumeJoinPLIRV1(t, test.body, conditionalConsumeJoinExplicitV2)
			err := plir.VerifyProgram(prog)
			if err == nil || !strings.Contains(err.Error(), conditionalConsumeJoinStillRefusedV1) {
				t.Fatalf("VerifyProgram = %v, want the not-released refusal", err)
			}
			if releases := conditionalConsumeJoinReleasesV1(fn); len(releases) != 0 {
				t.Fatalf("join releases = %#v, want none", releases)
			}
			elses := 0
			for _, block := range fn.Blocks {
				if block.Kind == "if_else" {
					elses++
				}
			}
			if test.elses >= 0 && elses != test.elses {
				t.Fatalf("if_else blocks = %d, want %d: %#v", elses, test.elses, fn.Blocks)
			}
		})
	}
}

// A drop is not a consume, the legacy lane and the auto memory-runtime route
// keep refusing the consume shape, an if whose condition lowering folds keeps
// its refusal, and so does a function with a closed conditional defer: none of
// them gains a join release or an else block.
func TestConditionalConsumeJoinPLIRKeepsItsRefusalsV1(t *testing.T) {
	for _, test := range []struct {
		name, body string
		lane       conditionalConsumeJoinLaneV1
	}{
		{"drop_on_one_arm", `func step(flag: Bool) -> Int uses alloc, mem:
    var xs: []u8 = fill()
    if flag:
        drop(xs)
    return 0
`, conditionalConsumeJoinExplicitV2},
		{"legacy_lane", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = sink(xs)
    return r
`, conditionalConsumeJoinLegacy},
		// Decision D-02a: the default lane's auto route checks with the
		// canonical release rules too, but only an explicit V2 choice admits
		// the join release.
		{"auto_route", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if flag:
        r = sink(xs)
    return r
`, conditionalConsumeJoinAutoRoute},
		{"compile_time_condition", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    var r: Int = 0
    if !core.surface_inspector_enabled():
        r = sink(xs)
    return r
`, conditionalConsumeJoinExplicitV2},
		// A closed conditional defer the walk reaches only after the join
		// would move cleanup onto split exits; no else block is split for it.
		{"conditional_defer_after_join", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    let ys: []u8 = fill()
    var r: Int = 0
    if flag:
        r = sink(xs)
    defer:
        if flag:
            drop(ys)
        else:
            drop(ys)
    return r
`, conditionalConsumeJoinExplicitV2},
	} {
		t.Run(test.name, func(t *testing.T) {
			prog, fn := conditionalConsumeJoinPLIRV1(t, test.body, test.lane)
			err := plir.VerifyProgram(prog)
			if err == nil || !strings.Contains(err.Error(), conditionalConsumeJoinStillRefusedV1) {
				t.Fatalf("VerifyProgram = %v, want the not-released refusal", err)
			}
			if releases := conditionalConsumeJoinReleasesV1(fn); len(releases) != 0 {
				t.Fatalf("join releases = %#v, want none", releases)
			}
			for _, block := range fn.Blocks {
				if block.Kind == "if_else" {
					t.Fatalf("if without else gained an else block %#v", block)
				}
			}
		})
	}
}

// conditionalConsumeCatchPLIRV1 checks one PLIR catch case: body follows the
// error enum, the shared prelude and a throwing callee.
func conditionalConsumeCatchPLIRV1(
	t *testing.T, body string, lane conditionalConsumeJoinLaneV1,
) (*plir.Program, plir.Function) {
	t.Helper()
	return conditionalConsumeJoinPLIRSourceV1(t, `enum Err:
    case failed
    case other
`+conditionalConsumeJoinPLIRPreludeV1+`func fail(flag: Bool) -> Int throws Err:
    if flag:
        throw Err.failed
    return 0
`+body, lane)
}

// conditionalConsumeCatchReleasesV1 returns the cleanup actions of fn that
// release on a catch edge, keyed by their edge name.
func conditionalConsumeCatchReleasesV1(fn plir.Function) map[string][]plir.CleanupAction {
	out := map[string][]plir.CleanupAction{}
	for _, action := range fn.CleanupPlan {
		edge, _, found := strings.Cut(action.Source, "@")
		if found && (edge == "catch_success" || edge == "catch_case") {
			out[edge] = append(out[edge], action)
		}
	}
	return out
}

func TestConditionalConsumeJoinPLIRReleasesTheCatchSuccessEdgeV1(t *testing.T) {
	prog, fn := conditionalConsumeCatchPLIRV1(t, `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return catch fail(flag):
    case _:
        sink(xs)
`, conditionalConsumeJoinExplicitV2)
	if err := plir.VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	releases := conditionalConsumeCatchReleasesV1(fn)
	if len(releases) != 1 || len(releases["catch_success"]) != 1 {
		t.Fatalf("catch releases = %#v, want one catch_success release", releases)
	}
	action := releases["catch_success"][0]
	xs := conditionalConsumeJoinBindingV1(t, fn, "local:xs")
	if action.ReleaseBindingID != xs || action.OwnerPath != "xs" ||
		action.Kind != "owned_value" || action.AfterOp != "" {
		t.Fatalf("catch_success release = %#v, want the entry of a block releasing %s",
			action, xs)
	}
	split := conditionalConsumeJoinBlockV1(t, fn, action.Block)
	if split.Kind != "catch_success" || len(split.Ops) != 0 || len(split.Preds) != 1 ||
		len(split.Succs) != 1 {
		t.Fatalf("release block = %#v, want an empty block on the success edge", split)
	}
	join := conditionalConsumeJoinBlockV1(t, fn, split.Succs[0])
	call := conditionalConsumeJoinBlockV1(t, fn, split.Preds[0])
	if join.Kind != "catch_join" || action.Source != "catch_success@"+join.Source ||
		conditionalConsumeJoinHasEdgeV1(join.Preds, call.ID) ||
		conditionalConsumeJoinHasEdgeV1(call.Succs, join.ID) {
		t.Fatalf("success edge %s -> %s was not split: %#v %#v", call.ID, join.ID, call, join)
	}
	throws := false
	for _, succ := range call.Succs {
		throws = throws || conditionalConsumeJoinBlockV1(t, fn, succ).Kind == "catch_test"
	}
	if !throws {
		t.Fatalf("call block %#v lost its edge into the arm tests", call)
	}
}

func TestConditionalConsumeJoinPLIRReleasesTheKeepingCatchArmV1(t *testing.T) {
	prog, fn := conditionalConsumeCatchPLIRV1(t, `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return catch fail(flag):
    case Err.failed:
        sink(xs)
    case Err.other:
        xs.len
`, conditionalConsumeJoinExplicitV2)
	if err := plir.VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	releases := conditionalConsumeCatchReleasesV1(fn)
	if len(releases["catch_success"]) != 1 || len(releases["catch_case"]) != 1 {
		t.Fatalf("catch releases = %#v, want one success and one arm release", releases)
	}
	action := releases["catch_case"][0]
	arm := conditionalConsumeJoinBlockV1(t, fn, action.Block)
	last := ""
	if len(arm.Ops) != 0 {
		last = arm.Ops[len(arm.Ops)-1]
	}
	if arm.Kind != "catch_case" || action.Source != "catch_case@"+arm.Source ||
		action.AfterOp != last || action.OwnerPath != "xs" {
		t.Fatalf("arm release = %#v at %#v, want the end of the keeping arm", action, arm)
	}
}

// The catch release follows the if join's rules: the legacy lane and the auto
// memory-runtime route keep the refusal, and so does a catch with a guarded
// arm or with two arms that consume the owner. None of them gains a catch
// release or a split success edge.
func TestConditionalConsumeJoinPLIRKeepsItsCatchRefusalsV1(t *testing.T) {
	const consumeOne = `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return catch fail(flag):
    case _:
        sink(xs)
`
	for _, test := range []struct {
		name, body string
		lane       conditionalConsumeJoinLaneV1
	}{
		{"legacy_lane", consumeOne, conditionalConsumeJoinLegacy},
		{"auto_route", consumeOne, conditionalConsumeJoinAutoRoute},
		{"guarded_arm", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return catch fail(flag):
    case Err.failed if (flag):
        sink(xs)
    case _:
        0
`, conditionalConsumeJoinExplicitV2},
		{"two_consuming_arms", `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    return catch fail(flag):
    case Err.failed:
        sink(xs)
    case Err.other:
        sink(xs)
`, conditionalConsumeJoinExplicitV2},
	} {
		t.Run(test.name, func(t *testing.T) {
			prog, fn := conditionalConsumeCatchPLIRV1(t, test.body, test.lane)
			err := plir.VerifyProgram(prog)
			if err == nil || !strings.Contains(err.Error(), conditionalConsumeJoinStillRefusedV1) {
				t.Fatalf("VerifyProgram = %v, want the not-released refusal", err)
			}
			if releases := conditionalConsumeCatchReleasesV1(fn); len(releases) != 0 {
				t.Fatalf("catch releases = %#v, want none", releases)
			}
			for _, block := range fn.Blocks {
				if block.Kind == "catch_success" {
					t.Fatalf("catch gained a success block %#v", block)
				}
			}
		})
	}
}

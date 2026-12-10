package driver

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/lower"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/opt/optlevel"
)

func TestDynamicDispatchKeepsOnlyProvenDirectCalls(t *testing.T) {
	const source = `module dispatch

struct Counter:
    total: Int

struct Weighted:
    total: Int

protocol Writer:
    func write(self: inout Self, value: Int) -> Int

extension Counter:
    func write(self: inout Counter, value: Int) -> Int:
        self.total += value
        return self.total

extension Weighted:
    func write(self: inout Weighted, value: Int) -> Int:
        self.total += 2 * value
        return self.total

impl Counter: Writer
impl Weighted: Writer

var backing: [2]i32

func unknown(writer: dyn Writer, value: Int) -> Int:
    return writer.write(value)

func main() -> Int:
    unsafe:
        let counter = backing.ptr as *mut Counter
        let weighted = counter.offset(1usize) as *mut Weighted
        counter.write(Counter(total: 2))
        weighted.write(Weighted(total: 1))
        let direct = (counter as dyn Writer).write(3)
        let indirect = unknown(weighted as dyn Writer, 15)
        return direct + indirect + counter.read().total + 1
`
	file, err := ParseFile([]byte(source), "dispatch.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorld(&World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := Lower(checked)
	if err != nil {
		t.Fatal(err)
	}
	both := []string{"dispatch.Counter.write", "dispatch.Weighted.write"}
	checkDispatchTargets(t, program, program.MainName, both, both[:1])
	checkDispatchTargets(t, program, "dispatch.unknown", both, both)
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"dispatch.tetra": source})
	path := filepath.Join(root, "dispatch")
	opt := BuildOptions{Optimization: optlevel.O3}
	_, err = BuildFileWithStatsOpt(filepath.Join(root, "dispatch.tetra"), path, "linux-x64", opt)
	if err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, path); status != 42 || output != "" {
		t.Fatalf("dispatch exited %d: %s", status, output)
	}
}

func TestDynamicDispatchFollowsPrivateCallGraph(t *testing.T) {
	const source = `module methods

struct Counter:
    total: Int

struct Weighted:
    total: Int

pub protocol Writer:
    func write(self: inout Self, value: Int) -> Int

extension Counter:
    func write(self: inout Counter, value: Int) -> Int:
        self.total += value
        return self.total

extension Weighted:
    func write(self: inout Weighted, value: Int) -> Int:
        self.total += 2 * value
        return self.total

impl Counter: Writer
impl Weighted: Writer

var backing: [2]i32

func dispatch(writer: dyn Writer, value: Int) -> Int:
    return writer.write(value)

func forward(writer: dyn Writer, value: Int, depth: Int) -> Int:
    if depth > 0:
        return forward(writer, value, depth - 1)
    return dispatch(writer, value)

pub func boundary(writer: dyn Writer, value: Int) -> Int:
    return writer.write(value)

func callback(writer: dyn Writer, value: Int) -> Int:
    return writer.write(value)

func main() -> Int:
    unsafe:
        let counter = backing.ptr as *mut Counter
        let weighted = counter.offset(1usize) as *mut Weighted
        counter.write(Counter(total: 2))
        weighted.write(Weighted(total: 6))
        let first = forward(FIRST as dyn Writer, 3, 2)
        let second = forward(SECOND as dyn Writer, 4, 2)
        let direct = callback(counter as dyn Writer, 1)
        let invoke: fn(dyn Writer, Int) -> Int = callback
        let indirect = invoke(weighted as dyn Writer, 2)
        return first + second + direct + indirect + boundary(weighted as dyn Writer, 2)
`
	const target = "linux-x64"
	options := BuildOptions{Optimization: optlevel.O3}
	opt := lowerOptionsForBuild(target, options)
	var previous *lower.ProgramResult
	root := t.TempDir()
	session := NewIncrementalBuildSession()
	counter, weighted := "methods.Counter.write", "methods.Weighted.write"
	both := []string{counter, weighted}
	for _, tc := range []struct {
		name, first, second string
		targets             []string
		status              int
	}{
		{"one target", "counter", "counter", []string{counter}, 48},
		{"two targets", "counter", "weighted", both, 65},
		{"new target", "weighted", "weighted", []string{weighted}, 87},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.NewReplacer("FIRST", tc.first, "SECOND", tc.second).Replace(source)
			file, err := ParseFile([]byte(src), "methods.tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := CheckWorld(&World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			})
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{
				AllocPlan: allocationPlanOptionsForTarget(target),
			})
			if err != nil {
				t.Fatal(err)
			}
			result, err := lower.LowerPlannedProgramIncrementalFunctions(
				checked, state.Plan, opt, previous, map[string]bool{"methods": true},
				map[string]bool{"methods.main": true},
			)
			if err != nil {
				t.Fatal(err)
			}
			if previous != nil && !result.DynamicDispatchChanged(previous, "methods.dispatch") {
				t.Fatal("unchanged callee source must record a changed dispatch proof")
			}
			previous = result
			for name, want := range map[string][]string{
				"methods.dispatch": tc.targets, "methods.boundary": both, "methods.callback": both,
			} {
				checkDispatchTargets(t, result.Program, name, both, want)
			}
			writeTestFiles(t, root, map[string]string{"methods.tetra": src})
			binary := filepath.Join(root, "methods")
			_, err = session.BuildFileWithStatsOpt(
				filepath.Join(root, "methods.tetra"), binary, target, options,
			)
			if err != nil {
				t.Fatal(err)
			}
			if output, status := runBinary(t, binary); status != tc.status || output != "" {
				t.Fatalf("dispatch exit = %d (%s), want %d", status, output, tc.status)
			}
		})
	}
}

func checkDispatchTargets(t *testing.T, p *ir.IRProgram, name string, methods, want []string) {
	t.Helper()
	for _, fn := range p.Funcs {
		if fn.Name != name {
			continue
		}
		var targets []string
		for _, in := range fn.Instrs {
			if in.Kind == ir.IRCall && slices.Contains(methods, in.Name) {
				targets = append(targets, in.Name)
			}
		}
		slices.Sort(targets)
		if !slices.Equal(targets, want) {
			t.Errorf("%s targets = %v, want %v", name, targets, want)
		}
		return
	}
	t.Errorf("missing %s", name)
}

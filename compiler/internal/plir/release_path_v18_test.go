package plir

import (
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const releasePathPreludeV18 = `struct Box:
    data: []u8
enum Tri:
    case bytes([]u8)
    case text(String)
    case boxed(Box)
func fill2() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(2048)
    bytes[0] = 9
    return bytes
func make(k: Int) -> Tri uses alloc, mem:
    if k == 1:
        return Tri.text("abc".copy())
    return Tri.boxed(Box(data: fill2()))
`

const releasePathMainV18 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 4:
        bad = bad + step(i)
        i = i + 1
    return bad
`

// releasePathStepsV18 are the step functions that match over a call result.
var releasePathStepsV18 = []struct{ name, step string }{
	{"returns in every arm", `func step(i: Int) -> Int uses alloc, mem:
    match make(1):
    case Tri.text(s):
        return s.len - 3
    case Tri.bytes(b):
        return 1
    case Tri.boxed(y):
        return 1
`},
	{"returns inside a loop", `func step(i: Int) -> Int uses alloc, mem:
    var k: Int = 0
    while k < 3:
        match make(1):
        case Tri.text(s):
            return s.len - 3
        case Tri.bytes(b):
            return 1
        case Tri.boxed(y):
            return 1
    return 1
`},
	{"nested in an arm of a lexical owner", `func step(i: Int) -> Int uses alloc, mem:
    let t: Tri = make(2)
    match t:
    case Tri.boxed(x):
        match make(1):
        case Tri.text(s):
            return s.len + x.data[0] - 12
        case Tri.bytes(b):
            return 1
        case Tri.boxed(y):
            return 1
    case Tri.text(s):
        return 1
    case Tri.bytes(b):
        return 1
`},
	{"conditional return then fall through", `func step(i: Int) -> Int uses alloc, mem:
    match make(1):
    case Tri.text(s):
        if s.len == 3:
            return 0
    case Tri.bytes(b):
        return 1
    case Tri.boxed(y):
        return 1
    return 1
`},
	{"every arm falls through", `func step(i: Int) -> Int uses alloc, mem:
    var r: Int = 0
    match make(1):
    case Tri.text(s):
        r = s.len - 3
    case Tri.bytes(b):
        r = 1
    case Tri.boxed(y):
        r = 1
    return r
`},
}

func releasePathStepV18(t *testing.T, step string) (*Program, int) {
	t.Helper()
	program, err := releasePathProgramV18(t, releasePathPreludeV18+step+releasePathMainV18)
	if err != nil {
		t.Fatal(err)
	}
	for index, fn := range program.Funcs {
		if fn.Name == "step" {
			return program, index
		}
	}
	t.Fatal("no step function")
	return nil, 0
}

func isMatchScrutineeCleanupV18(action CleanupAction) bool {
	return strings.HasPrefix(action.OwnerPath, "__match_value_")
}

// TestReleasePathV18MatchOverCallReleasesScrutinee admits each shape only
// because the hidden scrutinee local gets its own cleanup on every exit.
func TestReleasePathV18MatchOverCallReleasesScrutinee(t *testing.T) {
	for _, test := range releasePathStepsV18 {
		t.Run(test.name, func(t *testing.T) {
			program, index := releasePathStepV18(t, test.step)
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(program.Funcs[index].CleanupPlan, isMatchScrutineeCleanupV18) {
				t.Fatal("no cleanup releases the match scrutinee")
			}
		})
	}
}

// TestReleasePathV18DroppedScrutineeReleaseIsRefused keeps the verifier honest:
// with the emitted scrutinee releases removed, the birth leaks on some path.
func TestReleasePathV18DroppedScrutineeReleaseIsRefused(t *testing.T) {
	for _, test := range releasePathStepsV18 {
		t.Run(test.name, func(t *testing.T) {
			program, index := releasePathStepV18(t, test.step)
			fn := &program.Funcs[index]
			count := len(fn.CleanupPlan)
			fn.CleanupPlan = slices.DeleteFunc(fn.CleanupPlan, isMatchScrutineeCleanupV18)
			if len(fn.CleanupPlan) == count {
				t.Fatal("no scrutinee cleanup to drop")
			}
			err := VerifyProgram(program)
			if err == nil || !strings.Contains(err.Error(), "not released on every path") {
				t.Fatalf("got %v, want a release-path refusal", err)
			}
		})
	}
}

func releasePathProgramV18(t *testing.T, source string) (*Program, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "release-path-v18.tetra")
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
	return FromCheckedProgram(checked)
}

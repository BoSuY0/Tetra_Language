package plir_test

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	. "tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func TestAsyncSuspendPointBindsCallerAndAwaitedCallABIIdentities(t *testing.T) {
	checked := checkedProgram(t, `
async func worker(value: Int) -> Int
uses mem:
    return value

async func caller(value: Int) -> Int
uses mem:
    return await worker(value)

func main() -> Int:
    return 0
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	caller := findFunction(t, prog, "caller")
	var await *Operation
	for index := range caller.Ops {
		if caller.Ops[index].Kind == OpCall && caller.Ops[index].CallTarget == "worker" {
			await = &caller.Ops[index]
			break
		}
	}
	if await == nil || await.AsyncSuspendPoint == nil {
		t.Fatalf("missing PLIR async suspend point: %#v", caller.Ops)
	}
	point := await.AsyncSuspendPoint
	if point.Schema != AsyncSuspendPointSchemaV1 || point.FrameStoresMemoryBinding ||
		!point.ResumeReacquiresMemoryBinding ||
		point.MemoryProviderDigest == "" ||
		point.CallerLogicalCallABIDigest != caller.Summary.LogicalCallABIDigest ||
		point.AwaitedLogicalCallABIDigest != await.LogicalCallABIDigest {
		t.Fatalf("PLIR async suspend point = %#v", point)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	point.FrameStoresMemoryBinding = true
	if err := VerifyProgram(prog); err == nil || !strings.Contains(err.Error(), "async suspend") {
		t.Fatalf("forgeable PLIR async frame verifier error = %v", err)
	}
}

func TestAsyncOwnedCleanupFramesBindEveryAuthorityTransitionV1(t *testing.T) {
	for _, test := range []struct {
		name, source, function, target, role string
	}{
		{
			name: "adopt_owned_result",
			source: `
async func make_async() -> []u8 uses alloc, mem:
    return make_u8(2)
async func exercise() -> Int uses alloc, mem:
    let xs: []u8 = await make_async()
    return xs.len - 2
func main() -> Int:
    return 0
`,
			function: "exercise",
			target:   "make_async",
			role:     AsyncFrameBindingAdoptV1,
		},
		{
			name: "capture_live_owner",
			source: `
async func step() -> Int:
    return 0
async func work() -> Int uses alloc, mem:
    let xs: []u8 = make_u8(2)
    let n: Int = await step()
    return xs.len - 2 + n
func main() -> Int:
    return 0
`,
			function: "work",
			target:   "step",
			role:     AsyncFrameBindingCaptureV1,
		},
		{
			name: "transfer_consume_argument",
			source: `
async func sink(xs: consume []u8) -> Int uses alloc, mem:
    return xs.len - 2
async func exercise() -> Int uses alloc, mem:
    let xs: []u8 = make_u8(2)
    return await sink(xs)
func main() -> Int:
    return 0
`,
			function: "exercise",
			target:   "sink",
			role:     AsyncFrameBindingTransferV1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			prog, err := FromCheckedProgram(checkedCanonicalAsyncProgram(t, test.source))
			if err != nil {
				t.Fatalf("FromCheckedProgram: %v", err)
			}
			fn := findFunction(t, prog, test.function)
			var point *AsyncSuspendPointV1
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpCall && fn.Ops[index].CallTarget == test.target {
					point = fn.Ops[index].AsyncSuspendPoint
					break
				}
			}
			if point == nil || point.FrameLayoutDigest == "" ||
				point.TerminalPolicy != AsyncFrameTerminalPolicyV1 ||
				point.FrameStoresMemoryBinding || len(point.ReleaseBindings) == 0 {
				t.Fatalf("async cleanup frame = %#v", point)
			}
			found := false
			for _, binding := range point.ReleaseBindings {
				if binding.Role == test.role && len(binding.TokenValueIDs) != 0 &&
					(binding.TokenIsLiveState || len(binding.LiveStateValueIDs) != 0) {
					found = true
				}
			}
			if !found {
				t.Fatalf("async cleanup frame lacks role %q: %#v", test.role, point)
			}
			if err := VerifyProgram(prog); err != nil {
				t.Fatalf("VerifyProgram: %v", err)
			}
			point.FrameLayoutDigest = "async-frame:sha256:bad"
			if err := VerifyProgram(prog); err == nil ||
				!strings.Contains(err.Error(), "layout digest mismatch") {
				t.Fatalf("tampered frame error = %v", err)
			}
		})
	}
}

func checkedCanonicalAsyncProgram(
	t *testing.T,
	source string,
) *semantics.CheckedProgram {
	t.Helper()
	ast, err := frontend.Parse([]byte(source))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	file := &frontend.FileAST{
		Enums: ast.Enums, Structs: ast.Structs, Funcs: ast.Funcs,
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		Files:    []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{"": file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	return checked
}

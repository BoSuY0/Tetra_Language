package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const throwingOwnedErrorMultiSourceV14 = `enum Fault:
    case code(Int)
    case bytes([]u8)
    case halt
enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(mode: Int) -> []u8 throws Fault uses alloc, mem:
    if mode == 1:
        throw Fault.bytes(fill())
    return fill()
func step(mode: Int) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(mode))
    return 0
func main() -> Int uses alloc, mem:
    return catch step(1):
    case Fault.bytes(bytes):
        bytes.len - 64
    case Fault.code(code):
        code - 5
    case Fault.halt:
        9
`

type throwingOwnedErrorLoweredV14 struct {
	checked   *semantics.CheckedProgram
	summaries map[string]ownedThrowSummary
	program   *ir.IRProgram
}

func lowerThrowingOwnedErrorV14(t *testing.T, source string) (throwingOwnedErrorLoweredV14, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "throwing-owned-error-v14.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	options := Options{
		Target: "linux-x64", AllowIsolatedLegacyIslandLowering: true,
		PhysicalOwnerTokenABI: true, CanonicalReleaseLowering: true,
	}
	summaryOptions := options
	summaryOptions.OwnedAllocDropLowering = true
	returns := collectOwnedReturnSummaries(checked, summaryOptions)
	summaries := collectOwnedThrowSummaries(checked, summaryOptions, returns)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgram(checked, state.Plan, options)
	if err != nil {
		return throwingOwnedErrorLoweredV14{}, err
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
	return throwingOwnedErrorLoweredV14{
		checked: checked, summaries: summaries, program: result.Program,
	}, nil
}

func TestThrowingOwnedErrorMultiVariantCatchLowerV14(t *testing.T) {
	lowered, err := lowerThrowingOwnedErrorV14(t, throwingOwnedErrorMultiSourceV14)
	if err != nil {
		t.Fatal(err)
	}
	makeFn := findIRFuncByName(t, lowered.program.Funcs, "make")
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf("producer released a transferred result or error: %#v", makeFn.Instrs)
	}
	mainFn := findIRFuncByName(t, lowered.program.Funcs, "main")
	drops := []int{}
	for index, instr := range mainFn.Instrs {
		if instr.Kind == ir.IRDropOwned {
			drops = append(drops, index)
		}
	}
	// Three arms without a default arm give four cleanup sites.
	if len(drops) != 4 || countInstrKind(mainFn, ir.IRReleaseAllocation) != 4 {
		t.Fatalf("catch cleanup sites = %d, want 4", len(drops))
	}
	for _, index := range drops {
		if index < 5 || mainFn.Instrs[index-4].Kind != ir.IRConstI32 ||
			mainFn.Instrs[index-3].Kind != ir.IRCmpEqI32 ||
			mainFn.Instrs[index-2].Kind != ir.IRJmpIfZero {
			t.Fatalf("cleanup at %d is not guarded by the owned tag", index)
		}
	}
	var mainSource semantics.CheckedFunc
	for _, fn := range lowered.checked.Funcs {
		if fn.Name == "main" {
			mainSource = fn
		}
	}
	if err := validateThrowingOwnedErrorCatchIRV12(
		mainSource, lowered.checked, lowered.summaries, mainFn,
	); err != nil {
		t.Fatalf("proof rejected the lowered catch: %v", err)
	}
	for name, tamper := range map[string]func(*ir.IRFunc){
		"guard_ordinal": func(fn *ir.IRFunc) {
			fn.Instrs[drops[1]-4].Imm++
		},
		"guard_removed": func(fn *ir.IRFunc) {
			for offset := 5; offset >= 2; offset-- {
				fn.Instrs[drops[2]-offset] = ir.IRInstr{Kind: ir.IRConstI32}
			}
		},
		"token_substituted": func(fn *ir.IRFunc) {
			fn.Instrs[drops[3]].OwnerTokenLocal++
		},
	} {
		tampered := mainFn
		tampered.Instrs = append([]ir.IRInstr(nil), mainFn.Instrs...)
		tamper(&tampered)
		if err := validateThrowingOwnedErrorCatchIRV12(
			mainSource, lowered.checked, lowered.summaries, tampered,
		); err == nil {
			t.Fatalf("proof accepted the %s tamper", name)
		}
	}
}

func TestThrowingOwnedErrorMultiVariantRefusalsV14(t *testing.T) {
	for name, source := range map[string]string{
		"guarded_arm": strings.Replace(throwingOwnedErrorMultiSourceV14,
			"    case Fault.code(code):\n", "    case Fault.code(code) if code > 0:\n", 1) +
			"    case _:\n        0\n",
		"default_not_last": strings.Replace(throwingOwnedErrorMultiSourceV14,
			"    case Fault.halt:\n        9\n", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if name == "default_not_last" {
				source = strings.Replace(source, "    case Fault.bytes(bytes):\n",
					"    case _:\n        0\n    case Fault.bytes(bytes):\n", 1)
			}
			file, err := frontend.ParseFile([]byte(source), "refusal.tetra")
			if err != nil {
				t.Skipf("frontend rejects the shape first: %v", err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module,
				Files:       []*frontend.FileAST{file},
				ByModule:    map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				return
			}
			for _, fn := range checked.Funcs {
				if fn.Name != "main" {
					continue
				}
				for _, catch := range throwingOwnedErrorCatchExprsV14(fn.Decl.Body) {
					_, ordinal, _, _ := semantics.ThrowingOwnedErrorLayoutV12(
						catch.ErrorType, checked.Types,
					)
					if _, ok := throwingOwnedErrorCatchArmsV14(
						catch, ordinal, checked.Types,
					); ok {
						t.Fatal("catch arms were admitted")
					}
				}
			}
		})
	}
}

func throwingOwnedErrorCatchExprsV14(body []frontend.Stmt) []*frontend.CatchExpr {
	out := []*frontend.CatchExpr{}
	for _, stmt := range body {
		if ret, ok := stmt.(*frontend.ReturnStmt); ok {
			if catch, ok := ret.Value.(*frontend.CatchExpr); ok {
				out = append(out, catch)
			}
		}
	}
	return out
}

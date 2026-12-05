package memory_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/testkit"
	"tetra_language/compiler/internal/validation"
)

func TestIslandConsumedMixedInactiveFrameProofV2(t *testing.T) {
	t.Parallel()
	for _, heldFirst := range []bool{false, true} {
		for _, activeIndex := range []int{0, 3} {
			t.Run(fmt.Sprintf("held_first_%t/active_%d", heldFirst, activeIndex), func(t *testing.T) {
				cases := "    case unused0\n    case held(island)\n    case unused2\n"
				if heldFirst {
					cases = "    case held(island)\n    case unused0\n    case unused2\n"
				}
				values := []string{"Leaf.held(core.island_new(64))", "none", "missing", "outer"}
				if heldFirst {
					values[2] = "Leaf.unused2"
				}
				active := values[0]
				values[0], values[activeIndex] = values[activeIndex], active
				source := "enum Leaf:\n" + cases + "enum Envelope:\n    case missing\n    case wrap(Leaf?)\n" +
					"func take(value: consume Envelope?) -> Int:\n    return 0\n" +
					"func step() -> Int\nuses alloc, islands, mem:\n    unsafe:\n"
				for i, value := range values {
					if value == "outer" {
						value = "none"
					} else if value == "missing" {
						value = "Envelope.missing"
					} else {
						value = "Envelope.wrap(" + value + ")"
					}
					source += fmt.Sprintf("        let root%d: Envelope? = %s\n", i, value)
				}
				for i, name := range []string{"a", "b", "c", "d"} {
					source += fmt.Sprintf("        let %s: Int = take(root%d)\n", name, i)
				}
				source += ("        return a + b + c + d\nfunc main() -> Int\nuses a" +
					"lloc, islands, mem:\n    return step()\n")
				file, err := frontend.ParseFile([]byte(source), "mixed-inactive.tetra")
				if err != nil {
					t.Fatal(err)
				}
				checked, err := semantics.CheckWorldOpt(&module.World{
					EntryModule: file.Module, Files: []*frontend.FileAST{file},
					ByModule: map[string]*frontend.FileAST{file.Module: file},
				}, semantics.CheckOptions{
					RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true})
				if err != nil {
					t.Fatal(err)
				}
				for _, original := range checked.Funcs {
					if original.Name != "step" {
						continue
					}
					for _, mutation := range []struct {
						name string
						edit func(*semantics.CheckedFunc, *frontend.UnsafeStmt)
					}{
						{"source-policy", func(
							fn *semantics.CheckedFunc, _ *frontend.UnsafeStmt) {
							fn.ExplicitMemoryRuntimeV2 = false
						}},
						{"source-canonical-policy", func(
							fn *semantics.CheckedFunc, _ *frontend.UnsafeStmt) {
							fn.CanonicalAggregateReleaseV1 = false
						}},
						{"source-mutable-root", func(_ *semantics.CheckedFunc, body *frontend.UnsafeStmt) {
							body.Body[1].(*frontend.LetStmt).Mutable = true
						}},
						{"source-alias", func(_ *semantics.CheckedFunc, body *frontend.UnsafeStmt) {
							body.Body[1].(*frontend.LetStmt).Value = &frontend.IdentExpr{Name: "root0"}
						}},
						{"source-duplicate-root", func(_ *semantics.CheckedFunc, body *frontend.UnsafeStmt) {
							body.Body[1].(*frontend.LetStmt).Name = "root0"
						}},
						{"source-wrong-consume", func(_ *semantics.CheckedFunc, body *frontend.UnsafeStmt) {
							body.Body[7].(*frontend.
								LetStmt).Value.(*frontend.CallExpr).Args[0] = &frontend.IdentExpr{Name: "root0"}
						}},
						{"source-extra-statement", func(
							_ *semantics.CheckedFunc, body *frontend.UnsafeStmt) {
							body.Body = append(body.Body, body.Body[8])
						}},
						{"source-return", func(_ *semantics.CheckedFunc, body *frontend.UnsafeStmt) {
							body.Body[8].(*frontend.ReturnStmt).Value = body.Body[4].(*frontend.LetStmt).Value
						}},
					} {
						t.Run(mutation.name, func(t *testing.T) {
							fn := original
							decl := *fn.Decl
							fn.Decl = &decl
							body := *decl.Body[0].(*frontend.UnsafeStmt)
							decl.Body = []frontend.Stmt{&body}
							body.Body = append([]frontend.Stmt(nil), body.Body...)
							for i := 0; i < 8; i++ {
								let := *body.Body[i].(*frontend.LetStmt)
								body.Body[i] = &let
								if i >= 4 {
									call := *let.Value.(*frontend.CallExpr)
									call.Args = append([]frontend.Expr(nil), call.Args...)
									let.Value = &call
								}
							}
							ret := *body.Body[8].(*frontend.ReturnStmt)
							body.Body[8] = &ret
							call := body.Body[4].(*frontend.LetStmt).Value.(*frontend.CallExpr)
							rootDescriptor := checked.FuncSigs["take"].ParamReleaseDescriptors[0].DescriptorID
							if _, ok := semantics.CheckedIslandMixedConsumedFrameV2(
								fn, call, "root0", "Envelope?", rootDescriptor, checked.Types, checked.FuncSigs); !ok {
								t.Fatal("genuine copied source frame was refused")
							}
							mutation.edit(&fn, &body)
							if _, ok := semantics.CheckedIslandMixedConsumedFrameV2(
								fn, call, "root0", "Envelope?", rootDescriptor, checked.Types, checked.FuncSigs); ok {
								t.Fatal("mixed frame source mutation was admitted")
							}
							if _, ok := semantics.CheckedIslandMixedConsumedFrameV2(original, original.
								Decl.Body[0].(*frontend.
								UnsafeStmt).Body[4].(*frontend.LetStmt).Value.(*frontend.
								CallExpr), "root0", "Envelope?", rootDescriptor, checked.Types, checked.FuncSigs); !ok {
								t.Fatal("source mutation changed the genuine frame")
							}
						})
					}
				}
				state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
				if err != nil {
					t.Fatal(err)
				}
				if len(state.Plan.GuardedConsumeSourcesV2) != 4 {
					t.Fatalf("caller rows = %d, want four", len(state.Plan.GuardedConsumeSourcesV2))
				}
				for _, fn := range state.PLIR.Funcs {
					if fn.Name == "step" && len(fn.ReleaseBindings) != 1 {
						t.Fatalf("inactive roots acquired bindings: %+v", fn.ReleaseBindings)
					}
				}
				result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
					Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
					AllowIsolatedLegacyIslandLowering: true,
				})
				if err != nil {
					t.Fatal(err)
				}
				if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
					t.Fatal(err)
				}
				if err := validation.ValidateAllocationLowering(state.Plan, result.Program); err != nil {
					t.Fatal(err)
				}
				for _, mutation := range []struct {
					name string
					edit func(*ir.IRProgram)
				}{
					{"callee-policy", func(p *ir.IRProgram) {
						for i := range p.Funcs {
							if p.Funcs[i].Name == "take" {
								p.Funcs[i].ExplicitMemoryRuntimeV2 = false
							}
						}
					}},
					{"last-guard-slot", func(p *ir.IRProgram) {
						for i := range p.Funcs {
							if p.Funcs[i].Name == "take" {
								p.Funcs[i].OwnedParams[0].Guards[3].Slot++
							}
						}
					}},
					{"inactive-root-load", func(p *ir.IRProgram) {
						for i := range p.Funcs {
							fn := &p.Funcs[i]
							if fn.Name != "step" {
								continue
							}
							ordinal := 0
							for j := range fn.Instrs {
								instr := fn.Instrs[j]
								if instr.Kind != ir.IRCall || instr.Name != "take" {
									continue
								}
								if ordinal != activeIndex {
									at := instr.GuardedConsumeTransportV2.SourceLoadIndex
									if at < 0 || at >= len(fn.Instrs) || fn.Instrs[at].Kind != ir.IRLoadLocal {
										t.Fatal("inactive call has no checked root load")
									}
									fn.Instrs[at].Local++
									return
								}
								ordinal++
							}
						}
						t.Fatal("no checked root load")
					}},
				} {
					t.Run(mutation.name, func(t *testing.T) {
						bad := cloneIslandGuardChainProgramV2(result.Program)
						mutation.edit(bad)
						if err := validation.ValidateAllocationLowering(state.Plan, bad); err == nil {
							t.Fatal("mixed inactive frame physical mutation was admitted")
						}
					})
				}
				for _, mutation := range []struct {
					name string
					edit func(*allocplan.Plan)
				}{
					{"inactive-source-root",
						func(p *allocplan.Plan) { p.GuardedConsumeSourcesV2[1].SourceRootName = "root-forged" }},
					{"missing-inactive-source",
						func(p *allocplan.Plan) { p.GuardedConsumeSourcesV2 = p.GuardedConsumeSourcesV2[:1] }},
				} {
					t.Run(mutation.name, func(t *testing.T) {
						bad := allocplan.ClonePlan(state.Plan)
						mutation.edit(bad)
						if err := validation.ValidateAllocationLowering(bad, result.Program); err == nil {
							t.Fatal("mixed inactive frame source mutation was admitted")
						}
					})
				}
			})
		}
	}
}

func TestIslandConsumedGuardChainLifetimeV2(t *testing.T) {
	t.Parallel()
	inner := "enum Inner:\n    case empty\n    case held(island)\n"
	four := "enum Inner:\n    case unused0\n    case unused1\n    case held(island)\n" +
		"enum Outer:\n    case nothing\n    case wrap(Inner?)\n"
	heap := "enum Inner:\n    case empty\n    case held(island, []u8)\n"
	for _, tc := range []struct{ name, declarations, root, value string }{
		{"plain-active", inner, "Inner", "Inner.held(core.island_new(64))"},
		{"plain-empty", inner, "Inner", "Inner.empty"},
		{"optional-active", "", "island?", "core.island_new(64)"},
		{"optional-empty", "", "island?", "none"},
		{"nested-active", inner + "enum Outer:\n    case nothing\n    case wrap(Inner)\n",
			"Outer", "Outer.wrap(Inner.held(core.island_new(64)))"},
		{"nested-inner-empty", inner + "enum Outer:\n    case nothing\n    case wrap(Inner)\n",
			"Outer", "Outer.wrap(Inner.empty)"},
		{"nested-outer-empty", inner + "enum Outer:\n    case nothing\n    case wrap(Inner)\n",
			"Outer", "Outer.nothing"},
		{"four-active", four, "Outer?", "Outer.wrap(Inner.held(core.island_new(64)))"},
		{"four-outer-absent", four, "Outer?", "none"},
		{"four-outer-empty", four, "Outer?", "Outer.nothing"},
		{"four-inner-absent", four, "Outer?", "Outer.wrap(none)"},
		{"four-inner-empty", four, "Outer?", "Outer.wrap(Inner.unused1)"},
		{"shared-left", "enum Inner:\n    case left(island)\n    case right(island)\n",
			"Inner?", "Inner.left(core.island_new(64))"},
		{"shared-right", "enum Inner:\n    case left(island)\n    case right(island)\n",
			"Inner?", "Inner.right(core.island_new(64))"},
		{"heap-active", heap, "Inner?", "Inner.held(core.island_new(64), core.make_u8(2))"},
		{"heap-optional-empty", heap, "Inner?", "none"},
		{"heap-enum-empty", heap, "Inner?", "Inner.empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.declarations + "func take(value: consume " + tc.root + ") -> Int:\n    return 0\n" +
				"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
				"        let value: " + tc.root + " = " + tc.value + "\n        return take(value)\n"
			file, err := frontend.ParseFile([]byte(source), "lifetime-"+tc.name+".tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
				AllowIsolatedLegacyIslandLowering: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
			if err := validation.ValidateAllocationLowering(state.Plan, result.Program); err != nil {
				t.Logf("checked source: %+v", state.Plan.GuardedConsumeSourcesV2)
				for _, fn := range state.Plan.Functions {
					t.Logf("bindings %s: %+v", fn.Name, fn.ReleaseBindings)
				}
				for _, fn := range result.Program.Funcs {
					t.Logf("physical owners %s: %+v", fn.Name, fn.OwnedParams)
				}
				t.Fatalf("complete checked lifetime refused: %v", err)
			}
			mutations := []struct {
				name string
				edit func(*ir.IRProgram) bool
			}{
				{"entry-guard-slot", func(p *ir.IRProgram) bool {
					for i := range p.Funcs {
						if p.Funcs[i].Name == "take" {
							p.Funcs[i].OwnedParams[0].Guards[0].Slot++
							return true
						}
					}
					return false
				}},
				{"cleanup-predicate", func(p *ir.IRProgram) bool {
					for i := range p.Funcs {
						f := &p.Funcs[i]
						if f.Name != "take" {
							continue
						}
						for j := range f.Instrs {
							if f.Instrs[j].Kind == ir.IRJmpIfZero {
								f.Instrs[j].Label++
								return true
							}
						}
					}
					return false
				}},
				{"cleanup-guard-slot", func(p *ir.IRProgram) bool {
					for i := range p.Funcs {
						if p.Funcs[i].Name != "take" {
							continue
						}
						for j := range p.Funcs[i].Instrs {
							if p.Funcs[i].Instrs[j].Kind == ir.IRLoadLocal {
								p.Funcs[i].Instrs[j].Local++
								return true
							}
						}
					}
					return false
				}},
				{"duplicate-free", func(p *ir.IRProgram) bool {
					for i := range p.Funcs {
						f := &p.Funcs[i]
						if f.Name != "take" {
							continue
						}
						for j := range f.Instrs {
							if j >= 2 && f.Instrs[j].Kind == ir.IRIslandFree {
								pair := append([]ir.IRInstr(nil), f.Instrs[j-2:j+1]...)
								f.Instrs = append(f.Instrs[:j+1], append(pair, f.Instrs[j+1:]...)...)
								return true
							}
						}
					}
					return false
				}},
				{"missing-free", func(p *ir.IRProgram) bool {
					for i := range p.Funcs {
						if p.Funcs[i].Name != "take" {
							continue
						}
						for j := range p.Funcs[i].Instrs {
							if p.Funcs[i].Instrs[j].Kind == ir.IRIslandFree {
								p.Funcs[i].Instrs[j].Kind = ir.IRDropOwned
								return true
							}
						}
					}
					return false
				}},
				{"extra-payload-read", func(p *ir.IRProgram) bool {
					for i := range p.Funcs {
						f := &p.Funcs[i]
						if f.Name == "take" {
							extra := ir.IRInstr{Kind: ir.IRLoadLocal, Local: f.OwnedParams[0].Local}
							f.Instrs = append([]ir.IRInstr{extra}, f.Instrs...)
							return true
						}
					}
					return false
				}},
				{"caller-root-slot", func(p *ir.IRProgram) bool {
					for i := range p.Funcs {
						for j := range p.Funcs[i].Instrs {
							instr := &p.Funcs[i].Instrs[j]
							if instr.Kind == ir.IRCall && instr.Name == "take" {
								instr.GuardedConsumeTransportV2.ArgRootSlot++
								return true
							}
						}
					}
					return false
				}},
				{"caller-source-load", func(p *ir.IRProgram) bool {
					for i := range p.Funcs {
						for j := range p.Funcs[i].Instrs {
							instr := &p.Funcs[i].Instrs[j]
							if instr.Kind == ir.IRCall && instr.Name == "take" {
								instr.GuardedConsumeTransportV2.SourceLoadIndex++
								return true
							}
						}
					}
					return false
				}},
				{"caller-flag", func(p *ir.IRProgram) bool {
					for i := range p.Funcs {
						for j := range p.Funcs[i].Instrs {
							instr := &p.Funcs[i].Instrs[j]
							if instr.Kind == ir.IRCall && instr.Name == "take" {
								instr.HasGuardedConsumeTransportV2 = false
								return true
							}
						}
					}
					return false
				}},
			}
			if strings.HasPrefix(tc.name, "heap-") {
				mutations = append(mutations, struct {
					name string
					edit func(*ir.IRProgram) bool
				}{"heap-active-predicate", func(p *ir.IRProgram) bool {
					for i := range p.Funcs {
						for j := range p.Funcs[i].Instrs {
							call := &p.Funcs[i].Instrs[j]
							if call.Kind ==
								ir.IRCall && call.Name == "take" && len(call.GuardedConsumeTransportV2.Tokens) == 1 {
								call.
									GuardedConsumeTransportV2.Tokens[0].Zero = !call.GuardedConsumeTransportV2.Tokens[0].Zero
								return true
							}
						}
					}
					return false
				}})
			}
			if tc.name == "shared-left" || tc.name == "shared-right" {
				mutations = append(mutations, struct {
					name string
					edit func(*ir.IRProgram) bool
				}{"caller-other-same-descriptor-arm", func(p *ir.IRProgram) bool {
					enumSlot := -1
					for _, fn := range p.Funcs {
						if fn.Name == "take" {
							for _, guard := range fn.OwnedParams[0].Guards {
								if guard.Kind == ir.IRIslandResultEnumTagEqV2 {
									enumSlot = guard.Slot
								}
							}
						}
					}
					if enumSlot < 0 {
						return false
					}
					for i := range p.Funcs {
						f := &p.Funcs[i]
						for _, call := range f.Instrs {
							if call.Kind != ir.IRCall || call.Name != "take" {
								continue
							}
							w := call.GuardedConsumeTransportV2
							at := islandGuardChainScalarOriginV2(*f, w.SourceLoadIndex, w.SourceRootLocal+enumSlot)
							if at >= 0 {
								f.Instrs[at].Imm = 1 - f.Instrs[at].Imm
								return true
							}
						}
					}
					return false
				}})
			}
			for _, mutation := range mutations {
				t.Run(mutation.name, func(t *testing.T) {
					bad := cloneIslandGuardChainProgramV2(result.Program)
					if !mutation.edit(bad) {
						for _, fn := range bad.Funcs {
							if fn.Name == "main" {
								for i, instr := range fn.Instrs {
									t.Logf("%d: kind=%v local=%d imm=%d witness=%+v",
										i, instr.Kind, instr.Local, instr.Imm, instr.GuardedConsumeTransportV2)
								}
							}
						}
						t.Fatal("mutation did not run")
					}
					err := validation.ValidateAllocationLowering(state.Plan, bad)
					if err == nil {
						t.Fatal("forged complete Island lifetime was accepted")
					}
					if mutation.name == "caller-other-same-descriptor-arm" &&
						!strings.
							Contains(err.Error(), "guarded consume active Island lacks exact caller field claim") {
						t.Fatalf("actual argument arm did not reach exact caller field check: %v", err)
					}
				})
			}
		})
	}
}

// Resolve the scalar construction through the direct caller's local copies.
// This mutation changes actual argument data without changing its witness.
func islandGuardChainScalarOriginV2(fn ir.IRFunc, before, local int) int {
	for at := before - 1; at >= 0; at-- {
		if fn.Instrs[at].Kind != ir.IRStoreLocal || fn.Instrs[at].Local != local {
			continue
		}
		depth := 0
		for j := at - 1; j >= 0; j-- {
			instr := fn.Instrs[j]
			switch instr.Kind {
			case ir.IRStoreLocal:
				depth++
			case ir.IRConstI32, ir.IRLoadLocal:
				if depth == 0 {
					if instr.Kind == ir.IRConstI32 {
						return j
					}
					return islandGuardChainScalarOriginV2(fn, j, instr.Local)
				}
				depth--
			case ir.IRIslandNew:
				if depth == 0 {
					return -1
				}
			default:
				return -1
			}
		}
		return -1
	}
	return -1
}

func cloneIslandGuardChainProgramV2(program *ir.IRProgram) *ir.IRProgram {
	out := *program
	out.Funcs = append([]ir.IRFunc(nil), program.Funcs...)
	for i := range out.Funcs {
		fn := &out.Funcs[i]
		fn.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
		for j := range fn.Instrs {
			fn.Instrs[j].GuardedConsumeTransportV2.Tokens = append([]ir.IRGuardedConsumeTokenV2(nil),
				fn.Instrs[j].GuardedConsumeTransportV2.Tokens...)
		}
		fn.OwnedParams = append([]ir.IROwnedParam(nil), fn.OwnedParams...)
		for j := range fn.OwnedParams {
			fn.OwnedParams[j].Guards = append([]ir.IRIslandResultGuardV2(nil), fn.OwnedParams[j].Guards...)
		}
	}
	return &out
}

func TestIslandConsumedPhysicalEntryProofV2(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, declarations, root, value string }{
		{"plain", "enum Inner:\n    case empty\n    case held(island)\n", "Inner", "Inner.empty"},
		{"optional", "", "island?", "none"},
		{"nested", "enum Inner:\n    case empty\n    case held(island)\n" +
			"enum Outer:\n    case nothing\n    case wrap(Inner)\n", "Outer", "Outer.nothing"},
		{"four", "enum Inner:\n    case unused0\n    case unused1\n    case held(island)\n" +
			"enum Outer:\n    case nothing\n    case wrap(Inner?)\n", "Outer?", "none"},
		{"payload-one",
			"enum Inner:\n    case empty\n    case held(Int, island)\n", "Inner", "Inner.empty"},
		{"shared-payload",
			"enum Inner:\n    case left(island)\n    case right(island)\n", "Inner?", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.declarations + "func take(value: consume " + tc.root + ") -> Int:\n    return 0\n" +
				"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
				"        let value: " + tc.root + " = " + tc.value + "\n        return take(value)\n"
			file, err := frontend.ParseFile([]byte(source), "entry-"+tc.name+".tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
				AllowIsolatedLegacyIslandLowering: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			var fn ir.IRFunc
			for _, candidate := range result.Program.Funcs {
				if candidate.Name == "take" {
					fn = candidate
				}
			}
			if len(fn.OwnedParams) == 0 || fn.Name != "take" {
				t.Fatal("no physical guarded consumed entry")
			}
			if err := validation.VerifyIslandConsumedParamEntryV2(state.Plan, fn); err != nil {
				t.Fatalf("valid checked entry refused: %v; entry=%+v; proof=%+v", err, fn.OwnedParams,
					state.Plan.GuardedConsumeSourcesV2[0].ParamProof)
			}
			for _, mutation := range []struct {
				name string
				edit func(*ir.IRFunc)
			}{
				{"missing-owner", func(f *ir.IRFunc) { f.OwnedParams = f.OwnedParams[1:] }},
				{"duplicate-owner",
					func(f *ir.IRFunc) { f.OwnedParams = append(f.OwnedParams, f.OwnedParams[0]) }},
				{"missing-guard", func(f *ir.IRFunc) { f.OwnedParams[0].Guards = f.OwnedParams[0].Guards[1:] }},
				{"extra-guard", func(f *ir.IRFunc) {
					f.OwnedParams[0].Guards = append(f.OwnedParams[0].Guards, f.OwnedParams[0].Guards[0])
				}},
				{"guard-slot", func(f *ir.IRFunc) { f.OwnedParams[0].Guards[0].Slot++ }},
				{"guard-kind", func(f *ir.IRFunc) { f.OwnedParams[0].Guards[0].Kind = "forged" }},
				{"guard-ordinal", func(f *ir.IRFunc) { f.OwnedParams[0].Guards[0].ExpectedOrdinal++ }},
				{"payload-slot", func(f *ir.IRFunc) { f.OwnedParams[0].Local++ }},
				{"root-slot", func(f *ir.IRFunc) { f.OwnedParams[0].GuardedRootLocal++ }},
				{"root-descriptor", func(f *ir.IRFunc) { f.OwnedParams[0].GuardedRootDescriptor += "-forged" }},
				{"parameter", func(f *ir.IRFunc) { f.OwnedParams[0].GuardedParamIndex++ }},
				{"binding", func(f *ir.IRFunc) { f.OwnedParams[0].ReleaseBinding.BindingID += "-forged" }},
				{"binding-digest",
					func(f *ir.IRFunc) { f.OwnedParams[0].ReleaseBinding.BindingDigest += "-forged" }},
				{"leaf-descriptor",
					func(f *ir.IRFunc) { f.OwnedParams[0].ReleaseBinding.DescriptorID += "-forged" }},
				{"entry-range", func(f *ir.IRFunc) { f.ParamSlots = f.OwnedParams[0].GuardedRootLocal }},
				{"root-store", func(f *ir.IRFunc) {
					f.Instrs =
						append(f.Instrs, ir.IRInstr{Kind: ir.IRStoreLocal, Local: f.OwnedParams[0].GuardedRootLocal})
				}},
				{"root-address", func(f *ir.IRFunc) {
					f.Instrs =
						append(f.Instrs, ir.IRInstr{Kind: ir.IRLocalAddr, Local: f.OwnedParams[0].GuardedRootLocal})
				}},
				{"owner-token", func(f *ir.IRFunc) { f.OwnedParams[0].HasOwnerToken = true }},
				{"physical-layout", func(f *ir.IRFunc) { f.OwnedParams[0].LayoutID += "-forged" }},
				{"native-lane", func(f *ir.IRFunc) { f.NativeIslandCapabilityV2 = false }},
				{"callee-contract", func(f *ir.IRFunc) { f.ContractDigest += "-forged" }},
			} {
				t.Run(mutation.name, func(t *testing.T) {
					bad := fn
					bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
					bad.OwnedParams = append([]ir.IROwnedParam(nil), fn.OwnedParams...)
					for i := range bad.OwnedParams {
						bad.
							OwnedParams[i].Guards = append([]ir.IRIslandResultGuardV2(nil), fn.OwnedParams[i].Guards...)
					}
					mutation.edit(&bad)
					if err := validation.VerifyIslandConsumedParamEntryV2(state.Plan, bad); err == nil {
						t.Fatal("forged physical entry was accepted")
					}
				})
			}
			if len(fn.OwnedParams[0].Guards) > 1 {
				bad := fn
				bad.OwnedParams = append([]ir.IROwnedParam(nil), fn.OwnedParams...)
				bad.OwnedParams[0].Guards = append([]ir.IRIslandResultGuardV2(nil), fn.OwnedParams[0].Guards...)
				bad.OwnedParams[0].Guards[0], bad.OwnedParams[0].Guards[1] =
					bad.OwnedParams[0].Guards[1], bad.OwnedParams[0].Guards[0]
				if err := validation.VerifyIslandConsumedParamEntryV2(state.Plan, bad); err == nil {
					t.Fatal("reordered physical guards were accepted")
				}
			}
			for _, mutation := range []struct {
				name string
				edit func(*allocplan.Plan)
			}{
				{"source-row-omitted", func(p *allocplan.Plan) { p.GuardedConsumeSourcesV2 = nil }},
				{"source-selector",
					func(p *allocplan.Plan) { p.GuardedConsumeSourcesV2[0].ExplicitMemoryRuntimeV2 = false }},
				{"source-proof-omitted",
					func(p *allocplan.Plan) { p.GuardedConsumeSourcesV2[0].ParamProof = nil }},
				{"source-field-path", func(
					p *allocplan.Plan) {
					p.GuardedConsumeSourcesV2[0].ParamProof.Leaves[0].Path += ".forged"
				}},
				{"source-offset",
					func(p *allocplan.Plan) { p.GuardedConsumeSourcesV2[0].ParamProof.Leaves[0].Offset++ }},
				{"source-birth", func(
					p *allocplan.Plan) {
					p.GuardedConsumeSourcesV2[0].ParamProof.Leaves[0].BirthID += "-forged"
				}},
				{"descriptor-root-kind", func(p *allocplan.Plan) {
					id := p.GuardedConsumeSourcesV2[0].RootDescriptor
					for i := range p.ReleaseDescriptorPool.Descriptors {
						if p.ReleaseDescriptorPool.Descriptors[i].ID == id {
							p.ReleaseDescriptorPool.Descriptors[i].Layout.Kind = "struct"
						}
					}
				}},
			} {
				t.Run(mutation.name, func(t *testing.T) {
					bad := allocplan.ClonePlan(state.Plan)
					for i := range bad.GuardedConsumeSourcesV2 {
						proof := plir.CloneIslandConsumedParamProofV2(*bad.GuardedConsumeSourcesV2[i].ParamProof)
						bad.GuardedConsumeSourcesV2[i].ParamProof = &proof
					}
					mutation.edit(bad)
					if err := validation.VerifyIslandConsumedParamEntryV2(bad, fn); err == nil {
						t.Fatal("forged checked entry source was accepted")
					}
				})
			}
		})
	}
}

func TestIslandConsumedGeneralTryProofV2(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, declarations, root, value string }{
		{"plain", "enum Inner:\n    case empty\n    case held(island)\n",
			"Inner", "Inner.held(core.island_new(64))"},
		{"legacy-optional-enum-explicit", "enum Inner:\n    case empty\n    case held(island)\n",
			"Inner?", "Inner.held(core.island_new(64))"},
		{"optional", "", "island?", "core.island_new(64)"},
		{"nested", "enum Inner:\n    case empty\n    case held(island)\n" +
			"enum Outer:\n    case nothing\n    case wrap(Inner)\n",
			"Outer", "Outer.wrap(Inner.held(core.island_new(64)))"},
		{"four", "enum Inner:\n    case unused0\n    case unused1\n    case held(island)\n" +
			"enum Outer:\n    case nothing\n    case wrap(Inner?)\n",
			"Outer?", "Outer.wrap(Inner.held(core.island_new(64)))"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.declarations + `enum Failure:
    case bad
func take(value: consume ` + tc.root + `, fail: Bool) -> Int throws Failure:
    if fail:
        throw Failure.bad
    return 7
func step(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: ` + tc.root + ` = ` + tc.value + `
        let result: Int = try take(value, fail)
        return result
func main() -> Int
uses alloc, islands, mem:
    return catch step(false):
        case Failure.bad:
            11
`
			file, err := frontend.ParseFile([]byte(source), "throw-"+tc.name+".tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			if len(state.Plan.GuardedConsumeSourcesV2) != 1 ||
				!state.Plan.GuardedConsumeSourcesV2[0].ExplicitMemoryRuntimeV2 {
				t.Fatal("throwing source has no exact explicit checked row")
			}
			result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
				AllowIsolatedLegacyIslandLowering: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
			if err := validation.ValidateAllocationLowering(state.Plan, result.Program); err != nil {
				t.Fatalf("throwing consumed chain lacks complete lifetime proof: %v", err)
			}
			for _, fn := range result.Program.Funcs {
				if fn.Name == "take" {
					if err := validation.VerifyIslandConsumedParamEntryV2(state.Plan, fn); err != nil {
						t.Fatal(err)
					}
				}
			}
			drops, consumes := 0, 0
			for _, fn := range state.Plan.Functions {
				for _, release := range fn.Releases {
					if fn.Name == "take" && string(release.Role) == "drop" {
						drops++
					}
					if fn.Name == "step" && string(release.Role) == "consume" {
						consumes++
					}
				}
			}
			if drops != 2 || consumes != 1 {
				t.Fatalf(("callee drops=%d, caller consumes=%d; want two branch ter" +
					"minals and one consume"), drops, consumes)
			}
			for _, terminal := range []struct {
				name string
				free int
			}{{"missing-first-terminal-free", 0}, {"missing-second-terminal-free", 1}} {
				t.Run(terminal.name, func(t *testing.T) {
					bad := cloneIslandGuardChainProgramV2(result.Program)
					found, ordinal := false, 0
					for i := range bad.Funcs {
						if bad.Funcs[i].Name != "take" {
							continue
						}
						for j := range bad.Funcs[i].Instrs {
							instr := &bad.Funcs[i].Instrs[j]
							if instr.Kind == ir.IRIslandFree {
								if ordinal == terminal.free {
									instr.Kind, found = ir.IRDropOwned, true
								}
								ordinal++
							}
						}
					}
					if !found {
						t.Fatal("terminal mutation did not run")
					}
					if err := validation.ValidateAllocationLowering(state.Plan, bad); err == nil {
						t.Fatal("throwing chain without one terminal free was accepted")
					}
				})
			}
			for _, mutation := range []struct {
				name string
				edit func(*plir.Operation)
			}{
				{"missing-consume", func(op *plir.Operation) { op.ReleaseUses = nil }},
				{"duplicate-consume",
					func(op *plir.Operation) { op.ReleaseUses = append(op.ReleaseUses, op.ReleaseUses[0]) }},
				{"wrong-role", func(op *plir.Operation) { op.ReleaseUses[0].Role = plir.ReleaseUseProduce }},
				{"wrong-leaf", func(op *plir.Operation) { op.ReleaseUses[0].DescriptorID += "-forged" }},
				{"selector", func(op *plir.Operation) { op.GuardedCallExplicitV2 = false }},
				{"wrong-root", func(op *plir.Operation) { op.CallArgDirectLocalsV2[0] = "forged" }},
			} {
				t.Run(mutation.name, func(t *testing.T) {
					bad := *state.PLIR
					bad.Funcs = append([]plir.Function(nil), state.PLIR.Funcs...)
					for i := range bad.Funcs {
						fn := &bad.Funcs[i]
						if fn.Name != "step" {
							continue
						}
						fn.Ops = append([]plir.Operation(nil), fn.Ops...)
						for j := range fn.Ops {
							op := &fn.Ops[j]
							if op.Kind == plir.OpCall && op.CallTarget == "take" {
								op.ReleaseUses = append([]plir.ReleaseUseV1(nil), op.ReleaseUses...)
								op.CallArgDirectLocalsV2 = append([]string(nil), op.CallArgDirectLocalsV2...)
								mutation.edit(op)
							}
						}
					}
					if err := plir.VerifyProgram(&bad); err == nil {
						t.Fatal("forged scalar throwing consume was accepted")
					}
				})
			}
		})
	}
}

func TestIslandConsumedCallerSourceProofV2(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, declarations, root, inactive string }{
		{"plain", "enum Inner:\n    case empty\n    case held(island)\n", "Inner", "Inner.empty"},
		{"optional", "", "island?", "none"},
		{"nested", "enum Inner:\n    case empty\n    case held(island)\n" +
			"enum Outer:\n    case nothing\n    case wrap(Inner)\n", "Outer", "Outer.nothing"},
		{"four", "enum Inner:\n    case empty\n    case held(island)\n" +
			"enum Outer:\n    case nothing\n    case wrap(Inner?)\n", "Outer?", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.declarations + "func take(value: consume " + tc.root + ") -> Int:\n    return 0\n" +
				"func step() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
				"        let value: " + tc.root + " = " + tc.inactive + "\n        return take(value)\n" +
				"func main() -> Int\nuses alloc, islands, mem:\n    return step()\n"
			file, err := frontend.ParseFile([]byte(source), tc.name+"-caller.tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			rows := state.Plan.GuardedConsumeSourcesV2
			if len(rows) != 1 || rows[0].Caller != "step" || rows[0].CallTarget != "take" ||
				rows[0].ParamIndex != 0 || rows[0].SourceRootName != "value" ||
				rows[0].SourceRootType != tc.root || rows[0].SourceValueID != "local:value" ||
				rows[0].RootDescriptor == "" || rows[0].CalleeContractDigest == "" {
				t.Fatalf("missing exact caller source row: %+v", rows)
			}
			if err := allocplan.VerifyReleasePlanForProgram(state.Plan, state.PLIR); err != nil {
				t.Fatal(err)
			}
			for _, mutation := range []struct {
				name string
				edit func(*allocplan.GuardedConsumeSourceV2)
			}{
				{"operation", func(row *allocplan.GuardedConsumeSourceV2) { row.OperationID += "-forged" }},
				{"source", func(row *allocplan.GuardedConsumeSourceV2) { row.CallSource += "-forged" }},
				{"target", func(row *allocplan.GuardedConsumeSourceV2) { row.CallTarget = "step" }},
				{"parameter", func(row *allocplan.GuardedConsumeSourceV2) { row.ParamIndex++ }},
				{"local", func(row *allocplan.GuardedConsumeSourceV2) { row.SourceRootName = "forged" }},
				{"type", func(row *allocplan.GuardedConsumeSourceV2) { row.SourceRootType = "island" }},
				{"value", func(row *allocplan.GuardedConsumeSourceV2) { row.SourceValueID = "local:forged" }},
				{"descriptor", func(row *allocplan.GuardedConsumeSourceV2) { row.RootDescriptor += "-forged" }},
				{"contract",
					func(row *allocplan.GuardedConsumeSourceV2) { row.CalleeContractDigest += "-forged" }},
				{"digest", func(row *allocplan.GuardedConsumeSourceV2) { row.Digest += "-forged" }},
			} {
				t.Run(mutation.name, func(t *testing.T) {
					bad := allocplan.ClonePlan(state.Plan)
					mutation.edit(&bad.GuardedConsumeSourcesV2[0])
					if err := allocplan.VerifyReleasePlanForProgram(bad, state.PLIR); err == nil {
						t.Fatal("forged caller source row was accepted")
					}
				})
			}
			for _, mutation := range []struct {
				name string
				edit func(*plir.Operation)
			}{
				{"lane-selector", func(op *plir.Operation) { op.GuardedCallExplicitV2 = false }},
				{"omitted", func(op *plir.Operation) { op.CallArgDirectLocalsV2 = nil }},
				{"wrong-local", func(op *plir.Operation) { op.CallArgDirectLocalsV2 = []string{"forged"} }},
				{"field-path", func(op *plir.Operation) { op.CallArgDirectLocalsV2 = []string{"value.owner"} }},
				{"arity", func(op *plir.Operation) { op.CallArgDirectLocalsV2 = []string{"value", "value"} }},
			} {
				t.Run(mutation.name, func(t *testing.T) {
					bad := *state.PLIR
					bad.Funcs = append([]plir.Function(nil), state.PLIR.Funcs...)
					for i := range bad.Funcs {
						fn := &bad.Funcs[i]
						if fn.Name != "step" {
							continue
						}
						fn.Ops = append([]plir.Operation(nil), fn.Ops...)
						for j := range fn.Ops {
							if fn.Ops[j].Kind == plir.OpCall && fn.Ops[j].CallTarget == "take" {
								mutation.edit(&fn.Ops[j])
							}
						}
					}
					if err := allocplan.VerifyReleasePlanForProgram(state.Plan, &bad); err == nil {
						t.Fatal("forged checked argument was accepted")
					}
				})
			}
		})
	}
}

func TestIslandConsumedGuardChainProofV2(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, declarations, root string
		guards                   int
	}{
		{"plain", "enum Inner:\n    case empty\n    case held(island)\n", "Inner", 1},
		{"nested", "enum Inner:\n    case empty\n    case held(island)\n" +
			"enum Outer:\n    case wrap(Inner)\n    case nothing\n", "Outer", 2},
		{"optional", "", "island?", 1},
		{"four", "enum Inner:\n    case empty\n    case held(island)\n" +
			"enum Outer:\n    case nothing\n    case wrap(Inner?)\n", "Outer?", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(tc.declarations+
				"func take(value: consume "+tc.root+") -> Int:\n    return 0\n"+
				"func main() -> Int:\n    return 0\n"), "guard-chain.tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
			leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(tc.root, checked.Types)
			if !supported || len(leaves) != 1 || len(leaves[0].Guards) != tc.guards ||
				!semantics.IslandConsumedGuardChainV2(tc.root, leaves[0], checked.Types) {
				t.Fatalf("missing exact %d-guard chain: %+v", tc.guards, leaves)
			}
			for _, mutation := range []struct {
				name string
				edit func(*semantics.OwnedGuardedReleaseLeafV2)
			}{
				{"guard-offset", func(v *semantics.OwnedGuardedReleaseLeafV2) { v.Guards[0].Offset++ }},
				{"ordinal", func(v *semantics.OwnedGuardedReleaseLeafV2) { v.Guards[0].ExpectedOrdinal += 17 }},
				{"guard-path", func(v *semantics.OwnedGuardedReleaseLeafV2) { v.Guards[0].Path += ".forged" }},
				{"leaf-offset", func(v *semantics.OwnedGuardedReleaseLeafV2) { v.Offset++ }},
				{"leaf-path", func(v *semantics.OwnedGuardedReleaseLeafV2) { v.Path += ".forged" }},
				{"missing-guard", func(v *semantics.OwnedGuardedReleaseLeafV2) { v.Guards = v.Guards[1:] }},
				{"extra-guard", func(v *semantics.OwnedGuardedReleaseLeafV2) {
					v.Guards = append(v.Guards, v.Guards[len(v.Guards)-1])
				}},
			} {
				t.Run(mutation.name, func(t *testing.T) {
					bad := leaves[0]
					bad.Guards = append([]semantics.OwnedReleaseGuardV2(nil), bad.Guards...)
					mutation.edit(&bad)
					if semantics.IslandConsumedGuardChainV2(tc.root, bad, checked.Types) {
						t.Fatal("forged guard chain was admitted")
					}
				})
			}
		})
	}
}

func TestIslandConsumedSumGuardChainNativeV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range []struct {
		name, declarations, rootType string
		values                       []string
	}{
		{"plain-enum", "enum Inner:\n    case empty\n    case held(island)\n", "Inner",
			[]string{"Inner.held(core.island_new(1500000000))", "Inner.empty"}},
		{"nested-enum", "enum Inner:\n    case empty\n    case held(island)\n" +
			"enum Outer:\n    case wrap(Inner)\n    case nothing\n", "Outer",
			[]string{"Outer.wrap(Inner.held(core.island_new(1500000000)))",
				"Outer.wrap(Inner.empty)", "Outer.nothing"}},
		{"optional-island", "", "island?",
			[]string{"core.island_new(1500000000)", "none"}},
		{"four-guards", "enum Inner:\n    case empty\n    case held(island)\n" +
			"enum Outer:\n    case nothing\n    case wrap(Inner?)\n", "Outer?",
			[]string{"Outer.wrap(Inner.held(core.island_new(1500000000)))",
				"Outer.wrap(Inner.empty)", "Outer.wrap(none)", "Outer.nothing", "none"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.declarations + "func take(value: consume " + tc.rootType +
				") -> Int:\n    return 0\n"
			checks := ""
			for index, value := range tc.values {
				source += fmt.Sprintf("func step%d() -> Int\nuses alloc, islands, mem:\n"+
					"    unsafe:\n        let value: %s = %s\n        return take(value)\n",
					index, tc.rootType, value)
				checks += fmt.Sprintf("        if step%d() != 0:\n            return %d\n", index, index+1)
			}
			source += "func main() -> Int\nuses alloc, islands, mem:\n" +
				"    var index: Int = 0\n    while index < 6:\n" + checks +
				"        index = index + 1\n    return 0\n"
			for _, explicit := range []bool{false, true} {
				for _, debug := range []bool{false, true} {
					for _, optimize := range []bool{false, true} {
						t.Run(fmt.Sprintf("explicit_%t/debug_%t/optimize_%t", explicit, debug, optimize),
							func(t *testing.T) {
								if !explicit {
									t.Skip("general Island consume admission on the auto route needs a user decision")
								}
								runIslandOwnerMemoryNativeV2(t, source, explicit, debug, optimize)
							})
					}
				}
			}
		})
	}
}

func runIslandOwnerMemoryNativeV2(
	t *testing.T, source string, explicit, debug, optimize bool,
) {
	t.Helper()
	if debug {
		// Debug quarantines retired mappings. Large release-mode detector
		// allocations cannot fit its intentional retention under the cap.
		source = strings.ReplaceAll(source, "1500000000", "64")
		source = strings.ReplaceAll(source, "while index < 6:", "while index < 256:")
	}
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
		Jobs: 1, MemoryRuntimeV2: explicit, IslandsDebug: debug, ReleaseOptimize: optimize,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	got, err := exec.CommandContext(ctx, "bash", "-c",
		`ulimit -v 1600000; exec "$1"`, "island-owner", output).CombinedOutput()
	cancel()
	if err != nil || len(got) != 0 {
		t.Fatalf("native Island explicit=%t debug=%t optimize=%t: %v\n%s",
			explicit, debug, optimize, err, got)
	}
}

// Six large owned Islands exceed Memory's 4 GiB live charge if the callee
// misses even one terminal release. The None and empty calls exercise distinct
// inactive layouts in the same native image.
func TestIslandNestedConsumedParamNativeV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range []struct{ name, cases string }{
		{"held-empty-first", "    case empty\n    case held(island, []u8)\n"},
		{"held-first", "    case held(island, []u8)\n    case empty\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := `enum Inner:
` + tc.cases + `func take(value: consume Inner?) -> Int:
    return 0
func held() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(1500000000), core.make_u8(3))
        return take(value)
func absent() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        return take(value)
func empty() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.empty
        return take(value)
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 6:
        if held() != 0:
            return 1
        if absent() != 0:
            return 2
        if empty() != 0:
            return 3
        index = index + 1
    return 0
`
			for _, debug := range []bool{false, true} {
				for _, optimize := range []bool{false, true} {
					t.Run(fmt.Sprintf("debug_%t/optimize_%t", debug, optimize),
						func(t *testing.T) {
							runNestedConsumedParamNativeV2(t, source, debug, optimize)
						})
				}
			}
		})
	}
}

func TestIslandNestedConsumedViewNativeV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range []struct{ name, cases string }{
		{"empty-first", "    case empty\n    case held(island, []u8)\n"},
		{"held-first", "    case held(island, []u8)\n    case empty\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := `enum Inner:
` + tc.cases + `func take(value: consume Inner?) -> Int
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner, heap):
                var bytes: []u8 = core.island_make_u8(owner, 1)
                bytes[0] = 7
                return bytes[0]
            case Inner.empty:
                return 0
        return 0
func held() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(1500000000), core.make_u8(3))
        return take(value)
func absent() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        return take(value)
func empty() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.empty
        return take(value)
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 6:
        if held() != 7:
            return 1
        if absent() != 0:
            return 2
        if empty() != 0:
            return 3
        index = index + 1
    return 0
`
			for _, debug := range []bool{false, true} {
				for _, optimize := range []bool{false, true} {
					t.Run(fmt.Sprintf("debug_%t/optimize_%t", debug, optimize),
						func(t *testing.T) {
							runNestedConsumedParamNativeV2(t, source, debug, optimize)
						})
				}
			}
		})
	}
}

func TestIslandNestedConsumedViewOtherArmHeapNativeV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range []struct{ name, cases string }{
		{"spare-first", "    case spare([]u8)\n    case held(island)\n"},
		{"held-first", "    case held(island)\n    case spare([]u8)\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := `enum Inner:
` + tc.cases + `func take(value: consume Inner?) -> Int
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner):
                var bytes: []u8 = core.island_make_u8(owner, 1)
                bytes[0] = 7
                return bytes[0]
            case Inner.spare(heap):
                return 0
        return 0
func held() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(1500000000))
        return take(value)
func absent() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        return take(value)
func spare() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.spare(core.make_u8(3))
        return take(value)
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 6:
        if held() != 7:
            return 1
        if absent() != 0:
            return 2
        if spare() != 0:
            return 3
        index = index + 1
    return 0
`
			for _, debug := range []bool{false, true} {
				for _, optimize := range []bool{false, true} {
					t.Run(fmt.Sprintf("debug_%t/optimize_%t", debug, optimize),
						func(t *testing.T) {
							runNestedConsumedParamNativeV2(t, source, debug, optimize)
						})
				}
			}
		})
	}
}

func TestIslandNestedConsumedParamThrowingNativeV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `enum Inner:
    case empty
    case held(island)
enum Failure:
    case bad
func take(value: consume Inner?, fail: bool) -> Int throws Failure:
    if fail:
        throw Failure.bad
    return 7
func run(fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(1500000000))
        let result: Int = try take(value, fail)
        return result
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 6:
        let normal: Int = catch run(false):
            case Failure.bad:
                99
        if normal != 7:
            return 1
        let failure: Int = catch run(true):
            case Failure.bad:
                11
        if failure != 11:
            return 2
        index = index + 1
    return 0
`
	for _, debug := range []bool{false, true} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("debug_%t/optimize_%t", debug, optimize),
				func(t *testing.T) {
					runNestedConsumedParamNativeV2(t, source, debug, optimize)
				})
		}
	}
}

func runNestedConsumedParamNativeV2(
	t *testing.T, source string, debug, optimize bool,
) {
	t.Helper()
	if debug {
		// Debug retains retired mappings and has a fixed mapping ceiling.
		// Keep its execution-route probe below that ceiling; release mode
		// retains the six-step 1.5 GB live-charge assertion.
		original := source
		source = strings.ReplaceAll(source, "1500000000", "64")
		source = strings.Replace(source, "while index < 6:",
			"while index < 256:", 1)
		if source == original || strings.Contains(source, "1500000000") ||
			!strings.Contains(source, "while index < 256:") {
			t.Fatal("debug route did not receive its bounded allocation source")
		}
	}
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
		Jobs: 1, MemoryRuntimeV2: true, IslandsDebug: debug,
		ReleaseOptimize: optimize,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	got, err := testkit.NativeCombinedOutputContext(ctx, output)
	cancel()
	if err != nil || len(got) != 0 {
		t.Fatalf("native guarded consume debug=%t optimize=%t: %v\n%s",
			debug, optimize, err, got)
	}
}

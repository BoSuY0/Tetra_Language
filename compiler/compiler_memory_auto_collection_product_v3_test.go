package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

const autoCollectionProducerSourceV3 = `func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let fresh: []u8 = core.make_u8(2)
    xs[0] = fresh
    return xs
`

const autoCollectionBorrowSourceV3 = autoCollectionProducerSourceV3 + `func main() -> Int uses ` +
	`alloc, mem:
    let xs: [][]u8 = produce()
    let n: Int = xs[0].len
    return n - 2
`

const autoCollectionRefillSourceV3 = autoCollectionProducerSourceV3 + `func transfer(xs: inout ` +
	`[][]u8, fresh: consume []u8) -> []u8 uses mem:
    let old: []u8 = xs[0]
    xs[0] = fresh
    return old
func main() -> Int uses alloc, mem:
    var xs: [][]u8 = produce()
    let fresh: []u8 = core.make_u8(2)
    let old: []u8 = transfer(xs, fresh)
    return old.len + xs[0].len - 4
`

func autoCollectionFixtureV3(t *testing.T, source string) (*World, *autoCollectionSourceProductV3) {
	t.Helper()
	world := autoMemoryRuntimeWorldForTest(t, source)
	opt := BuildOptions{Emit: EmitExe}
	if autoMemoryRuntimeV2WorldEligible(world, opt, true, "linux-x64") {
		t.Fatal("the ordinary classifier admitted collection type arguments")
	}
	product := captureAutoCollectionSourceProductV3(world, opt, true, "linux-x64")
	if product == nil || len(product.calls) != 1 {
		t.Fatal("the exact collection product missed its provisional source route")
	}
	return world, product
}

func autoCollectionCheckedFixtureV3(
	t *testing.T,
	source string,
) (*autoCollectionSourceProductV3, *CheckedProgram) {
	t.Helper()
	world, product := autoCollectionFixtureV3(t, source)
	checked, err := CheckWorldOpt(world, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatalf("canonical collection check: %v", err)
	}
	if err := validateAutoCollectionCheckedSourceProductV3(product, checked); err != nil {
		t.Fatalf("checked collection proof: %v", err)
	}
	return product, checked
}

// This helper stops at in-memory source-object bytes. It does not load a
// provider, link an executable, write an object, or start a child process.
func autoCollectionLoweredFixtureV3(t *testing.T, source string) (*IRProgram, *Object) {
	t.Helper()
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.collection-object-fixture")
	defer op.Finish(gateErr)
	_, checked := autoCollectionCheckedFixtureV3(t, source)
	return op.autoCollectionObjectForCheckedFixtureV3(t, checked)
}

func (compilerOperation) autoCollectionObjectForCheckedFixtureV3(
	t *testing.T,
	checked *CheckedProgram,
) (*IRProgram, *Object) {
	t.Helper()
	if _, err := BuildPLIR(checked); err != nil {
		t.Fatalf("collection PLIR and release bindings: %v", err)
	}
	opt := BuildOptions{Emit: EmitExe, MemoryRuntimeV2: true}
	state, err := buildMemoryStateForTarget(checked, "linux-x64", opt)
	if err != nil {
		t.Fatalf("collection allocation and release plan: %v", err)
	}
	lowered, err := lowerMemoryStateForBuild(checked, state, "linux-x64", opt, nil)
	if err != nil {
		t.Fatalf("planned collection lowering and validation: %v", err)
	}
	if err := VerifyIRProgram(lowered.Program); err != nil {
		t.Fatalf("collection typed IR: %v", err)
	}
	object, err := linux_x64.CodegenObjectLinuxX64WithOptions(
		lowered.Program.Funcs, x64.CodegenOptions{DisableSmallHeap: true},
	)
	if err != nil {
		t.Fatalf("collection source object: %v", err)
	}
	if object == nil || object.Target != "linux-x64" || len(object.Code) == 0 ||
		object.RequirementProfile == nil ||
		object.RequirementProfile.Requirements != tobj.ObjectRequirementUsesMemoryV1 {
		t.Fatal("collection source object has no exact ordinary memory requirement")
	}
	if err := validateAutoMemoryRuntimeV2ObjectClosureForRoute(
		[]*Object{object}, autoMemoryRuntimeOrdinary, false,
	); err != nil {
		t.Fatalf("final collection source-object closure: %v", err)
	}
	return lowered.Program, object
}

func TestAutoCollectionClosedSourceProductV3ProvenFamilies(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source string
		wantTake     bool
	}{
		{"borrowed nested inspection", autoCollectionBorrowSourceV3, false},
		{"explicit collection drop", strings.Replace(autoCollectionBorrowSourceV3,
			"    return n - 2", "    drop(xs)\n    return n - 2", 1), false},
		{"inout take and refill", autoCollectionRefillSourceV3, true},
		{
			"consumed element take",
			autoCollectionProducerSourceV3 + `func take(xs: consume [][]u8) -> []u8 uses mem:
    return xs[0]
func main() -> Int uses alloc, mem:
    let xs: [][]u8 = produce()
    let old: []u8 = take(xs)
    return old.len - 2
`,
			true,
		},
		{"owned collection move", autoCollectionProducerSourceV3 + `func main() -> Int uses alloc, mem:
    let xs: [][]u8 = produce()
    let moved: [][]u8 = xs
    let old: []u8 = moved[0]
    return old.len - 2
`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, _ := autoCollectionLoweredFixtureV3(t, test.source)
			makeCount, putCount, takeCount, dropCount := 0, 0, 0, 0
			for _, fn := range program.Funcs {
				for _, instr := range fn.Instrs {
					switch instr.Kind {
					case ir.IRCollectionMakeV1:
						makeCount++
						if instr.CollectionStride != 32 || !instr.HasOwnerToken ||
							!instr.RequiresMemDomain || instr.ReleasePlan.PlanID == "" {
							t.Fatal("collection birth lost its physical token or release plan")
						}
					case ir.IRCollectionPutV1:
						putCount++
						if instr.CollectionStride != 32 || len(instr.CollectionTokenLocals) != 1 ||
							!instr.RequiresMemDomain || instr.CollectionPutEmptyOnly {
							t.Fatal("collection put lost its leaf token or replacement authority")
						}
					case ir.IRCollectionTakeV1:
						takeCount++
						if instr.CollectionStride != 32 || len(instr.CollectionTokenLocals) != 1 {
							t.Fatal("collection take lost its leaf token")
						}
					case ir.IRDropOwned:
						if instr.CollectionStride == 32 {
							dropCount++
							if instr.ReleasePlan.PlanID == "" || !instr.HasOwnerToken {
								t.Fatal("collection destruction lost its release plan or owner token")
							}
						}
					}
				}
			}
			if makeCount != 1 || putCount == 0 || dropCount == 0 || (takeCount > 0) != test.wantTake {
				t.Fatalf(
					"collection IR make/put/take/drop = %d/%d/%d/%d",
					makeCount,
					putCount,
					takeCount,
					dropCount,
				)
			}
		})
	}
	t.Run("closed source import", func(t *testing.T) {
		op, gateErr := beginTestCompilerOperation(t, "compiler.native.collection-object-fixture")
		defer op.Finish(gateErr)
		main, err := ParseFile([]byte(`module app.main
import lib.bytes as bytes
func main() -> Int uses alloc, mem:
    let xs: [][]u8 = bytes.produce()
    return xs[0].len - 2
`), "app/main.tetra")
		if err != nil {
			t.Fatal(err)
		}
		worker, err := ParseFile(
			[]byte("module lib.bytes\n"+autoCollectionProducerSourceV3),
			"lib/bytes.tetra",
		)
		if err != nil {
			t.Fatal(err)
		}
		world := &World{
			EntryModule: main.Module, Files: []*FileAST{main, worker},
			ByModule: map[string]*FileAST{main.Module: main, worker.Module: worker},
		}
		product := captureAutoCollectionSourceProductV3(
			world,
			BuildOptions{Emit: EmitExe},
			true,
			"linux-x64",
		)
		if product == nil || len(product.functions) != 2 || len(product.calls) != 1 {
			t.Fatal("the complete imported source product missed collection selection")
		}
		checked, err := CheckWorldOpt(world, CheckOptions{
			RequireMain: true, CanonicalAggregateReleaseV1: true,
		})
		if err != nil {
			t.Fatalf("canonical imported collection check: %v", err)
		}
		if err := validateAutoCollectionCheckedSourceProductV3(product, checked); err != nil {
			t.Fatalf("resolved imported collection proof: %v", err)
		}
		op.autoCollectionObjectForCheckedFixtureV3(t, checked)
	})
}

func autoCollectionParsedCallV3(t *testing.T, world *World) *frontend.CallExpr {
	t.Helper()
	binding, ok := world.Files[0].Funcs[0].Body[0].(*frontend.LetStmt)
	if !ok {
		t.Fatal("fixture constructor binding missing")
	}
	call, ok := binding.Value.(*frontend.CallExpr)
	if !ok {
		t.Fatal("fixture constructor call missing")
	}
	return call
}

func TestAutoCollectionClosedSourceProductV3Refusals(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		edit func(*World, *frontend.CallExpr)
	}{
		{"bare builtin alias", func(_ *World, c *frontend.CallExpr) { c.Name = "collection_new" }},
		{
			"foreign qualified builtin",
			func(_ *World, c *frontend.CallExpr) { c.Name = "foreign.collection_new" },
		},
		{"missing type argument", func(_ *World, c *frontend.CallExpr) { c.TypeArgs = nil }},
		{
			"extra type argument",
			func(_ *World, c *frontend.CallExpr) { c.TypeArgs = append(c.TypeArgs, c.TypeArgs[0]) },
		},
		{"scalar element", func(_ *World, c *frontend.CallExpr) {
			c.TypeArgs[0] = frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: "u8"}
		}},
		{"other slice element", func(_ *World, c *frontend.CallExpr) { c.TypeArgs[0].Elem.Name = "u16" }},
		{"element alias", func(_ *World, c *frontend.CallExpr) { c.TypeArgs[0].Elem.Name = "Byte" }},
		{"nested generic element", func(_ *World, c *frontend.CallExpr) {
			c.TypeArgs[0].Elem.TypeArgs = []frontend.TypeRef{{Kind: frontend.TypeRefNamed, Name: "Int"}}
		}},
		{
			"function element",
			func(_ *World, c *frontend.CallExpr) { c.TypeArgs[0].Kind = frontend.TypeRefFunction },
		},
		{"pre-resolved forged call", func(_ *World, c *frontend.CallExpr) { c.ResolvedType = "[][]u8" }},
		{
			"zero length",
			func(_ *World, c *frontend.CallExpr) {
				c.Args = []frontend.Expr{
					frontend.NewDecimalNumberExpr(c.At, 0),
				}
			},
		},
		{"negative length", func(_ *World, c *frontend.CallExpr) {
			c.Args = []frontend.Expr{
				&frontend.UnaryExpr{Op: frontend.TokenMinus, X: frontend.NewDecimalNumberExpr(c.At, 1)},
			}
		}},
		{
			"boolean length",
			func(_ *World, c *frontend.CallExpr) {
				c.Args = []frontend.Expr{
					&frontend.BoolLitExpr{Value: true},
				}
			},
		},
		{"i64 length", func(_ *World, c *frontend.CallExpr) {
			c.Args[0].(*frontend.NumberExpr).Literal.Suffix = frontend.IntegerLiteralSuffixI64
		}},
		{"u32 length", func(_ *World, c *frontend.CallExpr) {
			c.Args[0].(*frontend.NumberExpr).Literal.Suffix = frontend.IntegerLiteralSuffixU32
		}},
		{
			"overflow length",
			func(
				_ *World,
				c *frontend.CallExpr,
			) {
				c.Args[0].(*frontend.NumberExpr).Literal.MagnitudeU64 = 1 << 31
			},
		},
		{
			"effectful length call",
			func(_ *World, c *frontend.CallExpr) {
				c.Args = []frontend.Expr{
					&frontend.CallExpr{Name: "produce"},
				}
			},
		},
		{
			"dynamic length",
			func(
				_ *World,
				c *frontend.CallExpr,
			) {
				c.Args = []frontend.Expr{&frontend.IdentExpr{Name: "n"}}
			},
		},
		{"labeled length", func(_ *World, c *frontend.CallExpr) { c.ArgLabels = []string{"length"} }},
		{"extra length", func(_ *World, c *frontend.CallExpr) { c.Args = append(c.Args, c.Args[0]) }},
		{"namespace parameter shadow", func(w *World, _ *frontend.CallExpr) {
			w.Files[0].Funcs[0].Params = []frontend.ParamDecl{
				{Name: "core", Type: frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: "Int"}},
			}
		}},
		{"later nested namespace shadow", func(w *World, _ *frontend.CallExpr) {
			w.Files[0].Funcs[0].Body = append(
				w.Files[0].Funcs[0].Body,
				&frontend.IfStmt{Then: []frontend.Stmt{&frontend.LetStmt{Name: "core"}}},
			)
		}},
		{"source import shadows core", func(w *World, _ *frontend.CallExpr) {
			file := &FileAST{Module: "worker", Funcs: []*frontend.FuncDecl{{
				Name: "work", ReturnType: frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: "Int"},
				Body: []frontend.Stmt{
					&frontend.ReturnStmt{Value: frontend.NewDecimalNumberExpr(frontend.Position{}, 0)},
				},
			}}}
			w.Files[0].Imports = []frontend.ImportDecl{{Path: "worker", Alias: "core"}}
			w.EntryModule = "main"
			w.Files[0].Module = "main"
			w.Files = append(w.Files, file)
			w.ByModule = map[string]*FileAST{"main": w.Files[0], "worker": file}
		}},
		{"unused generic body", func(w *World, _ *frontend.CallExpr) {
			f := *w.Files[0].Funcs[1]
			f.Name = "unused"
			f.TypeParams = []string{"T"}
			w.Files[0].Funcs = append(w.Files[0].Funcs, &f)
		}},
		{"unused foreign body", func(w *World, _ *frontend.CallExpr) {
			f := *w.Files[0].Funcs[1]
			f.Name = "unused"
			f.Body = []frontend.Stmt{&frontend.ReturnStmt{Value: &frontend.CallExpr{Name: "foreign.work"}}}
			w.Files[0].Funcs = append(w.Files[0].Funcs, &f)
		}},
		{"unused bodyless function", func(w *World, _ *frontend.CallExpr) {
			f := *w.Files[0].Funcs[1]
			f.Name = "unused"
			f.Body = nil
			w.Files[0].Funcs = append(w.Files[0].Funcs, &f)
		}},
		{"another generic call", func(w *World, _ *frontend.CallExpr) {
			w.Files[0].Funcs[1].Body = append(
				w.Files[0].Funcs[1].Body,
				&frontend.ExprStmt{
					Expr: &frontend.CallExpr{
						Name:     "core.make_u8",
						TypeArgs: []frontend.TypeRef{{Kind: frontend.TypeRefNamed, Name: "Int"}},
						Args:     []frontend.Expr{frontend.NewDecimalNumberExpr(frontend.Position{}, 1)},
					},
				},
			)
		}},
		{
			"struct product",
			func(
				w *World,
				_ *frontend.CallExpr,
			) {
				w.Files[0].Structs = []*frontend.StructDecl{{Name: "Box"}}
			},
		},
		{
			"enum product",
			func(
				w *World,
				_ *frontend.CallExpr,
			) {
				w.Files[0].Enums = []*frontend.EnumDecl{{Name: "Choice"}}
			},
		},
		{
			"actor product",
			func(w *World, _ *frontend.CallExpr) { w.Files[0].Actors = []*frontend.ActorDecl{{Name: "A"}} },
		},
		{"callback signature", func(w *World, _ *frontend.CallExpr) {
			w.Files[0].Funcs[1].Params = []frontend.ParamDecl{
				{Name: "callback", Type: frontend.TypeRef{Kind: frontend.TypeRefFunction}},
			}
		}},
		{
			"throwing signature",
			func(w *World, _ *frontend.CallExpr) { w.Files[0].Funcs[1].HasThrows = true },
		},
		{
			"interface metadata",
			func(w *World, _ *frontend.CallExpr) { w.InterfaceModules = map[string]bool{"foreign": true} },
		},
		{
			"foreign module identity",
			func(w *World, _ *frontend.CallExpr) { w.ByModule[w.Files[0].Module] = &FileAST{} },
		},
		{"wrong entry identity", func(w *World, _ *frontend.CallExpr) { w.EntryModule = "foreign" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := autoMemoryRuntimeWorldForTest(t, autoCollectionBorrowSourceV3)
			test.edit(world, autoCollectionParsedCallV3(t, world))
			if captureAutoCollectionSourceProductV3(
				world,
				BuildOptions{Emit: EmitExe},
				true,
				"linux-x64",
			) != nil {
				t.Fatal("unproved source product selected the collection route")
			}
		})
	}
	t.Run("ordinary route unchanged", func(t *testing.T) {
		world := autoMemoryRuntimeWorldForTest(t, autoMemoryRuntimeOwnedSource)
		opt := BuildOptions{Emit: EmitExe}
		if !autoMemoryRuntimeV2WorldEligible(world, opt, true, "linux-x64") ||
			captureAutoCollectionSourceProductV3(world, opt, true, "linux-x64") != nil {
			t.Fatal("the collection exception changed ordinary classification")
		}
	})
}

func TestAutoCollectionClosedSourceProductV3PolicyBoundaries(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		edit func(*BuildOptions, *bool, *string)
	}{
		{
			"legacy opt-out",
			func(o *BuildOptions, _ *bool, _ *string) { o.MemoryRuntimePolicy = MemoryRuntimeLegacy },
		},
		{
			"explicit v2 enum",
			func(o *BuildOptions, _ *bool, _ *string) { o.MemoryRuntimePolicy = MemoryRuntimeV2 },
		},
		{"explicit v2 bool", func(o *BuildOptions, _ *bool, _ *string) { o.MemoryRuntimeV2 = true }},
		{"non-linux target", func(_ *BuildOptions, _ *bool, target *string) { *target = "windows-x64" }},
		{"no main", func(_ *BuildOptions, main *bool, _ *string) { *main = false }},
		{"object output", func(o *BuildOptions, _ *bool, _ *string) { o.Emit = EmitObject }},
		{"interface-only", func(o *BuildOptions, _ *bool, _ *string) { o.InterfaceOnly = true }},
		{
			"linked object",
			func(o *BuildOptions, _ *bool, _ *string) { o.LinkObjectPaths = []string{"foreign.tobj"} },
		},
		{
			"runtime override",
			func(o *BuildOptions, _ *bool, _ *string) { o.RuntimeObjectPath = "runtime.tobj" },
		},
		{
			"trusted override",
			func(o *BuildOptions, _ *bool, _ *string) { o.TrustedRuntimeBundleID = "foreign" },
		},
		{"unsafe manifest override", func(o *BuildOptions, _ *bool, _ *string) {
			o.UnsafeTrustedRuntimeBundleManifestPathForTesting = "foreign.json"
		}},
		{"foreign runtime", func(o *BuildOptions, _ *bool, _ *string) { o.Runtime = 255 }},
		{"surface host", func(o *BuildOptions, _ *bool, _ *string) { o.SurfaceHostRequired = true }},
		{
			"surface inspector",
			func(o *BuildOptions, _ *bool, _ *string) { o.SurfaceInspectorEnabled = true },
		},
		{
			"runtime telemetry",
			func(o *BuildOptions, _ *bool, _ *string) { o.EmitRuntimeHeapTelemetry = true },
		},
		{
			"legacy lowering",
			func(o *BuildOptions, _ *bool, _ *string) { o.OwnedAllocDropLowering = true },
		},
		{
			"owner ABI override",
			func(o *BuildOptions, _ *bool, _ *string) { o.PhysicalOwnerTokenABI = true },
		},
		{
			"call ABI override",
			func(o *BuildOptions, _ *bool, _ *string) { o.InheritedMemoryCallABIV3 = true },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := autoMemoryRuntimeWorldForTest(t, autoCollectionBorrowSourceV3)
			opt, requireMain, target := BuildOptions{Emit: EmitExe}, true, "linux-x64"
			test.edit(&opt, &requireMain, &target)
			if captureAutoCollectionSourceProductV3(world, opt, requireMain, target) != nil {
				t.Fatal("policy or target boundary admitted the collection exception")
			}
		})
	}
}

func autoCollectionCheckedCallV3(
	t *testing.T,
	product *autoCollectionSourceProductV3,
) *frontend.CallExpr {
	t.Helper()
	for call := range product.calls {
		return call
	}
	t.Fatal("fixture has no captured constructor")
	return nil
}

func TestAutoCollectionClosedSourceProductV3CheckedRefusals(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		edit func(*autoCollectionSourceProductV3, *CheckedProgram, *frontend.CallExpr)
	}{
		{
			"wrong resolved builtin",
			func(_ *autoCollectionSourceProductV3, _ *CheckedProgram, c *frontend.CallExpr) {
				c.Name = "foreign.collection_new"
			},
		},
		{
			"missing resolved type",
			func(
				_ *autoCollectionSourceProductV3,
				_ *CheckedProgram,
				c *frontend.CallExpr,
			) {
				c.ResolvedType = ""
			},
		},
		{
			"wrong resolved type",
			func(_ *autoCollectionSourceProductV3, _ *CheckedProgram, c *frontend.CallExpr) {
				c.ResolvedType = "[][]u16"
			},
		},
		{
			"unnormalized element type",
			func(_ *autoCollectionSourceProductV3, _ *CheckedProgram, c *frontend.CallExpr) {
				c.TypeArgs[0].Name = ""
			},
		},
		{
			"changed length type",
			func(_ *autoCollectionSourceProductV3, _ *CheckedProgram, c *frontend.CallExpr) {
				c.Args[0].(*frontend.NumberExpr).Literal.Suffix = frontend.IntegerLiteralSuffixU32
			},
		},
		{
			"changed argument label",
			func(_ *autoCollectionSourceProductV3, _ *CheckedProgram, c *frontend.CallExpr) {
				c.ArgLabels = []string{"length"}
			},
		},
		{
			"noncanonical checked function",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				p.Funcs[0].CanonicalAggregateReleaseV1 = false
			},
		},
		{
			"detached checked declaration",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				f := *p.Funcs[0].Decl
				p.Funcs[0].Decl = &f
			},
		},
		{
			"removed captured call",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				p.Funcs[0].Decl.Body = nil
			},
		},
		{
			"replacement call pointer",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, c *frontend.CallExpr) {
				replacement := *c
				p.Funcs[0].Decl.Body[0].(*frontend.LetStmt).Value = &replacement
			},
		},
		{
			"additional constructor",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, c *frontend.CallExpr) {
				extra := *c
				p.Funcs[0].Decl.Body = append(p.Funcs[0].Decl.Body, &frontend.ExprStmt{Expr: &extra})
			},
		},
		{
			"missing caller effects",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				p.Funcs[0].Effects = []string{"mem"}
			},
		},
		{
			"missing signature effects",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				s := p.FuncSigs[p.Funcs[0].Name]
				s.Effects = []string{"alloc"}
				p.FuncSigs[p.Funcs[0].Name] = s
			},
		},
		{
			"generic checked signature",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				s := p.FuncSigs[p.Funcs[0].Name]
				s.Generic = true
				p.FuncSigs[p.Funcs[0].Name] = s
			},
		},
		{
			"foreign checked signature",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				s := p.FuncSigs[p.Funcs[0].Name]
				s.ReleaseContractLocal = false
				p.FuncSigs[p.Funcs[0].Name] = s
			},
		},
		{
			"release lifecycle quarantine",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				s := p.FuncSigs[p.Funcs[0].Name]
				s.ReleaseLifecycleUnsupported = "unproved"
				p.FuncSigs[p.Funcs[0].Name] = s
			},
		},
		{
			"wrong element type",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				p.Types["[][]u8"].ElemType = "[]u16"
			},
		},
		{
			"wrong slot count",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				p.Types["[][]u8"].SlotCount = 1
			},
		},
		{"wrong stride", func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
			p.Types["[][]u8"].CollectionElement.Stride = 24
		}},
		{
			"wrong token offset",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				p.Types["[][]u8"].CollectionElement.OwnedLeaves[0].TokenOffset = 8
			},
		},
		{
			"wrong live offset",
			func(_ *autoCollectionSourceProductV3, p *CheckedProgram, _ *frontend.CallExpr) {
				p.Types["[][]u8"].CollectionElement.OwnedLeaves[0].LiveOffset = 16
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			product, checked := autoCollectionCheckedFixtureV3(t, autoCollectionBorrowSourceV3)
			test.edit(product, checked, autoCollectionCheckedCallV3(t, product))
			if err := validateAutoCollectionCheckedSourceProductV3(product, checked); err == nil {
				t.Fatal("changed checked source proof was accepted")
			}
		})
	}
}

func TestAutoCollectionClosedSourceProductV3OwnershipRefusals(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, function, want string
	}{
		{"unstable take index", `func transfer(xs: inout [][]u8, fresh: consume []u8) -> []u8:
    var i: Int = 0
    let old: []u8 = xs[i]
    i = i + 1
    xs[i] = fresh
    return old
`, "collection element take requires a stable index"},
		{"duplicate slot take", `func take_twice(xs: consume [][]u8) -> Int:
    let first: []u8 = xs[0]
    let second: []u8 = xs[0x0]
    return first.len + second.len
`, "collection element is already empty"},
		{"borrowed replacement", `func steal(xs: borrow [][]u8) -> Int uses alloc, mem:
    var ys: [][]u8 = core.collection_new<[]u8>(1)
    ys = xs
    let old: []u8 = ys[0]
    return old.len
`, "collection element take requires consume, inout, or local ownership"},
		{
			"conditional inout hole",
			`func transfer(xs: inout [][]u8, fresh: consume []u8, refill: Bool) -> []u8:
    let old: []u8 = xs[0]
    if refill:
        xs[0] = fresh
    return old
`,
			"inout collection element must be restored on every exit",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			// Even an unused source body is in the closed product and must
			// pass the real ownership checker before a build can succeed.
			source := autoCollectionProducerSourceV3 + test.function + "func main() -> Int:\n    return 0\n"
			world := autoMemoryRuntimeWorldForTest(t, source)
			if captureAutoCollectionSourceProductV3(
				world,
				BuildOptions{Emit: EmitExe},
				true,
				"linux-x64",
			) == nil {
				t.Fatal("ownership fixture missed provisional collection selection")
			}
			_, err := CheckWorldOpt(world, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
			})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("canonical ownership diagnostic = %v, want %q", err, test.want)
			}
		})
	}
}

func TestAutoCollectionClosedSourceProductV3FacadeRouteAndLegacy(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source, wantError string
		options                 BuildOptions
		wantRoute               autoMemoryRuntimeRoute
	}{
		{
			"auto checked route",
			autoCollectionBorrowSourceV3,
			"",
			BuildOptions{Emit: EmitExe},
			autoMemoryRuntimeOrdinary,
		},
		{
			"explicit v2 unchanged",
			autoCollectionBorrowSourceV3,
			"",
			BuildOptions{Emit: EmitExe, MemoryRuntimeV2: true},
			autoMemoryRuntimeNone,
		},
		{
			"legacy opt-out unchanged",
			autoCollectionBorrowSourceV3,
			"array element types are not supported yet",
			BuildOptions{Emit: EmitExe, MemoryRuntimePolicy: MemoryRuntimeLegacy},
			autoMemoryRuntimeNone,
		},
		{"missing constructor effects", strings.Replace(autoCollectionBorrowSourceV3,
			"func produce() -> [][]u8 uses alloc, mem:", "func produce() -> [][]u8:", 1),
			"effect",
			BuildOptions{
				Emit: EmitExe,
			}, autoMemoryRuntimeNone},
		{"hole has no legacy fallback", strings.Replace(autoCollectionRefillSourceV3,
			"    xs[0] = fresh\n    return old", "    return old", 1),
			"inout collection element must be restored on every exit",
			BuildOptions{
				Emit: EmitExe,
			}, autoMemoryRuntimeNone},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(sourcePath, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			build, err := loadCheckedBuildWorld(sourcePath, test.options, true, "linux-x64")
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("checked build error = %v, want %q", err, test.wantError)
				}
				return
			}
			if err != nil || build.autoMemoryRuntimeRoute != test.wantRoute {
				t.Fatalf("checked build route = %d, error = %v", build.autoMemoryRuntimeRoute, err)
			}
			for _, fn := range build.checked.Funcs {
				if !fn.CanonicalAggregateReleaseV1 {
					t.Fatal("collection build escaped canonical semantic checking")
				}
			}
		})
	}
}

func TestAutoCollectionClosedSourceProductV3FinalObjectRefusals(t *testing.T) {
	t.Parallel()
	_, accepted := autoCollectionLoweredFixtureV3(t, autoCollectionBorrowSourceV3)
	for _, test := range []struct {
		name string
		edit func(*Object)
	}{
		{
			"kernel requirement",
			func(o *Object) { o.RequirementProfile.Requirements |= tobj.ObjectRequirementKernelMemrtV1 },
		},
		{
			"actor requirement",
			func(o *Object) { o.RequirementProfile.Requirements |= tobj.ObjectRequirementOwnerActorTaskV1 },
		},
		{
			"island requirement",
			func(o *Object) { o.RequirementProfile.Requirements |= tobj.ObjectRequirementIslandBackingV1 },
		},
		{"dynamic import", func(o *Object) {
			o.Relocs = append(o.Relocs, tobj.Reloc{Kind: tobj.RelocImportCallRel32, Name: "libc.so.6:puts"})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			object := *accepted
			profile := tobj.CloneObjectRequirementProfileV1(*accepted.RequirementProfile)
			object.RequirementProfile = &profile
			object.Relocs = append([]tobj.Reloc(nil), accepted.Relocs...)
			test.edit(&object)
			if err := validateAutoMemoryRuntimeV2ObjectClosureForRoute(
				[]*Object{&object}, autoMemoryRuntimeOrdinary, false,
			); err == nil {
				t.Fatal("the provisional collection route bypassed final-object refusal")
			}
		})
	}
}

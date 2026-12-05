package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

const autoIslandClosedRawSourceV2 = `
enum Owner:
    case empty
    case held(island)
func create(flag: Bool) -> Owner
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Owner.held(core.island_new(64))
        return Owner.empty
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = create(true)
        match value:
        case Owner.held(owner):
            let bytes: []u8 = core.island_make_u8(owner, 1)
            return bytes[0]
        case Owner.empty:
            return 0
`

const autoIslandClosedNestedSourceV2 = `
enum Inner:
    case empty
    case held(island, []u8)
enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func create(fail: Bool) -> Inner? throws Failure
uses alloc, islands, mem:
    unsafe:
        if fail:
            let prior: island = core.island_new(32)
            throw Failure.failed
        return Inner.held(core.island_new(64), fill())
func inspect(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let result: Inner? = try create(fail)
        drop(result)
        return 0
func main() -> Int
uses alloc, islands, mem:
    let result: Int = catch inspect(false):
        case Failure.failed:
            7
    return result
`

const autoIslandClosedOverwriteSourceV2 = `
enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = none
        drop(value)
        return 0
`

func autoIslandSourceWorldV2(t *testing.T, source string) *World {
	t.Helper()
	file, err := ParseFile([]byte(source), "main.tetra")
	if err != nil {
		t.Fatalf("parse source: %v", err)
	}
	return &World{
		Files:    []*FileAST{file},
		ByModule: map[string]*FileAST{file.Module: file},
	}
}

func autoIslandImportedWorldV2(t *testing.T) *World {
	t.Helper()
	root := t.TempDir()
	for rel, source := range map[string]string{
		"app/main.tetra": `module app.main
import lib.pool as pool
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = pool.create()
        let bytes: []u8 = core.island_make_u8(owner, 1)
        let result: Int = bytes[0]
        drop(owner)
        return result
`,
		"lib/pool.tetra": `module lib.pool
func create() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(64)
`,
	} {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create source directory: %v", err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatalf("write source: %v", err)
		}
	}
	world, err := LoadWorld(filepath.Join(root, "app/main.tetra"))
	if err != nil {
		t.Fatalf("load closed import DAG: %v", err)
	}
	return world
}

func TestAutoIslandClosedSourceProductV2ProvenFamilies(t *testing.T) {
	t.Parallel()
	opt := BuildOptions{Emit: EmitExe}
	for _, tc := range []struct {
		name   string
		source string
	}{
		{"scoped typed make", autoIslandStandaloneSource},
		{"conditional enum", autoIslandClosedRawSourceV2},
		{"nested throwing result", autoIslandClosedNestedSourceV2},
		{"inactive nested overwrite", autoIslandClosedOverwriteSourceV2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := autoIslandSourceWorldV2(t, tc.source)
			if !autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
				t.Fatal("closed Island source product was not classified")
			}
			if _, err := CheckWorldOpt(world, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
			}); err != nil {
				t.Fatalf("canonical V2 check: %v", err)
			}
		})
	}
	t.Run("closed import DAG", func(t *testing.T) {
		world := autoIslandImportedWorldV2(t)
		if len(world.Files) != 2 ||
			!autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
			t.Fatal("closed imported Island product was not classified")
		}
		if _, err := CheckWorldOpt(world, CheckOptions{
			RequireMain: true, CanonicalAggregateReleaseV1: true,
		}); err != nil {
			t.Fatalf("canonical imported V2 check: %v", err)
		}
	})
}

func TestAutoIslandClosedSourceProductV2Refusals(t *testing.T) {
	t.Parallel()
	opt := BuildOptions{Emit: EmitExe}
	base := autoIslandSourceWorldV2(t, autoIslandClosedRawSourceV2)
	if !autoIslandClosedSourceProductEligibleV2(base, opt, true, "linux-x64") {
		t.Fatal("base product must classify before mutation")
	}
	for _, tc := range []struct {
		name, old, replacement string
	}{
		{"raw pointer builtin in unsafe", "core.island_new(64)", "core.load_ptr(64)"},
		{"syscall builtin in unsafe", "core.island_new(64)", "core.net_socket_tcp4()"},
		{"actor builtin in unsafe", "core.island_new(64)", "core.actor_ref_local()"},
		{"kernel task builtin in unsafe", "core.island_new(64)", "core.task_group_open()"},
		{"raw address in unsafe", "core.island_new(64)", "core.sym_addr(64)"},
		{"function value", "let value: Owner = create(true)",
			"let callback = create\n        let value: Owner = callback(true)"},
		{"reserved provider name", "func create(flag: Bool)",
			"func __tetra_memory_create(flag: Bool)"},
		{"foreign effect", "uses alloc, islands, mem:",
			"uses alloc, islands, mem, io:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := strings.Replace(autoIslandClosedRawSourceV2, tc.old, tc.replacement, 1)
			if source == autoIslandClosedRawSourceV2 {
				t.Fatal("mutation did not change source")
			}
			world := autoIslandSourceWorldV2(t, source)
			if autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
				t.Fatal("unproved source product classified")
			}
		})
	}
	for _, tc := range []struct {
		name, extra string
	}{
		{"additional raw pointer call", "let raw: Int = core.load_i32(0)"},
		{"additional syscall call", "let socket: Int = core.net_socket_tcp4()"},
		{"additional Actor call", "let actor: Int = core.actor_ref_local()"},
		{"additional Kernel call", "let task: Int = core.task_group_open()"},
		{"additional address call", "let address: Int = core.sym_addr(0)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := strings.Replace(autoIslandClosedRawSourceV2,
				"return Owner.held(core.island_new(64))",
				tc.extra+"\n            return Owner.held(core.island_new(64))", 1)
			world := autoIslandSourceWorldV2(t, source)
			if autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
				t.Fatal("extra private or foreign edge passed with Island operation retained")
			}
		})
	}
	t.Run("type-only Island is not an operation", func(t *testing.T) {
		world := autoIslandSourceWorldV2(t, `struct Box:
    owner: island
func main() -> Int:
    return 0
`)
		if autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
			t.Fatal("unused Island type was treated as an Island operation")
		}
	})
	t.Run("reserved provider declaration and call", func(t *testing.T) {
		world := autoIslandSourceWorldV2(t,
			strings.ReplaceAll(autoIslandClosedRawSourceV2,
				"create", "__tetra_memory_create"))
		if autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
			t.Fatal("reserved provider name passed with consistent call")
		}
	})
	t.Run("unused local body remains in product", func(t *testing.T) {
		world := autoIslandSourceWorldV2(t, autoIslandClosedRawSourceV2+`
func hidden() -> Int uses mem:
    unsafe:
        return core.load_i32(0)
`)
		if autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
			t.Fatal("raw operation in an unused source body passed")
		}
	})
	for _, tc := range []struct {
		name string
		edit func(*World)
	}{
		{"missing map member", func(w *World) { delete(w.ByModule, w.Files[0].Module) }},
		{"wrong entry identity", func(w *World) { w.EntryModule = "other" }},
		{"interface gap", func(w *World) { w.InterfaceModules = map[string]bool{"foreign": true} }},
		{"interface hash", func(w *World) { w.Files[0].InterfaceHash = "foreign" }},
		{"Actor declaration", func(w *World) {
			w.Files[0].Actors = []*frontend.ActorDecl{{Name: "Worker"}}
		}},
		{"function type", func(w *World) {
			w.Files[0].Funcs[0].Params = []frontend.ParamDecl{{
				Name: "callback", Type: frontend.TypeRef{Kind: frontend.TypeRefFunction},
			}}
		}},
		{"enum namespace shadow", func(w *World) {
			main := w.Files[0].Funcs[1]
			body := main.Body[0].(*frontend.UnsafeStmt)
			body.Body = append(body.Body, &frontend.LetStmt{
				Name: "Owner", Type: frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: "Int"},
				Value: frontend.NewDecimalNumberExpr(frontend.Position{}, 1),
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := autoIslandSourceWorldV2(t, autoIslandClosedRawSourceV2)
			tc.edit(world)
			if autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
				t.Fatal("unproved world product classified")
			}
		})
	}
	if autoIslandClosedSourceProductEligibleV2(base, opt, true, "wasm32-wasi") ||
		autoIslandClosedSourceProductEligibleV2(base,
			BuildOptions{Emit: EmitExe, MemoryRuntimePolicy: MemoryRuntimeLegacy}, true, "linux-x64") ||
		autoIslandClosedSourceProductEligibleV2(base,
			BuildOptions{Emit: EmitExe, LinkObjectPaths: []string{"foreign.tobj"}}, true, "linux-x64") {
		t.Fatal("source product crossed target, Legacy, or foreign-object boundary")
	}
}

func TestAutoIslandClosedSourceProductV2ImportedShadowing(t *testing.T) {
	t.Parallel()
	opt := BuildOptions{Emit: EmitExe}
	for _, tc := range []struct {
		name string
		edit func(*World)
	}{
		{"import namespace local", func(w *World) {
			main := w.ByModule["app.main"]
			let := &frontend.LetStmt{Name: "pool", Type: frontend.TypeRef{
				Kind: frontend.TypeRefNamed, Name: "Int",
			}, Value: frontend.NewDecimalNumberExpr(frontend.Position{}, 1)}
			body := main.Funcs[0].Body[0].(*frontend.UnsafeStmt)
			body.Body = append([]frontend.Stmt{let}, body.Body...)
		}},
		{"builtin namespace parameter", func(w *World) {
			pool := w.ByModule["lib.pool"]
			pool.Funcs[0].Params = []frontend.ParamDecl{{Name: "core", Type: frontend.TypeRef{
				Kind: frontend.TypeRefNamed, Name: "Int",
			}}}
		}},
		{"selective import alias shadow", func(w *World) {
			main := w.ByModule["app.main"]
			main.Imports[0].Items = []string{"create"}
			main.Imports[0].Alias = ""
			main.Funcs[0].Body[0].(*frontend.UnsafeStmt).Body[0].(*frontend.LetStmt).
				Value.(*frontend.CallExpr).Name = "create"
			main.Funcs[0].Params = []frontend.ParamDecl{{Name: "create", Type: frontend.TypeRef{
				Kind: frontend.TypeRefNamed, Name: "Int",
			}}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := autoIslandImportedWorldV2(t)
			if !autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
				t.Fatal("base import DAG must classify")
			}
			tc.edit(world)
			if autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
				t.Fatal("shadowed call classified")
			}
		})
	}
	t.Run("unused imported body remains in product", func(t *testing.T) {
		world := autoIslandImportedWorldV2(t)
		pool := world.ByModule["lib.pool"]
		pool.Funcs = append(pool.Funcs, &frontend.FuncDecl{
			Name: "hidden", ReturnType: frontend.TypeRef{
				Kind: frontend.TypeRefNamed, Name: "Int",
			}, Uses: []string{"mem"}, Body: []frontend.Stmt{
				&frontend.ReturnStmt{Value: &frontend.CallExpr{Name: "core.sym_addr"}},
			},
		})
		if autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64") {
			t.Fatal("raw operation in an unused imported body passed")
		}
	})
}

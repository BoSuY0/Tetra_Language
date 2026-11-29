package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const islandEnumNamedNestedSourceV12 = `enum Inner:
    case held(island)
    case empty
enum Frame:
    case value(Inner)
    case empty
func sink(value: consume Frame) -> Int:
    return 0
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let inner: Inner = Inner.held(core.island_new(64))
        let frame: Frame = Frame.value(inner)
        return sink(frame)
`

func TestIslandEnumNamedNestedConsumedSourceV12(t *testing.T) {
	file, err := frontend.ParseFile(
		[]byte(islandEnumNamedNestedSourceV12), "island-enum-frame.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var main CheckedFunc
	for _, candidate := range checked.Funcs {
		if candidate.Name == "main" {
			main = candidate
		}
	}
	unsafe, ok := main.Decl.Body[0].(*frontend.UnsafeStmt)
	if !ok || len(unsafe.Body) != 3 {
		t.Fatal("checked source lost its exact unsafe body")
	}
	inner := unsafe.Body[0].(*frontend.LetStmt)
	root := unsafe.Body[1].(*frontend.LetStmt)
	ret := unsafe.Body[2].(*frontend.ReturnStmt)
	call := ret.Value.(*frontend.CallExpr)
	if !IslandEnumNamedNestedConsumedSourceV12(
		main, call, "frame", "Frame", checked.Types,
	) {
		t.Fatal("checked named nested Island source was rejected")
	}
	for _, mutation := range []struct {
		name    string
		change  func()
		restore func()
	}{
		{
			name:    "mutable-inner",
			change:  func() { inner.Mutable = true },
			restore: func() { inner.Mutable = false },
		},
		{
			name:    "mutable-root",
			change:  func() { root.Mutable = true },
			restore: func() { root.Mutable = false },
		},
		{
			name: "inline-root-payload",
			change: func() {
				root.Value.(*frontend.CallExpr).Args[0] = inner.Value
			},
			restore: func() {
				root.Value.(*frontend.CallExpr).Args[0] = &frontend.IdentExpr{Name: inner.Name}
			},
		},
		{
			name:    "wrong-call-root",
			change:  func() { call.Args[0] = &frontend.IdentExpr{Name: inner.Name} },
			restore: func() { call.Args[0] = &frontend.IdentExpr{Name: root.Name} },
		},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			mutation.change()
			defer mutation.restore()
			if IslandEnumNamedNestedConsumedSourceV12(
				main, call, "frame", "Frame", checked.Types,
			) {
				t.Fatal("changed source gained named nested Island authority")
			}
		})
	}
}

func TestIslandEnumNamedNestedAutoSourceV12(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		name := "auto"
		if explicit {
			name = "explicit"
		}
		t.Run(name, func(t *testing.T) {
			file, err := frontend.ParseFile(
				[]byte(islandEnumNamedNestedSourceV12), "island-enum-frame.tetra",
			)
			if err != nil {
				t.Fatal(err)
			}
			checked, err := CheckWorldOpt(&module.World{
				EntryModule: file.Module,
				Files:       []*frontend.FileAST{file},
				ByModule:    map[string]*frontend.FileAST{file.Module: file},
			}, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: explicit,
			})
			if err != nil {
				t.Fatal(err)
			}
			var main, sink CheckedFunc
			for _, fn := range checked.Funcs {
				switch fn.Name {
				case "main":
					main = fn
				case "sink":
					sink = fn
				}
			}
			unsafe := main.Decl.Body[0].(*frontend.UnsafeStmt)
			ret := unsafe.Body[2].(*frontend.ReturnStmt)
			call := ret.Value.(*frontend.CallExpr)
			if !IslandEnumNamedNestedConsumedSourceV12(
				main, call, "frame", "Frame", checked.Types,
			) || !IslandEnumNestedConsumedParamV12(
				sink, "value", "Frame", checked.Types,
			) {
				t.Fatal("named nested Island source or scalar sink was rejected")
			}
			returned := sink.Decl.Body[0].(*frontend.ReturnStmt)
			original := returned.Value
			returned.Value = &frontend.NumberExpr{
				Literal: frontend.IntegerLiteralV1{MagnitudeU64: 1},
			}
			defer func() { returned.Value = original }()
			if IslandEnumNestedConsumedParamV12(
				sink, "value", "Frame", checked.Types,
			) {
				t.Fatal("changed scalar sink gained named nested Island authority")
			}
		})
	}
}

func TestIslandEnumFrameNamedMutableBoundaryV12(t *testing.T) {
	const source = `enum Frame:
    case held(island)
    case empty
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(64)
        var frame: Frame = Frame.held(first)
        let second: island = core.island_new(128)
        frame = Frame.held(second)
        return 0
`
	file, err := frontend.ParseFile([]byte(source), "island-enum-named-mutable.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	marker := checked.FuncSigs["main"].ReleaseLifecycleUnsupported
	if marker != ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf("release marker=%q, want aggregate transfer", marker)
	}
}

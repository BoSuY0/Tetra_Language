package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const islandHeapDirectTransferSourceV13 = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let value: IslandFrame = IslandFrame(owner: core.island_new(64),
            frame: Frame.bytes(core.make_u8(8)))
        return 0
`

const islandHeapNamedTransferSourceV13 = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.make_u8(8)
        let frame: Frame = Frame.bytes(bytes)
        let value: IslandFrame = IslandFrame(owner: owner, frame: frame)
        return 0
`

const islandHeapBorrowedTransferSourceV13 = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(owner, 8)
        let frame: Frame = Frame.bytes(bytes)
        let value: IslandFrame = IslandFrame(owner: owner, frame: frame)
        return 0
`

const islandEnumMutableTransferSourceV13 = `enum Frame:
    case held(island)
    case empty
func main() -> Int uses alloc, islands, mem:
    unsafe:
        var frame: Frame = Frame.held(core.island_new(64))
        frame = Frame.held(core.island_new(128))
        return 0
`

func checkedIslandExactAggregateV13(
	t *testing.T,
	name string,
	source string,
	explicit bool,
) *CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), name+".tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     explicit,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func mainIslandExactAggregateV13(
	t *testing.T,
	checked *CheckedProgram,
) CheckedFunc {
	t.Helper()
	for _, fn := range checked.Funcs {
		if fn.Name == "main" {
			return fn
		}
	}
	t.Fatal("main function is absent")
	return CheckedFunc{}
}

func TestIslandExactAggregateTransferAdmissionsV13(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{"island-heap-direct", islandHeapDirectTransferSourceV13},
		{"island-heap-named", islandHeapNamedTransferSourceV13},
		{"island-heap-borrowed", islandHeapBorrowedTransferSourceV13},
		{"island-enum-mutable", islandEnumMutableTransferSourceV13},
	} {
		for _, explicit := range []bool{false, true} {
			lane := "default"
			if explicit {
				lane = "explicit-v2"
			}
			t.Run(row.name+"/"+lane, func(t *testing.T) {
				checked := checkedIslandExactAggregateV13(
					t, row.name, row.source, explicit,
				)
				fn := mainIslandExactAggregateV13(t, checked)
				sig := checked.FuncSigs[fn.Name]
				if sig.ReleaseLifecycleUnsupported != "" {
					t.Fatalf(
						"release marker=%q, want admitted",
						sig.ReleaseLifecycleUnsupported,
					)
				}
				if !IslandExactAggregateTransferV13(
					fn.Decl,
					sig,
					checked.Types,
					fn.Module,
					fn.Imports,
				) {
					t.Fatal("exact aggregate transfer proof is absent")
				}
			})
		}
	}
}

func TestIslandExactAggregateTransferMutationsV13(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
		change func(*testing.T, *CheckedProgram, *frontend.UnsafeStmt)
	}{
		{
			name:   "borrowed-other-owner",
			source: islandHeapBorrowedTransferSourceV13,
			change: func(t *testing.T, _ *CheckedProgram, body *frontend.UnsafeStmt) {
				t.Helper()
				bytes := body.Body[1].(*frontend.LetStmt)
				call := bytes.Value.(*frontend.CallExpr)
				call.Args[0] = &frontend.IdentExpr{Name: "other"}
			},
		},
		{
			name:   "mutable-initial-owner",
			source: islandEnumMutableTransferSourceV13,
			change: func(t *testing.T, _ *CheckedProgram, body *frontend.UnsafeStmt) {
				t.Helper()
				body.Body[0].(*frontend.LetStmt).Mutable = false
			},
		},
		{
			name:   "nonzero-return",
			source: islandHeapDirectTransferSourceV13,
			change: func(t *testing.T, _ *CheckedProgram, body *frontend.UnsafeStmt) {
				t.Helper()
				ret := body.Body[len(body.Body)-1].(*frontend.ReturnStmt)
				ret.Value = &frontend.NumberExpr{
					Literal: frontend.IntegerLiteralV1{MagnitudeU64: 1},
				}
			},
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked := checkedIslandExactAggregateV13(
				t, row.name, row.source, true,
			)
			fn := mainIslandExactAggregateV13(t, checked)
			body, ok := fn.Decl.Body[0].(*frontend.UnsafeStmt)
			if !ok {
				t.Fatal("fixture lost its unsafe body")
			}
			row.change(t, checked, body)
			if IslandExactAggregateTransferV13(
				fn.Decl,
				checked.FuncSigs[fn.Name],
				checked.Types,
				fn.Module,
				fn.Imports,
			) {
				t.Fatal("changed source gained exact transfer authority")
			}
		})
	}
}

func TestIslandBorrowedAggregateDifferentOwnerStaysRefusedV13(t *testing.T) {
	const source = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let borrowedFrom: island = core.island_new(64)
        let owner: island = core.island_new(128)
        let bytes: []u8 = core.island_make_u8(borrowedFrom, 8)
        let frame: Frame = Frame.bytes(bytes)
        let value: IslandFrame = IslandFrame(owner: owner, frame: frame)
        return 0
`
	checked := checkedIslandExactAggregateV13(
		t, "island-borrowed-different-owner", source, true,
	)
	marker := checked.FuncSigs["main"].ReleaseLifecycleUnsupported
	if marker != ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf("release marker=%q, want aggregate transfer", marker)
	}
}

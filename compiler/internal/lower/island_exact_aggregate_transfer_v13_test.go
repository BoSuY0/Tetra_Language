package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const islandHeapDirectLowerV13 = `enum Frame:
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

const islandHeapNamedLowerV13 = `enum Frame:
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

const islandHeapBorrowedLowerV13 = `enum Frame:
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

const islandEnumMutableLowerV13 = `enum Frame:
    case held(island)
    case empty
func main() -> Int uses alloc, islands, mem:
    unsafe:
        var frame: Frame = Frame.held(core.island_new(64))
        frame = Frame.held(core.island_new(128))
        return 0
`

func TestIslandExactAggregateTransferIRV13(t *testing.T) {
	for _, row := range []struct {
		name                 string
		source               string
		births, drops, frees int
	}{
		{"island-heap-direct", islandHeapDirectLowerV13, 2, 2, 2},
		{"island-heap-named", islandHeapNamedLowerV13, 2, 2, 2},
		{"island-heap-borrowed", islandHeapBorrowedLowerV13, 1, 1, 1},
		{"island-enum-mutable", islandEnumMutableLowerV13, 2, 2, 2},
	} {
		t.Run(row.name, func(t *testing.T) {
			proof, fn := heapSumFrameIRV10c(t, row.source, "main")
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			births, drops, frees := 0, 0, 0
			for _, instr := range fn.Instrs {
				switch instr.Kind {
				case ir.IRIslandNew,
					ir.IRMakeSliceU8,
					ir.IRMakeSliceU16,
					ir.IRMakeSliceI32:
					births++
				case ir.IRDropOwned:
					drops++
				case ir.IRIslandFree, ir.IRReleaseAllocation:
					frees++
				}
			}
			if births != row.births || drops != row.drops || frees != row.frees {
				t.Fatalf(
					"births/drops/frees=%d/%d/%d, want %d/%d/%d",
					births,
					drops,
					frees,
					row.births,
					row.drops,
					row.frees,
				)
			}
		})
	}
}

func TestIslandEnumMutableTransferIRMutationsV13(t *testing.T) {
	for _, mutation := range []string{
		"transfer-binding",
		"tag-publish",
		"scratch-owner-clear",
		"old-owner-load",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := heapSumFrameIRV10c(
				t, islandEnumMutableLowerV13, "main",
			)
			dropIndex := -1
			for index, instr := range fn.Instrs {
				if instr.Kind == ir.IRDropOwned &&
					instr.ReleasePlan.ActionSource != "" &&
					index+10 < len(fn.Instrs) {
					dropIndex = index
					break
				}
			}
			if dropIndex < 0 {
				t.Fatal("overwrite drop is absent")
			}
			bad := cloneIRFunc(fn)
			switch mutation {
			case "transfer-binding":
				bad.Instrs[dropIndex+3].ReleaseTransferPlan.BindingID = "changed"
			case "tag-publish":
				bad.Instrs[dropIndex+6].Local++
			case "scratch-owner-clear":
				bad.Instrs[dropIndex+7].Imm = 1
			case "old-owner-load":
				bad.Instrs[dropIndex-1].Local++
			}
			if err := proof.validateIR(bad); err == nil {
				t.Fatal("changed mutable Island enum IR was accepted")
			}
		})
	}
}

package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const collectionNestedSourceV7 = `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func main() -> Int uses alloc, mem:
    var outer: [][][]u8 = core.collection_new<[][]u8>(32768)
    var inner: [][]u8 = core.collection_new<[]u8>(32768)
    let bytes: []u8 = fill()
    inner[0] = bytes
    outer[0] = inner
    var moved: [][]u8 = outer[0]
    let leaf: []u8 = moved[0]
    let size: Int = leaf.len
    moved[0] = leaf
    outer[0] = moved
    return size - 1048576
`

func TestCollectionNestedSourceGuardV7(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "missing_walk", "child_token", "child_stride", "child_frame", "root_token",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := collectionOptionalSourceTextIRV4(t, collectionNestedSourceV7)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			changed := mutation == "unchanged"
			for index := range fn.Instrs {
				instr := &fn.Instrs[index]
				if instr.Kind != ir.IRDropOwned || instr.CollectionNestedV7 == nil {
					continue
				}
				instr.CollectionNestedV7 = ir.CloneCollectionNestedV7(instr.CollectionNestedV7)
				child := instr.CollectionNestedV7.Children[0]
				switch mutation {
				case "missing_walk":
					instr.CollectionNestedV7 = nil
				case "child_token":
					child.TokenOffsets[0] += 8
				case "child_stride":
					child.Stride += 8
				case "child_frame":
					child.FrameLocal++
				case "root_token":
					instr.CollectionTokenOffsets = append([]uint32(nil), instr.CollectionTokenOffsets...)
					instr.CollectionTokenOffsets[0] += 8
				}
				changed = true
				break
			}
			if !changed {
				t.Fatal("nested source mutation did not run")
			}
			err := proof.validateIR(fn)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("nested source validation = %v", err)
			}
		})
	}
}

func TestCollectionNestedSourceShapesV7(t *testing.T) {
	for _, source := range []string{
		`struct Bag:
    items: [][]u8
    mark: Int
func main() -> Int uses alloc, mem:
    var bags: []Bag = core.collection_new<Bag>(2)
    var items: [][]u8 = core.collection_new<[]u8>(2)
    let bytes: []u8 = core.make_u8(8)
    items[0] = bytes
    let bag: Bag = Bag(items: items, mark: 3)
    bags[0] = bag
    var moved: Bag = bags[0]
    let leaf: []u8 = moved.items[0]
    let size: Int = leaf.len
    moved.items[0] = leaf
    bags[0] = moved
    return size - 8
`,
		`func main() -> Int uses alloc, mem:
    var outer: [][][][]u8 = core.collection_new<[][][]u8>(2)
    var middle: [][][]u8 = core.collection_new<[][]u8>(2)
    var inner: [][]u8 = core.collection_new<[]u8>(2)
    let bytes: []u8 = core.make_u8(8)
    inner[0] = bytes
    middle[0] = inner
    outer[0] = middle
    return 0
`,
	} {
		proof, fn := collectionOptionalSourceTextIRV4(t, source)
		if err := proof.validateIR(fn); err != nil {
			t.Fatal(err)
		}
	}
}

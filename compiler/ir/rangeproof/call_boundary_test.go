package rangeproof

import (
	"strings"
	"testing"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

func checkedRangeSource(t *testing.T, source string) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "image.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{RequireMain: true})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

const imageLoop = `
module image

func pixels_at(data: []i32, length: Int) -> Int uses mem:
    var pixel: Int = 0
    var result: Int = 0
    while pixel < length:
        result = result + data[pixel]
        pixel = pixel + 1
    return result

pub func main() -> Int uses alloc, mem:
    let width: Int = 16
    var row = core.make_i32(width)
    return pixels_at(row, width)
`

func TestCallBoundaryUsesCheckedParametersAndAllocations(t *testing.T) {
	program := checkedRangeSource(t, imageLoop)
	proofs := CollectCallBoundaryLenProofs(program)
	if proof := proofs["image.pixels_at"]; len(proof.bases) != 1 || proof.bases[0] != "data" {
		t.Fatal("no length proof for the private image loop")
	}
}

func TestCallBoundaryRefusesUnstableOrOpenArguments(t *testing.T) {
	for _, tc := range []struct{ name, before, after string }{
		{"implicit export", "pub func main", "func main"},
		{
			"function value", "    return pixels_at(row, width)",
			`    let scan: fn([]i32, Int) -> Int uses mem = pixels_at
    return pixels_at(row, width) + scan(row, width)`,
		},
		{"new slice header", "    return pixels_at(row, width)", `    row = core.make_i32(1)
    return pixels_at(row, width)`},
		{"counter updated in branch", "        result = result + data[pixel]", `        if pixel == 1:
            pixel = -1
        result = result + data[pixel]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program := checkedRangeSource(t, strings.Replace(imageLoop, tc.before, tc.after, 1))
			if proof := CollectCallBoundaryLenProofs(program)["image.pixels_at"]; proof.loop != nil {
				t.Fatal("unsafe call boundary gained a length proof")
			}
		})
	}
}

const packetOffsetLoop = `
module packet

func measure(payload: []u8, index: Int) -> Int uses mem:
    return payload[index + 1]

pub func main() -> Int uses alloc, mem:
    var data = core.make_u8(8)
    var count: Int = 0
    var pos: Int = 0
    var sum: Int = 0
    while count < 2:
        sum = sum + measure(data, pos)
        count = count + 1
    return sum
`

func TestHelperOffsetRefusesLoopCarriedOffsets(t *testing.T) {
	checked := checkedRangeSource(t, packetOffsetLoop)
	if proof := CollectHelperOffsetProofs(checked)["packet.measure"]; proof.Empty() {
		t.Fatal("loop-invariant offset did not get a proof")
	}
	src := strings.Replace(packetOffsetLoop, "        count = count + 1",
		"        pos = pos + 7\n        count = count + 1", 1)
	checked = checkedRangeSource(t, src)
	if proof := CollectHelperOffsetProofs(checked)["packet.measure"]; !proof.Empty() {
		t.Fatal("loop backedge changed the offset but kept its proof")
	}
}

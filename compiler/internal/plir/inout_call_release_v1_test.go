package plir

import "testing"

func TestOwnedInoutCallReplacesCallerCleanupGeneration(t *testing.T) {
	b, _ := rawAggregateFunctionBuilderV1(t, `
struct Pair:
    left: []u8
    right: []u8
func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0
func main() -> Int uses alloc, mem:
    let src: Pair = Pair(left: make_u8(19), right: make_u8(37))
    var out: Pair = Pair(left: make_u8(7), right: make_u8(9))
    let status: Int = move(src, out)
    return out.left.len + out.right.len + status - 56
`, "main")
	fn := Function{Name: "main", ReleaseBindings: b.releaseBindings,
		Ops: b.ops, Blocks: b.blocks, CleanupPlan: b.cleanupPlan()}
	if err := verifyRawAggregateV1(b, fn); err != nil {
		t.Fatal(err)
	}
	var outgoing string
	for _, op := range b.ops {
		if op.Kind != OpCall || op.CallTarget != "move" {
			continue
		}
		consumed, produced := 0, 0
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseConsume:
				consumed++
			case ReleaseUseProduce:
				produced++
				outgoing = use.BindingID
				binding := b.releaseBindingByID[outgoing]
				if binding.ValueID != "local:out" || binding.BirthID != op.ID+":output:1" {
					t.Fatal("writeback generation overlaps the scalar result")
				}
			}
		}
		if consumed != 2 || produced != 1 {
			t.Fatalf("inout call consumes=%d produces=%d", consumed, produced)
		}
	}
	if outgoing == "" || len(fn.CleanupPlan) != 1 || fn.CleanupPlan[0].ReleaseBindingID != outgoing {
		t.Fatalf("caller cleanup must own only the returned generation: %+v", fn.CleanupPlan)
	}
}

func TestOwnedInoutCallCleanupTracksSuccessiveGenerations(t *testing.T) {
	const prefix = `
struct Pair:
    left: []u8
    right: []u8
func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0
func move_two(a: consume Pair, b: consume Pair, x: inout Pair, y: inout Pair) -> Int:
    x = a
    y = b
    return 0
func main() -> Int uses alloc, mem:
`
	for _, tc := range []struct {
		name           string
		body           string
		calls, outputs int
	}{
		{"discard-result", `
    let src = Pair(left: make_u8(1), right: make_u8(2))
    var out = Pair(left: make_u8(3), right: make_u8(4))
    move(src, out)
    return out.left.len
`, 1, 1},
		{"successive-calls", `
    let first = Pair(left: make_u8(1), right: make_u8(2))
    let second = Pair(left: make_u8(3), right: make_u8(4))
    var out = Pair(left: make_u8(5), right: make_u8(6))
    move(first, out)
    move(second, out)
    return out.left.len
`, 2, 1},
		{"two-destinations", `
    let first = Pair(left: make_u8(1), right: make_u8(2))
    let second = Pair(left: make_u8(3), right: make_u8(4))
    var out = Pair(left: make_u8(5), right: make_u8(6))
    var other = Pair(left: make_u8(7), right: make_u8(8))
    move_two(first, second, out, other)
    return out.left.len + other.right.len
`, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := rawAggregateFunctionBuilderV1(t, prefix+tc.body, "main")
			fn := Function{Name: "main", ReleaseBindings: b.releaseBindings,
				Ops: b.ops, Blocks: b.blocks, CleanupPlan: b.cleanupPlan()}
			if err := verifyRawAggregateV1(b, fn); err != nil {
				t.Fatal(err)
			}
			latest := map[string]string{}
			calls := 0
			for _, op := range b.ops {
				if op.Kind != OpCall || op.CallTarget != "move" && op.CallTarget != "move_two" {
					continue
				}
				calls++
				for _, use := range op.ReleaseUses {
					binding := b.releaseBindingByID[use.BindingID]
					if use.Role == ReleaseUseProduce {
						latest[binding.ValueID] = binding.ID
					}
				}
			}
			if calls != tc.calls || len(latest) != tc.outputs || len(fn.CleanupPlan) != tc.outputs {
				t.Fatalf("calls=%d latest=%v cleanup=%+v", calls, latest, fn.CleanupPlan)
			}
			for i, action := range fn.CleanupPlan {
				binding := b.releaseBindingByID[action.ReleaseBindingID]
				if latest[binding.ValueID] != binding.ID {
					t.Fatal("cleanup retained a superseded inout generation")
				}
				for _, prior := range b.releaseBindings {
					if prior.ValueID != binding.ValueID || prior.ID == binding.ID {
						continue
					}
					mutated := fn
					mutated.CleanupPlan = append([]CleanupAction(nil), fn.CleanupPlan...)
					mutated.CleanupPlan[i].ReleaseBindingID = prior.ID
					if err := verifyRawAggregateV1(b, mutated); err == nil {
						t.Fatal("verifier accepted cleanup of a superseded inout generation")
					}
				}
			}
		})
	}
}

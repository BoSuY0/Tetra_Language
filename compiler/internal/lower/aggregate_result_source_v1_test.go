package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/plir"
)

const aggregateResultNamedSourceV1 = `
struct Pair:
    first: []u8
    second: []u8
func produce() -> Pair uses alloc, mem:
    let value = Pair(first: make_u8(19), second: make_u8(37))
    return value
func forward() -> Pair uses alloc, mem:
    let value = produce()
    return value
func exercise() -> Int uses alloc, mem:
    let value = forward()
    return value.first.len + value.second.len - 56
func main() -> Int:
    return 0
`

func TestAggregateResultSourceV1PlansNamedTransfers(t *testing.T) {
	for name, source := range map[string]string{
		"named": aggregateResultNamedSourceV1,
		"consume-entry": strings.Replace(aggregateResultNamedSourceV1,
			"    let value = produce()\n    return value",
			"    let value = produce()\n    let result = relay(value)\n    return result\n"+
				"func relay(value: consume Pair) -> Pair uses mem:\n    return value", 1),
		"scratch-cleanup": strings.Replace(aggregateResultNamedSourceV1,
			"    let value = Pair", "    let scratch = make_u8(13)\n    let value = Pair", 1),
		"caller-consume": strings.Replace(aggregateResultNamedSourceV1,
			"    return value.first.len + value.second.len - 56",
			"    return dispose(value)\n"+
				"func dispose(value: consume Pair) -> Int uses mem:\n    drop(value)\n    return 0", 1),
	} {
		t.Run(name, func(t *testing.T) {
			checked, state := aggregateLocalSourceInputV1(t, source)
			for _, function := range state.PLIR.Funcs {
				if function.Name != "produce" && function.Name != "forward" && function.Name != "relay" {
					continue
				}
				sig := checked.FuncSigs[function.Name]
				if sig.ReleaseLifecycleUnsupported != "" || sig.ReturnReleaseDescriptor == nil {
					t.Fatalf("%s has no admitted result contract", function.Name)
				}
				transfers := 0
				for _, op := range function.Ops {
					if op.Kind != plir.OpReturn {
						continue
					}
					for _, use := range op.ReleaseUses {
						if use.Role == plir.ReleaseUseTransfer && use.LeafPath == "" &&
							use.DescriptorID == sig.ReturnReleaseDescriptor.DescriptorID {
							transfers++
						}
					}
				}
				if transfers != 1 {
					t.Fatalf("%s has %d result transfers, want one exact whole root",
						function.Name, transfers)
				}
			}
		})
	}
}

func TestAggregateResultSourceV1RejectsChangedTransfer(t *testing.T) {
	for name, mutate := range map[string]func(*plir.Operation){
		"erased":      func(op *plir.Operation) { op.ReleaseUses = nil },
		"drop":        func(op *plir.Operation) { op.ReleaseUses[0].Role = plir.ReleaseUseDrop },
		"binding":     func(op *plir.Operation) { op.ReleaseUses[0].BindingID += "-foreign" },
		"descriptor":  func(op *plir.Operation) { op.ReleaseUses[0].DescriptorID += "-foreign" },
		"partial":     func(op *plir.Operation) { op.ReleaseUses[0].LeafPath = "first" },
		"other-value": func(op *plir.Operation) { op.Inputs[0] = "local:foreign" },
		"duplicate": func(op *plir.Operation) {
			op.ReleaseUses = append(op.ReleaseUses, op.ReleaseUses[0])
		},
	} {
		for _, target := range []string{"produce", "forward"} {
			t.Run(target+"/"+name, func(t *testing.T) {
				_, state := aggregateLocalSourceInputV1(t, aggregateResultNamedSourceV1)
				changed := false
				for index := range state.PLIR.Funcs {
					fn := &state.PLIR.Funcs[index]
					if fn.Name != target {
						continue
					}
					for opIndex := range fn.Ops {
						op := &fn.Ops[opIndex]
						if op.Kind == plir.OpReturn && len(op.ReleaseUses) == 1 {
							mutate(op)
							changed = true
						}
					}
				}
				if !changed {
					t.Fatal("missing result transfer mutation target")
				}
				if err := plir.VerifyProgram(state.PLIR); err == nil {
					t.Fatal("changed result transfer passed independent PLIR verification")
				}
			})
		}
	}
}

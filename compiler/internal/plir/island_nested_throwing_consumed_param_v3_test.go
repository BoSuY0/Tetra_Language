package plir

import (
	"strings"
	"testing"
)

const nestedThrowingConsumedCallerSourceV3 = `enum Inner:
    case empty
    case held(island, []u8)
enum Failure:
    case bad
func take(value: consume Inner?, fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner, heap):
                var first: []u8 = core.island_make_u8(owner, 1)
                var second: []u8 = core.island_make_u8(owner, 1)
                first[0] = 3
                second[0] = 4
                if fail:
                    throw Failure.bad
                return second[0]
            case Inner.empty:
                return 0
        return 0
func held(fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(64), core.make_u8(3))
        let result: Int = try take(value, fail)
        return result
func absent() -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        let result: Int = try take(value, false)
        return result
func empty() -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.empty
        let result: Int = try take(value, false)
        return result
func main() -> Int:
    return 0
`

func TestNestedThrowingConsumedParamScalarTryCFGV3(t *testing.T) {
	prog := dataflowBlockLocalProgram(t, nestedThrowingConsumedCallerSourceV3, true)
	if err := VerifyProgram(prog); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		consumes int
	}{
		{"held", 2}, {"absent", 0}, {"empty", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var fn *Function
			for index := range prog.Funcs {
				if prog.Funcs[index].Name == tc.name {
					fn = &prog.Funcs[index]
				}
			}
			if fn == nil || fn.ReleaseUnsupported != nil {
				t.Fatalf("scalar throwing caller lacks canonical release: %+v", fn)
			}
			var call *Operation
			ops := make(map[string]Operation, len(fn.Ops))
			blocks := make(map[string]BasicBlock, len(fn.Blocks))
			for index := range fn.Ops {
				op := &fn.Ops[index]
				ops[op.ID] = *op
				if op.Kind == OpCall && op.CallTarget == "take" {
					if call != nil {
						t.Fatal("duplicate consuming call")
					}
					call = op
				}
			}
			for _, block := range fn.Blocks {
				blocks[block.ID] = block
			}
			if call == nil || call.CallDispatch != CallDispatchDirect || call.CallNoUnwind ||
				len(call.CallArgDirectLocalsV2) != 2 || call.CallArgDirectLocalsV2[0] != "value" ||
				len(call.ReleaseUses) != tc.consumes || len(call.Outputs) != 1 ||
				call.Outputs[0] != valueID(ValueLocal, "result") {
				t.Fatalf("scalar try call lost root/result transfer: %+v", call)
			}
			for _, use := range call.ReleaseUses {
				if use.Role != ReleaseUseConsume || use.BindingID == "" || use.DescriptorID == "" {
					t.Fatalf("call has an unauthenticated consume: %+v", use)
				}
			}
			callBlock := blocks[call.Block]
			if len(callBlock.Succs) != 2 {
				t.Fatalf("call successors=%v", callBlock.Succs)
			}
			errorCount, successCount := 0, 0
			for _, next := range callBlock.Succs {
				block := blocks[next]
				if strings.HasPrefix(next, "try_error:") {
					errorCount++
					if len(block.Ops) != 1 || ops[block.Ops[0]].Kind != OpThrow ||
						len(ops[block.Ops[0]].Inputs) != 1 ||
						ops[block.Ops[0]].Inputs[0] != "$try_error" ||
						len(ops[block.Ops[0]].ReleaseUses) != 0 {
						t.Fatalf("error edge read/released success result: %+v", block)
					}
				} else if strings.HasPrefix(next, "try_success:") {
					successCount++
					foundReturn := false
					for _, id := range block.Ops {
						foundReturn = foundReturn || ops[id].Kind == OpReturn
					}
					if !foundReturn {
						t.Fatalf("success edge lost scalar return: %+v", block)
					}
				}
			}
			if errorCount != 1 || successCount != 1 {
				t.Fatalf("try continuations=%v", callBlock.Succs)
			}
		})
	}
}

func TestNestedThrowingConsumedParamScalarTryMutationsV3(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Function) bool
	}{
		{"missing-active-leaf", func(fn *Function) bool {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpCall && fn.Ops[index].CallTarget == "take" {
					fn.Ops[index].ReleaseUses = fn.Ops[index].ReleaseUses[:1]
					return true
				}
			}
			return false
		}},
		{"missing-all-active-leaves", func(fn *Function) bool {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpCall && fn.Ops[index].CallTarget == "take" {
					fn.Ops[index].ReleaseUses = nil
					return true
				}
			}
			return false
		}},
		{"wrong-root", func(fn *Function) bool {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpCall && fn.Ops[index].CallTarget == "take" {
					fn.Ops[index].CallArgDirectLocalsV2[0] = "other"
					return true
				}
			}
			return false
		}},
		{"duplicate-active-leaf", func(fn *Function) bool {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpCall && fn.Ops[index].CallTarget == "take" {
					fn.Ops[index].ReleaseUses = append(fn.Ops[index].ReleaseUses,
						fn.Ops[index].ReleaseUses[0])
					return true
				}
			}
			return false
		}},
		{"rebound-active-leaf", func(fn *Function) bool {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpCall && fn.Ops[index].CallTarget == "take" {
					fn.Ops[index].ReleaseUses[1].BindingID =
						fn.Ops[index].ReleaseUses[0].BindingID
					return true
				}
			}
			return false
		}},
		{"duplicate-leaf-descriptor", func(fn *Function) bool {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpCall && fn.Ops[index].CallTarget == "take" {
					fn.Ops[index].ReleaseUses[1].DescriptorID =
						fn.Ops[index].ReleaseUses[0].DescriptorID
					for binding := range fn.ReleaseBindings {
						if fn.ReleaseBindings[binding].ID == fn.Ops[index].ReleaseUses[1].BindingID {
							fn.ReleaseBindings[binding].DescriptorID = fn.Ops[index].ReleaseUses[1].DescriptorID
						}
					}
					return true
				}
			}
			return false
		}},
		{"swapped-leaf-descriptors", func(fn *Function) bool {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpCall && fn.Ops[index].CallTarget == "take" {
					uses := fn.Ops[index].ReleaseUses
					uses[0].DescriptorID, uses[1].DescriptorID =
						uses[1].DescriptorID, uses[0].DescriptorID
					for binding := range fn.ReleaseBindings {
						for _, use := range uses {
							if fn.ReleaseBindings[binding].ID == use.BindingID {
								fn.ReleaseBindings[binding].DescriptorID = use.DescriptorID
							}
						}
					}
					return true
				}
			}
			return false
		}},
		{"error-reuses-old-leaf", func(fn *Function) bool {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpThrow && len(fn.Ops[index].Inputs) == 1 &&
					fn.Ops[index].Inputs[0] == "$try_error" {
					fn.Ops[index].Inputs = append(fn.Ops[index].Inputs,
						valueID(ValueLocal, "value.value.held.0"))
					return true
				}
			}
			return false
		}},
		{"success-reuses-old-leaf", func(fn *Function) bool {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpReturn {
					fn.Ops[index].Inputs = append(fn.Ops[index].Inputs,
						valueID(ValueLocal, "value.value.held.0"))
					return true
				}
			}
			return false
		}},
		{"missing-error-edge", func(fn *Function) bool {
			for index := range fn.Blocks {
				if len(fn.Blocks[index].Succs) != 2 {
					continue
				}
				for slot, next := range fn.Blocks[index].Succs {
					if strings.HasPrefix(next, "try_error:") {
						fn.Blocks[index].Succs = append(fn.Blocks[index].Succs[:slot],
							fn.Blocks[index].Succs[slot+1:]...)
						return true
					}
				}
			}
			return false
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := dataflowBlockLocalProgram(t, nestedThrowingConsumedCallerSourceV3, true)
			changed := false
			for index := range prog.Funcs {
				if prog.Funcs[index].Name == "held" {
					changed = tc.edit(&prog.Funcs[index])
				}
			}
			if !changed {
				t.Fatal("mutation did not reach held caller")
			}
			if err := VerifyProgram(prog); err == nil {
				t.Fatal("changed consume or try edge passed PLIR verification")
			}
		})
	}
}

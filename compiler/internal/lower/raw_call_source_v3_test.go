package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const rawOwnerCallSourceV3 = `
func accept(v: consume raw.Allocation, a: consume raw.Allocator, m: cap.mem) -> Int uses mem:
    unsafe:
        let result = core.free_raw(v, m)
        drop(result)
    return 0
func worker() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let m = core.cap_mem()
        let a = core.memrt_allocator(m)
        let v = try core.allocate_raw(raw.Layout{bytes: 19, alignment: 8}, a, m)
        let answer = accept(v, a, m)
        return answer
func main() -> Int:
    return 0
`

func TestRawOwnerCallSourceV3(t *testing.T) {
	result := lowerRawAllocationTextV1(t, rawOwnerCallSourceV3)
	fn := findIRFuncByName(t, result.Program.Funcs, "worker")
	for _, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != "accept" {
			continue
		}
		if instr.ArgSlots != 10 || instr.RetSlots != 1 || len(instr.ReleaseConsumePlans) != 2 ||
			instr.HasOwnerToken || instr.HasConsumeOwnerToken {
			t.Fatalf("call lost its exact owner transport: %+v", instr)
		}
		return
	}
	t.Fatal("missing source owner call")
}

func TestRawOwnerCallSourceV3RejectsForgedTransport(t *testing.T) {
	for _, mutation := range []string{"callee", "width", "result-width", "hidden-word",
		"hidden-marker", "argument-word", "uncleared-word", "wrong-clear-local", "missing-clear",
		"missing-consume", "duplicate-consume", "swapped-consumes", "token",
		"post-call-read", "post-call-write", "call-after-return"} {
		t.Run(mutation, func(t *testing.T) {
			result := lowerRawAllocationTextV1(t, rawOwnerCallSourceV3)
			fn := findIRFuncByName(t, result.Program.Funcs, "worker")
			f := result.releaseVerifier.function("worker")
			call := -1
			for i, instr := range fn.Instrs {
				if instr.Kind == ir.IRCall && instr.Name == "accept" {
					call = i
				}
			}
			if call < 0 {
				t.Fatal("missing owner call")
			}
			group := f.rawCallGroupsV3[fn.Instrs[call].ReleaseConsumePlans[0].PlanID]
			start := call + 1 - len(group.instrs)
			binding := f.bindings[group.consumed[0]]
			switch mutation {
			case "callee":
				fn.Instrs[call].Name = "other"
			case "width":
				fn.Instrs[call].ArgSlots--
			case "result-width":
				fn.Instrs[call].RetSlots++
			case "hidden-word":
				fn.Instrs[start].Local = 1
			case "hidden-marker":
				fn.UsesInheritedMemoryBindingV3 = false
			case "argument-word":
				fn.Instrs[start+2].Local++
			case "uncleared-word":
				fn.Instrs[start+10].ImmU64 = 1
			case "wrong-clear-local":
				fn.Instrs[start+11].Local++
			case "missing-clear":
				fn.Instrs = append(fn.Instrs[:start+10], fn.Instrs[start+12:]...)
			case "missing-consume":
				fn.Instrs[call].ReleaseConsumePlans = nil
			case "duplicate-consume":
				fn.Instrs[call].ReleaseConsumePlans[1] = fn.Instrs[call].ReleaseConsumePlans[0]
			case "swapped-consumes":
				refs := fn.Instrs[call].ReleaseConsumePlans
				refs[0], refs[1] = refs[1], refs[0]
			case "token":
				fn.Instrs[call].HasConsumeOwnerToken = true
			case "post-call-read", "post-call-write":
				kind := ir.IRLoadLocal
				if mutation == "post-call-write" {
					kind = ir.IRStoreLocal
				}
				injected := ir.IRInstr{Kind: kind, Local: binding.local}
				fn.Instrs = append(fn.Instrs[:call+1], append([]ir.IRInstr{injected}, fn.Instrs[call+1:]...)...)
			case "call-after-return":
				injected := ir.IRInstr{Kind: ir.IRReturn}
				fn.Instrs = append(fn.Instrs[:start], append([]ir.IRInstr{injected}, fn.Instrs[start:]...)...)
			}
			if f.validateIR(fn) == nil {
				t.Fatal("forged source-call transport passed the canonical IR proof")
			}
		})
	}
}

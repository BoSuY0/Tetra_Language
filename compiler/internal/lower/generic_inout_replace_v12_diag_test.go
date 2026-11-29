package lower

import "testing"

const genericInoutReplaceLoweringSourceV12 = `struct Box<T>:
    value: T
func install<T>(box: inout Box<T>, value: consume T) -> Int:
    box.value = value
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var box: Box<String> = Box<String>(value: "old".copy())
    let replacement: String = "newer".copy()
    let status: Int = install(box, replacement)
    return status + box.value.len - 5
func main() -> Int:
    return 0
`

func TestGenericInoutReplaceLowerDiagV12(t *testing.T) {
	checked, schedule, program := lowerGenericOwnedProgramV12(
		t, genericInoutReplaceLoweringSourceV12, "generic-inout-replace-lowering-v12.tetra",
	)
	for _, fn := range checked.Funcs {
		if fn.Name == "install__T_str" {
			t.Logf("checked=%#v sig=%#v", fn, checked.FuncSigs[fn.Name])
		}
	}
	for _, name := range []string{"install__T_str", "step"} {
		functionSchedule := schedule.functions[name]
		for _, binding := range functionSchedule.bindings {
			token, present := functionSchedule.tokenLocals[binding.tokenValueID]
			t.Logf("binding %s id=%s local=%s/%d entry=%v token=%s/%d/%v",
				name, binding.binding.ID, binding.localName, binding.local, binding.entry,
				binding.tokenValueID, token, present)
		}
		fn := findIRFuncByName(t, program.Funcs, name)
		for index, instr := range fn.Instrs {
			t.Logf("ir %s[%d] kind=%d local=%d name=%s owner=%d/%v consume=%d/%v "+
				"plan=%s/%s cp=%s/%s pp=%s/%s tp=%s/%s",
				name, index, instr.Kind, instr.Local, instr.Name,
				instr.OwnerTokenLocal, instr.HasOwnerToken,
				instr.ConsumeOwnerTokenLocal, instr.HasConsumeOwnerToken,
				instr.ReleasePlan.Role, instr.ReleasePlan.BindingID,
				instr.ReleaseConsumePlan.Role, instr.ReleaseConsumePlan.BindingID,
				instr.ReleaseProducePlan.Role, instr.ReleaseProducePlan.BindingID,
				instr.ReleaseTransferPlan.Role, instr.ReleaseTransferPlan.BindingID)
		}
	}
}

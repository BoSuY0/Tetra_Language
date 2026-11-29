package plir

import (
	"strings"
	"testing"
)

const ownedStringMatchResultSourceV17 = `enum Choice:
    case left
    case right
func pick(c: Choice) -> String uses alloc, mem:
    let s: String = match c:
    case Choice.left:
        "a".copy()
    case Choice.right:
        "bb".copy()
    return s
func main() -> Int uses alloc, mem:
    let s: String = pick(Choice.right)
    return s.len - 2
`

// TestOwnedStringMatchLetReturnTransfersV17 proves a match-let String that
// becomes the owned String result gives its function a return descriptor, so
// the caller binds the result and releases it at scope end. Without the
// descriptor the caller never released the String and teardown raised
// MEMRT2011.
func TestOwnedStringMatchLetReturnTransfersV17(t *testing.T) {
	program, err := ownedStringProgramV16(t, ownedStringMatchResultSourceV17)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	pick := ownedStringFunctionV16(t, program, "pick")
	if pick.Summary == nil || pick.Summary.ReturnReleaseDescriptor == nil {
		t.Fatalf("pick summary has no return release descriptor: %+v", pick.Summary)
	}
	descriptor := pick.Summary.ReturnReleaseDescriptor.DescriptorID
	births, transfers := 0, 0
	for _, op := range pick.Ops {
		for _, use := range op.ReleaseUses {
			switch {
			case op.Kind == OpAllocIntent && use.Role == ReleaseUseProduce:
				births++
			case op.Kind == OpReturn && use.Role == ReleaseUseTransfer:
				transfers++
			}
		}
	}
	if births != 2 || transfers != 1 {
		t.Fatalf("pick births=%d transfers=%d, want 2 and 1", births, transfers)
	}
	main := ownedStringFunctionV16(t, program, "main")
	binding := ""
	for _, op := range main.Ops {
		if op.Kind != OpCall || !strings.HasSuffix(op.CallTarget, "pick") {
			continue
		}
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				binding = use.BindingID
			}
		}
	}
	if binding == "" {
		t.Fatal("main binds no release owner for the pick result")
	}
	released := false
	for _, action := range main.CleanupPlan {
		if action.Kind == "owned_value" && action.OwnerPath == "s" &&
			action.ReleaseBindingID == binding && action.ReleaseDescriptorID == descriptor {
			released = true
		}
	}
	if !released {
		t.Fatalf("main cleanup %+v does not release %s", main.CleanupPlan, binding)
	}
}

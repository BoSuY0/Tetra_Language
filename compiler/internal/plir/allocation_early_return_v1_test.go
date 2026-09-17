package plir

import "testing"

const allocationEarlyReturnSourceV1 = `
func branch(size: Int, early: Bool) -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(size)
    if early:
        return bytes.len
    return bytes.len + 1

func main() -> Int:
    return 0
`

func TestCanonicalAllocationEarlyReturnV1RequiresEveryTerminalCleanup(t *testing.T) {
	for name, mutate := range map[string]func(*Function){
		"missing-cleanup": func(fn *Function) { fn.CleanupPlan = fn.CleanupPlan[:1] },
		"duplicate-cleanup": func(fn *Function) {
			fn.CleanupPlan[1].Source = fn.CleanupPlan[0].Source
		},
		"missing-edge": func(fn *Function) { fn.Blocks[0].Succs = fn.Blocks[0].Succs[:1] },
		"terminal-backedge": func(fn *Function) {
			fn.Blocks[1].Succs = []string{fn.Blocks[0].ID}
		},
		"duplicate-entry":         func(fn *Function) { fn.Blocks[1].Entry = true },
		"missing-exit":            func(fn *Function) { fn.Blocks[1].Exit = false },
		"premature-exit":          func(fn *Function) { fn.Blocks[0].Exit = true },
		"missing-reciprocal-edge": func(fn *Function) { fn.Blocks[1].Preds = nil },
		"misbound-operation":      func(fn *Function) { fn.Ops[2].Block = fn.Blocks[0].ID },
		"duplicate-membership":    func(fn *Function) { fn.Blocks[2].Ops = fn.Blocks[1].Ops },
		"wrong-cleanup-owner":     func(fn *Function) { fn.CleanupPlan[0].OwnerPath = "alias" },
		"missing-owner-value":     func(fn *Function) { fn.Values = nil },
		"escaping-value": func(fn *Function) {
			for i := range fn.Values {
				if fn.Values[i].ID == fn.ReleaseBindings[0].ValueID {
					fn.Values[i].Escape = EscapeReturn
				}
			}
		},
		"late-produce": func(fn *Function) {
			fn.Blocks[0].Ops[0], fn.Blocks[0].Ops[1] = fn.Blocks[0].Ops[1], fn.Blocks[0].Ops[0]
		},
		"owner-escape": func(fn *Function) {
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpReturn {
					fn.Ops[i].Inputs = []string{"bytes"}
					break
				}
			}
		},
		"return-replaced-by-call": func(fn *Function) {
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpReturn {
					fn.Ops[i].Kind = OpCall
					break
				}
			}
		},
		"duplicate-operation": func(fn *Function) { fn.Ops = append(fn.Ops, fn.Ops[0]) },
	} {
		t.Run(name, func(t *testing.T) {
			prog := releaseLifecycleProgram(t, allocationEarlyReturnSourceV1)
			index := findPLIRFunctionIndex(t, prog, "branch")
			fn := &prog.Funcs[index]
			if fn.ReleaseUnsupported != nil || !ReleaseLifecycleHasCanonicalAllocationEarlyReturnV1(*fn) {
				t.Fatalf("valid early return was not admitted: %#v", *fn)
			}
			mutate(fn)
			var err error
			fn.CleanupDigest, err = CleanupPlanDigest(fn.CleanupPlan)
			if err != nil {
				t.Fatal(err)
			}
			if ReleaseLifecycleHasCanonicalAllocationEarlyReturnV1(*fn) {
				t.Fatal("early-return proof accepted a changed lifetime or CFG")
			}
			if err := VerifyProgram(prog); err == nil {
				t.Fatal("program verifier accepted a changed early-return lifetime")
			}
		})
	}
}

func TestAllocationLengthPathV1RejectsUnknownExpressions(t *testing.T) {
	for _, path := range []string{"bytes.len", "0", "bytes.len + 1", "1 - bytes.len + 2"} {
		if !allocationLengthPathV1(path, "bytes") {
			t.Fatalf("rejected %q", path)
		}
	}
	for _, path := range []string{
		"", "bytes", "bytes.ptr", "alias.len", "bytes.len()", "call(bytes)",
		"bytes.len + bytes", "bytes.len * 2", "bytes.len +", "bytes.len + + 1",
		"bytes.len  + 1", "bytes.len + 9223372036854775808", "0x1", "01",
	} {
		if allocationLengthPathV1(path, "bytes") {
			t.Fatalf("accepted %q", path)
		}
	}
}

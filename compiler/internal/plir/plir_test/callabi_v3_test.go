package plir_test

import (
	"strings"
	"testing"

	. "tetra_language/compiler/internal/plir"
)

func TestCallABIV3PLIRBindsProgramSummaryAndDirectCallIdentity(t *testing.T) {
	checked := checkedProgram(t, `
func helper(value: Int) -> Int
uses mem:
    return value

func main() -> Int
uses mem:
    return helper(7)
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if prog.Schema != PLIRSchemaV3 ||
		prog.MemoryCallABI != MemoryCallABIContractV3 {
		t.Fatalf("program CallABI identity = %#v", prog)
	}
	helper := findFunction(t, prog, "helper")
	if helper.Summary == nil || !helper.Summary.RequiresMemDomain ||
		helper.Summary.MemoryCallABIContract != MemoryCallABIContractV3 ||
		helper.Summary.ContractDigest == "" ||
		helper.Summary.LogicalCallABIDigest == "" {
		t.Fatalf("helper CallABI summary = %#v", helper.Summary)
	}
	main := findFunction(t, prog, "main")
	var call *Operation
	for index := range main.Ops {
		if main.Ops[index].Kind == OpCall && main.Ops[index].CallTarget == "helper" {
			call = &main.Ops[index]
			break
		}
	}
	if call == nil {
		t.Fatalf("main missing helper call: %#v", main.Ops)
	}
	if !call.RequiresMemDomain ||
		call.CallContractDigest != helper.Summary.ContractDigest ||
		call.MemoryCallABIContract != helper.Summary.MemoryCallABIContract ||
		call.LogicalCallABIDigest != helper.Summary.LogicalCallABIDigest {
		t.Fatalf("direct call identity = %#v; helper = %#v", call, helper.Summary)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestCallABIV3PLIRBindsIndirectCallableTypeIdentity(t *testing.T) {
	checked := checkedProgram(t, `
func touch(view: inout []i32) -> Int
uses mem:
    return view.len

func invoke(view: inout []i32, cb: fn(inout []i32) -> Int uses mem) -> Int
uses mem:
    return cb(view)

func main() -> Int
uses alloc, mem:
    var values: []i32 = make_i32(1)
    return invoke(values, touch)
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	invoke := findFunction(t, prog, "invoke")
	var call *Operation
	for index := range invoke.Ops {
		if invoke.Ops[index].Kind == OpCall &&
			invoke.Ops[index].CallDispatch == CallDispatchIndirect {
			call = &invoke.Ops[index]
			break
		}
	}
	if call == nil || !call.RequiresMemDomain ||
		call.CallContractDigest == "" || call.LogicalCallABIDigest == "" ||
		call.MemoryCallABIContract != MemoryCallABIContractV3 {
		t.Fatalf("indirect CallABI identity = %#v", call)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestCallABIV3PLIRRejectsStaleOrSubstitutedIdentity(t *testing.T) {
	checked := checkedProgram(t, `
func helper(value: Int) -> Int
uses mem:
    return value

func main() -> Int
uses mem:
    return helper(7)
`)
	base, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	tests := []struct {
		name string
		edit func(*Program)
		want string
	}{
		{
			name: "stale schema",
			edit: func(prog *Program) { prog.Schema = PLIRSchemaV2 },
			want: "program schema",
		},
		{
			name: "missing program contract",
			edit: func(prog *Program) { prog.MemoryCallABI = "" },
			want: "Memory CallABI",
		},
		{
			name: "substituted call digest",
			edit: func(prog *Program) {
				for fnIndex := range prog.Funcs {
					for opIndex := range prog.Funcs[fnIndex].Ops {
						op := &prog.Funcs[fnIndex].Ops[opIndex]
						if op.Kind == OpCall && op.RequiresMemDomain {
							op.LogicalCallABIDigest = "sha256:" + strings.Repeat("0", 64)
							return
						}
					}
				}
			},
			want: "logical CallABI digest",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog := cloneProgramForCallABIV3Test(base)
			tt.edit(prog)
			err := VerifyProgram(prog)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("VerifyProgram error = %v, want %q", err, tt.want)
			}
		})
	}
}

func cloneProgramForCallABIV3Test(in *Program) *Program {
	out := *in
	out.Funcs = append([]Function(nil), in.Funcs...)
	for fnIndex := range out.Funcs {
		out.Funcs[fnIndex].Ops = append([]Operation(nil), in.Funcs[fnIndex].Ops...)
	}
	return &out
}

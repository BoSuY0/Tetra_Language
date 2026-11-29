package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const enumInoutPreludeV13 = `enum Packet:
    case bytes([]u8)
    case empty
struct Outer:
    packet: Packet
    marks: []i32
func replace(value: inout Packet) -> Int uses alloc, mem:
    value = Packet.bytes(core.make_u8(32))
    return 0
func measure(value: consume Outer) -> Int:
    return value.marks.len
`

const enumInoutMainV13 = `func main() -> Int:
    return 0
`

func buildEnumInoutPLIRV13(t *testing.T, src string) (*Program, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(src), "enum_inout_v13.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true})
	if err != nil {
		t.Fatal(err)
	}
	return FromCheckedProgram(checked)
}

func enumInoutFunctionV13(t *testing.T, program *Program, name string) Function {
	t.Helper()
	for _, fn := range program.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("missing PLIR function %q", name)
	return Function{}
}

func enumInoutBindingV13(fn Function, id string) (ReleaseBindingV1, bool) {
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == id {
			return binding, true
		}
	}
	return ReleaseBindingV1{}, false
}

// The caller lends the live payload leaf and takes the written-back leaf
// at the same path, under the same leaf descriptor.
func TestEnumInoutAggregateTransferV13CallerWriteback(t *testing.T) {
	program, err := buildEnumInoutPLIRV13(t, enumInoutPreludeV13+
		`func step(i: Int) -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(64))
    return replace(value)
`+enumInoutMainV13)
	if err != nil {
		t.Fatal(err)
	}
	step := enumInoutFunctionV13(t, program, "step")
	consumed, produced := 0, 0
	for _, op := range step.Ops {
		if op.Kind != OpCall {
			continue
		}
		for _, use := range op.ReleaseUses {
			binding, found := enumInoutBindingV13(step, use.BindingID)
			if !found || binding.TypeName != "[]u8" ||
				!strings.HasSuffix(binding.ValueID, "value.bytes.0") {
				t.Fatalf("call use %+v names an unexpected binding %+v", use, binding)
			}
			switch use.Role {
			case ReleaseUseConsume:
				consumed++
			case ReleaseUseProduce:
				produced++
			}
		}
	}
	if consumed != 1 || produced != 1 {
		t.Fatalf("writeback call consumed %d and produced %d leaves", consumed, produced)
	}
}

// A caller that holds no owner leaf has nothing exact to lend: the enum's
// case is unknown after the call, so the layout refusal stays.
func TestEnumInoutAggregateTransferV13CallerWithoutLeafKeepsRefusal(t *testing.T) {
	_, err := buildEnumInoutPLIRV13(t, enumInoutPreludeV13+
		`func step(i: Int) -> Int uses alloc, mem:
    var value: Packet = Packet.empty
    return replace(value)
`+enumInoutMainV13)
	if err == nil || !strings.Contains(err.Error(), "unsupported inout allocation layout") {
		t.Fatalf("caller without a live leaf: err = %v", err)
	}
}

// A consumed struct hands each live leaf over in descriptor order.
func TestEnumInoutAggregateTransferV13GuardedStructClaims(t *testing.T) {
	program, err := buildEnumInoutPLIRV13(t, enumInoutPreludeV13+
		`func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 4
`+enumInoutMainV13)
	if err != nil {
		t.Fatal(err)
	}
	step := enumInoutFunctionV13(t, program, "step")
	types := map[string]bool{}
	for _, op := range step.Ops {
		if op.Kind != OpCall {
			continue
		}
		for _, use := range op.ReleaseUses {
			binding, found := enumInoutBindingV13(step, use.BindingID)
			if !found || use.Role != ReleaseUseConsume {
				t.Fatalf("consume call has unexpected use %+v", use)
			}
			types[binding.TypeName] = true
		}
	}
	if len(types) != 2 || !types["[]u8"] || !types["[]i32"] {
		t.Fatalf("consume call claims leaf types %v", types)
	}
}

// The callee drops the lent enum once at the overwrite and writes back only
// the fresh leaf, so the caller's single token lane holds one generation.
func TestEnumInoutAggregateTransferV13CalleeDropsLentValue(t *testing.T) {
	program, err := buildEnumInoutPLIRV13(t, enumInoutPreludeV13+enumInoutMainV13)
	if err != nil {
		t.Fatal(err)
	}
	replace := enumInoutFunctionV13(t, program, "replace")
	const root = "binding:replace:param:0"
	dropped, returned := 0, 0
	for _, op := range replace.Ops {
		for _, use := range op.ReleaseUses {
			switch {
			case op.Kind == OpRelease && use.BindingID == root && use.Role == ReleaseUseDrop:
				dropped++
			case op.Kind == OpReturn && use.BindingID == root:
				t.Fatalf("return still writes back the lent value: %+v", use)
			case op.Kind == OpReturn && use.Role == ReleaseUseTransfer:
				binding, found := enumInoutBindingV13(replace, use.BindingID)
				if !found || binding.TypeName != "[]u8" ||
					!strings.HasSuffix(binding.ValueID, "value.bytes.0") {
					t.Fatalf("return transfers unexpected binding %+v", binding)
				}
				returned++
			}
		}
	}
	if dropped != 1 || returned != 1 {
		t.Fatalf("callee dropped the lent value %d times and wrote back %d leaves",
			dropped, returned)
	}
}

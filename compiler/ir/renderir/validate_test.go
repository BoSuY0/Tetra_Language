package renderir

import (
	"strings"
	"testing"
)

func fragment() Kernel {
	return Kernel{
		Name: "shade", Stage: Fragment, Outputs: []Type{Vec4},
		Body: Block{
			Instructions: []Instruction{
				{Op: Const, ID: 1, Type: F32, Imm: 0x3f800000},
				{Op: Compose, ID: 2, Type: Vec4, Args: []Value{1, 1, 1, 1}},
			},
			Return: &Return{Values: []Value{2}},
		},
	}
}

func TestRenderIRRejectsMalformedKernels(t *testing.T) {
	if err := ValidateKernel(fragment()); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, want string
		change     func(*Kernel)
	}{
		{"future value", "not defined", func(k *Kernel) { k.Body.Instructions[1].Args[0] = 3 }},
		{"wrong type", "does not accept", func(k *Kernel) { k.Body.Instructions[0].Type = I32 }},
		{"unknown operation", "does not accept", func(k *Kernel) {
			k.Body.Instructions[1].Op = "print"
		}},
		{"redefined value", "duplicate result", func(k *Kernel) { k.Body.Instructions[1].ID = 1 }},
		{"missing return", "without a return", func(k *Kernel) { k.Body.Return = nil }},
		{"wrong output", "one vec4 color", func(k *Kernel) { k.Outputs[0] = Vec3 }},
		{"unknown builtin", "invalid or duplicate", func(k *Kernel) {
			k.Inputs = []Input{{Name: "bad", Type: Vec4, Builtin: GlobalID}}
		}},
		{"duplicate slot", "duplicate uniform binding", func(k *Kernel) {
			k.Bindings = []Binding{
				{Name: "x", Type: F32, Kind: Uniform},
				{Name: "y", Type: U32, Kind: Uniform},
			}
		}},
		{"misaligned push constant", "invalid push constant", func(k *Kernel) {
			k.PushConstants = []PushConstant{{Name: "value", Type: Vec4, Offset: 4}}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			k := fragment()
			test.change(&k)
			if err := ValidateKernel(k); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}

func TestRenderIRPassLinksInterfaceAndResources(t *testing.T) {
	v, f := fragment(), fragment()
	v.Stage, v.Name = Vertex, "vertices"
	v.Outputs = []Type{Vec4, Vec4}
	v.Body.Return.Values = []Value{2, 2}
	f.Inputs = []Input{{Name: "color", Type: Vec4, Location: 0}}
	v.Bindings = []Binding{{Name: "data", Type: Vec4, Kind: Uniform}}
	f.Bindings = []Binding{{Name: "settings", Type: Vec4, Kind: Uniform}}
	module := Module{
		Kernels: []Kernel{v, f},
		Passes:  []PassSignature{{Name: "paint", Vertex: v.Name, Fragment: f.Name, Color: RGBA8Unorm}},
	}
	if err := Validate(module); err != nil {
		t.Fatal(err)
	}
	f.Inputs[0].Type = Vec3
	if err := Validate(module); err == nil || !strings.Contains(err.Error(), "vertex location") {
		t.Fatalf("did not reject mismatched varyings: %v", err)
	}
	f.Inputs[0].Type = Vec4
	f.Bindings[0].Type = Vec3
	if err := Validate(module); err == nil || !strings.Contains(err.Error(), "incompatible binding") {
		t.Fatalf("did not reject mismatched bindings: %v", err)
	}
}

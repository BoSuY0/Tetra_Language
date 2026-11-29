package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestDirectNamedOwnedFunctionValueV12(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "consume",
			source: `
func sink(value: consume []u8) -> Int:
    return value.len

func main() -> Int uses alloc, mem:
    let callback: fn(consume []u8) -> Int = sink
    let value: []u8 = core.make_u8(4)
    return callback(value) - 4
`,
		},
		{
			name: "return",
			source: `
func make_bytes() -> []u8 uses alloc, mem:
    return core.make_u8(4)

func main() -> Int uses alloc, mem:
    let producer: fn() -> []u8 uses alloc, mem = make_bytes
    let value: []u8 = producer()
    return value.len - 4
`,
		},
		{
			name: "aggregate consume",
			source: `
struct Box:
    data: []u8

func sink(value: consume Box) -> Int:
    return value.data.len

func main() -> Int uses alloc, mem:
    let callback: fn(consume Box) -> Int = sink
    let value: Box = Box(data: core.make_u8(4))
    return callback(value) - 4
`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if _, err := Check(program); err != nil {
				t.Fatalf("Check: %v", err)
			}
		})
	}
}

func TestDirectNamedOwnedFunctionValueV12KeepsDynamicTargetsIndirect(t *testing.T) {
	base := LocalInfo{
		FunctionTypeValue:       true,
		FunctionValue:           "sink",
		FunctionParamTypes:      []string{"[]u8"},
		FunctionParamOwnership:  []string{"consume"},
		FunctionReturnType:      "i32",
		FunctionReturnOwnership: "",
	}
	tests := []struct {
		name   string
		mutate func(*LocalInfo)
	}{
		{name: "mutable", mutate: func(info *LocalInfo) { info.Mutable = true }},
		{name: "parameter", mutate: func(info *LocalInfo) { info.FunctionParamName = "cb" }},
		{name: "generic", mutate: func(info *LocalInfo) { info.GenericFunctionValue = true }},
		{name: "handle", mutate: func(info *LocalInfo) { info.FunctionHandleValue = true }},
		{name: "enum payload", mutate: func(info *LocalInfo) { info.FunctionEnumPayload = true }},
		{
			name: "capture",
			mutate: func(info *LocalInfo) {
				info.FunctionCaptures = []frontend.ClosureCapture{{}}
			},
		},
		{name: "unknown", mutate: func(info *LocalInfo) { info.FunctionValue = "" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			info := base
			test.mutate(&info)
			if directNamedOwnedFunctionValueV12(info, nil) {
				t.Fatal("dynamic function value must keep the indirect boundary")
			}
		})
	}
}

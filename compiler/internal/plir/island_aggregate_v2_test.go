package plir

import "testing"

func TestIslandAggregateConsumedBindingsV2(t *testing.T) {
	for _, test := range []struct {
		name, fields string
		want         map[string]string
		tokens       int
	}{
		{"islands", "first: island\n    marker: Int\n    second: island",
			map[string]string{"param:box.first": "island", "param:box.second": "island"}, 0},
		{"mixed", "bytes: []u8\n    owner: island",
			map[string]string{"param:box.bytes": "[]u8", "param:box.owner": "island"}, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := dataflowBlockLocalProgram(t, `
struct Box:
    `+test.fields+`
func dispose(box: consume Box) -> Int:
    drop(box)
    return 0
func main() -> Int:
    return 0
`, true)
			fn := findPLIRFunction(t, program, "dispose")
			if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != len(test.want) {
				t.Fatalf("aggregate bindings: unsupported=%+v bindings=%+v",
					fn.ReleaseUnsupported, fn.ReleaseBindings)
			}
			for _, binding := range fn.ReleaseBindings {
				if want, ok := test.want[binding.ValueID]; !ok || want != binding.TypeName {
					t.Fatalf("unexpected leaf binding: %+v", binding)
				}
			}
			tokens := 0
			for _, value := range fn.Values {
				if value.Kind == ValueOwnerToken {
					tokens++
				}
			}
			if tokens != test.tokens {
				t.Fatalf("heap tokens = %d, want %d", tokens, test.tokens)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
		})
	}
}

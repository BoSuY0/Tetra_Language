package semantics

import "testing"

func TestCollectionOptionalNameConsumersV4(t *testing.T) {
	for _, test := range []struct{ name, element string }{
		{"[]([]u8?)", "[]u8?"},
		{"[](secret.i32?)", "secret.i32?"},
		{"[][]u8?", "[]u8?"},
		{"[2]([]u8?)", "[]u8?"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, ok := monomorphizeIterableElemType(test.name)
			if !ok || got != test.element {
				t.Fatalf("iterable element=%q, %v; want %q", got, ok, test.element)
			}
		})
	}
	for _, test := range []struct {
		name   string
		secret bool
	}{
		{"[](secret.i32?)", true},
		{"[]([]secret.i32?)", true},
		{"[2](secret.i32?)", true},
		{"[]secret.i32?", true},
		{"[]([]u8?)", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := typeUsesSecretVisited(test.name, baseTypes(), map[string]struct{}{})
			if got != test.secret {
				t.Fatalf("secret scan=%v; want %v", got, test.secret)
			}
		})
	}
}

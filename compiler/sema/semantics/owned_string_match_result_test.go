package semantics

import "testing"

// TestOwnedStringMatchLetResultV17 pins which results a String match let may
// live under: no owned allocation, or a plain owned String only.
func TestOwnedStringMatchLetResultV17(t *testing.T) {
	// On the canonical lane a String is an owned leaf, and an optional String
	// holds one.
	types := map[string]*TypeInfo{
		"str":  {Name: "str", OwnedStringAggregateV7: true},
		"str?": {Name: "str?", Kind: TypeOptional, ElemType: "str"},
	}
	for _, test := range []struct {
		name string
		sig  FuncSig
		want bool
	}{
		{"int", FuncSig{ReturnType: "i32"}, true},
		{"owned_string", FuncSig{ReturnType: "str"}, true},
		{"explicit_owned_string", FuncSig{ReturnType: "str", ReturnOwnership: "owned"}, true},
		{"borrowed_string", FuncSig{ReturnType: "str", ReturnOwnership: "borrow"}, false},
		{"throwing_string", FuncSig{ReturnType: "str", ThrowsType: "Fault"}, false},
		{"async_string", FuncSig{ReturnType: "str", Async: true}, false},
		{"generic_string", FuncSig{ReturnType: "str", Generic: true}, false},
		{"optional_string", FuncSig{ReturnType: "str?"}, false},
		{"byte_slice", FuncSig{ReturnType: "[]u8"}, false},
	} {
		if got := ownedStringMatchLetResultV17(test.sig, types); got != test.want {
			t.Errorf("%s: ownedStringMatchLetResultV17 = %t, want %t", test.name, got, test.want)
		}
	}
}

package model

import "testing"

func TestOwnedStringBorrowProjectionV10(t *testing.T) {
	for _, name := range []string{"str", "str?"} {
		for _, test := range []struct {
			name, mode string
			origin     int
			want       string
		}{
			{"default_borrow", "", 0, "borrow"},
			{"explicit_borrow", "borrow", 0, "borrow"},
			{"consumed", "consume", 0, "owned"},
			{"frame", "", -2, "owned"},
			{"unknown", "", -1, "owned"},
		} {
			t.Run(name+"/"+test.name, func(t *testing.T) {
				sig := FuncSig{ReturnType: name, ParamTypes: []string{"str"},
					ParamOwnership: []string{test.mode}, ReturnRegionParam: test.origin}
				if got := projectResultOwnership(sig); got != test.want {
					t.Fatalf("projection = %q, want %q", got, test.want)
				}
			})
		}
	}
}

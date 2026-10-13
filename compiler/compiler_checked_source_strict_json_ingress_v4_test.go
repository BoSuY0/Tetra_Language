package compiler

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

type checkedSourceIngressExprV4 struct {
	frontend.Expr
	wire []byte
}

func (expression *checkedSourceIngressExprV4) MarshalJSON() ([]byte, error) {
	return expression.wire, nil
}

func TestCheckedSourceASTStrictJSONIngressV4(t *testing.T) {
	for _, test := range []struct {
		name string
		wire string
		want string
	}{
		{"valid-exact-number-and-positions", `{"Magnitude":9007199254740993,` +
			`"At":{"File":"original.tetra","Line":4,"Col":8},` +
			`"Nested":[{"File":"nested.tetra","Line":5,"Col":9}]}`, ""},
		{"duplicate-key", `{"Magnitude":1,"Magnitude":9007199254740993}`,
			`duplicate key "Magnitude"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			file := &FileAST{Module: "main", Globals: []*frontend.GlobalDecl{{
				Name: "value", Init: &checkedSourceIngressExprV4{
					Expr: &frontend.NumberExpr{}, wire: []byte(test.wire),
				},
			}}}
			got, err := checkedSourceASTWithoutPositionsV2(file)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) || got != nil {
					t.Fatalf("malformed AST wire: want %q, got %v", test.want, err)
				}
				return
			}
			wire, marshalErr := json.Marshal(file)
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			legacy := legacyCheckedSourceASTProjectionV4(t, wire)
			if err != nil || !bytes.Equal(got, legacy) {
				t.Fatalf("valid AST projection changed: %v", err)
			}
			if !bytes.Contains(got, []byte(`"Magnitude":9007199254740993`)) ||
				!bytes.Contains(got, []byte(`"At":null`)) ||
				!bytes.Contains(got, []byte(`"Nested":[null]`)) {
				t.Fatalf("AST number or position projection changed: %s", got)
			}
		})
	}
}

// Retain the old decoder and projection in the test as the valid-input oracle.
func legacyCheckedSourceASTProjectionV4(t *testing.T, wire []byte) []byte {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(wire))
	decoder.UseNumber()
	var parsed any
	if err := decoder.Decode(&parsed); err != nil {
		t.Fatal(err)
	}
	var strip func(any) any
	strip = func(value any) any {
		switch typed := value.(type) {
		case map[string]any:
			if len(typed) == 3 {
				_, file := typed["File"]
				_, line := typed["Line"]
				_, column := typed["Col"]
				if file && line && column {
					return nil
				}
			}
			for key, item := range typed {
				typed[key] = strip(item)
			}
		case []any:
			for index, item := range typed {
				typed[index] = strip(item)
			}
		}
		return value
	}
	result, err := json.Marshal(strip(parsed))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

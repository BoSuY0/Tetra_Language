package compiler

import (
	"bytes"
	"encoding/json"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

type checkedSourceIngressExprV4 struct {
	frontend.Expr
	wire   []byte
	called bool
}

func (expression *checkedSourceIngressExprV4) MarshalJSON() ([]byte, error) {
	expression.called = true
	return expression.wire, nil
}

func TestCheckedSourceASTStrictJSONIngressV4(t *testing.T) {
	t.Parallel()
	number := &frontend.NumberExpr{
		At:      frontend.Position{File: "original.tetra", Line: 4, Col: 8},
		Literal: frontend.IntegerLiteralV1{BaseU8: 10, MagnitudeU64: 9007199254740993},
	}
	left := &FileAST{Module: "main", Globals: []*frontend.GlobalDecl{{Name: "value", Init: number}}}
	right := frontend.CloneParsedFile(left)
	changed := right.Globals[0].Init.(*frontend.NumberExpr)
	changed.At = frontend.Position{File: "fragment.tetra", Line: 15, Col: 9}
	legacy := func(file *FileAST) []byte {
		t.Helper()
		wire, err := json.Marshal(file)
		if err != nil {
			t.Fatal(err)
		}
		return legacyCheckedSourceASTProjectionV4(t, wire)
	}
	if !bytes.Equal(legacy(left), legacy(right)) || !frontend.SameParsedSyntax(left, right) {
		t.Fatal("same syntax with different positions was refused")
	}
	changed.Literal.MagnitudeU64--
	if bytes.Equal(legacy(left), legacy(right)) || frontend.SameParsedSyntax(left, right) {
		t.Fatal("comparison lost an exact integer change")
	}

	for _, test := range []struct{ name, wire string }{
		{"valid custom encoding", `{"Magnitude":9007199254740993}`},
		{"duplicate key", `{"Magnitude":1,"Magnitude":9007199254740993}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			expr := &checkedSourceIngressExprV4{Expr: number, wire: []byte(test.wire)}
			file := &FileAST{Module: "main", Globals: []*frontend.GlobalDecl{{
				Name: "value", Init: expr,
			}}}
			if frontend.SameParsedSyntax(file, file) || expr.called {
				t.Fatal("comparison admitted or serialized a non-parser expression")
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

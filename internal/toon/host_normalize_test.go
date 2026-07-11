package toon

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
)

type orderedHostFixture struct {
	First   string  `json:"first"`
	Ignored string  `json:"-"`
	Count   int     `json:"count,omitempty"`
	Bad     float64 `json:"bad"`
}

type hostJSONMarshaler struct{}

func (hostJSONMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`{"z":1,"a":2}`), nil
}

func TestHostNormalizationMatchesEncodingJSONFieldSemantics(t *testing.T) {
	input := orderedHostFixture{First: "value", Ignored: "secret", Bad: math.NaN()}
	got, err := Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "first: value\nbad: null" {
		t.Fatalf("got:\n%s", got)
	}
}

func TestHostNormalizationHonorsJSONMarshalerBeforeReflection(t *testing.T) {
	got, err := Marshal(hostJSONMarshaler{})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "z: 1\na: 2" {
		t.Fatalf("got:\n%s", got)
	}
}

func TestHostNormalizationSortsMapKeysLexically(t *testing.T) {
	got, err := Marshal(map[string]any{"z": 1, "a": 2})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "a: 2\nz: 1" {
		t.Fatalf("got:\n%s", got)
	}
}

func TestHostNormalizationReturnsTypedCycleError(t *testing.T) {
	type node struct {
		Next *node `json:"next"`
	}
	root := &node{}
	root.Next = root
	_, err := Marshal(root)
	var toonErr *Error
	if !errors.As(err, &toonErr) || toonErr.Code != CodeCycle {
		t.Fatalf("got %v, want %s", err, CodeCycle)
	}
}

func TestMarshalFiniteHostValueIsSemanticallyEquivalentToEncodingJSON(t *testing.T) {
	input := struct {
		Name   string          `json:"name"`
		Values []int           `json:"values"`
		Meta   map[string]bool `json:"meta"`
	}{Name: "Ada", Values: []int{1, 2}, Meta: map[string]bool{"z": true, "a": false}}
	toonData, err := Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	gotJSON, err := ConvertTOONToJSON(toonData, DefaultDecoderOptions())
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, gotJSON, wantJSON)
}

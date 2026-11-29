package main

import (
	"strings"
	"testing"
)

func TestVerifyJSONReaderKinds(t *testing.T) {
	type object struct {
		Name string `json:"name"`
	}
	cases := []struct {
		name, input string
		closed      bool
		valid       bool
	}{
		{"extensible accepts unknown", `{"name":"ok","future":true}`, false, true},
		{"extensible rejects malformed", `{"name":`, false, false},
		{"extensible rejects trailing", `{"name":"ok"} {}`, false, false},
		{"closed accepts known", `{"name":"ok"}`, true, true},
		{"closed rejects unknown", `{"name":"ok","future":true}`, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got object
			err := decodeBoundedJSON(strings.NewReader(tc.input), 1024, &got, tc.closed)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
}

func TestGoPackageJSONSequence(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		valid     bool
		count     int
	}{
		{"multiple extensible objects", "{\"Name\":\"}\\\"\",\"Other\":1}\n" +
			`{"Name":"two"}`, true, 2},
		{"null between objects", `{"Name":"one"} null {"Name":"two"}`, true, 3},
		{"truncated object", `{"Name":"one"} {`, false, 0},
		{"trailing junk", `{"Name":"one"} garbage`, false, 0},
		{"duplicate key", `{"Name":"one","Name":"two"}`, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values, err := decodeJSONObjects[struct{ Name string }]([]byte(tc.raw))
			if (err == nil) != tc.valid || (err == nil && len(values) != tc.count) {
				t.Fatalf("values=%+v error=%v", values, err)
			}
		})
	}
}

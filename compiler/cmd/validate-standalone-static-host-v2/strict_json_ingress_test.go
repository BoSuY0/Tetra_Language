package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestHostInventoryStrictJSONIngressV4(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", inventoryV2))
	if err != nil {
		t.Fatal(err)
	}
	var legacy inventoryRootV2
	if err := json.Unmarshal(raw, &legacy); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		wire []byte
		want string
	}{
		{"valid-full-inventory", raw, ""},
		{"unknown-root-field", append([]byte(`{"unexpected":true,`), raw[1:]...),
			`unknown field "unexpected"`},
		{"unknown-input-field", bytes.Replace(raw, []byte(`"class":`),
			[]byte(`"unexpected":true,"class":`), 1), `unknown field "unexpected"`},
		{"duplicate-key", append([]byte(`{"schema":"ignored",`), raw[1:]...),
			`duplicate key "schema"`},
		{"trailing-document", append(bytes.Clone(raw), []byte(` {}`)...),
			"multiple top-level values"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := decodeInventoryV2(test.wire)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("malformed inventory: want %q, got %v", test.want, err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, legacy) {
				t.Fatalf("valid inventory projection changed: %v", err)
			}
		})
	}
}

func TestHostCLIPlanStrictJSONIngressV4(t *testing.T) {
	raw := []byte(`
{"ImportPath":"z/dependency","Name":"dep","Doc":"} { \\ \"quoted\"",
 "Dir":"/snapshot","ImportMap":{"old":"new"},"GoFiles":["dep.go"],
 "Module":{"Path":"example.test/dep","Version":"v1.0.0","Dir":"/cache",
 "GoMod":"/cache/go.mod","Time":"2026-10-12T00:00:00Z",
 "Replace":{"Path":"example.test/replacement","Version":"v2.0.0","Dir":"/other"}}}
{"ImportPath":"tetra_language/cli/cmd/tetra","Name":"main","Match":["./cli/cmd/tetra"],
 "Root":"/snapshot","Module":{"Path":"tetra_language/cli","Main":true,
 "GoVersion":"1.26.0","GoMod":"/snapshot/cli/go.mod"}}
`)
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var legacy []packageIdentityV2
	for {
		var pkg packageIdentityV2
		if err := decoder.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		legacy = append(legacy, pkg)
	}
	sort.Slice(legacy, func(i, j int) bool { return legacy[i].ImportPath < legacy[j].ImportPath })
	for _, test := range []struct {
		name string
		wire []byte
		want string
	}{
		{"valid-object-stream", raw, ""},
		{"valid-adjacent-objects", bytes.ReplaceAll(raw, []byte("}\n{"), []byte("}{")), ""},
		{"unknown-package-field", bytes.Replace(raw, []byte(`"Name":`),
			[]byte(`"Unexpected":true,"Name":`), 1), `unknown field "Unexpected"`},
		{"unknown-module-field", bytes.Replace(raw, []byte(`"Path":`),
			[]byte(`"Unexpected":true,"Path":`), 1), `unknown field "Unexpected"`},
		{"unknown-replacement-field", bytes.Replace(raw, []byte(`"Replace":{`),
			[]byte(`"Replace":{"Unexpected":true,`), 1), `unknown field "Unexpected"`},
		{"duplicate-key", bytes.Replace(raw, []byte(`"Name":"dep"`),
			[]byte(`"Name":"first","Name":"dep"`), 1), `duplicate key "Name"`},
		{"trailing-value", append(bytes.Clone(raw), []byte(` null`)...), "trailing data"},
		{"trailing-garbage", append(bytes.Clone(raw), []byte(` garbage`)...), "trailing data"},
		{"truncated-object", append(bytes.Clone(raw), []byte(` {"ImportPath":"cut"`)...),
			"truncated object"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := decodeCLIPlanV2(test.wire)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("malformed CLI graph: want %q, got %v", test.want, err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, legacy) {
				t.Fatalf("valid CLI graph projection changed: %v", err)
			}
		})
	}
}

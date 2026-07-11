package strictjson

import (
	"encoding/json"
	"reflect"
	"testing"
)

func FuzzStrictJSONValidate(f *testing.F) {
	for _, seed := range []string{
		`null`,
		`{"name":"tetra","values":[1,true,null]}`,
		`{"a":1,"a":2}`,
		`"\ud83d\ude00"`,
		`"\ud800"`,
		`[] {}`,
		`1e1000`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		raw := []byte(input)
		limits := DefaultLimits()
		limits.MaxInputBytes = 1 << 20
		limits.MaxDepth = 64
		limits.MaxArrayItems = 4096
		limits.MaxObjectKeys = 4096
		limits.MaxValues = 8192
		limits.MaxStringBytes = 1 << 16
		if err := Validate(raw, limits); err != nil {
			return
		}
		if !json.Valid(raw) {
			t.Fatalf("strict validation accepted encoding/json-invalid input %q", raw)
		}
		var want any
		wantErr := json.Unmarshal(raw, &want)
		var got any
		gotErr := DecodeExtensible(raw, &got, limits)
		if (gotErr == nil) != (wantErr == nil) {
			t.Fatalf("typed decode mismatch: strict=%v encoding/json=%v", gotErr, wantErr)
		}
		if gotErr == nil && !reflect.DeepEqual(got, want) {
			t.Fatalf("typed decode value mismatch: strict=%#v encoding/json=%#v", got, want)
		}
	})
}

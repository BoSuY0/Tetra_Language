package strictjson

import (
	"encoding/json"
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
		var decoded any
		if err := DecodeExtensible(raw, &decoded, limits); err != nil {
			t.Fatalf("validated input failed typed decode: %v", err)
		}
	})
}

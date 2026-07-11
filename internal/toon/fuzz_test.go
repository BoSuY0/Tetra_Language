package toon

import (
	"encoding/json"
	"testing"
)

func FuzzConvertTOONToJSON(f *testing.F) {
	for _, seed := range []string{
		"name: Ada\nactive: true\nscore: 42",
		"items[2]{id,name}:\n  1,Ada\n  2,Linus",
		"nested:\n  message: \"hello: toon\"\n  tags[2]: compiler,tools",
		"empty_array: []\nempty_object:",
		"bad[2]{a,b}:\n  1",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		opts := DefaultDecoderOptions()
		opts.Limits.MaxDepth = 32
		opts.Limits.MaxArrayLen = 1024
		opts.Limits.MaxObjectKeys = 1024
		jsonData, err := ConvertTOONToJSON([]byte(input), opts)
		if err != nil {
			return
		}
		if !json.Valid(jsonData) {
			t.Fatalf("decoder returned invalid JSON:\nTOON:\n%s\nJSON:\n%s", input, jsonData)
		}
		if _, err := ConvertJSONToTOON(jsonData, DefaultEncoderOptions()); err != nil {
			t.Fatalf("decoded JSON cannot re-encode to TOON: %v\nJSON:\n%s", err, jsonData)
		}
	})
}

func FuzzOrderedJSONParser(f *testing.F) {
	for _, seed := range []string{`null`, `[]`, `{"a":1}`, `{"a":1,"a":2}`, `"\ud83d\ude00"`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		parsed, err := parseOrderedJSON([]byte(input), DefaultLimits())
		if err != nil {
			return
		}
		raw, err := appendJSON(nil, parsed)
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid(raw) {
			t.Fatalf("successful ordered parse emitted invalid JSON: %q", raw)
		}
	})
}

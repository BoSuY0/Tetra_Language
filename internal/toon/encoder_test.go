package toon

import (
	"math"
	"strings"
	"testing"
)

func TestConvertJSONToTOONRoundTripSupportedShapes(t *testing.T) {
	input := []byte(`{
		"empty_array": [],
		"empty_object": {},
		"mixed": [1, {"kind": "object"}, [true, false], {}],
		"nested": {"message": "hello: toon", "unicode": "Привіт"},
		"tags": ["compiler", "tools,ci", "true", ""],
		"users": [
			{"id": 1, "name": "Ada", "active": true},
			{"id": 2, "name": "Linus", "active": false}
		]
	}`)

	toonData, err := ConvertJSONToTOON(input, DefaultEncoderOptions())
	if err != nil {
		t.Fatalf("ConvertJSONToTOON failed: %v", err)
	}

	toonText := string(toonData)
	required := []string{
		"empty_array: []",
		"empty_object:",
		"nested:",
		"  message: \"hello: toon\"",
		"  unicode: Привіт",
		"tags[4]: compiler,\"tools,ci\",\"true\",\"\"",
		"users[2]{id,name,active}:",
		"  1,Ada,true",
		"  2,Linus,false",
	}
	for _, want := range required {
		if !strings.Contains(toonText, want) {
			t.Fatalf("TOON output missing %q:\n%s", want, toonText)
		}
	}

	jsonData, err := ConvertTOONToJSON(toonData, DefaultDecoderOptions())
	if err != nil {
		t.Fatalf("ConvertTOONToJSON failed: %v\nTOON:\n%s", err, toonText)
	}
	assertJSONEqual(t, jsonData, input)
}

func TestMarshalNormalizesNonFiniteNumbersToNull(t *testing.T) {
	got, err := Marshal(map[string]float64{"bad": math.Inf(1)})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "bad: null" {
		t.Fatalf("got %q, want bad: null", got)
	}
}

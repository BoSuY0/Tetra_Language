package jsonrt

import (
	"encoding/json"
	"errors"
	"testing"

	"tetra_language/compiler/internal/stdlibrt"
)

func TestParseValueViewBorrowsUnescapedStringsWithoutHeap(t *testing.T) {
	raw := []byte(`{"message":"hello","id":123}`)
	region := stdlibrt.NewRegion("json-request", 256)

	value, report, err := ParseValueView(raw, ParseViewOptions{Region: region})
	if err != nil {
		t.Fatalf("ParseValueView: %v", err)
	}
	if value.Kind != ObjectKind || len(value.Object) != 2 {
		t.Fatalf("value = %#v, want object with two members", value)
	}
	message := value.ObjectMember("message")
	if message == nil || message.Kind != StringKind {
		t.Fatalf("message member = %#v, want string", message)
	}
	if string(message.String.Bytes) != "hello" {
		t.Fatalf("message string bytes = %q, want hello", message.String.Bytes)
	}
	if message.String.Storage != stdlibrt.StorageBorrowed {
		t.Fatalf("message storage = %q, want borrowed", message.String.Storage)
	}
	if report.HeapStringCopies != 0 || report.CopiedStrings != 0 || report.BorrowedStrings < 3 ||
		report.UnsafeFacts {
		t.Fatalf("parse report = %#v", report)
	}
}

func TestParseValueViewCopiesEscapedStringsIntoRegionOnlyWhenNeeded(t *testing.T) {
	raw := []byte(`{"message":"hello\nworld","plain":"ok"}`)
	region := stdlibrt.NewRegion("json-request", 256)

	value, report, err := ParseValueView(raw, ParseViewOptions{Region: region})
	if err != nil {
		t.Fatalf("ParseValueView escaped: %v", err)
	}
	escaped := value.ObjectMember("message")
	if escaped == nil || string(escaped.String.Bytes) != "hello\nworld" {
		t.Fatalf("escaped string = %#v", escaped)
	}
	if escaped.String.Storage != stdlibrt.StorageRegion ||
		escaped.String.RegionID != "json-request" {
		t.Fatalf("escaped string storage = %#v", escaped.String)
	}
	plain := value.ObjectMember("plain")
	if plain == nil || plain.String.Storage != stdlibrt.StorageBorrowed {
		t.Fatalf("plain string storage = %#v", plain)
	}
	if report.CopiedStrings != 1 || report.RegionTemporaries != 1 || report.HeapStringCopies != 0 ||
		report.UnsafeFacts {
		t.Fatalf("escaped parse report = %#v", report)
	}
}

func TestParseValueViewDecodesEscapedStringIntoRegionWithoutHeap(t *testing.T) {
	raw := []byte(`"hello\nworld"`)
	region := stdlibrt.NewRegion("json-request", 256)
	var value ValueView
	var report ParseViewReport
	var err error

	allocs := testing.AllocsPerRun(1000, func() {
		if resetErr := region.Reset(); resetErr != nil {
			err = resetErr
			return
		}
		value, report, err = ParseValueView(raw, ParseViewOptions{Region: region})
	})
	if err != nil {
		t.Fatalf("ParseValueView escaped string: %v", err)
	}
	if allocs != 0 {
		t.Fatalf("ParseValueView escaped string allocations = %.2f, want 0", allocs)
	}
	if value.Kind != StringKind || string(value.String.Bytes) != "hello\nworld" {
		t.Fatalf("escaped string value = %#v, want decoded string", value)
	}
	if value.String.Storage != stdlibrt.StorageRegion || value.String.RegionID != "json-request" {
		t.Fatalf("escaped string storage = %#v, want request region", value.String)
	}
	if report.HeapStringCopies != 0 || report.RegionTemporaries != 1 || report.CopiedStrings != 1 ||
		report.UnsafeFacts {
		t.Fatalf("escaped string report = %#v", report)
	}
}

func TestParseValueViewRejectsInvalidInputWithoutUnsafeFacts(t *testing.T) {
	_, report, err := ParseValueView([]byte(`{"message":`), ParseViewOptions{})
	if err == nil {
		t.Fatalf("ParseValueView accepted invalid JSON")
	}
	if !errors.Is(err, ErrInvalidViewJSON) {
		t.Fatalf("ParseValueView invalid error = %v, want ErrInvalidViewJSON", err)
	}
	if report.UnsafeFacts || report.BorrowedStrings != 0 || report.CopiedStrings != 0 {
		t.Fatalf("invalid parse report = %#v", report)
	}
}

func TestParseValueViewDecodesUnicodeEscapesAndSurrogatePairs(t *testing.T) {
	value, _, err := ParseValueView([]byte(`{"latin":"\u00e9","emoji":"\ud83d\ude00"}`), ParseViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(value.ObjectMember("latin").String.Bytes); got != "é" {
		t.Fatalf("latin = %q", got)
	}
	if got := string(value.ObjectMember("emoji").String.Bytes); got != "😀" {
		t.Fatalf("emoji = %q", got)
	}
}

func TestParseValueAndViewShareStrictInvalidInputPolicy(t *testing.T) {
	invalid := [][]byte{
		[]byte(`{"a":1,"a":2}`),
		[]byte(`"\ud800"`),
		{0xff},
	}
	for _, raw := range invalid {
		if _, err := ParseValue(raw); err == nil {
			t.Fatalf("ParseValue accepted %q", raw)
		}
		if _, _, err := ParseValueView(raw, ParseViewOptions{}); err == nil {
			t.Fatalf("ParseValueView accepted %q", raw)
		}
	}
}

func TestParseValueViewEnforcesConfiguredLimits(t *testing.T) {
	if _, _, err := ParseValueView([]byte(`[[1]]`), ParseViewOptions{MaxDepth: 1}); err == nil {
		t.Fatal("accepted depth boundary+1")
	}
	if _, _, err := ParseValueView([]byte(`[1,2]`), ParseViewOptions{MaxArrayItems: 1}); err == nil {
		t.Fatal("accepted array boundary+1")
	}
	if _, _, err := ParseValueView([]byte(`{"ab":1}`), ParseViewOptions{MaxStringBytes: 1}); err == nil {
		t.Fatal("accepted string boundary+1")
	}
}

func TestParseValueViewRegionPathEnforcesDecodedStringLimit(t *testing.T) {
	region := stdlibrt.NewRegion("limited", 64)
	if _, _, err := ParseValueView([]byte(`"\u0061\u0062"`), ParseViewOptions{
		Region: region, MaxStringBytes: 1,
	}); err == nil {
		t.Fatal("region decode bypassed string limit")
	}
}

func FuzzParseValueView(f *testing.F) {
	for _, seed := range []string{`null`, `[]`, `{"a":1}`, `"\ud83d\ude00"`, `{"a":1,"a":2}`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		_, _, viewErr := ParseValueView([]byte(input), ParseViewOptions{})
		_, valueErr := ParseValue([]byte(input))
		if viewErr == nil && valueErr != nil {
			t.Fatalf("view accepted input rejected by ParseValue: %q: %v", input, valueErr)
		}
	})
}

func TestParseValueViewDifferentialValidCorpusAgainstEncodingJSON(t *testing.T) {
	corpus := [][]byte{
		[]byte(`null`), []byte(`true`), []byte(`-12.50e+3`),
		[]byte(`"plain"`), []byte(`"\u00e9"`), []byte(`"\ud83d\ude00"`),
		[]byte(`[]`), []byte(`[1,"two",false,null]`),
		[]byte(`{"a":1,"nested":{"b":[2,3]}}`),
	}
	for _, raw := range corpus {
		if !json.Valid(raw) {
			t.Fatalf("invalid corpus seed %q", raw)
		}
		if _, _, err := ParseValueView(raw, ParseViewOptions{}); err != nil {
			t.Fatalf("view rejected encoding/json-valid input %q: %v", raw, err)
		}
	}
}

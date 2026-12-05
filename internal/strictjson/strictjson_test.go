package strictjson

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type strictFixture struct {
	Name string `json:"name"`
}

func TestStreamValidatesEachDocument(t *testing.T) {
	stream := NewStream(strings.NewReader("{\"name\":\"first\"}\n{\"name\":\"next\"}"),
		Limits{MaxInputBytes: 16})
	var got strictFixture
	if err := stream.Decode(&got); err != nil || got.Name != "first" {
		t.Fatalf("first document = %+v, %v", got, err)
	}
	if raw, err := stream.Next(); err != nil || string(raw) != `{"name":"next"}` {
		t.Fatalf("second document = %q, %v", raw, err)
	}
	if _, err := stream.Next(); err != io.EOF {
		t.Fatalf("end of stream = %v", err)
	}
	for _, invalid := range []string{`{"a":1,"a":2}`, `{"name":"too long for the limit"}`, `{"name":`} {
		stream := NewStream(strings.NewReader(invalid), Limits{MaxInputBytes: 16})
		if _, err := stream.Next(); err == nil {
			t.Fatalf("accepted invalid stream document %s", invalid)
		}
	}
	stream = NewStream(strings.NewReader(`{"unknown":0}`), DefaultLimits())
	if err := stream.Decode(&got); err == nil {
		t.Fatal("closed schema accepted an unknown field")
	}
}

func TestValidateRejectsDuplicateKeysInvalidUTF8AndTrailingValues(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte(`{"a":1,"a":2}`),
		{0xff},
		[]byte(`{} []`),
	} {
		if err := Validate(raw, DefaultLimits()); err == nil {
			t.Fatalf("accepted invalid strict JSON %q", raw)
		}
	}
}

func TestValidateReportsTruncatedContainersAsUnexpectedEOF(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte(`{"schema":"tetra",`),
		[]byte(`[1,`),
	} {
		if err := Validate(raw, Limits{}); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("Validate(%q) = %v, want unexpected EOF", raw, err)
		}
	}
}

func TestValidateLimitsAtBoundary(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxDepth = 1
	if err := Validate([]byte(`{"a":1}`), limits); err != nil {
		t.Fatal(err)
	}
	if err := Validate([]byte(`{"a":{"b":1}}`), limits); err == nil {
		t.Fatal("accepted depth boundary+1")
	}
	limits = DefaultLimits()
	limits.MaxStringBytes = 3
	if err := Validate([]byte(`"`+strings.Repeat("a", 3)+`"`), limits); err != nil {
		t.Fatal(err)
	}
	if err := Validate([]byte(`"`+strings.Repeat("a", 4)+`"`), limits); err == nil {
		t.Fatal("accepted string boundary+1")
	}
}

func TestValidateEveryCollectionAndValueLimitAtBoundary(t *testing.T) {
	tests := []struct {
		name       string
		atBoundary []byte
		over       []byte
		configure  func(*Limits)
	}{
		{
			name: "input bytes", atBoundary: []byte(`[]`), over: []byte(`[0]`),
			configure: func(limits *Limits) { limits.MaxInputBytes = 2 },
		},
		{
			name: "array items", atBoundary: []byte(`[0]`), over: []byte(`[0,1]`),
			configure: func(limits *Limits) { limits.MaxArrayItems = 1 },
		},
		{
			name: "object keys", atBoundary: []byte(`{"a":0}`), over: []byte(`{"a":0,"b":1}`),
			configure: func(limits *Limits) { limits.MaxObjectKeys = 1 },
		},
		{
			name: "total values", atBoundary: []byte(`[0]`), over: []byte(`[0,1]`),
			configure: func(limits *Limits) { limits.MaxValues = 2 },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			limits := DefaultLimits()
			test.configure(&limits)
			if err := Validate(test.atBoundary, limits); err != nil {
				t.Fatalf("boundary rejected: %v", err)
			}
			if err := Validate(test.over, limits); err == nil {
				t.Fatal("boundary+1 accepted")
			}
		})
	}
}

func TestDecodeExtensiblePreservesStrictPreflight(t *testing.T) {
	var got strictFixture
	if err := DecodeExtensible(
		[]byte(`{"name":"tetra","future":true}`),
		&got,
		Limits{},
	); err != nil {
		t.Fatalf("DecodeExtensible rejected an unknown field: %v", err)
	}
	if got.Name != "tetra" {
		t.Fatalf("decoded name = %q", got.Name)
	}
	if err := DecodeExtensible(
		[]byte(`{"name":"one","name":"two"}`),
		&got,
		Limits{},
	); err == nil {
		t.Fatal("DecodeExtensible accepted a duplicate key")
	}
	if err := Decode(
		[]byte(`{"name":"tetra","future":true}`),
		&got,
		Limits{},
	); err == nil {
		t.Fatal("closed-schema Decode accepted an unknown field")
	}
}

func TestDecodeUseNumberPreservesExactU64InGenericDocuments(t *testing.T) {
	var value map[string]any
	if err := DecodeUseNumber(
		[]byte(`{"value":18446744073709551615}`),
		&value,
		DefaultLimits(),
	); err != nil {
		t.Fatal(err)
	}
	number, ok := value["value"].(json.Number)
	if !ok || number.String() != "18446744073709551615" {
		t.Fatalf("generic integer lost precision: %#v", value["value"])
	}
}

func TestDecodeExtensibleUseNumberPreservesUnknownFieldsAndExactNumbers(t *testing.T) {
	var value map[string]any
	if err := DecodeExtensibleUseNumber(
		[]byte(`{"future":18446744073709551615}`),
		&value,
		DefaultLimits(),
	); err != nil {
		t.Fatal(err)
	}
	if got, ok := value["future"].(json.Number); !ok ||
		got.String() != "18446744073709551615" {
		t.Fatalf("future number = %#v", value["future"])
	}
	if err := DecodeExtensibleUseNumber(
		[]byte(`{"future":1,"future":2}`),
		&value,
		DefaultLimits(),
	); err == nil {
		t.Fatal("DecodeExtensibleUseNumber accepted a duplicate key")
	}
}

func TestDecodeFileUsesBoundedReadAndSchemaPolicy(t *testing.T) {
	dir := t.TempDir()
	closedPath := filepath.Join(dir, "closed.json")
	extensiblePath := filepath.Join(dir, "extensible.json")
	if err := os.WriteFile(closedPath, []byte(`{"name":"tetra"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		extensiblePath,
		[]byte(`{"name":"tetra","future":true}`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	var got strictFixture
	boundary := DefaultLimits()
	boundary.MaxInputBytes = len(`{"name":"tetra"}`)
	if err := DecodeFile(closedPath, &got, boundary); err != nil {
		t.Fatalf("DecodeFile rejected boundary input: %v", err)
	}
	boundary.MaxInputBytes--
	if err := DecodeFile(closedPath, &got, boundary); err == nil {
		t.Fatal("DecodeFile accepted boundary+1 input")
	}
	if err := DecodeExtensibleFile(
		extensiblePath,
		&got,
		Limits{},
	); err != nil {
		t.Fatalf("DecodeExtensibleFile rejected unknown field: %v", err)
	}
}

func TestNewDecoderSharesPreflightAcrossLegacyDecodeShape(t *testing.T) {
	var got strictFixture
	decoder := NewDecoder(
		[]byte(`{"name":"one","name":"two"}`),
		Limits{},
	)
	if err := decoder.Decode(&got); err == nil {
		t.Fatal("NewDecoder accepted duplicate keys")
	}
	decoder = NewDecoder([]byte(`{"name":"tetra","future":true}`), Limits{})
	if err := decoder.Decode(&got); err == nil {
		t.Fatal("NewDecoder accepted an unknown field")
	}
}

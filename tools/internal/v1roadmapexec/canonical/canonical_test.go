package canonical

import (
	"bytes"
	"testing"
)

func TestCanonicalRFC8785Vectors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"object order", `{"b":2,"a":1}`, `{"a":1,"b":2}`},
		{"number serialization", `[333333333.33333329,1E30,4.50,2e-3,0.000000000000000000000000001]`, `[333333333.3333333,1e+30,4.5,0.002,1e-27]`},
		{"utf16 key order", "{\"€\":\"euro\",\"\\r\":\"cr\",\"דּ\":\"dalet\",\"1\":\"one\",\"😀\":\"emoji\",\"\":\"control\",\"ö\":\"o\"}", "{\"\\r\":\"cr\",\"1\":\"one\",\"\":\"control\",\"ö\":\"o\",\"€\":\"euro\",\"😀\":\"emoji\",\"דּ\":\"dalet\"}"},
		{"minimal string escapes", `{"s":"<>&/\\\"\b\t\n\f\r"}`, `{"s":"<>&/\\\"\b\t\n\f\r"}`},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			got, err := Canonicalize([]byte(test.in))
			if err != nil {
				t.Fatalf("Canonicalize: %v", err)
			}
			if string(got) != test.want {
				t.Fatalf("canonical bytes = %s\nwant = %s", got, test.want)
			}
		})
	}
}

func TestCanonicalRejectsDuplicateAndMalformedJSON(t *testing.T) {
	t.Parallel()
	tests := []string{
		`{"a":1,"a":2}`,
		`{"outer":{"a":1,"a":2}}`,
		`{"bad":"\ud800"}`,
		`{"bad":"\udc00"}`,
		`{"a":1} {"b":2}`,
	}
	for _, input := range tests {
		if got, err := Canonicalize([]byte(input)); err == nil {
			t.Fatalf("Canonicalize(%q) = %s, want rejection", input, got)
		}
	}
}

func TestCanonicalizeBoundedAllowsExplicitLargerProfile(t *testing.T) {
	payload := append([]byte(`{"payload":"`), bytes.Repeat([]byte{'x'}, MaxInputBytes)...)
	payload = append(payload, '"', '}')
	if _, err := Canonicalize(payload); err == nil {
		t.Fatal("default input limit accepted oversized JSON")
	}
	got, err := CanonicalizeBounded(payload, len(payload))
	if err != nil {
		t.Fatalf("explicit bounded profile rejected valid JSON: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("explicit bounded profile changed canonical JSON")
	}
}

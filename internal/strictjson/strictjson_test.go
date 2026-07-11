package strictjson

import (
	"strings"
	"testing"
)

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

package memorypipeline

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// A custom marshaler can produce duplicate or unknown keys in otherwise
// syntactically valid JSON. The clone must refuse that wire before re-encoding.
type guardedViewIngressSourceV4 struct {
	Value int    `json:"value"`
	Wire  string `json:"-"`
}

func (source guardedViewIngressSourceV4) MarshalJSON() ([]byte, error) {
	if source.Wire != "" {
		return []byte(source.Wire), nil
	}
	return json.Marshal(struct {
		Value int `json:"value"`
	}{source.Value})
}

func TestGuardedViewCopyStrictJSONIngressV4(t *testing.T) {
	for _, test := range []struct {
		name string
		wire string
		want string
	}{
		{"valid-value", `{"value":7}`, ""},
		{"unknown-field", `{"value":7,"unexpected":true}`, `unknown field "unexpected"`},
		{"duplicate-key", `{"value":1,"value":7}`, `duplicate key "value"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := &guardedViewIngressSourceV4{Value: 7, Wire: test.wire}
			got, wire, err := deepCopyGuardedViewJSONV3(source)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) || got != nil {
					t.Fatalf("malformed copy: want %q, got %v", test.want, err)
				}
				return
			}
			var legacy guardedViewIngressSourceV4
			if err := json.Unmarshal([]byte(test.wire), &legacy); err != nil {
				t.Fatal(err)
			}
			if err != nil || !reflect.DeepEqual(got, &legacy) ||
				!bytes.Equal(wire, []byte(test.wire)) {
				t.Fatalf("valid detached copy changed: %v", err)
			}
			source.Value = 9
			if got.Value != 7 {
				t.Fatal("detached copy aliases its source")
			}
		})
	}
}

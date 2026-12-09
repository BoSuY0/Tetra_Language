package allocplan

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestLoopCurrentOwnerPhysicalStrictJSONIngressV4(t *testing.T) {
	plan, _ := loopCurrentOwnerUntrustedPhysicalRowForTestV1(t)
	row := plan.LoopCurrentOwnerPhysicalV1[0]
	for _, test := range []struct {
		name string
		wire []byte
		want string
	}{
		{"valid-canonical-function", row.PreOptIRFuncWire, ""},
		{"unknown-field", append([]byte(`{"unexpected":true,`),
			row.PreOptIRFuncWire[1:]...), "invalid function wire"},
		{"duplicate-key", append([]byte(`{"Name":"ignored",`),
			row.PreOptIRFuncWire[1:]...), "invalid function wire"},
		{"trailing-document", append(bytes.Clone(row.PreOptIRFuncWire), []byte(` {}`)...),
			"incomplete row"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := CloneLoopCurrentOwnerPhysicalV1(row)
			input.PreOptIRFuncWire = test.wire
			got, err := FinalizeLoopCurrentOwnerPhysicalV1(input)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("malformed function did not fail at strict ingress: %v", err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, row) {
				t.Fatalf("valid physical row changed: %v", err)
			}
		})
	}
}

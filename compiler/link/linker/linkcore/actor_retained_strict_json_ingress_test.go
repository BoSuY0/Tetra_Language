package linkcore

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestActorRetainedResultViewStrictJSONIngressV4(t *testing.T) {
	objects, full, roots := actorRetainedOrdinaryPlacementInputsV3(t)
	placement, err := LinkActorRetainedNativeUnboundPlacementV3(objects, full, roots, 64)
	if err != nil {
		t.Fatal(err)
	}
	var legacy Result
	if err := json.Unmarshal(placement.wire, &legacy); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		wire []byte
		want string
	}{
		{"valid-detached-result", placement.wire, ""},
		{"unknown-field", append([]byte(`{"unexpected":true,`), placement.wire[1:]...),
			`unknown field "unexpected"`},
		{"duplicate-key", append([]byte(`{"Text":null,`), placement.wire[1:]...),
			`duplicate key "Text"`},
		{"trailing-document", append(bytes.Clone(placement.wire), []byte(` {}`)...),
			"multiple top-level values"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := decodeActorRetainedNativeResultViewV4(test.wire)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) || got != nil {
					t.Fatalf("malformed result: want %q, got %v", test.want, err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, &legacy) {
				t.Fatalf("valid detached result changed: %v", err)
			}
			view, err := placement.ResultViewV3()
			if err != nil || !reflect.DeepEqual(view, got) {
				t.Fatalf("verified result view changed: %v", err)
			}
			if view.runtimeTrustOrdinary != nil || view.p68OriginLedgerV3 != nil ||
				view.objectBSSBases != nil {
				t.Fatal("decoded ordinary view acquired private authority")
			}
			view.Text[0] ^= 1
			if err := placement.VerifyUnboundV3(); err != nil {
				t.Fatalf("result view aliases its verified source: %v", err)
			}
		})
	}
}

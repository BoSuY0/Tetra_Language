package main

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type testPreSeal struct {
	name  string
	order *[]string
	err   error
}

func (h testPreSeal) Prepare(context.Context, string) error {
	*h.order = append(*h.order, h.name)
	return h.err
}

func TestComposedImageOverlaysBeforeDerivingTrust(t *testing.T) {
	for _, tc := range []struct {
		name      string
		firstErr  error
		wantOrder []string
	}{
		{"ordered", nil, []string{"overlay", "trust"}},
		{"overlay fails", errors.New("overlay"), []string{"overlay"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var order []string
			h := chainedPreSeal{first: testPreSeal{"overlay", &order, tc.firstErr},
				second: testPreSeal{"trust", &order, nil}}
			err := h.Prepare(context.Background(), "/image")
			if !reflect.DeepEqual(order, tc.wantOrder) || (err != nil) != (tc.firstErr != nil) {
				t.Fatalf("order=%v error=%v", order, err)
			}
		})
	}
}

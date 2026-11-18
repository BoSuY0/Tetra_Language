package bisect

import (
	"context"
	"fmt"
	"math"
	"testing"

	"tetra_language/tools/internal/verify/ledger"
)

func TestSearchBoundaryAndRunCount(t *testing.T) {
	for _, tc := range []struct{ count, culprit int }{{2, 1}, {5, 1}, {5, 3}, {9, 8}, {17, 6}} {
		t.Run(fmt.Sprintf("%d_images_%d_culprit", tc.count, tc.culprit), func(t *testing.T) {
			images := make([]Image, tc.count)
			receipts := make([]ledger.Receipt, tc.count)
			for i := range images {
				images[i].Path = fmt.Sprint(i)
				receipts[i].Run = fmt.Sprint(i)
			}
			run := func(_ context.Context, image Image, _ ledger.Receipt, test string) (string, error) {
				if test != "pkg/Test" {
					t.Fatalf("wrong test: %s", test)
				}
				var i int
				_, _ = fmt.Sscan(image.Path, &i)
				if i >= tc.culprit {
					return "failed", nil
				}
				return "passed", nil
			}
			result, err := search(context.Background(), Result{}, images, receipts, "pkg/Test", run,
				func(int) error { return nil }, func(int) error { return nil })
			if err != nil || result.FirstFailing != tc.culprit ||
				result.LastPassing != tc.culprit-1 ||
				len(result.Reruns) > int(math.Ceil(math.Log2(float64(tc.count-1)))) {
				t.Fatalf("unexpected result: %+v, %v", result, err)
			}
		})
	}
}

func TestSearchRejectsIncompleteRerun(t *testing.T) {
	images, receipts := make([]Image, 3), make([]ledger.Receipt, 3)
	run := func(context.Context, Image, ledger.Receipt, string) (string, error) {
		return "incomplete", nil
	}
	result, err := search(context.Background(), Result{FirstFailing: -1}, images, receipts,
		"pkg/Test", run, func(int) error { return nil }, func(int) error { return nil })
	if err == nil || result.FirstFailing != -1 || len(result.Reruns) != 1 {
		t.Fatalf("incomplete rerun was accepted: %+v, %v", result, err)
	}
}

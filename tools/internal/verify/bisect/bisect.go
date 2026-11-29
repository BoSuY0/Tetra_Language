// Package bisect locates a boundary in an agent's retained sealed images.
package bisect

import (
	"context"
	"fmt"
	"time"

	"tetra_language/tools/internal/verify/compose"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

type Image struct {
	Path   string `json:"path"`
	RunDir string `json:"run_dir"`
}

type Observation struct {
	Index   int     `json:"index"`
	Run     string  `json:"run"`
	Status  string  `json:"status"`
	Seconds float64 `json:"seconds"`
}

type Result struct {
	LastPassing  int           `json:"last_passing"`
	FirstFailing int           `json:"first_failing"`
	Reruns       []Observation `json:"reruns"`
	Seconds      float64       `json:"seconds"`
	Assumption   string        `json:"assumption"`
}

// OwnerCheck must verify that this image belongs to the requesting agent.
// RunTest must run exactly test against the supplied image, without proof skips.
// It must also preserve the original fixed execution path and environment, or
// report an error; changing paths can alter test behavior.
type OwnerCheck func(owner string, image Image, receipt ledger.Receipt) error
type RunTest func(ctx context.Context, image Image, receipt ledger.Receipt,
	test string) (status string, err error)

// Bisect uses existing endpoint results. It checks each rerun's sealed image and
// reports a boundary only under the explicitly stated monotonicity assumption.
func Bisect(ctx context.Context, owner, test string, images []Image, m slot.Manifest,
	check OwnerCheck, run RunTest) (Result, error) {
	result := Result{FirstFailing: -1, LastPassing: -1, Reruns: []Observation{},
		Assumption: "the test stays failing after the first failing image"}
	if owner == "" || test == "" || len(images) < 2 || check == nil || run == nil {
		return result, fmt.Errorf("owner, test, two images, ownership check and runner are required")
	}
	for _, image := range images {
		release, err := compose.Pin(image.Path)
		if err != nil {
			return result, err
		}
		defer release()
	}
	receipts := make([]ledger.Receipt, len(images))
	seen := map[string]bool{}
	for i, image := range images {
		r, err := ledger.ReadReceipt(image.RunDir)
		if err != nil {
			return result, fmt.Errorf("image %d receipt: %w", i, err)
		}
		if r.Image == "" || r.EnvironmentDigest == "" || r.Started.IsZero() || seen[r.Run] {
			return result, fmt.Errorf("image %d lacks a distinct run and recorded identity", i)
		}
		if i > 0 && (!receipts[i-1].Started.Before(r.Started) ||
			r.EnvironmentDigest != receipts[0].EnvironmentDigest) {
			return result, fmt.Errorf("images are unordered or environments differ at %d", i)
		}
		if err := check(owner, image, r); err != nil {
			return result, fmt.Errorf("image %d ownership: %w", i, err)
		}
		seen[r.Run] = true
		receipts[i] = r
	}
	last := len(images) - 1
	if status(receipts[0], test) != "passed" || status(receipts[last], test) != "failed" {
		return result, fmt.Errorf("the first image must pass and the last must fail this test")
	}
	for _, i := range []int{0, last} {
		if err := compose.VerifyImage(ctx, images[i].Path, receipts[i], m); err != nil {
			return result, fmt.Errorf("image %d: %w", i, err)
		}
	}
	return search(ctx, result, images, receipts, test, run,
		func(i int) error { return compose.VerifyImage(ctx, images[i].Path, receipts[i], m) },
		func(i int) error { return slot.CheckExceptions(images[i].Path, receipts[i].Exceptions) })
}

func search(ctx context.Context, result Result, images []Image, receipts []ledger.Receipt,
	test string, run RunTest, verifyImage, verifyAfter func(int) error) (Result, error) {
	lo, hi := 0, len(images)-1
	for hi-lo > 1 {
		mid := lo + (hi-lo)/2
		if err := verifyImage(mid); err != nil {
			return result, fmt.Errorf("image %d: %w", mid, err)
		}
		start := time.Now()
		outcome, err := run(ctx, images[mid], receipts[mid], test)
		seconds := time.Since(start).Seconds()
		result.Seconds += seconds
		result.Reruns = append(result.Reruns, Observation{Index: mid, Run: receipts[mid].Run,
			Status: outcome, Seconds: seconds})
		if err != nil {
			return result, fmt.Errorf("image %d rerun: %w", mid, err)
		}
		switch outcome {
		case "passed":
			lo = mid
		case "failed":
			hi = mid
		default:
			return result, fmt.Errorf("image %d rerun was not a completed test: %s", mid, outcome)
		}
		if err := verifyAfter(mid); err != nil {
			return result, fmt.Errorf("image %d changed during rerun: %w", mid, err)
		}
	}
	result.LastPassing, result.FirstFailing = lo, hi
	return result, nil
}

func status(r ledger.Receipt, id string) string {
	for _, result := range r.Results {
		if result.ID == id {
			return result.Status
		}
	}
	return ""
}

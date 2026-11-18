package model

import (
	"fmt"
	"sync"
	"testing"
)

// budgetVariantForTest returns the fixture with a budget of its own, so each
// index gives a different valid signature.
func budgetVariantForTest(t *testing.T, index int) (FuncSig, string) {
	t.Helper()
	sig := sampleFunctionContractSig()
	sig.Budget += int32(index)
	digest, err := FunctionContractDigest("core.make", sig)
	if err != nil {
		t.Fatalf("variant %d: %v", index, err)
	}
	return sig, digest
}

func TestFunctionContractDigestShareCarriesDigestsBetweenMemos(t *testing.T) {
	sig, want := budgetVariantForTest(t, 0)
	share := NewFunctionContractDigestShare([]string{"core.make"})

	first := NewFunctionContractDigestMemoSharing(share)
	if got, err := first.Digest("core.make", sig); err != nil || got != want {
		t.Fatalf("first memo: digest = %q, %v; want %q", got, err, want)
	}
	if first.computed != 1 || share.Kept() != 1 {
		t.Fatalf("first memo computed %d and the share keeps %d, want 1 and 1",
			first.computed, share.Kept())
	}

	second := NewFunctionContractDigestMemoSharing(share)
	for i := 0; i < 2; i++ {
		if got, err := second.Digest("core.make", sig); err != nil || got != want {
			t.Fatalf("second memo, request %d: digest = %q, %v; want %q", i, got, err, want)
		}
	}
	if second.computed != 0 {
		t.Fatalf("second memo computed %d digests, want 0", second.computed)
	}
	if share.Kept() != 1 {
		t.Fatalf("the share keeps %d signatures after a repeat, want 1", share.Kept())
	}
}

// The share is keyed by name only to bound its size. A name outside the set is
// still digested, by each memo for itself.
func TestFunctionContractDigestShareKeepsOnlyItsNames(t *testing.T) {
	sig := sampleFunctionContractSig()
	want, err := FunctionContractDigest("pkg.make", sig)
	if err != nil {
		t.Fatal(err)
	}
	share := NewFunctionContractDigestShare([]string{"core.make"})
	for i := 0; i < 2; i++ {
		memo := NewFunctionContractDigestMemoSharing(share)
		for j := 0; j < 2; j++ {
			if got, err := memo.Digest("pkg.make", sig); err != nil || got != want {
				t.Fatalf("memo %d: digest = %q, %v; want %q", i, got, err, want)
			}
		}
		if memo.computed != 1 {
			t.Fatalf("memo %d computed %d digests, want 1", i, memo.computed)
		}
	}
	if share.Kept() != 0 {
		t.Fatalf("the share keeps %d signatures of a foreign name, want 0", share.Kept())
	}
}

func TestFunctionContractDigestShareNilAndEmpty(t *testing.T) {
	sig, want := budgetVariantForTest(t, 0)
	var none *FunctionContractDigestShare
	for name, share := range map[string]*FunctionContractDigestShare{
		"nil":   none,
		"empty": NewFunctionContractDigestShare(nil),
	} {
		memo := NewFunctionContractDigestMemoSharing(share)
		for i := 0; i < 2; i++ {
			if got, err := memo.Digest("core.make", sig); err != nil || got != want {
				t.Fatalf("%s share: digest = %q, %v; want %q", name, got, err, want)
			}
		}
		if memo.computed != 1 || share.Kept() != 0 {
			t.Fatalf("%s share: computed %d, kept %d; want 1 and 0",
				name, memo.computed, share.Kept())
		}
	}
}

// A full slot keeps what it has. Every signature still gets its own digest.
func TestFunctionContractDigestShareBoundsVariants(t *testing.T) {
	share := NewFunctionContractDigestShare([]string{"core.make"})
	const variants = funcSigShareVariants + 3
	for round := 0; round < 2; round++ {
		for index := 0; index < variants; index++ {
			sig, want := budgetVariantForTest(t, index)
			memo := NewFunctionContractDigestMemoSharing(share)
			if got, err := memo.Digest("core.make", sig); err != nil || got != want {
				t.Fatalf("round %d, variant %d: digest = %q, %v; want %q",
					round, index, got, err, want)
			}
			kept := index < funcSigShareVariants
			if round == 1 && (memo.computed == 0) != kept {
				t.Fatalf("variant %d: computed %d digests in round two, kept = %v",
					index, memo.computed, kept)
			}
		}
		if share.Kept() != funcSigShareVariants {
			t.Fatalf("round %d: the share keeps %d signatures, want %d",
				round, share.Kept(), funcSigShareVariants)
		}
	}
}

func TestFunctionContractDigestShareReturnsTheDirectError(t *testing.T) {
	valid, want := budgetVariantForTest(t, 0)
	invalid := sampleFunctionContractSig()
	invalid.ParamOwnership = append(invalid.ParamOwnership, "borrow", "borrow")
	_, wantErr := FunctionContractDigest("core.make", invalid)
	if wantErr == nil {
		t.Fatal("the invalid fixture has a contract digest")
	}
	share := NewFunctionContractDigestShare([]string{"core.make"})
	for i := 0; i < 3; i++ {
		memo := NewFunctionContractDigestMemoSharing(share)
		if got, err := memo.Digest("core.make", valid); err != nil || got != want {
			t.Fatalf("memo %d: valid digest = %q, %v; want %q", i, got, err, want)
		}
		got, err := memo.Digest("core.make", invalid)
		if got != "" || err == nil || err.Error() != wantErr.Error() {
			t.Fatalf("memo %d: invalid digest = %q, %v; want error %v", i, got, err, wantErr)
		}
	}
	if share.Kept() != 1 {
		t.Fatalf("the share keeps %d signatures, want only the valid one", share.Kept())
	}
}

// A kept signature is a private copy. A build that changes its own signature in
// place afterwards must not change what the next build is told.
func TestFunctionContractDigestShareIgnoresLaterChangesToTheSignature(t *testing.T) {
	sig, want := budgetVariantForTest(t, 0)
	share := NewFunctionContractDigestShare([]string{"core.make"})
	first := NewFunctionContractDigestMemoSharing(share)
	if _, err := first.Digest("core.make", sig); err != nil {
		t.Fatal(err)
	}

	sig.ParamNames[0] = "renamed"
	sig.Effects[0] = "mem"
	changedWant, changedErr := FunctionContractDigest("core.make", sig)
	changedGot, gotErr := NewFunctionContractDigestMemoSharing(share).Digest("core.make", sig)
	if changedGot != changedWant || (gotErr == nil) != (changedErr == nil) {
		t.Fatalf("changed signature: memo = %q, %v; direct = %q, %v",
			changedGot, gotErr, changedWant, changedErr)
	}

	fresh, _ := budgetVariantForTest(t, 0)
	second := NewFunctionContractDigestMemoSharing(share)
	if got, err := second.Digest("core.make", fresh); err != nil || got != want {
		t.Fatalf("unchanged signature: digest = %q, %v; want %q", got, err, want)
	}
	if second.computed != 0 {
		t.Fatalf("unchanged signature computed %d digests, want 0", second.computed)
	}
}

// Builds run side by side in one process, each with its own memo over the same
// share. Run with -race to check the share itself.
func TestFunctionContractDigestShareConcurrentMemos(t *testing.T) {
	const (
		names    = 6
		variants = funcSigShareVariants + 2
		workers  = 16
	)
	shareNames := make([]string, names)
	sigs := make([]FuncSig, variants)
	want := make([][]string, names)
	for index := range sigs {
		sigs[index] = sampleFunctionContractSig()
		sigs[index].Budget += int32(index)
	}
	for n := range shareNames {
		shareNames[n] = fmt.Sprintf("core.fn%d", n)
		want[n] = make([]string, variants)
		for index := range sigs {
			digest, err := FunctionContractDigest(shareNames[n], sigs[index])
			if err != nil {
				t.Fatal(err)
			}
			want[n][index] = digest
		}
	}
	share := NewFunctionContractDigestShare(shareNames)

	failures := make(chan string, workers)
	var group sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			for round := 0; round < 20; round++ {
				memo := NewFunctionContractDigestMemoSharing(share)
				for step := 0; step < names*variants; step++ {
					n := (step + worker) % names
					index := (step*7 + worker + round) % variants
					// Each build owns its signatures, as the checker does.
					sig := sampleFunctionContractSig()
					sig.Budget += int32(index)
					got, err := memo.Digest(shareNames[n], sig)
					if err != nil || got != want[n][index] {
						failures <- fmt.Sprintf("worker %d, %s variant %d: digest = %q, %v; want %q",
							worker, shareNames[n], index, got, err, want[n][index])
						return
					}
				}
			}
		}(worker)
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
	if kept := share.Kept(); kept < names || kept > names*funcSigShareVariants {
		t.Fatalf("the share keeps %d signatures, want %d to %d",
			kept, names, names*funcSigShareVariants)
	}
}

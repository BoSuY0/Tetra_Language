package model

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
	"testing"
)

// requireSharedPrivacySummaryForTest asks share for a summary and compares it
// with a direct computation, value for value and byte for byte as JSON.
func requireSharedPrivacySummaryForTest(
	t *testing.T,
	share *FunctionPrivacySummaryShare,
	name string,
	sig FuncSig,
	context string,
) FunctionPrivacySummaryV1 {
	t.Helper()
	want, wantErr := CanonicalFunctionPrivacySummaryV1(name, sig)
	got, gotErr := share.Canonical(name, sig)
	if (gotErr == nil) != (wantErr == nil) || gotErr != nil && gotErr.Error() != wantErr.Error() {
		t.Fatalf("%s: share error = %v, direct error = %v", context, gotErr, wantErr)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: share = %#v\ndirect = %#v", context, got, want)
	}
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotJSON) != string(wantJSON) {
		t.Fatalf("%s: share JSON = %s\ndirect JSON = %s", context, gotJSON, wantJSON)
	}
	return got
}

// privacySigsForTest returns signatures that reach each branch of the canonical
// summary: no summary yet, a summary with nil and with empty slices, and an
// unknown dispatch.
func privacySigsForTest() map[string]FuncSig {
	none := sampleFunctionContractSig()
	none.Privacy = nil

	partial := sampleFunctionContractSig()
	partial.Privacy = &FunctionPrivacySummaryV1{
		Parameters: []PrivacyValueContractV1{
			{Flags: []string{"IMPLICIT_FLOW", "DYNAMIC", "DYNAMIC"}, ParameterSources: []int{1, 0, 1}},
			{Flags: []string{}, ParameterSources: nil},
		},
		Result: PrivacyValueContractV1{
			Class:            PrivacyClassSecretV1,
			ParameterSources: []int{},
		},
	}

	unknown := sampleFunctionContractSig()
	unknown.Privacy = &FunctionPrivacySummaryV1{UnknownDispatch: true}

	return map[string]FuncSig{"none": none, "partial": partial, "unknown": unknown}
}

func TestFunctionPrivacySummaryShareAnswersLikeTheDirectComputation(t *testing.T) {
	for label, sig := range privacySigsForTest() {
		share := NewFunctionPrivacySummaryShare([]string{"core.make"})
		for request := 0; request < 3; request++ {
			requireSharedPrivacySummaryForTest(t, share, "core.make", sig,
				fmt.Sprintf("%s, request %d", label, request))
		}
		if share.Kept() != 1 {
			t.Fatalf("%s: the share keeps %d signatures, want 1", label, share.Kept())
		}
		// The name is part of every provenance digest in the summary.
		requireSharedPrivacySummaryForTest(t, share, "pkg.other", sig, label+", other name")
		if share.Kept() != 1 {
			t.Fatalf("%s: the share keeps %d signatures after a foreign name, want 1",
				label, share.Kept())
		}
	}
}

func TestFunctionPrivacySummaryShareNilAndEmpty(t *testing.T) {
	var none *FunctionPrivacySummaryShare
	for label, share := range map[string]*FunctionPrivacySummaryShare{
		"nil":   none,
		"empty": NewFunctionPrivacySummaryShare(nil),
	} {
		for sigLabel, sig := range privacySigsForTest() {
			for request := 0; request < 2; request++ {
				requireSharedPrivacySummaryForTest(t, share, "core.make", sig,
					label+" share, "+sigLabel)
			}
		}
		if share.Kept() != 0 {
			t.Fatalf("%s share keeps %d signatures, want 0", label, share.Kept())
		}
	}
}

// The caller binds the summary to its own signature and may change it. Neither
// that nor a later change to the signature may reach the next answer.
func TestFunctionPrivacySummaryShareHandsOutPrivateSummaries(t *testing.T) {
	for label, sig := range privacySigsForTest() {
		share := NewFunctionPrivacySummaryShare([]string{"core.make"})
		for request := 0; request < 3; request++ {
			got := requireSharedPrivacySummaryForTest(t, share, "core.make", sig,
				fmt.Sprintf("%s, request %d", label, request))
			got.Digest = "changed"
			got.Result.Flags = append(got.Result.Flags, "changed")
			got.Result.ParameterSources = append(got.Result.ParameterSources, 99)
			for i := range got.Parameters {
				got.Parameters[i].Class = "changed"
				got.Parameters[i].Flags = append(got.Parameters[i].Flags, "changed")
				for j := range got.Parameters[i].Flags {
					got.Parameters[i].Flags[j] = "changed"
				}
				for j := range got.Parameters[i].ParameterSources {
					got.Parameters[i].ParameterSources[j] = 99
				}
			}
		}
	}
}

// The share compares whole signatures, so it must notice every change a caller
// makes to one, including a change in place through a slice, a map or a pointer.
func TestFunctionPrivacySummaryShareSeesInPlaceChanges(t *testing.T) {
	for label, sig := range privacySigsForTest() {
		share := NewFunctionPrivacySummaryShare([]string{"core.make"})
		requireSharedPrivacySummaryForTest(t, share, "core.make", sig, label+", unchanged")
		changes := 0
		forEachInPlaceChangeForTest(
			reflect.ValueOf(&sig).Elem(),
			"sig",
			false,
			func(path string, shared bool, change func() func()) {
				undo := change()
				requireSharedPrivacySummaryForTest(t, share, "core.make", sig, label+", "+path)
				undo()
				requireSharedPrivacySummaryForTest(t, share, "core.make", sig,
					label+", after undoing "+path)
				changes++
			},
		)
		if changes < 60 {
			t.Fatalf("%s: tried %d in-place changes, want at least 60", label, changes)
		}
		if share.Kept() != funcSigShareVariants {
			t.Fatalf("%s: the share keeps %d signatures, want a full slot of %d",
				label, share.Kept(), funcSigShareVariants)
		}
	}
}

// Checks run side by side in one process over the same share. Run with -race.
func TestFunctionPrivacySummaryShareConcurrentUse(t *testing.T) {
	const (
		names    = 6
		variants = funcSigShareVariants + 2
		workers  = 16
	)
	shareNames := make([]string, names)
	want := make([][]FunctionPrivacySummaryV1, names)
	variant := func(index int) FuncSig {
		sig := sampleFunctionContractSig()
		sig.Privacy = nil
		sig.Budget += int32(index)
		if index%2 == 1 {
			sig.ReturnType = "secret.Token"
		}
		return sig
	}
	for n := range shareNames {
		shareNames[n] = fmt.Sprintf("core.fn%d", n)
		want[n] = make([]FunctionPrivacySummaryV1, variants)
		for index := 0; index < variants; index++ {
			summary, err := CanonicalFunctionPrivacySummaryV1(shareNames[n], variant(index))
			if err != nil {
				t.Fatal(err)
			}
			want[n][index] = summary
		}
	}
	share := NewFunctionPrivacySummaryShare(shareNames)

	failures := make(chan string, workers)
	var group sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			for step := 0; step < 20*names*variants; step++ {
				n := (step + worker) % names
				index := (step*7 + worker) % variants
				got, err := share.Canonical(shareNames[n], variant(index))
				if err != nil || !reflect.DeepEqual(got, want[n][index]) {
					failures <- fmt.Sprintf("worker %d, %s variant %d: summary = %#v, %v",
						worker, shareNames[n], index, got, err)
					return
				}
				// A caller owns what it gets.
				got.Result.Flags = append(got.Result.Flags, "changed")
				for i := range got.Parameters {
					got.Parameters[i].Class = "changed"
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

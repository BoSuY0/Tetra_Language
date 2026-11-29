package memrt

import (
	"bytes"
	"reflect"
	"sync"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/testkit/clonecheck"
)

// The share stands on this: the constructor gives the same object every time.
func TestLinuxX64DomainMoveCandidateObjectIsTheSameEveryBuild(t *testing.T) {
	first, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatal(err)
	}
	second, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatal(err)
	}
	if first == second || !reflect.DeepEqual(first, second) {
		t.Fatal("two builds of the candidate give one object or different objects")
	}
	// A caller that writes to its object changes no later build.
	clonecheck.Scribble(t, first)
	third, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil || !reflect.DeepEqual(third, second) {
		t.Fatalf("a build followed a change made to an earlier object: %v", err)
	}
}

func TestSharedLinuxX64DomainMoveCandidateObjectAnswersLikeTheConstructor(t *testing.T) {
	want, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatal(err)
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[*tobj.Object]bool{}
	for request := 0; request < 4; request++ {
		got, err := sharedLinuxX64DomainMoveCandidateObject()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("request %d: the shared object differs from a fresh build: %v", request, err)
		}
		wire, err := tobj.MarshalObject(got)
		if err != nil || !bytes.Equal(wire, wantWire) {
			t.Fatalf("request %d: the shared object has another wire image: %v", request, err)
		}
		if seen[got] || got == linuxX64DomainMoveCandidateV2.Load() {
			t.Fatalf("request %d: the caller got an object it does not own", request)
		}
		seen[got] = true
		// The caller owns its object. Nothing it does reaches the next one.
		clonecheck.Scribble(t, got)
	}
	if kept := linuxX64DomainMoveCandidateV2.Load(); kept == nil || !reflect.DeepEqual(kept, want) {
		t.Fatal("the process keeps no candidate, or one that changed")
	}

	full, err := BuildLinuxX64V2FullObject()
	if err != nil || !reflect.DeepEqual(full, want) {
		t.Fatalf("the full provider differs from a fresh candidate build: %v", err)
	}
}

// Builds run side by side in one process over the same object. Run with -race.
func TestSharedLinuxX64DomainMoveCandidateObjectConcurrentBuilds(t *testing.T) {
	const workers = 8
	want, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatal(err)
	}
	failures := make(chan string, workers)
	var group sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for step := 0; step < 4; step++ {
				got, err := BuildLinuxX64V2FullObject()
				if err != nil || !reflect.DeepEqual(got, want) {
					failures <- "a concurrent build differs from a fresh candidate build"
					return
				}
				clonecheck.Scribble(t, got)
			}
		}()
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
}

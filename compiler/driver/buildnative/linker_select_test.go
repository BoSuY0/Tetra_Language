package buildnative

import (
	"errors"
	"slices"
	"sync"
	"testing"
)

func withMockLLD(t *testing.T, present bool) {
	t.Helper()
	origLookup := lookPathLLD
	origAvail := lldAvailable
	t.Cleanup(func() {
		lookPathLLD = origLookup
		lldAvailable = origAvail
		lldLookupOnce = sync.Once{}
	})
	lldLookupOnce = sync.Once{}
	lldAvailable = false
	lookPathLLD = func() (string, error) {
		if present {
			return "/usr/bin/ld.lld", nil
		}
		return "", errors.New("not found")
	}
}

func TestDefaultLinkerSelectionPrefersLLDWhenAvailable(t *testing.T) {
	withMockLLD(t, true)
	if got := defaultFreestandingLinker(); got != "ld.lld" {
		t.Fatalf("defaultFreestandingLinker() = %q, want ld.lld", got)
	}
	if got := defaultCCLinkerArgs("linux-x64", ""); !slices.Equal(got, []string{"-fuse-ld=lld"}) {
		t.Fatalf("defaultCCLinkerArgs(linux-x64, empty) = %v, want [-fuse-ld=lld]", got)
	}
	if got := defaultCCLinkerArgs("linux-x64", "ld"); !slices.Equal(got, []string{"-fuse-ld=bfd"}) {
		t.Fatalf("defaultCCLinkerArgs(linux-x64, ld) = %v, want [-fuse-ld=bfd]", got)
	}
	if got := defaultCCLinkerArgs("linux-x64", "cc"); len(got) != 0 {
		t.Fatalf("defaultCCLinkerArgs(linux-x64, cc) = %v, want empty", got)
	}
	if got := defaultCCLinkerArgs("macos-x64", ""); len(got) != 0 {
		t.Fatalf("defaultCCLinkerArgs(macos-x64, empty) = %v, want empty", got)
	}
}

func TestDefaultLinkerSelectionFallsBackWithoutLLD(t *testing.T) {
	withMockLLD(t, false)
	if got := defaultFreestandingLinker(); got != "ld" {
		t.Fatalf("defaultFreestandingLinker() = %q, want ld", got)
	}
	if got := defaultCCLinkerArgs("linux-x64", ""); len(got) != 0 {
		t.Fatalf("defaultCCLinkerArgs(linux-x64, empty) = %v, want empty", got)
	}
	if got := defaultCCLinkerArgs("linux-x64", "lld"); !slices.Equal(got, []string{"-fuse-ld=lld"}) {
		t.Fatalf("defaultCCLinkerArgs(linux-x64, lld) = %v, want [-fuse-ld=lld]", got)
	}
}

package buildruntime_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestActorChildProviderCandidateSourceWireInventoryV3(t *testing.T) {
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	fragment, err := memrt.BuildLinuxX64ActorChildExternalUnselectedFragmentV1()
	if err != nil {
		t.Fatal(err)
	}
	fullWire, err := tobj.MarshalObject(full)
	if err != nil {
		t.Fatal(err)
	}
	fragmentWire, err := tobj.MarshalObject(fragment)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf(
		"%x",
		sha256.Sum256(fullWire),
	); got != "1959ed1e9863d66c825104d787ee8cc74413ff4f9e5633c1b2e010dea6fce5e6" {
		t.Fatalf("full Memory source wire changed: %s", got)
	}
	if got := fmt.Sprintf(
		"%x",
		sha256.Sum256(fragmentWire),
	); got != "df2235381e17964749d920139fdf14abe884ddb4a8e5f2e3130c3c478fcd4cca" {
		t.Fatalf("Actor child fragment wire changed: %s", got)
	}
	counts := map[tobj.RelocKind]int{}
	for _, reloc := range fragment.Relocs {
		counts[reloc.Kind]++
	}
	if len(fragment.Symbols) != 7 || len(fragment.Code) != 72059 ||
		len(fragment.Data) != 1280 || fragment.BSSBytes != 536576 ||
		counts[tobj.RelocCallRel32] != 2 || counts[tobj.RelocDataDisp32] != 14 ||
		counts[tobj.RelocBSSDisp32] != 16 || len(fragment.Relocs) != 32 {
		t.Fatalf(
			"Actor child source inventory changed: symbols=%d code=%d data=%d bss=%d reloc=%v",
			len(fragment.Symbols),
			len(fragment.Code),
			len(fragment.Data),
			fragment.BSSBytes,
			counts,
		)
	}
	t.Logf(
		"full=%x fragment=%x code=%d data=%d bss=%d symbols=%d relocs=%d counts=%v",
		sha256.Sum256(fullWire),
		sha256.Sum256(fragmentWire),
		len(fragment.Code),
		len(fragment.Data),
		fragment.BSSBytes,
		len(fragment.Symbols),
		len(fragment.Relocs),
		counts,
	)
}

func TestActorChildProviderCandidateV3IsDeterministicAndCurrentSelectorRejectsIt(t *testing.T) {
	if standalone, err := memrt.BuildLinuxX64ActorChildExternalObjectV1(); err == nil ||
		standalone != nil {
		t.Fatal("standalone private service unexpectedly became selectable")
	}
	first, err := buildruntime.BuildRuntimeTrustedActorChildProviderCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	second, err := buildruntime.BuildRuntimeTrustedActorChildProviderCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	firstWire, err := tobj.MarshalObject(first.Object)
	if err != nil {
		t.Fatal(err)
	}
	secondWire, err := tobj.MarshalObject(second.Object)
	if err != nil {
		t.Fatal(err)
	}
	if first.GeneratorVersion != 3 || !bytes.Equal(firstWire, secondWire) {
		t.Fatal("candidate identity or bytes are not deterministic")
	}
	if plan, err := linkcore.PrepareRuntimeTrustPlanV1(
		runtimeobjecttrust.ProfileKernelCombined,
		first.Object,
	); err == nil ||
		plan != nil {
		t.Fatal("current RTM-v1 selector accepted unselected V3 candidate")
	}
}

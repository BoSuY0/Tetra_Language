package trustedunits

import (
	"fmt"
	"reflect"
	"sync"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/testkit/clonecheck"
)

// A codegen attestation the constructor accepts beside the plain provider. It
// changes the provider's wire, so the share keeps the two apart.
const standaloneStaticShareVariantForTestV2 = "x64-target-features-v1|portable_baseline|sse2"

func standaloneStaticProviderForShareTestV2(t *testing.T, variant string) *tobj.Object {
	t.Helper()
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	provider.CodegenCacheVariant = variant
	return provider
}

// standaloneStaticUnitsWithoutShareForTestV2 is the constructor with no share.
func standaloneStaticUnitsWithoutShareForTestV2(
	t *testing.T,
	provider *tobj.Object,
) []RuntimeTrustedUnitV1 {
	t.Helper()
	units, err := buildRuntimeTrustedUnitsStandaloneStaticV2(provider, nil)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

func TestStandaloneStaticUnitsShareV2AnswersLikeTheConstructor(t *testing.T) {
	share := newStandaloneStaticUnitsShareV2(standaloneStaticUnitsShareEntriesV2)
	for kept, variant := range []string{"", standaloneStaticShareVariantForTestV2} {
		provider := standaloneStaticProviderForShareTestV2(t, variant)
		want := standaloneStaticUnitsWithoutShareForTestV2(t, provider)
		for request := 0; request < 3; request++ {
			got, err := buildRuntimeTrustedUnitsStandaloneStaticV2(provider, share)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("variant %q, request %d: the share answers unlike the constructor: %v",
					variant, request, err)
			}
			// The caller owns its answer. Nothing it does reaches the next one.
			clonecheck.Scribble(t, &got)
		}
		if len(share.kept) != kept+1 {
			t.Fatalf("variant %q: the share keeps %d unit sets, want %d",
				variant, len(share.kept), kept+1)
		}
	}
}

// A refused provider is never kept: it gets the whole constructor and its own
// error every time, also when the share already keeps the accepted provider.
func TestStandaloneStaticUnitsShareV2NeverKeepsARefusedProvider(t *testing.T) {
	accepted := standaloneStaticProviderForShareTestV2(t, "")
	changes := map[string]func(*tobj.Object) *tobj.Object{
		"absent":    func(*tobj.Object) *tobj.Object { return nil },
		"code":      func(o *tobj.Object) *tobj.Object { o.Code[0] ^= 1; return o },
		"last-code": func(o *tobj.Object) *tobj.Object { o.Code[len(o.Code)-1] ^= 1; return o },
		"reloc":     func(o *tobj.Object) *tobj.Object { o.Relocs[0].Addend++; return o },
		"symbol":    func(o *tobj.Object) *tobj.Object { o.Symbols[0].Offset++; return o },
		"module":    func(o *tobj.Object) *tobj.Object { o.Module += ".other"; return o },
		"padded-variant": func(o *tobj.Object) *tobj.Object {
			o.CodegenCacheVariant = " padded"
			return o
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			refused := change(tobj.CloneObject(accepted))
			_, want := buildRuntimeTrustedUnitsStandaloneStaticV2(refused, nil)
			if want == nil {
				t.Fatal("the constructor accepts the changed provider")
			}
			for _, share := range []*standaloneStaticUnitsShareV2{
				newStandaloneStaticUnitsShareV2(standaloneStaticUnitsShareEntriesV2),
				func() *standaloneStaticUnitsShareV2 {
					share := newStandaloneStaticUnitsShareV2(standaloneStaticUnitsShareEntriesV2)
					if _, err := buildRuntimeTrustedUnitsStandaloneStaticV2(accepted, share); err != nil {
						t.Fatal(err)
					}
					return share
				}(),
			} {
				before := len(share.kept)
				for request := 0; request < 2; request++ {
					units, err := buildRuntimeTrustedUnitsStandaloneStaticV2(refused, share)
					if units != nil || err == nil || err.Error() != want.Error() {
						t.Fatalf("request %d: units %v, error %v; the constructor says %v",
							request, units != nil, err, want)
					}
				}
				if len(share.kept) != before {
					t.Fatalf("the share keeps %d unit sets after a refusal, want %d",
						len(share.kept), before)
				}
			}
		})
	}
}

func TestStandaloneStaticUnitsShareV2BoundsItsEntries(t *testing.T) {
	plain := standaloneStaticProviderForShareTestV2(t, "")
	other := standaloneStaticProviderForShareTestV2(t, standaloneStaticShareVariantForTestV2)
	wantPlain := standaloneStaticUnitsWithoutShareForTestV2(t, plain)
	wantOther := standaloneStaticUnitsWithoutShareForTestV2(t, other)
	plainWire, err := tobj.MarshalObject(plain)
	if err != nil {
		t.Fatal(err)
	}

	// A full share keeps what it has and still answers.
	share := newStandaloneStaticUnitsShareV2(1)
	for request, test := range []struct {
		provider *tobj.Object
		want     []RuntimeTrustedUnitV1
	}{{plain, wantPlain}, {other, wantOther}, {other, wantOther}, {plain, wantPlain}} {
		got, err := buildRuntimeTrustedUnitsStandaloneStaticV2(test.provider, share)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Fatalf("request %d: a full share answers unlike the constructor: %v", request, err)
		}
		if len(share.kept) != 1 || cap(share.kept) != 1 {
			t.Fatalf("request %d: a share for one unit set keeps %d", request, len(share.kept))
		}
	}
	if _, kept := share.find(plainWire); !kept {
		t.Fatal("the full share lost the unit set it kept first")
	}

	// The same wire is kept once.
	share = newStandaloneStaticUnitsShareV2(4)
	share.keep(plainWire, wantPlain)
	share.keep(plainWire, wantPlain)
	if len(share.kept) != 1 {
		t.Fatalf("the share keeps one wire %d times", len(share.kept))
	}

	// No share and a share with no room keep nothing and still answer.
	for name, share := range map[string]*standaloneStaticUnitsShareV2{
		"nil":     nil,
		"no room": newStandaloneStaticUnitsShareV2(0),
	} {
		share.keep(plainWire, wantPlain)
		if _, kept := share.find(plainWire); kept {
			t.Fatalf("%s: the share keeps a unit set", name)
		}
		got, err := buildRuntimeTrustedUnitsStandaloneStaticV2(plain, share)
		if err != nil || !reflect.DeepEqual(got, wantPlain) {
			t.Fatalf("%s: the share answers unlike the constructor: %v", name, err)
		}
	}
}

// The share keeps private copies: what the caller does afterwards to the wire,
// to the provider or to the units it handed over changes no later answer.
func TestStandaloneStaticUnitsShareV2KeepsPrivateCopies(t *testing.T) {
	provider := standaloneStaticProviderForShareTestV2(t, "")
	want := standaloneStaticUnitsWithoutShareForTestV2(t, provider)
	wire, err := tobj.MarshalObject(provider)
	if err != nil {
		t.Fatal(err)
	}
	original := append([]byte(nil), wire...)

	share := newStandaloneStaticUnitsShareV2(2)
	units := standaloneStaticUnitsWithoutShareForTestV2(t, provider)
	share.keep(wire, units)
	clonecheck.Scribble(t, &units)
	wire[len(wire)/2] ^= 1
	if _, kept := share.find(wire); kept {
		t.Fatal("the share vouches for a wire that changed after it was kept")
	}
	got, kept := share.find(original)
	if !kept || !reflect.DeepEqual(got, want) {
		t.Fatal("the kept unit set followed a change the caller made to its own copy")
	}

	// The first answer of the constructor is the caller's too.
	share = newStandaloneStaticUnitsShareV2(2)
	first, err := buildRuntimeTrustedUnitsStandaloneStaticV2(provider, share)
	if err != nil {
		t.Fatal(err)
	}
	clonecheck.Scribble(t, &first)
	clonecheck.Scribble(t, provider)
	second, err := buildRuntimeTrustedUnitsStandaloneStaticV2(
		standaloneStaticProviderForShareTestV2(t, ""), share,
	)
	if err != nil || !reflect.DeepEqual(second, want) {
		t.Fatalf("the kept unit set followed the first caller's changes: %v", err)
	}
}

// The clone copies unit by unit. That reproduces the constructor's result only
// while its units share no memory with each other, which this test holds it to.
func TestStandaloneStaticV2UnitsShareNoMemoryWithEachOther(t *testing.T) {
	provider := standaloneStaticProviderForShareTestV2(t, "")
	want := standaloneStaticUnitsWithoutShareForTestV2(t, provider)
	for name, got := range map[string][]RuntimeTrustedUnitV1{
		"built":  standaloneStaticUnitsWithoutShareForTestV2(t, provider),
		"cloned": cloneRuntimeTrustedUnitsV1(want),
	} {
		for changed := range got {
			clonecheck.Scribble(t, &got[changed])
			if reflect.DeepEqual(got[changed], want[changed]) {
				t.Fatalf("%s: the scribble left unit %d unchanged", name, changed)
			}
			for other := changed + 1; other < len(got); other++ {
				if !reflect.DeepEqual(got[other], want[other]) {
					t.Fatalf("%s: unit %d shares memory with unit %d", name, changed, other)
				}
			}
		}
	}
	if !reflect.DeepEqual(want, standaloneStaticUnitsWithoutShareForTestV2(t, provider)) {
		t.Fatal("a clone shares memory with the units it was made from")
	}
}

// The units are filled by reflection, so a field added to a unit, a closed
// target, a site or the object is covered without a change here.
func TestCloneRuntimeTrustedUnitsV1CopiesEveryFieldAndSharesNoMemory(t *testing.T) {
	filled := func() []RuntimeTrustedUnitV1 {
		var units []RuntimeTrustedUnitV1
		// Cached objects can carry debug types that point to their own type.
		clonecheck.FillTo(t, &units, 9)
		return units
	}
	units := filled()
	clone := cloneRuntimeTrustedUnitsV1(units)
	if !reflect.DeepEqual(clone, units) {
		t.Fatal("the clone differs from the units")
	}
	clonecheck.Scribble(t, &clone)
	if reflect.DeepEqual(clone, units) {
		t.Fatal("the scribble changed nothing")
	}
	if !reflect.DeepEqual(units, filled()) {
		t.Fatal("a change made through the clone reached the units")
	}
	clone = cloneRuntimeTrustedUnitsV1(units)
	clonecheck.Scribble(t, &units)
	if !reflect.DeepEqual(clone, filled()) {
		t.Fatal("a change made to the units reached the clone")
	}

	for name, units := range map[string][]RuntimeTrustedUnitV1{
		"nil":      nil,
		"empty":    {},
		"zero":     {{}},
		"no rows":  {{Object: &tobj.Object{}}},
		"no items": {{ClosedTargets: []RuntimeTrustedClosedTargetV1{}, Sites: []RuntimeTrustedSiteV1{}}},
	} {
		clone := cloneRuntimeTrustedUnitsV1(units)
		if !reflect.DeepEqual(clone, units) || (units == nil) != (clone == nil) {
			t.Fatalf("%s: the clone differs from the units: %#v", name, clone)
		}
	}
}

// Links run side by side in one process over the same share. Run with -race.
func TestStandaloneStaticUnitsShareV2ConcurrentBuilds(t *testing.T) {
	const workers = 6
	providers := []*tobj.Object{
		standaloneStaticProviderForShareTestV2(t, ""),
		standaloneStaticProviderForShareTestV2(t, standaloneStaticShareVariantForTestV2),
	}
	want := make([][]RuntimeTrustedUnitV1, len(providers))
	for index, provider := range providers {
		want[index] = standaloneStaticUnitsWithoutShareForTestV2(t, provider)
	}
	share := newStandaloneStaticUnitsShareV2(standaloneStaticUnitsShareEntriesV2)
	failures := make(chan string, workers)
	var group sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			for step := 0; step < 4; step++ {
				index := (worker + step) % len(providers)
				got, err := buildRuntimeTrustedUnitsStandaloneStaticV2(providers[index], share)
				if err != nil || !reflect.DeepEqual(got, want[index]) {
					failures <- fmt.Sprintf("worker %d, provider %d: %v", worker, index, err)
					return
				}
				// Each link owns its units and writes to them freely.
				clonecheck.Scribble(t, &got)
			}
		}(worker)
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
	if len(share.kept) != len(providers) {
		t.Fatalf("the share keeps %d unit sets, want %d", len(share.kept), len(providers))
	}
}

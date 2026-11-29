package releasecontract

import (
	"reflect"
	"strings"
	"sync"
	"testing"

	"tetra_language/compiler/internal/testkit/clonecheck"
)

// richPoolForTest builds a valid pool that uses every field of a descriptor:
// guards of all three kinds, a type-parameter child and a repeated child.
func richPoolForTest(t *testing.T, seed string) ReleaseDescriptorPoolV1 {
	t.Helper()
	plain := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest(seed, nil))
	guarded := mustFinalizeDescriptorForTest(t, allocationDescriptorForTest(
		"b",
		[]ReleaseGuardV1{dropFlagGuardForTest("guarded.live", "guarded.initialized")},
	))
	runtime := mustFinalizeDescriptorForTest(t, ReleaseDescriptorV1{
		Schema:         ReleaseDescriptorSchemaV1,
		OwnershipClass: ReleaseRuntimeOwned,
		Layout: ReleaseLayoutShapeV1{
			Kind: ReleaseLayoutRuntime, ShapeID: shapeIDForTest("c"),
		},
		Action: ReleaseActionV1{
			Kind:            ReleaseActionRuntimeBuiltin,
			RuntimeActionID: "runtime.close",
		},
	})
	first, second, typeParam := int32(0), int32(1), 0
	enum := compositeDescriptorForTest([]ReleaseChildV1{
		{
			Path:         "case0",
			DescriptorID: plain.ID,
			Guards: []ReleaseGuardV1{{
				ID: "enum.case0", Kind: ReleaseGuardEnumTagEq,
				ValuePath: "tag", ExpectedOrdinal: &first,
			}},
		},
		{
			Path:           "case1",
			TypeParamIndex: &typeParam,
			Guards: []ReleaseGuardV1{{
				ID: "enum.case1", Kind: ReleaseGuardEnumTagEq,
				ValuePath: "tag", ExpectedOrdinal: &second,
			}},
		},
	})
	enum.Layout.Kind = ReleaseLayoutEnum
	enum.Layout.ShapeID = shapeIDForTest("d")
	enum = mustFinalizeDescriptorForTest(t, enum)
	optional := compositeDescriptorForTest([]ReleaseChildV1{{
		Path:         "value",
		DescriptorID: guarded.ID,
		Guards: []ReleaseGuardV1{{
			ID: "optional.present", Kind: ReleaseGuardOptionalPresent, ValuePath: "present",
		}},
	}})
	optional.Layout.Kind = ReleaseLayoutOptional
	optional.Layout.ShapeID = shapeIDForTest("e")
	optional = mustFinalizeDescriptorForTest(t, optional)
	array := compositeDescriptorForTest([]ReleaseChildV1{{
		Path:         "$elem",
		DescriptorID: plain.ID,
		Repeat:       &ReleaseRepeatV1{Count: 3, Reverse: true},
	}})
	array.Layout = ReleaseLayoutShapeV1{
		Kind: ReleaseLayoutArray, ShapeID: shapeIDForTest("a"), Arity: 1, Length: 3,
	}
	array = mustFinalizeDescriptorForTest(t, array)
	root := compositeDescriptorForTest([]ReleaseChildV1{
		{Path: "enum", DescriptorID: enum.ID},
		{Path: "optional", DescriptorID: optional.ID},
		{Path: "array", DescriptorID: array.ID},
		{
			Path:         "handle",
			DescriptorID: runtime.ID,
			Guards:       []ReleaseGuardV1{dropFlagGuardForTest("handle.live", "handle.open")},
		},
	})
	root.EarlyReleaseSafe = false
	root = mustFinalizeDescriptorForTest(t, root)
	pool, err := FinalizeReleaseDescriptorPoolV1([]ReleaseDescriptorV1{
		root, array, optional, enum, runtime, guarded, plain,
	})
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	if err := validateReleaseDescriptorPoolInFullV1(pool); err != nil {
		t.Fatalf("the rich pool is refused: %v", err)
	}
	return pool
}

// fullPoolCheckTextsForTest runs the full check a few times: a pool with more
// than one fault may be refused with a different message each time.
func fullPoolCheckTextsForTest(pool ReleaseDescriptorPoolV1) map[string]bool {
	texts := map[string]bool{}
	for round := 0; round < 12; round++ {
		text := ""
		if err := validateReleaseDescriptorPoolInFullV1(pool); err != nil {
			text = "refused: " + err.Error()
		}
		texts[text] = true
	}
	return texts
}

func requireRulingOfTheFullCheck(
	t *testing.T,
	set *acceptedReleaseDescriptorPoolSetV1,
	name string,
	pool ReleaseDescriptorPoolV1,
) bool {
	t.Helper()
	want := fullPoolCheckTextsForTest(pool)
	got := ""
	if err := set.validate(pool); err != nil {
		got = "refused: " + err.Error()
	}
	if !want[got] {
		t.Fatalf("%s: ruling %q, the full check gives %v", name, got, want)
	}
	return got == ""
}

func TestCloneReleaseDescriptorPoolV1CopiesEveryFieldAndSharesNoMemory(t *testing.T) {
	var pool, want ReleaseDescriptorPoolV1
	clonecheck.Fill(t, &pool)
	clonecheck.Fill(t, &want)
	clone := cloneReleaseDescriptorPoolV1(pool)
	if !reflect.DeepEqual(clone, pool) {
		t.Fatal("the clone differs from the pool")
	}
	clonecheck.Scribble(t, &clone)
	if reflect.DeepEqual(clone, want) {
		t.Fatal("the scribble changed nothing")
	}
	if !reflect.DeepEqual(pool, want) {
		t.Fatal("a change made through the clone reached the pool")
	}

	for name, pool := range map[string]ReleaseDescriptorPoolV1{
		"zero":  {},
		"empty": {Descriptors: []ReleaseDescriptorV1{}},
		"empty inside": {Descriptors: []ReleaseDescriptorV1{{
			Guards:   []ReleaseGuardV1{},
			Children: []ReleaseChildV1{{Guards: []ReleaseGuardV1{}}, {}},
		}, {}}},
	} {
		if clone := cloneReleaseDescriptorPoolV1(pool); !reflect.DeepEqual(clone, pool) {
			t.Fatalf("%s: the clone differs from the pool: %#v", name, clone)
		}
	}
}

// The pools are filled by reflection, so a field added to a descriptor, a
// child or a guard is changed here too, and an equality function that does not
// look at it fails the test.
func TestSameReleaseDescriptorPoolV1ReportsEveryChange(t *testing.T) {
	var pool, other ReleaseDescriptorPoolV1
	clonecheck.Fill(t, &pool)
	clonecheck.Fill(t, &other)
	same := func(left, right *ReleaseDescriptorPoolV1) bool {
		forth := sameReleaseDescriptorPoolV1(left, right)
		if back := sameReleaseDescriptorPoolV1(right, left); forth != back {
			t.Fatal("the answer depends on which pool comes first")
		}
		return forth
	}
	if !same(&pool, &other) {
		t.Fatal("two pools filled alike are told apart")
	}
	changes := 0
	clonecheck.EachChange(t, &other, func(change string) {
		changes++
		if same(&pool, &other) {
			t.Fatalf("change %q goes unnoticed", change)
		}
	})
	if changes < 100 {
		t.Fatalf("only %d changes were tried", changes)
	}
	if !same(&pool, &other) {
		t.Fatal("the pool was not put back")
	}

	// A nil slice and an empty one are told apart at every level.
	empty := ReleaseDescriptorPoolV1{Descriptors: []ReleaseDescriptorV1{{
		Guards:   []ReleaseGuardV1{},
		Children: []ReleaseChildV1{{Guards: []ReleaseGuardV1{}}},
	}}}
	type pool1 = ReleaseDescriptorPoolV1
	for name, change := range map[string]func(*pool1){
		"descriptors":  func(pool *pool1) { pool.Descriptors = nil },
		"guards":       func(pool *pool1) { pool.Descriptors[0].Guards = nil },
		"children":     func(pool *pool1) { pool.Descriptors[0].Children = nil },
		"child guards": func(pool *pool1) { pool.Descriptors[0].Children[0].Guards = nil },
	} {
		changed := cloneReleaseDescriptorPoolV1(empty)
		if !same(&empty, &changed) {
			t.Fatalf("%s: a clone is told apart from its pool", name)
		}
		change(&changed)
		if same(&empty, &changed) {
			t.Fatalf("%s: nil and empty are taken for the same", name)
		}
	}
}

// After a pool is accepted and kept, every single change to it is ruled on as
// the full check rules on it. No change slips through on the kept copy.
func TestAcceptedReleaseDescriptorPoolRulesOnEveryChangeLikeTheFullCheck(t *testing.T) {
	set := newAcceptedReleaseDescriptorPoolSetV1(4)
	pool := richPoolForTest(t, "1")
	for round := 0; round < 3; round++ {
		if err := set.validate(pool); err != nil {
			t.Fatalf("round %d: the rich pool is refused: %v", round, err)
		}
	}
	if len(set.byDigest) != 1 || len(set.digests) != 1 {
		t.Fatalf("%d pools are kept after one was accepted", len(set.byDigest))
	}

	changed := cloneReleaseDescriptorPoolV1(pool)
	changes, refused := 0, 0
	clonecheck.EachChange(t, &changed, func(change string) {
		changes++
		// Twice: a refusal must not be remembered either.
		for round := 0; round < 2; round++ {
			accepted := requireRulingOfTheFullCheck(t, set, change, changed)
			if !accepted && round == 0 {
				refused++
			}
			// The one change the full check lets through is an empty slice
			// that became nil: it reads both as no elements.
			if accepted && !strings.HasSuffix(change, " set to nil") {
				t.Fatalf("change %q is accepted", change)
			}
		}
	})
	if changes < 150 || refused < 100 || refused == changes {
		t.Fatalf("%d changes were tried and %d refused", changes, refused)
	}
	if len(set.byDigest) != 1 {
		t.Fatalf("%d pools are kept after refusals", len(set.byDigest))
	}
	// The kept pool is the last accepted spelling of the same pool.
	kept := set.byDigest[pool.Digest]
	if kept == nil || validateReleaseDescriptorPoolInFullV1(*kept) != nil || !reflect.DeepEqual(
		CanonicalReleaseDescriptorPoolV1(*kept), CanonicalReleaseDescriptorPoolV1(pool),
	) {
		t.Fatal("the kept pool is not the accepted one")
	}

	// Spellings the full check accepts are accepted, each by the full check.
	spaced := cloneReleaseDescriptorPoolV1(pool)
	spaced.Schema = " " + spaced.Schema + "\n"
	spaced.Descriptors[2].Layout.ShapeID += " "
	reversed := cloneReleaseDescriptorPoolV1(pool)
	for left, right := 0, len(reversed.Descriptors)-1; left < right; left, right = left+1, right-1 {
		reversed.Descriptors[left], reversed.Descriptors[right] =
			reversed.Descriptors[right], reversed.Descriptors[left]
	}
	for name, respelled := range map[string]ReleaseDescriptorPoolV1{
		"spaces": spaced, "another order": reversed,
	} {
		if !requireRulingOfTheFullCheck(t, set, name, respelled) {
			t.Fatalf("%s: the pool is refused", name)
		}
		if kept := set.byDigest[pool.Digest]; kept == nil || !reflect.DeepEqual(*kept, respelled) {
			t.Fatalf("%s: the last accepted spelling is not the kept one", name)
		}
	}
	if len(set.byDigest) != 1 || len(set.digests) != 1 {
		t.Fatalf("%d pools are kept for one digest", len(set.byDigest))
	}
}

// The set keeps its own copy: what a caller does to its pool afterwards has
// no effect on what was accepted.
func TestAcceptedReleaseDescriptorPoolIsNotTheCallersMemory(t *testing.T) {
	set := newAcceptedReleaseDescriptorPoolSetV1(4)
	pool, want := richPoolForTest(t, "1"), richPoolForTest(t, "1")
	if err := set.validate(pool); err != nil {
		t.Fatalf("the rich pool is refused: %v", err)
	}
	clonecheck.Scribble(t, &pool)
	if kept := set.byDigest[want.Digest]; kept == nil || !reflect.DeepEqual(*kept, want) {
		t.Fatal("a change to the caller's pool reached the kept one")
	}
	if requireRulingOfTheFullCheck(t, set, "scribbled", pool) {
		t.Fatal("a scribbled pool is accepted")
	}
	if err := set.validate(want); err != nil {
		t.Fatalf("the pool is refused after the caller's copy changed: %v", err)
	}
}

func TestAcceptedReleaseDescriptorPoolsDropTheOldestFirst(t *testing.T) {
	set := newAcceptedReleaseDescriptorPoolSetV1(2)
	pools := []ReleaseDescriptorPoolV1{
		richPoolForTest(t, "1"), richPoolForTest(t, "2"), richPoolForTest(t, "3"),
	}
	keeps := func(pool ReleaseDescriptorPoolV1) bool { return set.byDigest[pool.Digest] != nil }
	for step, test := range []struct {
		accept int
		kept   [3]bool
	}{
		{0, [3]bool{true, false, false}},
		{1, [3]bool{true, true, false}},
		{0, [3]bool{true, true, false}},
		{2, [3]bool{false, true, true}},
		{1, [3]bool{false, true, true}},
		{0, [3]bool{true, false, true}},
		{1, [3]bool{true, true, false}},
	} {
		if err := set.validate(pools[test.accept]); err != nil {
			t.Fatalf("step %d: %v", step, err)
		}
		if got := [3]bool{keeps(pools[0]), keeps(pools[1]), keeps(pools[2])}; got != test.kept {
			t.Fatalf("step %d: kept %v, want %v", step, got, test.kept)
		}
		if len(set.byDigest) > 2 || len(set.digests) != len(set.byDigest) {
			t.Fatalf("step %d: %d pools and %d digests", step, len(set.byDigest), len(set.digests))
		}
	}
}

func TestAcceptedReleaseDescriptorPoolsServeManyCallersAtOnce(t *testing.T) {
	set := newAcceptedReleaseDescriptorPoolSetV1(2)
	pools := []ReleaseDescriptorPoolV1{
		richPoolForTest(t, "1"), richPoolForTest(t, "2"), richPoolForTest(t, "3"),
	}
	broken := cloneReleaseDescriptorPoolV1(pools[0])
	broken.Descriptors[0].EarlyReleaseSafe = !broken.Descriptors[0].EarlyReleaseSafe
	want := validateReleaseDescriptorPoolInFullV1(broken)
	if want == nil {
		t.Fatal("the broken pool is accepted")
	}
	var callers sync.WaitGroup
	failures := make(chan string, 64)
	for caller := 0; caller < 8; caller++ {
		callers.Add(1)
		go func(caller int) {
			defer callers.Done()
			for round := 0; round < 40; round++ {
				if err := set.validate(pools[(caller+round)%len(pools)]); err != nil {
					failures <- "a valid pool is refused: " + err.Error()
					return
				}
				if err := set.validate(broken); err == nil || err.Error() != want.Error() {
					failures <- "the broken pool is not refused as the full check refuses it"
					return
				}
			}
		}(caller)
	}
	callers.Wait()
	close(failures)
	for failure := range failures {
		t.Fatal(failure)
	}
}

// A binding check rules on its pool every time, so the ruling on a pool that
// was accepted before must cost no allocation.
func TestValidateReleaseDescriptorPoolV1RulesOnAnAcceptedPoolWithoutAllocating(t *testing.T) {
	pool := richPoolForTest(t, "1")
	if err := ValidateReleaseDescriptorPoolV1(pool); err != nil {
		t.Fatalf("the rich pool is refused: %v", err)
	}
	again := cloneReleaseDescriptorPoolV1(pool)
	var err error
	allocations := testing.AllocsPerRun(100, func() {
		err = ValidateReleaseDescriptorPoolV1(again)
	})
	if err != nil || allocations != 0 {
		t.Fatalf("the second ruling: %v, %v allocations, want none", err, allocations)
	}

	again.Descriptors[0].EarlyReleaseSafe = !again.Descriptors[0].EarlyReleaseSafe
	err = ValidateReleaseDescriptorPoolV1(again)
	want := validateReleaseDescriptorPoolInFullV1(again)
	if err == nil || want == nil || err.Error() != want.Error() ||
		!strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("a changed pool: %v, the full check gives %v", err, want)
	}
}

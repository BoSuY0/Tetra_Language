package memorypipeline

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/testkit/jsoncheck"
)

// digestFunction and digestPLIR copy less than the reference code in
// digest_reference_test.go: a string list that needs no sorting is shared
// with the program. The tests in this file hold them to the reference: the
// same canonical form, the same digests, a program that is left as it was,
// and no shared memory but those lists.

// editHeld calls edit with every value that value holds and that can be set,
// a holder before what it holds. What a map holds is edited in a copy that is
// put back.
func editHeld(value reflect.Value, edit func(value reflect.Value)) {
	if !value.CanSet() {
		return
	}
	edit(value)
	switch value.Kind() {
	case reflect.Pointer:
		if !value.IsNil() {
			editHeld(value.Elem(), edit)
		}
	case reflect.Slice, reflect.Array:
		for index := range value.Len() {
			editHeld(value.Index(index), edit)
		}
	case reflect.Map:
		for _, key := range value.MapKeys() {
			held := reflect.New(value.Type().Elem()).Elem()
			held.Set(value.MapIndex(key))
			editHeld(held, edit)
			value.SetMapIndex(key, held)
		}
	case reflect.Struct:
		for index := range value.NumField() {
			editHeld(value.Field(index), edit)
		}
	}
}

func isStringList(value reflect.Value) bool {
	return value.Kind() == reflect.Slice && value.Type().Elem().Kind() == reflect.String
}

// orderLists puts every string list fn holds in sorted order, or in the
// reverse of it.
func orderLists(fn *plir.Function, descending bool) {
	editHeld(reflect.ValueOf(fn).Elem(), func(value reflect.Value) {
		if !isStringList(value) {
			return
		}
		texts := make([]string, value.Len())
		for index := range texts {
			texts[index] = value.Index(index).String()
		}
		slices.Sort(texts)
		if descending {
			slices.Reverse(texts)
		}
		for index, text := range texts {
			value.Index(index).SetString(text)
		}
	})
}

// emptyLists makes every slice of fn that has no elements nil, or empty but
// not nil.
func emptyLists(fn *plir.Function, toNil bool) {
	editHeld(reflect.ValueOf(fn).Elem(), func(value reflect.Value) {
		if value.Kind() != reflect.Slice || value.Len() != 0 {
			return
		}
		if toNil {
			value.SetZero()
		} else {
			value.Set(reflect.MakeSlice(value.Type(), 0, 0))
		}
	})
}

// repeatRows puts seven copies of every row of fn in its place, in a random
// order, so that rows with one sort key are many and sort.Slice has more
// rows than it sorts by insertion. The first two copies are the row itself
// and share its lists. Each of the others differs from it in a field the
// rows are not sorted by and has lists of its own, sorted in odd copies and
// in reverse order in even ones.
func repeatRows(fn *plir.Function, random *rand.Rand) {
	function := reflect.ValueOf(fn).Elem()
	for index := range function.NumField() {
		rows := function.Field(index)
		if rows.Kind() != reflect.Slice || rows.Type().Elem().Kind() != reflect.Struct {
			continue
		}
		repeated := reflect.MakeSlice(rows.Type(), 0, 7*rows.Len())
		for copyNumber := range 7 {
			for number := range rows.Len() {
				repeated = reflect.Append(repeated, rows.Index(number))
				if copyNumber >= 2 {
					markRow(repeated.Index(repeated.Len()-1), copyNumber)
				}
			}
		}
		random.Shuffle(repeated.Len(), reflect.Swapper(repeated.Interface()))
		rows.Set(repeated)
	}
}

func markRow(row reflect.Value, copyNumber int) {
	for index := range row.NumField() {
		if field := row.Field(index); field.CanSet() {
			if list, ok := field.Addr().Interface().(*[]string); ok {
				*list = markedList(*list, copyNumber)
			}
		}
	}
	mark := fmt.Sprintf("copy %d", copyNumber)
	switch row := row.Addr().Interface().(type) {
	case *plir.Operation:
		row.Note = mark
		row.ReleaseUses = slices.Clone(row.ReleaseUses)
		for index := range row.ReleaseUses {
			row.ReleaseUses[index].GuardIDs = markedList(
				row.ReleaseUses[index].GuardIDs, copyNumber,
			)
		}
	case *plir.BasicBlock:
		row.Source = mark
	case *plir.Value:
		row.Type = mark
	case *plir.Fact:
		row.Reason = mark
	case *plir.ProofGuard:
		row.Dominates = append(slices.Clone(row.Dominates), plir.ProofUse{Source: mark})
	}
}

func markedList(list []string, copyNumber int) []string {
	out := make([]string, len(list))
	for index, text := range list {
		out[index] = fmt.Sprintf("%d %s", copyNumber, text)
	}
	slices.Sort(out)
	if copyNumber%2 == 0 {
		slices.Reverse(out)
	}
	return out
}

// functionVariantsForTest are the ways a sample of jsoncheck is changed
// before it is digested.
var functionVariantsForTest = []struct {
	name   string
	change func(fn *plir.Function, random *rand.Rand)
}{
	{"as made", func(*plir.Function, *rand.Rand) {}},
	{"lists sorted", func(fn *plir.Function, _ *rand.Rand) { orderLists(fn, false) }},
	{"lists reversed", func(fn *plir.Function, _ *rand.Rand) { orderLists(fn, true) }},
	{"empty lists not nil", func(fn *plir.Function, _ *rand.Rand) { emptyLists(fn, false) }},
	{"empty lists nil", func(fn *plir.Function, _ *rand.Rand) { emptyLists(fn, true) }},
	{"rows repeated", repeatRows},
}

type namedFunctionForTest struct {
	name string
	fn   *plir.Function
}

// sampleFunctionsForTest returns every sample of jsoncheck in every variant.
// Two calls return equal functions that share no memory.
func sampleFunctionsForTest() []namedFunctionForTest {
	var out []namedFunctionForTest
	for _, variant := range functionVariantsForTest {
		random := rand.New(rand.NewPCG(20261112, uint64(len(variant.name))))
		for number, fn := range jsoncheck.Samples[plir.Function]() {
			variant.change(fn, random)
			out = append(out, namedFunctionForTest{
				name: fmt.Sprintf("sample %d, %s", number, variant.name),
				fn:   fn,
			})
		}
	}
	return out
}

// builtStatesForTest are states Build makes of programs that have islands,
// loops that keep an owner, guarded views and plain values.
var builtStatesForTest struct {
	once   sync.Once
	states map[string]*State
}

const islandLifecycleSourceForTest = `
func origin() -> island
uses alloc, islands, mem:
    unsafe:
        let value: island = core.island_new(16)
        return value

func relay(value: consume island) -> island:
    return value

func sink(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int
uses alloc, islands, mem:
    let born: island = origin()
    let moved: island = relay(born)
    return sink(moved)
`

func builtStates(t *testing.T) map[string]*State {
	t.Helper()
	builtStatesForTest.once.Do(func() {
		states := map[string]*State{}
		fixture, err := Build(checkedProgram(t, memoryPipelineFixture), Options{
			Target:    "linux-x64",
			AllocPlan: allocplan.Options{EnableStackLowering: true},
		})
		if err != nil {
			t.Fatalf("Build fixture: %v", err)
		}
		states["fixture"] = fixture

		program, err := frontend.Parse([]byte(islandLifecycleSourceForTest))
		if err != nil {
			t.Fatalf("Parse island lifecycle: %v", err)
		}
		checked, err := semantics.Check(program)
		if err != nil {
			t.Fatalf("Check island lifecycle: %v", err)
		}
		if states["island lifecycle"], err = Build(checked, Options{}); err != nil {
			t.Fatalf("Build island lifecycle: %v", err)
		}

		_, states["loop owner"] = loopCurrentOwnerCheckedPipelineV1(
			t, loopCurrentOwnerPipelineSourceV1,
		)
		_, states["guarded view"] = loopCurrentOwnerCheckedPipelineV1(
			t, guardedViewSealCheckedSourceV3,
		)
		builtStatesForTest.states = states
	})
	if builtStatesForTest.states == nil {
		t.Fatal("the states could not be built")
	}
	return builtStatesForTest.states
}

func referenceDigestFunction(fn *plir.Function) plir.Function {
	out := referenceCloneFunction(*fn)
	referenceNormalizeFunction(&out)
	return out
}

func checkDigestFunction(t *testing.T, name string, fn *plir.Function) {
	t.Helper()
	before := mustJSON(t, fn)
	want := referenceDigestFunction(fn)
	got := digestFunction(fn)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: digestFunction gives\n%s\nwant\n%s",
			name, mustJSON(t, got), mustJSON(t, want))
	}
	digest, err := digestPayload(&got)
	if wantDigest := jsoncheck.Digest(t, "", want); err != nil || digest != wantDigest {
		t.Errorf("%s: digest %q, error %v, want %q", name, digest, err, wantDigest)
	}
	if after := mustJSON(t, fn); after != before {
		t.Errorf("%s: the function was changed\nbefore: %s\nafter:  %s", name, before, after)
	}
}

func TestDigestFunctionGivesTheReferenceForm(t *testing.T) {
	samples := sampleFunctionsForTest()
	forms := map[string]bool{}
	for _, sample := range samples {
		checkDigestFunction(t, sample.name, sample.fn)
		forms[mustJSON(t, referenceDigestFunction(sample.fn))] = true
	}
	if len(forms) < len(samples)/2 {
		t.Fatalf("%d samples have %d canonical forms", len(samples), len(forms))
	}
	functions := 0
	for name, state := range builtStates(t) {
		for index := range state.PLIR.Funcs {
			fn := &state.PLIR.Funcs[index]
			checkDigestFunction(t, name+": "+fn.Name, fn)
			functions++
		}
	}
	if functions < 8 {
		t.Fatalf("the built states have %d functions", functions)
	}
}

// The reference code sorts some lists after it sorts the rows that hold
// them; digestFunction sorts every list first. A sample must have both kinds
// of rows for the comparison to tell the two apart.
func TestRepeatedRowsHaveSortedAndUnsortedLists(t *testing.T) {
	fn := functionWithEveryListForTest(t, "a", "b", "c")
	repeatRows(fn, rand.New(rand.NewPCG(1, 2)))
	checkDigestFunction(t, "every list, rows repeated", fn)
	if len(fn.Ops) <= 12 || len(fn.Blocks) <= 12 || len(fn.Facts) <= 12 {
		t.Fatalf("%d ops, %d blocks, %d facts", len(fn.Ops), len(fn.Blocks), len(fn.Facts))
	}
	sorted, unsorted, notes := 0, 0, map[string]bool{}
	for _, block := range fn.Blocks {
		if len(block.Preds) < 2 {
			t.Fatalf("a block has %d preds", len(block.Preds))
		}
		if slices.IsSorted(block.Preds) {
			sorted++
		} else {
			unsorted++
		}
	}
	for _, op := range fn.Ops {
		notes[op.Note] = true
	}
	if sorted == 0 || unsorted == 0 || len(notes) < 6 {
		t.Fatalf("%d sorted, %d unsorted lists, %d notes", sorted, unsorted, len(notes))
	}
	if reflect.DeepEqual(digestFunction(fn).Ops, fn.Ops) {
		t.Fatal("the ops are in canonical order before they are sorted")
	}
}

// heldMemory is memory a value points at: the elements of a slice, the
// target of a pointer or a map.
type heldMemory struct {
	typ reflect.Type
	at  unsafe.Pointer
}

// memoryOf lists the memory value holds, each with the places that hold it.
// A place is a path of field names; "[]" stands for every element of a slice
// and "{}" for every value of a map.
func memoryOf(value reflect.Value, path string, into map[heldMemory][]string) {
	hold := func() {
		memory := heldMemory{value.Type(), value.UnsafePointer()}
		into[memory] = append(into[memory], strings.TrimPrefix(path, "."))
	}
	switch value.Kind() {
	case reflect.Pointer:
		if !value.IsNil() {
			hold()
			memoryOf(value.Elem(), path, into)
		}
	case reflect.Interface:
		if !value.IsNil() {
			memoryOf(value.Elem(), path, into)
		}
	case reflect.Slice:
		if value.Cap() > 0 {
			hold()
		}
		for index := range value.Len() {
			memoryOf(value.Index(index), path+"[]", into)
		}
	case reflect.Array:
		for index := range value.Len() {
			memoryOf(value.Index(index), path+"[]", into)
		}
	case reflect.Map:
		if !value.IsNil() {
			hold()
		}
		for walk := value.MapRange(); walk.Next(); {
			memoryOf(walk.Value(), path+"{}", into)
		}
	case reflect.Struct:
		for index := range value.NumField() {
			memoryOf(value.Field(index), path+"."+value.Type().Field(index).Name, into)
		}
	}
}

// sharedPlaces returns the places of got that hold memory in also holds.
func sharedPlaces(got, in *plir.Function) []string {
	mine, theirs := map[heldMemory][]string{}, map[heldMemory][]string{}
	memoryOf(reflect.ValueOf(got).Elem(), "", mine)
	memoryOf(reflect.ValueOf(in).Elem(), "", theirs)
	var out []string
	for memory, places := range mine {
		if _, shared := theirs[memory]; shared {
			out = append(out, places...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// orderedListPlaces are the lists whose order is part of a function, and
// sortedListPlaces the lists that are digested in sorted order.
var (
	orderedListPlaces = []string{
		"Ops[].CallArgDirectLocalsV2",
		"Ops[].Inputs",
		"Ops[].Outputs",
	}
	sortedListPlaces = []string{
		"Blocks[].Ops",
		"Blocks[].Preds",
		"Blocks[].Succs",
		"CleanupPlan[].GuardIDs",
		"Dominators[].Dominators",
		"Facts[].Uses",
		"Ops[].ReleaseUses[].GuardIDs",
		"ProofTerms[].FactsUsed",
		"RangeFacts[].Derivation",
	}
)

// functionWithEveryListForTest returns a function in which every string list
// has three texts in the given order and memory of its own.
func functionWithEveryListForTest(t *testing.T, texts ...string) *plir.Function {
	t.Helper()
	fn := jsoncheck.Samples[plir.Function]()[1]
	for index := range fn.Ops {
		if len(fn.Ops[index].ReleaseUses) == 0 {
			fn.Ops[index].ReleaseUses = []plir.ReleaseUseV1{{BindingID: "use"}}
		}
	}
	editHeld(reflect.ValueOf(fn).Elem(), func(value reflect.Value) {
		if !isStringList(value) {
			return
		}
		value.Set(reflect.MakeSlice(value.Type(), len(texts), len(texts)))
		for index, text := range texts {
			value.Index(index).SetString(text)
		}
	})
	held := map[heldMemory][]string{}
	memoryOf(reflect.ValueOf(fn).Elem(), "", held)
	var places []string
	for _, of := range held {
		places = append(places, of...)
	}
	for _, place := range slices.Concat(orderedListPlaces, sortedListPlaces) {
		if !slices.Contains(places, place) {
			t.Fatalf("the sample has no list at %s", place)
		}
	}
	return fn
}

func TestDigestFunctionSharesOnlyListsItNeverWrites(t *testing.T) {
	for _, test := range []struct {
		name   string
		texts  []string
		shared []string
	}{
		{"sorted", []string{"a", "b", "c"}, slices.Concat(orderedListPlaces, sortedListPlaces)},
		{"equal", []string{"a", "a", "a"}, slices.Concat(orderedListPlaces, sortedListPlaces)},
		{"unsorted", []string{"c", "b", "a"}, orderedListPlaces},
		{"last out of order", []string{"a", "c", "b"}, orderedListPlaces},
	} {
		fn := functionWithEveryListForTest(t, test.texts...)
		before := mustJSON(t, fn)
		reference := referenceCloneFunction(*fn)
		referenceShared := sharedPlaces(&reference, fn)
		for _, place := range test.shared {
			if slices.Contains(referenceShared, place) {
				t.Fatalf("%s: the reference clone shares %s", test.name, place)
			}
		}
		want := slices.Concat(referenceShared, test.shared)
		slices.Sort(want)

		got := digestFunction(fn)
		if shared := sharedPlaces(&got, fn); !slices.Equal(shared, want) {
			t.Errorf("%s: digestFunction shares\n%q\nwant\n%q", test.name, shared, want)
		}
		program := digestPLIR(&plir.Program{Funcs: []plir.Function{*fn}})
		if shared := sharedPlaces(&program.Funcs[0], fn); !slices.Equal(shared, want) {
			t.Errorf("%s: digestPLIR shares\n%q\nwant\n%q", test.name, shared, want)
		}
		if after := mustJSON(t, fn); after != before {
			t.Errorf("%s: the function was changed\nbefore: %s\nafter:  %s",
				test.name, before, after)
		}
		if !reflect.DeepEqual(got, referenceDigestFunction(fn)) {
			t.Errorf("%s: digestFunction does not give the reference form", test.name)
		}
	}
}

func TestListsOfADigestedFunction(t *testing.T) {
	unsorted, reversed := []string{"b", "a"}, []string{"b", "a"}
	sorted := []string{"a", "b"}
	for _, test := range []struct {
		name          string
		list          func(values []string) []string
		in, want      []string
		wantSameAsIn  bool
		wantInAfter   []string
		wantNilResult bool
	}{
		{"ordered nil", orderedStrings, nil, nil, false, nil, true},
		{"ordered empty", orderedStrings, []string{}, nil, false, []string{}, true},
		{"ordered kept", orderedStrings, unsorted, reversed, true, reversed, false},
		{"sorted nil", sortedStrings, nil, nil, false, nil, true},
		{"sorted empty", sortedStrings, make([]string, 0, 4), nil, false, []string{}, true},
		{"sorted one", sortedStrings, []string{"a"}, []string{"a"}, true, []string{"a"}, false},
		{"sorted kept", sortedStrings, sorted, []string{"a", "b"}, true, []string{"a", "b"}, false},
		{"sorted copy", sortedStrings, unsorted, []string{"a", "b"}, false, reversed, false},
	} {
		got := test.list(test.in)
		if !slices.Equal(got, test.want) || (got == nil) != test.wantNilResult {
			t.Errorf("%s: got %#v, want %#v", test.name, got, test.want)
		}
		if same := len(got) > 0 && &got[0] == &test.in[0]; same != test.wantSameAsIn {
			t.Errorf("%s: the result is the list itself: %v", test.name, same)
		}
		if !slices.Equal(test.in, test.wantInAfter) {
			t.Errorf("%s: the list became %#v", test.name, test.in)
		}
	}
}

// sampleProgramForTest returns a program of every sample function, with many
// functions under one module and name.
func sampleProgramForTest() *plir.Program {
	prog := jsoncheck.Samples[plir.Program]()[1]
	prog.Funcs = nil
	for number, sample := range sampleFunctionsForTest() {
		sample.fn.Module = []string{"", "a", "b"}[number%3]
		sample.fn.Name = []string{"f", "g", "h", "f\x00g"}[number/3%4]
		prog.Funcs = append(prog.Funcs, *sample.fn)
	}
	return prog
}

func programsForTest(t *testing.T) map[string]*plir.Program {
	t.Helper()
	programs := map[string]*plir.Program{
		"nil":         nil,
		"no function": {Schema: "schema", ReleaseABI: "abi"},
		"permutation": permutationProgram(),
		"permuted":    permutedProgram(),
		"samples":     sampleProgramForTest(),
	}
	for number, prog := range jsoncheck.Samples[plir.Program]() {
		programs[fmt.Sprintf("program sample %d", number)] = prog
	}
	for name, state := range builtStates(t) {
		programs["built: "+name] = state.PLIR
	}
	return programs
}

func referenceFunctionDigests(t *testing.T, prog *plir.Program) map[string]string {
	t.Helper()
	want := map[string]string{}
	for index := range prog.Funcs {
		fn := &prog.Funcs[index]
		want[functionKey(*fn)] = jsoncheck.Digest(t, "", referenceDigestFunction(fn))
	}
	return want
}

func TestDigestPLIRGivesTheReferenceProgram(t *testing.T) {
	for name, prog := range programsForTest(t) {
		before := mustJSON(t, prog)
		want := referenceNormalizePLIR(prog)
		if got := digestPLIR(prog); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: digestPLIR gives\n%s\nwant\n%s",
				name, mustJSON(t, got), mustJSON(t, want))
		}
		if prog == nil {
			_, err := incrementalPLIRFunctionDigests(prog, nil, nil)
			if err == nil || err.Error() != "memorypipeline: missing PLIR program" {
				t.Errorf("%s: function digests fail with %v", name, err)
			}
			continue
		}
		digests, err := incrementalPLIRFunctionDigests(prog, nil, nil)
		if wantDigests := referenceFunctionDigests(t, prog); err != nil ||
			!reflect.DeepEqual(digests, wantDigests) {
			t.Errorf("%s: function digests %v, error %v, want %v", name, digests, err, wantDigests)
		}
		if after := mustJSON(t, prog); after != before {
			t.Errorf("%s: the program was changed", name)
		}
	}
	samples := sampleProgramForTest()
	if keys := referenceFunctionDigests(t, samples); len(samples.Funcs) < 10*len(keys) {
		t.Fatalf("%d functions have %d keys", len(samples.Funcs), len(keys))
	}
}

// Digests are taken of one program by many builds at once.
func TestDigestsOfOneProgramAtOnce(t *testing.T) {
	prog := sampleProgramForTest()
	before := mustJSON(t, prog)
	want := referenceNormalizePLIR(prog)
	wantDigests := referenceFunctionDigests(t, prog)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if got := digestPLIR(prog); !reflect.DeepEqual(got, want) {
				t.Error("digestPLIR does not give the reference program")
			}
			digests, err := incrementalPLIRFunctionDigests(prog, nil, nil)
			if err != nil || !reflect.DeepEqual(digests, wantDigests) {
				t.Errorf("function digests differ from the reference, error %v", err)
			}
		})
	}
	group.Wait()
	if after := mustJSON(t, prog); after != before {
		t.Error("the program was changed")
	}
}

func eachOfFacts(
	facts []memoryfacts.Fact, failure error,
) func(yield func(id memoryfacts.FactID, function string)) error {
	return func(yield func(id memoryfacts.FactID, function string)) error {
		for _, fact := range facts {
			yield(fact.ID, fact.FunctionID)
		}
		return failure
	}
}

func factsForTest(pairs ...string) []memoryfacts.Fact {
	var facts []memoryfacts.Fact
	for index := 0; index < len(pairs); index += 2 {
		facts = append(facts, memoryfacts.Fact{
			FunctionID: pairs[index],
			ID:         memoryfacts.FactID(pairs[index+1]),
		})
	}
	return facts
}

func TestFactIDsByFunctionGivesTheReferenceIndex(t *testing.T) {
	var many []string
	for number := range 40 {
		many = append(many, []string{"main", "helper", ""}[number%3])
		many = append(many, fmt.Sprintf("fact:%02d", (number*7)%20))
	}
	for name, facts := range map[string][]memoryfacts.Fact{
		"nothing":             nil,
		"one":                 factsForTest("main", "a"),
		"out of order":        factsForTest("main", "c", "main", "a", "main", "b"),
		"twice":               factsForTest("main", "b", "main", "a", "main", "b", "main", "a"),
		"twice in a row":      factsForTest("main", "a", "main", "a"),
		"no ID":               factsForTest("main", "", "main", "a", "helper", ""),
		"only without ID":     factsForTest("main", "", "main", ""),
		"no function":         factsForTest("", "b", "", "a", "main", "c"),
		"one ID, two holders": factsForTest("main", "a", "helper", "a", "main", "b"),
		"many":                factsForTest(many...),
	} {
		want := referenceSourceFactIDsByFunction(facts)
		got, err := factIDsByFunction(eachOfFacts(facts, nil))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, error %v, want %v", name, got, err, want)
		}
	}

	failure := errors.New("the graph is not valid")
	got, err := factIDsByFunction(eachOfFacts(factsForTest("main", "a"), failure))
	if got != nil || err != failure {
		t.Errorf("after a failure: got %v, error %v", got, err)
	}
}

func TestSourceFactIDsReadWhatSnapshotLists(t *testing.T) {
	listed := 0
	for name, state := range builtStates(t) {
		snapshot, err := state.Snapshot()
		if err != nil {
			t.Fatalf("%s: Snapshot: %v", name, err)
		}
		want := referenceSourceFactIDsByFunction(snapshot.Facts())
		got, err := state.sourceFactIDsByFunction()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, error %v, want %v", name, got, err, want)
		}
		for _, ids := range want {
			listed += len(ids)
		}
	}
	if listed < 20 {
		t.Fatalf("the built states list %d facts", listed)
	}

	fixture := builtStates(t)["fixture"]
	early, noGraph := *fixture, *fixture
	early.Phase = "no such phase"
	noGraph.Graph = nil
	for _, test := range []struct {
		name  string
		state *State
		want  string
	}{
		{"nil state", nil, "memorypipeline: nil state"},
		{
			"unknown phase", &early,
			`memorypipeline: phase "no such phase" is before required phase "plir"`,
		},
		{"missing graph", &noGraph, "memorypipeline: missing graph"},
		{
			"nothing at all", &State{},
			`memorypipeline: phase "" is before required phase "plir"`,
		},
	} {
		_, snapshotFailure := test.state.Snapshot()
		got, err := test.state.sourceFactIDsByFunction()
		if got != nil || err == nil || err.Error() != test.want {
			t.Errorf("%s: got %v, error %v, want error %q", test.name, got, err, test.want)
		}
		if snapshotFailure == nil || snapshotFailure.Error() != test.want {
			t.Errorf("%s: Snapshot fails with %v, want %q", test.name, snapshotFailure, test.want)
		}
	}
	empty := &State{Phase: PhasePLIR, Graph: &memoryfacts.Graph{}}
	if got, err := empty.sourceFactIDsByFunction(); got == nil || len(got) != 0 || err != nil {
		t.Errorf("a graph of no facts: got %v, error %v", got, err)
	}
	_, err := noGraph.ModulePlanDigests([]string{"main"})
	if err == nil || err.Error() != "memorypipeline: missing graph" {
		t.Errorf("ModulePlanDigests without a graph fails with %v", err)
	}
}

// referenceModulePlanDigests gives the digests ModulePlanDigests gave when it
// took them of the reference program and of the facts a snapshot lists.
func referenceModulePlanDigests(t *testing.T, s *State, modules []string) map[string]string {
	t.Helper()
	normalized := referenceNormalizePLIR(s.PLIR)
	functionsByModule, namesByModule := indexModuleFunctions(normalized)
	functionPlansByName, err := canonicalFunctionPlansByName(s.Plan)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	factIDs := referenceSourceFactIDsByFunction(snapshot.Facts())
	out := map[string]string{}
	for _, module := range modules {
		names := namesByModule[module]
		out[module] = "memory-plan:sha256:" + jsoncheck.Digest(t, "", modulePlanDigestPayload{
			Schema:                memoryPipelineSchemaVersion,
			Target:                s.Target,
			AllocPlan:             s.allocOptions,
			Module:                module,
			PLIRReleaseABI:        normalized.ReleaseABI,
			PLIRReleasePoolDigest: normalized.ReleaseDescriptorPool.Digest,
			PlanReleaseABI:        s.Plan.ReleaseABI,
			PlanReleasePoolDigest: s.Plan.ReleaseDescriptorPool.Digest,
			Functions:             functionsByModule[module],
			FunctionPlans:         moduleFunctionPlansFromIndex(functionPlansByName, names),
			GuardedConsumeSourcesV2: moduleGuardedConsumeSourcesV2(
				s.Plan.GuardedConsumeSourcesV2, names,
			),
			GuardedConsumePhysicalV2: moduleGuardedConsumePhysicalV2(
				s.Plan.GuardedConsumePhysicalV2, names,
			),
			GuardedConsumeViewCFGV3: moduleGuardedConsumeViewCFGV3(
				s.Plan.GuardedConsumeViewCFGV3, names,
			),
			GuardedConsumeViewPhysicalV3: moduleGuardedConsumeViewPhysicalV3(
				s.Plan.GuardedConsumeViewPhysicalV3, names,
			),
			LoopCurrentOwnerPhisV1: moduleLoopCurrentOwnerPhisV1(
				s.Plan.LoopCurrentOwnerPhisV1, module, names,
			),
			LoopCurrentOwnerPhysicalV1: moduleLoopCurrentOwnerPhysicalV1(
				s.Plan.LoopCurrentOwnerPhysicalV1, module, names,
			),
			SourceFactIDs: moduleSourceFactIDsFromIndex(factIDs, names),
		})
	}
	return out
}

func TestModulePlanDigestsAreTheReferenceDigests(t *testing.T) {
	for name, state := range builtStates(t) {
		modules := []string{"missing.module"}
		for _, fn := range state.PLIR.Funcs {
			if !slices.Contains(modules, fn.Module) {
				modules = append(modules, fn.Module)
			}
		}
		sort.Strings(modules)
		before := mustJSON(t, state.PLIR)
		want := referenceModulePlanDigests(t, state, modules)
		for range 2 {
			got, err := state.ModulePlanDigests(modules)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s: got %v, error %v, want %v", name, got, err, want)
			}
		}
		if len(want) < 2 || want["missing.module"] == want[modules[0]] {
			t.Errorf("%s: %d modules, digests %v", name, len(modules), want)
		}
		if after := mustJSON(t, state.PLIR); after != before {
			t.Errorf("%s: the program was changed", name)
		}
	}
}

package jsonexact_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"tetra_language/compiler/internal/jsonexact"
)

// same compares Append and SHA256 with json.Marshal for one value, and
// SHA256 once more for each limit on the text that waits to be hashed.
func same[T any](t *testing.T, what string, value *T) {
	t.Helper()
	const before = "kept"
	want, wantErr := json.Marshal(*value)
	defer partsMatch(t, what, before, value, want, wantErr)
	got, gotErr := jsonexact.Append([]byte(before), value)
	sum, sumErr := jsonexact.SHA256(before, value)
	if wantErr != nil {
		for _, err := range []error{gotErr, sumErr} {
			if err == nil || err.Error() != wantErr.Error() {
				t.Errorf("%s: error %v, json.Marshal gives %v", what, err, wantErr)
			}
		}
		if string(got) != before || sum != ([sha256.Size]byte{}) {
			t.Errorf("%s: refused, but returned %q and %x", what, short(got), sum)
		}
		return
	}
	if gotErr != nil || sumErr != nil {
		t.Errorf("%s: errors %v and %v, json.Marshal gives none", what, gotErr, sumErr)
		return
	}
	if string(got) != before+string(want) {
		t.Errorf("%s:\n got %s\nwant %s", what, short(got[len(before):]), short(want))
	}
	if sum != sha256.Sum256(append([]byte(before), want...)) {
		t.Errorf("%s: SHA256 is not the digest of what json.Marshal returns", what)
	}
}

func short(text []byte) string {
	const limit = 300
	if len(text) <= limit {
		return string(text)
	}
	return fmt.Sprintf("%s... (%d bytes)", text[:limit], len(text))
}

type ring struct {
	N    int
	Next *ring `json:",omitempty"`
}

type (
	selfSlice []selfSlice
	selfMap   map[string]selfMap
	anyRing   struct{ Next any }
)

func TestValuesThatHoldThemselvesAreRefusedLikeJSON(t *testing.T) {
	loop := &ring{N: 1}
	loop.Next = &ring{N: 2, Next: loop}
	same(t, "pointer cycle", loop)
	same(t, "pointer to pointer cycle", &loop)

	slice := selfSlice{nil, nil}
	slice[1] = slice
	same(t, "slice cycle", &slice)

	held := selfMap{"plain": nil}
	held["self"] = held
	same(t, "map cycle", &held)

	through := &anyRing{}
	through.Next = []any{map[string]any{"back": through}}
	same(t, "cycle through interfaces", through)

	// json.Marshal reports a cycle; the test would not end otherwise.
	if _, err := json.Marshal(loop); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("json.Marshal of a cycle gives %v", err)
	}
}

// json.Marshal starts to look for cycles at a depth of 1000. A value that is
// deeper and holds no cycle is still written.
func TestDeepValuesAreWrittenLikeJSON(t *testing.T) {
	for _, depth := range []int{1, 998, 999, 1000, 1001, 1002, 1500} {
		list := &ring{N: depth}
		for number := range depth - 1 {
			list = &ring{N: number, Next: list}
		}
		same(t, fmt.Sprintf("list of %d", depth), list)
		same(t, fmt.Sprintf("pointer to list of %d", depth), &list)

		var slice selfSlice
		for range depth {
			slice = selfSlice{slice, {}}
		}
		same(t, fmt.Sprintf("slices nested %d deep", depth), &slice)

		var held selfMap
		for range depth {
			held = selfMap{"in": held, "empty": {}}
		}
		same(t, fmt.Sprintf("maps nested %d deep", depth), &held)
	}
}

type shown struct{ Name string }

func (s shown) String() string { return "shown " + s.Name }

// An interface with a MarshalJSON method is asked even when it holds a nil
// pointer; any other interface holding one is written as null.
func TestInterfacesAreWrittenLikeJSON(t *testing.T) {
	var (
		none    *pointerJSON
		three   = &pointerJSON{N: 3}
		kind    = valueJSON(4)
		asked   = marshaler(none)
		noValue marshaler
	)
	same(t, "interfaces with a method", &places[marshaler]{
		Field:    none,
		Omitted:  none,
		Pointer:  &asked,
		Slice:    []marshaler{nil, none, three, kind, &kind},
		Array:    [2]marshaler{kind, none},
		Map:      map[string]marshaler{"b": none, "a": three, "c": nil},
		Pointers: []*marshaler{nil, &asked, &noValue},
		Any:      asked,
	})
	same(t, "empty interfaces", &places[any]{
		Field:   none,
		Omitted: none,
		Slice:   []any{nil, none, three, *three, kind, &kind, asked, noValue},
		Array:   [2]any{pointerText{S: "by value"}, &pointerText{S: "by pointer"}},
		Map:     map[string]any{"z": none, "y": *three, "x": []any{three, *three}},
		Any:     map[string]any{"deep": []any{none, map[int]any{2: none, 10: three}}},
	})
	same(t, "interfaces without a marshal method", &places[fmt.Stringer]{
		Field:   shown{Name: "<field>"},
		Omitted: &shown{Name: "omitted"},
		Slice:   []fmt.Stringer{nil, shown{}, (*shown)(nil)},
		Map:     map[string]fmt.Stringer{"a": shown{Name: "a"}, "": nil},
	})
	same(t, "embedded interface", &embedsInterface{Stringer: shown{Name: "in"}, X: 1})

	for number, root := range []any{
		nil, none, three, *three, kind, leaf{Name: "root"}, &leaf{Name: "pointer"},
		[]any{1, "two"}, map[string]any{"a": nil}, 2.5, valueText(3), make(chan int),
	} {
		same(t, fmt.Sprintf("root %d held in an interface", number), &root)
	}
	same(t, "root interface holding a nil pointer", &asked)
	same(t, "nil root interface", &noValue)
	asked = three
	same(t, "root interface holding a pointer", &asked)
}

func TestEmbeddedFieldsThatReflectionCannotSetAreWrittenLikeJSON(t *testing.T) {
	same(t, "unexported embedded struct", &embedsTwo{
		Inner:  Inner{A: 1, B: "b"},
		Other:  Other{C: []string{"c"}, D: &Inner{A: 2}},
		hidden: hidden{E: 5, f: 6},
	})
	same(t, "unexported embedded struct, empty", &embedsTwo{hidden: hidden{f: 6}})
	same(t, "unexported embedded string", &embedsStrings{Named: "N", named: "n", X: 1})
	same(t, "embedded pointer", &embedsPointer{Inner: &Inner{A: 1}, X: 2})
	same(t, "nil embedded pointer", &embedsPointer{X: 2})
	same(t, "embedded marshalers", &embedsTwoMarshalers{
		valueStruct: valueStruct{A: 1, B: 2}, pointerJSON: pointerJSON{N: 3}, X: 4,
	})
	same(t, "embedded marshaler", &[]embedsMarshaler{{valueStruct{A: 1, B: 2}, 3}})
	same(t, "embedded pointer marshaler", &[]embedsPointerMarshaler{{pointerJSON{N: 1}, 2}})
}

// panicOf returns what run panics with, or "" when it returns.
func panicOf(run func()) (message string) {
	defer func() {
		if raised := recover(); raised != nil {
			message = fmt.Sprint(raised)
		}
	}()
	run()
	return ""
}

func TestNilValueIsRefused(t *testing.T) {
	noLeaf, noAny := reflect.ValueOf((*leaf)(nil)), reflect.ValueOf((*any)(nil))
	calls := map[string]func(){
		"Append":               func() { _, _ = jsonexact.Append[leaf](nil, nil) },
		"Append of any":        func() { _, _ = jsonexact.Append[any](nil, nil) },
		"SHA256":               func() { _, _ = jsonexact.SHA256[leaf]("", nil) },
		"SHA256 of any":        func() { _, _ = jsonexact.SHA256[any]("", nil) },
		"AppendPointee":        func() { _, _ = jsonexact.AppendPointee(nil, noLeaf) },
		"AppendPointee of any": func() { _, _ = jsonexact.AppendPointee(nil, noAny) },
	}
	for name, call := range calls {
		if message := panicOf(call); message != "jsonexact: nil value" {
			t.Errorf("%s with a nil value: panic %q", name, message)
		}
	}
}

// callsSoFar returns how often the method of counted and of countedSmall has
// been called.
func callsSoFar() (wide, small int64) {
	return countedCalls.Load(), countedSmallCalls.Load()
}

type holdsCounted struct {
	One   counted
	Many  []counted
	ByKey map[string]counted
	Small [3]countedSmall
	Next  *holdsCounted `json:",omitempty"`
}

// The numbers in this test are written by no other test, so the first
// process that runs it sees each text kept for the first time.
func TestKeptTextIsAskedForOnce(t *testing.T) {
	value := &holdsCounted{
		One:   20,
		Many:  []counted{21, 22, 20, 255, 0},
		ByKey: map[string]counted{"b": 21, "a": 23},
		Small: [3]countedSmall{-128, -1, 127},
		Next:  &holdsCounted{One: 22, Small: [3]countedSmall{0, 1, -1}},
	}
	wide, small := callsSoFar()
	same(t, "first time", value)
	firstWide, firstSmall := callsSoFar()
	// json.Marshal itself calls the method for all 9 and all 6 values. Append
	// calls it for each of the 6 and 5 different numbers at most once, and
	// SHA256 not at all.
	if asked := firstWide - wide - 9; asked < 0 || asked > 6 {
		t.Errorf("counted: %d calls beyond json.Marshal's, want at most 6", asked)
	}
	if asked := firstSmall - small - 6; asked < 0 || asked > 5 {
		t.Errorf("countedSmall: %d calls beyond json.Marshal's, want at most 5", asked)
	}

	var buffer []byte
	for range 50 {
		var err error
		if buffer, err = jsonexact.Append(buffer[:0], value); err != nil {
			t.Fatal(err)
		}
		if _, err := jsonexact.SHA256("prefix", value); err != nil {
			t.Fatal(err)
		}
	}
	if laterWide, laterSmall := callsSoFar(); laterWide != firstWide || laterSmall != firstSmall {
		t.Errorf("a kept text was asked for again: %d and %d more calls",
			laterWide-firstWide, laterSmall-firstSmall)
	}
	same(t, "from kept texts", value)
}

// A number that does not fit the table, and one of another sign that looks
// the same in its low bits, is never mixed up with a kept one.
func TestNumbersThatAreNotKeptAreAskedForEveryTime(t *testing.T) {
	value := []counted{256, 257, -1, -256, 1 << 40, 256 + 20, -236}
	same(t, "wide numbers", &value)
	for range 3 {
		wide, _ := callsSoFar()
		if _, err := jsonexact.Append(nil, &value); err != nil {
			t.Fatal(err)
		}
		if later, _ := callsSoFar(); later-wide != int64(len(value)) {
			t.Errorf("%d calls for %d numbers that are not kept", later-wide, len(value))
		}
	}
	same(t, "wide numbers again", &value)

	all := make([]countedSmall, 0, 256)
	for number := -128; number <= 127; number++ {
		all = append(all, countedSmall(number))
	}
	for pass := range 2 {
		same(t, fmt.Sprintf("every small number, pass %d", pass), &all)
	}
	_, small := callsSoFar()
	if _, err := jsonexact.Append(nil, &all); err != nil {
		t.Fatal(err)
	}
	if _, later := callsSoFar(); later != small {
		t.Errorf("%d calls for small numbers that are all kept", later-small)
	}
}

// The table is found by all the bits of a number, whatever its width: a
// number that shares its low bits with a kept one gets its own text.
func TestNumbersWithTheSameLowBitsAreNotMixedUp(t *testing.T) {
	four := []keptFour{3, 1<<16 + 3, -1<<16 + 3, 1<<24 + 3, 1<<8 + 3, 3, 255, -1}
	wide := []keptWide{3, 1<<8 + 3, 255<<8 + 3, 3, 255, 256}
	kind := []keptKind{3, 1<<8 + 3, 1<<16 + 3, 1<<32 + 3, -1<<32 + 3, 3, 255, 256, -1}
	text := []keptText{3, -128 + 3, -1, 3, 127}
	for pass := range 2 {
		same(t, fmt.Sprintf("four bytes, pass %d", pass), &four)
		same(t, fmt.Sprintf("two bytes, pass %d", pass), &wide)
		same(t, fmt.Sprintf("eight bytes, pass %d", pass), &kind)
		same(t, fmt.Sprintf("one byte, pass %d", pass), &text)
	}
}

func TestRefusedNumberIsNotKept(t *testing.T) {
	refused := &holdsCounted{One: 1, Many: []counted{2, 13, 3}}
	for pass := range 3 {
		same(t, fmt.Sprintf("refused number, pass %d", pass), refused)
	}
	wide, _ := callsSoFar()
	if _, err := jsonexact.Append(nil, refused); err == nil {
		t.Fatal("no error")
	}
	if later, _ := callsSoFar(); later == wide {
		t.Error("the refused number was not asked for again")
	}
	refused.Many[1] = 4
	same(t, "the same value without the refused number", refused)
}

// lateKept is written only where json.Marshal can take its address, and
// lateValue only where it cannot.
type (
	lateKept  int
	lateValue int
)

func (l lateKept) MarshalJSON() ([]byte, error) { return []byte(`"late"`), nil }

func (l lateValue) MarshalJSON() ([]byte, error) { return []byte(`"late value"`), nil }

func TestKeepTextsRefusesTypesItCannotKeep(t *testing.T) {
	late := []lateKept{1}
	same(t, "a type not named in KeepTexts", &late)
	lateValues := map[string]lateValue{"a": 1}
	same(t, "a type not named in KeepTexts, in a map", &lateValues)
	refusals := []struct {
		call func()
		want string
	}{
		{jsonexact.KeepTexts[string], "string is not an integer type"},
		{jsonexact.KeepTexts[textString], "jsonexact_test.textString is not an integer type"},
		{jsonexact.KeepTexts[valueStruct], "jsonexact_test.valueStruct is not an integer type"},
		{jsonexact.KeepTexts[int], "int has no marshal method with a value receiver"},
		{
			jsonexact.KeepTexts[pointerTextInt],
			"jsonexact_test.pointerTextInt has no marshal method with a value receiver",
		},
		{
			// MarshalJSON, the method json.Marshal prefers, has a pointer receiver.
			jsonexact.KeepTexts[pointerJSONValueText],
			"jsonexact_test.pointerJSONValueText has no marshal method with a value receiver",
		},
		{
			jsonexact.KeepTexts[lateKept],
			"a value holding jsonexact_test.lateKept was already written",
		},
		{
			jsonexact.KeepTexts[lateValue],
			"a value holding jsonexact_test.lateValue was already written",
		},
	}
	for _, refusal := range refusals {
		if message := panicOf(refusal.call); message != "jsonexact: KeepTexts: "+refusal.want {
			t.Errorf("panic %q, want one ending in %q", message, refusal.want)
		}
	}
	same(t, "the type that was refused", &late)
	same(t, "the type that was refused, in a map", &lateValues)

	// Naming a kept type again changes nothing, even after its values were
	// written.
	kinds := []keptKind{1, 2}
	same(t, "a kept type", &kinds)
	if message := panicOf(jsonexact.KeepTexts[keptKind]); message != "" {
		t.Errorf("naming a kept type again: panic %q", message)
	}
	same(t, "a kept type named again", &kinds)
}

type reported struct {
	Plain    leaf
	Embedded embedsNested
	Kind     keptKind
	Kinds    map[string][]keptKind
	Float    float64
	Any      any
	Chan     *chan int
	Text     []valueText
	Quoted   *quoted
	Stringer fmt.Stringer
	ByText   map[textKey]int
	Number   json.Number
	Conflict embedsConflict
	Again    *reported
}

func TestReportListsWhatIsNotWrittenStraightFromMemory(t *testing.T) {
	want := []string{
		"interface: fmt.Stringer",
		"interface: interface {}",
		"json.Marshal: float64",
		"json.Marshal: json.Number",
		"json.Marshal: jsonexact_test.embedsConflict",
		"json.Marshal: jsonexact_test.quoted",
		"json.Marshal: jsonexact_test.valueText",
		"json.Marshal: map[jsonexact_test.textKey]int",
		"kept: jsonexact_test.keptKind",
		"unsupported: chan int",
	}
	if got := jsonexact.Report[reported](); !slices.Equal(got, want) {
		t.Errorf("Report:\n got %q\nwant %q", got, want)
	}
	if got := jsonexact.Report[*[]reported](); !slices.Equal(got, want) {
		t.Errorf("Report of a pointer to a slice:\n got %q\nwant %q", got, want)
	}
	if got := jsonexact.Report[lean](); !slices.Equal(got, leanReport) {
		t.Errorf("Report of lean: %q", got)
	}
	if got := jsonexact.Report[tree](); !slices.Equal(got, []string{"interface: interface {}"}) {
		t.Errorf("Report of tree: %q", got)
	}
	if got := jsonexact.Report[any](); !slices.Equal(got, []string{"interface: interface {}"}) {
		t.Errorf("Report of any: %q", got)
	}
	if got := jsonexact.Report[embedsTwo](); len(got) != 0 {
		t.Errorf("Report of a struct written straight from memory: %q", got)
	}
	if got := jsonexact.Report[skipped](); len(got) != 0 {
		t.Errorf("Report of a struct with a field that is left out: %q", got)
	}
	// The key of a map is a string whatever methods its type has.
	if got := jsonexact.Report[map[textString]int](); len(got) != 0 {
		t.Errorf("Report of a map whose string key has a MarshalText method: %q", got)
	}
	if got := jsonexact.Report[map[bool]string](); !slices.Equal(
		got, []string{"unsupported: map[bool]string"},
	) {
		t.Errorf("Report of a map with a key json.Marshal refuses: %q", got)
	}
	// A pointer is written as what it points to, and an interface is asked
	// for nothing when it is nil, whatever methods the two types have.
	if got := jsonexact.Report[[]*keptKind](); !slices.Equal(
		got, []string{"kept: jsonexact_test.keptKind"},
	) {
		t.Errorf("Report of pointers to a kept type: %q", got)
	}
	if got := jsonexact.Report[[]*valueText](); !slices.Equal(
		got, []string{"json.Marshal: jsonexact_test.valueText"},
	) {
		t.Errorf("Report of pointers to a type with a MarshalText method: %q", got)
	}
	if got := jsonexact.Report[[]marshaler](); !slices.Equal(
		got, []string{"interface: jsonexact_test.marshaler"},
	) {
		t.Errorf("Report of an interface with a MarshalJSON method: %q", got)
	}
}

// lean holds every kind of value that is written straight from memory.
type lean struct {
	Name    string
	Count   int
	Flag    bool
	Raw     []byte
	Names   []string
	Leaf    leaf
	Pointer *leaf
	embedsPlain
	Kinds   []keptKind
	Text    keptText
	ByName  map[string]int
	ByID    map[int16]leaf
	Nested  map[string]map[uint8][]string
	Small   uint8
	Omitted string         `json:",omitempty"`
	NoMap   map[string]int `json:",omitempty"`
	Lists   [][]int32
	Array   [3]uint16
	// Nothing is nil in every lean value.
	Nothing any
	Kind    *keptKind
	Next    *lean
}

var leanReport = []string{
	"interface: interface {}",
	"kept: jsonexact_test.keptKind",
	"kept: jsonexact_test.keptText",
}

func newLean(seed int) *lean {
	value := &lean{
		Name:        fmt.Sprintf("lean <%d> \"quoted\" and long enough to cross a word", seed),
		Count:       -seed,
		Flag:        seed%2 == 0,
		Raw:         []byte("raw bytes"),
		Names:       []string{"one", "", "three\n"},
		Leaf:        leaf{Name: "leaf", Count: seed},
		Pointer:     &leaf{Name: "pointer"},
		embedsPlain: embedsPlain{Before: 1, Inner: Inner{A: 2, B: "b"}, After: []string{"a"}},
		Kinds:       []keptKind{1, 2, 3, keptKind(seed % 7)},
		Text:        keptText(seed % 5),
		ByName:      map[string]int{},
		ByID:        map[int16]leaf{},
		Nested:      map[string]map[uint8][]string{"n": {1: {"x"}, 20: nil, 3: {}}, "m": nil},
		Small:       200,
		Lists:       [][]int32{{1, -2}, nil, {}},
		Array:       [3]uint16{1, 2, 65535},
		Kind:        new(keptKind),
	}
	for number := range 12 {
		value.ByName[fmt.Sprintf("key %d of %d", number*7%12, seed)] = number
		value.ByID[int16(number*37-200)] = leaf{Name: "id", Count: number}
	}
	return value
}

func TestWritingAllocatesNothing(t *testing.T) {
	value := newLean(1)
	value.Next = newLean(2)
	same(t, "lean", value)
	if underRace {
		t.Skip("the race detector empties the pools the buffers come from")
	}

	buffer, err := jsonexact.Append(nil, value)
	if err != nil {
		t.Fatal(err)
	}
	if allocs := testing.AllocsPerRun(200, func() {
		buffer, err = jsonexact.Append(buffer[:0], value)
	}); allocs != 0 || err != nil {
		t.Errorf("Append: %v allocations for each call, error %v", allocs, err)
	}
	if allocs := testing.AllocsPerRun(200, func() {
		_, err = jsonexact.SHA256("prefix", value)
	}); allocs != 0 || err != nil {
		t.Errorf("SHA256: %v allocations for each call, error %v", allocs, err)
	}
}

// The types in this test are written by no other test, so the goroutines of
// the first process that runs it plan them at the same time.
type (
	racedKind int
	racedLeaf struct {
		Kind  racedKind
		Names map[string][]racedKind
	}
	raced struct {
		Leaf  racedLeaf
		Lean  *lean
		Leafs map[int32]*racedLeaf
		Text  valueText
		Any   any
		Next  *raced
	}
)

func (k racedKind) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "raced <%d>", int(k)), nil
}

func init() { jsonexact.KeepTexts[racedKind]() }

func TestManyGoroutinesWriteLikeJSON(t *testing.T) {
	const goroutines, rounds = 32, 40
	var (
		start   = make(chan struct{})
		done    sync.WaitGroup
		failed  sync.Mutex
		message string
	)
	for goroutine := range goroutines {
		done.Go(func() {
			<-start
			var buffer []byte
			for round := range rounds {
				seed := goroutine*rounds + round
				leaf := racedLeaf{
					Kind:  racedKind(seed % 300),
					Names: map[string][]racedKind{"a": {1, racedKind(round)}, "b": nil},
				}
				value := &raced{
					Leaf:  leaf,
					Lean:  newLean(seed),
					Leafs: map[int32]*racedLeaf{int32(seed): &leaf, -1: nil, 10: &leaf},
					Text:  valueText(seed),
					Any:   []any{seed, "held"},
					Next:  &raced{Leaf: leaf},
				}
				want, err := json.Marshal(value)
				if err != nil {
					panic(err)
				}
				buffer, err = jsonexact.Append(buffer[:0], value)
				sum, sumErr := jsonexact.SHA256("", value)
				parts, partsErr := jsonexact.SHA256Flushing("", value, 1+round%90)
				if err != nil || sumErr != nil || partsErr != nil ||
					string(buffer) != string(want) || sum != sha256.Sum256(want) || parts != sum {
					failed.Lock()
					message = fmt.Sprintf("goroutine %d, round %d:\n got %s\nwant %s (%v, %v)",
						goroutine, round, short(buffer), short(want), err, sumErr)
					failed.Unlock()
					return
				}
			}
		})
	}
	close(start)
	done.Wait()
	if message != "" {
		t.Fatal(message)
	}
}

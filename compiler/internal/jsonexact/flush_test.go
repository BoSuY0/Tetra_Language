package jsonexact_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/jsonexact"
	"tetra_language/compiler/internal/testkit/jsoncheck"
)

// flushLimits are limits on the text that waits to be hashed. With the
// smallest the text is sent to the hash after every field and every element;
// the others send it at places that differ from value to value.
var flushLimits = []int{1, 2, 7, 64, 1000, jsonexact.FlushAt}

// sameInParts compares SHA256 with the digest of what json.Marshal returns,
// for each limit on the text that waits to be hashed.
func sameInParts[T any](t *testing.T, what, prefix string, value *T) {
	t.Helper()
	want, wantErr := json.Marshal(*value)
	partsMatch(t, what, prefix, value, want, wantErr)
}

// partsMatch is sameInParts for a caller that has asked json.Marshal itself.
func partsMatch[T any](t *testing.T, what, prefix string, value *T, want []byte, wantErr error) {
	t.Helper()
	wantSum := sha256.Sum256(append([]byte(prefix), want...))
	for _, limit := range flushLimits {
		sum, err := jsonexact.SHA256Flushing(prefix, value, limit)
		switch {
		case wantErr != nil:
			if err == nil || err.Error() != wantErr.Error() {
				t.Errorf("%s, limit %d: error %v, json.Marshal gives %v", what, limit, err, wantErr)
			}
			if sum != ([sha256.Size]byte{}) {
				t.Errorf("%s, limit %d: refused, but returned %x", what, limit, sum)
			}
		case err != nil:
			t.Errorf("%s, limit %d: error %v, json.Marshal gives none", what, limit, err)
		case sum != wantSum:
			t.Errorf("%s, limit %d: not the digest of what json.Marshal returns (%d bytes)",
				what, limit, len(want))
		}
	}
}

func samplesInParts[T any](t *testing.T) {
	t.Helper()
	for number, value := range jsoncheck.Samples[T]() {
		sameInParts(t, fmt.Sprintf("%T, sample %d", value, number), "prefix:", value)
	}
}

func TestSamplesAreHashedInPartsLikeJSON(t *testing.T) {
	samplesInParts[scalars](t)
	samplesInParts[byteSlices](t)
	samplesInParts[omitted](t)
	samplesInParts[allOmitted](t)
	samplesInParts[tree](t)
	samplesInParts[*leaf](t)
	samplesInParts[[]string](t)
	samplesInParts[map[string][]int](t)
	samplesInParts[[4]bool](t)
	samplesInParts[any](t)
	samplesInParts[tags](t)
	samplesInParts[quoted](t)
	samplesInParts[embedsNested](t)
	samplesInParts[embedsPointer](t)
	samplesInParts[embedsTwoMarshalers](t)
	samplesInParts[mapKeys](t)
	samplesInParts[textKeys](t)
	samplesInParts[refusedWhenSet](t)
	samplesInParts[refusedAlways](t)
	samplesInParts[refusedMap](t)
	samplesInParts[places[valueJSON]](t)
	samplesInParts[places[pointerText]](t)
	samplesInParts[places[failingJSON]](t)
	samplesInParts[places[json.Number]](t)
	samplesInParts[lean](t)
	samplesInParts[raced](t)
}

// long is a value whose text is several times the limit SHA256 works with.
// Its maps hold values that are long themselves and stand before, between
// and after the slices, so text is sent to the hash before a map opens, and
// the map's entries, written in another order, must still be whole after.
type long struct {
	Before map[string][]string
	Lines  []string
	Leans  []*lean
	Middle map[int16]map[string]*lean
	Nested [][]leaf
	After  map[string]string
	Tail   string
}

func newLong(lines int) *long {
	value := &long{
		Before: map[string][]string{},
		Middle: map[int16]map[string]*lean{},
		After:  map[string]string{},
		Tail:   "the end",
	}
	for number := range lines {
		line := fmt.Sprintf("line %d <%s>", number, strings.Repeat("x", number%41))
		value.Lines = append(value.Lines, line)
		if number%16 == 0 {
			// Keys that sort in another order than they are made in.
			key := fmt.Sprintf("%d of %d", (number*7919)%1000, number)
			value.Before[key] = value.Lines[number/2:]
			value.Leans = append(value.Leans, newLean(number))
			value.Middle[int16(number*37-900)] = map[string]*lean{key: newLean(number + 1), "": nil}
			value.Nested = append(value.Nested, []leaf{{Name: line, Count: number}, {}})
			value.After[key] = line
		}
	}
	return value
}

func TestLongTextIsHashedInPartsLikeJSON(t *testing.T) {
	for _, lines := range []int{0, 1, 40, 400, 3000} {
		value := newLong(lines)
		same(t, fmt.Sprintf("long value of %d lines", lines), value)
	}
	if text, _ := json.Marshal(newLong(3000)); len(text) < 8*jsonexact.FlushAt {
		t.Fatalf("the longest value is %d bytes, too short to be hashed in parts", len(text))
	}
}

// The text is sent to the hash once as much as the limit waits. Each length
// of the prefix moves every place where that can happen by one byte, so the
// limit is met exactly, missed by one byte and passed by one byte, after a
// field and after an element.
func TestTextIsHashedLikeJSONWhereverThePartsEnd(t *testing.T) {
	type fields struct {
		First  string
		Second string
		Lines  []string
		Last   int
	}
	value := &fields{
		First:  strings.Repeat("a", jsonexact.FlushAt-40),
		Second: strings.Repeat("b", jsonexact.FlushAt-3),
		Last:   -1,
	}
	for number := range 3 * jsonexact.FlushAt / 8 {
		value.Lines = append(value.Lines, fmt.Sprintf("%05d", number))
	}
	want, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	for length := range 96 {
		prefix := strings.Repeat("p", length)
		sum, err := jsonexact.SHA256(prefix, value)
		if err != nil || sum != sha256.Sum256(append([]byte(prefix), want...)) {
			t.Fatalf("prefix of %d bytes: not the digest of what json.Marshal returns (%v)",
				length, err)
		}
	}
}

// A refused value is refused after a part of its text went to the hash. The
// next value, written with the same state, must not start with that part,
// and Append must still return the whole text.
func TestRefusedValueLeavesNothingInTheHash(t *testing.T) {
	loop := &ring{N: 1}
	loop.Next = &ring{N: 2, Next: loop}
	set := 1
	refused := []func(limit int) error{
		func(limit int) error {
			_, err := jsonexact.SHA256Flushing("cycle", loop, limit)
			return err
		},
		func(limit int) error {
			value := &refusedWhenSet{Plain: 7, Pointer: &map[*int]int{&set: 1}}
			_, err := jsonexact.SHA256Flushing("unsupported", value, limit)
			return err
		},
		func(limit int) error {
			value := &struct {
				Lines []string
				Held  map[string]refusedAlways
			}{
				Lines: []string{"one", "two", "three"},
				Held:  map[string]refusedAlways{"a": {Chan: make(chan int)}},
			}
			_, err := jsonexact.SHA256Flushing("in a map", value, limit)
			return err
		},
	}
	good := newLong(40)
	want, err := json.Marshal(good)
	if err != nil {
		t.Fatal(err)
	}
	wantSum := sha256.Sum256(append([]byte("good"), want...))
	for round := range 20 {
		for _, limit := range flushLimits {
			for number, refuse := range refused {
				if err := refuse(limit); err == nil {
					t.Fatalf("refused value %d was written", number)
				}
				var sum [sha256.Size]byte
				var text []byte
				switch (round + number) % 3 {
				case 0:
					sum, err = jsonexact.SHA256Flushing("good", good, limit)
				case 1:
					sum, err = jsonexact.SHA256("good", good)
				default:
					text, err = jsonexact.Append([]byte("good"), good)
					sum = sha256.Sum256(text)
				}
				if err != nil || sum != wantSum {
					t.Fatalf("round %d, limit %d, after refused value %d: wrong text (%v)",
						round, limit, number, err)
				}
			}
		}
	}
}

// Append returns its text whole after SHA256 sent a text to the hash in
// parts with the same state, and SHA256 starts each text with an empty hash.
func TestHashingInPartsLeavesTheStateAsItWas(t *testing.T) {
	value := newLong(400)
	want, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	for _, limit := range flushLimits {
		for round := range 3 {
			sum, err := jsonexact.SHA256Flushing("a", value, limit)
			if err != nil || sum != sha256.Sum256(append([]byte("a"), want...)) {
				t.Fatalf("limit %d, round %d: wrong digest (%v)", limit, round, err)
			}
			text, err := jsonexact.Append(nil, value)
			if err != nil || string(text) != string(want) {
				t.Fatalf("limit %d, round %d: Append returns %s (%v)",
					limit, round, short(text), err)
			}
		}
	}
}

func TestHashingInPartsAllocatesNothing(t *testing.T) {
	if underRace {
		t.Skip("the race detector empties the pools the buffers come from")
	}
	value := newLong(400)
	var err error
	for _, limit := range []int{64, jsonexact.FlushAt} {
		if _, err = jsonexact.SHA256Flushing("prefix", value, limit); err != nil {
			t.Fatal(err)
		}
		if allocs := testing.AllocsPerRun(50, func() {
			_, err = jsonexact.SHA256Flushing("prefix", value, limit)
		}); allocs != 0 || err != nil {
			t.Errorf("limit %d: %v allocations for each call, error %v", limit, allocs, err)
		}
	}
}

// A long text needs a short buffer, also when a map, which is hashed whole,
// was written before the long part.
func TestLongTextWaitsInAShortBuffer(t *testing.T) {
	type after struct {
		Map   map[string]int
		Lines []string
		Leans []*lean
	}
	element, err := json.Marshal(newLean(0))
	if err != nil {
		t.Fatal(err)
	}
	lines := make([]string, 4000)
	for number := range lines {
		lines[number] = fmt.Sprintf("line %d", number)
	}
	leans := make([]*lean, 30+30*jsonexact.FlushAt/len(element))
	for number := range leans {
		leans[number] = newLean(number % 10)
	}
	for name, held := range map[string]map[string]int{
		"no map": nil, "an empty map": {}, "a map": {"b": 1, "a": 2},
	} {
		value := &after{Map: held, Lines: lines, Leans: leans}
		text, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		for _, limit := range []int{1000, jsonexact.FlushAt} {
			// What waits is less than the limit and one element more; a
			// buffer that grows is at most twice as long as it has to be.
			most := 2 * (limit + 2*len(element))
			if len(text) < 10*most {
				t.Fatalf("the text is %d bytes, too short to tell", len(text))
			}
			if room := jsonexact.WaitingRoom(value, limit); room > most {
				t.Errorf("after %s, limit %d: a buffer of %d bytes for a text of %d bytes",
					name, limit, room, len(text))
			}
		}
	}
}

// Each map is hashed whole, but not together with the map in the next field.
func TestMapsInFieldsWaitOneAtATime(t *testing.T) {
	type maps struct {
		A, B, C, D, E, F, G, H map[string]string
	}
	const limit = 1000
	held := map[string]string{}
	for number := range 3 * limit / 20 {
		held[fmt.Sprintf("key %04d", number)] = "a value"
	}
	one, err := json.Marshal(held)
	if err != nil {
		t.Fatal(err)
	}
	value := &maps{held, held, held, held, held, held, held, held}
	sameInParts(t, "maps in fields", "", value)
	if room, most := jsonexact.WaitingRoom(value, limit), 2*(limit+len(one)); room > most {
		t.Errorf("a buffer of %d bytes for maps of %d bytes each", room, len(one))
	} else if 8*len(one) < 2*most {
		t.Fatalf("the maps are %d bytes each, too short to tell", len(one))
	}
}

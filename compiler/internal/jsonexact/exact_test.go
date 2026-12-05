package jsonexact_test

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"tetra_language/compiler/internal/jsonexact"
	"tetra_language/compiler/internal/testkit/jsoncheck"
)

// check compares jsonexact with json.Marshal on values of T and of every type
// T is built from.
func check[T any](t *testing.T) {
	t.Run(reflect.TypeFor[T]().String(), func(t *testing.T) { jsoncheck.Exact[T](t) })
}

func TestPlainValuesAreWrittenLikeJSON(t *testing.T) {
	check[scalars](t)
	check[byteSlices](t)
	check[omitted](t)
	check[allOmitted](t)
	check[tree](t)
	check[*leaf](t)
	check[[]string](t)
	check[map[string][]int](t)
	check[[4]bool](t)
	check[string](t)
	check[any](t)
}

type customZero struct{ Value int }

func (v *customZero) IsZero() bool { return v.Value == 7 }

func TestPlainStructOmitZeroIsExact(t *testing.T) {
	type plain struct {
		Labels [2]string
		Rows   []int
	}
	type payload struct {
		Value plain `json:"value,omitempty,omitzero"`
	}
	check[payload](t)
	if report := jsonexact.ReportOf(reflect.TypeFor[payload]()); len(report) != 0 {
		t.Fatalf("plain struct used fallback: %q", report)
	}
	type customPayload struct {
		Value customZero `json:"value,omitzero"`
	}
	check[customPayload](t)
	typ := reflect.TypeFor[customPayload]()
	want := []string{"json.Marshal: " + typ.String()}
	if report := jsonexact.ReportOf(typ); !slices.Equal(report, want) {
		t.Fatalf("custom zero method bypassed json.Marshal: %q", report)
	}
}

func TestFieldTagsAreReadLikeJSON(t *testing.T) {
	check[tags](t)
	check[skipped](t)
	check[quoted](t)
	check[zeroOmitted](t)
}

func TestEmbeddedStructsAreWrittenLikeJSON(t *testing.T) {
	check[embedsPlain](t)
	check[embedsTwo](t)
	check[embedsNested](t)
	check[embedsConflict](t)
	check[embedsSameDepth](t)
	check[embedsTwice](t)
	check[embedsPointer](t)
	check[embedsTagged](t)
	check[embedsOption](t)
	check[embedsSkipped](t)
	check[embedsStrings](t)
	check[embedsInterface](t)
	check[embedsMarshaler](t)
	check[embedsPointerMarshaler](t)
	check[embedsTwoMarshalers](t)
}

func TestMapsAreWrittenLikeJSON(t *testing.T) {
	check[mapKeys](t)
	check[textKeys](t)
}

func TestRefusedValuesAreRefusedLikeJSON(t *testing.T) {
	check[refusedWhenSet](t)
	check[refusedAlways](t)
	check[refusedMap](t)
	check[places[json.Number]](t)
	check[places[failingJSON]](t)
	check[places[failingText]](t)
	check[places[brokenJSON]](t)
	check[places[json.RawMessage]](t)
	check[places[chan int]](t)
	check[places[map[bool]string]](t)
}

// A method with a pointer receiver is called only where json.Marshal can take
// the address of the value; places has both kinds of place.
func TestMarshalMethodsAreCalledLikeJSON(t *testing.T) {
	check[places[valueJSON]](t)
	check[places[pointerJSON]](t)
	check[places[valueText]](t)
	check[places[pointerText]](t)
	check[places[valueBoth]](t)
	check[places[pointerJSONValueText]](t)
	check[places[valueJSONPointerText]](t)
	check[places[stringJSON]](t)
	check[places[textString]](t)
	check[places[sliceJSON]](t)
	check[places[mapJSON]](t)
	check[places[valueStruct]](t)
	check[places[pointerStruct]](t)
	check[places[byteText]](t)
	check[places[bytePointerJSON]](t)
	check[places[textKey]](t)
	check[places[*pointerJSON]](t)
	check[places[marshaler]](t)
	check[places[fmt.Stringer]](t)
}

func TestOtherKindsOfPlaceAreWrittenLikeJSON(t *testing.T) {
	check[places[float32]](t)
	check[places[float64]](t)
	check[places[leaf]](t)
	check[places[[]byte]](t)
	check[places[any]](t)
	check[places[embedsPlain]](t)
	check[places[map[int8]leaf]](t)
}

// The second pass reads the texts the first one kept.
func TestKeptTextsAreWrittenLikeJSON(t *testing.T) {
	for range 2 {
		check[places[keptKind]](t)
		check[places[keptText]](t)
		check[places[keptWide]](t)
		check[places[keptFour]](t)
	}
}

// json.Marshal takes a name from a field tag only when every character of it
// is one it allows. The test tries every character up to U+3000 and one in
// 251 of the rest, so it does not depend on which ones its author thought of.
func TestNamesInFieldTagsAreReadLikeJSON(t *testing.T) {
	var chars []rune
	for char := rune(0); char <= unicode.MaxRune; char++ {
		if char >= 0xd800 && char < 0xe000 {
			continue // Half of a pair: no string holds it.
		}
		if char < 0x3000 || char%251 == 0 {
			chars = append(chars, char)
		}
	}
	for chunk := range slices.Chunk(chars, 256) {
		fields := make([]reflect.StructField, len(chunk))
		for index, char := range chunk {
			fields[index] = reflect.StructField{
				Name: fmt.Sprintf("F%d", index),
				Type: reflect.TypeFor[int16](),
				Tag:  reflect.StructTag("json:" + strconv.Quote("n"+string(char))),
			}
		}
		typ := reflect.StructOf(fields)
		value := reflect.New(typ)
		for index := range chunk {
			value.Elem().Field(index).SetInt(int64(index) + 1)
		}
		want, err := json.Marshal(value.Interface())
		if err != nil {
			t.Fatal(err)
		}
		got, err := jsonexact.AppendPointee(nil, value)
		if err != nil || string(got) != string(want) {
			t.Fatalf("names with %U to %U:\n got %s, error %v\nwant %s",
				chunk[0], chunk[len(chunk)-1], got, err, want)
		}
		// A struct that went to json.Marshal whole would prove nothing.
		if report := jsonexact.ReportOf(typ); len(report) != 0 {
			t.Fatalf("names with %U to %U: Report %q", chunk[0], chunk[len(chunk)-1], report)
		}
	}
}

var (
	// basicTypes are the types a field of a random struct is drawn from.
	basicTypes = []reflect.Type{
		reflect.TypeFor[bool](), reflect.TypeFor[int](), reflect.TypeFor[int8](),
		reflect.TypeFor[uint16](), reflect.TypeFor[uint64](), reflect.TypeFor[string](),
		reflect.TypeFor[named](), reflect.TypeFor[float64](), reflect.TypeFor[[]byte](),
		reflect.TypeFor[[]int](), reflect.TypeFor[[]string](), reflect.TypeFor[*int](),
		reflect.TypeFor[*string](), reflect.TypeFor[map[string]int](),
		reflect.TypeFor[map[int8]string](), reflect.TypeFor[any](), reflect.TypeFor[leaf](),
		reflect.TypeFor[*leaf](), reflect.TypeFor[Inner](), reflect.TypeFor[[2]int16](),
		reflect.TypeFor[[0]string](), reflect.TypeFor[valueJSON](),
		reflect.TypeFor[pointerJSON](), reflect.TypeFor[valueText](),
		reflect.TypeFor[pointerText](), reflect.TypeFor[keptKind](), reflect.TypeFor[[]leaf](),
		reflect.TypeFor[map[string][]leaf](), reflect.TypeFor[embedsPlain](),
	}
	embeddedTypes = []reflect.Type{
		reflect.TypeFor[Inner](), reflect.TypeFor[Other](), reflect.TypeFor[SameNames](),
	}
	// tagNames holds names json.Marshal takes, names it does not, and the names
	// of the fields of the embedded types.
	tagNames = []string{
		"", "", "-", "a", "a", "B", "c", "D", "Q", "A", "name", "F0", "F1", "1", "a.b",
		"<x>", "a&b", "with space", "{}", "bad\\", "q\"uote", "ctl\x01", "comma",
		"caf\xc3\xa9", "\xe5\x90\x8d", "cut\xe2\x80", "tab\t",
	}
	tagOptions = []string{
		"omitempty", "omitempty", "omitzero", "string", "junk", "", " omitempty", "OMITEMPTY",
	}
)

// randomStruct builds a struct type. A plain one gives each field a name of
// its own and no option but omitempty; any other one mixes everything a field
// tag may hold. It reports false for a mix reflect cannot build.
func randomStruct(
	random *rand.Rand, pool []reflect.Type, number int, plain bool,
) (typ reflect.Type, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	var fields []reflect.StructField
	for index := range 1 + random.IntN(9) {
		field := reflect.StructField{
			Name: fmt.Sprintf("F%d", index),
			Type: pool[random.IntN(len(pool))],
		}
		if random.IntN(5) != 0 {
			field.Type = basicTypes[random.IntN(len(basicTypes))]
		}
		switch random.IntN(12) {
		case 0:
			field.Type = embeddedTypes[random.IntN(len(embeddedTypes))]
			field.Name, field.Anonymous = field.Type.Name(), true
			if !plain && random.IntN(4) == 0 {
				field.Type = reflect.PointerTo(field.Type)
			}
		case 1:
			field.Name = fmt.Sprintf("f%d", index)
			field.PkgPath = "tetra_language/compiler/internal/jsonexact_test"
		}
		field.Tag = randomTag(random, index, plain, field.Anonymous)
		fields = append(fields, field)
	}
	// The number makes two structs with the same fields two types.
	fields = append(fields, reflect.StructField{
		Name: fmt.Sprintf("Number%d", number),
		Type: reflect.TypeFor[int8](),
	})
	return reflect.StructOf(fields), true
}

func randomTag(random *rand.Rand, index int, plain, embedded bool) reflect.StructTag {
	if plain {
		if embedded || random.IntN(2) == 0 {
			return ""
		}
		name := ""
		switch random.IntN(4) {
		case 0:
			name = fmt.Sprintf("n%d", index)
		case 1:
			name = fmt.Sprintf("<%d&>", index)
		}
		if random.IntN(2) == 0 {
			name += ",omitempty"
		}
		return reflect.StructTag("json:" + strconv.Quote(name))
	}
	switch random.IntN(20) {
	case 0, 1, 2, 3, 4:
		return ""
	case 5:
		return `yaml:"other"`
	case 6:
		return `json:"cut short`
	case 7:
		return `json:name`
	}
	parts := []string{tagNames[random.IntN(len(tagNames))]}
	for range random.IntN(4) {
		parts = append(parts, tagOptions[random.IntN(len(tagOptions))])
	}
	tag := "json:" + strconv.Quote(strings.Join(parts, ","))
	if random.IntN(6) == 0 {
		tag = `yaml:"first" ` + tag + ` xml:"last"`
	}
	return reflect.StructTag(tag)
}

// The struct types are built at random, so the test does not depend on which
// field tags and which mixes of fields its author thought of.
func TestRandomStructsAreWrittenLikeJSON(t *testing.T) {
	const count = 240
	random := rand.New(rand.NewPCG(7, 11))
	pool := slices.Clone(basicTypes)
	built, straight := 0, 0
	for number := range count {
		plain := number%2 == 0
		typ, ok := randomStruct(random, pool, number, plain)
		if !ok {
			continue
		}
		built++
		jsoncheck.ExactType(t, typ)
		if t.Failed() {
			t.Fatalf("struct %d: %s", number, typ)
		}
		if !slices.Contains(jsonexact.ReportOf(typ), "json.Marshal: "+typ.String()) {
			straight++
		}
		pool = append(pool, typ, reflect.SliceOf(typ), reflect.PointerTo(typ),
			reflect.MapOf(reflect.TypeFor[string](), typ))
	}
	t.Logf("built %d of %d structs, %d written straight from memory", built, count, straight)
	// Both ways of writing a struct must be tried often.
	if built < count*3/4 || straight < built/4 || straight > built*3/4 {
		t.Fatalf("built %d of %d structs, %d written straight from memory",
			built, count, straight)
	}
}

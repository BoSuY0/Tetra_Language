// Package jsoncheck helps a test prove that jsonexact writes the values of a
// type as the very bytes json.Marshal returns for them.
//
// The values are built by reflection, so a field added to the type later, or
// a new type reached from it, is covered without a change to the test.
package jsoncheck

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/jsonexact"
)

// Exact checks T and every type T is built from; see ExactType.
func Exact[T any](t testing.TB) {
	t.Helper()
	ExactType(t, reflect.TypeFor[T]())
}

// ExactType compares jsonexact with json.Marshal on values of root and of
// every type root is built from: the fields of its structs, the elements of
// its slices and arrays, the targets of its pointers, the keys and values of
// its maps. Each of those types is tried
//
//   - as its zero value and with every field filled;
//   - with each field of a struct set on its own to each value that is
//     written in a way of its own (see variants), and to those values and to
//     zero among filled fields;
//   - as random mixes of all of that.
//
// Every value is written twice: as the value passed to json.Marshal, whose
// address it cannot take, and as the element of a slice, whose address it
// can. A value json.Marshal refuses must be refused with the same error.
func ExactType(t testing.TB, root reflect.Type) {
	t.Helper()
	c := &checker{
		t:      t,
		random: rand.New(rand.NewPCG(20261112, uint64(len(root.String())))),
		depths: map[reflect.Type]int{},
	}
	for _, typ := range reachable(root) {
		c.checkType(typ)
		if t.Failed() {
			return
		}
	}
}

// Samples returns values of T to compare a digest with its reference on: the
// zero value, a value with every field filled, and random mixes of the two.
// Two calls return equal values.
func Samples[T any]() []*T {
	typ := reflect.TypeFor[T]()
	c := &checker{
		random: rand.New(rand.NewPCG(20261112, uint64(len(typ.String())))),
		depths: map[reflect.Type]int{},
	}
	samples := []*T{new(T), c.filled(typ).Interface().(*T)}
	for range randomMixes {
		pointer := reflect.New(typ)
		c.left = randomBudget
		c.randomize(pointer.Elem(), 4)
		samples = append(samples, pointer.Interface().(*T))
	}
	return samples
}

// Digest returns, in hex, the SHA-256 digest of prefix followed by what
// json.Marshal(value) returns: what a digest computed with jsonexact must
// stay equal to. A value json.Marshal refuses fails the test.
func Digest(t testing.TB, prefix string, value any) string {
	t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal(%T): %v", value, err)
	}
	sum := sha256.Sum256(append([]byte(prefix), text...))
	return hex.EncodeToString(sum[:])
}

// Reachable returns root and every type ExactType checks along with it.
func Reachable(root reflect.Type) []reflect.Type {
	return reachable(root)
}

func reachable(root reflect.Type) []reflect.Type {
	seen := map[reflect.Type]bool{root: true}
	order := []reflect.Type{root}
	add := func(typ reflect.Type) {
		if !seen[typ] {
			seen[typ] = true
			order = append(order, typ)
		}
	}
	for at := 0; at < len(order); at++ {
		typ := order[at]
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			add(typ.Elem())
		case reflect.Map:
			add(typ.Key())
			add(typ.Elem())
		case reflect.Struct:
			for index := range typ.NumField() {
				if field := typ.Field(index); field.IsExported() || field.Anonymous {
					add(field.Type)
				}
			}
		}
	}
	return order
}

const (
	// fillBudget is how many values a filled value may be built from. A type
	// is filled through as many slices, pointers and maps as fit in it.
	fillBudget = 600
	// randomBudget is the same for a random value.
	randomBudget = 300
	randomMixes  = 48
	maxFailures  = 8
)

type checker struct {
	t      testing.TB
	random *rand.Rand
	// next numbers the values a fill has built, so that no two are equal.
	next int
	// left is how many more values a random value may be built from.
	left     int
	depths   map[reflect.Type]int
	failures int
}

func (c *checker) checkType(typ reflect.Type) {
	c.t.Helper()
	c.compare(reflect.New(typ), typ, "zero value")
	c.compare(c.filled(typ), typ, "filled value")
	for number, variant := range c.variants(typ) {
		pointer := reflect.New(typ)
		pointer.Elem().Set(variant)
		c.compare(pointer, typ, fmt.Sprintf("variant %d", number))
	}
	if typ.Kind() == reflect.Struct {
		c.checkFields(typ)
	}
	for mix := range randomMixes {
		pointer := reflect.New(typ)
		c.left = randomBudget
		c.randomize(pointer.Elem(), 4)
		c.compare(pointer, typ, fmt.Sprintf("random mix %d", mix))
	}
}

func (c *checker) checkFields(typ reflect.Type) {
	c.t.Helper()
	for index := range typ.NumField() {
		field := typ.Field(index)
		if !field.IsExported() {
			continue
		}
		for number, variant := range c.variants(field.Type) {
			alone := reflect.New(typ)
			alone.Elem().Field(index).Set(variant)
			c.compare(alone, typ, fmt.Sprintf("only %s set, to variant %d", field.Name, number))

			among := c.filled(typ)
			among.Elem().Field(index).Set(variant)
			c.compare(among, typ, fmt.Sprintf("filled, %s set to variant %d", field.Name, number))
		}
		without := c.filled(typ)
		without.Elem().Field(index).SetZero()
		c.compare(without, typ, fmt.Sprintf("filled, %s zero", field.Name))
	}
}

// compare writes *pointer at a place json.Marshal cannot take the address of,
// and at one it can.
func (c *checker) compare(pointer reflect.Value, typ reflect.Type, what string) {
	c.t.Helper()
	c.compareOne(pointer, typ, what)
	inSlice := reflect.New(reflect.SliceOf(typ))
	inSlice.Elem().Set(reflect.Append(inSlice.Elem(), pointer.Elem()))
	c.compareOne(inSlice, typ, what+", in a slice")
}

func (c *checker) compareOne(pointer reflect.Value, typ reflect.Type, what string) {
	c.t.Helper()
	const before = "kept"
	want, wantErr := json.Marshal(pointer.Elem().Interface())
	got, gotErr := jsonexact.AppendPointee([]byte(before), pointer)
	switch {
	case wantErr != nil || gotErr != nil:
		if wantErr == nil || gotErr == nil || wantErr.Error() != gotErr.Error() {
			c.fail("%s, %s: error %v, json.Marshal gives %v", typ, what, gotErr, wantErr)
		} else if string(got) != before {
			c.fail("%s, %s: refused, but returned %q", typ, what, clip(got))
		}
	case !bytes.Equal(got, append([]byte(before), want...)):
		c.fail("%s, %s:\n got %s\nwant %s", typ, what, clip(got[len(before):]), clip(want))
	}
}

func (c *checker) fail(format string, args ...any) {
	c.t.Helper()
	c.t.Errorf(format, args...)
	if c.failures++; c.failures >= maxFailures {
		c.t.Fatalf("jsoncheck: stopping after %d differences", c.failures)
	}
}

func clip(text []byte) string {
	const limit = 600
	if len(text) <= limit {
		return string(text)
	}
	return string(text[:limit]) + fmt.Sprintf("... (%d bytes)", len(text))
}

// filled returns a pointer to a value of typ with every field set, as deep as
// fits in fillBudget. Two calls return equal values.
func (c *checker) filled(typ reflect.Type) reflect.Value {
	depth, ok := c.depths[typ]
	if !ok {
		depth = 1
		for last := 0; depth < 8; depth++ {
			c.next = 0
			c.fill(reflect.New(typ).Elem(), depth+1)
			if c.next > fillBudget || c.next == last {
				break
			}
			last = c.next
		}
		c.depths[typ] = depth
	}
	pointer := reflect.New(typ)
	c.next = 0
	c.fill(pointer.Elem(), depth)
	return pointer
}

// fill sets value and all it holds to values that are not zero. A slice,
// pointer or map reached through more than depth of them stays nil.
func (c *checker) fill(value reflect.Value, depth int) {
	c.next++
	switch value.Kind() {
	case reflect.Bool:
		value.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value.SetInt(int64(c.next%100 + 1))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr:
		value.SetUint(uint64(c.next%100 + 1))
	case reflect.Float32, reflect.Float64:
		value.SetFloat(float64(c.next) + 0.5)
	case reflect.String:
		value.SetString(fmt.Sprintf("text %d", c.next))
	case reflect.Pointer:
		if depth > 0 {
			target := reflect.New(value.Type().Elem())
			c.fill(target.Elem(), depth-1)
			value.Set(target)
		}
	case reflect.Slice:
		if depth > 0 {
			value.Set(reflect.MakeSlice(value.Type(), 2, 3))
			for index := range value.Len() {
				c.fill(value.Index(index), depth-1)
			}
		}
	case reflect.Array:
		for index := range value.Len() {
			c.fill(value.Index(index), depth)
		}
	case reflect.Map:
		if depth > 0 {
			value.Set(reflect.MakeMap(value.Type()))
			for range 2 {
				key := reflect.New(value.Type().Key()).Elem()
				held := reflect.New(value.Type().Elem()).Elem()
				c.fill(key, depth-1)
				c.fill(held, depth-1)
				value.SetMapIndex(key, held)
			}
		}
	case reflect.Struct:
		for index := range value.NumField() {
			if field := value.Field(index); field.CanSet() {
				c.fill(field, depth)
			}
		}
	case reflect.Interface:
		if value.NumMethod() == 0 {
			value.Set(reflect.ValueOf(fmt.Sprintf("held %d", c.next)))
		}
	}
}

// specialStrings holds a string for every way json.Marshal writes a
// character, at the start, in the middle and at the end of a string, in
// strings shorter and longer than a machine word.
var specialStrings = []string{
	"a",
	"plain text that is longer than one machine word",
	`quote " here`,
	`back \ slash`,
	"<tag> & more",
	"\x00",
	"unit \x1f separator",
	"\b\f\n\r\t",
	"delete \x7f",
	"\xff",
	"cut short \xe2\x80",
	"surrogate \xed\xa0\x80 half",
	"caf\xc3\xa9",
	"line \xe2\x80\xa8 separator",
	"\xe2\x80\xa9",
	"face \xf0\x9f\x98\x80",
	"12345678\"",
	"1234567\\9abcdefg<",
	"aa", "b", "B", "10", "9",
}

// variants returns the values of typ that are written each in a way of its
// own, apart from the zero value.
func (c *checker) variants(typ reflect.Type) []reflect.Value {
	var out []reflect.Value
	add := func(set func(value reflect.Value)) {
		value := reflect.New(typ).Elem()
		set(value)
		out = append(out, value)
	}
	filledElem := func() reflect.Value { return c.filled(typ.Elem()).Elem() }

	switch typ.Kind() {
	case reflect.Bool:
		add(func(value reflect.Value) { value.SetBool(true) })
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		lowest := int64(-1) << (typ.Bits() - 1)
		for _, number := range []int64{1, -1, 7, 10, 127, 255, 256, 300, lowest, -lowest - 1} {
			add(func(value reflect.Value) { value.SetInt(number) })
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr:
		for _, number := range []uint64{1, 7, 10, 127, 255, 256, 300, math.MaxUint64} {
			add(func(value reflect.Value) { value.SetUint(number) })
		}
	case reflect.Float32, reflect.Float64:
		for _, number := range []float64{
			math.Copysign(0, -1), 1, 1.5, -1e21, 1e-7, math.MaxFloat32,
			math.SmallestNonzeroFloat64, math.NaN(), math.Inf(1),
		} {
			add(func(value reflect.Value) { value.SetFloat(number) })
		}
	case reflect.String:
		for _, text := range specialStrings {
			add(func(value reflect.Value) { value.SetString(text) })
		}
	case reflect.Pointer:
		add(func(value reflect.Value) { value.Set(reflect.New(typ.Elem())) })
		add(func(value reflect.Value) { value.Set(c.filled(typ.Elem())) })
	case reflect.Slice:
		add(func(value reflect.Value) { value.Set(reflect.MakeSlice(typ, 0, 0)) })
		add(func(value reflect.Value) { value.Set(reflect.MakeSlice(typ, 1, 1)) })
		add(func(value reflect.Value) {
			value.Set(reflect.Append(value, filledElem(), filledElem(), reflect.Zero(typ.Elem())))
		})
	case reflect.Array:
		add(func(value reflect.Value) {
			for index := range value.Len() {
				value.Index(index).Set(filledElem())
			}
		})
	case reflect.Map:
		keys := c.mapKeys(typ.Key())
		add(func(value reflect.Value) { value.Set(reflect.MakeMap(typ)) })
		add(func(value reflect.Value) {
			value.Set(reflect.MakeMap(typ))
			value.SetMapIndex(reflect.Zero(typ.Key()), reflect.Zero(typ.Elem()))
		})
		add(func(value reflect.Value) {
			value.Set(reflect.MakeMap(typ))
			for _, key := range keys {
				value.SetMapIndex(key, reflect.Zero(typ.Elem()))
			}
		})
		add(func(value reflect.Value) {
			value.Set(reflect.MakeMap(typ))
			for _, key := range keys {
				value.SetMapIndex(key, filledElem())
			}
		})
	case reflect.Struct:
		add(func(value reflect.Value) { value.Set(c.filled(typ).Elem()) })
	case reflect.Interface:
		if typ.NumMethod() == 0 {
			for _, held := range heldSamples() {
				add(func(value reflect.Value) { value.Set(reflect.ValueOf(held)) })
			}
		}
	case reflect.Chan:
		add(func(value reflect.Value) { value.Set(reflect.MakeChan(typ, 0)) })
	}
	return out
}

// mapKeys returns keys that sort differently as texts than as values, and
// keys that are written with escapes.
func (c *checker) mapKeys(typ reflect.Type) []reflect.Value {
	keys := []reflect.Value{reflect.Zero(typ)}
	switch typ.Kind() {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr:
		return append(keys, c.variants(typ)...)
	}
	for range 3 {
		key := reflect.New(typ).Elem()
		c.fill(key, 2)
		keys = append(keys, key)
	}
	return keys
}

func heldSamples() []any {
	var nilPointer *int
	number := 7
	return []any{
		"held <text>", 7, true, 2.5, nilPointer, &number,
		[]any{1, "two", nil},
		map[string]any{"b": 1, "a": []int{2}},
		struct {
			Name string `json:"name,omitempty"`
			Rest []byte
		}{Name: "n", Rest: []byte("rest")},
	}
}

// randomize sets value and all it holds at random: zero, empty and nil about
// as often as filled.
func (c *checker) randomize(value reflect.Value, depth int) {
	random := c.random
	c.left--
	deeper := depth > 0 && c.left > 0
	switch value.Kind() {
	case reflect.Bool:
		value.SetBool(random.IntN(2) == 0)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		switch random.IntN(3) {
		case 0:
			value.SetInt(int64(random.IntN(300)) - 20)
		case 1:
			value.SetInt(int64(random.Uint64()))
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr:
		switch random.IntN(3) {
		case 0:
			value.SetUint(uint64(random.IntN(300)))
		case 1:
			value.SetUint(random.Uint64())
		}
	case reflect.Float32, reflect.Float64:
		switch random.IntN(24) {
		case 0:
			value.SetFloat(math.NaN())
		case 1, 2, 3:
			value.SetFloat(math.Copysign(0, -1))
		case 4, 5, 6, 7, 8, 9, 10, 11:
			value.SetFloat(random.NormFloat64() * 1e6)
		case 12, 13, 14, 15:
			value.SetFloat(math.Float64frombits(random.Uint64()))
		}
	case reflect.String:
		value.SetString(c.randomString())
	case reflect.Pointer:
		if deeper && random.IntN(4) != 0 {
			target := reflect.New(value.Type().Elem())
			c.randomize(target.Elem(), depth-1)
			value.Set(target)
		}
	case reflect.Slice:
		if random.IntN(5) != 0 {
			count := 0
			if deeper {
				count = random.IntN(4)
			}
			value.Set(reflect.MakeSlice(value.Type(), count, count+random.IntN(2)))
			for index := range count {
				c.randomize(value.Index(index), depth-1)
			}
		}
	case reflect.Array:
		for index := range value.Len() {
			c.randomize(value.Index(index), depth)
		}
	case reflect.Map:
		if random.IntN(5) != 0 {
			value.Set(reflect.MakeMap(value.Type()))
			count := 0
			if deeper {
				count = random.IntN(5)
			}
			for range count {
				key := reflect.New(value.Type().Key()).Elem()
				held := reflect.New(value.Type().Elem()).Elem()
				c.randomize(key, depth-1)
				c.randomize(held, depth-1)
				value.SetMapIndex(key, held)
			}
		}
	case reflect.Struct:
		for index := range value.NumField() {
			if field := value.Field(index); field.CanSet() && random.IntN(3) != 0 {
				c.randomize(field, depth)
			}
		}
	case reflect.Interface:
		if value.NumMethod() == 0 && random.IntN(3) != 0 {
			samples := heldSamples()
			value.Set(reflect.ValueOf(samples[random.IntN(len(samples))]))
		}
	}
}

func (c *checker) randomString() string {
	random := c.random
	switch random.IntN(4) {
	case 0:
		return ""
	case 1:
		return specialStrings[random.IntN(len(specialStrings))]
	}
	// Mostly plain bytes, so that runs longer than a machine word occur, with
	// bytes that are escaped, and pieces of longer characters, among them.
	const marked = "\"\\<>&\x00\x1f\n\x7f\x80\xc3\xa9\xe2\x80\xa8\xa9\xf0\x9f\xff"
	text := make([]byte, random.IntN(40))
	for index := range text {
		if random.IntN(8) == 0 {
			text[index] = marked[random.IntN(len(marked))]
		} else {
			text[index] = byte(' ' + random.IntN(95))
		}
	}
	return string(text)
}

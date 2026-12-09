// Package clonecheck helps a test prove that a clone function copies every
// field of a value and shares no writable memory with it, and that an equality
// function looks at every field.
//
// The value is filled by reflection, so a field added to the type later is
// covered without a change to the test. A field of a kind the helpers do not
// know fails the test, and so does a new field the clone function leaves
// shared: it is changed through the clone and the original no longer matches a
// freshly filled value. A new field the equality function does not look at is
// changed on its own by EachChange, and the function fails to report it.
package clonecheck

import (
	"fmt"
	"math"
	"reflect"
	"testing"
)

// Fill gives every field reachable from *target a value that is not its zero
// value. Two calls on the same type produce equal values. Every slice gets
// three elements and spare capacity; every pointer gets a value of its own.
func Fill(t testing.TB, target any) {
	t.Helper()
	FillTo(t, target, math.MaxInt)
}

// FillTo is Fill for a type that holds values of its own type, which Fill
// would never finish: a slice or pointer reached through more than depth
// slices and pointers stays nil.
func FillTo(t testing.TB, target any, depth int) {
	t.Helper()
	var next uint64
	fill(t, reflect.TypeOf(target).Elem().Name(), reflect.ValueOf(target).Elem(), &next, depth)
}

// Scribble changes, in place, every value reachable from *target through the
// slices and pointers it already holds.
func Scribble(t testing.TB, target any) {
	t.Helper()
	scribble(t, reflect.TypeOf(target).Elem().Name(), reflect.ValueOf(target).Elem())
}

// EachChange makes every single change it can to *target, one at a time, and
// calls visit while the change is in place: every bool, number and string
// changed on its own, every slice cut by its last element, emptied and set to
// nil, every pointer set to nil. The value is put back after each call, so
// visit always sees exactly one difference from the value it started with.
// It is meant for small values: it makes a reflect call for every element.
func EachChange(t testing.TB, target any, visit func(change string)) {
	t.Helper()
	eachChange(t, reflect.TypeOf(target).Elem().Name(), reflect.ValueOf(target).Elem(), visit)
}

func fill(t testing.TB, path string, value reflect.Value, next *uint64, depth int) {
	t.Helper()
	*next++
	switch value.Kind() {
	case reflect.Bool:
		value.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value.SetInt(int64(*next%100) + 1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		value.SetUint(*next%100 + 1)
	case reflect.String:
		value.SetString(fmt.Sprintf("text-%d", *next))
	case reflect.Array:
		for index := 0; index < value.Len(); index++ {
			fill(t, fmt.Sprintf("%s[%d]", path, index), value.Index(index), next, depth)
		}
	case reflect.Slice:
		if depth == 0 {
			return
		}
		value.Set(reflect.MakeSlice(value.Type(), 3, 5))
		for index := 0; index < value.Len(); index++ {
			fill(t, fmt.Sprintf("%s[%d]", path, index), value.Index(index), next, depth-1)
		}
	case reflect.Pointer:
		if depth == 0 {
			return
		}
		value.Set(reflect.New(value.Type().Elem()))
		fill(t, "*"+path, value.Elem(), next, depth-1)
	case reflect.Struct:
		for index := 0; index < value.NumField(); index++ {
			fill(t, path+"."+value.Type().Field(index).Name, value.Field(index), next, depth)
		}
	default:
		t.Fatalf("%s has kind %s; teach the clone function and clonecheck to copy it",
			path, value.Kind())
	}
}

func scribble(t testing.TB, path string, value reflect.Value) {
	t.Helper()
	switch value.Kind() {
	case reflect.Bool:
		value.SetBool(!value.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value.SetInt(value.Int() ^ 1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		value.SetUint(value.Uint() ^ 1)
	case reflect.String:
		value.SetString(value.String() + "-changed")
	case reflect.Array, reflect.Slice:
		if value.Kind() == reflect.Slice && value.Type().Elem().Kind() == reflect.Uint8 {
			// The same change as below, without a reflect call per byte: a code
			// section has hundreds of thousands of them.
			bytes := value.Bytes()
			for index := range bytes {
				bytes[index] ^= 1
			}
			return
		}
		for index := 0; index < value.Len(); index++ {
			scribble(t, fmt.Sprintf("%s[%d]", path, index), value.Index(index))
		}
	case reflect.Pointer:
		if !value.IsNil() {
			scribble(t, "*"+path, value.Elem())
		}
	case reflect.Struct:
		for index := 0; index < value.NumField(); index++ {
			scribble(t, path+"."+value.Type().Field(index).Name, value.Field(index))
		}
	default:
		t.Fatalf("%s has kind %s; teach the clone function and clonecheck to copy it",
			path, value.Kind())
	}
}

func eachChange(t testing.TB, path string, value reflect.Value, visit func(string)) {
	t.Helper()
	switch value.Kind() {
	case reflect.Bool:
		old := value.Bool()
		value.SetBool(!old)
		visit(path)
		value.SetBool(old)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		old := value.Int()
		value.SetInt(old ^ 1)
		visit(path)
		value.SetInt(old)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		old := value.Uint()
		value.SetUint(old ^ 1)
		visit(path)
		value.SetUint(old)
	case reflect.String:
		old := value.String()
		value.SetString(old + "-changed")
		visit(path)
		value.SetString(old)
	case reflect.Array:
		for index := 0; index < value.Len(); index++ {
			eachChange(t, fmt.Sprintf("%s[%d]", path, index), value.Index(index), visit)
		}
	case reflect.Slice:
		for index := 0; index < value.Len(); index++ {
			eachChange(t, fmt.Sprintf("%s[%d]", path, index), value.Index(index), visit)
		}
		old := reflect.New(value.Type()).Elem()
		old.Set(value)
		if old.Len() > 0 {
			value.Set(old.Slice(0, old.Len()-1))
			visit(path + " without its last element")
			value.Set(old.Slice(0, 0))
			visit(path + " emptied")
		}
		if !old.IsNil() {
			value.Set(reflect.Zero(value.Type()))
			visit(path + " set to nil")
		}
		value.Set(old)
	case reflect.Pointer:
		if value.IsNil() {
			return
		}
		eachChange(t, "*"+path, value.Elem(), visit)
		old := reflect.New(value.Type()).Elem()
		old.Set(value)
		value.Set(reflect.Zero(value.Type()))
		visit(path + " set to nil")
		value.Set(old)
	case reflect.Struct:
		for index := 0; index < value.NumField(); index++ {
			eachChange(t, path+"."+value.Type().Field(index).Name, value.Field(index), visit)
		}
	default:
		t.Fatalf("%s has kind %s; teach the equality function and clonecheck to compare it",
			path, value.Kind())
	}
}

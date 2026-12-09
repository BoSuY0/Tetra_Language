package model

import (
	"reflect"
	"testing"
)

func TestFunctionContractDigestMemoComputesEachSignatureOnce(t *testing.T) {
	sig := CloneFuncSig(sampleFunctionContractSig())
	want, err := FunctionContractDigest("pkg.make", sig)
	if err != nil {
		t.Fatal(err)
	}
	memo := NewFunctionContractDigestMemo()
	for i := 0; i < 3; i++ {
		got, err := memo.Digest("pkg.make", sig)
		if err != nil || got != want {
			t.Fatalf("request %d: digest = %q, %v; want %q", i, got, err, want)
		}
	}
	if memo.computed != 1 {
		t.Fatalf("three equal requests computed %d digests, want 1", memo.computed)
	}

	// The name is part of the contract, so another name is another digest.
	wantOther, err := FunctionContractDigest("pkg.other", sig)
	if err != nil {
		t.Fatal(err)
	}
	gotOther, err := memo.Digest("pkg.other", sig)
	if err != nil || gotOther != wantOther || gotOther == want {
		t.Fatalf("other name: digest = %q, %v; want %q", gotOther, err, wantOther)
	}
	if got, err := memo.Digest("pkg.make", sig); err != nil || got != want {
		t.Fatalf("first name after another: digest = %q, %v; want %q", got, err, want)
	}
	if memo.computed != 2 {
		t.Fatalf("two names computed %d digests, want 2", memo.computed)
	}
}

func TestFunctionContractDigestMemoZeroAndNilValues(t *testing.T) {
	sig := sampleFunctionContractSig()
	want, err := FunctionContractDigest("pkg.make", sig)
	if err != nil {
		t.Fatal(err)
	}
	var zero FunctionContractDigestMemo
	var none *FunctionContractDigestMemo
	for name, memo := range map[string]*FunctionContractDigestMemo{
		"zero": &zero,
		"nil":  none,
	} {
		for i := 0; i < 2; i++ {
			got, err := memo.Digest("pkg.make", sig)
			if err != nil || got != want {
				t.Fatalf("%s memo: digest = %q, %v; want %q", name, got, err, want)
			}
		}
	}
}

// An empty slice and a nil slice are different signatures to the comparison, so
// the memo keeps an empty slice empty and computes again when one replaces the
// other.
func TestFunctionContractDigestMemoKeepsEmptyAndNilApart(t *testing.T) {
	empty := sampleFunctionContractSig()
	empty.ReturnFunctionEffects = []string{}
	none := sampleFunctionContractSig()
	none.ReturnFunctionEffects = nil
	memo := NewFunctionContractDigestMemo()
	for i, sig := range []FuncSig{empty, empty, none, none, empty} {
		want, err := FunctionContractDigest("pkg.make", sig)
		if err != nil {
			t.Fatal(err)
		}
		got, err := memo.Digest("pkg.make", sig)
		if err != nil || got != want {
			t.Fatalf("request %d: digest = %q, %v; want %q", i, got, err, want)
		}
	}
	if memo.computed != 3 {
		t.Fatalf("computed %d digests, want 3", memo.computed)
	}
}

func TestFunctionContractDigestMemoReturnsTheDirectError(t *testing.T) {
	valid := sampleFunctionContractSig()
	invalid := sampleFunctionContractSig()
	invalid.ParamOwnership = append(invalid.ParamOwnership, "borrow", "borrow")
	_, wantErr := FunctionContractDigest("pkg.make", invalid)
	if wantErr == nil {
		t.Fatal("the invalid fixture has a contract digest")
	}
	want, err := FunctionContractDigest("pkg.make", valid)
	if err != nil {
		t.Fatal(err)
	}
	memo := NewFunctionContractDigestMemo()
	for i := 0; i < 2; i++ {
		if got, err := memo.Digest("pkg.make", valid); err != nil || got != want {
			t.Fatalf("valid request %d: digest = %q, %v; want %q", i, got, err, want)
		}
		got, err := memo.Digest("pkg.make", invalid)
		if got != "" || err == nil || err.Error() != wantErr.Error() {
			t.Fatalf("invalid request %d: digest = %q, %v; want error %v",
				i, got, err, wantErr)
		}
	}
}

// The caller keeps the signature, so the memo must notice every later change to
// it, including a change made in place through a slice, a map or a pointer that
// a shallow copy would share. Each case digests the fixture, changes one value
// in place and compares the memo with a direct computation.
func TestFunctionContractDigestMemoSeesInPlaceChanges(t *testing.T) {
	sig := sampleFunctionContractSig()
	changes, viaReference := 0, 0
	forEachInPlaceChangeForTest(
		reflect.ValueOf(&sig).Elem(),
		"sig",
		false,
		func(path string, shared bool, change func() func()) {
			memo := NewFunctionContractDigestMemo()
			if _, err := memo.Digest("pkg.make", sig); err != nil {
				t.Fatalf("%s: unchanged fixture: %v", path, err)
			}
			undo := change()
			got, gotErr := memo.Digest("pkg.make", sig)
			want, wantErr := FunctionContractDigest("pkg.make", sig)
			undo()
			if got != want || (gotErr == nil) != (wantErr == nil) ||
				gotErr != nil && gotErr.Error() != wantErr.Error() {
				t.Fatalf("%s: memo = %q, %v; direct = %q, %v",
					path, got, gotErr, want, wantErr)
			}
			changes++
			if shared {
				viaReference++
			}
		},
	)
	if changes < 60 || viaReference < 30 {
		t.Fatalf("tried %d in-place changes, %d through a reference; want at least 60 and 30",
			changes, viaReference)
	}
	want, err := FunctionContractDigest("pkg.make", sampleFunctionContractSig())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := FunctionContractDigest("pkg.make", sig); err != nil || got != want {
		t.Fatalf("the cases left the fixture changed: %q, %v; want %q", got, err, want)
	}
}

// forEachInPlaceChangeForTest calls visit once for every single value it can
// change in place below value. change applies the change and returns its undo.
// shared reports that the value is reached through a slice, a map or a pointer.
func forEachInPlaceChangeForTest(
	value reflect.Value,
	path string,
	shared bool,
	visit func(path string, shared bool, change func() func()),
) {
	set := func(changed reflect.Value) {
		if !value.CanSet() {
			return
		}
		old := reflect.New(value.Type()).Elem()
		old.Set(value)
		visit(path, shared, func() func() {
			value.Set(changed)
			return func() { value.Set(old) }
		})
	}
	switch value.Kind() {
	case reflect.String:
		set(reflect.ValueOf(value.String() + "-changed").Convert(value.Type()))
	case reflect.Bool:
		set(reflect.ValueOf(!value.Bool()).Convert(value.Type()))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		set(reflect.ValueOf(value.Int() + 1).Convert(value.Type()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		set(reflect.ValueOf(value.Uint() + 1).Convert(value.Type()))
	case reflect.Pointer:
		if !value.IsNil() {
			forEachInPlaceChangeForTest(value.Elem(), path, true, visit)
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			field := value.Type().Field(i)
			if field.IsExported() {
				forEachInPlaceChangeForTest(
					value.Field(i), path+"."+field.Name, shared, visit)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < value.Len(); i++ {
			forEachInPlaceChangeForTest(
				value.Index(i), path+"[]", shared || value.Kind() == reflect.Slice, visit)
		}
	case reflect.Map:
		for _, key := range value.MapKeys() {
			entry := value.MapIndex(key)
			visit(path+"{-}", true, func() func() {
				value.SetMapIndex(key, reflect.Value{})
				return func() { value.SetMapIndex(key, entry) }
			})
			forEachInPlaceChangeForTest(entry, path+"{}", true, visit)
		}
	}
}

// The copy a memo keeps must share no storage with the caller's signature: a
// shared slice, map or pointer would let a later in-place change reach the copy
// and make a changed signature look unchanged. The fixture gives every slice,
// map and pointer of FuncSig a value, so a field added later is covered too.
func TestFunctionContractDigestMemoCopySharesNoStorage(t *testing.T) {
	var sig FuncSig
	references := fillForTest(reflect.ValueOf(&sig).Elem(), 0)
	if references < 40 {
		t.Fatalf("the fixture holds %d slices, maps and pointers, want at least 40", references)
	}
	kept, ok := functionContractDigestMemoCopy(sig)
	if !ok || !reflect.DeepEqual(kept, sig) {
		t.Fatalf("the kept copy is not equal to the signature (copied: %v)", ok)
	}
	var shared []string
	sharedStorageForTest(
		reflect.ValueOf(&sig).Elem(), reflect.ValueOf(&kept).Elem(), "sig", &shared)
	if len(shared) != 0 {
		t.Fatalf("the kept copy shares storage with the signature: %v", shared)
	}
}

// A value the copy cannot reproduce in full is refused, so the memo computes it
// every time instead of keeping a copy that shares or drops a part of it.
func TestFunctionContractDigestMemoCopyRefusesWhatItCannotCopy(t *testing.T) {
	type hidden struct {
		Name  string
		parts []string
	}
	for name, value := range map[string]any{
		"unexported field": &hidden{Name: "x", parts: []string{"y"}},
		"interface":        &struct{ Value any }{Value: 1},
		"function":         &struct{ Run func() }{Run: func() {}},
		"channel":          &struct{ Events chan int }{Events: make(chan int)},
	} {
		src := reflect.ValueOf(value).Elem()
		dst := reflect.New(src.Type()).Elem()
		if copySharingNoStorage(dst, src, 0) {
			t.Fatalf("%s: copied", name)
		}
	}
}

// fillForTest gives every slice, map and pointer below value a non-empty value
// and returns how many it filled.
func fillForTest(value reflect.Value, depth int) int {
	if depth > 8 || !value.CanSet() {
		return 0
	}
	switch value.Kind() {
	case reflect.String:
		value.SetString("x")
	case reflect.Bool:
		value.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		value.SetUint(1)
	case reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		return 1 + fillForTest(value.Elem(), depth+1)
	case reflect.Struct:
		filled := 0
		for i := 0; i < value.NumField(); i++ {
			filled += fillForTest(value.Field(i), depth+1)
		}
		return filled
	case reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 2, 2))
		filled := 1
		for i := 0; i < value.Len(); i++ {
			filled += fillForTest(value.Index(i), depth+1)
		}
		return filled
	case reflect.Array:
		filled := 0
		for i := 0; i < value.Len(); i++ {
			filled += fillForTest(value.Index(i), depth+1)
		}
		return filled
	case reflect.Map:
		key := reflect.New(value.Type().Key()).Elem()
		entry := reflect.New(value.Type().Elem()).Elem()
		filled := 1 + fillForTest(key, depth+1) + fillForTest(entry, depth+1)
		value.Set(reflect.MakeMap(value.Type()))
		value.SetMapIndex(key, entry)
		return filled
	}
	return 0
}

// sharedStorageForTest appends the path of every slice, map and pointer that
// left and right both point at.
func sharedStorageForTest(left, right reflect.Value, path string, shared *[]string) {
	switch left.Kind() {
	case reflect.Pointer:
		if left.IsNil() || right.IsNil() {
			return
		}
		if left.Pointer() == right.Pointer() {
			*shared = append(*shared, path)
			return
		}
		sharedStorageForTest(left.Elem(), right.Elem(), path, shared)
	case reflect.Struct:
		for i := 0; i < left.NumField(); i++ {
			sharedStorageForTest(
				left.Field(i), right.Field(i), path+"."+left.Type().Field(i).Name, shared)
		}
	case reflect.Slice:
		if left.Len() == 0 || right.Len() == 0 {
			return
		}
		if left.Pointer() == right.Pointer() {
			*shared = append(*shared, path)
			return
		}
		for i := 0; i < left.Len() && i < right.Len(); i++ {
			sharedStorageForTest(left.Index(i), right.Index(i), path+"[]", shared)
		}
	case reflect.Array:
		for i := 0; i < left.Len(); i++ {
			sharedStorageForTest(left.Index(i), right.Index(i), path+"[]", shared)
		}
	case reflect.Map:
		if left.IsNil() || right.IsNil() {
			return
		}
		if left.Pointer() == right.Pointer() {
			*shared = append(*shared, path)
			return
		}
		for _, key := range left.MapKeys() {
			if entry := right.MapIndex(key); entry.IsValid() {
				sharedStorageForTest(left.MapIndex(key), entry, path+"{}", shared)
			}
		}
	}
}

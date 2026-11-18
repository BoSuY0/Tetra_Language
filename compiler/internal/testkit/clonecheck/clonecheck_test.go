package clonecheck

import (
	"reflect"
	"testing"
)

type leafForTest struct {
	Flag  bool
	Count int32
	Name  string
	Sum   [4]byte
}

type treeForTest struct {
	Size   uint8
	Bytes  []byte
	Leaves []leafForTest
	Child  *leafForTest
}

func TestFillLeavesNoZeroValueAndIsRepeatable(t *testing.T) {
	var first, second treeForTest
	Fill(t, &first)
	Fill(t, &second)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("two fills of one type differ")
	}
	if first.Size == 0 || len(first.Bytes) != 3 || cap(first.Bytes) <= len(first.Bytes) ||
		len(first.Leaves) != 3 || first.Child == nil || first.Child == second.Child {
		t.Fatalf("the fill left a field empty or shared: %+v", first)
	}
	for _, leaf := range append([]leafForTest{*first.Child}, first.Leaves...) {
		if !leaf.Flag || leaf.Count == 0 || leaf.Name == "" || leaf.Sum == [4]byte{} {
			t.Fatalf("the fill left a leaf field zero: %+v", leaf)
		}
	}
	for _, b := range first.Bytes {
		if b == 0 {
			t.Fatal("the fill left a byte zero")
		}
	}
}

// A shallow copy shares the slices and the pointer, and Scribble reaches the
// original through them. That is how a test catches an incomplete clone.
func TestScribbleReachesSharedMemoryOnly(t *testing.T) {
	var original, want treeForTest
	Fill(t, &original)
	Fill(t, &want)

	shallow := original
	Scribble(t, &shallow)
	if original.Bytes[0] == want.Bytes[0] || original.Leaves[0] == want.Leaves[0] ||
		*original.Child == *want.Child {
		t.Fatal("the scribble did not reach memory shared with a shallow copy")
	}
	if original.Size != want.Size {
		t.Fatal("the scribble changed a field the shallow copy does not share")
	}

	Fill(t, &original)
	deep := original
	deep.Bytes = append([]byte(nil), original.Bytes...)
	deep.Leaves = append([]leafForTest(nil), original.Leaves...)
	child := *original.Child
	deep.Child = &child
	Scribble(t, &deep)
	if !reflect.DeepEqual(original, want) {
		t.Fatal("the scribble reached memory a deep copy does not share")
	}
	if reflect.DeepEqual(deep, want) {
		t.Fatal("the scribble changed nothing")
	}
}

// Every change is one difference from the filled value, each is made once, and
// the value is whole again afterwards.
func TestEachChangeMakesOneDifferenceAtATimeAndPutsItBack(t *testing.T) {
	var value, want treeForTest
	Fill(t, &value)
	Fill(t, &want)

	seen := map[string]int{}
	EachChange(t, &value, func(change string) {
		seen[change]++
		if reflect.DeepEqual(value, want) {
			t.Fatalf("change %q left the value as it was", change)
		}
		differences := 0
		if value.Size != want.Size {
			differences++
		}
		if !reflect.DeepEqual(value.Bytes, want.Bytes) {
			differences++
		}
		if !reflect.DeepEqual(value.Leaves, want.Leaves) {
			differences++
		}
		if !reflect.DeepEqual(value.Child, want.Child) {
			differences++
		}
		if differences != 1 {
			t.Fatalf("change %q touched %d fields, want 1", change, differences)
		}
	})
	if !reflect.DeepEqual(value, want) {
		t.Fatal("the value was not put back")
	}
	for change, count := range seen {
		if count != 1 {
			t.Fatalf("change %q was made %d times", change, count)
		}
	}
	// One for Size; 3 bytes and 3 slice changes; 3 leaves of 7 values each and
	// 3 slice changes; the 7 values of the child and its pointer.
	if want := 1 + (3 + 3) + (3*7 + 3) + (7 + 1); len(seen) != want {
		t.Fatalf("%d changes were made, want %d: %v", len(seen), want, seen)
	}
	for _, change := range []string{
		"treeForTest.Size",
		"treeForTest.Bytes[2]",
		"treeForTest.Bytes without its last element",
		"treeForTest.Bytes emptied",
		"treeForTest.Bytes set to nil",
		"treeForTest.Leaves[1].Sum[3]",
		"*treeForTest.Child.Name",
		"treeForTest.Child set to nil",
	} {
		if seen[change] != 1 {
			t.Fatalf("change %q was not made: %v", change, seen)
		}
	}

	// A nil slice and a nil pointer have nothing to change.
	empty := treeForTest{Size: 1}
	changes := 0
	EachChange(t, &empty, func(string) { changes++ })
	if changes != 1 || !reflect.DeepEqual(empty, treeForTest{Size: 1}) {
		t.Fatalf("an empty value got %d changes: %+v", changes, empty)
	}
}

type chainForTest struct {
	Name  string
	Next  *chainForTest
	Twigs []chainForTest
}

// A type that holds itself is filled down to the depth asked for, and whole at
// every level above it.
func TestFillToStopsATypeThatHoldsItself(t *testing.T) {
	var none chainForTest
	FillTo(t, &none, 0)
	if none.Name == "" || none.Next != nil || none.Twigs != nil {
		t.Fatalf("depth 0 gave %+v", none)
	}

	var chain, again chainForTest
	FillTo(t, &chain, 2)
	FillTo(t, &again, 2)
	if !reflect.DeepEqual(chain, again) {
		t.Fatal("two fills of one type differ")
	}
	first := append([]chainForTest{*chain.Next}, chain.Twigs...)
	if chain.Name == "" || len(first) != 4 {
		t.Fatalf("the first level is not whole: %+v", chain)
	}
	for _, link := range first {
		if link.Name == "" || link.Next == nil || len(link.Twigs) != 3 {
			t.Fatalf("the second level is not whole: %+v", link)
		}
		for _, last := range append([]chainForTest{*link.Next}, link.Twigs...) {
			if last.Name == "" || last.Next != nil || last.Twigs != nil {
				t.Fatalf("the fill went past its depth: %+v", last)
			}
		}
	}
}

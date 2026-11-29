package tobj

import (
	"bytes"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/testkit/clonecheck"
)

func filledObjectForCloneTest(t *testing.T) *Object {
	t.Helper()
	object := &Object{}
	clonecheck.Fill(t, object)
	return object
}

// The object is filled by reflection, so a field added to Object, Symbol, Reloc
// or the requirement profile is covered without a change here. A new field that
// CloneObject leaves shared is changed through the clone and fails the test.
func TestCloneObjectCopiesEveryFieldAndSharesNoMemory(t *testing.T) {
	object := filledObjectForCloneTest(t)
	clone := CloneObject(object)
	if clone == object || !reflect.DeepEqual(clone, object) {
		t.Fatal("the clone is the object itself or differs from it")
	}
	clonecheck.Scribble(t, clone)
	if reflect.DeepEqual(clone, object) {
		t.Fatal("the scribble changed nothing")
	}
	if want := filledObjectForCloneTest(t); !reflect.DeepEqual(object, want) {
		t.Fatal("a change made through the clone reached the object")
	}

	// And the other way round: the clone does not follow the object.
	clone = CloneObject(object)
	clonecheck.Scribble(t, object)
	if want := filledObjectForCloneTest(t); !reflect.DeepEqual(clone, want) {
		t.Fatal("a change made to the object reached the clone")
	}
}

func TestCloneObjectKeepsNilAndEmptyApart(t *testing.T) {
	if CloneObject(nil) != nil {
		t.Fatal("the clone of no object is an object")
	}
	for name, object := range map[string]*Object{
		"zero": {},
		"empty": {
			RequirementProfile: &ObjectRequirementProfileV1{
				Rows: []ObjectRequirementRowIdentityV1{},
			},
			Code: []byte{}, RData: []byte{}, Data: []byte{},
			Symbols: []Symbol{}, Relocs: []Reloc{},
		},
		"nil rows": {RequirementProfile: &ObjectRequirementProfileV1{Schema: "schema"}},
	} {
		clone := CloneObject(object)
		if clone == object || !reflect.DeepEqual(clone, object) {
			t.Fatalf("%s: the clone differs from the object: %#v", name, clone)
		}
		if object.RequirementProfile != nil && clone.RequirementProfile == object.RequirementProfile {
			t.Fatalf("%s: the clone shares the requirement profile", name)
		}
	}
}

func TestCloneObjectHasTheSameWireImage(t *testing.T) {
	for name, object := range objectWireCasesForTest(t) {
		want, err := MarshalObject(object)
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		clone := CloneObject(object)
		got, err := MarshalObject(clone)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: the clone marshals to a different image: %v", name, err)
		}
		if !reflect.DeepEqual(clone, object) {
			t.Fatalf("%s: the clone differs from the object", name)
		}
	}
}

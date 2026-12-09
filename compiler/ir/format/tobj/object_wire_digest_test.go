package tobj

import (
	"crypto/sha256"
	"testing"
)

func TestObjectWireSHA256AndValidateObjectAgreeWithMarshalObject(t *testing.T) {
	for name, object := range objectWireCasesForTest(t) {
		wire, err := MarshalObject(object)
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		sum, err := ObjectWireSHA256(object)
		if err != nil || sum != sha256.Sum256(wire) {
			t.Fatalf("%s: ObjectWireSHA256 = %x, %v; the image hashes to %x",
				name, sum, err, sha256.Sum256(wire))
		}
		if err := ValidateObject(object); err != nil {
			t.Fatalf("%s: ValidateObject: %v", name, err)
		}
	}
}

// Each object below is refused at a different point of writeObject: before the
// first byte, in the header checks and after the sections are written.
func TestObjectWireSHA256AndValidateObjectReturnTheMarshalObjectError(t *testing.T) {
	valid := func() *Object {
		return objectWireCasesForTest(t)["full"]
	}
	cases := map[string]*Object{"missing object": nil}
	object := valid()
	object.RequirementProfile = nil
	cases["missing contract table"] = object
	object = valid()
	object.Version = objectVersion - 1
	cases["stale version"] = object
	object = valid()
	object.Target = "linux-x64-other"
	cases["target mismatch"] = object
	object = valid()
	object.Symbols[0].Name = "bad\x00name"
	cases["invalid string"] = object
	object = valid()
	object.Symbols[2].Offset = uint32(len(object.Code))
	cases["symbol outside its section"] = object
	object = valid()
	object.Relocs[len(object.Relocs)-1].At = uint32(len(object.Code))
	cases["relocation outside the code"] = object

	for name, object := range cases {
		wire, want := MarshalObject(object)
		if want == nil || wire != nil {
			t.Fatalf("%s: MarshalObject accepted the object", name)
		}
		sum, err := ObjectWireSHA256(object)
		if err == nil || err.Error() != want.Error() || sum != [sha256.Size]byte{} {
			t.Fatalf("%s: ObjectWireSHA256 = %x, %v; MarshalObject returns %v",
				name, sum, err, want)
		}
		if err := ValidateObject(object); err == nil || err.Error() != want.Error() {
			t.Fatalf("%s: ValidateObject = %v; MarshalObject returns %v", name, err, want)
		}
	}
}

package seccompc

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func TestProgramObjectBundleIsExactOrderedConcatenation(t *testing.T) {
	_, templateRaw, err := ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := Compile(templateRaw, CompileOptions{
		SchemaSHA256: sha256.Sum256([]byte("object-bundle-test-schema")),
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := MarshalProgramObjectBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 0, len(raw))
	for _, artifact := range bundle.Programs {
		want = append(want, artifact.Object...)
	}
	if !bytes.Equal(raw, want) {
		t.Fatal("object bundle is not the exact compiler-order concatenation")
	}
	objects, err := ParseProgramObjectBundle(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(objects) != ProgramCount {
		t.Fatalf("object count = %d", len(objects))
	}
	for index, object := range objects {
		if !bytes.Equal(object.Bytes, bundle.Programs[index].Object) {
			t.Fatalf("object %d bytes drifted", index)
		}
	}
}

func TestProgramObjectBundleRejectsBoundaryAndOrderMutations(t *testing.T) {
	_, templateRaw, err := ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := Compile(templateRaw, CompileOptions{
		SchemaSHA256: sha256.Sum256([]byte("object-bundle-test-schema")),
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := MarshalProgramObjectBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	firstBytes := len(bundle.Programs[0].Object)
	secondBytes := len(bundle.Programs[1].Object)
	reordered := make([]byte, 0, len(raw))
	reordered = append(reordered, raw[firstBytes:firstBytes+secondBytes]...)
	reordered = append(reordered, raw[:firstBytes]...)
	reordered = append(reordered, raw[firstBytes+secondBytes:]...)

	mutations := map[string][]byte{
		"empty":     nil,
		"truncated": append([]byte(nil), raw[:len(raw)-1]...),
		"trailing":  append(append([]byte(nil), raw...), 0),
		"reordered": reordered,
	}
	for name, mutation := range mutations {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseProgramObjectBundle(mutation); err == nil {
				t.Fatal("mutated object bundle was accepted")
			}
		})
	}
}

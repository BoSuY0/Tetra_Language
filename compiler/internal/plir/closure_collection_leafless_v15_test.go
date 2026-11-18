package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/semantics"
)

func leaflessStoreOpV15(t *testing.T) Operation {
	t.Helper()
	id, err := semantics.OwnedAllocationDescriptorIDV1("[]Holder")
	if err != nil {
		t.Fatal(err)
	}
	return Operation{
		ID: "op4", Kind: OpIndexStore, Inputs: []string{"values", "0"},
		CollectionElementStoreV2: &CollectionElementStoreV2{
			CollectionType: "[]Holder", DescriptorID: id, Stride: 24, LeaflessV15: true,
		},
	}
}

func TestCollectionLeaflessStoreProofV15(t *testing.T) {
	if !collectionElementStoreProofV2(Function{}, leaflessStoreOpV15(t)) {
		t.Fatal("exact leafless store was rejected")
	}
	for name, mutate := range map[string]func(*Operation){
		"value input": func(op *Operation) { op.Inputs = append(op.Inputs, "holder") },
		"release use": func(op *Operation) { op.ReleaseUses = []ReleaseUseV1{{BindingID: "b"}} },
		"output":      func(op *Operation) { op.Outputs = []string{"x"} },
		"note":        func(op *Operation) { op.Note = "collection_put stride:24 leaves:0" },
		"load":        func(op *Operation) { op.Kind = OpIndexLoad },
		"leaf": func(op *Operation) {
			op.CollectionElementStoreV2.LeafDescriptorIDs = []string{"x"}
		},
		"island":       func(op *Operation) { op.CollectionElementStoreV2.IslandV12 = true },
		"zero stride":  func(op *Operation) { op.CollectionElementStoreV2.Stride = 0 },
		"descriptor":   func(op *Operation) { op.CollectionElementStoreV2.DescriptorID = "release:x" },
		"non-slice":    func(op *Operation) { op.CollectionElementStoreV2.CollectionType = "Holder" },
		"leaves unset": func(op *Operation) { op.CollectionElementStoreV2.LeaflessV15 = false },
	} {
		op := leaflessStoreOpV15(t)
		fact := *op.CollectionElementStoreV2
		op.CollectionElementStoreV2 = &fact
		mutate(&op)
		if collectionElementStoreProofV2(Function{}, op) {
			t.Fatalf("%s: malformed leafless store was accepted", name)
		}
		err := verifyCollectionElementStoresV2(Function{Name: "step", Ops: []Operation{op}})
		if err == nil || !strings.Contains(err.Error(), "malformed collection element store") {
			t.Fatalf("%s: verifier error = %v", name, err)
		}
	}
}

func TestCollectionLeaflessStoreDataflowV15(t *testing.T) {
	op := leaflessStoreOpV15(t)
	binding := ReleaseBindingV1{
		ID: "binding:step:op2:output:0", ValueID: "alloc_intent:values",
		TypeName: "[]Holder", DescriptorID: op.CollectionElementStoreV2.DescriptorID,
	}
	if !releaseDataflowCollectionElementStoreV2(Function{}, binding, op) {
		t.Fatal("collection owner as the leafless store base was rejected")
	}
	other := binding
	other.TypeName = "[]Other"
	if releaseDataflowCollectionElementStoreV2(Function{}, other, op) {
		t.Fatal("another collection type was accepted")
	}
	index := op
	index.Inputs = []string{"values", "values"}
	if releaseDataflowCollectionElementStoreV2(Function{}, binding, index) {
		t.Fatal("the owner as the index was accepted")
	}
}

package model

// CollectionNestedElementV7 maps each physical owner leaf to the element
// records inside that leaf's backing allocation. A nil child is a flat owner.
// The checked type graph is finite. It is never a runtime pointer graph.
type CollectionNestedElementV7 struct {
	ElementType string
	Children    []*CollectionElementLayoutV1
}

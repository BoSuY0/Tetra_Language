package model

// CollectionOptionalElementLayoutV4 binds the stored optional tag to each
// owned payload's token and live flag. Filled distinguishes none from a hole.
type CollectionOptionalElementLayoutV4 struct {
	ElementType  string
	ValueBytes   uint32
	Stride       uint32
	TagOffset    uint32
	FilledOffset uint32
	Leaves       []CollectionOptionalLeafV4
}

type CollectionOptionalLeafV4 struct {
	Path, TypeName string
	ValueOffset    uint32
	TokenOffset    uint32
	LiveOffset     uint32
	TagOffset      uint32
	PresentValue   int32
}

package model

// Enum element records retain the source tag in slot zero. Filled separates
// an uninitialized slot from case zero. Each case names its active value slots.
type CollectionEnumElementV7 struct {
	ElementType                      string
	ValueBytes, FilledOffset, Stride uint32
	SingleCaseV12                    bool `json:",omitempty"`
	Cases                            []CollectionEnumCaseV7
	Leaves                           []CollectionEnumLeafV7
	ValuesV10                        []CollectionGuardedValueV10 `json:",omitempty"`
	TagsV10                          []CollectionGuardedTagV10   `json:",omitempty"`
}

type CollectionEnumCaseV7 struct {
	Ordinal      int32
	ValueOffsets []uint32
}

type CollectionEnumLeafV7 struct {
	Path, TypeName                       string
	Ordinal                              int32
	ValueOffset, TokenOffset, LiveOffset uint32
	GuardsV10                            []CollectionElementGuardV10 `json:",omitempty"`
}

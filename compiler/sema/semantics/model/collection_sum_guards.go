package model

// Guards are ordered from outer storage to inner storage. A later tag can be
// read only after every earlier guard succeeds.
type CollectionElementGuardV10 struct {
	Kind     string
	Offset   uint32
	Expected int32
}

type CollectionGuardedValueV10 struct {
	Offset uint32
	Guards []CollectionElementGuardV10
}

type CollectionGuardedTagV10 struct {
	Kind      string
	Offset    uint32
	CaseCount uint32
	Guards    []CollectionElementGuardV10
}

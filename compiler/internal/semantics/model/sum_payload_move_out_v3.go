package model

// OwnedSumPayloadArmV3 records exact scoped aliases proved by the checker.
// Paths use the release descriptor spelling, for example p.bytes.0 or o.value.
// Partial consumption applies only to this arm and never changes the AST.
type OwnedSumPayloadArmV3 struct {
	Scrutinee         string
	BinderLeaves      map[string]string
	PartiallyConsumed bool
	WholeRootClaim    bool
	ActiveLeafCount   int
}

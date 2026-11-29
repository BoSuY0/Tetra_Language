// Package tasksourceabi defines leaf-free Task source replay values.
package tasksourceabi

// TaskSourceEdgeV3 binds an external instruction to one closed target.
// Final placement and caller origin remain separate permit obligations.
type TaskSourceEdgeV3 struct {
	At             uint32
	Target         string
	ContractDigest [32]byte
	CallABIDigest  [32]byte
	CodeDigest     [32]byte
	ObjectDigest   [32]byte
}

// TaskSourceLocatorSiteV3 identifies an unrelocated constructor-owned Code
// LEA. Final-image code must bind it to the sealed startup locator page.
type TaskSourceLocatorSiteV3 struct {
	At           uint32
	Module       string
	ObjectDigest [32]byte
}

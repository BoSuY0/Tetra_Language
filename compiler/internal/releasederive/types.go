package releasederive

import "tetra_language/compiler/internal/releasecontract"

// NodeKind is an explicit semantic ownership classification. It is not
// inferred from a source type, pointer representation, or target ABI.
type NodeKind string

const (
	NodeNoCleanup       NodeKind = "no_cleanup"
	NodeBorrowed        NodeKind = "borrowed"
	NodeExternal        NodeKind = "external"
	NodeOwnedAllocation NodeKind = "owned_allocation"
	NodeOwnedIsland     NodeKind = "owned_island"
	NodeOwnedRuntime    NodeKind = "owned_runtime"
	NodeUnknown         NodeKind = "unknown"
	NodeTypeParam       NodeKind = "type_param"
	NodeStruct          NodeKind = "struct"
	NodeEnum            NodeKind = "enum"
	NodeOptional        NodeKind = "optional"
	NodeArray           NodeKind = "array"
)

// OwnershipTree is the target-neutral semantic input to descriptor
// derivation. ShapeKey must be a stable checked-layout identity supplied by
// semantics; it is never reconstructed from a pointer or source type name.
type OwnershipTree struct {
	Kind             NodeKind
	ShapeKey         string
	EarlyReleaseSafe bool
	RuntimeActionID  string
	TypeParamIndex   *int
	Guards           []releasecontract.ReleaseGuardV1
	Children         []OwnershipChild
	ArrayLength      uint32
}

// OwnershipChild retains declaration order. Derivation emits cleanup
// children in reverse declaration order.
type OwnershipChild struct {
	Path   string
	Tree   OwnershipTree
	Guards []releasecontract.ReleaseGuardV1
}

type ResultV1 struct {
	Root *releasecontract.ReleaseDescriptorRefV1
	Pool releasecontract.ReleaseDescriptorPoolV1
}

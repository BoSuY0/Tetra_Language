package runtimeabi

// The Linux scheduler gives a compiler-generated resume function one pointer
// to a compact task. The function returns Pending or Ready on the shared
// worker stack. No native stack address survives a Pending return.
const (
	ActorCompactFutureStartSymbol = "__tetra_actor_compact_future_start"
	CompactFutureStateOffset      = 40
	CompactFutureDataOffset       = 48
	CompactFuturePayloadWords     = 10
	CompactFuturePending          = 0
	CompactFutureReady            = 1
)

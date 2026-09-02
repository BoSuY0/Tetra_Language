package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

const AsyncFrameSchemaV1 = "tetra.async.frame.v1"

type AsyncSuspendRequestV1 struct {
	Owner                 MemoryDomainOwnerIdentityV1
	State                 uint32
	Locals                []byte
	LogicalCallABIDigest  string
	PhysicalCallABIDigest string
}

// AsyncResumeRequestV1 binds a stored frame to the exact code identity that
// will resume it. The expected digests come from the authenticated call site,
// not from mutable frame bytes.
type AsyncResumeRequestV1 struct {
	ExpectedOwner         MemoryDomainOwnerIdentityV1
	LogicalCallABIDigest  string
	PhysicalCallABIDigest string
}

// AsyncFrameV1 stores only non-forgeable owner identity and compiler state.
// A Memory domain handle and allocator authority are deliberately absent.
type AsyncFrameV1 struct {
	Schema                string
	Owner                 MemoryDomainOwnerIdentityV1
	State                 uint32
	Locals                []byte
	MemoryProviderDigest  [32]byte
	LogicalCallABIDigest  string
	PhysicalCallABIDigest string
	Seal                  [32]byte
}

func SuspendAsyncFrameV1(request AsyncSuspendRequestV1) (AsyncFrameV1, error) {
	if !validMemoryDomainOwnerIdentityV1(request.Owner) {
		return AsyncFrameV1{}, fmt.Errorf(
			"async suspend: invalid generation-checked owner identity",
		)
	}
	if request.State == 0 {
		return AsyncFrameV1{}, fmt.Errorf("async suspend: continuation state must be nonzero")
	}
	if !validAsyncCallABIDigestV1(request.LogicalCallABIDigest) ||
		!validAsyncCallABIDigestV1(request.PhysicalCallABIDigest) {
		return AsyncFrameV1{}, fmt.Errorf("async suspend: missing or malformed CallABI identity")
	}
	frame := AsyncFrameV1{
		Schema:                AsyncFrameSchemaV1,
		Owner:                 request.Owner,
		State:                 request.State,
		Locals:                append([]byte(nil), request.Locals...),
		MemoryProviderDigest:  MemoryRuntimeV2FullProviderDigest(),
		LogicalCallABIDigest:  request.LogicalCallABIDigest,
		PhysicalCallABIDigest: request.PhysicalCallABIDigest,
	}
	frame.Seal = sealAsyncFrameV1(frame)
	return frame, nil
}

func ResumeAsyncFrameV1(
	runtime *MemoryAllocatorV2,
	request AsyncResumeRequestV1,
	frame AsyncFrameV1,
	continuation func(MemoryDomainBindingV1) error,
) error {
	if runtime == nil || continuation == nil {
		return fmt.Errorf("async resume: missing runtime or continuation")
	}
	if frame.Schema != AsyncFrameSchemaV1 || frame.State == 0 ||
		!validMemoryDomainOwnerIdentityV1(request.ExpectedOwner) ||
		frame.Owner != request.ExpectedOwner {
		return fmt.Errorf("async resume: generation-checked execution owner mismatch")
	}
	if frame.MemoryProviderDigest != MemoryRuntimeV2FullProviderDigest() {
		return fmt.Errorf("async resume: Memory provider digest mismatch")
	}
	if !validAsyncCallABIDigestV1(request.LogicalCallABIDigest) ||
		!validAsyncCallABIDigestV1(request.PhysicalCallABIDigest) ||
		frame.LogicalCallABIDigest != request.LogicalCallABIDigest ||
		frame.PhysicalCallABIDigest != request.PhysicalCallABIDigest {
		return fmt.Errorf("async resume: stale or substituted CallABI identity")
	}
	if frame.Seal != sealAsyncFrameV1(frame) {
		return fmt.Errorf("async resume: frame seal mismatch")
	}
	binding, status := runtime.ResolveOwnerBindingV2(request.ExpectedOwner)
	if status != MemoryRuntimeV2StatusOK {
		return fmt.Errorf("async resume: owner binding reacquisition failed with status %d", status)
	}
	// No user continuation instruction runs before the exact binding is found.
	return continuation(binding)
}

func (runtime *MemoryAllocatorV2) ResolveOwnerBindingV2(
	owner MemoryDomainOwnerIdentityV1,
) (MemoryDomainBindingV1, MemoryRuntimeV2StatusCode) {
	if runtime == nil || !validMemoryDomainOwnerIdentityV1(owner) {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusInvalidArgument
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return MemoryDomainBindingV1{}, status
	}
	if runtime.typedOwnerDirectory == nil {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusNotInitialized
	}
	directoryOperation, status := runtime.typedOwnerDirectory.AcquireOperationV2()
	if status != MemoryRuntimeV2StatusOK {
		return MemoryDomainBindingV1{}, status
	}
	defer directoryOperation.ReleaseV2()
	if owner.Kind == MemoryDomainOwnerProcessV2 {
		if owner.Handle != 1 || owner.Generation != 1 {
			return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusStaleHandle
		}
		root := MemoryDomainBindingV1{
			DomainHandle:       MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: MemoryProcessRootAllocatorAuthorityV1,
		}
		domain, status := runtime.resolveActiveBindingLocked(root)
		if status != MemoryRuntimeV2StatusOK || domain.owner != owner ||
			domain.kind != MemoryDomainProcessV2 {
			if status != MemoryRuntimeV2StatusOK {
				return MemoryDomainBindingV1{}, status
			}
			return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusDomainMismatch
		}
		return root, MemoryRuntimeV2StatusOK
	}
	class, ok := memoryTypedOwnerClassForKind(owner.Kind)
	if !ok {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusInvalidArgument
	}
	arena, bound := runtime.ownerArenas[class]
	entry, entryOK := runtime.typedOwnerDirectory.EntrySnapshotV2(class)
	if !bound || !entryOK || entry.State != MemoryTypedOwnerDirectoryEntryActiveV2 ||
		entry.Descriptor.ArenaBase != arena.arenaBase ||
		entry.Descriptor.ArenaGeneration != arena.descriptor.ArenaGeneration {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusStaleHandle
	}
	snapshot, ok := arena.OwnerSnapshotV2(owner)
	if !ok || snapshot.Owner != owner || snapshot.State != MemoryTypedOwnerActiveV2 ||
		!memoryDomainBindingNonzero(snapshot.Binding) {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusStaleHandle
	}
	domain, status := runtime.resolveActiveBindingLocked(snapshot.Binding)
	if status != MemoryRuntimeV2StatusOK {
		return MemoryDomainBindingV1{}, status
	}
	if domain.owner != owner || !memoryDomainKindOwnerPairV2(domain.kind, owner.Kind) {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusDomainMismatch
	}
	return snapshot.Binding, MemoryRuntimeV2StatusOK
}

func validMemoryDomainOwnerIdentityV1(owner MemoryDomainOwnerIdentityV1) bool {
	if owner.Handle == 0 || owner.Generation == 0 {
		return false
	}
	switch owner.Kind {
	case MemoryDomainOwnerProcessV2,
		MemoryDomainOwnerTaskV2,
		MemoryDomainOwnerActorV2,
		MemoryDomainOwnerSurfaceRenderV2,
		MemoryDomainOwnerSurfaceTextV2:
		return true
	default:
		return false
	}
}

func validAsyncCallABIDigestV1(value string) bool {
	if !strings.HasPrefix(value, "sha256:") || len(value) != len("sha256:")+64 {
		return false
	}
	raw, err := hex.DecodeString(strings.TrimPrefix(value, "sha256:"))
	return err == nil && len(raw) == sha256.Size
}

func sealAsyncFrameV1(frame AsyncFrameV1) [32]byte {
	h := sha256.New()
	h.Write([]byte(AsyncFrameSchemaV1))
	var word [8]byte
	binary.LittleEndian.PutUint64(word[:], uint64(frame.Owner.Kind))
	h.Write(word[:])
	binary.LittleEndian.PutUint64(word[:], frame.Owner.Handle)
	h.Write(word[:])
	binary.LittleEndian.PutUint64(word[:], frame.Owner.Generation)
	h.Write(word[:])
	binary.LittleEndian.PutUint32(word[:4], frame.State)
	h.Write(word[:4])
	h.Write(frame.MemoryProviderDigest[:])
	writeAsyncFrameBytesV1(h, []byte(frame.LogicalCallABIDigest))
	writeAsyncFrameBytesV1(h, []byte(frame.PhysicalCallABIDigest))
	writeAsyncFrameBytesV1(h, frame.Locals)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

type asyncFrameHashWriterV1 interface {
	Write([]byte) (int, error)
}

func writeAsyncFrameBytesV1(h asyncFrameHashWriterV1, value []byte) {
	var length [8]byte
	binary.LittleEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = h.Write(length[:])
	_, _ = h.Write(value)
}

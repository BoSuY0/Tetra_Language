package surfaceplan

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/runtimeabi"
)

type SurfacePrivacyBindingV1 struct {
	SurfaceHandle      uint64
	SurfaceGeneration  uint64
	DescriptorHandle   uint64
	RegistryHandle     uint64
	RegistryGeneration uint64
	Ordinal            uint32
	DescriptorDigest   [32]byte
}

func (root *SurfaceMemoryDomainV1) BindSurfacePrivacyV1(
	surfaceHandle uint64,
	surfaceGeneration uint64,
	context callabi.PrivacyCallContextV1,
) error {
	if root == nil {
		return fmt.Errorf("SURFACEPRIVACY1001 missing Surface Runtime root")
	}
	if surfaceHandle == 0 || surfaceGeneration == 0 {
		return fmt.Errorf("SURFACEPRIVACY1002 invalid Surface identity")
	}
	if err := callabi.ValidatePrivacyCallContextV1(context); err != nil {
		return err
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	if root.state != SurfaceMemoryActiveV1 || !root.hostReady {
		return fmt.Errorf("SURFACEPRIVACY1003 Surface Runtime root is not ACTIVE")
	}
	entry, ok := root.registry.EntryV1(uint32(context.Ordinal))
	if !ok || context.RegistryHandle != SurfaceRegistryHandleV1 ||
		context.RegistryGeneration != root.rootGeneration ||
		context.DescriptorHandle != entry.DescriptorHandle ||
		digestFromPrivacyContextV1(context) != entry.DescriptorDigest {
		return fmt.Errorf("SURFACEPRIVACY1004 Surface privacy context substitution")
	}
	if root.surfacePrivacyBindings == nil {
		root.surfacePrivacyBindings = make(map[uint64]SurfacePrivacyBindingV1)
	}
	if _, exists := root.surfacePrivacyBindings[surfaceHandle]; exists {
		return fmt.Errorf("SURFACEPRIVACY1005 Surface identity is already bound")
	}
	root.surfacePrivacyBindings[surfaceHandle] = SurfacePrivacyBindingV1{
		SurfaceHandle:      surfaceHandle,
		SurfaceGeneration:  surfaceGeneration,
		DescriptorHandle:   entry.DescriptorHandle,
		RegistryHandle:     SurfaceRegistryHandleV1,
		RegistryGeneration: root.rootGeneration,
		Ordinal:            entry.Ordinal,
		DescriptorDigest:   entry.DescriptorDigest,
	}
	return nil
}

func (root *SurfaceMemoryDomainV1) UnbindSurfacePrivacyV1(
	surfaceHandle uint64,
	surfaceGeneration uint64,
) error {
	if root == nil {
		return fmt.Errorf("SURFACEPRIVACY1001 missing Surface Runtime root")
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	binding, ok := root.surfacePrivacyBindings[surfaceHandle]
	if !ok || binding.SurfaceGeneration != surfaceGeneration {
		return fmt.Errorf("SURFACEPRIVACY1006 stale Surface privacy binding")
	}
	delete(root.surfacePrivacyBindings, surfaceHandle)
	return nil
}

func (root *SurfaceMemoryDomainV1) ResolveSurfaceTextPrivacyV1(
	descriptorDigest [32]byte,
	surfaceHandle uint64,
	kind runtimeabi.SurfacePrivacyResolveKindV1,
) (runtimeabi.SurfacePrivacyResolverOutputV1, runtimeabi.SurfacePrivacyResolveStatusV1) {
	if root == nil || descriptorDigest == ([32]byte{}) {
		return runtimeabi.SurfacePrivacyResolverOutputV1{},
			runtimeabi.SurfacePrivacyResolveInvalidArgumentV1
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	if kind != runtimeabi.SurfacePrivacyResolveOpenV1 &&
		kind != runtimeabi.SurfacePrivacyResolveUseV1 &&
		kind != runtimeabi.SurfacePrivacyResolveCleanupV1 {
		return runtimeabi.SurfacePrivacyResolverOutputV1{},
			runtimeabi.SurfacePrivacyResolveInvalidArgumentV1
	}
	if kind == runtimeabi.SurfacePrivacyResolveCleanupV1 {
		if root.state != SurfaceMemoryActiveV1 && root.state != SurfaceMemoryClosingV1 {
			return runtimeabi.SurfacePrivacyResolverOutputV1{},
				runtimeabi.SurfacePrivacyResolveNotActiveV1
		}
	} else if root.state != SurfaceMemoryActiveV1 || !root.hostReady {
		return runtimeabi.SurfacePrivacyResolverOutputV1{},
			runtimeabi.SurfacePrivacyResolveNotActiveV1
	}
	if kind == runtimeabi.SurfacePrivacyResolveOpenV1 {
		if surfaceHandle == 0 {
			return runtimeabi.SurfacePrivacyResolverOutputV1{},
				runtimeabi.SurfacePrivacyResolveInvalidArgumentV1
		}
	} else if surfaceHandle != 0 {
		return runtimeabi.SurfacePrivacyResolverOutputV1{},
			runtimeabi.SurfacePrivacyResolveInvalidArgumentV1
	}
	entry, ok := root.registryEntryByDigestLockedV1(descriptorDigest)
	if !ok {
		return runtimeabi.SurfacePrivacyResolverOutputV1{},
			runtimeabi.SurfacePrivacyResolveDeniedV1
	}
	if kind == runtimeabi.SurfacePrivacyResolveOpenV1 {
		binding, exists := root.surfacePrivacyBindings[surfaceHandle]
		if !exists {
			return runtimeabi.SurfacePrivacyResolverOutputV1{},
				runtimeabi.SurfacePrivacyResolveStaleIdentityV1
		}
		if binding.SurfaceHandle != surfaceHandle ||
			binding.DescriptorHandle != entry.DescriptorHandle ||
			binding.RegistryHandle != SurfaceRegistryHandleV1 ||
			binding.RegistryGeneration != root.rootGeneration ||
			binding.Ordinal != entry.Ordinal ||
			binding.DescriptorDigest != entry.DescriptorDigest {
			return runtimeabi.SurfacePrivacyResolverOutputV1{},
				runtimeabi.SurfacePrivacyResolveDeniedV1
		}
	}
	row := root.owners[entry.Ordinal]
	state := SurfaceDomainOwnerStateV1(row.State)
	validState := state == SurfaceDomainOwnerActiveV1 ||
		kind == runtimeabi.SurfacePrivacyResolveCleanupV1 &&
			state == SurfaceDomainOwnerClosingV1
	if !validState || row.Ordinal != entry.Ordinal || row.Generation == 0 ||
		row.TextDomain == 0 || row.TextAuthority == 0 ||
		row.SurfaceRegistryHandle != SurfaceRegistryHandleV1 ||
		row.SurfaceRegistryGeneration != root.rootGeneration {
		return runtimeabi.SurfacePrivacyResolverOutputV1{},
			runtimeabi.SurfacePrivacyResolveCorruptV1
	}
	return runtimeabi.SurfacePrivacyResolverOutputV1{
		Version:            1,
		Bytes:              runtimeabi.SurfacePrivacyResolverOutputBytesV1,
		DescriptorHandle:   entry.DescriptorHandle,
		RegistryHandle:     SurfaceRegistryHandleV1,
		RegistryGeneration: root.rootGeneration,
		Ordinal:            entry.Ordinal,
		OwnerHandle:        uint64(entry.Ordinal) + 1,
		OwnerGeneration:    row.Generation,
		RootGeneration:     root.rootGeneration,
		TextDomain:         row.TextDomain,
		TextAuthority:      row.TextAuthority,
		DescriptorDigest:   entry.DescriptorDigest,
	}, runtimeabi.SurfacePrivacyResolveOKV1
}

func (root *SurfaceMemoryDomainV1) registryEntryByDigestLockedV1(
	digest [32]byte,
) (SurfacePrivacyRegistryEntryV1, bool) {
	for ordinal := uint32(0); ordinal < root.registry.EntryCountV1(); ordinal++ {
		entry, ok := root.registry.EntryV1(ordinal)
		if ok && entry.DescriptorDigest == digest {
			return entry, true
		}
	}
	return SurfacePrivacyRegistryEntryV1{}, false
}

func digestFromPrivacyContextV1(context callabi.PrivacyCallContextV1) [32]byte {
	var digest [32]byte
	for index, value := range context.DescriptorDigestQwords {
		binary.LittleEndian.PutUint64(digest[index*8:(index+1)*8], value)
	}
	return digest
}

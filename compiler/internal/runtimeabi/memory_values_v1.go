package runtimeabi

import (
	"fmt"
	"math"
)

// These are the frozen language-value layouts in memory_language_api_v1.md.
// They do not activate a provider, authenticate an identity, or implement
// source ownership. The successor provider and hidden call ABI remain separate.
const (
	MemoryValueAlignmentV1 = 8

	MemoryDomainBindingBytesV1           = 16
	MemoryDomainBindingDomainOffsetV1    = 0
	MemoryDomainBindingAuthorityOffsetV1 = 8
	MemoryRawAllocatorBytesV1            = MemoryDomainBindingBytesV1

	MemoryRawAllocationBytesV1           = 40
	MemoryRawAllocationPayloadOffsetV1   = 0
	MemoryRawAllocationTokenOffsetV1     = 8
	MemoryRawAllocationUsableOffsetV1    = 16
	MemoryRawAllocationDomainOffsetV1    = 24
	MemoryRawAllocationAuthorityOffsetV1 = 32

	MemoryRawLayoutBytesV1           = 16
	MemoryRawLayoutRequestedOffsetV1 = 0
	MemoryRawLayoutAlignmentOffsetV1 = 8
	MemoryRawLayoutReservedOffsetV1  = 12

	MemoryRawFreeResultBytesV1            = 48
	MemoryRawFreeResultTagOffsetV1        = 0
	MemoryRawFreeResultErrorOffsetV1      = 4
	MemoryRawFreeResultAllocationOffsetV1 = 8
)

// MemoryDomainBindingV1 keeps domain and authority identities separate.
// ValidateShape checks only the tuple. The runtime must independently validate
// both generations, issuer epoch, association, and ACTIVE lifecycle.
type MemoryDomainBindingV1 struct {
	DomainHandle       uint64
	AllocatorAuthority uint64
}

func (binding MemoryDomainBindingV1) IsEmpty() bool {
	return binding == (MemoryDomainBindingV1{})
}

func (binding MemoryDomainBindingV1) ValidateShape() error {
	if (binding.DomainHandle == 0) != (binding.AllocatorAuthority == 0) {
		return fmt.Errorf("memory v1: mixed-zero domain binding")
	}
	return nil
}

func (binding MemoryDomainBindingV1) ValidateLiveShape() error {
	if err := binding.ValidateShape(); err != nil {
		return err
	}
	if binding.IsEmpty() {
		return fmt.Errorf("memory v1: empty domain binding")
	}
	return nil
}

// MemoryRawAllocationV1 is the provider's complete five-qword output. These
// fields are compiler/runtime data; raw.Allocation exposes none to source.
// Shape validation cannot prove a live allocation or adopt a pointer as one.
type MemoryRawAllocationV1 struct {
	PayloadPtr         uint64
	AllocationToken    uint64
	UsableBytes        uint64
	DomainHandle       uint64
	AllocatorAuthority uint64
}

func (allocation MemoryRawAllocationV1) IsEmpty() bool {
	return allocation == (MemoryRawAllocationV1{})
}

func (allocation MemoryRawAllocationV1) ValidateShape() error {
	if allocation.IsEmpty() {
		return nil
	}
	if allocation.PayloadPtr == 0 || allocation.UsableBytes == 0 ||
		allocation.AllocationToken == 0 {
		return fmt.Errorf("memory v1: incomplete raw allocation")
	}
	// The provider validates both token halves against its issued metadata.
	// This value-layout check does not prescribe their initial counter values.
	binding := MemoryDomainBindingV1{
		DomainHandle:       allocation.DomainHandle,
		AllocatorAuthority: allocation.AllocatorAuthority,
	}
	return binding.ValidateLiveShape()
}

func (allocation MemoryRawAllocationV1) ValidateLiveShape() error {
	if err := allocation.ValidateShape(); err != nil {
		return err
	}
	if allocation.IsEmpty() {
		return fmt.Errorf("memory v1: empty raw allocation")
	}
	return nil
}

type MemoryRawLayoutV1 struct {
	RequestedBytes uint64
	Alignment      uint32
	ReservedZero   uint32
}

// NewMemoryRawLayoutV1 checks source Int widths before unsigned widening.
// Its int64 inputs permit callers to reject out-of-range constants without
// first truncating them to Int. Source Int is always signed i32.
func NewMemoryRawLayoutV1(bytes, alignment int64) (MemoryRawLayoutV1, error) {
	if bytes <= 0 || bytes > math.MaxInt32 || alignment <= 0 || alignment > 16 {
		return MemoryRawLayoutV1{}, fmt.Errorf("memory v1: invalid raw layout")
	}
	layout := MemoryRawLayoutV1{
		RequestedBytes: uint64(bytes),
		Alignment:      uint32(alignment),
	}
	if err := layout.Validate(); err != nil {
		return MemoryRawLayoutV1{}, err
	}
	return layout, nil
}

func (layout MemoryRawLayoutV1) Validate() error {
	if layout.RequestedBytes == 0 || layout.RequestedBytes > math.MaxInt32 ||
		layout.Alignment == 0 || layout.Alignment > 16 ||
		layout.Alignment&(layout.Alignment-1) != 0 || layout.ReservedZero != 0 {
		return fmt.Errorf("memory v1: invalid raw layout")
	}
	return nil
}

const (
	MemoryRawFreedV1            uint32 = 0
	MemoryRawRejectedV1         uint32 = 1
	MemoryRawFreeNoErrorV1      uint32 = 0
	MemoryRawCapabilityDeniedV1 uint32 = 1
)

// MemoryRawFreeResultV1 describes only the ABI tuple. A rejected result must
// retain the exact input owner; that equality and source move flow are separate
// checks at the call boundary. No operation here duplicates or frees an owner.
type MemoryRawFreeResultV1 struct {
	Tag        uint32
	Error      uint32
	Allocation MemoryRawAllocationV1
}

func (result MemoryRawFreeResultV1) ValidateShape() error {
	if result.Tag == MemoryRawFreedV1 && result.Error == MemoryRawFreeNoErrorV1 &&
		result.Allocation.IsEmpty() {
		return nil
	}
	if result.Tag == MemoryRawRejectedV1 && result.Error == MemoryRawCapabilityDeniedV1 {
		return result.Allocation.ValidateLiveShape()
	}
	return fmt.Errorf("memory v1: invalid raw free result")
}

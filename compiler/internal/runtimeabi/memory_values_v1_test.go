package runtimeabi

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"testing"
)

func memoryLiveAllocationShapeForTest() MemoryRawAllocationV1 {
	return MemoryRawAllocationV1{
		PayloadPtr:         0x123456789abcdef0,
		AllocationToken:    0xfedcba9887654321,
		UsableBytes:        0x123456780,
		DomainHandle:       0x1122334455667788,
		AllocatorAuthority: 0x9988776655443322,
	}
}

func TestMemoryValuesV1PhysicalLayouts(t *testing.T) {
	allocation := memoryLiveAllocationShapeForTest()
	binding := MemoryDomainBindingV1{
		DomainHandle: allocation.DomainHandle, AllocatorAuthority: allocation.AllocatorAuthority,
	}
	for _, test := range []struct {
		name   string
		value  any
		bytes  int
		qwords []uint64
	}{
		{"binding", binding, MemoryDomainBindingBytesV1, []uint64{
			0x1122334455667788, 0x9988776655443322,
		}},
		{"allocation", allocation, MemoryRawAllocationBytesV1, []uint64{
			0x123456789abcdef0, 0xfedcba9887654321, 0x123456780,
			0x1122334455667788, 0x9988776655443322,
		}},
		{"layout", MemoryRawLayoutV1{math.MaxInt32, 16, 0}, MemoryRawLayoutBytesV1,
			[]uint64{math.MaxInt32, 16}},
		{"freed", MemoryRawFreeResultV1{}, MemoryRawFreeResultBytesV1,
			[]uint64{0, 0, 0, 0, 0, 0}},
		{"rejected", MemoryRawFreeResultV1{1, 1, allocation}, MemoryRawFreeResultBytesV1,
			[]uint64{0x100000001, 0x123456789abcdef0, 0xfedcba9887654321,
				0x123456780, 0x1122334455667788, 0x9988776655443322}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var encoded bytes.Buffer
			if err := binary.Write(&encoded, binary.LittleEndian, test.value); err != nil {
				t.Fatal(err)
			}
			if encoded.Len() != test.bytes {
				t.Fatalf("size = %d, want %d", encoded.Len(), test.bytes)
			}
			for index, want := range test.qwords {
				got := binary.LittleEndian.Uint64(encoded.Bytes()[index*8:])
				if got != want {
					t.Fatalf("qword %d = %#x, want %#x", index, got, want)
				}
			}
		})
	}
	if MemoryValueAlignmentV1 != 8 || MemoryRawAllocatorBytesV1 != 16 {
		t.Fatal("frozen value alignment or raw.Allocator size changed")
	}
	for name, test := range map[string][2]int{
		"binding domain":       {MemoryDomainBindingDomainOffsetV1, 0},
		"binding authority":    {MemoryDomainBindingAuthorityOffsetV1, 8},
		"allocation payload":   {MemoryRawAllocationPayloadOffsetV1, 0},
		"allocation token":     {MemoryRawAllocationTokenOffsetV1, 8},
		"allocation usable":    {MemoryRawAllocationUsableOffsetV1, 16},
		"allocation domain":    {MemoryRawAllocationDomainOffsetV1, 24},
		"allocation authority": {MemoryRawAllocationAuthorityOffsetV1, 32},
		"layout requested":     {MemoryRawLayoutRequestedOffsetV1, 0},
		"layout alignment":     {MemoryRawLayoutAlignmentOffsetV1, 8},
		"layout reserved":      {MemoryRawLayoutReservedOffsetV1, 12},
		"free tag":             {MemoryRawFreeResultTagOffsetV1, 0},
		"free error":           {MemoryRawFreeResultErrorOffsetV1, 4},
		"free allocation":      {MemoryRawFreeResultAllocationOffsetV1, 8},
	} {
		if test[0] != test[1] {
			t.Errorf("%s offset = %d, want %d", name, test[0], test[1])
		}
	}
}

func TestMemoryDomainBindingV1Shape(t *testing.T) {
	for _, binding := range []MemoryDomainBindingV1{
		{}, {1, 2}, {math.MaxUint64, math.MaxUint64 - 1},
	} {
		if err := binding.ValidateShape(); err != nil {
			t.Fatal(err)
		}
		if (binding.ValidateLiveShape() == nil) == binding.IsEmpty() {
			t.Fatalf("live shape disagrees with empty state: %+v", binding)
		}
	}
	for _, binding := range []MemoryDomainBindingV1{{1, 0}, {0, 1}} {
		if binding.IsEmpty() || binding.ValidateShape() == nil ||
			binding.ValidateLiveShape() == nil {
			t.Fatalf("accepted mixed-zero binding: %+v", binding)
		}
	}
}

func TestMemoryRawAllocationV1Shape(t *testing.T) {
	empty := MemoryRawAllocationV1{}
	if !empty.IsEmpty() || empty.ValidateShape() != nil || empty.ValidateLiveShape() == nil {
		t.Fatal("empty allocation shape changed")
	}
	live := memoryLiveAllocationShapeForTest()
	if live.IsEmpty() || live.ValidateShape() != nil || live.ValidateLiveShape() != nil {
		t.Fatal("complete allocation shape rejected")
	}
	mutations := map[string]func(*MemoryRawAllocationV1){
		"pointer":   func(a *MemoryRawAllocationV1) { a.PayloadPtr = 0 },
		"token":     func(a *MemoryRawAllocationV1) { a.AllocationToken = 0 },
		"usable":    func(a *MemoryRawAllocationV1) { a.UsableBytes = 0 },
		"domain":    func(a *MemoryRawAllocationV1) { a.DomainHandle = 0 },
		"authority": func(a *MemoryRawAllocationV1) { a.AllocatorAuthority = 0 },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			allocation := live
			mutate(&allocation)
			if allocation.IsEmpty() || allocation.ValidateShape() == nil ||
				allocation.ValidateLiveShape() == nil {
				t.Fatal("accepted incomplete allocation")
			}
		})
	}
	// Counter-namespace rules belong to the successor provider contract. Pure
	// value validation must not infer an initial epoch/generation from v2.
	for _, token := range []uint64{1, 1 << 32, math.MaxUint64} {
		allocation := live
		allocation.AllocationToken = token
		if err := allocation.ValidateShape(); err != nil {
			t.Fatalf("shape check interpreted provider token %#x: %v", token, err)
		}
	}
}

func TestMemoryRawLayoutV1CheckedIntWidening(t *testing.T) {
	for _, size := range []int64{1, 17, math.MaxInt32} {
		for _, alignment := range []int64{1, 2, 4, 8, 16} {
			layout, err := NewMemoryRawLayoutV1(size, alignment)
			if err != nil || layout.Validate() != nil || layout.RequestedBytes != uint64(size) ||
				layout.Alignment != uint32(alignment) || layout.ReservedZero != 0 {
				t.Fatalf("layout(%d, %d) = %+v, %v", size, alignment, layout, err)
			}
		}
	}
	for _, args := range [][2]int64{
		{0, 1}, {-1, 1}, {math.MinInt32, 1}, {math.MinInt64, 1},
		{math.MaxInt32 + 1, 1}, {math.MaxUint32 + 1, 1}, {math.MaxInt64, 1},
		{1, 0}, {1, -1}, {1, 3}, {1, 5}, {1, 15}, {1, 17}, {1, 32},
		{1, math.MaxInt32 + 1}, {1, math.MaxUint32 + 1}, {1, math.MaxInt64},
	} {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			layout, err := NewMemoryRawLayoutV1(args[0], args[1])
			if err == nil || layout != (MemoryRawLayoutV1{}) {
				t.Fatalf("invalid input did not produce an empty failure: %+v, %v", layout, err)
			}
		})
	}
	for _, layout := range []MemoryRawLayoutV1{
		{}, {math.MaxInt32 + 1, 16, 0}, {math.MaxUint64, 16, 0},
		{1, 0, 0}, {1, 3, 0}, {1, 32, 0}, {1, math.MaxUint32, 0}, {1, 16, 1},
	} {
		if layout.Validate() == nil {
			t.Fatalf("accepted invalid widened layout: %+v", layout)
		}
	}
}

func TestMemoryRawFreeResultV1ClosedTuples(t *testing.T) {
	live := memoryLiveAllocationShapeForTest()
	for _, test := range []MemoryRawFreeResultV1{{}, {1, 1, live}} {
		if err := test.ValidateShape(); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []MemoryRawFreeResultV1{
		{0, 0, live}, {0, 1, MemoryRawAllocationV1{}}, {1, 0, live},
		{1, 1, MemoryRawAllocationV1{}}, {2, 1, live}, {1, 2, live},
	} {
		if test.ValidateShape() == nil {
			t.Fatalf("accepted corrupt free-result tuple: %+v", test)
		}
	}
}

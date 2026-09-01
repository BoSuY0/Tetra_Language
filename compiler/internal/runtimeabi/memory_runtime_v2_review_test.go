package runtimeabi

import (
	"math"
	"testing"
)

func TestMemoryRuntimeV2OwnerKindsAndUnlimitedBudgetAreStable(t *testing.T) {
	want := []MemoryDomainOwnerKindV2{
		MemoryDomainOwnerInvalidV2,
		MemoryDomainOwnerProcessV2,
		MemoryDomainOwnerTaskV2,
		MemoryDomainOwnerActorV2,
		MemoryDomainOwnerRequestV2,
		MemoryDomainOwnerIslandV2,
		MemoryDomainOwnerRuntimeV2,
		MemoryDomainOwnerSurfaceRenderV2,
		MemoryDomainOwnerSurfaceTextV2,
	}
	for value, kind := range want {
		if kind != MemoryDomainOwnerKindV2(value) {
			t.Fatalf("owner kind[%d] = %d", value, kind)
		}
	}
	if MemoryDomainUnlimitedBudgetV2 != math.MaxUint64 {
		t.Fatalf("unlimited budget = %#x", MemoryDomainUnlimitedBudgetV2)
	}
}

func TestMemoryRuntimeV2FullProviderSymbolUnionIsUnique(t *testing.T) {
	symbols := RequiredMemoryRuntimeV2FullProviderSymbols()
	if len(symbols) != len(RequiredMemoryBackendSymbols())+
		len(RequiredMemoryRuntimeV2Symbols()) {
		t.Fatalf("full provider symbol count = %d", len(symbols))
	}
	seen := make(map[string]int, len(symbols))
	for index, symbol := range symbols {
		if first, duplicate := seen[symbol]; duplicate {
			t.Fatalf("duplicate full-provider symbol %q at %d and %d",
				symbol, first, index)
		}
		seen[symbol] = index
	}
}

func TestWorkerSpanHeapV2AllClassTransitionsAreExact(t *testing.T) {
	classes := WorkerSpanHeapV2SizeClasses()
	for index, sizeClass := range classes {
		firstRequest := uint64(1)
		if index != 0 {
			firstRequest = classes[index-1] + 1
		}
		for _, requested := range []uint64{firstRequest, sizeClass} {
			class, status := MemoryAllocationClassForRequestV2(requested)
			if status != MemoryRuntimeV2StatusOK || class.ClassIndex != index ||
				class.UsableBytes != sizeClass {
				t.Fatalf("class transition request=%d got=%+v status=%d want index=%d",
					requested, class, status, index)
			}
			wantKind := MemoryAllocationClassSmallSpanV2
			wantSpan := WorkerSpanHeapV2SmallSpanBytes
			if sizeClass > WorkerSpanHeapV2SmallMaxBytes {
				wantKind = MemoryAllocationClassMediumSpanV2
				wantSpan = WorkerSpanHeapV2MediumSpanBytes
			}
			if class.Kind != wantKind || class.SpanBytes != wantSpan {
				t.Fatalf("class transition request=%d kind/span=%d/%d want=%d/%d",
					requested, class.Kind, class.SpanBytes, wantKind, wantSpan)
			}
		}
	}
	maxAligned := uint64(math.MaxInt64) - (WorkerSpanHeapV2Alignment - 1)
	class, status := MemoryAllocationClassForRequestV2(maxAligned)
	if status != MemoryRuntimeV2StatusOK ||
		class.Kind != MemoryAllocationClassDirectV2 ||
		class.UsableBytes != maxAligned {
		t.Fatalf("max aligned direct request = %+v,%d", class, status)
	}
	class, status = MemoryAllocationClassForRequestV2(maxAligned + 1)
	if status != MemoryRuntimeV2StatusSizeOverflow ||
		class.Kind != MemoryAllocationClassEmptyV2 {
		t.Fatalf("first overflowing request = %+v,%d", class, status)
	}
}

func TestMemoryRuntimeV2FatalPathUsesRawStderr(t *testing.T) {
	if MemoryRuntimeV2FatalRawWriteFD != 2 {
		t.Fatalf("fatal raw write fd = %d, want 2", MemoryRuntimeV2FatalRawWriteFD)
	}
}

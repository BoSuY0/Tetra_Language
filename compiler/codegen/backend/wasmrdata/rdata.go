// Package wasmrdata owns the target-independent semantic boundary between
// immutable WebAssembly application data and generated Tetra stores. Linear
// memory remains physically writable; backends must emit an explicit guard for
// every generated store whose address is not statically outside the interval.
package wasmrdata

import "fmt"

type IntervalV1 struct {
	Offset uint32
	Bytes  uint32
}

type StoreIntervalV1 struct {
	Offset uint32
	Bytes  uint32
}

// PublishBeforeInstance copies bytes into loader-owned storage. WebAssembly
// active data segments consume this copy during instantiation, before the
// instance and its exported memory can be published to a caller.
func PublishBeforeInstance(source []byte) []byte {
	return append([]byte(nil), source...)
}

func ValidateGeneratedStoresV1(
	rdata IntervalV1,
	stores []StoreIntervalV1,
) error {
	rdataEnd, err := intervalEndV1(rdata.Offset, rdata.Bytes)
	if err != nil {
		return fmt.Errorf("wasm immutable RData interval overflows address space")
	}
	for i, store := range stores {
		if store.Bytes == 0 {
			return fmt.Errorf("generated Wasm store %d has zero width", i)
		}
		storeEnd, storeErr := intervalEndV1(store.Offset, store.Bytes)
		if storeErr != nil {
			return fmt.Errorf("generated Wasm store %d overflows address space", i)
		}
		if uint64(store.Offset) < rdataEnd && storeEnd > uint64(rdata.Offset) {
			return fmt.Errorf("generated Wasm store %d targets immutable RData", i)
		}
	}
	return nil
}

// GuardBoundsV1 returns the unsigned address bounds that a backend must reject
// for a fixed-width store. An address in [lower, end) would cause at least one
// written byte to overlap RData. The bool is false for an empty interval.
func GuardBoundsV1(
	rdata IntervalV1,
	storeBytes uint32,
) (lower uint32, end uint32, active bool, err error) {
	if storeBytes == 0 {
		return 0, 0, false, fmt.Errorf("generated Wasm store has zero width")
	}
	rdataEnd, endErr := intervalEndV1(rdata.Offset, rdata.Bytes)
	if endErr != nil {
		return 0, 0, false, fmt.Errorf("wasm immutable RData interval overflows address space")
	}
	if rdata.Bytes == 0 {
		return 0, 0, false, nil
	}
	if storeBytes-1 > rdata.Offset {
		return 0, 0, false, fmt.Errorf("generated Wasm store guard underflows address space")
	}
	return rdata.Offset - (storeBytes - 1), uint32(rdataEnd), true, nil
}

func intervalEndV1(offset uint32, size uint32) (uint64, error) {
	end := uint64(offset) + uint64(size)
	if end > uint64(^uint32(0))+1 {
		return 0, fmt.Errorf("interval overflows address space")
	}
	return end, nil
}

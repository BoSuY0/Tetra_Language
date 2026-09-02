package buildwasm

import "tetra_language/compiler/internal/backend/wasmrdata"

// WasmStoreIntervalV1 is one statically known generated Tetra store. Host
// loader initialization is deliberately outside this set and may copy RData
// only before publication.
type WasmStoreIntervalV1 = wasmrdata.StoreIntervalV1

func PublishImmutableRDataV1(source []byte) []byte {
	return wasmrdata.PublishBeforeInstance(source)
}

func ValidateGeneratedWasmStoresV1(
	rdataOffset uint32,
	rdataBytes uint32,
	stores []WasmStoreIntervalV1,
) error {
	return wasmrdata.ValidateGeneratedStoresV1(
		wasmrdata.IntervalV1{Offset: rdataOffset, Bytes: rdataBytes},
		stores,
	)
}

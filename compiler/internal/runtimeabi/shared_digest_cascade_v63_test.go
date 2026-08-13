package runtimeabi

import (
	"encoding/hex"
	"testing"
)

func TestSharedDigestCascadeV63RuntimeConstantsAreAtomic(t *testing.T) {
	want := map[string][2]string{
		"typed owner external layout": {MemoryTypedOwnerExternalLayoutDigestV1Hex, "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8"},
		"process root":                {MemoryRuntimeProcessRootLayoutDigestHex, "e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260"},
		"worker maintenance":          {MemoryRuntimeWorkerMaintenanceContractDigestV1Hex, "13ea3bb87b0e0c2009a2adccd1527b2b8f3745891efc096673548b5c5df931f4"},
		"typed owner bind":            {MemoryRuntimeTypedOwnerBindContractDigestV1Hex, "4c22118a369662423e855d40eb52dd3d493b7325a65f47e28f8de09d58f00415"},
		"maintenance provider":        {MemoryRuntimeMaintenanceProviderDigestV1Hex, "b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39"},
		"kernel layout":               {ExecutionKernelLayoutSHA256V1, "6353d7d351ad72e2d3c3311867f9fa66576feb880d777c402aa116b155a91aa2"},
		"kernel combined":             {ExecutionKernelCombinedSHA256V1, "605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa"},
		"runtime handle 1":            {MemoryRuntimeKernelOwnerContractDigestV1Hex, "605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa"},
		"runtime handle 2":            {MemoryRuntimeSurfaceOwnerContractDigestV1Hex, "5fc432fe6125a0068cf51f89c11c95f18f6c4dbf462e963bc37eb6b0db6ad1ad"},
		"runtime handle 3":            {MemoryRuntimeActorOwnerContractDigestV1Hex, "a49a971e815989f9881f573f6c41d3535bef8ce230cf0a50ce207c51d034ee06"},
		"runtime handle 4":            {MemoryRuntimeActorNetworkOwnerContractDigestV1Hex, "5d8e286ed8f554087e17df0961d736543e05126dda8d370e480b876bb00c7e0f"},
		"runtime handle 5":            {MemoryRuntimeSupervisorOwnerContractDigestV1Hex, "b09a3bf59ada83c5637203ffdf2ce57c7a6a7e95720850d156d4269d7541e136"},
	}
	for name, pair := range want {
		if pair[0] != pair[1] {
			t.Errorf("%s digest = %s, want V63 %s", name, pair[0], pair[1])
		}
	}
	contracts := MemoryRuntimeMaintenanceSymbolContractsV1()
	if len(contracts) != 2 {
		t.Fatalf("maintenance symbol count = %d, want 2", len(contracts))
	}
	for index, constant := range []string{
		MemoryRuntimeWorkerMaintenanceContractDigestV1Hex,
		MemoryRuntimeTypedOwnerBindContractDigestV1Hex,
	} {
		if got := hex.EncodeToString(contracts[index].Digest[:]); got != constant {
			t.Errorf("maintenance symbol %d digest = %s, want %s", index, got, constant)
		}
	}
	provider := MemoryRuntimeMaintenanceProviderDigestV1()
	if got := hex.EncodeToString(provider[:]); got != MemoryRuntimeMaintenanceProviderDigestV1Hex {
		t.Errorf("maintenance provider digest = %s, want %s", got, MemoryRuntimeMaintenanceProviderDigestV1Hex)
	}
}

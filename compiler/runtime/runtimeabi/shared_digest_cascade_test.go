package runtimeabi

import (
	"encoding/hex"
	"testing"
)

func TestRawBoundsSuccessorRuntimeConstantsAreAtomic(t *testing.T) {
	want := map[string][2]string{
		"typed owner external layout": {
			MemoryTypedOwnerExternalLayoutDigestV1Hex,
			"2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		},
		"process root": {
			MemoryRuntimeProcessRootLayoutDigestHex,
			// Successor process root v2 (16384 bytes) replaced the pre-successor layout.
			"c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33",
		},
		"worker maintenance": {
			MemoryRuntimeWorkerMaintenanceContractDigestV1Hex,
			"13ea3bb87b0e0c2009a2adccd1527b2b8f3745891efc096673548b5c5df931f4",
		},
		"typed owner bind": {
			MemoryRuntimeTypedOwnerBindContractDigestV1Hex,
			"4c22118a369662423e855d40eb52dd3d493b7325a65f47e28f8de09d58f00415",
		},
		"maintenance provider": {
			MemoryRuntimeMaintenanceProviderDigestV1Hex,
			"b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39",
		},
		"kernel layout": {
			ExecutionKernelLayoutSHA256V1,
			"6353d7d351ad72e2d3c3311867f9fa66576feb880d777c402aa116b155a91aa2",
		},
		"kernel combined": {
			ExecutionKernelCombinedSHA256V1,
			"605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
		},
		"runtime handle 1": {
			MemoryRuntimeKernelOwnerContractDigestV1Hex,
			"605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
		},
		"runtime handle 2": {
			MemoryRuntimeSurfaceOwnerContractDigestV1Hex,
			"5fc432fe6125a0068cf51f89c11c95f18f6c4dbf462e963bc37eb6b0db6ad1ad",
		},
		"runtime handle 3": {
			MemoryRuntimeActorOwnerContractDigestV1Hex,
			"38ea284a797e1d724fdf0979aeef7248d69eee5df0d8c2b1a7c5de5a88b93510",
		},
		"runtime handle 4": {
			MemoryRuntimeActorNetworkOwnerContractDigestV1Hex,
			"3a7ea397d275e438246d26bcae7a5708971213bf97334b80c478ccc8a53b921b",
		},
		"runtime handle 5": {
			MemoryRuntimeSupervisorOwnerContractDigestV1Hex,
			"9dccbce10806628db20111380ab7e425e67cdfa80c9df67c9b357195cbafbe06",
		},
	}
	for name, pair := range want {
		if pair[0] != pair[1] {
			t.Errorf("%s digest = %s, want raw-bounds successor %s", name, pair[0], pair[1])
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
		t.Errorf(
			"maintenance provider digest = %s, want %s",
			got,
			MemoryRuntimeMaintenanceProviderDigestV1Hex,
		)
	}
}

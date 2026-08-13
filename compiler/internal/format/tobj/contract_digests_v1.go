package tobj

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const (
	ObjectContractRegistrySchemaDigestV1   = "c846939b1700003f0730eeb9baf1a4db15ebaefa5050eaba4da3519523a26997"
	StaleObjectRebuildRequiredDiagnosticV1 = "TOBJ v8 object contract table required; rebuild object"
	ObjectContractUnionSymbolV1            = "__tetra_object_contract_digest_table_v1"
)

var lifecycleReservedSymbolsV1 = map[string]struct{}{
	"__tetra_memrt_lifecycle_profile_v1":      {},
	"__tetra_memrt_teardown_configuration_v3": {},
	"__tetra_memrt_lifecycle_authority_v1":    {},
	"__tetra_memrt_lifecycle_mutable_v2":      {},
	"__tetra_memrt_lifecycle_evidence_v1":     {},
	"__tetra_memrt_teardown_plan_v5":          {},
	"__tetra_memrt_freeze_teardown_plan_v5":   {},
	"__tetra_memrt_lifecycle_storage_v1":      {},
}

func ObjectContractKindSymbolV1(kind ObjectContractKindV1) string {
	return fmt.Sprintf("__tetra_object_contract_digest_v1_k%02d", kind)
}

func ParseObjectContractKindSymbolV1(name string) (ObjectContractKindV1, bool) {
	const prefix = "__tetra_object_contract_digest_v1_k"
	if !strings.HasPrefix(name, prefix) || len(name) != len(prefix)+2 {
		return 0, false
	}
	value, err := strconv.Atoi(name[len(prefix):])
	if err != nil || value < 1 || value > 32 {
		return 0, false
	}
	return ObjectContractKindV1(value), true
}

func IsLifecycleReservedSymbolV1(name string) bool {
	_, ok := lifecycleReservedSymbolsV1[name]
	return ok
}

var scalarPhysicalDigestByTargetV1 = map[string]string{
	"linux-x64":   "8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521",
	"windows-x64": "4cd25f614a87e8cd39ff1af3058a6ed4c0a9a96f5c07b6f76b16609a051aa1cf",
	"macos-x64":   "94649934257980b69c4ea970fe07c6dba509fb5651544e370b2a890fcf5983f0",
	"linux-x32":   "ca01d3c0d1e3efbd674a920d9cd5472f840e00d6b3267d62a794ed14c9696eec",
	"linux-x86":   "ef85fadedcd0af1d2c3be96f218acacb271e726dcbc843819f37ca2494485762",
	"wasm32-wasi": "0c29ad8338f251903c975f4310497e6aa4611470fe6586b6429a20e1fe581694",
	"wasm32-web":  "59ba6ba955a3edf8d8f20247216b818c5c6eabd32299f3e478e54f6b4274a417",
}

var objectContractDigestHexV1 = map[ObjectContractKindV1]string{
	ObjectContractScalarSourceV1:                 "c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e",
	ObjectContractTaskResultHeaderV1:             "591668f1d210e217c10f75cf769453a8b49746b8eceb10d17fc1d10831dcd4aa",
	ObjectContractMemorySourceV1:                 "adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b3634",
	ObjectContractMemoryPhysicalV1:               "ff8383db607e7469528706d73eff60f491ed13ad5f8a55cae3f9cdbb10ecb867",
	ObjectContractMemoryCallABIV1:                "b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e",
	ObjectContractMemoryFullProviderV1:           "7388830e6fa9f9604bf27fcd935db87bb25f2e93cbc1f536717709b7d8a05c61",
	ObjectContractMemoryDomainBindingV1:          "6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df",
	ObjectContractMemoryDomainOwnerV1:            "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
	ObjectContractMemoryAllocatorAuthorityV1:     "c0f3f64bee3187b08918adfec21ffc12f3c069e8dbfcb96850a06fff6f53b273",
	ObjectContractMemoryProcessRootV1:            "e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260",
	ObjectContractMemoryTypedOwnerDirectoryV1:    "91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0",
	ObjectContractActorTaskCompositeLayoutV1:     "ff1955e100fcdfecafe53c6154d6aa0cddadf400c2cc32ab6056c5d2beea4927",
	ObjectContractRequestOwnerLayoutV1:           "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
	ObjectContractIslandOwnerLayoutV1:            "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
	ObjectContractRuntimeOwnerLayoutV1:           "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
	ObjectContractSurfaceOwnerLayoutV1:           "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
	ObjectContractMemrtKernelExtensionProviderV1: "b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39",
	ObjectContractMemrtTypedOwnerBindPhysicalV1:  "ee98f479344bd81bc262eb922dd7354928886ce7d8455b467988d2dcc7e4b2d7",
	ObjectContractRegistrySchemaV1:               ObjectContractRegistrySchemaDigestV1,
	ObjectContractScalarTrapABIV1:                "4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727",
	ObjectContractKernelCombinedV1:               "605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
	ObjectContractSurfaceExecutionV1:             "5fc432fe6125a0068cf51f89c11c95f18f6c4dbf462e963bc37eb6b0db6ad1ad",
	ObjectContractActorDistributionV1:            "5d8e286ed8f554087e17df0961d736543e05126dda8d370e480b876bb00c7e0f",
	ObjectContractSupervisorFactoryV1:            "b09a3bf59ada83c5637203ffdf2ce57c7a6a7e95720850d156d4269d7541e136",
	ObjectContractActorStructuredScopeV1:         "09bf882f9b35f6001fa138e33b21ab9754c8fd8f11ce827e20e6d47ade253736",
	ObjectContractIslandLayoutV1:                 "aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993",
	ObjectContractIslandBackingProviderV1:        "560b491822f05ba21e95e2b4b3d142c78ebb3f3002a9afce23a6c9522e325641",
	ObjectContractIslandBackingOpenPhysicalV1:    "e7ec2eff0b026dd4d81875eac09aab6d8eaa255c4317735bff545f34bce1b273",
	ObjectContractIslandBackingClosePhysicalV1:   "7820822f8fc8a9478617b625b6b292ff94d96d47e839d449c1b51db089c7ee66",
	ObjectContractActorEntryABIV1:                "e54f5bbbe295b85a038be1785324a869b55d45b3141c6ceae9d675e85034c95e",
	ObjectContractActorRuntimeIntegratedV1:       "a49a971e815989f9881f573f6c41d3535bef8ce230cf0a50ce207c51d034ee06",
}

func objectContractDigestV1(target string, kind ObjectContractKindV1) ([32]byte, error) {
	hexDigest := ""
	if kind == ObjectContractScalarPhysicalV1 {
		hexDigest = scalarPhysicalDigestByTargetV1[target]
		if hexDigest == "" {
			return [32]byte{}, fmt.Errorf("object requirements v1: unsupported target %q", target)
		}
	} else {
		hexDigest = objectContractDigestHexV1[kind]
	}
	if hexDigest == "" {
		return [32]byte{}, fmt.Errorf("object requirements v1: unknown contract kind %d", kind)
	}
	raw, err := hex.DecodeString(hexDigest)
	if err != nil || len(raw) != 32 {
		return [32]byte{}, fmt.Errorf("object requirements v1: invalid digest authority for kind %d", kind)
	}
	var digest [32]byte
	copy(digest[:], raw)
	return digest, nil
}

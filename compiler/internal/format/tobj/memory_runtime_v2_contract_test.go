package tobj

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestMemoryRuntimeV2ObjectRowsUseCurrentMemrtDigests(t *testing.T) {
	profile, err := NewObjectRequirementProfileV1(
		"linux-x64",
		ObjectRequirementUsesMemoryV1,
	)
	if err != nil {
		t.Fatalf("NewObjectRequirementProfileV1: %v", err)
	}
	want := map[ObjectContractKindV1]string{
		ObjectContractMemoryFullProviderV1:        "7388830e6fa9f9604bf27fcd935db87bb25f2e93cbc1f536717709b7d8a05c61",
		ObjectContractMemoryDomainBindingV1:       "6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df",
		ObjectContractMemoryDomainOwnerV1:         "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		ObjectContractMemoryAllocatorAuthorityV1:  "c0f3f64bee3187b08918adfec21ffc12f3c069e8dbfcb96850a06fff6f53b273",
		ObjectContractMemoryProcessRootV1:         "e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260",
		ObjectContractMemoryTypedOwnerDirectoryV1: "91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0",
	}
	for kind, digest := range want {
		found := false
		for _, row := range profile.Rows {
			if row.Kind != kind {
				continue
			}
			found = true
			if got := hex.EncodeToString(row.Digest[:]); got != digest {
				t.Fatalf("object row kind %d digest = %s, want %s", kind, got, digest)
			}
		}
		if !found {
			t.Fatalf("object profile omitted memrt kind %d", kind)
		}
	}
}

func TestStaleMemrtObjectDigestRejectsBeforeSelection(t *testing.T) {
	profile, err := NewObjectRequirementProfileV1(
		"linux-x64",
		ObjectRequirementUsesMemoryV1,
	)
	if err != nil {
		t.Fatalf("NewObjectRequirementProfileV1: %v", err)
	}
	for index := range profile.Rows {
		if profile.Rows[index].Kind == ObjectContractMemoryFullProviderV1 {
			old, decodeErr := hex.DecodeString(
				"12ce4a16fba04c57d037180fd62ed9d9ece88d1762c900bfac30149c0113aa10",
			)
			if decodeErr != nil {
				t.Fatalf("decode stale digest: %v", decodeErr)
			}
			copy(profile.Rows[index].Digest[:], old)
			break
		}
	}
	if err := ValidateObjectRequirementProfileV1(profile); err == nil ||
		!strings.Contains(err.Error(), "digest-row identity") {
		t.Fatalf("stale memrt provider digest error = %v", err)
	}
}

func TestIslandObjectRowsUseFrozenOwnerAndTD004IBackingDigests(t *testing.T) {
	profile, err := NewObjectRequirementProfileV1(
		"linux-x64",
		ObjectRequirementIslandBackingV1,
	)
	if err != nil {
		t.Fatalf("NewObjectRequirementProfileV1: %v", err)
	}
	want := map[ObjectContractKindV1]string{
		ObjectContractIslandOwnerLayoutV1:          "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		ObjectContractIslandLayoutV1:               "aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993",
		ObjectContractIslandBackingProviderV1:      "560b491822f05ba21e95e2b4b3d142c78ebb3f3002a9afce23a6c9522e325641",
		ObjectContractIslandBackingOpenPhysicalV1:  "e7ec2eff0b026dd4d81875eac09aab6d8eaa255c4317735bff545f34bce1b273",
		ObjectContractIslandBackingClosePhysicalV1: "7820822f8fc8a9478617b625b6b292ff94d96d47e839d449c1b51db089c7ee66",
	}
	for kind, digest := range want {
		found := false
		for _, row := range profile.Rows {
			if row.Kind != kind {
				continue
			}
			found = true
			if got := hex.EncodeToString(row.Digest[:]); got != digest {
				t.Fatalf("Island object row kind %d digest = %s, want %s", kind, got, digest)
			}
		}
		if !found {
			t.Fatalf("Island object profile omitted kind %d", kind)
		}
	}
}

func TestV8TOBJv8ObjectContractRawBoundsSuccessorRejectsEveryPredecessor(t *testing.T) {
	want := map[ObjectContractKindV1]string{
		ObjectContractMemoryCallABIV1: "a3528d2dd68563f9976dc4e3c297a1f" +
			"da5a92e360363bf220c5e1ba337877064",
		ObjectContractMemoryDomainOwnerV1:            "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		ObjectContractMemoryProcessRootV1:            "e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260",
		ObjectContractRequestOwnerLayoutV1:           "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		ObjectContractIslandOwnerLayoutV1:            "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		ObjectContractRuntimeOwnerLayoutV1:           "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		ObjectContractSurfaceOwnerLayoutV1:           "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		ObjectContractMemrtKernelExtensionProviderV1: "b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39",
		ObjectContractKernelCombinedV1:               "605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
		ObjectContractSurfaceExecutionV1: "5fc432fe6125a0068cf51f89c11c95f1" +
			"8f6c4dbf462e963bc37eb6b0db6ad1ad",
		ObjectContractActorDistributionV1: "3a7ea397d275e438246d26bcae7a5708" +
			"971213bf97334b80c478ccc8a53b921b",
		ObjectContractSupervisorFactoryV1: "9dccbce10806628db20111380ab7e425e" +
			"67cdfa80c9df67c9b357195cbafbe06",
		ObjectContractActorStructuredScopeV1: "202fe4dbeafe1daa895b06502d604616" +
			"73892ed1df6229a06533e330dbd5eb89",
		ObjectContractActorEntryABIV1: "6fd4c6b2483d0f02353291bdf6b1b8a7" +
			"795224cafac97590a417fbebcc6416b4",
		ObjectContractActorRuntimeIntegratedV1: "38ea284a797e1d724fdf0979aeef7248" +
			"d69eee5df0d8c2b1a7c5de5a88b93510",
	}
	predecessor := map[ObjectContractKindV1]string{
		ObjectContractMemoryCallABIV1: "b20981d996e1cae64c91e0fdb9a17f7" +
			"aadcb07addae7e01eccc4990eaee9075e",
		ObjectContractMemoryDomainOwnerV1: "c5551d50ec52a00dc65061a69325e450" +
			"d9b17918bd66bd817996b3818919396d",
		ObjectContractMemoryProcessRootV1: "c0af2b45eb58f91707dfda21e31ccaa0" +
			"f128fad658b0a2e3e3b585d0dfb6aa33",
		ObjectContractRequestOwnerLayoutV1: "c5551d50ec52a00dc65061a69325e450" +
			"d9b17918bd66bd817996b3818919396d",
		ObjectContractIslandOwnerLayoutV1: "c5551d50ec52a00dc65061a69325e450" +
			"d9b17918bd66bd817996b3818919396d",
		ObjectContractRuntimeOwnerLayoutV1: "c5551d50ec52a00dc65061a69325e450" +
			"d9b17918bd66bd817996b3818919396d",
		ObjectContractSurfaceOwnerLayoutV1: "c5551d50ec52a00dc65061a69325e450" +
			"d9b17918bd66bd817996b3818919396d",
		ObjectContractMemrtKernelExtensionProviderV1: "b2b37268d87a8bc0f9af0cf1624420a" +
			"40edca650b3b8038e45f7f4ec38b590d9",
		ObjectContractKernelCombinedV1: "377b5544bbb6d24e6ff783af57a438a0" +
			"f72bd1795239c4cffea7d0d2bb5f03af",
		ObjectContractSurfaceExecutionV1: "58ec85cdab3a7c347fc25de04c6ccfba" +
			"f12eed085e6a15bf0e74e2f2bccab3a2",
		ObjectContractActorDistributionV1: "5d8e286ed8f554087e17df0961d73654" +
			"3e05126dda8d370e480b876bb00c7e0f",
		ObjectContractSupervisorFactoryV1: "b09a3bf59ada83c5637203ffdf2ce57c" +
			"7a6a7e95720850d156d4269d7541e136",
		ObjectContractActorStructuredScopeV1: "09bf882f9b35f6001fa138e33b21ab97" +
			"54c8fd8f11ce827e20e6d47ade253736",
		ObjectContractActorEntryABIV1: "e54f5bbbe295b85a038be1785324a869" +
			"b55d45b3141c6ceae9d675e85034c95e",
		ObjectContractActorRuntimeIntegratedV1: "a49a971e815989f9881f573f6c41d353" +
			"5bef8ce230cf0a50ce207c51d034ee06",
	}
	requirements := ObjectRequirementOwnerRequestV1 |
		ObjectRequirementIslandBackingV1 |
		ObjectRequirementOwnerSurfaceRenderV1 |
		ObjectRequirementRuntimeHandle4V1 |
		ObjectRequirementActorRuntimeIntegratedV1
	profile, err := NewObjectRequirementProfileV1("linux-x64", requirements)
	if err != nil {
		t.Fatalf("NewObjectRequirementProfileV1: %v", err)
	}
	for kind, wantHex := range want {
		index := -1
		for candidate := range profile.Rows {
			if profile.Rows[candidate].Kind == kind {
				index = candidate
				break
			}
		}
		if index < 0 {
			t.Fatalf("active cascade omitted kind %d", kind)
		}
		if got := hex.EncodeToString(profile.Rows[index].Digest[:]); got != wantHex {
			t.Fatalf("kind %d digest = %s, want raw-bounds successor %s", kind, got, wantHex)
		}
		stale := CloneObjectRequirementProfileV1(profile)
		old, decodeErr := hex.DecodeString(predecessor[kind])
		if decodeErr != nil {
			t.Fatalf("decode predecessor kind %d: %v", kind, decodeErr)
		}
		copy(stale.Rows[index].Digest[:], old)
		if err := ValidateObjectRequirementProfileV1(stale); err == nil ||
			!strings.Contains(err.Error(), "digest-row identity") {
			t.Fatalf("kind %d predecessor error = %v", kind, err)
		}
	}
}

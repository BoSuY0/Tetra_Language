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
		ObjectContractMemoryDomainOwnerV1:         "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
		ObjectContractMemoryAllocatorAuthorityV1:  "c0f3f64bee3187b08918adfec21ffc12f3c069e8dbfcb96850a06fff6f53b273",
		ObjectContractMemoryProcessRootV1:         "c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33",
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
		ObjectContractIslandOwnerLayoutV1:          "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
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

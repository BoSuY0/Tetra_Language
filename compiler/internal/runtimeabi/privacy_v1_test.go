package runtimeabi

import (
	"encoding/hex"
	"testing"
)

func TestPrivacyBrokerV1ExactSlotSignatures(t *testing.T) {
	tests := []struct {
		name   string
		params int
		result int
	}{
		{name: PrivacyTokenCurrentSymbolV1, params: 0, result: PrivacyConsentTokenSlotsV1},
		{name: PrivacyTokenConsumeSymbolV1, params: PrivacyConsentTokenSlotsV1, result: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sig, ok := PrivacyBrokerSignatureV1(test.name)
			if !ok {
				t.Fatalf("PrivacyBrokerSignatureV1(%q) missing", test.name)
			}
			if sig.ParamSlots != test.params || sig.ReturnSlots != test.result {
				t.Fatalf(
					"PrivacyBrokerSignatureV1(%q) = (%d,%d), want (%d,%d)",
					test.name,
					sig.ParamSlots,
					sig.ReturnSlots,
					test.params,
					test.result,
				)
			}
		})
	}
	if _, ok := PrivacyBrokerSignatureV1("__tetra_privacy_unknown_v1"); ok {
		t.Fatal("unknown privacy broker symbol has a signature")
	}
}

func TestPrivacyBrokerV1BindsExactRegistryDigests(t *testing.T) {
	bindings := RequiredPrivacyBrokerRegistryBindingsV1()
	if len(bindings) != 2 {
		t.Fatalf("registry bindings = %d, want 2", len(bindings))
	}
	want := []struct {
		symbol string
		hex    string
	}{
		{PrivacyPurposeRegistryDigestSymbolV1, PrivacyPurposeRegistrySHA256V1},
		{PrivacySinkPolicyDigestSymbolV1, PrivacySinkPolicySHA256V1},
	}
	for index, binding := range bindings {
		if binding.Symbol != want[index].symbol ||
			hex.EncodeToString(binding.Digest[:]) != want[index].hex {
			t.Fatalf("registry binding[%d] = %#v", index, binding)
		}
	}

	bindings[0].Digest[0] ^= 1
	if fresh := RequiredPrivacyBrokerRegistryBindingsV1(); fresh[0].Digest != PrivacyPurposeRegistryDigestBytesV1() {
		t.Fatalf("registry binding result aliases mutable state")
	}
}

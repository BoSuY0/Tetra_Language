package runtimeabi

import "encoding/hex"

const (
	PrivacyBrokerABISchemaV1       = "tetra.privacy.broker-abi.v1"
	PrivacyConsentTokenBytesV1     = 16
	PrivacyConsentTokenAlignmentV1 = 8
	PrivacyConsentTokenSlotsV1     = PrivacyConsentTokenBytesV1 / 4
	PrivacyPurposeRegistrySHA256V1 = "222774298b18a64bff8e4967efb566ef7d58a375ebcdab49ffce3a2960822017"
	PrivacySinkPolicySHA256V1      = "99e49daf23f892152ea1e776a34cd1c9380dbc2566a874cdfa98a2e171ae9db3"

	// PrivacyTokenCurrentSymbolV1 returns the caller's already-authorized,
	// broker-issued token. The broker returns the all-zero invalid ID when no
	// authenticated host gesture or signed deployment rule is pending; it never
	// fabricates authority in the compiler runtime.
	PrivacyTokenCurrentSymbolV1 = "__tetra_privacy_token_current_v1"
	// PrivacyTokenConsumeSymbolV1 atomically consumes one ConsentTokenV1 and
	// returns zero on success or a stable 0x5201..0x520f privacy failure code.
	PrivacyTokenConsumeSymbolV1 = "__tetra_privacy_token_consume_v1"

	// The broker object exposes the exact compiler/runtime registry identities
	// as immutable 32-byte RData extents. Link validation rejects a provider
	// before code emission when either identity is absent or stale.
	PrivacyPurposeRegistryDigestSymbolV1 = "__tetra_privacy_purpose_registry_sha256_v1"
	PrivacySinkPolicyDigestSymbolV1      = "__tetra_privacy_sink_policy_sha256_v1"
)

type PrivacyBrokerRegistryBindingV1 struct {
	Symbol string
	Digest [32]byte
}

func RequiredPrivacyBrokerSymbolsV1() []string {
	return []string{
		PrivacyTokenCurrentSymbolV1,
		PrivacyTokenConsumeSymbolV1,
	}
}

func PrivacyBrokerSignatureV1(name string) (Signature, bool) {
	switch name {
	case PrivacyTokenCurrentSymbolV1:
		return Signature{ParamSlots: 0, ReturnSlots: PrivacyConsentTokenSlotsV1}, true
	case PrivacyTokenConsumeSymbolV1:
		return Signature{ParamSlots: PrivacyConsentTokenSlotsV1, ReturnSlots: 1}, true
	default:
		return Signature{}, false
	}
}

func RequiredPrivacyBrokerRegistryBindingsV1() []PrivacyBrokerRegistryBindingV1 {
	return []PrivacyBrokerRegistryBindingV1{
		{
			Symbol: PrivacyPurposeRegistryDigestSymbolV1,
			Digest: PrivacyPurposeRegistryDigestBytesV1(),
		},
		{
			Symbol: PrivacySinkPolicyDigestSymbolV1,
			Digest: PrivacySinkPolicyDigestBytesV1(),
		},
	}
}

func PrivacyPurposeRegistryDigestBytesV1() [32]byte {
	return mustDecodePrivacyRegistryDigestV1(PrivacyPurposeRegistrySHA256V1)
}

func PrivacySinkPolicyDigestBytesV1() [32]byte {
	return mustDecodePrivacyRegistryDigestV1(PrivacySinkPolicySHA256V1)
}

func mustDecodePrivacyRegistryDigestV1(text string) [32]byte {
	raw, err := hex.DecodeString(text)
	if err != nil || len(raw) != 32 {
		panic("invalid frozen privacy registry digest")
	}
	var out [32]byte
	copy(out[:], raw)
	return out
}

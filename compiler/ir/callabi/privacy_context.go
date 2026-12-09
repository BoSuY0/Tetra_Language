package callabi

import "fmt"

const (
	PrivacyCallABIContractDigestV1 = "ac4ea3a20d383be46fb7fee362c37266bffc9a3e" +
		"3fb928a51863e238fd2663c9"
	LinuxX64PrivacyContextSlotCountV3        = 8
	PrivacyRegistryHandleV1           uint64 = 1
	PrivacyRegistryEntriesMaxV1              = 14
)

type PrivacyCallContextV1 struct {
	DescriptorHandle       uint64
	RegistryHandle         uint64
	RegistryGeneration     uint64
	Ordinal                uint64
	DescriptorDigestQwords [4]uint64
}

func ValidatePrivacyCallContextV1(context PrivacyCallContextV1) error {
	if context.DescriptorHandle == 0 || context.RegistryHandle != PrivacyRegistryHandleV1 {
		return fmt.Errorf("callabi v3: ABI_MISMATCH: invalid privacy handles")
	}
	if context.RegistryGeneration == 0 || context.RegistryGeneration > 0xffffffff {
		return fmt.Errorf("callabi v3: ABI_MISMATCH: invalid privacy registry generation")
	}
	if context.Ordinal >= PrivacyRegistryEntriesMaxV1 {
		return fmt.Errorf("callabi v3: ABI_MISMATCH: invalid privacy registry ordinal")
	}
	if context.DescriptorHandle != context.RegistryGeneration<<32|context.Ordinal+1 {
		return fmt.Errorf("callabi v3: ABI_MISMATCH: privacy descriptor handle mismatch")
	}
	if context.DescriptorDigestQwords == ([4]uint64{}) {
		return fmt.Errorf("callabi v3: ABI_MISMATCH: zero privacy descriptor digest")
	}
	return nil
}

func AuthenticatePrivacyCallContextV1(
	expected PrivacyCallContextV1,
	supplied PrivacyCallContextV1,
) error {
	if err := ValidatePrivacyCallContextV1(expected); err != nil {
		return fmt.Errorf("callabi v3: expected privacy context: %w", err)
	}
	if err := ValidatePrivacyCallContextV1(supplied); err != nil {
		return err
	}
	if supplied != expected {
		return fmt.Errorf("callabi v3: PRIVACY_DENIED: privacy context does not authenticate")
	}
	return nil
}

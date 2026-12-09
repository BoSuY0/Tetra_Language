package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"tetra_language/compiler/ir/format/tobj"
)

const kernelNormalStaticV5ProviderWireSHA256V6 = "3b7bdf97ff5e19959549ea4ff59c84cec24d4f283094d59" +
	"69857073fdb7c1d89"

// BuildRuntimeTrustedKernelNormalStackStaticCandidateV6 combines only the
// closed V5 KernelCombined trim-CALL correction and the closed V4 normal-stack
// service suffix. It leaves both predecessor objects unchanged. Version 6 is
// an unselected producer identity, not a new RTM format or an authority to
// link, launch a reactor, or admit P68.
func BuildRuntimeTrustedKernelNormalStackStaticCandidateV6(
	full, service *tobj.Object,
) (RuntimeTrustedUnitV1, error) {
	var zero RuntimeTrustedUnitV1
	v5Units, err := BuildRuntimeTrustedUnitsKernelStaticCandidateV5(full)
	if err != nil {
		return zero, err
	}
	if len(v5Units) != 4 || v5Units[1].Object == nil ||
		v5Units[1].Role != RuntimeTrustedRoleProviderV1 ||
		v5Units[1].Profile != RuntimeTrustedProfileKernelCombinedV1 ||
		v5Units[1].GeneratorVersion != 5 {
		return zero, fmt.Errorf("normal-stack static V6: corrected V5 predecessor is absent")
	}
	v5 := v5Units[1]
	v5Wire, err := tobj.MarshalObject(v5.Object)
	if err != nil ||
		fmt.Sprintf("%x", sha256.Sum256(v5Wire)) != kernelNormalStaticV5ProviderWireSHA256V6 {
		return zero, fmt.Errorf("normal-stack static V6: complete corrected V5 provider wire changed")
	}
	v4, err := BuildRuntimeTrustedKernelNormalStackProviderCandidateV2(full, service)
	if err != nil {
		return zero, err
	}
	if err := ValidateRuntimeTrustedKernelNormalStackProviderCandidateV2(
		v4,
		full,
		service,
	); err != nil {
		return zero, err
	}
	v1Units, err := BuildRuntimeTrustedUnitsV1(full)
	if err != nil || len(v1Units) != 4 || v1Units[1].Object == nil {
		return zero, fmt.Errorf("normal-stack static V6: original V1 provider is absent")
	}
	v1 := v1Units[1]
	if v4.Object == nil || v4.GeneratorVersion != 4 ||
		v4.Role != v5.Role || v4.Profile != v5.Profile || v4.Target != v5.Target ||
		v4.EvidenceStopSyscallOffset != v5.EvidenceStopSyscallOffset ||
		v4.FreezeHelperCodeOffset != v5.FreezeHelperCodeOffset ||
		len(v4.Object.Code) <= len(v5.Object.Code) ||
		len(v4.Object.Data) <= len(v5.Object.Data) ||
		len(v5.Object.Code) != len(v1.Object.Code) ||
		len(v5.Object.Data) != len(v1.Object.Data) ||
		!bytes.Equal(v4.Object.Code[:len(v1.Object.Code)], v1.Object.Code) ||
		!bytes.Equal(v4.Object.Data[:len(v5.Object.Data)], v5.Object.Data) ||
		!bytes.Equal(v4.Object.RData, v5.Object.RData) ||
		v4.Object.BSSBytes != v5.Object.BSSBytes || v4.Object.BSSAlign != v5.Object.BSSAlign {
		return zero, fmt.Errorf("normal-stack static V6: V4 service append is not on the V5 predecessor")
	}
	if len(v4.Object.Relocs) != len(v5.Object.Relocs)+6 ||
		!slices.Equal(v4.Object.Relocs[:len(v5.Object.Relocs)], v5.Object.Relocs) ||
		len(v4.Object.Symbols) != len(v5.Object.Symbols)+len(service.Symbols)+1 ||
		!slices.Equal(v4.Object.Symbols[:len(v5.Object.Symbols)], v5.Object.Symbols) ||
		len(v4.Sites) != len(v5.Sites)+4 ||
		!slices.Equal(v4.Sites[:len(v5.Sites)], v5.Sites) ||
		len(v4.ClosedTargets) != len(v5.ClosedTargets)+2 {
		return zero, fmt.Errorf(
			"normal-stack static V6: appended relocation, symbol, or privileged-site inventory changed "+
				"(relocs %d/%d, symbols %d/%d, sites %d/%d, targets %d/%d)",
			len(v4.Object.Relocs),
			len(v5.Object.Relocs),
			len(v4.Object.Symbols),
			len(v5.Object.Symbols),
			len(v4.Sites),
			len(v5.Sites),
			len(v4.ClosedTargets),
			len(v5.ClosedTargets),
		)
	}
	for _, target := range v5.ClosedTargets {
		if !slices.Contains(v4.ClosedTargets, target) {
			return zero, fmt.Errorf("normal-stack static V6: predecessor closed target disappeared")
		}
	}
	// The only V5 correction is the canonical E8 displacement at 90..93.
	if len(v5.Object.Code) < 94 || v5.Object.Code[89] != 0xe8 ||
		int64(
			94,
		)+int64(
			int32(binary.LittleEndian.Uint32(v5.Object.Code[90:94])),
		) != kernelStaticTrimPlacedV5 {
		return zero, fmt.Errorf("normal-stack static V6: corrected trim CALL target changed")
	}
	object := *v4.Object
	object.Code = append([]byte(nil), v4.Object.Code...)
	copy(object.Code[:len(v5.Object.Code)], v5.Object.Code)
	object.CompilerVersion = "tetra-runtime-trusted-kernel-normal-stack-static-candidate-v6"
	if !bytes.Equal(object.Code[:len(v5.Object.Code)], v5.Object.Code) ||
		!bytes.Equal(object.Code[len(v5.Object.Code):], v4.Object.Code[len(v5.Object.Code):]) ||
		!bytes.Equal(object.Data, v4.Object.Data) {
		return zero, fmt.Errorf("normal-stack static V6: corrected prefix or service suffix changed")
	}
	v4.GeneratorVersion = 6
	v4.Object = &object
	if _, err := tobj.MarshalObject(v4.Object); err != nil {
		return zero, fmt.Errorf("normal-stack static V6: composed object is invalid: %w", err)
	}
	return v4, nil
}

const kernelNormalStaticV7ProviderWireSHA256V8 = "f9d270f130c406be70c1be857d579906192e15f4366413" +
	"8dc3e0c64e5f2eb597"

// BuildRuntimeTrustedKernelNormalStackStaticCandidateV8 combines only the
// closed V7 KernelCombined trim-CALL correction and the closed V4 normal-stack
// service suffix. It leaves both predecessor objects unchanged. Version 8 is
// an unselected producer identity, not a new RTM format or an authority to
// link, launch a reactor, or admit P68.
func BuildRuntimeTrustedKernelNormalStackStaticCandidateV8(
	full, service *tobj.Object,
) (RuntimeTrustedUnitV1, error) {
	var zero RuntimeTrustedUnitV1
	v7Units, err := BuildRuntimeTrustedUnitsKernelStaticCandidateV7(full)
	if err != nil {
		return zero, err
	}
	if len(v7Units) != 4 || v7Units[1].Object == nil ||
		v7Units[1].Role != RuntimeTrustedRoleProviderV1 ||
		v7Units[1].Profile != RuntimeTrustedProfileKernelCombinedV1 ||
		v7Units[1].GeneratorVersion != 7 {
		return zero, fmt.Errorf("normal-stack static V8: corrected V7 predecessor is absent")
	}
	v7 := v7Units[1]
	v7Wire, err := tobj.MarshalObject(v7.Object)
	if err != nil ||
		fmt.Sprintf("%x", sha256.Sum256(v7Wire)) != kernelNormalStaticV7ProviderWireSHA256V8 {
		return zero, fmt.Errorf("normal-stack static V8: complete corrected V7 provider wire changed")
	}
	v4, err := BuildRuntimeTrustedKernelNormalStackProviderCandidateV2(full, service)
	if err != nil {
		return zero, err
	}
	if err := ValidateRuntimeTrustedKernelNormalStackProviderCandidateV2(
		v4,
		full,
		service,
	); err != nil {
		return zero, err
	}
	v1Units, err := BuildRuntimeTrustedUnitsV1(full)
	if err != nil || len(v1Units) != 4 || v1Units[1].Object == nil {
		return zero, fmt.Errorf("normal-stack static V8: original V1 provider is absent")
	}
	v1 := v1Units[1]
	if v4.Object == nil || v4.GeneratorVersion != 4 ||
		v4.Role != v7.Role || v4.Profile != v7.Profile || v4.Target != v7.Target ||
		v4.EvidenceStopSyscallOffset != v7.EvidenceStopSyscallOffset ||
		v4.FreezeHelperCodeOffset != v7.FreezeHelperCodeOffset ||
		len(v4.Object.Code) <= len(v7.Object.Code) ||
		len(v4.Object.Data) <= len(v7.Object.Data) ||
		len(v7.Object.Code) != len(v1.Object.Code) ||
		len(v7.Object.Data) != len(v1.Object.Data) ||
		!bytes.Equal(v4.Object.Code[:len(v1.Object.Code)], v1.Object.Code) ||
		!bytes.Equal(v4.Object.Data[:len(v7.Object.Data)], v7.Object.Data) ||
		!bytes.Equal(v4.Object.RData, v7.Object.RData) ||
		v4.Object.BSSBytes != v7.Object.BSSBytes || v4.Object.BSSAlign != v7.Object.BSSAlign {
		return zero, fmt.Errorf("normal-stack static V8: V4 service append is not on the V7 predecessor")
	}
	if len(v4.Object.Relocs) != len(v7.Object.Relocs)+6 ||
		!slices.Equal(v4.Object.Relocs[:len(v7.Object.Relocs)], v7.Object.Relocs) ||
		len(v4.Object.Symbols) != len(v7.Object.Symbols)+len(service.Symbols)+1 ||
		!slices.Equal(v4.Object.Symbols[:len(v7.Object.Symbols)], v7.Object.Symbols) ||
		len(v4.Sites) != len(v7.Sites)+4 ||
		!slices.Equal(v4.Sites[:len(v7.Sites)], v7.Sites) ||
		len(v4.ClosedTargets) != len(v7.ClosedTargets)+2 {
		return zero, fmt.Errorf(
			"normal-stack static V8: appended relocation, symbol, or privileged-site inventory changed "+
				"(relocs %d/%d, symbols %d/%d, sites %d/%d, targets %d/%d)",
			len(v4.Object.Relocs),
			len(v7.Object.Relocs),
			len(v4.Object.Symbols),
			len(v7.Object.Symbols),
			len(v4.Sites),
			len(v7.Sites),
			len(v4.ClosedTargets),
			len(v7.ClosedTargets),
		)
	}
	for _, target := range v7.ClosedTargets {
		if !slices.Contains(v4.ClosedTargets, target) {
			return zero, fmt.Errorf("normal-stack static V8: predecessor closed target disappeared")
		}
	}
	// The only V7 correction is the canonical E8 displacement at 90..93.
	if len(v7.Object.Code) < 94 || v7.Object.Code[89] != 0xe8 ||
		int64(
			94,
		)+int64(
			int32(binary.LittleEndian.Uint32(v7.Object.Code[90:94])),
		) != kernelStaticTrimPlacedV7 {
		return zero, fmt.Errorf("normal-stack static V8: corrected trim CALL target changed")
	}
	object := *v4.Object
	object.Code = append([]byte(nil), v4.Object.Code...)
	copy(object.Code[:len(v7.Object.Code)], v7.Object.Code)
	object.CompilerVersion = "tetra-runtime-trusted-kernel-normal-stack-static-candidate-v8"
	if !bytes.Equal(object.Code[:len(v7.Object.Code)], v7.Object.Code) ||
		!bytes.Equal(object.Code[len(v7.Object.Code):], v4.Object.Code[len(v7.Object.Code):]) ||
		!bytes.Equal(object.Data, v4.Object.Data) {
		return zero, fmt.Errorf("normal-stack static V8: corrected prefix or service suffix changed")
	}
	v4.GeneratorVersion = 8
	v4.Object = &object
	if _, err := tobj.MarshalObject(v4.Object); err != nil {
		return zero, fmt.Errorf("normal-stack static V8: composed object is invalid: %w", err)
	}
	return v4, nil
}

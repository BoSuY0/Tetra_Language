package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/jsonexact"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	FunctionPrivacySummarySchemaV1 = "tetra.semantic.function-privacy-summary.v1"
	PrivacyPurposeRegistrySHA256V1 = runtimeabi.PrivacyPurposeRegistrySHA256V1
	PrivacySinkPolicySHA256V1      = runtimeabi.PrivacySinkPolicySHA256V1

	PrivacyClassPublicV1     = "Public"
	PrivacyClassInternalV1   = "Internal"
	PrivacyClassSensitiveV1  = "Sensitive"
	PrivacyClassSecretV1     = "Secret"
	PrivacyClassCredentialV1 = "Credential"

	PrivacyAllProductionPurposesV1 = "00000000007fffff000000000000000000000000000000000000000000000000"
	PrivacyNoPurposesV1            = "0000000000000000000000000000000000000000000000000000000000000000"
)

var PrivacyUnknownDispatchProvenanceV1 = privacyDigestTextV1(
	"tetra.privacy.provenance.v1\x00UNKNOWN_DISPATCH",
)

type PrivacyValueContractV1 struct {
	Class            string   `json:"class"`
	Flags            []string `json:"flags"`
	PurposeMask      string   `json:"purpose_mask"`
	Provenance       string   `json:"provenance_sha256"`
	ParameterSources []int    `json:"parameter_sources"`
}

type FunctionPrivacySummaryV1 struct {
	Schema                string                   `json:"schema"`
	PurposeRegistrySHA256 string                   `json:"purpose_registry_sha256"`
	SinkPolicySHA256      string                   `json:"sink_policy_sha256"`
	Parameters            []PrivacyValueContractV1 `json:"parameters"`
	Result                PrivacyValueContractV1   `json:"result"`
	Throws                PrivacyValueContractV1   `json:"throws"`
	HasObservableEffects  bool                     `json:"has_observable_effects"`
	ObservableEffects     PrivacyValueContractV1   `json:"observable_effects"`
	UnknownDispatch       bool                     `json:"unknown_dispatch"`
	Digest                string                   `json:"digest"`
}

func CanonicalFunctionPrivacySummaryV1(
	name string,
	sig FuncSig,
) (FunctionPrivacySummaryV1, error) {
	var summary FunctionPrivacySummaryV1
	if sig.Privacy != nil {
		summary = cloneFunctionPrivacySummaryV1(*sig.Privacy)
	}
	summary.Schema = FunctionPrivacySummarySchemaV1
	summary.PurposeRegistrySHA256 = PrivacyPurposeRegistrySHA256V1
	summary.SinkPolicySHA256 = PrivacySinkPolicySHA256V1

	if summary.UnknownDispatch {
		closed := MissingIndirectFunctionPrivacySummaryV1(len(sig.ParamTypes))
		closed.Parameters = canonicalPrivacyParametersV1(name, sig, summary.Parameters)
		return bindFunctionPrivacyDigestV1(closed)
	}
	summary.Parameters = canonicalPrivacyParametersV1(name, sig, summary.Parameters)
	summary.Result = canonicalPrivacyValueV1(
		name,
		"result",
		sig.ReturnType,
		summary.Result,
	)
	summary.Throws = canonicalPrivacyValueV1(
		name,
		"throws",
		sig.ThrowsType,
		summary.Throws,
	)
	summary.ObservableEffects = canonicalPrivacyValueV1(
		name,
		"observable-effects",
		"",
		summary.ObservableEffects,
	)
	return bindFunctionPrivacyDigestV1(summary)
}

func canonicalPrivacyParametersV1(
	name string,
	sig FuncSig,
	provided []PrivacyValueContractV1,
) []PrivacyValueContractV1 {
	out := make([]PrivacyValueContractV1, len(sig.ParamTypes))
	for i, typeName := range sig.ParamTypes {
		var value PrivacyValueContractV1
		if i < len(provided) {
			value = provided[i]
		}
		out[i] = canonicalPrivacyValueV1(
			name,
			fmt.Sprintf("param:%d", i),
			typeName,
			value,
		)
	}
	return out
}

func canonicalPrivacyValueV1(
	name string,
	role string,
	typeName string,
	value PrivacyValueContractV1,
) PrivacyValueContractV1 {
	if value.Class == "" {
		value.Class = privacyClassForTypeV1(typeName)
	}
	if value.PurposeMask == "" {
		value.PurposeMask = PrivacyAllProductionPurposesV1
	}
	if value.Provenance == "" {
		value.Provenance = privacyDigestTextV1(
			"tetra.semantic.privacy.provenance-summary.v1\x00" + name + "\x00" + role,
		)
	}
	value.Flags = canonicalPrivacyFlagsV1(value.Flags)
	value.ParameterSources = canonicalPrivacyParameterSourcesV1(
		value.ParameterSources,
	)
	return value
}

func privacyClassForTypeV1(typeName string) string {
	if strings.Contains(strings.ToLower(strings.TrimSpace(typeName)), "secret.") {
		return PrivacyClassSecretV1
	}
	return PrivacyClassPublicV1
}

func MissingIndirectFunctionPrivacySummaryV1(
	paramCount int,
) FunctionPrivacySummaryV1 {
	if paramCount < 0 {
		paramCount = 0
	}
	parameters := make([]PrivacyValueContractV1, paramCount)
	for i := range parameters {
		parameters[i] = PrivacyValueContractV1{
			Class:       PrivacyClassPublicV1,
			PurposeMask: PrivacyAllProductionPurposesV1,
			Provenance: privacyDigestTextV1(
				"tetra.semantic.privacy.missing-dispatch-parameter.v1\x00" + strconv.Itoa(i),
			),
			ParameterSources: []int{},
			Flags:            []string{},
		}
	}
	summary := FunctionPrivacySummaryV1{
		Schema:                FunctionPrivacySummarySchemaV1,
		PurposeRegistrySHA256: PrivacyPurposeRegistrySHA256V1,
		SinkPolicySHA256:      PrivacySinkPolicySHA256V1,
		Parameters:            parameters,
		Result: PrivacyValueContractV1{
			Class:            PrivacyClassCredentialV1,
			Flags:            []string{"DYNAMIC"},
			PurposeMask:      PrivacyNoPurposesV1,
			Provenance:       PrivacyUnknownDispatchProvenanceV1,
			ParameterSources: []int{},
		},
		Throws: PrivacyValueContractV1{
			Class:            PrivacyClassCredentialV1,
			Flags:            []string{"DYNAMIC"},
			PurposeMask:      PrivacyNoPurposesV1,
			Provenance:       PrivacyUnknownDispatchProvenanceV1,
			ParameterSources: []int{},
		},
		HasObservableEffects: true,
		ObservableEffects: PrivacyValueContractV1{
			Class:            PrivacyClassCredentialV1,
			Flags:            []string{"DYNAMIC"},
			PurposeMask:      PrivacyNoPurposesV1,
			Provenance:       PrivacyUnknownDispatchProvenanceV1,
			ParameterSources: []int{},
		},
		UnknownDispatch: true,
	}
	bound, err := bindFunctionPrivacyDigestV1(summary)
	if err != nil {
		panic(err)
	}
	return bound
}

func ValidateFunctionPrivacySummaryV1(
	summary FunctionPrivacySummaryV1,
	paramCount int,
) error {
	if summary.Schema != FunctionPrivacySummarySchemaV1 {
		return fmt.Errorf(
			"privacy summary schema %q, want %q",
			summary.Schema,
			FunctionPrivacySummarySchemaV1,
		)
	}
	if summary.PurposeRegistrySHA256 != PrivacyPurposeRegistrySHA256V1 {
		return fmt.Errorf(
			"privacy summary purpose registry %q, want %q",
			summary.PurposeRegistrySHA256,
			PrivacyPurposeRegistrySHA256V1,
		)
	}
	if summary.SinkPolicySHA256 != PrivacySinkPolicySHA256V1 {
		return fmt.Errorf(
			"privacy summary sink policy %q, want %q",
			summary.SinkPolicySHA256,
			PrivacySinkPolicySHA256V1,
		)
	}
	if len(summary.Parameters) != paramCount {
		return fmt.Errorf(
			"privacy summary parameter count = %d, want %d",
			len(summary.Parameters),
			paramCount,
		)
	}
	for i, value := range summary.Parameters {
		if err := validatePrivacyValueContractV1(value, paramCount); err != nil {
			return fmt.Errorf("privacy summary parameter %d: %w", i, err)
		}
	}
	if err := validatePrivacyValueContractV1(summary.Result, paramCount); err != nil {
		return fmt.Errorf("privacy summary result: %w", err)
	}
	if err := validatePrivacyValueContractV1(summary.Throws, paramCount); err != nil {
		return fmt.Errorf("privacy summary throws: %w", err)
	}
	if err := validatePrivacyValueContractV1(summary.ObservableEffects, paramCount); err != nil {
		return fmt.Errorf("privacy summary observable effects: %w", err)
	}
	if !summary.HasObservableEffects &&
		(summary.ObservableEffects.Class != PrivacyClassPublicV1 ||
			summary.ObservableEffects.PurposeMask != PrivacyAllProductionPurposesV1 ||
			len(summary.ObservableEffects.Flags) != 0 ||
			len(summary.ObservableEffects.ParameterSources) != 0) {
		return fmt.Errorf(
			"privacy summary marks observable effects while has_observable_effects is false",
		)
	}
	if summary.UnknownDispatch {
		if !summary.HasObservableEffects {
			return fmt.Errorf("privacy summary UNKNOWN_DISPATCH must expose observable effects")
		}
		for _, value := range []PrivacyValueContractV1{
			summary.Result,
			summary.Throws,
			summary.ObservableEffects,
		} {
			if value.Class != PrivacyClassCredentialV1 || value.PurposeMask != PrivacyNoPurposesV1 ||
				value.Provenance != PrivacyUnknownDispatchProvenanceV1 ||
				len(value.Flags) != 1 ||
				value.Flags[0] != "DYNAMIC" ||
				len(value.ParameterSources) != 0 {
				return fmt.Errorf(
					"privacy summary UNKNOWN_DISPATCH must be Credential with empty purposes",
				)
			}
		}
	}
	if !validPrivacyDigestV1(summary.Digest) {
		return fmt.Errorf("privacy summary digest %q is invalid", summary.Digest)
	}
	want, err := functionPrivacySummaryDigestV1(summary)
	if err != nil {
		return err
	}
	if summary.Digest != want {
		return fmt.Errorf(
			"privacy summary digest mismatch: declared %s, computed %s",
			summary.Digest,
			want,
		)
	}
	return nil
}

func validatePrivacyValueContractV1(
	value PrivacyValueContractV1,
	paramCount int,
) error {
	switch value.Class {
	case PrivacyClassPublicV1, PrivacyClassInternalV1, PrivacyClassSensitiveV1,
		PrivacyClassSecretV1, PrivacyClassCredentialV1:
	default:
		return fmt.Errorf("unknown class %q", value.Class)
	}
	if err := validatePrivacyPurposeMaskV1(value.PurposeMask); err != nil {
		return err
	}
	if !validPrivacyDigestV1(value.Provenance) {
		return fmt.Errorf("provenance digest %q is invalid", value.Provenance)
	}
	if !privacyFlagsCanonicalV1(value.Flags) {
		return fmt.Errorf("flags are not canonical: %#v", value.Flags)
	}
	last := -1
	for _, source := range value.ParameterSources {
		if source < 0 || source >= paramCount || source <= last {
			return fmt.Errorf("parameter source %d is invalid or noncanonical", source)
		}
		last = source
	}
	return nil
}

// A purpose mask is 256 bits in lowercase hex. Only the low 24 bits of its
// first 64-bit word may be set: hex digits 10 to 15.
const (
	privacyPurposeMaskDigitsV1     = 64
	privacyPurposeMaskFirstDigitV1 = 10
	privacyPurposeMaskEndDigitV1   = 16
)

func validatePrivacyPurposeMaskV1(mask string) error {
	if validPrivacyPurposeMaskV1(mask) {
		return nil
	}
	return privacyPurposeMaskErrorV1(mask)
}

// validPrivacyPurposeMaskV1 rules on the digits of mask directly. It accepts
// exactly the masks for which privacyPurposeMaskErrorV1 finds no fault.
func validPrivacyPurposeMaskV1(mask string) bool {
	// Nearly every mask the checker joins is the mask of all production
	// purposes, and the digit check below accepts that one.
	if mask == PrivacyAllProductionPurposesV1 {
		return true
	}
	if len(mask) != privacyPurposeMaskDigitsV1 {
		return false
	}
	for index := 0; index < len(mask); index++ {
		digit := mask[index]
		if index < privacyPurposeMaskFirstDigitV1 || index >= privacyPurposeMaskEndDigitV1 {
			if digit != '0' {
				return false
			}
			continue
		}
		if (digit < '0' || digit > '9') && (digit < 'a' || digit > 'f') {
			return false
		}
	}
	return true
}

// privacyPurposeMaskErrorV1 is the full check of a purpose mask. It names the
// fault of a mask that validPrivacyPurposeMaskV1 refused.
func privacyPurposeMaskErrorV1(mask string) error {
	if len(mask) != 64 || strings.ToLower(mask) != mask {
		return fmt.Errorf("purpose mask %q is not lowercase 256-bit hex", mask)
	}
	raw, err := hex.DecodeString(mask)
	if err != nil || len(raw) != 32 {
		return fmt.Errorf("purpose mask %q is invalid", mask)
	}
	word0, err := strconv.ParseUint(mask[:16], 16, 64)
	if err != nil || word0&^uint64((1<<24)-1) != 0 {
		return fmt.Errorf("purpose mask %q sets a reserved bit", mask)
	}
	for _, value := range raw[8:] {
		if value != 0 {
			return fmt.Errorf("purpose mask %q sets a reserved bit", mask)
		}
	}
	return nil
}

func IntersectPrivacyPurposeMasksV1(left, right string) (string, error) {
	if err := validatePrivacyPurposeMaskV1(left); err != nil {
		return "", err
	}
	// A mask equal to an accepted mask needs no second ruling.
	if left == right {
		return left, nil
	}
	if err := validatePrivacyPurposeMaskV1(right); err != nil {
		return "", err
	}
	// Both masks are lowercase hex of one length, so the intersection is the
	// intersection of their digits.
	const digits = "0123456789abcdef"
	var out [privacyPurposeMaskDigitsV1]byte
	for index := range out {
		leftDigit := privacyHexDigitValueV1(left[index])
		rightDigit := privacyHexDigitValueV1(right[index])
		out[index] = digits[leftDigit&rightDigit]
	}
	return string(out[:]), nil
}

// privacyHexDigitValueV1 is the value of a lowercase hex digit.
func privacyHexDigitValueV1(digit byte) byte {
	if digit <= '9' {
		return digit - '0'
	}
	return digit - 'a' + 10
}

func bindFunctionPrivacyDigestV1(
	summary FunctionPrivacySummaryV1,
) (FunctionPrivacySummaryV1, error) {
	summary.Digest = ""
	digest, err := functionPrivacySummaryDigestV1(summary)
	if err != nil {
		return FunctionPrivacySummaryV1{}, err
	}
	summary.Digest = digest
	return summary, nil
}

// canonicalFunctionPrivacySummaryV1 returns summary in the form its digest
// covers.
func canonicalFunctionPrivacySummaryV1(
	summary FunctionPrivacySummaryV1,
) FunctionPrivacySummaryV1 {
	canonical := cloneFunctionPrivacySummaryV1(summary)
	canonical.Digest = ""
	for i := range canonical.Parameters {
		canonical.Parameters[i].Flags = canonicalPrivacyFlagsV1(canonical.Parameters[i].Flags)
		canonical.Parameters[i].ParameterSources = canonicalPrivacyParameterSourcesV1(
			canonical.Parameters[i].ParameterSources,
		)
	}
	for _, value := range []*PrivacyValueContractV1{
		&canonical.Result,
		&canonical.Throws,
		&canonical.ObservableEffects,
	} {
		value.Flags = canonicalPrivacyFlagsV1(value.Flags)
		value.ParameterSources = canonicalPrivacyParameterSourcesV1(value.ParameterSources)
	}
	return canonical
}

func functionPrivacySummaryDigestV1(
	summary FunctionPrivacySummaryV1,
) (string, error) {
	canonical := canonicalFunctionPrivacySummaryV1(summary)
	sum, err := jsonexact.SHA256("tetra.semantic.function-privacy-summary.v1\x00", &canonical)
	if err != nil {
		return "", fmt.Errorf("encode privacy summary: %w", err)
	}
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func cloneFunctionPrivacySummaryV1(
	summary FunctionPrivacySummaryV1,
) FunctionPrivacySummaryV1 {
	out := summary
	out.Parameters = append([]PrivacyValueContractV1(nil), summary.Parameters...)
	for i := range out.Parameters {
		out.Parameters[i] = clonePrivacyValueContractV1(out.Parameters[i])
	}
	out.Result = clonePrivacyValueContractV1(summary.Result)
	out.Throws = clonePrivacyValueContractV1(summary.Throws)
	out.ObservableEffects = clonePrivacyValueContractV1(summary.ObservableEffects)
	return out
}

func clonePrivacyValueContractV1(value PrivacyValueContractV1) PrivacyValueContractV1 {
	out := value
	out.Flags = append([]string(nil), value.Flags...)
	out.ParameterSources = append([]int(nil), value.ParameterSources...)
	return out
}

func canonicalPrivacyFlagsV1(flags []string) []string {
	out := append([]string(nil), flags...)
	sort.Strings(out)
	if len(out) == 0 {
		return []string{}
	}
	unique := out[:0]
	for _, flag := range out {
		if len(unique) == 0 || unique[len(unique)-1] != flag {
			unique = append(unique, flag)
		}
	}
	return unique
}

func privacyFlagsCanonicalV1(flags []string) bool {
	for i, flag := range flags {
		switch flag {
		case "DYNAMIC", "IMPLICIT_FLOW", "DECLASSIFIED_SINK_AUDIT":
		default:
			return false
		}
		if i > 0 && flags[i-1] >= flag {
			return false
		}
	}
	return true
}

func canonicalPrivacyParameterSourcesV1(sources []int) []int {
	out := append([]int(nil), sources...)
	sort.Ints(out)
	if len(out) == 0 {
		return []int{}
	}
	unique := out[:0]
	for _, source := range out {
		if len(unique) == 0 || unique[len(unique)-1] != source {
			unique = append(unique, source)
		}
	}
	return unique
}

func privacyDigestTextV1(preimage string) string {
	digest := sha256.Sum256([]byte(preimage))
	return "sha256:" + hex.EncodeToString(digest[:])
}

func validPrivacyDigestV1(digest string) bool {
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		return false
	}
	_, err := hex.DecodeString(strings.TrimPrefix(digest, "sha256:"))
	return err == nil
}

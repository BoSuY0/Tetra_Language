package model

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

const (
	SurfacePrivacyTemplateLimitV1 = 14

	SurfacePrivacyFlagDynamicV1      uint8 = 1
	SurfacePrivacyFlagImplicitFlowV1 uint8 = 2
	SurfacePrivacyFlagDeclassifiedV1 uint8 = 4

	SurfacePrivacyProvenanceSourceV1           uint16 = 1
	SurfacePrivacyProvenanceTransformV1        uint16 = 2
	SurfacePrivacyProvenanceJoinV1             uint16 = 3
	SurfacePrivacyProvenanceTrustedRedactionV1 uint16 = 5
)

var (
	ErrSurfacePrivacyDynamicTemplateV1 = errors.New(
		"Surface privacy dynamic join has no immutable template",
	)
	ErrSurfacePrivacyTemplateLimitV1 = errors.New(
		"TETRA2705: Surface privacy template count exceeds 14",
	)
)

// SurfacePrivacyValueV1 is the checked privacy value used while a callsite
// template is constructed. PurposeMask uses the frozen 32-byte wire order.
type SurfacePrivacyValueV1 struct {
	Class             uint8
	Flags             uint8
	PurposeMask       [32]byte
	ProvenanceDigests [][32]byte
}

// SurfacePrivacyJoinBindingV1 binds a checked join to the semantic identities
// that authorized it. ActualValueRoles stay in source argument order.
type SurfacePrivacyJoinBindingV1 struct {
	FunctionContractDigest     string
	PrivacySummaryDigest       string
	ActualValueRoles           []string
	CallsiteIdentity           string
	IntrinsicCertificateDigest string
}

// SurfacePrivacyTemplateRequestV1 contains every field in the approved
// immutable template preimage. Parent digests can be unordered and repeated;
// construction makes their canonical sorted set.
type SurfacePrivacyTemplateRequestV1 struct {
	Values               []SurfacePrivacyValueV1
	JoinBinding          SurfacePrivacyJoinBindingV1
	ProvenanceKind       uint16
	ProvenanceDepth      uint16
	SourceLocationDigest [32]byte
	OperationID          uint32
	SinkPolicyDigest     [32]byte
}

type SurfacePrivacyTemplateV1 struct {
	Class                uint8
	Flags                uint8
	PurposeMask          [32]byte
	ProvenanceKind       uint16
	ProvenanceDepth      uint16
	SourceLocationDigest [32]byte
	OperationID          uint32
	ParentDigests        [][32]byte
	CheckedJoinDigest    [32]byte
	SinkPolicyDigest     [32]byte
	TemplateDigest       [32]byte
	Ordinal              uint32
}

func SurfacePrivacyValueFromContractV1(
	value PrivacyValueContractV1,
) (SurfacePrivacyValueV1, error) {
	class, err := surfacePrivacyClassCodeV1(value.Class)
	if err != nil {
		return SurfacePrivacyValueV1{}, err
	}
	flags, err := surfacePrivacyFlagsV1(value.Flags)
	if err != nil {
		return SurfacePrivacyValueV1{}, err
	}
	mask, err := surfacePrivacyDigestBytesV1("purpose mask", value.PurposeMask, false)
	if err != nil {
		return SurfacePrivacyValueV1{}, err
	}
	if err := validatePrivacyPurposeMaskV1(value.PurposeMask); err != nil {
		return SurfacePrivacyValueV1{}, err
	}
	provenance, err := surfacePrivacyDigestBytesV1(
		"provenance",
		value.Provenance,
		true,
	)
	if err != nil {
		return SurfacePrivacyValueV1{}, err
	}
	return SurfacePrivacyValueV1{
		Class:             class,
		Flags:             flags,
		PurposeMask:       mask,
		ProvenanceDigests: [][32]byte{provenance},
	}, nil
}

func JoinSurfacePrivacyValuesV1(
	values ...SurfacePrivacyValueV1,
) (SurfacePrivacyValueV1, error) {
	if len(values) == 0 {
		return SurfacePrivacyValueV1{}, fmt.Errorf(
			"Surface privacy join has no checked values",
		)
	}
	joined := values[0]
	if err := validateSurfacePrivacyValueV1(joined); err != nil {
		return SurfacePrivacyValueV1{}, err
	}
	parents := append([][32]byte(nil), joined.ProvenanceDigests...)
	for index := 1; index < len(values); index++ {
		value := values[index]
		if err := validateSurfacePrivacyValueV1(value); err != nil {
			return SurfacePrivacyValueV1{}, fmt.Errorf(
				"Surface privacy join value %d: %w",
				index,
				err,
			)
		}
		if value.Class > joined.Class {
			joined.Class = value.Class
		}
		joined.Flags |= value.Flags
		for byteIndex := range joined.PurposeMask {
			joined.PurposeMask[byteIndex] &= value.PurposeMask[byteIndex]
		}
		parents = append(parents, value.ProvenanceDigests...)
	}
	joined.ProvenanceDigests, _ = canonicalSurfacePrivacyParentsV1(parents)
	return joined, nil
}

func BuildSurfacePrivacyTemplateV1(
	request SurfacePrivacyTemplateRequestV1,
) (SurfacePrivacyTemplateV1, error) {
	joined, err := JoinSurfacePrivacyValuesV1(request.Values...)
	if err != nil {
		return SurfacePrivacyTemplateV1{}, err
	}
	if joined.Flags&SurfacePrivacyFlagDynamicV1 != 0 {
		return SurfacePrivacyTemplateV1{}, ErrSurfacePrivacyDynamicTemplateV1
	}
	if request.SourceLocationDigest == ([32]byte{}) {
		return SurfacePrivacyTemplateV1{}, fmt.Errorf(
			"Surface privacy source-location digest is zero",
		)
	}
	if request.SinkPolicyDigest == ([32]byte{}) {
		return SurfacePrivacyTemplateV1{}, fmt.Errorf(
			"Surface privacy sink-policy digest is zero",
		)
	}
	if err := validateSurfacePrivacyProvenanceShapeV1(
		request.ProvenanceKind,
		request.ProvenanceDepth,
		request.OperationID,
		len(joined.ProvenanceDigests),
	); err != nil {
		return SurfacePrivacyTemplateV1{}, err
	}
	joinDigest, err := SurfacePrivacyCheckedJoinDigestV1(request.JoinBinding)
	if err != nil {
		return SurfacePrivacyTemplateV1{}, err
	}
	template := SurfacePrivacyTemplateV1{
		Class:                joined.Class,
		Flags:                joined.Flags,
		PurposeMask:          joined.PurposeMask,
		ProvenanceKind:       request.ProvenanceKind,
		ProvenanceDepth:      request.ProvenanceDepth,
		SourceLocationDigest: request.SourceLocationDigest,
		OperationID:          request.OperationID,
		ParentDigests:        append([][32]byte(nil), joined.ProvenanceDigests...),
		CheckedJoinDigest:    joinDigest,
		SinkPolicyDigest:     request.SinkPolicyDigest,
	}
	preimage, err := template.PreimageV1()
	if err != nil {
		return SurfacePrivacyTemplateV1{}, err
	}
	template.TemplateDigest = sha256.Sum256(preimage)
	return template, nil
}

func (template SurfacePrivacyTemplateV1) PreimageV1() ([]byte, error) {
	if err := validateSurfacePrivacyTemplateFieldsV1(template); err != nil {
		return nil, err
	}
	parents, err := canonicalSurfacePrivacyParentsV1(template.ParentDigests)
	if err != nil || len(parents) != len(template.ParentDigests) {
		return nil, fmt.Errorf("Surface privacy template parents are not canonical")
	}
	preimage := bytes.NewBuffer(make([]byte, 0, 142+len(parents)*32))
	preimage.WriteString("tetra.surface-text.privacy-template.v1\x00")
	preimage.WriteByte(template.Class)
	preimage.WriteByte(template.Flags)
	_ = binary.Write(preimage, binary.BigEndian, uint16(0))
	preimage.Write(template.PurposeMask[:])
	_ = binary.Write(preimage, binary.BigEndian, template.ProvenanceKind)
	_ = binary.Write(preimage, binary.BigEndian, template.ProvenanceDepth)
	preimage.Write(template.SourceLocationDigest[:])
	_ = binary.Write(preimage, binary.BigEndian, template.OperationID)
	_ = binary.Write(preimage, binary.BigEndian, uint16(len(parents)))
	_ = binary.Write(preimage, binary.BigEndian, uint16(0))
	for _, parent := range parents {
		preimage.Write(parent[:])
	}
	preimage.Write(template.CheckedJoinDigest[:])
	preimage.Write(template.SinkPolicyDigest[:])
	return append([]byte(nil), preimage.Bytes()...), nil
}

func SurfacePrivacyCheckedJoinDigestV1(
	binding SurfacePrivacyJoinBindingV1,
) ([32]byte, error) {
	functionDigest, err := surfacePrivacyDigestBytesV1(
		"function contract",
		binding.FunctionContractDigest,
		true,
	)
	if err != nil {
		return [32]byte{}, err
	}
	summaryDigest, err := surfacePrivacyDigestBytesV1(
		"privacy summary",
		binding.PrivacySummaryDigest,
		true,
	)
	if err != nil {
		return [32]byte{}, err
	}
	intrinsicDigest, err := surfacePrivacyDigestBytesV1(
		"intrinsic certificate",
		binding.IntrinsicCertificateDigest,
		true,
	)
	if err != nil {
		return [32]byte{}, err
	}
	if strings.TrimSpace(binding.CallsiteIdentity) == "" {
		return [32]byte{}, fmt.Errorf("Surface privacy callsite identity is empty")
	}
	if len(binding.ActualValueRoles) == 0 || len(binding.ActualValueRoles) > 0xffff {
		return [32]byte{}, fmt.Errorf("Surface privacy actual-value roles are incomplete")
	}
	preimage := bytes.NewBuffer(nil)
	preimage.WriteString("tetra.surface-text.checked-privacy-join.v1\x00")
	preimage.Write(functionDigest[:])
	preimage.Write(summaryDigest[:])
	writeSurfacePrivacyStringV1(preimage, binding.CallsiteIdentity)
	_ = binary.Write(preimage, binary.BigEndian, uint16(len(binding.ActualValueRoles)))
	for _, role := range binding.ActualValueRoles {
		if strings.TrimSpace(role) == "" {
			return [32]byte{}, fmt.Errorf("Surface privacy actual-value role is empty")
		}
		writeSurfacePrivacyStringV1(preimage, role)
	}
	preimage.Write(intrinsicDigest[:])
	return sha256.Sum256(preimage.Bytes()), nil
}

func FinalizeSurfacePrivacyTemplatesV1(
	templates []SurfacePrivacyTemplateV1,
) ([]SurfacePrivacyTemplateV1, error) {
	byBytes := make(map[string]SurfacePrivacyTemplateV1, len(templates))
	for index, template := range templates {
		preimage, err := template.PreimageV1()
		if err != nil {
			return nil, fmt.Errorf("Surface privacy template %d: %w", index, err)
		}
		digest := sha256.Sum256(preimage)
		if template.TemplateDigest != ([32]byte{}) && template.TemplateDigest != digest {
			return nil, fmt.Errorf("Surface privacy template %d digest mismatch", index)
		}
		template.TemplateDigest = digest
		template.Ordinal = 0
		byBytes[string(preimage)] = template
	}
	if len(byBytes) > SurfacePrivacyTemplateLimitV1 {
		return nil, ErrSurfacePrivacyTemplateLimitV1
	}
	out := make([]SurfacePrivacyTemplateV1, 0, len(byBytes))
	for _, template := range byBytes {
		out = append(out, template)
	}
	sort.Slice(out, func(i, j int) bool {
		return bytes.Compare(out[i].TemplateDigest[:], out[j].TemplateDigest[:]) < 0
	})
	for index := range out {
		out[index].Ordinal = uint32(index)
	}
	return out, nil
}

func validateSurfacePrivacyValueV1(value SurfacePrivacyValueV1) error {
	if value.Class > 4 {
		return fmt.Errorf("Surface privacy class %d is invalid", value.Class)
	}
	if value.Flags&^uint8(7) != 0 {
		return fmt.Errorf("Surface privacy flags 0x%02x are invalid", value.Flags)
	}
	for _, value := range value.PurposeMask[:5] {
		if value != 0 {
			return fmt.Errorf("Surface privacy purpose mask sets a reserved bit")
		}
	}
	for _, value := range value.PurposeMask[8:] {
		if value != 0 {
			return fmt.Errorf("Surface privacy purpose mask sets a reserved bit")
		}
	}
	parents, err := canonicalSurfacePrivacyParentsV1(value.ProvenanceDigests)
	if err != nil || len(parents) != len(value.ProvenanceDigests) {
		return fmt.Errorf("Surface privacy provenance digests are not canonical")
	}
	return nil
}

func validateSurfacePrivacyTemplateFieldsV1(template SurfacePrivacyTemplateV1) error {
	value := SurfacePrivacyValueV1{
		Class:             template.Class,
		Flags:             template.Flags,
		PurposeMask:       template.PurposeMask,
		ProvenanceDigests: template.ParentDigests,
	}
	if err := validateSurfacePrivacyValueV1(value); err != nil {
		return err
	}
	if template.Flags&SurfacePrivacyFlagDynamicV1 != 0 {
		return ErrSurfacePrivacyDynamicTemplateV1
	}
	if template.SourceLocationDigest == ([32]byte{}) ||
		template.CheckedJoinDigest == ([32]byte{}) ||
		template.SinkPolicyDigest == ([32]byte{}) {
		return fmt.Errorf("Surface privacy template has a zero authority digest")
	}
	return validateSurfacePrivacyProvenanceShapeV1(
		template.ProvenanceKind,
		template.ProvenanceDepth,
		template.OperationID,
		len(template.ParentDigests),
	)
}

func validateSurfacePrivacyProvenanceShapeV1(
	kind uint16,
	depth uint16,
	operationID uint32,
	parents int,
) error {
	if depth == 0 || depth > 64 || parents > 16 {
		return fmt.Errorf("Surface privacy provenance exceeds a frozen bound")
	}
	switch kind {
	case SurfacePrivacyProvenanceSourceV1:
		if parents != 0 || operationID != 0 {
			return fmt.Errorf("Surface privacy SOURCE provenance shape is invalid")
		}
	case SurfacePrivacyProvenanceTransformV1:
		if parents != 1 || operationID != 0 {
			return fmt.Errorf("Surface privacy TRANSFORM provenance shape is invalid")
		}
	case SurfacePrivacyProvenanceJoinV1:
		if parents < 2 || operationID != 0 {
			return fmt.Errorf("Surface privacy JOIN provenance shape is invalid")
		}
	case SurfacePrivacyProvenanceTrustedRedactionV1:
		if parents != 1 || operationID == 0 {
			return fmt.Errorf("Surface privacy TRUSTED_REDACTION provenance shape is invalid")
		}
	default:
		return fmt.Errorf("Surface privacy provenance kind %d is invalid", kind)
	}
	return nil
}

func canonicalSurfacePrivacyParentsV1(
	parents [][32]byte,
) ([][32]byte, error) {
	out := append([][32]byte(nil), parents...)
	sort.Slice(out, func(i, j int) bool {
		return bytes.Compare(out[i][:], out[j][:]) < 0
	})
	unique := out[:0]
	for _, parent := range out {
		if parent == ([32]byte{}) {
			return nil, fmt.Errorf("Surface privacy provenance digest is zero")
		}
		if len(unique) == 0 || parent != unique[len(unique)-1] {
			unique = append(unique, parent)
		}
	}
	return unique, nil
}

func surfacePrivacyClassCodeV1(class string) (uint8, error) {
	switch class {
	case PrivacyClassPublicV1:
		return 0, nil
	case PrivacyClassInternalV1:
		return 1, nil
	case PrivacyClassSensitiveV1:
		return 2, nil
	case PrivacyClassSecretV1:
		return 3, nil
	case PrivacyClassCredentialV1:
		return 4, nil
	default:
		return 0, fmt.Errorf("Surface privacy class %q is invalid", class)
	}
}

func surfacePrivacyFlagsV1(flags []string) (uint8, error) {
	var out uint8
	for _, flag := range flags {
		switch flag {
		case "DYNAMIC":
			out |= SurfacePrivacyFlagDynamicV1
		case "IMPLICIT_FLOW":
			out |= SurfacePrivacyFlagImplicitFlowV1
		case "DECLASSIFIED_SINK_AUDIT":
			out |= SurfacePrivacyFlagDeclassifiedV1
		default:
			return 0, fmt.Errorf("Surface privacy flag %q is invalid", flag)
		}
	}
	return out, nil
}

func surfacePrivacyDigestBytesV1(
	label string,
	value string,
	allowPrefix bool,
) ([32]byte, error) {
	if allowPrefix {
		value = strings.TrimPrefix(value, "sha256:")
	}
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != sha256.Size {
		return [32]byte{}, fmt.Errorf("Surface privacy %s digest is invalid", label)
	}
	var out [32]byte
	copy(out[:], decoded)
	return out, nil
}

func writeSurfacePrivacyStringV1(buffer *bytes.Buffer, value string) {
	_ = binary.Write(buffer, binary.BigEndian, uint32(len(value)))
	buffer.WriteString(value)
}

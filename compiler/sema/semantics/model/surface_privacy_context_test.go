package model

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"testing"
)

func TestSurfacePrivacyTemplateExactPreimageAndJoinV1(t *testing.T) {
	left := surfacePrivacyTestValueV1(1, SurfacePrivacyFlagImplicitFlowV1, 0x22)
	right := surfacePrivacyTestValueV1(3, SurfacePrivacyFlagDeclassifiedV1, 0x11)
	left.PurposeMask[7] = 0x07
	right.PurposeMask[7] = 0x06
	request := SurfacePrivacyTemplateRequestV1{
		Values: []SurfacePrivacyValueV1{left, right},
		JoinBinding: SurfacePrivacyJoinBindingV1{
			FunctionContractDigest:     surfacePrivacyTestDigestTextV1(0x31),
			PrivacySummaryDigest:       surfacePrivacyTestDigestTextV1(0x32),
			ActualValueRoles:           []string{"initial_utf8", "accessibility_name"},
			CallsiteIdentity:           "main.tetra:12:5-12:44",
			IntrinsicCertificateDigest: surfacePrivacyTestDigestTextV1(0x33),
		},
		ProvenanceKind:       SurfacePrivacyProvenanceJoinV1,
		ProvenanceDepth:      2,
		SourceLocationDigest: surfacePrivacyTestDigestV1(0x41),
		SinkPolicyDigest:     surfacePrivacyTestDigestV1(0x42),
	}
	template, err := BuildSurfacePrivacyTemplateV1(request)
	if err != nil {
		t.Fatal(err)
	}
	if template.Class != 3 ||
		template.Flags != SurfacePrivacyFlagImplicitFlowV1|SurfacePrivacyFlagDeclassifiedV1 ||
		template.PurposeMask[7] != 0x06 || len(template.ParentDigests) != 2 ||
		template.ParentDigests[0][0] != 0x11 || template.ParentDigests[1][0] != 0x22 {
		t.Fatalf("joined template = %#v", template)
	}
	preimage, err := template.PreimageV1()
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	want.WriteString("tetra.surface-text.privacy-template.v1\x00")
	want.Write([]byte{3, SurfacePrivacyFlagImplicitFlowV1 | SurfacePrivacyFlagDeclassifiedV1, 0, 0})
	want.Write(template.PurposeMask[:])
	_ = binary.Write(&want, binary.BigEndian, uint16(SurfacePrivacyProvenanceJoinV1))
	_ = binary.Write(&want, binary.BigEndian, uint16(2))
	want.Write(template.SourceLocationDigest[:])
	_ = binary.Write(&want, binary.BigEndian, uint32(0))
	_ = binary.Write(&want, binary.BigEndian, uint16(2))
	_ = binary.Write(&want, binary.BigEndian, uint16(0))
	for _, parent := range template.ParentDigests {
		want.Write(parent[:])
	}
	want.Write(template.CheckedJoinDigest[:])
	want.Write(template.SinkPolicyDigest[:])
	if !bytes.Equal(preimage, want.Bytes()) || template.TemplateDigest != sha256.Sum256(preimage) {
		t.Fatal("Surface privacy template did not use the approved exact preimage")
	}
}

func TestSurfacePrivacyTemplatesDeduplicateSortAndRejectFifteenthV1(t *testing.T) {
	templates := make([]SurfacePrivacyTemplateV1, 0, SurfacePrivacyTemplateLimitV1+1)
	for index := 0; index < SurfacePrivacyTemplateLimitV1; index++ {
		templates = append(templates, surfacePrivacyTestTemplateV1(t, byte(index+1)))
	}
	templates = append(templates, templates[4])
	finalized, err := FinalizeSurfacePrivacyTemplatesV1(templates)
	if err != nil {
		t.Fatal(err)
	}
	if len(finalized) != SurfacePrivacyTemplateLimitV1 {
		t.Fatalf("template count = %d, want %d", len(finalized), SurfacePrivacyTemplateLimitV1)
	}
	for index, template := range finalized {
		if template.Ordinal != uint32(index) {
			t.Fatalf("template ordinal %d = %d", index, template.Ordinal)
		}
		if index > 0 && bytes.Compare(
			finalized[index-1].TemplateDigest[:],
			template.TemplateDigest[:],
		) >= 0 {
			t.Fatal("template digests are not a canonical sorted set")
		}
	}
	templates = templates[:SurfacePrivacyTemplateLimitV1]
	templates = append(templates, surfacePrivacyTestTemplateV1(t, 0xf0))
	if _, err := FinalizeSurfacePrivacyTemplatesV1(templates); !errors.Is(
		err,
		ErrSurfacePrivacyTemplateLimitV1,
	) {
		t.Fatalf("fifteenth template error = %v", err)
	}
}

func TestSurfacePrivacyDynamicJoinHasNoTemplateV1(t *testing.T) {
	value := surfacePrivacyTestValueV1(4, SurfacePrivacyFlagDynamicV1, 0x44)
	_, err := BuildSurfacePrivacyTemplateV1(SurfacePrivacyTemplateRequestV1{
		Values: []SurfacePrivacyValueV1{value},
		JoinBinding: SurfacePrivacyJoinBindingV1{
			FunctionContractDigest:     surfacePrivacyTestDigestTextV1(0x51),
			PrivacySummaryDigest:       surfacePrivacyTestDigestTextV1(0x52),
			ActualValueRoles:           []string{"unknown_dispatch"},
			CallsiteIdentity:           "indirect:1",
			IntrinsicCertificateDigest: surfacePrivacyTestDigestTextV1(0x53),
		},
		ProvenanceKind:       SurfacePrivacyProvenanceSourceV1,
		ProvenanceDepth:      1,
		SourceLocationDigest: surfacePrivacyTestDigestV1(0x54),
		SinkPolicyDigest:     surfacePrivacyTestDigestV1(0x55),
	})
	if !errors.Is(err, ErrSurfacePrivacyDynamicTemplateV1) {
		t.Fatalf("dynamic join error = %v", err)
	}
}

func surfacePrivacyTestTemplateV1(t *testing.T, marker byte) SurfacePrivacyTemplateV1 {
	t.Helper()
	template, err := BuildSurfacePrivacyTemplateV1(SurfacePrivacyTemplateRequestV1{
		Values: []SurfacePrivacyValueV1{surfacePrivacyTestValueV1(1, 0, marker)},
		JoinBinding: SurfacePrivacyJoinBindingV1{
			FunctionContractDigest:     surfacePrivacyTestDigestTextV1(marker + 1),
			PrivacySummaryDigest:       surfacePrivacyTestDigestTextV1(marker + 2),
			ActualValueRoles:           []string{"editor"},
			CallsiteIdentity:           string([]byte{'c', marker}),
			IntrinsicCertificateDigest: surfacePrivacyTestDigestTextV1(marker + 3),
		},
		ProvenanceKind:       SurfacePrivacyProvenanceTransformV1,
		ProvenanceDepth:      2,
		SourceLocationDigest: surfacePrivacyTestDigestV1(marker + 4),
		SinkPolicyDigest:     surfacePrivacyTestDigestV1(marker + 5),
	})
	if err != nil {
		t.Fatal(err)
	}
	return template
}

func surfacePrivacyTestValueV1(class, flags, marker byte) SurfacePrivacyValueV1 {
	var mask [32]byte
	mask[7] = 0x7f
	return SurfacePrivacyValueV1{
		Class:             class,
		Flags:             flags,
		PurposeMask:       mask,
		ProvenanceDigests: [][32]byte{surfacePrivacyTestDigestV1(marker)},
	}
}

func surfacePrivacyTestDigestV1(marker byte) [32]byte {
	var digest [32]byte
	for index := range digest {
		digest[index] = marker
	}
	return digest
}

func surfacePrivacyTestDigestTextV1(marker byte) string {
	digest := surfacePrivacyTestDigestV1(marker)
	const hex = "0123456789abcdef"
	out := make([]byte, 7+64)
	copy(out, "sha256:")
	for index, value := range digest {
		out[7+index*2] = hex[value>>4]
		out[8+index*2] = hex[value&15]
	}
	return string(out)
}

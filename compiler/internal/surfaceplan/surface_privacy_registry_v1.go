package surfaceplan

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics/model"
	"tetra_language/compiler/internal/semantics/policy"
)

type SurfacePrivacyRegistryEntryV1 struct {
	Ordinal          uint32
	DescriptorHandle uint64
	Template         model.SurfacePrivacyTemplateV1
	TemplateDigest   [32]byte
	ProvenanceDigest [32]byte
	DescriptorBytes  [runtimeabi.SurfacePrivacyDescriptorBytesV1]byte
	DescriptorDigest [32]byte
}

type SurfacePrivacyRegistryV1 struct {
	Digests             [SurfaceDomainOwnerCountV1][32]byte
	entryCount          uint32
	entries             [SurfaceDomainOwnerCountV1]SurfacePrivacyRegistryEntryV1
	templateTableDigest [32]byte
	subjectID           [16]byte
}

type SurfacePrivacyEntropyV1 func([]byte) error

func NewSurfacePrivacyRegistryV1(
	rootGeneration uint64,
	templates []model.SurfacePrivacyTemplateV1,
) (SurfacePrivacyRegistryV1, error) {
	return NewSurfacePrivacyRegistryWithEntropyV1(
		rootGeneration,
		templates,
		func(out []byte) error {
			_, err := rand.Read(out)
			return err
		},
	)
}

func NewSurfacePrivacyRegistryWithEntropyV1(
	rootGeneration uint64,
	templates []model.SurfacePrivacyTemplateV1,
	entropy SurfacePrivacyEntropyV1,
) (SurfacePrivacyRegistryV1, error) {
	if rootGeneration == 0 || rootGeneration > uint64(^uint32(0)) {
		return SurfacePrivacyRegistryV1{}, fmt.Errorf(
			"PRIVACY_ENTROPY: invalid Surface registry generation",
		)
	}
	if entropy == nil {
		return SurfacePrivacyRegistryV1{}, fmt.Errorf(
			"PRIVACY_ENTROPY: authenticated entropy service is absent",
		)
	}
	canonical, err := model.FinalizeSurfacePrivacyTemplatesV1(templates)
	if err != nil {
		return SurfacePrivacyRegistryV1{}, err
	}
	if len(canonical) == 0 || len(canonical) > SurfaceDomainOwnerCountV1 {
		return SurfacePrivacyRegistryV1{}, fmt.Errorf(
			"Surface privacy registry requires 1 through 14 templates",
		)
	}
	var registry SurfacePrivacyRegistryV1
	if err := entropy(registry.subjectID[:]); err != nil ||
		registry.subjectID == ([16]byte{}) {
		return SurfacePrivacyRegistryV1{}, fmt.Errorf(
			"PRIVACY_ENTROPY: cannot obtain a nonzero process subject ID",
		)
	}
	registry.entryCount = uint32(len(canonical))
	tableHash := sha256.New()
	tableHash.Write([]byte("tetra.surface-text.privacy-template-table.v1\x00"))
	var count [4]byte
	binary.BigEndian.PutUint32(count[:], registry.entryCount)
	tableHash.Write(count[:])
	seenDescriptors := make(map[[32]byte]struct{}, len(canonical))
	for index, template := range canonical {
		if template.Ordinal != uint32(index) {
			return SurfacePrivacyRegistryV1{}, fmt.Errorf(
				"Surface privacy registry template ordinal is not canonical",
			)
		}
		preimage, err := template.PreimageV1()
		if err != nil {
			return SurfacePrivacyRegistryV1{}, err
		}
		tableHash.Write(template.TemplateDigest[:])
		binary.BigEndian.PutUint32(count[:], uint32(len(preimage)))
		tableHash.Write(count[:])
		tableHash.Write(preimage)
		entry, err := materializeSurfacePrivacyEntryV1(
			rootGeneration,
			registry.subjectID,
			template,
		)
		if err != nil {
			return SurfacePrivacyRegistryV1{}, fmt.Errorf(
				"Surface privacy registry entry %d: %w",
				index,
				err,
			)
		}
		if _, duplicate := seenDescriptors[entry.DescriptorDigest]; duplicate {
			return SurfacePrivacyRegistryV1{}, fmt.Errorf(
				"Surface privacy descriptor %d aliases another ordinal",
				index,
			)
		}
		seenDescriptors[entry.DescriptorDigest] = struct{}{}
		registry.entries[index] = entry
		registry.Digests[index] = entry.DescriptorDigest
	}
	copy(registry.templateTableDigest[:], tableHash.Sum(nil))
	if err := registry.validateV1(rootGeneration); err != nil {
		return SurfacePrivacyRegistryV1{}, err
	}
	return registry, nil
}

func materializeSurfacePrivacyEntryV1(
	rootGeneration uint64,
	subjectID [16]byte,
	template model.SurfacePrivacyTemplateV1,
) (SurfacePrivacyRegistryEntryV1, error) {
	wantSink := policy.PrivacySinkPolicyDigestBytesV1()
	if template.SinkPolicyDigest != wantSink {
		return SurfacePrivacyRegistryEntryV1{}, fmt.Errorf(
			"template sink-policy digest is not the frozen registry",
		)
	}
	purposes := policy.PurposeMaskV1{}
	for index := range purposes {
		purposes[index] = binary.BigEndian.Uint64(
			template.PurposeMask[index*8 : (index+1)*8],
		)
	}
	node := policy.ProvenanceNodeV1{
		Kind:  policy.ProvenanceKindV1(template.ProvenanceKind),
		Class: policy.PrivacyClassV1(template.Class),
		Flags: template.Flags &
			(policy.ProvenanceImplicitFlowV1 | policy.ProvenanceDynamicV1),
		Purposes:             purposes,
		SubjectID:            subjectID,
		OperationID:          template.OperationID,
		SourceLocationDigest: template.SourceLocationDigest,
		Parents:              append([][32]byte(nil), template.ParentDigests...),
		Depth:                template.ProvenanceDepth,
	}
	provenanceDigest, _, err := node.DigestV1()
	if err != nil {
		return SurfacePrivacyRegistryEntryV1{}, err
	}
	descriptor := policy.PrivacyDescriptorV1{
		Class:            policy.PrivacyClassV1(template.Class),
		Flags:            template.Flags,
		Purposes:         purposes,
		SubjectID:        subjectID,
		ProvenanceDigest: provenanceDigest,
		SinkPolicyDigest: wantSink,
	}
	raw, err := descriptor.MarshalBinary()
	if err != nil {
		return SurfacePrivacyRegistryEntryV1{}, err
	}
	descriptorHash := sha256.New()
	descriptorHash.Write([]byte("tetra.privacy.descriptor.v1\x00"))
	descriptorHash.Write(raw)
	entry := SurfacePrivacyRegistryEntryV1{
		Ordinal:          template.Ordinal,
		DescriptorHandle: rootGeneration<<32 | uint64(template.Ordinal+1),
		Template:         cloneSurfacePrivacyTemplateV1(template),
		TemplateDigest:   template.TemplateDigest,
		ProvenanceDigest: provenanceDigest,
	}
	copy(entry.DescriptorBytes[:], raw)
	copy(entry.DescriptorDigest[:], descriptorHash.Sum(nil))
	return entry, nil
}

func cloneSurfacePrivacyTemplateV1(
	template model.SurfacePrivacyTemplateV1,
) model.SurfacePrivacyTemplateV1 {
	template.ParentDigests = append([][32]byte(nil), template.ParentDigests...)
	return template
}

func (registry SurfacePrivacyRegistryV1) validateV1(rootGeneration uint64) error {
	if rootGeneration == 0 || rootGeneration > uint64(^uint32(0)) ||
		registry.entryCount == 0 || registry.entryCount > SurfaceDomainOwnerCountV1 ||
		registry.subjectID == ([16]byte{}) ||
		registry.templateTableDigest == ([32]byte{}) {
		return fmt.Errorf("SURFACEOWNER1005 privacy registry header is invalid")
	}
	seenDescriptors := make(map[[32]byte]struct{}, registry.entryCount)
	for ordinal := uint32(0); ordinal < SurfaceDomainOwnerCountV1; ordinal++ {
		entry := registry.entries[ordinal]
		if ordinal >= registry.entryCount {
			if !surfacePrivacyRegistryEntryZeroV1(entry) ||
				registry.Digests[ordinal] != ([32]byte{}) {
				return fmt.Errorf("SURFACEOWNER1006 unassigned privacy row %d is nonzero", ordinal)
			}
			continue
		}
		if entry.Ordinal != ordinal ||
			entry.DescriptorHandle != rootGeneration<<32|uint64(ordinal+1) ||
			entry.TemplateDigest == ([32]byte{}) ||
			entry.ProvenanceDigest == ([32]byte{}) ||
			entry.DescriptorDigest == ([32]byte{}) {
			return fmt.Errorf("SURFACEOWNER1005 privacy row %d is incomplete", ordinal)
		}
		if registry.Digests[ordinal] != entry.DescriptorDigest {
			return fmt.Errorf("SURFACEOWNER1005 privacy digest index %d mismatch", ordinal)
		}
		preimage, err := entry.Template.PreimageV1()
		if err != nil || sha256.Sum256(preimage) != entry.TemplateDigest ||
			entry.Template.TemplateDigest != entry.TemplateDigest ||
			entry.Template.Ordinal != ordinal {
			return fmt.Errorf("SURFACEOWNER1005 privacy template %d is unauthenticated", ordinal)
		}
		descriptor, err := policy.ParsePrivacyDescriptorV1(entry.DescriptorBytes[:])
		if err != nil || descriptor.SubjectID != registry.subjectID ||
			descriptor.ProvenanceDigest != entry.ProvenanceDigest {
			return fmt.Errorf("SURFACEOWNER1005 privacy descriptor %d is invalid", ordinal)
		}
		hash := sha256.New()
		hash.Write([]byte("tetra.privacy.descriptor.v1\x00"))
		hash.Write(entry.DescriptorBytes[:])
		if !bytes.Equal(hash.Sum(nil), entry.DescriptorDigest[:]) {
			return fmt.Errorf("SURFACEOWNER1005 privacy descriptor %d digest mismatch", ordinal)
		}
		if _, duplicate := seenDescriptors[entry.DescriptorDigest]; duplicate {
			return fmt.Errorf("SURFACEOWNER1006 privacy digest %d aliases another ordinal", ordinal)
		}
		seenDescriptors[entry.DescriptorDigest] = struct{}{}
	}
	return nil
}

func surfacePrivacyRegistryEntryZeroV1(entry SurfacePrivacyRegistryEntryV1) bool {
	return entry.Ordinal == 0 && entry.DescriptorHandle == 0 &&
		entry.TemplateDigest == ([32]byte{}) &&
		entry.ProvenanceDigest == ([32]byte{}) &&
		entry.DescriptorBytes == ([runtimeabi.SurfacePrivacyDescriptorBytesV1]byte{}) &&
		entry.DescriptorDigest == ([32]byte{}) &&
		entry.Template.Class == 0 && entry.Template.Flags == 0 &&
		entry.Template.PurposeMask == ([32]byte{}) &&
		entry.Template.ProvenanceKind == 0 && entry.Template.ProvenanceDepth == 0 &&
		entry.Template.SourceLocationDigest == ([32]byte{}) &&
		entry.Template.OperationID == 0 && len(entry.Template.ParentDigests) == 0 &&
		entry.Template.CheckedJoinDigest == ([32]byte{}) &&
		entry.Template.SinkPolicyDigest == ([32]byte{}) &&
		entry.Template.TemplateDigest == ([32]byte{}) && entry.Template.Ordinal == 0
}

func (registry SurfacePrivacyRegistryV1) EntryCountV1() uint32 {
	return registry.entryCount
}

func (registry SurfacePrivacyRegistryV1) EntryV1(
	ordinal uint32,
) (SurfacePrivacyRegistryEntryV1, bool) {
	if ordinal >= registry.entryCount || ordinal >= SurfaceDomainOwnerCountV1 {
		return SurfacePrivacyRegistryEntryV1{}, false
	}
	entry := registry.entries[ordinal]
	entry.Template = cloneSurfacePrivacyTemplateV1(entry.Template)
	return entry, true
}

func (registry SurfacePrivacyRegistryV1) DescriptorDigestV1(
	ordinal uint32,
) ([32]byte, bool) {
	entry, ok := registry.EntryV1(ordinal)
	if !ok {
		return [32]byte{}, false
	}
	return entry.DescriptorDigest, true
}

func (registry SurfacePrivacyRegistryV1) CallContextV1(
	ordinal uint32,
) (callabi.PrivacyCallContextV1, error) {
	entry, ok := registry.EntryV1(ordinal)
	if !ok {
		return callabi.PrivacyCallContextV1{}, fmt.Errorf(
			"Surface privacy registry ordinal %d is unassigned",
			ordinal,
		)
	}
	context := callabi.PrivacyCallContextV1{
		DescriptorHandle:   entry.DescriptorHandle,
		RegistryHandle:     SurfaceRegistryHandleV1,
		RegistryGeneration: entry.DescriptorHandle >> 32,
		Ordinal:            uint64(ordinal),
	}
	for index := range context.DescriptorDigestQwords {
		context.DescriptorDigestQwords[index] = binary.LittleEndian.Uint64(
			entry.DescriptorDigest[index*8 : (index+1)*8],
		)
	}
	if err := callabi.ValidatePrivacyCallContextV1(context); err != nil {
		return callabi.PrivacyCallContextV1{}, err
	}
	return context, nil
}

func (registry SurfacePrivacyRegistryV1) TemplateTableDigestV1() [32]byte {
	return registry.templateTableDigest
}

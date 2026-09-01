package runtimeobjecttrust

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
)

// VerifiedPreimageV1 contains facts derived from one already linker-owned
// private wire image. It is not an origin capability and cannot authorize a
// privileged patch without linkcore's exact role permit.
type VerifiedPreimageV1 struct {
	Object                 *tobj.Object
	ObjectTableImage       []byte
	OrdinaryRelocations    []OrdinaryRelocationRowV1
	DeclarationBytes       []byte
	ClosedTargetBytes      []byte
	PreinjectionWireHash   [32]byte
	ObjectTableImageHash   [32]byte
	OrdinaryRelocationHash [32]byte
}

func VerifyPreinjectionV1(
	privateWire []byte,
	declaration RuntimeTrustDeclarationV1,
	entry ManifestEntryV1,
	sites []PrivilegedSiteV1,
) (VerifiedPreimageV1, error) {
	if len(privateWire) == 0 || len(privateWire) > 64<<20 ||
		uint64(len(privateWire)) != entry.PreinjectionWireBytes {
		return VerifiedPreimageV1{}, contentMismatchV1("pre-injection wire extent mismatch")
	}
	wireDigest := sha256.Sum256(privateWire)
	if !digestEqualV1(wireDigest, entry.PreinjectionWireDigest) {
		return VerifiedPreimageV1{}, contentMismatchV1("pre-injection wire digest mismatch")
	}
	if declaration.Role != entry.Role || declaration.Profile != entry.Profile ||
		declaration.Target != entry.Target || declaration.GeneratorVersion != entry.GeneratorVersion ||
		declaration.RequirementBits != entry.RequirementBits {
		return VerifiedPreimageV1{}, declarationErrorV1(
			"declaration identity does not match manifest entry",
		)
	}
	declarationBytes, err := MarshalDeclarationV1(declaration)
	if err != nil {
		return VerifiedPreimageV1{}, err
	}
	declarationDigest := sha256.Sum256(declarationBytes)
	if !digestEqualV1(declarationDigest, entry.DeclarationDigest) {
		return VerifiedPreimageV1{}, declarationErrorV1("declaration digest mismatch")
	}
	closedTargetBytes, err := MarshalClosedTargetsV1(entry.Role, declaration.ClosedTargets)
	if err != nil {
		return VerifiedPreimageV1{}, err
	}
	closedTargetDigest, err := ClosedTargetSetDigestCheckedV1(entry.Role, declaration.ClosedTargets)
	if err != nil {
		return VerifiedPreimageV1{}, err
	}
	if uint32(len(declaration.ClosedTargets)) != entry.AllowedTargetCount ||
		!digestEqualV1(closedTargetDigest, entry.AllowedTargetSetDigest) {
		return VerifiedPreimageV1{}, declarationErrorV1(
			"closed target set does not match manifest entry",
		)
	}
	object, err := tobj.ParseObject(privateWire)
	if err != nil {
		return VerifiedPreimageV1{}, contentMismatchV1("TOBJ parse: %v", err)
	}
	if object.Target != TargetNameV1(entry.Target) || object.Module != entry.Module {
		return VerifiedPreimageV1{}, contentMismatchV1("TOBJ target or module mismatch")
	}
	if object.RequirementProfile == nil ||
		uint64(object.RequirementProfile.Requirements) != entry.RequirementBits {
		return VerifiedPreimageV1{}, declarationErrorV1("TOBJ requirement bits mismatch")
	}
	table, err := tobj.ObjectContractTableBytesV1(*object.RequirementProfile)
	if err != nil {
		return VerifiedPreimageV1{}, declarationErrorV1("TOBJ table: %v", err)
	}
	tableDigest := sha256.Sum256(table)
	if uint32(len(table)) != entry.ObjectTableImageBytes ||
		!bytes.Equal(table, declaration.ObjectTableImage) ||
		!digestEqualV1(tableDigest, entry.ObjectTableImageDigest) {
		return VerifiedPreimageV1{}, declarationErrorV1("TOBJ table image mismatch")
	}
	if uint32(len(object.Code)) != entry.CodeBytes ||
		uint32(len(object.RData)) != entry.RDataBytes ||
		uint32(len(object.Data)) != entry.DataBytes ||
		!digestEqualV1(sha256.Sum256(object.Code), entry.CodeDigest) ||
		!digestEqualV1(sha256.Sum256(object.RData), entry.RDataDigest) ||
		!digestEqualV1(sha256.Sum256(object.Data), entry.DataDigest) {
		return VerifiedPreimageV1{}, contentMismatchV1("TOBJ section extent or digest mismatch")
	}
	relocations, err := CanonicalOrdinaryRelocationsV1(
		object,
		entry.Role,
		declaration.ClosedTargets,
	)
	if err != nil {
		return VerifiedPreimageV1{}, err
	}
	relocationDigest := OrdinaryRelocationDigestV1(relocations)
	if uint32(len(relocations)) != entry.OrdinaryRelocCount ||
		uint64(len(relocations))*64 != entry.CanonicalRelocBytes ||
		!digestEqualV1(relocationDigest, entry.OrdinaryRelocDigest) {
		return VerifiedPreimageV1{}, contentMismatchV1("canonical ordinary relocation mismatch")
	}
	if uint32(len(sites)) != entry.PrivilegedSiteCount ||
		!digestEqualV1(PrivilegedSiteDigestV1(sites), entry.PrivilegedSiteDigest) {
		return VerifiedPreimageV1{}, siteMismatchV1("privileged site set mismatch")
	}
	for siteIndex, site := range sites {
		if err := validateSiteV1(site, entry); err != nil {
			return VerifiedPreimageV1{}, instructionViolationV1("site %d: %v", siteIndex, err)
		}
		if site.SiteOrdinal != uint32(siteIndex) {
			return VerifiedPreimageV1{}, siteMismatchV1("site ordinal mismatch at %d", siteIndex)
		}
		instructionStart := int(site.InstructionOffset)
		instructionEnd := instructionStart + int(site.InstructionBytes)
		if instructionStart < 0 || instructionEnd > len(object.Code) {
			return VerifiedPreimageV1{}, instructionViolationV1(
				"site %d instruction is outside Code",
				siteIndex,
			)
		}
		var template []byte
		switch site.PatchKind {
		case PatchX64LEAR11RIPRel32V1:
			template = []byte{0x4c, 0x8d, 0x1d, 0, 0, 0, 0}
		case PatchX64CallRel32V1:
			template = []byte{0xe8, 0, 0, 0, 0}
		default:
			return VerifiedPreimageV1{}, instructionViolationV1(
				"site %d patch kind is invalid",
				siteIndex,
			)
		}
		if !bytes.Equal(object.Code[instructionStart:instructionEnd], template) {
			return VerifiedPreimageV1{}, instructionViolationV1(
				"site %d instruction template mismatch",
				siteIndex,
			)
		}
		patchStart := uint64(site.PatchOffset)
		patchEnd := patchStart + uint64(site.PatchWidth)
		if !allZeroV1(object.Code[patchStart:patchEnd]) {
			return VerifiedPreimageV1{}, placeholderMismatchV1(
				"site %d placeholder is nonzero",
				siteIndex,
			)
		}
		for relocationIndex, relocation := range object.Relocs {
			ordinaryStart := uint64(relocation.At)
			ordinaryEnd := ordinaryStart + 4
			if ordinaryStart < patchEnd && patchStart < ordinaryEnd {
				return VerifiedPreimageV1{}, siteMismatchV1(
					"site %d overlaps ordinary relocation %d",
					siteIndex,
					relocationIndex,
				)
			}
		}
	}
	if entry.EvidenceStopSyscallOffset != 0 {
		offset := entry.EvidenceStopSyscallOffset
		if offset+2 > uint64(len(object.Code)) ||
			!bytes.Equal(object.Code[offset:offset+2], []byte{0x0f, 0x05}) {
			return VerifiedPreimageV1{}, instructionViolationV1(
				"pinned evidence-stop syscall mismatch",
			)
		}
	}
	return VerifiedPreimageV1{
		Object:                 object,
		ObjectTableImage:       append([]byte(nil), table...),
		OrdinaryRelocations:    append([]OrdinaryRelocationRowV1(nil), relocations...),
		DeclarationBytes:       append([]byte(nil), declarationBytes...),
		ClosedTargetBytes:      append([]byte(nil), closedTargetBytes...),
		PreinjectionWireHash:   wireDigest,
		ObjectTableImageHash:   tableDigest,
		OrdinaryRelocationHash: relocationDigest,
	}, nil
}

func digestEqualV1(left, right [32]byte) bool {
	return subtle.ConstantTimeCompare(left[:], right[:]) == 1
}

func contentMismatchV1(format string, arguments ...any) error {
	return fmt.Errorf("RTM1005 content_digest_mismatch: "+format, arguments...)
}

func siteMismatchV1(format string, arguments ...any) error {
	return fmt.Errorf("RTM1006 site_set_mismatch: "+format, arguments...)
}

func placeholderMismatchV1(format string, arguments ...any) error {
	return fmt.Errorf("RTM1007 placeholder_mismatch: "+format, arguments...)
}

func instructionViolationV1(format string, arguments ...any) error {
	return fmt.Errorf("RTM1017 instruction_or_taint_violation: "+format, arguments...)
}

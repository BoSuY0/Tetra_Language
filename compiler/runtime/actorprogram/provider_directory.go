package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
)

const (
	ProviderRoleCountV2            = 6
	ProviderDirectoryHeaderBytesV2 = 128
	ProviderDirectoryRowBytesV2    = 192
	ProviderDirectoryBytesV2       = ProviderDirectoryHeaderBytesV2 +
		ProviderRoleCountV2*ProviderDirectoryRowBytesV2
	ProviderCodeAlignmentBytesV2 = 16
	ProviderMaxOwnedCodeBytesV2  = 65_536
	ProviderMaxSectionBytesV2    = 393_216
)

const providerDirectoryDomainV2 = "" +
	"tetra.actor-task-program-provider-directory.byte-bound.linux-x64.v2\x00"

const (
	ProviderRoleActorTrampolineV2 ProviderRoleV2 = 1
	ProviderRoleTaskTrampolineV2  ProviderRoleV2 = 2
	ProviderRoleActorValidatorV2  ProviderRoleV2 = 3
	ProviderRoleTaskValidatorV2   ProviderRoleV2 = 4
	ProviderRoleFatalV2           ProviderRoleV2 = 5
	ProviderRoleStartupVerifierV2 ProviderRoleV2 = 6
)

// The directory binds payload bytes to the successor's exact role ABIs.
// Its parser does not validate permit provenance or decode edge manifests.
// The production linker must prove that closure before any runtime use.
type ProviderRoleV2 uint16

type ProviderCodeV2 struct {
	Role                   ProviderRoleV2
	Code                   []byte
	SymbolIdentityDigest   DigestV1
	PreInjectionUnitDigest DigestV1
	EdgeManifestDigest     DigestV1
	EdgeCount              uint32
}

type ProviderDirectoryRowV2 struct {
	Role                   ProviderRoleV2
	EntryKind              EntryKindV1
	SpawnOperation         uint16
	CodeOffset             uint64
	CodeBytes              uint32
	SymbolIdentityDigest   DigestV1
	CallABIDigest          DigestV1
	PreInjectionUnitDigest DigestV1
	FinalCodeDigest        DigestV1
	EdgeManifestDigest     DigestV1
	EdgeCount              uint32
}

type ProviderDirectoryV2 struct {
	Bytes  []byte
	Code   []byte
	Digest DigestV1
	Rows   []ProviderDirectoryRowV2
}

func (directory ProviderDirectoryV2) Clone() ProviderDirectoryV2 {
	directory.Bytes = append([]byte(nil), directory.Bytes...)
	directory.Code = append([]byte(nil), directory.Code...)
	directory.Rows = append([]ProviderDirectoryRowV2(nil), directory.Rows...)
	return directory
}

func (directory ProviderDirectoryV2) Row(
	role ProviderRoleV2,
) (ProviderDirectoryRowV2, bool) {
	if role < 1 || role > ProviderRoleCountV2 || len(directory.Rows) != ProviderRoleCountV2 {
		return ProviderDirectoryRowV2{}, false
	}
	row := directory.Rows[int(role)-1]
	return row, row.Role == role
}

func BuildProviderDirectoryV2(
	providers []ProviderCodeV2,
) (ProviderDirectoryV2, error) {
	if len(providers) != ProviderRoleCountV2 {
		return ProviderDirectoryV2{}, fmt.Errorf(
			"Actor program dispatch v3: provider count %d, want %d",
			len(providers),
			ProviderRoleCountV2,
		)
	}
	permitDigest := BuiltinPermitContractDigestV2()
	code := make([]byte, 0)
	rows := make([]ProviderDirectoryRowV2, len(providers))
	var unitDigest DigestV1
	for index, provider := range providers {
		wantRole := ProviderRoleV2(index + 1)
		if provider.Role != wantRole {
			return ProviderDirectoryV2{}, fmt.Errorf(
				"Actor program dispatch v3: provider role %d is out of order",
				provider.Role,
			)
		}
		if len(provider.Code) == 0 || len(provider.Code) > ProviderMaxOwnedCodeBytesV2 {
			return ProviderDirectoryV2{}, fmt.Errorf(
				"Actor program dispatch v3: provider role %d Code extent %d is out of range",
				provider.Role,
				len(provider.Code),
			)
		}
		if zeroDigestV1(provider.SymbolIdentityDigest) ||
			zeroDigestV1(provider.PreInjectionUnitDigest) ||
			zeroDigestV1(provider.EdgeManifestDigest) {
			return ProviderDirectoryV2{}, fmt.Errorf(
				"Actor program dispatch v3: provider role %d has a zero identity digest",
				provider.Role,
			)
		}
		if index == 0 {
			unitDigest = provider.PreInjectionUnitDigest
		} else if provider.PreInjectionUnitDigest != unitDigest {
			return ProviderDirectoryV2{}, fmt.Errorf(
				"Actor program dispatch v3: provider pre-injection unit differs",
			)
		}
		offset := alignUp16V2(len(code))
		for len(code) < offset {
			code = append(code, 0x90)
		}
		kind, operation, callABI, err := providerRoleRulesV2(provider.Role)
		if err != nil {
			return ProviderDirectoryV2{}, err
		}
		rows[index] = ProviderDirectoryRowV2{
			Role:                   provider.Role,
			EntryKind:              kind,
			SpawnOperation:         operation,
			CodeOffset:             uint64(offset),
			CodeBytes:              uint32(len(provider.Code)),
			SymbolIdentityDigest:   provider.SymbolIdentityDigest,
			CallABIDigest:          callABI,
			PreInjectionUnitDigest: provider.PreInjectionUnitDigest,
			FinalCodeDigest:        sha256.Sum256(provider.Code),
			EdgeManifestDigest:     provider.EdgeManifestDigest,
			EdgeCount:              provider.EdgeCount,
		}
		code = append(code, provider.Code...)
	}
	if len(code) > ProviderMaxSectionBytesV2 {
		return ProviderDirectoryV2{}, fmt.Errorf(
			"Actor program dispatch v3: provider section exceeds %d bytes",
			ProviderMaxSectionBytesV2,
		)
	}
	raw := make([]byte, ProviderDirectoryBytesV2)
	copy(raw[0:8], []byte("TATPVD3\x00"))
	binary.LittleEndian.PutUint32(raw[8:12], 2)
	binary.LittleEndian.PutUint32(raw[12:16], ProviderDirectoryHeaderBytesV2)
	binary.LittleEndian.PutUint32(raw[16:20], ProviderDirectoryRowBytesV2)
	binary.LittleEndian.PutUint32(raw[20:24], ProviderRoleCountV2)
	binary.LittleEndian.PutUint32(raw[24:28], TargetIDV1)
	binary.LittleEndian.PutUint64(raw[32:40], uint64(len(code)))
	copy(raw[72:104], permitDigest[:])
	for index, row := range rows {
		rowStart := ProviderDirectoryHeaderBytesV2 +
			index*ProviderDirectoryRowBytesV2
		encodeProviderDirectoryRowV2(
			raw[rowStart:][:ProviderDirectoryRowBytesV2],
			row,
		)
	}
	digest := digestWithDomainV1(sha256.Sum256, providerDirectoryDomainV2, raw)
	copy(raw[40:72], digest[:])
	return parseProviderDirectoryV2(raw, code)
}

func encodeProviderDirectoryRowV2(raw []byte, row ProviderDirectoryRowV2) {
	binary.LittleEndian.PutUint16(raw[0:2], uint16(row.Role))
	binary.LittleEndian.PutUint16(raw[2:4], uint16(row.EntryKind))
	binary.LittleEndian.PutUint16(raw[4:6], row.SpawnOperation)
	binary.LittleEndian.PutUint64(raw[8:16], row.CodeOffset)
	binary.LittleEndian.PutUint32(raw[16:20], row.CodeBytes)
	binary.LittleEndian.PutUint32(raw[20:24], ProviderCodeAlignmentBytesV2)
	copy(raw[24:56], row.SymbolIdentityDigest[:])
	copy(raw[56:88], row.CallABIDigest[:])
	copy(raw[88:120], row.PreInjectionUnitDigest[:])
	copy(raw[120:152], row.FinalCodeDigest[:])
	copy(raw[152:184], row.EdgeManifestDigest[:])
	binary.LittleEndian.PutUint32(raw[184:188], row.EdgeCount)
}

func parseProviderDirectoryV2(
	raw []byte,
	code []byte,
) (ProviderDirectoryV2, error) {
	if len(raw) != ProviderDirectoryBytesV2 ||
		string(raw[0:8]) != "TATPVD3\x00" ||
		binary.LittleEndian.Uint32(raw[8:12]) != 2 ||
		binary.LittleEndian.Uint32(raw[12:16]) != ProviderDirectoryHeaderBytesV2 ||
		binary.LittleEndian.Uint32(raw[16:20]) != ProviderDirectoryRowBytesV2 ||
		binary.LittleEndian.Uint32(raw[20:24]) != ProviderRoleCountV2 ||
		binary.LittleEndian.Uint32(raw[24:28]) != TargetIDV1 ||
		binary.LittleEndian.Uint32(raw[28:32]) != 0 ||
		binary.LittleEndian.Uint64(raw[32:40]) != uint64(len(code)) ||
		!allZeroV1(raw[104:128]) {
		return ProviderDirectoryV2{}, fmt.Errorf(
			"Actor program dispatch v3: provider directory header mismatch",
		)
	}
	permitDigest := BuiltinPermitContractDigestV2()
	if !bytes.Equal(raw[72:104], permitDigest[:]) {
		return ProviderDirectoryV2{}, fmt.Errorf(
			"Actor program dispatch v3: provider permit digest mismatch",
		)
	}
	digestInput := append([]byte(nil), raw...)
	zeroBytesV1(digestInput[40:72])
	digest := digestWithDomainV1(sha256.Sum256, providerDirectoryDomainV2, digestInput)
	if !bytes.Equal(raw[40:72], digest[:]) {
		return ProviderDirectoryV2{}, fmt.Errorf(
			"Actor program dispatch v3: provider directory digest mismatch",
		)
	}
	rows := make([]ProviderDirectoryRowV2, ProviderRoleCountV2)
	var unitDigest DigestV1
	previousEnd := uint64(0)
	for index := range rows {
		rowStart := ProviderDirectoryHeaderBytesV2 +
			index*ProviderDirectoryRowBytesV2
		rowRaw := raw[rowStart:][:ProviderDirectoryRowBytesV2]
		row := ProviderDirectoryRowV2{
			Role:           ProviderRoleV2(binary.LittleEndian.Uint16(rowRaw[0:2])),
			EntryKind:      EntryKindV1(binary.LittleEndian.Uint16(rowRaw[2:4])),
			SpawnOperation: binary.LittleEndian.Uint16(rowRaw[4:6]),
			CodeOffset:     binary.LittleEndian.Uint64(rowRaw[8:16]),
			CodeBytes:      binary.LittleEndian.Uint32(rowRaw[16:20]),
			EdgeCount:      binary.LittleEndian.Uint32(rowRaw[184:188]),
		}
		copy(row.SymbolIdentityDigest[:], rowRaw[24:56])
		copy(row.CallABIDigest[:], rowRaw[56:88])
		copy(row.PreInjectionUnitDigest[:], rowRaw[88:120])
		copy(row.FinalCodeDigest[:], rowRaw[120:152])
		copy(row.EdgeManifestDigest[:], rowRaw[152:184])
		wantRole := ProviderRoleV2(index + 1)
		kind, operation, callABI, roleErr := providerRoleRulesV2(wantRole)
		wantOffset := uint64(0)
		if index > 0 {
			wantOffset = uint64(alignUp16V2(int(previousEnd)))
		}
		if roleErr != nil || row.Role != wantRole || row.EntryKind != kind ||
			row.SpawnOperation != operation || row.CallABIDigest != callABI ||
			binary.LittleEndian.Uint16(rowRaw[6:8]) != 0 ||
			binary.LittleEndian.Uint32(rowRaw[20:24]) != ProviderCodeAlignmentBytesV2 ||
			binary.LittleEndian.Uint32(rowRaw[188:192]) != 0 ||
			row.CodeOffset != wantOffset || row.CodeBytes == 0 ||
			row.CodeBytes > ProviderMaxOwnedCodeBytesV2 ||
			zeroDigestV1(row.SymbolIdentityDigest) ||
			zeroDigestV1(row.PreInjectionUnitDigest) ||
			zeroDigestV1(row.FinalCodeDigest) ||
			zeroDigestV1(row.EdgeManifestDigest) {
			return ProviderDirectoryV2{}, fmt.Errorf(
				"Actor program dispatch v3: provider row %d mismatch",
				index,
			)
		}
		end, ok := checkedAddU64V2(row.CodeOffset, uint64(row.CodeBytes))
		if !ok || end > uint64(len(code)) {
			return ProviderDirectoryV2{}, fmt.Errorf(
				"Actor program dispatch v3: provider row %d extent mismatch",
				index,
			)
		}
		if index > 0 && !allByteV2(code[previousEnd:row.CodeOffset], 0x90) {
			return ProviderDirectoryV2{}, fmt.Errorf(
				"Actor program dispatch v3: provider padding mismatch",
			)
		}
		codeDigest := sha256.Sum256(code[row.CodeOffset:end])
		if row.FinalCodeDigest != codeDigest {
			return ProviderDirectoryV2{}, fmt.Errorf(
				"Actor program dispatch v3: provider Code digest mismatch",
			)
		}
		if index == 0 {
			unitDigest = row.PreInjectionUnitDigest
		} else if row.PreInjectionUnitDigest != unitDigest {
			return ProviderDirectoryV2{}, fmt.Errorf(
				"Actor program dispatch v3: provider unit digest mismatch",
			)
		}
		previousEnd = end
		rows[index] = row
	}
	if previousEnd != uint64(len(code)) || len(code) > ProviderMaxSectionBytesV2 {
		return ProviderDirectoryV2{}, fmt.Errorf(
			"Actor program dispatch v3: provider section extent mismatch",
		)
	}
	return ProviderDirectoryV2{
		Bytes:  append([]byte(nil), raw...),
		Code:   append([]byte(nil), code...),
		Digest: digest,
		Rows:   rows,
	}, nil
}

func providerRoleRulesV2(
	role ProviderRoleV2,
) (EntryKindV1, uint16, DigestV1, error) {
	var kind EntryKindV1
	var operation uint16
	var abiRole DispatchRoleV3
	switch role {
	case ProviderRoleActorTrampolineV2:
		kind, operation = EntryKindActorV1, SpawnOperationActorV1
		abiRole = DispatchRoleActorTrampolineV3
	case ProviderRoleTaskTrampolineV2:
		kind, operation = EntryKindTaskV1, SpawnOperationTaskV1
		abiRole = DispatchRoleTaskTrampolineV3
	case ProviderRoleActorValidatorV2:
		kind, operation = EntryKindActorV1, SpawnOperationActorV1
		abiRole = DispatchRoleActorValidatorV3
	case ProviderRoleTaskValidatorV2:
		kind, operation = EntryKindTaskV1, SpawnOperationTaskV1
		abiRole = DispatchRoleTaskValidatorV3
	case ProviderRoleFatalV2:
		abiRole = DispatchRoleFatalV3
	case ProviderRoleStartupVerifierV2:
		abiRole = DispatchRoleStartupVerifierV3
	default:
		return 0, 0, DigestV1{}, fmt.Errorf(
			"Actor program dispatch v3: invalid provider role %d",
			role,
		)
	}
	digest, err := DispatchRoleCallABIDigestV3(abiRole)
	return kind, operation, digest, err
}

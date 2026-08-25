package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"sort"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	DispatchNodeBytesV2           = 23
	DispatchFailureBytesV2        = 11
	DispatchAlignmentBytesV2      = 16
	DispatchMaxComparisonsV2      = 13
	DispatchMaxSectionBytesV2     = 94_256
	DispatchFixtureLeafBytesV2    = 10
	DispatchFixtureLeafExtentV2   = 16
	ProgramEntryTrampolineBytesV2 = 22

	ProviderRoleCountV1            = 6
	ProviderDirectoryHeaderBytesV1 = 128
	ProviderDirectoryRowBytesV1    = 192
	ProviderDirectoryBytesV1       = ProviderDirectoryHeaderBytesV1 +
		ProviderRoleCountV1*ProviderDirectoryRowBytesV1
	ProviderCodeAlignmentBytesV1 = 16
	ProviderMaxOwnedCodeBytesV1  = 65_536
	ProviderMaxSectionBytesV1    = 393_216

	LeafDirectoryHeaderBytesV1 = 128
	LeafDirectoryRowBytesV1    = 192
	LeafMaxOwnedCodeBytesV1    = 65_536
	LeafMaxSectionBytesV1      = 268_435_456

	RuntimeLocatorBytesV1     = 768
	RuntimeLocatorPageBytesV1 = 4_096

	RuntimeLocatorContentDomainV1 = "tetra.actor-task-program-runtime-locator.linux-x64.v1\x00"

	dispatchCaseDomainV2 = "tetra.actor-task-program-dispatch-case.v1\x00"
	dispatchPlanDomainV2 = "tetra.actor-task-program-dispatch-plan." +
		"provider-bound.linux-x64.v2\x00"
	providerDirectoryDomainV1 = "tetra.actor-task-program-provider-directory." +
		"byte-bound.linux-x64.v1\x00"
	leafDirectoryDomainV1 = "tetra.actor-task-program-leaf-directory." +
		"byte-bound.linux-x64.v1\x00"
	leafRelocationManifestDomainV1 = "tetra.actor-task-program-leaf-relocation-manifest." +
		"linux-x64.v1\x00"
)

const (
	ProviderRoleActorTrampolineV1 ProviderRoleV1 = 1
	ProviderRoleTaskTrampolineV1  ProviderRoleV1 = 2
	ProviderRoleActorValidatorV1  ProviderRoleV1 = 3
	ProviderRoleTaskValidatorV1   ProviderRoleV1 = 4
	ProviderRoleFatalV1           ProviderRoleV1 = 5
	ProviderRoleStartupVerifierV1 ProviderRoleV1 = 6
)

const (
	actorLeafCallABISHA256V2 = "2e1fa2dffb0ec48a55400d4b5723dce4f5134bbd6d77242b5d78b60d6097c1ef"
	taskLeafCallABISHA256V2  = "c62898152c10d4e20805a31d85076d75c805d24b840ef03a1047c071c2dfd602"

	actorTrampolineCallABISHA256V2 = "0b99ad4734e25a5620cad044431f0968bbc9e004eab60e29ad4ae3566ab796be"
	taskTrampolineCallABISHA256V2  = "ba86abc7cb09df8e7404957eaf14d515ec2143b08585056023201a2160916ecd"
	actorValidatorCallABISHA256V2  = "a9d8476e06cf8f30a9290a9c72db76fc86c90b78d6f77d7679606257860ff972"
	taskValidatorCallABISHA256V2   = "8d30cada4af8cddb9ba6d16dc29b32796164c8ce386f02f285b47c824365d669"
	fatalCallABISHA256V2           = "534a4321995cd02b307747b499d78d062be8f1b033e0516676f3ebbc375b1d17"
	startupVerifierCallABISHA256V2 = "2332f1f75fa0fbcd451e52133de55ac26f01deae1a1d044621fba6ef8846a89d"

	builtinPermitContractSHA256V1 = "2f093923fc33e4d1b41a6517733b3c437e063d5f5920292150ba3e3f036fed38"
)

type ProviderRoleV1 uint16

type ProviderCodeV1 struct {
	Role                   ProviderRoleV1
	Code                   []byte
	SymbolIdentityDigest   DigestV1
	PreInjectionUnitDigest DigestV1
	EdgeManifestDigest     DigestV1
	EdgeCount              uint32
}

type ProviderDirectoryRowV1 struct {
	Role                   ProviderRoleV1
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

type ProviderDirectoryV1 struct {
	Bytes  []byte
	Code   []byte
	Digest DigestV1
	Rows   []ProviderDirectoryRowV1
}

func (directory ProviderDirectoryV1) Clone() ProviderDirectoryV1 {
	directory.Bytes = append([]byte(nil), directory.Bytes...)
	directory.Code = append([]byte(nil), directory.Code...)
	directory.Rows = append([]ProviderDirectoryRowV1(nil), directory.Rows...)
	return directory
}

func (directory ProviderDirectoryV1) Row(
	role ProviderRoleV1,
) (ProviderDirectoryRowV1, bool) {
	if role < 1 || role > ProviderRoleCountV1 || len(directory.Rows) != ProviderRoleCountV1 {
		return ProviderDirectoryRowV1{}, false
	}
	row := directory.Rows[int(role)-1]
	return row, row.Role == role
}

func BuildProviderDirectoryV1(
	providers []ProviderCodeV1,
) (ProviderDirectoryV1, error) {
	if len(providers) != ProviderRoleCountV1 {
		return ProviderDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: provider count %d, want %d",
			len(providers),
			ProviderRoleCountV1,
		)
	}
	permitDigest, err := parseDigestHexV1(builtinPermitContractSHA256V1)
	if err != nil {
		return ProviderDirectoryV1{}, err
	}
	code := make([]byte, 0)
	rows := make([]ProviderDirectoryRowV1, len(providers))
	var unitDigest DigestV1
	for index, provider := range providers {
		wantRole := ProviderRoleV1(index + 1)
		if provider.Role != wantRole {
			return ProviderDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: provider role %d is out of order",
				provider.Role,
			)
		}
		if len(provider.Code) == 0 || len(provider.Code) > ProviderMaxOwnedCodeBytesV1 {
			return ProviderDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: provider role %d Code extent %d is out of range",
				provider.Role,
				len(provider.Code),
			)
		}
		if zeroDigestV1(provider.SymbolIdentityDigest) ||
			zeroDigestV1(provider.PreInjectionUnitDigest) ||
			zeroDigestV1(provider.EdgeManifestDigest) {
			return ProviderDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: provider role %d has a zero identity digest",
				provider.Role,
			)
		}
		if index == 0 {
			unitDigest = provider.PreInjectionUnitDigest
		} else if provider.PreInjectionUnitDigest != unitDigest {
			return ProviderDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: provider pre-injection unit differs",
			)
		}
		offset := alignUp16V2(len(code))
		for len(code) < offset {
			code = append(code, 0x90)
		}
		kind, operation, callABI, err := providerRoleRulesV1(provider.Role)
		if err != nil {
			return ProviderDirectoryV1{}, err
		}
		rows[index] = ProviderDirectoryRowV1{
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
	if len(code) > ProviderMaxSectionBytesV1 {
		return ProviderDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: provider section exceeds %d bytes",
			ProviderMaxSectionBytesV1,
		)
	}
	raw := make([]byte, ProviderDirectoryBytesV1)
	copy(raw[0:8], []byte("TATPVD2\x00"))
	binary.LittleEndian.PutUint32(raw[8:12], 1)
	binary.LittleEndian.PutUint32(raw[12:16], ProviderDirectoryHeaderBytesV1)
	binary.LittleEndian.PutUint32(raw[16:20], ProviderDirectoryRowBytesV1)
	binary.LittleEndian.PutUint32(raw[20:24], ProviderRoleCountV1)
	binary.LittleEndian.PutUint32(raw[24:28], TargetIDV1)
	binary.LittleEndian.PutUint64(raw[32:40], uint64(len(code)))
	copy(raw[72:104], permitDigest[:])
	for index, row := range rows {
		rowStart := ProviderDirectoryHeaderBytesV1 +
			index*ProviderDirectoryRowBytesV1
		encodeProviderDirectoryRowV1(
			raw[rowStart:][:ProviderDirectoryRowBytesV1],
			row,
		)
	}
	digest := digestWithDomainV1(sha256.Sum256, providerDirectoryDomainV1, raw)
	copy(raw[40:72], digest[:])
	return parseProviderDirectoryV1(raw, code)
}

func encodeProviderDirectoryRowV1(raw []byte, row ProviderDirectoryRowV1) {
	binary.LittleEndian.PutUint16(raw[0:2], uint16(row.Role))
	binary.LittleEndian.PutUint16(raw[2:4], uint16(row.EntryKind))
	binary.LittleEndian.PutUint16(raw[4:6], row.SpawnOperation)
	binary.LittleEndian.PutUint64(raw[8:16], row.CodeOffset)
	binary.LittleEndian.PutUint32(raw[16:20], row.CodeBytes)
	binary.LittleEndian.PutUint32(raw[20:24], ProviderCodeAlignmentBytesV1)
	copy(raw[24:56], row.SymbolIdentityDigest[:])
	copy(raw[56:88], row.CallABIDigest[:])
	copy(raw[88:120], row.PreInjectionUnitDigest[:])
	copy(raw[120:152], row.FinalCodeDigest[:])
	copy(raw[152:184], row.EdgeManifestDigest[:])
	binary.LittleEndian.PutUint32(raw[184:188], row.EdgeCount)
}

func parseProviderDirectoryV1(
	raw []byte,
	code []byte,
) (ProviderDirectoryV1, error) {
	if len(raw) != ProviderDirectoryBytesV1 ||
		string(raw[0:8]) != "TATPVD2\x00" ||
		binary.LittleEndian.Uint32(raw[8:12]) != 1 ||
		binary.LittleEndian.Uint32(raw[12:16]) != ProviderDirectoryHeaderBytesV1 ||
		binary.LittleEndian.Uint32(raw[16:20]) != ProviderDirectoryRowBytesV1 ||
		binary.LittleEndian.Uint32(raw[20:24]) != ProviderRoleCountV1 ||
		binary.LittleEndian.Uint32(raw[24:28]) != TargetIDV1 ||
		binary.LittleEndian.Uint32(raw[28:32]) != 0 ||
		binary.LittleEndian.Uint64(raw[32:40]) != uint64(len(code)) ||
		!allZeroV1(raw[104:128]) {
		return ProviderDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: provider directory header mismatch",
		)
	}
	permitDigest, err := parseDigestHexV1(builtinPermitContractSHA256V1)
	if err != nil {
		return ProviderDirectoryV1{}, err
	}
	if !bytes.Equal(raw[72:104], permitDigest[:]) {
		return ProviderDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: provider permit digest mismatch",
		)
	}
	digestInput := append([]byte(nil), raw...)
	zeroBytesV1(digestInput[40:72])
	digest := digestWithDomainV1(sha256.Sum256, providerDirectoryDomainV1, digestInput)
	if !bytes.Equal(raw[40:72], digest[:]) {
		return ProviderDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: provider directory digest mismatch",
		)
	}
	rows := make([]ProviderDirectoryRowV1, ProviderRoleCountV1)
	var unitDigest DigestV1
	previousEnd := uint64(0)
	for index := range rows {
		rowStart := ProviderDirectoryHeaderBytesV1 +
			index*ProviderDirectoryRowBytesV1
		rowRaw := raw[rowStart:][:ProviderDirectoryRowBytesV1]
		row := ProviderDirectoryRowV1{
			Role:           ProviderRoleV1(binary.LittleEndian.Uint16(rowRaw[0:2])),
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
		wantRole := ProviderRoleV1(index + 1)
		kind, operation, callABI, roleErr := providerRoleRulesV1(wantRole)
		wantOffset := uint64(0)
		if index > 0 {
			wantOffset = uint64(alignUp16V2(int(previousEnd)))
		}
		if roleErr != nil || row.Role != wantRole || row.EntryKind != kind ||
			row.SpawnOperation != operation || row.CallABIDigest != callABI ||
			binary.LittleEndian.Uint16(rowRaw[6:8]) != 0 ||
			binary.LittleEndian.Uint32(rowRaw[20:24]) != ProviderCodeAlignmentBytesV1 ||
			binary.LittleEndian.Uint32(rowRaw[188:192]) != 0 ||
			row.CodeOffset != wantOffset || row.CodeBytes == 0 ||
			row.CodeBytes > ProviderMaxOwnedCodeBytesV1 ||
			zeroDigestV1(row.SymbolIdentityDigest) ||
			zeroDigestV1(row.PreInjectionUnitDigest) ||
			zeroDigestV1(row.FinalCodeDigest) ||
			zeroDigestV1(row.EdgeManifestDigest) {
			return ProviderDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: provider row %d mismatch",
				index,
			)
		}
		end, ok := checkedAddU64V2(row.CodeOffset, uint64(row.CodeBytes))
		if !ok || end > uint64(len(code)) {
			return ProviderDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: provider row %d extent mismatch",
				index,
			)
		}
		if index > 0 && !allByteV2(code[previousEnd:row.CodeOffset], 0x90) {
			return ProviderDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: provider padding mismatch",
			)
		}
		codeDigest := sha256.Sum256(code[row.CodeOffset:end])
		if row.FinalCodeDigest != codeDigest {
			return ProviderDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: provider Code digest mismatch",
			)
		}
		if index == 0 {
			unitDigest = row.PreInjectionUnitDigest
		} else if row.PreInjectionUnitDigest != unitDigest {
			return ProviderDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: provider unit digest mismatch",
			)
		}
		previousEnd = end
		rows[index] = row
	}
	if previousEnd != uint64(len(code)) || len(code) > ProviderMaxSectionBytesV1 {
		return ProviderDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: provider section extent mismatch",
		)
	}
	return ProviderDirectoryV1{
		Bytes:  append([]byte(nil), raw...),
		Code:   append([]byte(nil), code...),
		Digest: digest,
		Rows:   rows,
	}, nil
}

func providerRoleRulesV1(
	role ProviderRoleV1,
) (EntryKindV1, uint16, DigestV1, error) {
	var kind EntryKindV1
	var operation uint16
	var digestText string
	switch role {
	case ProviderRoleActorTrampolineV1:
		kind, operation = EntryKindActorV1, SpawnOperationActorV1
		digestText = actorTrampolineCallABISHA256V2
	case ProviderRoleTaskTrampolineV1:
		kind, operation = EntryKindTaskV1, SpawnOperationTaskV1
		digestText = taskTrampolineCallABISHA256V2
	case ProviderRoleActorValidatorV1:
		kind, operation = EntryKindActorV1, SpawnOperationActorV1
		digestText = actorValidatorCallABISHA256V2
	case ProviderRoleTaskValidatorV1:
		kind, operation = EntryKindTaskV1, SpawnOperationTaskV1
		digestText = taskValidatorCallABISHA256V2
	case ProviderRoleFatalV1:
		digestText = fatalCallABISHA256V2
	case ProviderRoleStartupVerifierV1:
		digestText = startupVerifierCallABISHA256V2
	default:
		return 0, 0, DigestV1{}, fmt.Errorf(
			"Actor program dispatch v2: invalid provider role %d",
			role,
		)
	}
	digest, err := parseDigestHexV1(digestText)
	return kind, operation, digest, err
}

type LeafCodeV1 struct {
	EntryID                  uint32
	Code                     []byte
	RelocationManifestDigest DigestV1
}

type LeafDirectoryRowV1 struct {
	EntryID                  uint32
	EntryKind                EntryKindV1
	SpawnOperation           uint16
	LeafOffset               uint64
	LeafBytes                uint32
	AlignedLeafBytes         uint32
	RowDigest                DigestV1
	EntrySymbolDigest        DigestV1
	LeafCallABIDigest        DigestV1
	FinalCodeDigest          DigestV1
	RelocationManifestDigest DigestV1
}

type LeafDirectoryV1 struct {
	Bytes  []byte
	Code   []byte
	Digest DigestV1
	Rows   []LeafDirectoryRowV1
}

func (directory LeafDirectoryV1) Clone() LeafDirectoryV1 {
	directory.Bytes = append([]byte(nil), directory.Bytes...)
	directory.Code = append([]byte(nil), directory.Code...)
	directory.Rows = append([]LeafDirectoryRowV1(nil), directory.Rows...)
	return directory
}

func (directory LeafDirectoryV1) Row(
	entryID uint32,
) (LeafDirectoryRowV1, bool) {
	index := sort.Search(len(directory.Rows), func(index int) bool {
		return directory.Rows[index].EntryID >= entryID
	})
	if index >= len(directory.Rows) || directory.Rows[index].EntryID != entryID {
		return LeafDirectoryRowV1{}, false
	}
	return directory.Rows[index], true
}

func BuildFixtureLeafSectionV2(
	registry RegistryV1,
	leafSectionAddress uint64,
	registryAddress uint64,
) (LeafDirectoryV1, error) {
	parsed, err := validatedDispatchRegistryV2(registry)
	if err != nil {
		return LeafDirectoryV1{}, err
	}
	if leafSectionAddress%DispatchAlignmentBytesV2 != 0 ||
		registryAddress%RegistryAlignmentBytesV1 != 0 {
		return LeafDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: fixture placement alignment mismatch",
		)
	}
	leaves := make([]LeafCodeV1, len(parsed.Rows))
	for index, row := range parsed.Rows {
		leafOffset := uint64(index * DispatchFixtureLeafExtentV2)
		next, ok := checkedAddU64V2(leafSectionAddress, leafOffset+7)
		if !ok {
			return LeafDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: fixture leaf address overflow",
			)
		}
		rowOffset := uint64(HeaderBytesV1 + index*RowBytesV1)
		rowAddress, ok := checkedAddU64V2(registryAddress, rowOffset)
		if !ok {
			return LeafDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: fixture row address overflow",
			)
		}
		displacement, err := DirectRel32V2(next, rowAddress)
		if err != nil {
			return LeafDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: fixture row %#x: %w",
				row.EntryID,
				err,
			)
		}
		code := make([]byte, DispatchFixtureLeafBytesV2)
		copy(code[0:3], []byte{0x4c, 0x8d, 0x1d})
		binary.LittleEndian.PutUint32(code[3:7], uint32(displacement))
		copy(code[7:10], []byte{0x31, 0xc0, 0xc3})
		leaves[index] = LeafCodeV1{
			EntryID:                  row.EntryID,
			Code:                     code,
			RelocationManifestDigest: fixtureLeafRelocationDigestV2(row, rowOffset),
		}
	}
	return BuildLeafDirectoryV1(
		parsed,
		leafSectionAddress,
		registryAddress,
		leaves,
	)
}

func BuildLeafDirectoryV1(
	registry RegistryV1,
	leafSectionAddress uint64,
	registryAddress uint64,
	leaves []LeafCodeV1,
) (LeafDirectoryV1, error) {
	parsed, err := validatedDispatchRegistryV2(registry)
	if err != nil {
		return LeafDirectoryV1{}, err
	}
	if leafSectionAddress%DispatchAlignmentBytesV2 != 0 ||
		registryAddress%RegistryAlignmentBytesV1 != 0 {
		return LeafDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: leaf placement alignment mismatch",
		)
	}
	if len(leaves) != len(parsed.Rows) {
		return LeafDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: leaf count %d, want %d",
			len(leaves),
			len(parsed.Rows),
		)
	}
	leaves = cloneLeafCodesV1(leaves)
	sort.Slice(leaves, func(left, right int) bool {
		return leaves[left].EntryID < leaves[right].EntryID
	})
	code := make([]byte, 0)
	rows := make([]LeafDirectoryRowV1, len(leaves))
	for index, leaf := range leaves {
		registryRow := parsed.Rows[index]
		if leaf.EntryID != registryRow.EntryID {
			return LeafDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: leaf ID %#x, want %#x",
				leaf.EntryID,
				registryRow.EntryID,
			)
		}
		if len(leaf.Code) < 7 || len(leaf.Code) > LeafMaxOwnedCodeBytesV1 ||
			zeroDigestV1(leaf.RelocationManifestDigest) {
			return LeafDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: leaf %#x extent or manifest mismatch",
				leaf.EntryID,
			)
		}
		offset := uint64(len(code))
		if err := validateLeafPrefixV1(
			leaf.Code,
			leafSectionAddress,
			offset,
			registryAddress,
			uint64(HeaderBytesV1+index*RowBytesV1),
		); err != nil {
			return LeafDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: leaf %#x: %w",
				leaf.EntryID,
				err,
			)
		}
		callABI, err := leafCallABIDigestV2(registryRow.Kind)
		if err != nil {
			return LeafDirectoryV1{}, err
		}
		alignedBytes := alignUp16V2(len(leaf.Code))
		rows[index] = LeafDirectoryRowV1{
			EntryID:                  registryRow.EntryID,
			EntryKind:                registryRow.Kind,
			SpawnOperation:           registryRow.SpawnOperation,
			LeafOffset:               offset,
			LeafBytes:                uint32(len(leaf.Code)),
			AlignedLeafBytes:         uint32(alignedBytes),
			RowDigest:                registryRow.RowDigest,
			EntrySymbolDigest:        registryRow.EntrySymbolDigest,
			LeafCallABIDigest:        callABI,
			FinalCodeDigest:          sha256.Sum256(leaf.Code),
			RelocationManifestDigest: leaf.RelocationManifestDigest,
		}
		code = append(code, leaf.Code...)
		for len(code) < int(offset)+alignedBytes {
			code = append(code, 0x90)
		}
	}
	if len(code) > LeafMaxSectionBytesV1 {
		return LeafDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: leaf section exceeds %d bytes",
			LeafMaxSectionBytesV1,
		)
	}
	raw := make([]byte, LeafDirectoryHeaderBytesV1+len(rows)*LeafDirectoryRowBytesV1)
	copy(raw[0:8], []byte("TATPLD1\x00"))
	binary.LittleEndian.PutUint32(raw[8:12], 1)
	binary.LittleEndian.PutUint32(raw[12:16], LeafDirectoryHeaderBytesV1)
	binary.LittleEndian.PutUint32(raw[16:20], LeafDirectoryRowBytesV1)
	binary.LittleEndian.PutUint32(raw[20:24], uint32(len(rows)))
	binary.LittleEndian.PutUint32(raw[24:28], parsed.Header.ActorRowCount)
	binary.LittleEndian.PutUint32(raw[28:32], parsed.Header.TaskRowCount)
	binary.LittleEndian.PutUint64(raw[32:40], uint64(len(code)))
	binary.LittleEndian.PutUint32(raw[40:44], TargetIDV1)
	for index, row := range rows {
		encodeLeafDirectoryRowV1(
			raw[LeafDirectoryHeaderBytesV1+index*LeafDirectoryRowBytesV1:][:LeafDirectoryRowBytesV1],
			row,
		)
	}
	digest := digestWithDomainV1(sha256.Sum256, leafDirectoryDomainV1, raw)
	copy(raw[48:80], digest[:])
	return parseLeafDirectoryV1(
		raw,
		code,
		parsed,
		leafSectionAddress,
		registryAddress,
	)
}

func encodeLeafDirectoryRowV1(raw []byte, row LeafDirectoryRowV1) {
	binary.LittleEndian.PutUint32(raw[0:4], row.EntryID)
	binary.LittleEndian.PutUint16(raw[4:6], uint16(row.EntryKind))
	binary.LittleEndian.PutUint16(raw[6:8], row.SpawnOperation)
	binary.LittleEndian.PutUint64(raw[8:16], row.LeafOffset)
	binary.LittleEndian.PutUint32(raw[16:20], row.LeafBytes)
	binary.LittleEndian.PutUint32(raw[20:24], row.AlignedLeafBytes)
	copy(raw[32:64], row.RowDigest[:])
	copy(raw[64:96], row.EntrySymbolDigest[:])
	copy(raw[96:128], row.LeafCallABIDigest[:])
	copy(raw[128:160], row.FinalCodeDigest[:])
	copy(raw[160:192], row.RelocationManifestDigest[:])
}

func parseLeafDirectoryV1(
	raw []byte,
	code []byte,
	registry RegistryV1,
	leafSectionAddress uint64,
	registryAddress uint64,
) (LeafDirectoryV1, error) {
	wantBytes := LeafDirectoryHeaderBytesV1 + len(registry.Rows)*LeafDirectoryRowBytesV1
	if len(raw) != wantBytes || string(raw[0:8]) != "TATPLD1\x00" ||
		binary.LittleEndian.Uint32(raw[8:12]) != 1 ||
		binary.LittleEndian.Uint32(raw[12:16]) != LeafDirectoryHeaderBytesV1 ||
		binary.LittleEndian.Uint32(raw[16:20]) != LeafDirectoryRowBytesV1 ||
		binary.LittleEndian.Uint32(raw[20:24]) != uint32(len(registry.Rows)) ||
		binary.LittleEndian.Uint32(raw[24:28]) != registry.Header.ActorRowCount ||
		binary.LittleEndian.Uint32(raw[28:32]) != registry.Header.TaskRowCount ||
		binary.LittleEndian.Uint64(raw[32:40]) != uint64(len(code)) ||
		binary.LittleEndian.Uint32(raw[40:44]) != TargetIDV1 ||
		binary.LittleEndian.Uint32(raw[44:48]) != 0 ||
		!allZeroV1(raw[80:128]) {
		return LeafDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: leaf directory header mismatch",
		)
	}
	digestInput := append([]byte(nil), raw...)
	zeroBytesV1(digestInput[48:80])
	digest := digestWithDomainV1(sha256.Sum256, leafDirectoryDomainV1, digestInput)
	if !bytes.Equal(raw[48:80], digest[:]) {
		return LeafDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: leaf directory digest mismatch",
		)
	}
	rows := make([]LeafDirectoryRowV1, len(registry.Rows))
	previousEnd := uint64(0)
	for index, registryRow := range registry.Rows {
		rowRaw := raw[LeafDirectoryHeaderBytesV1+index*LeafDirectoryRowBytesV1:][:LeafDirectoryRowBytesV1]
		row := LeafDirectoryRowV1{
			EntryID:          binary.LittleEndian.Uint32(rowRaw[0:4]),
			EntryKind:        EntryKindV1(binary.LittleEndian.Uint16(rowRaw[4:6])),
			SpawnOperation:   binary.LittleEndian.Uint16(rowRaw[6:8]),
			LeafOffset:       binary.LittleEndian.Uint64(rowRaw[8:16]),
			LeafBytes:        binary.LittleEndian.Uint32(rowRaw[16:20]),
			AlignedLeafBytes: binary.LittleEndian.Uint32(rowRaw[20:24]),
		}
		copy(row.RowDigest[:], rowRaw[32:64])
		copy(row.EntrySymbolDigest[:], rowRaw[64:96])
		copy(row.LeafCallABIDigest[:], rowRaw[96:128])
		copy(row.FinalCodeDigest[:], rowRaw[128:160])
		copy(row.RelocationManifestDigest[:], rowRaw[160:192])
		callABI, err := leafCallABIDigestV2(registryRow.Kind)
		if err != nil {
			return LeafDirectoryV1{}, err
		}
		if row.EntryID != registryRow.EntryID || row.EntryKind != registryRow.Kind ||
			row.SpawnOperation != registryRow.SpawnOperation ||
			row.LeafOffset != previousEnd || row.LeafBytes < 7 ||
			row.LeafBytes > LeafMaxOwnedCodeBytesV1 ||
			row.AlignedLeafBytes != uint32(alignUp16V2(int(row.LeafBytes))) ||
			binary.LittleEndian.Uint32(rowRaw[24:28]) != 0 ||
			binary.LittleEndian.Uint32(rowRaw[28:32]) != 0 ||
			row.RowDigest != registryRow.RowDigest ||
			row.EntrySymbolDigest != registryRow.EntrySymbolDigest ||
			row.LeafCallABIDigest != callABI ||
			zeroDigestV1(row.FinalCodeDigest) ||
			zeroDigestV1(row.RelocationManifestDigest) {
			return LeafDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: leaf directory row %d mismatch",
				index,
			)
		}
		ownedEnd, ok := checkedAddU64V2(row.LeafOffset, uint64(row.LeafBytes))
		alignedEnd, alignedOK := checkedAddU64V2(row.LeafOffset, uint64(row.AlignedLeafBytes))
		if !ok || !alignedOK || alignedEnd > uint64(len(code)) {
			return LeafDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: leaf row %d extent overflow",
				index,
			)
		}
		ownedCode := code[row.LeafOffset:ownedEnd]
		if sha256.Sum256(ownedCode) != row.FinalCodeDigest ||
			!allByteV2(code[ownedEnd:alignedEnd], 0x90) {
			return LeafDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: leaf row %d Code or padding mismatch",
				index,
			)
		}
		if err := validateLeafPrefixV1(
			ownedCode,
			leafSectionAddress,
			row.LeafOffset,
			registryAddress,
			uint64(HeaderBytesV1+index*RowBytesV1),
		); err != nil {
			return LeafDirectoryV1{}, fmt.Errorf(
				"Actor program dispatch v2: leaf row %d: %w",
				index,
				err,
			)
		}
		previousEnd = alignedEnd
		rows[index] = row
	}
	if previousEnd != uint64(len(code)) || len(code) > LeafMaxSectionBytesV1 {
		return LeafDirectoryV1{}, fmt.Errorf(
			"Actor program dispatch v2: leaf section extent mismatch",
		)
	}
	return LeafDirectoryV1{
		Bytes:  append([]byte(nil), raw...),
		Code:   append([]byte(nil), code...),
		Digest: digest,
		Rows:   rows,
	}, nil
}

func validateLeafPrefixV1(
	code []byte,
	leafSectionAddress uint64,
	leafOffset uint64,
	registryAddress uint64,
	rowOffset uint64,
) error {
	if len(code) < 7 || !bytes.Equal(code[0:3], []byte{0x4c, 0x8d, 0x1d}) {
		return fmt.Errorf("leaf does not begin with LEA R11")
	}
	leafAddress, ok := checkedAddU64V2(leafSectionAddress, leafOffset)
	if !ok {
		return fmt.Errorf("leaf address overflow")
	}
	next, ok := checkedAddU64V2(leafAddress, 7)
	if !ok {
		return fmt.Errorf("leaf next-instruction address overflow")
	}
	rowAddress, ok := checkedAddU64V2(registryAddress, rowOffset)
	if !ok {
		return fmt.Errorf("registry row address overflow")
	}
	want, err := DirectRel32V2(next, rowAddress)
	if err != nil {
		return err
	}
	got := int32(binary.LittleEndian.Uint32(code[3:7]))
	if got != want {
		return fmt.Errorf("leaf row displacement mismatch")
	}
	return nil
}

func fixtureLeafRelocationDigestV2(row RowV1, rowOffset uint64) DigestV1 {
	manifest := make([]byte, 4+92)
	binary.LittleEndian.PutUint32(manifest[0:4], 1)
	relocation := manifest[4:]
	binary.LittleEndian.PutUint32(relocation[0:4], 3)
	binary.LittleEndian.PutUint16(relocation[4:6], 4)
	binary.LittleEndian.PutUint16(relocation[6:8], 7)
	binary.LittleEndian.PutUint32(relocation[16:20], 2)
	binary.LittleEndian.PutUint64(relocation[20:28], rowOffset)
	copy(relocation[28:60], row.EntrySymbolDigest[:])
	return digestWithDomainV1(
		sha256.Sum256,
		leafRelocationManifestDomainV1,
		manifest,
	)
}

func cloneLeafCodesV1(leaves []LeafCodeV1) []LeafCodeV1 {
	cloned := make([]LeafCodeV1, len(leaves))
	copy(cloned, leaves)
	for index := range cloned {
		cloned[index].Code = append([]byte(nil), cloned[index].Code...)
	}
	return cloned
}

type DispatchBindingV2 struct {
	DispatchSectionAddress uint64
	RegistryAddress        uint64
	ProviderSectionAddress uint64
	ProviderDirectoryBytes []byte
	ProviderSectionBytes   []byte
	LeafSectionAddress     uint64
	LeafDirectoryBytes     []byte
	LeafSectionBytes       []byte
}

func (binding DispatchBindingV2) Clone() DispatchBindingV2 {
	binding.ProviderDirectoryBytes = append(
		[]byte(nil),
		binding.ProviderDirectoryBytes...,
	)
	binding.ProviderSectionBytes = append([]byte(nil), binding.ProviderSectionBytes...)
	binding.LeafDirectoryBytes = append([]byte(nil), binding.LeafDirectoryBytes...)
	binding.LeafSectionBytes = append([]byte(nil), binding.LeafSectionBytes...)
	return binding
}

type DispatchSliceV2 struct {
	StartOffset   uint32
	EndOffset     uint32
	FailureOffset uint32
	RowCount      uint32
}

type DirectRel32KindV2 uint8

const (
	DirectRel32EqualityV2 DirectRel32KindV2 = 1
	DirectRel32BelowV2    DirectRel32KindV2 = 2
	DirectRel32AboveV2    DirectRel32KindV2 = 3
	DirectRel32FatalV2    DirectRel32KindV2 = 4
)

type DirectRel32SiteV2 struct {
	Kind                 DirectRel32KindV2
	EntryID              uint32
	EntryKind            EntryKindV1
	OpcodeOffset         uint32
	DisplacementOffset   uint32
	InstructionEndOffset uint32
	TargetAddress        uint64
}

type DispatchCaseV2 struct {
	EntryID   uint32
	EntryKind EntryKindV1
	Digest    DigestV1
}

type DispatchPlanV2 struct {
	Code                []byte
	ActorSlice          DispatchSliceV2
	TaskSlice           DispatchSliceV2
	Rel32Sites          []DirectRel32SiteV2
	Cases               []DispatchCaseV2
	ActorTreeEncoding   []byte
	TaskTreeEncoding    []byte
	ProviderDigest      DigestV1
	LeafDirectoryDigest DigestV1
	PlanDigest          DigestV1
	Proof               [64]byte
	MaxComparisons      uint32
}

func (plan DispatchPlanV2) Clone() DispatchPlanV2 {
	plan.Code = append([]byte(nil), plan.Code...)
	plan.Rel32Sites = append([]DirectRel32SiteV2(nil), plan.Rel32Sites...)
	plan.Cases = append([]DispatchCaseV2(nil), plan.Cases...)
	plan.ActorTreeEncoding = append([]byte(nil), plan.ActorTreeEncoding...)
	plan.TaskTreeEncoding = append([]byte(nil), plan.TaskTreeEncoding...)
	return plan
}

func DispatchSectionBytesV2(actorRows uint32, taskRows uint32) int {
	actorBytes := DispatchFailureBytesV2 + DispatchNodeBytesV2*int(actorRows)
	taskBytes := DispatchFailureBytesV2 + DispatchNodeBytesV2*int(taskRows)
	return alignUp16V2(actorBytes) + alignUp16V2(taskBytes)
}

func BuildDispatchPlanV2(
	registry RegistryV1,
	binding DispatchBindingV2,
) (DispatchPlanV2, error) {
	plan, err := buildDispatchPlanUncheckedV2(registry, binding)
	if err != nil {
		return DispatchPlanV2{}, err
	}
	if err := validateDispatchPlanAgainstExpectedV2(registry, plan, binding); err != nil {
		return DispatchPlanV2{}, err
	}
	return plan, nil
}

func ValidateDispatchPlanV2(
	registry RegistryV1,
	plan DispatchPlanV2,
	binding DispatchBindingV2,
) error {
	return validateDispatchPlanAgainstExpectedV2(registry, plan, binding)
}

func validateDispatchPlanAgainstExpectedV2(
	registry RegistryV1,
	plan DispatchPlanV2,
	binding DispatchBindingV2,
) error {
	want, err := buildDispatchPlanUncheckedV2(registry, binding)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan, want) {
		return fmt.Errorf(
			"Actor program dispatch v2: plan bytes or metadata mismatch",
		)
	}
	return nil
}

func buildDispatchPlanUncheckedV2(
	registry RegistryV1,
	binding DispatchBindingV2,
) (DispatchPlanV2, error) {
	parsed, err := validatedDispatchRegistryV2(registry)
	if err != nil {
		return DispatchPlanV2{}, err
	}
	if binding.DispatchSectionAddress%DispatchAlignmentBytesV2 != 0 ||
		binding.RegistryAddress%RegistryAlignmentBytesV1 != 0 ||
		binding.ProviderSectionAddress%ProviderCodeAlignmentBytesV1 != 0 ||
		binding.LeafSectionAddress%DispatchAlignmentBytesV2 != 0 {
		return DispatchPlanV2{}, fmt.Errorf(
			"Actor program dispatch v2: final placement alignment mismatch",
		)
	}
	sectionBytes := DispatchSectionBytesV2(
		parsed.Header.ActorRowCount,
		parsed.Header.TaskRowCount,
	)
	if sectionBytes > DispatchMaxSectionBytesV2 {
		return DispatchPlanV2{}, fmt.Errorf(
			"Actor program dispatch v2: dispatch section exceeds %d bytes",
			DispatchMaxSectionBytesV2,
		)
	}
	wantLeafAddress, ok := checkedAddU64V2(
		binding.DispatchSectionAddress,
		uint64(sectionBytes),
	)
	if !ok || binding.LeafSectionAddress != wantLeafAddress {
		return DispatchPlanV2{}, fmt.Errorf(
			"Actor program dispatch v2: leaf section is not adjacent to dispatch",
		)
	}
	providers, err := parseProviderDirectoryV1(
		binding.ProviderDirectoryBytes,
		binding.ProviderSectionBytes,
	)
	if err != nil {
		return DispatchPlanV2{}, err
	}
	leaves, err := parseLeafDirectoryV1(
		binding.LeafDirectoryBytes,
		binding.LeafSectionBytes,
		parsed,
		binding.LeafSectionAddress,
		binding.RegistryAddress,
	)
	if err != nil {
		return DispatchPlanV2{}, err
	}
	fatalRow, ok := providers.Row(ProviderRoleFatalV1)
	if !ok {
		return DispatchPlanV2{}, fmt.Errorf(
			"Actor program dispatch v2: fatal provider row is absent",
		)
	}
	fatalAddress, ok := checkedAddU64V2(
		binding.ProviderSectionAddress,
		fatalRow.CodeOffset,
	)
	if !ok {
		return DispatchPlanV2{}, fmt.Errorf(
			"Actor program dispatch v2: fatal provider address overflow",
		)
	}
	actorRows := make([]RowV1, 0, parsed.Header.ActorRowCount)
	taskRows := make([]RowV1, 0, parsed.Header.TaskRowCount)
	caseDigests := make(map[uint32]DigestV1, len(parsed.Rows))
	cases := make([]DispatchCaseV2, len(parsed.Rows))
	for index, row := range parsed.Rows {
		digest, err := dispatchCaseDigestV2(row)
		if err != nil {
			return DispatchPlanV2{}, err
		}
		caseDigests[row.EntryID] = digest
		cases[index] = DispatchCaseV2{
			EntryID:   row.EntryID,
			EntryKind: row.Kind,
			Digest:    digest,
		}
		switch row.Kind {
		case EntryKindActorV1:
			actorRows = append(actorRows, row)
		case EntryKindTaskV1:
			taskRows = append(taskRows, row)
		default:
			return DispatchPlanV2{}, fmt.Errorf(
				"Actor program dispatch v2: invalid row kind %d",
				row.Kind,
			)
		}
	}
	sort.Slice(actorRows, func(left, right int) bool {
		return actorRows[left].EntryID < actorRows[right].EntryID
	})
	sort.Slice(taskRows, func(left, right int) bool {
		return taskRows[left].EntryID < taskRows[right].EntryID
	})
	actorCode, actorSites, actorDepth, err := emitDispatchSliceV2(
		actorRows,
		EntryKindActorV1,
		binding.DispatchSectionAddress,
		fatalAddress,
		binding.LeafSectionAddress,
		leaves,
	)
	if err != nil {
		return DispatchPlanV2{}, err
	}
	actorStart := uint32(0)
	actorEnd := uint32(len(actorCode))
	taskStart := uint32(alignUp16V2(len(actorCode)))
	taskAddress, ok := checkedAddU64V2(
		binding.DispatchSectionAddress,
		uint64(taskStart),
	)
	if !ok {
		return DispatchPlanV2{}, fmt.Errorf(
			"Actor program dispatch v2: Task dispatcher address overflow",
		)
	}
	taskCode, taskSites, taskDepth, err := emitDispatchSliceV2(
		taskRows,
		EntryKindTaskV1,
		taskAddress,
		fatalAddress,
		binding.LeafSectionAddress,
		leaves,
	)
	if err != nil {
		return DispatchPlanV2{}, err
	}
	taskEnd := taskStart + uint32(len(taskCode))
	code := make([]byte, sectionBytes)
	fillByteV2(code, 0x90)
	copy(code[actorStart:actorEnd], actorCode)
	copy(code[taskStart:taskEnd], taskCode)
	for index := range taskSites {
		taskSites[index].OpcodeOffset += taskStart
		taskSites[index].DisplacementOffset += taskStart
		taskSites[index].InstructionEndOffset += taskStart
	}
	sites := append(actorSites, taskSites...)
	if len(sites) != 3*len(parsed.Rows)+2 {
		return DispatchPlanV2{}, fmt.Errorf(
			"Actor program dispatch v2: internal rel32 site count mismatch",
		)
	}
	actorTree := encodeDispatchTreeV2(actorRows, caseDigests)
	taskTree := encodeDispatchTreeV2(taskRows, caseDigests)
	planPreimage := make([]byte, 0, 64+8+len(actorTree)+len(taskTree))
	planPreimage = append(planPreimage, providers.Digest[:]...)
	planPreimage = append(planPreimage, leaves.Digest[:]...)
	var count [4]byte
	binary.LittleEndian.PutUint32(count[:], uint32(len(actorRows)))
	planPreimage = append(planPreimage, count[:]...)
	planPreimage = append(planPreimage, actorTree...)
	binary.LittleEndian.PutUint32(count[:], uint32(len(taskRows)))
	planPreimage = append(planPreimage, count[:]...)
	planPreimage = append(planPreimage, taskTree...)
	planDigest := digestWithDomainV1(
		sha256.Sum256,
		dispatchPlanDomainV2,
		planPreimage,
	)
	var proof [64]byte
	copy(proof[0:32], planDigest[:])
	copy(proof[32:64], parsed.Header.RegistryDigest[:])
	maxDepth := actorDepth
	if taskDepth > maxDepth {
		maxDepth = taskDepth
	}
	if maxDepth > DispatchMaxComparisonsV2 {
		return DispatchPlanV2{}, fmt.Errorf(
			"Actor program dispatch v2: comparison depth %d exceeds %d",
			maxDepth,
			DispatchMaxComparisonsV2,
		)
	}
	return DispatchPlanV2{
		Code: code,
		ActorSlice: DispatchSliceV2{
			StartOffset:   actorStart,
			EndOffset:     actorEnd,
			FailureOffset: uint32(len(actorRows) * DispatchNodeBytesV2),
			RowCount:      uint32(len(actorRows)),
		},
		TaskSlice: DispatchSliceV2{
			StartOffset:   taskStart,
			EndOffset:     taskEnd,
			FailureOffset: taskStart + uint32(len(taskRows)*DispatchNodeBytesV2),
			RowCount:      uint32(len(taskRows)),
		},
		Rel32Sites:          sites,
		Cases:               cases,
		ActorTreeEncoding:   actorTree,
		TaskTreeEncoding:    taskTree,
		ProviderDigest:      providers.Digest,
		LeafDirectoryDigest: leaves.Digest,
		PlanDigest:          planDigest,
		Proof:               proof,
		MaxComparisons:      uint32(maxDepth),
	}, nil
}

type dispatchTreeNodeV2 struct {
	row    RowV1
	offset uint32
	left   *dispatchTreeNodeV2
	right  *dispatchTreeNodeV2
}

func emitDispatchSliceV2(
	rows []RowV1,
	kind EntryKindV1,
	sliceAddress uint64,
	fatalAddress uint64,
	leafSectionAddress uint64,
	leaves LeafDirectoryV1,
) ([]byte, []DirectRel32SiteV2, int, error) {
	nodes := make([]*dispatchTreeNodeV2, 0, len(rows))
	root, depth := buildDispatchTreeNodesV2(rows, 0, len(rows), &nodes)
	if len(rows) > 0 && root == nil {
		return nil, nil, 0, fmt.Errorf(
			"Actor program dispatch v2: nonempty tree has no root",
		)
	}
	failureOffset := uint32(len(rows) * DispatchNodeBytesV2)
	code := make([]byte, int(failureOffset)+DispatchFailureBytesV2)
	sites := make([]DirectRel32SiteV2, 0, 3*len(rows)+1)
	for _, node := range nodes {
		offset := node.offset
		copy(code[offset:offset+2], []byte{0x81, 0xff})
		binary.LittleEndian.PutUint32(code[offset+2:offset+6], node.row.EntryID)
		copy(code[offset+6:offset+8], []byte{0x0f, 0x84})
		leaf, ok := leaves.Row(node.row.EntryID)
		if !ok {
			return nil, nil, 0, fmt.Errorf(
				"Actor program dispatch v2: leaf %#x is absent",
				node.row.EntryID,
			)
		}
		leafAddress, ok := checkedAddU64V2(leafSectionAddress, leaf.LeafOffset)
		if !ok {
			return nil, nil, 0, fmt.Errorf(
				"Actor program dispatch v2: leaf %#x address overflow",
				node.row.EntryID,
			)
		}
		site, err := patchDirectRel32V2(
			code,
			sliceAddress,
			offset+6,
			offset+8,
			offset+12,
			leafAddress,
			DirectRel32EqualityV2,
			node.row,
		)
		if err != nil {
			return nil, nil, 0, err
		}
		sites = append(sites, site)
		copy(code[offset+12:offset+14], []byte{0x0f, 0x82})
		leftOffset := failureOffset
		if node.left != nil {
			leftOffset = node.left.offset
		}
		leftAddress, ok := checkedAddU64V2(sliceAddress, uint64(leftOffset))
		if !ok {
			return nil, nil, 0, fmt.Errorf("Actor program dispatch v2: left target overflow")
		}
		site, err = patchDirectRel32V2(
			code,
			sliceAddress,
			offset+12,
			offset+14,
			offset+18,
			leftAddress,
			DirectRel32BelowV2,
			node.row,
		)
		if err != nil {
			return nil, nil, 0, err
		}
		sites = append(sites, site)
		code[offset+18] = 0xe9
		rightOffset := failureOffset
		if node.right != nil {
			rightOffset = node.right.offset
		}
		rightAddress, ok := checkedAddU64V2(sliceAddress, uint64(rightOffset))
		if !ok {
			return nil, nil, 0, fmt.Errorf("Actor program dispatch v2: right target overflow")
		}
		site, err = patchDirectRel32V2(
			code,
			sliceAddress,
			offset+18,
			offset+19,
			offset+23,
			rightAddress,
			DirectRel32AboveV2,
			node.row,
		)
		if err != nil {
			return nil, nil, 0, err
		}
		sites = append(sites, site)
	}
	copy(code[failureOffset:failureOffset+5], []byte{0x48, 0x83, 0xec, 0x08, 0xe8})
	failureRow := RowV1{Kind: kind}
	fatalSite, err := patchDirectRel32V2(
		code,
		sliceAddress,
		failureOffset+4,
		failureOffset+5,
		failureOffset+9,
		fatalAddress,
		DirectRel32FatalV2,
		failureRow,
	)
	if err != nil {
		return nil, nil, 0, err
	}
	sites = append(sites, fatalSite)
	copy(code[failureOffset+9:failureOffset+11], []byte{0x0f, 0x0b})
	return code, sites, depth, nil
}

func buildDispatchTreeNodesV2(
	rows []RowV1,
	lo int,
	hi int,
	nodes *[]*dispatchTreeNodeV2,
) (*dispatchTreeNodeV2, int) {
	if lo == hi {
		return nil, 0
	}
	pivot := lo + (hi-lo)/2
	node := &dispatchTreeNodeV2{
		row:    rows[pivot],
		offset: uint32(len(*nodes) * DispatchNodeBytesV2),
	}
	*nodes = append(*nodes, node)
	left, leftDepth := buildDispatchTreeNodesV2(rows, lo, pivot, nodes)
	right, rightDepth := buildDispatchTreeNodesV2(rows, pivot+1, hi, nodes)
	node.left = left
	node.right = right
	if rightDepth > leftDepth {
		leftDepth = rightDepth
	}
	return node, leftDepth + 1
}

func patchDirectRel32V2(
	code []byte,
	sectionAddress uint64,
	opcodeOffset uint32,
	displacementOffset uint32,
	instructionEndOffset uint32,
	targetAddress uint64,
	kind DirectRel32KindV2,
	row RowV1,
) (DirectRel32SiteV2, error) {
	if int(displacementOffset)+4 > len(code) || instructionEndOffset != displacementOffset+4 {
		return DirectRel32SiteV2{}, fmt.Errorf(
			"Actor program dispatch v2: invalid rel32 patch site",
		)
	}
	nextAddress, ok := checkedAddU64V2(sectionAddress, uint64(instructionEndOffset))
	if !ok {
		return DirectRel32SiteV2{}, fmt.Errorf(
			"Actor program dispatch v2: rel32 next address overflow",
		)
	}
	displacement, err := DirectRel32V2(nextAddress, targetAddress)
	if err != nil {
		return DirectRel32SiteV2{}, err
	}
	binary.LittleEndian.PutUint32(
		code[displacementOffset:displacementOffset+4],
		uint32(displacement),
	)
	return DirectRel32SiteV2{
		Kind:                 kind,
		EntryID:              row.EntryID,
		EntryKind:            row.Kind,
		OpcodeOffset:         opcodeOffset,
		DisplacementOffset:   displacementOffset,
		InstructionEndOffset: instructionEndOffset,
		TargetAddress:        targetAddress,
	}, nil
}

func DirectRel32V2(nextAddress uint64, targetAddress uint64) (int32, error) {
	if targetAddress >= nextAddress {
		delta := targetAddress - nextAddress
		if delta > math.MaxInt32 {
			return 0, fmt.Errorf(
				"Actor program dispatch v2: positive rel32 overflow",
			)
		}
		return int32(delta), nil
	}
	delta := nextAddress - targetAddress
	if delta > uint64(math.MaxInt32)+1 {
		return 0, fmt.Errorf(
			"Actor program dispatch v2: negative rel32 overflow",
		)
	}
	return int32(-int64(delta)), nil
}

func BuildProgramEntryTrampolineV2(
	trampolineAddress uint64,
	validatorAddress uint64,
	dispatcherAddress uint64,
) ([ProgramEntryTrampolineBytesV2]byte, error) {
	var raw [ProgramEntryTrampolineBytesV2]byte
	copy(raw[0:6], []byte{0xfc, 0x48, 0x83, 0xec, 0x08, 0xe8})
	validatorNext, ok := checkedAddU64V2(trampolineAddress, 10)
	if !ok {
		return raw, fmt.Errorf(
			"Actor program dispatch v2: validator call address overflow",
		)
	}
	validatorDisplacement, err := DirectRel32V2(validatorNext, validatorAddress)
	if err != nil {
		return raw, err
	}
	binary.LittleEndian.PutUint32(raw[6:10], uint32(validatorDisplacement))
	copy(raw[10:13], []byte{0x89, 0xc7, 0xe8})
	dispatcherNext, ok := checkedAddU64V2(trampolineAddress, 17)
	if !ok {
		return raw, fmt.Errorf(
			"Actor program dispatch v2: dispatcher call address overflow",
		)
	}
	dispatcherDisplacement, err := DirectRel32V2(dispatcherNext, dispatcherAddress)
	if err != nil {
		return raw, err
	}
	binary.LittleEndian.PutUint32(raw[13:17], uint32(dispatcherDisplacement))
	copy(raw[17:22], []byte{0x48, 0x83, 0xc4, 0x08, 0xc3})
	return raw, nil
}

func ValidateProgramEntryTrampolineV2(
	raw []byte,
	trampolineAddress uint64,
	validatorAddress uint64,
	dispatcherAddress uint64,
) error {
	want, err := BuildProgramEntryTrampolineV2(
		trampolineAddress,
		validatorAddress,
		dispatcherAddress,
	)
	if err != nil {
		return err
	}
	if !bytes.Equal(raw, want[:]) {
		return fmt.Errorf(
			"Actor program dispatch v2: trampoline byte grammar mismatch",
		)
	}
	return nil
}

func dispatchCaseDigestV2(row RowV1) (DigestV1, error) {
	callABI, err := leafCallABIDigestV2(row.Kind)
	if err != nil {
		return DigestV1{}, err
	}
	preimage := make([]byte, 8+3*sha256.Size)
	binary.LittleEndian.PutUint32(preimage[0:4], row.EntryID)
	binary.LittleEndian.PutUint16(preimage[4:6], uint16(row.Kind))
	binary.LittleEndian.PutUint16(preimage[6:8], row.SpawnOperation)
	copy(preimage[8:40], row.EntrySymbolDigest[:])
	copy(preimage[40:72], callABI[:])
	copy(preimage[72:104], row.RowDigest[:])
	return digestWithDomainV1(sha256.Sum256, dispatchCaseDomainV2, preimage), nil
}

func encodeDispatchTreeV2(
	rows []RowV1,
	caseDigests map[uint32]DigestV1,
) []byte {
	result := make([]byte, 0, 42*len(rows)+1)
	var encode func(int, int)
	encode = func(lo, hi int) {
		if lo == hi {
			result = append(result, 0)
			return
		}
		pivot := lo + (hi-lo)/2
		row := rows[pivot]
		result = append(result, 1)
		var scalars [8]byte
		binary.LittleEndian.PutUint32(scalars[0:4], row.EntryID)
		binary.LittleEndian.PutUint16(scalars[4:6], uint16(row.Kind))
		result = append(result, scalars[:]...)
		digest := caseDigests[row.EntryID]
		result = append(result, digest[:]...)
		encode(lo, pivot)
		encode(pivot+1, hi)
	}
	encode(0, len(rows))
	return result
}

func leafCallABIDigestV2(kind EntryKindV1) (DigestV1, error) {
	switch kind {
	case EntryKindActorV1:
		return parseDigestHexV1(actorLeafCallABISHA256V2)
	case EntryKindTaskV1:
		return parseDigestHexV1(taskLeafCallABISHA256V2)
	default:
		return DigestV1{}, fmt.Errorf(
			"Actor program dispatch v2: invalid leaf kind %d",
			kind,
		)
	}
}

func validatedDispatchRegistryV2(registry RegistryV1) (RegistryV1, error) {
	if len(registry.bytes) == 0 {
		return RegistryV1{}, fmt.Errorf(
			"Actor program dispatch v2: registry bytes are absent",
		)
	}
	parsed, err := ParseActorTaskProgramRegistryV1(registry.bytes)
	if err != nil {
		return RegistryV1{}, fmt.Errorf(
			"Actor program dispatch v2: registry: %w",
			err,
		)
	}
	if parsed.Header.RowCount > MaxRowsV1 ||
		parsed.Header.ActorRowCount+parsed.Header.TaskRowCount != parsed.Header.RowCount {
		return RegistryV1{}, fmt.Errorf(
			"Actor program dispatch v2: registry row counts mismatch",
		)
	}
	return parsed, nil
}

type RuntimeLocatorV1 struct {
	ActorMappingBase                uint64
	ActorMappingGeneration          uint64
	CompositeLayoutDigest           DigestV1
	IntegratedRuntimeDigest         DigestV1
	DirectoryControlGeneration      uint64
	ActorEntryControlGeneration     uint64
	TypedOwnerDirectoryLayoutDigest DigestV1
	TicketArenaBase                 uint64
	TicketLayoutDigest              DigestV1
	ActivationDescriptorDigest      DigestV1
	ExecutionKernelCombinedDigest   DigestV1
	ProgramRegistryBase             uint64
	ProgramRegistryBytes            uint64
	ProgramRegistryDigest           DigestV1
	ProviderDirectoryBase           uint64
	ProviderDirectoryDigest         DigestV1
	LeafDirectoryBase               uint64
	LeafDirectoryBytes              uint64
	LeafDirectoryDigest             DigestV1
	DispatchProofBase               uint64
	DispatchProofDigest             DigestV1
	TargetNoteV2Base                uint64
	TargetNoteV2Digest              DigestV1
	ProviderBoundPlanV2Digest       DigestV1
	CapabilityUnionDigest           DigestV1
	CallShapeTableDigest            DigestV1
	ActorEntryABIDigest             DigestV1
	ActorRuntimeIntegratedDigest    DigestV1
}

func (locator RuntimeLocatorV1) PageBytes() ([]byte, error) {
	if err := validateRuntimeLocatorFieldsV1(locator); err != nil {
		return nil, err
	}
	page := make([]byte, RuntimeLocatorPageBytesV1)
	binary.LittleEndian.PutUint32(page[0:4], 1)
	binary.LittleEndian.PutUint32(page[4:8], RuntimeLocatorBytesV1)
	binary.LittleEndian.PutUint32(page[8:12], TargetIDV1)
	binary.LittleEndian.PutUint64(page[16:24], locator.ActorMappingBase)
	binary.LittleEndian.PutUint64(page[24:32], 3_670_016)
	binary.LittleEndian.PutUint32(page[32:36], 896)
	binary.LittleEndian.PutUint32(page[36:40], 4_096)
	binary.LittleEndian.PutUint64(page[40:48], locator.ActorMappingGeneration)
	copy(page[48:80], locator.CompositeLayoutDigest[:])
	copy(page[80:112], locator.IntegratedRuntimeDigest[:])
	binary.LittleEndian.PutUint64(page[112:120], locator.DirectoryControlGeneration)
	binary.LittleEndian.PutUint64(page[120:128], locator.ActorEntryControlGeneration)
	copy(page[128:160], locator.TypedOwnerDirectoryLayoutDigest[:])
	binary.LittleEndian.PutUint64(page[160:168], locator.TicketArenaBase)
	binary.LittleEndian.PutUint64(page[168:176], 1_572_864)
	binary.LittleEndian.PutUint32(page[176:180], 192)
	binary.LittleEndian.PutUint32(page[180:184], 8_192)
	binary.LittleEndian.PutUint32(page[184:188], 4_096)
	copy(page[192:224], locator.TicketLayoutDigest[:])
	copy(page[224:256], locator.ActivationDescriptorDigest[:])
	copy(page[256:288], locator.ExecutionKernelCombinedDigest[:])
	binary.LittleEndian.PutUint64(page[288:296], locator.ProgramRegistryBase)
	binary.LittleEndian.PutUint64(page[296:304], locator.ProgramRegistryBytes)
	copy(page[304:336], locator.ProgramRegistryDigest[:])
	binary.LittleEndian.PutUint64(page[336:344], locator.ProviderDirectoryBase)
	binary.LittleEndian.PutUint64(page[344:352], ProviderDirectoryBytesV1)
	copy(page[352:384], locator.ProviderDirectoryDigest[:])
	binary.LittleEndian.PutUint64(page[384:392], locator.LeafDirectoryBase)
	binary.LittleEndian.PutUint64(page[392:400], locator.LeafDirectoryBytes)
	copy(page[400:432], locator.LeafDirectoryDigest[:])
	binary.LittleEndian.PutUint64(page[432:440], locator.DispatchProofBase)
	binary.LittleEndian.PutUint64(page[440:448], 64)
	copy(page[448:480], locator.DispatchProofDigest[:])
	binary.LittleEndian.PutUint64(page[480:488], locator.TargetNoteV2Base)
	binary.LittleEndian.PutUint64(page[488:496], 224)
	copy(page[496:528], locator.TargetNoteV2Digest[:])
	copy(page[528:560], locator.ProviderBoundPlanV2Digest[:])
	copy(page[560:592], locator.CapabilityUnionDigest[:])
	copy(page[592:624], locator.CallShapeTableDigest[:])
	copy(page[624:656], locator.ActorEntryABIDigest[:])
	copy(page[656:688], locator.ActorRuntimeIntegratedDigest[:])
	digest := runtimeLocatorContentDigestV1(page[:RuntimeLocatorBytesV1])
	copy(page[688:720], digest[:])
	return page, nil
}

func ParseRuntimeLocatorPageV1(raw []byte) (RuntimeLocatorV1, error) {
	if len(raw) != RuntimeLocatorPageBytesV1 {
		return RuntimeLocatorV1{}, fmt.Errorf(
			"Actor program dispatch v2: runtime locator page extent %d, want %d",
			len(raw),
			RuntimeLocatorPageBytesV1,
		)
	}
	if binary.LittleEndian.Uint32(raw[0:4]) != 1 ||
		binary.LittleEndian.Uint32(raw[4:8]) != RuntimeLocatorBytesV1 ||
		binary.LittleEndian.Uint32(raw[8:12]) != TargetIDV1 ||
		binary.LittleEndian.Uint32(raw[12:16]) != 0 ||
		binary.LittleEndian.Uint64(raw[24:32]) != 3_670_016 ||
		binary.LittleEndian.Uint32(raw[32:36]) != 896 ||
		binary.LittleEndian.Uint32(raw[36:40]) != 4_096 ||
		binary.LittleEndian.Uint64(raw[168:176]) != 1_572_864 ||
		binary.LittleEndian.Uint32(raw[176:180]) != 192 ||
		binary.LittleEndian.Uint32(raw[180:184]) != 8_192 ||
		binary.LittleEndian.Uint32(raw[184:188]) != 4_096 ||
		binary.LittleEndian.Uint32(raw[188:192]) != 0 ||
		binary.LittleEndian.Uint64(raw[344:352]) != ProviderDirectoryBytesV1 ||
		binary.LittleEndian.Uint64(raw[440:448]) != 64 ||
		binary.LittleEndian.Uint64(raw[488:496]) != 224 ||
		!allZeroV1(raw[720:]) {
		return RuntimeLocatorV1{}, fmt.Errorf(
			"Actor program dispatch v2: runtime locator schema or zero tail mismatch",
		)
	}
	wantDigest := runtimeLocatorContentDigestV1(raw[:RuntimeLocatorBytesV1])
	if !bytes.Equal(raw[688:720], wantDigest[:]) {
		return RuntimeLocatorV1{}, fmt.Errorf(
			"Actor program dispatch v2: runtime locator content digest mismatch",
		)
	}
	locator := RuntimeLocatorV1{
		ActorMappingBase:            binary.LittleEndian.Uint64(raw[16:24]),
		ActorMappingGeneration:      binary.LittleEndian.Uint64(raw[40:48]),
		DirectoryControlGeneration:  binary.LittleEndian.Uint64(raw[112:120]),
		ActorEntryControlGeneration: binary.LittleEndian.Uint64(raw[120:128]),
		TicketArenaBase:             binary.LittleEndian.Uint64(raw[160:168]),
		ProgramRegistryBase:         binary.LittleEndian.Uint64(raw[288:296]),
		ProgramRegistryBytes:        binary.LittleEndian.Uint64(raw[296:304]),
		ProviderDirectoryBase:       binary.LittleEndian.Uint64(raw[336:344]),
		LeafDirectoryBase:           binary.LittleEndian.Uint64(raw[384:392]),
		LeafDirectoryBytes:          binary.LittleEndian.Uint64(raw[392:400]),
		DispatchProofBase:           binary.LittleEndian.Uint64(raw[432:440]),
		TargetNoteV2Base:            binary.LittleEndian.Uint64(raw[480:488]),
	}
	copy(locator.CompositeLayoutDigest[:], raw[48:80])
	copy(locator.IntegratedRuntimeDigest[:], raw[80:112])
	copy(locator.TypedOwnerDirectoryLayoutDigest[:], raw[128:160])
	copy(locator.TicketLayoutDigest[:], raw[192:224])
	copy(locator.ActivationDescriptorDigest[:], raw[224:256])
	copy(locator.ExecutionKernelCombinedDigest[:], raw[256:288])
	copy(locator.ProgramRegistryDigest[:], raw[304:336])
	copy(locator.ProviderDirectoryDigest[:], raw[352:384])
	copy(locator.LeafDirectoryDigest[:], raw[400:432])
	copy(locator.DispatchProofDigest[:], raw[448:480])
	copy(locator.TargetNoteV2Digest[:], raw[496:528])
	copy(locator.ProviderBoundPlanV2Digest[:], raw[528:560])
	copy(locator.CapabilityUnionDigest[:], raw[560:592])
	copy(locator.CallShapeTableDigest[:], raw[592:624])
	copy(locator.ActorEntryABIDigest[:], raw[624:656])
	copy(locator.ActorRuntimeIntegratedDigest[:], raw[656:688])
	if err := validateRuntimeLocatorFieldsV1(locator); err != nil {
		return RuntimeLocatorV1{}, err
	}
	return locator, nil
}

func runtimeLocatorContentDigestV1(raw []byte) DigestV1 {
	logical := append([]byte(nil), raw...)
	if len(logical) == RuntimeLocatorBytesV1 {
		zeroBytesV1(logical[688:720])
	}
	return digestWithDomainV1(
		sha256.Sum256,
		RuntimeLocatorContentDomainV1,
		logical,
	)
}

func validateRuntimeLocatorFieldsV1(locator RuntimeLocatorV1) error {
	if locator.ActorMappingBase == 0 || locator.ActorMappingBase%RuntimeLocatorPageBytesV1 != 0 ||
		locator.TicketArenaBase == 0 || locator.TicketArenaBase%RuntimeLocatorPageBytesV1 != 0 ||
		locator.ProgramRegistryBase == 0 || locator.ProgramRegistryBase%64 != 0 ||
		locator.ProviderDirectoryBase == 0 || locator.ProviderDirectoryBase%64 != 0 ||
		locator.LeafDirectoryBase == 0 || locator.LeafDirectoryBase%64 != 0 ||
		locator.DispatchProofBase == 0 || locator.DispatchProofBase%64 != 0 ||
		locator.TargetNoteV2Base == 0 || locator.TargetNoteV2Base%64 != 0 {
		return fmt.Errorf(
			"Actor program dispatch v2: runtime locator base alignment mismatch",
		)
	}
	actorGenerationInvalid := locator.ActorMappingGeneration == 0 ||
		locator.ActorMappingGeneration == math.MaxUint64
	directoryGenerationInvalid := locator.DirectoryControlGeneration == 0 ||
		locator.DirectoryControlGeneration == math.MaxUint64
	entryGenerationInvalid := locator.ActorEntryControlGeneration == 0 ||
		locator.ActorEntryControlGeneration == math.MaxUint64
	if actorGenerationInvalid || directoryGenerationInvalid || entryGenerationInvalid {
		return fmt.Errorf(
			"Actor program dispatch v2: runtime locator generation mismatch",
		)
	}
	if locator.ProgramRegistryBytes < HeaderBytesV1 ||
		locator.ProgramRegistryBytes > MaxRegistryExtentBytesV1 ||
		(locator.ProgramRegistryBytes-HeaderBytesV1)%RowBytesV1 != 0 {
		return fmt.Errorf(
			"Actor program dispatch v2: runtime locator registry extent mismatch",
		)
	}
	rowCount := (locator.ProgramRegistryBytes - HeaderBytesV1) / RowBytesV1
	wantLeafBytes := uint64(LeafDirectoryHeaderBytesV1) + rowCount*LeafDirectoryRowBytesV1
	if locator.LeafDirectoryBytes != wantLeafBytes {
		return fmt.Errorf(
			"Actor program dispatch v2: runtime locator leaf-directory extent mismatch",
		)
	}
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return err
	}
	compositeDigest, err := parseDigestHexV1(
		runtimeabi.MemoryActorTaskCompositeLayoutDigestV1Hex,
	)
	if err != nil {
		return err
	}
	if locator.CompositeLayoutDigest != compositeDigest ||
		locator.TypedOwnerDirectoryLayoutDigest !=
			runtimeabi.MemoryRuntimeTypedOwnerDirectoryLayoutDigest() ||
		locator.ActivationDescriptorDigest !=
			runtimeabi.ActivationDescriptorDigestBytesV1() ||
		locator.ExecutionKernelCombinedDigest !=
			runtimeabi.ExecutionKernelCombinedDigestBytesV1() ||
		locator.ActorEntryABIDigest != authority.ActorEntryABIDigest ||
		locator.IntegratedRuntimeDigest != locator.ActorRuntimeIntegratedDigest {
		return fmt.Errorf(
			"Actor program dispatch v2: runtime locator authority digest mismatch",
		)
	}
	digests := []DigestV1{
		locator.CompositeLayoutDigest,
		locator.IntegratedRuntimeDigest,
		locator.TypedOwnerDirectoryLayoutDigest,
		locator.TicketLayoutDigest,
		locator.ActivationDescriptorDigest,
		locator.ExecutionKernelCombinedDigest,
		locator.ProgramRegistryDigest,
		locator.ProviderDirectoryDigest,
		locator.LeafDirectoryDigest,
		locator.DispatchProofDigest,
		locator.TargetNoteV2Digest,
		locator.ProviderBoundPlanV2Digest,
		locator.CapabilityUnionDigest,
		locator.CallShapeTableDigest,
		locator.ActorEntryABIDigest,
		locator.ActorRuntimeIntegratedDigest,
	}
	for index, digest := range digests {
		if zeroDigestV1(digest) {
			return fmt.Errorf(
				"Actor program dispatch v2: runtime locator digest %d is zero",
				index,
			)
		}
	}
	for _, extent := range []struct {
		base  uint64
		bytes uint64
	}{
		{locator.ActorMappingBase, 3_670_016},
		{locator.TicketArenaBase, 1_572_864},
		{locator.ProgramRegistryBase, locator.ProgramRegistryBytes},
		{locator.ProviderDirectoryBase, ProviderDirectoryBytesV1},
		{locator.LeafDirectoryBase, locator.LeafDirectoryBytes},
		{locator.DispatchProofBase, 64},
		{locator.TargetNoteV2Base, 224},
	} {
		if _, ok := checkedAddU64V2(extent.base, extent.bytes); !ok {
			return fmt.Errorf(
				"Actor program dispatch v2: runtime locator extent overflow",
			)
		}
	}
	return nil
}

func alignUp16V2(value int) int {
	return (value + DispatchAlignmentBytesV2 - 1) &^ (DispatchAlignmentBytesV2 - 1)
}

func checkedAddU64V2(left uint64, right uint64) (uint64, bool) {
	if right > math.MaxUint64-left {
		return 0, false
	}
	return left + right, true
}

func allByteV2(raw []byte, value byte) bool {
	for _, got := range raw {
		if got != value {
			return false
		}
	}
	return true
}

func fillByteV2(raw []byte, value byte) {
	for index := range raw {
		raw[index] = value
	}
}

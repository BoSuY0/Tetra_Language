// Package actorprogram owns the address-independent compiler input and final
// image formats for the Tetra v1 Actor/Task program registry.
package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	SchemaV1       = "tetra.actor-task.program-registry.linux-x64.v1"
	TargetObjectV1 = "linux-x64"
	TargetABIV1    = "linux-x64-sysv-lp64"

	RegistryMagicV1       = "TATPRV1\x00"
	FinalRegistrySymbolV1 = "__tetra_actor_task_program_registry_v1"
	InputSymbolPrefixV1   = "__tetra_actor_task_program_input_v1_k"

	ProgramRegistryArchitectureSHA256V1 = "1db519935bca8b813f7d0ae3968eda80" +
		"13bccdbb5f08628806f4320eea114bfc"

	EntrySymbolDigestDomainV1 = "tetra.actor-task-entry-symbol.v1\x00"
	ProgramKeyDigestDomainV1  = "tetra.actor-task-program-key.v1\x00"
	ProgramRowDigestDomainV1  = "tetra.actor-task-program-row.v1\x00"
	RegistryDigestDomainV1    = "tetra.actor-task-program-registry.v1\x00"
	CallShapeDigestDomainV1   = "tetra.actor-task-call-shape.v1\x00"

	HeaderBytesV1            = 128
	RowBytesV1               = 448
	CallShapeRowBytesV1      = 256
	RegistryAlignmentBytesV1 = 64
	RowAlignmentBytesV1      = 64
	MaxRowsV1                = 4_096
	MaxRegistryExtentBytesV1 = HeaderBytesV1 + MaxRowsV1*RowBytesV1
	FirstEntryIDV1           = 0x1000
	LastEntryIDV1            = 0x1fff
	TargetIDV1               = 1

	HeaderVersionV1       = 1
	RowVersionV1          = 1
	CallShapeRowVersionV1 = 1

	SpawnOperationActorV1 = 1
	SpawnOperationTaskV1  = 14

	BindingMaskActorV1 = 0x13
	BindingMaskTaskV1  = 0x0f

	CallShapeFlagHasInputV1        = 1 << 0
	CallShapeFlagHasResultV1       = 1 << 1
	CallShapeFlagCallerMemoryV1    = 1 << 2
	CallShapeFlagEntryRequiredV1   = 1 << 3
	CallShapeFlagPrimaryRequiredV1 = 1 << 4

	CallShapeFlagsActorSpawnV1 = CallShapeFlagHasInputV1 |
		CallShapeFlagHasResultV1 |
		CallShapeFlagCallerMemoryV1 |
		CallShapeFlagEntryRequiredV1
	CallShapeFlagsTaskSpawnV1 = CallShapeFlagsActorSpawnV1 |
		CallShapeFlagPrimaryRequiredV1

	MaxInputValueBytesV1  = 8_388_608
	MaxResultValueBytesV1 = 8_388_656
	MaxOwnerTokenCountV1  = 16_384
	MaxInputFrameBytesV1  = 8_519_680
	MaxResultFrameBytesV1 = 8_519_728
)

type DigestV1 = [sha256.Size]byte

type EntryKindV1 uint16

const (
	EntryKindActorV1 EntryKindV1 = 1
	EntryKindTaskV1  EntryKindV1 = 2
)

type SymbolOriginV1 uint8

const (
	SymbolOriginCompilerV1 SymbolOriginV1 = 1
	SymbolOriginSourceV1   SymbolOriginV1 = 2
)

// EntryDefinitionV1 is the complete compiler-side semantic input. All
// digests are already canonical identities from their owning compiler stages.
type EntryDefinitionV1 struct {
	Target                         string
	Kind                           EntryKindV1
	EntrySymbol                    tobj.Symbol
	StateOrPayloadDescriptorDigest DigestV1
	MessageOrErrorDescriptorDigest DigestV1
	TaskResultDescriptorDigest     DigestV1
	TaskResultTransferPlanDigest   DigestV1
	ActorSendableRegistryDigest    DigestV1
	CallShapeBytes                 []byte
	ObjectRequirements             tobj.ObjectRequirementProfileV1
}

// ProgramInputV1 retains every preimage that the linker needs to validate a
// compiler-owned 448-byte RData candidate without using source order.
type ProgramInputV1 struct {
	CandidateSymbol    tobj.Symbol
	AlignmentBytes     uint32
	Origin             SymbolOriginV1
	RowBytes           []byte
	EntrySymbol        tobj.Symbol
	CallShapeBytes     []byte
	ObjectRequirements tobj.ObjectRequirementProfileV1
}

type AuthorityV1 struct {
	ActorEntryABIDigest        DigestV1
	ActorSourceAPIDigest       DigestV1
	ActorStaticABIDigest       DigestV1
	MemoryCallABIDigest        DigestV1
	RegistryArchitectureDigest DigestV1
	RequiredObjectRequirements tobj.ObjectRequirementProfileV1
	RequiredObjectTableDigest  DigestV1
}

type HeaderV1 struct {
	Version             uint32
	HeaderBytes         uint32
	RowBytes            uint32
	RowCount            uint32
	ActorRowCount       uint32
	TaskRowCount        uint32
	TargetID            uint32
	RowsBytes           uint64
	RegistryDigest      DigestV1
	ActorEntryABIDigest DigestV1
}

type RowV1 struct {
	EntryID                        uint32
	Kind                           EntryKindV1
	SpawnOperation                 uint16
	BindingMask                    uint32
	EntrySymbolDigest              DigestV1
	EntryLogicalABIDigest          DigestV1
	StateOrPayloadDescriptorDigest DigestV1
	MessageOrErrorDescriptorDigest DigestV1
	TaskResultDescriptorDigest     DigestV1
	TaskResultTransferPlanDigest   DigestV1
	ActorSendableRegistryDigest    DigestV1
	SpawnCallShapeRowDigest        DigestV1
	ActorEntryABIDigest            DigestV1
	ActorSourceAPIDigest           DigestV1
	MemoryCallABIDigest            DigestV1
	ProgramKeyDigest               DigestV1
	RowDigest                      DigestV1
	bytes                          [RowBytesV1]byte
}

func (row RowV1) Bytes() []byte {
	return append([]byte(nil), row.bytes[:]...)
}

type RebindingV1 struct {
	CandidateName string
	EntryID       uint32
	OffsetBytes   uint64
	RowDigest     DigestV1
}

type TargetNoteInputV1 struct {
	TargetID                     uint32
	RegistryRowCount             uint32
	RegistryDigest               DigestV1
	ActorEntryABIDigest          DigestV1
	ActorSourceAPIDigest         DigestV1
	MemoryCallABIDigest          DigestV1
	ObjectRequirementTableDigest DigestV1
}

type RegistryV1 struct {
	Header             HeaderV1
	Rows               []RowV1
	ObjectRequirements tobj.ObjectRequirementProfileV1
	TargetNote         TargetNoteInputV1
	Rebindings         []RebindingV1
	bytes              []byte
}

func (registry RegistryV1) Bytes() []byte {
	return append([]byte(nil), registry.bytes...)
}

func (registry RegistryV1) Rebinding(name string) (RebindingV1, bool) {
	index := sort.Search(len(registry.Rebindings), func(index int) bool {
		return registry.Rebindings[index].CandidateName >= name
	})
	if index >= len(registry.Rebindings) ||
		registry.Rebindings[index].CandidateName != name {
		return RebindingV1{}, false
	}
	return registry.Rebindings[index], true
}

type digestFunctionV1 func([]byte) DigestV1

type digestFunctionsV1 struct {
	callShape   digestFunctionV1
	entrySymbol digestFunctionV1
	programKey  digestFunctionV1
	programRow  digestFunctionV1
	registry    digestFunctionV1
}

func defaultDigestFunctionsV1() digestFunctionsV1 {
	return digestFunctionsV1{
		callShape:   sha256.Sum256,
		entrySymbol: sha256.Sum256,
		programKey:  sha256.Sum256,
		programRow:  sha256.Sum256,
		registry:    sha256.Sum256,
	}
}

func CurrentAuthorityV1() (AuthorityV1, error) {
	staticContract := runtimeabi.ActorStaticABIContractV1()
	if err := runtimeabi.ValidateActorStaticABIContractV1(staticContract); err != nil {
		return AuthorityV1{}, fmt.Errorf("Actor program registry v1: static ABI: %w", err)
	}
	entryABI, err := parseDigestHexV1(
		runtimeabi.ActorStaticABIEntryArchitectureSHA256V1,
	)
	if err != nil {
		return AuthorityV1{}, err
	}
	sourceAPI, err := parseDigestHexV1(
		runtimeabi.ActorStaticABISourceAPISHA256V1,
	)
	if err != nil {
		return AuthorityV1{}, err
	}
	staticABI, err := parseDigestHexV1(runtimeabi.ActorStaticABIDigestSHA256V1)
	if err != nil {
		return AuthorityV1{}, err
	}
	memoryCallABI, err := parseDigestHexV1(callabi.MemoryCallABIContractDigestV3)
	if err != nil {
		return AuthorityV1{}, err
	}
	architecture, err := parseDigestHexV1(
		ProgramRegistryArchitectureSHA256V1,
	)
	if err != nil {
		return AuthorityV1{}, err
	}
	requirements, err := tobj.NewObjectRequirementProfileV1(
		TargetObjectV1,
		tobj.ObjectRequirementActorEntryABIV1,
	)
	if err != nil {
		return AuthorityV1{}, fmt.Errorf(
			"Actor program registry v1: current object requirements: %w",
			err,
		)
	}
	if err := requireObjectDigestV1(
		requirements,
		tobj.ObjectContractActorEntryABIV1,
		entryABI,
	); err != nil {
		return AuthorityV1{}, err
	}
	if err := requireObjectDigestV1(
		requirements,
		tobj.ObjectContractMemoryCallABIV1,
		memoryCallABI,
	); err != nil {
		return AuthorityV1{}, err
	}
	tableDigest, err := tobj.ObjectContractTableDigestV1(requirements)
	if err != nil {
		return AuthorityV1{}, fmt.Errorf(
			"Actor program registry v1: object table digest: %w",
			err,
		)
	}
	return AuthorityV1{
		ActorEntryABIDigest:        entryABI,
		ActorSourceAPIDigest:       sourceAPI,
		ActorStaticABIDigest:       staticABI,
		MemoryCallABIDigest:        memoryCallABI,
		RegistryArchitectureDigest: architecture,
		RequiredObjectRequirements: requirements,
		RequiredObjectTableDigest:  tableDigest,
	}, nil
}

func BuildActorTaskProgramInputV1(
	definition EntryDefinitionV1,
) (ProgramInputV1, error) {
	return buildActorTaskProgramInputWithDigestsV1(
		definition,
		defaultDigestFunctionsV1(),
	)
}

func buildActorTaskProgramInputWithDigestsV1(
	definition EntryDefinitionV1,
	digests digestFunctionsV1,
) (ProgramInputV1, error) {
	if err := validateDigestFunctionsV1(digests); err != nil {
		return ProgramInputV1{}, err
	}
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return ProgramInputV1{}, err
	}
	if err := validateEntryDefinitionV1(definition, authority, digests); err != nil {
		return ProgramInputV1{}, err
	}
	operation, mask := kindRulesV1(definition.Kind)
	row := make([]byte, RowBytesV1)
	binary.LittleEndian.PutUint16(row[4:6], RowVersionV1)
	binary.LittleEndian.PutUint16(row[6:8], uint16(definition.Kind))
	binary.LittleEndian.PutUint32(row[8:12], RowBytesV1)
	binary.LittleEndian.PutUint16(row[12:14], operation)
	binary.LittleEndian.PutUint32(row[16:20], mask)
	binary.LittleEndian.PutUint32(
		row[20:24],
		uint32(tobj.SymbolSectionCodeV1),
	)
	logical := DigestV1(definition.EntrySymbol.ContractDigest)
	symbolDigest := entrySymbolDigestV1(
		definition.Kind,
		operation,
		definition.EntrySymbol,
		digests,
	)
	copy(row[32:64], symbolDigest[:])
	copy(row[64:96], logical[:])
	copy(row[96:128], definition.StateOrPayloadDescriptorDigest[:])
	copy(row[128:160], definition.MessageOrErrorDescriptorDigest[:])
	copy(row[160:192], definition.TaskResultDescriptorDigest[:])
	copy(row[192:224], definition.TaskResultTransferPlanDigest[:])
	copy(row[224:256], definition.ActorSendableRegistryDigest[:])
	copy(row[256:288], definition.CallShapeBytes[224:256])
	copy(row[288:320], authority.ActorEntryABIDigest[:])
	copy(row[320:352], authority.ActorSourceAPIDigest[:])
	copy(row[352:384], authority.MemoryCallABIDigest[:])
	key := digestWithDomainV1(
		digests.programKey,
		ProgramKeyDigestDomainV1,
		row[4:384],
	)
	copy(row[384:416], key[:])
	candidateName := InputSymbolPrefixV1 + hex.EncodeToString(key[:])
	input := ProgramInputV1{
		CandidateSymbol: tobj.Symbol{
			Name:              candidateName,
			Section:           tobj.SymbolSectionRDataV1,
			Offset:            0,
			HasSignature:      false,
			ParamSlots:        0,
			ReturnSlots:       0,
			HasContractDigest: true,
			ContractDigest:    authority.RegistryArchitectureDigest,
			HasCallABIDigest:  false,
		},
		AlignmentBytes: RowAlignmentBytesV1,
		Origin:         SymbolOriginCompilerV1,
		RowBytes:       row,
		EntrySymbol:    definition.EntrySymbol,
		CallShapeBytes: append([]byte(nil), definition.CallShapeBytes...),
		ObjectRequirements: tobj.CloneObjectRequirementProfileV1(
			definition.ObjectRequirements,
		),
	}
	if err := validateActorTaskProgramInputWithDigestsV1(
		input,
		authority,
		digests,
	); err != nil {
		return ProgramInputV1{}, err
	}
	return input, nil
}

func ValidateActorTaskProgramInputV1(input ProgramInputV1) error {
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return err
	}
	return validateActorTaskProgramInputWithDigestsV1(
		input,
		authority,
		defaultDigestFunctionsV1(),
	)
}

func GenerateActorTaskProgramRegistryV1(
	inputs []ProgramInputV1,
) (RegistryV1, error) {
	return generateActorTaskProgramRegistryWithDigestsV1(
		inputs,
		defaultDigestFunctionsV1(),
	)
}

type retainedProgramInputV1 struct {
	input          ProgramInputV1
	key            DigestV1
	keyPreimage    [380]byte
	symbolDigest   DigestV1
	symbolPreimage []byte
	shapeDigest    DigestV1
}

func generateActorTaskProgramRegistryWithDigestsV1(
	inputs []ProgramInputV1,
	digests digestFunctionsV1,
) (RegistryV1, error) {
	if err := validateDigestFunctionsV1(digests); err != nil {
		return RegistryV1{}, err
	}
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return RegistryV1{}, err
	}
	retained := make([]retainedProgramInputV1, 0, len(inputs))
	keyPreimages := make(map[DigestV1][380]byte)
	symbolPreimages := make(map[DigestV1][]byte)
	shapePreimages := make(map[DigestV1][]byte)
	entryPrograms := make(map[string][380]byte)
	profiles := make([]tobj.ObjectRequirementProfileV1, 0, len(inputs))
	for index, input := range inputs {
		input = cloneProgramInputV1(input)
		if err := validateActorTaskProgramInputWithDigestsV1(
			input,
			authority,
			digests,
		); err != nil {
			return RegistryV1{}, fmt.Errorf(
				"Actor program registry v1: input %d: %w",
				index,
				err,
			)
		}
		var key DigestV1
		copy(key[:], input.RowBytes[384:416])
		var keyPreimage [380]byte
		copy(keyPreimage[:], input.RowBytes[4:384])
		if previous, ok := keyPreimages[key]; ok && previous != keyPreimage {
			return RegistryV1{}, fmt.Errorf(
				"Actor program registry v1: key digest collision",
			)
		}
		keyPreimages[key] = keyPreimage
		kind := EntryKindV1(binary.LittleEndian.Uint16(input.RowBytes[6:8]))
		operation := binary.LittleEndian.Uint16(input.RowBytes[12:14])
		symbolPreimage := entrySymbolPreimageV1(
			kind,
			operation,
			input.EntrySymbol,
		)
		var symbolDigest DigestV1
		copy(symbolDigest[:], input.RowBytes[32:64])
		if previous, ok := symbolPreimages[symbolDigest]; ok &&
			!bytes.Equal(previous, symbolPreimage) {
			return RegistryV1{}, fmt.Errorf(
				"Actor program registry v1: symbol digest collision",
			)
		}
		symbolPreimages[symbolDigest] = append([]byte(nil), symbolPreimage...)
		var shapeDigest DigestV1
		copy(shapeDigest[:], input.RowBytes[256:288])
		if previous, ok := shapePreimages[shapeDigest]; ok &&
			!bytes.Equal(previous, input.CallShapeBytes) {
			return RegistryV1{}, fmt.Errorf(
				"Actor program registry v1: call-shape digest collision",
			)
		}
		shapePreimages[shapeDigest] = append(
			[]byte(nil),
			input.CallShapeBytes...,
		)
		if previous, ok := entryPrograms[input.EntrySymbol.Name]; ok &&
			previous != keyPreimage {
			return RegistryV1{}, fmt.Errorf(
				"Actor program registry v1: one Code symbol has divergent programs",
			)
		}
		entryPrograms[input.EntrySymbol.Name] = keyPreimage
		profiles = append(profiles, input.ObjectRequirements)
		retained = append(retained, retainedProgramInputV1{
			input:          input,
			key:            key,
			keyPreimage:    keyPreimage,
			symbolDigest:   symbolDigest,
			symbolPreimage: symbolPreimage,
			shapeDigest:    shapeDigest,
		})
	}
	sort.Slice(retained, func(left, right int) bool {
		return bytes.Compare(retained[left].key[:], retained[right].key[:]) < 0
	})
	unique := retained[:0]
	for _, candidate := range retained {
		if len(unique) == 0 || unique[len(unique)-1].key != candidate.key {
			unique = append(unique, candidate)
			continue
		}
		previous := unique[len(unique)-1]
		if !bytes.Equal(previous.input.RowBytes, candidate.input.RowBytes) ||
			!bytes.Equal(previous.symbolPreimage, candidate.symbolPreimage) ||
			!bytes.Equal(previous.input.CallShapeBytes, candidate.input.CallShapeBytes) {
			return RegistryV1{}, fmt.Errorf(
				"Actor program registry v1: duplicate candidate differs",
			)
		}
	}
	if len(unique) > MaxRowsV1 {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: unique row count exceeds 4,096",
		)
	}
	profile, err := mergeObjectRequirementsV1(profiles)
	if err != nil {
		return RegistryV1{}, err
	}
	rowsRaw := make([]byte, len(unique)*RowBytesV1)
	actorCount := uint32(0)
	taskCount := uint32(0)
	rebindings := make([]RebindingV1, len(unique))
	for index, candidate := range unique {
		row := rowsRaw[index*RowBytesV1:][:RowBytesV1]
		copy(row, candidate.input.RowBytes)
		entryID := FirstEntryIDV1 + uint32(index)
		binary.LittleEndian.PutUint32(row[0:4], entryID)
		rowDigest := digestWithDomainV1(
			digests.programRow,
			ProgramRowDigestDomainV1,
			row[:416],
		)
		copy(row[416:448], rowDigest[:])
		kind := EntryKindV1(binary.LittleEndian.Uint16(row[6:8]))
		if kind == EntryKindActorV1 {
			actorCount++
		} else {
			taskCount++
		}
		rebindings[index] = RebindingV1{
			CandidateName: candidate.input.CandidateSymbol.Name,
			EntryID:       entryID,
			OffsetBytes:   HeaderBytesV1 + uint64(index*RowBytesV1),
			RowDigest:     rowDigest,
		}
	}
	sort.Slice(rebindings, func(left, right int) bool {
		return rebindings[left].CandidateName < rebindings[right].CandidateName
	})
	headerRaw := make([]byte, HeaderBytesV1)
	copy(headerRaw[0:8], []byte(RegistryMagicV1))
	binary.LittleEndian.PutUint32(headerRaw[8:12], HeaderVersionV1)
	binary.LittleEndian.PutUint32(headerRaw[12:16], HeaderBytesV1)
	binary.LittleEndian.PutUint32(headerRaw[16:20], RowBytesV1)
	binary.LittleEndian.PutUint32(headerRaw[20:24], uint32(len(unique)))
	binary.LittleEndian.PutUint32(headerRaw[24:28], actorCount)
	binary.LittleEndian.PutUint32(headerRaw[28:32], taskCount)
	binary.LittleEndian.PutUint32(headerRaw[32:36], TargetIDV1)
	binary.LittleEndian.PutUint64(headerRaw[40:48], uint64(len(rowsRaw)))
	copy(headerRaw[80:112], authority.ActorEntryABIDigest[:])
	image := append(headerRaw, rowsRaw...)
	registryDigest := digestWithDomainV1(
		digests.registry,
		RegistryDigestDomainV1,
		image,
	)
	copy(image[48:80], registryDigest[:])
	parsed, err := parseActorTaskProgramRegistryWithDigestsV1(
		image,
		authority,
		digests,
	)
	if err != nil {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: independent final parse: %w",
			err,
		)
	}
	tableDigest, err := tobj.ObjectContractTableDigestV1(profile)
	if err != nil {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: merged object table: %w",
			err,
		)
	}
	parsed.ObjectRequirements = profile
	parsed.TargetNote = TargetNoteInputV1{
		TargetID:                     TargetIDV1,
		RegistryRowCount:             uint32(len(unique)),
		RegistryDigest:               registryDigest,
		ActorEntryABIDigest:          authority.ActorEntryABIDigest,
		ActorSourceAPIDigest:         authority.ActorSourceAPIDigest,
		MemoryCallABIDigest:          authority.MemoryCallABIDigest,
		ObjectRequirementTableDigest: tableDigest,
	}
	parsed.Rebindings = rebindings
	if err := ValidateActorTaskProgramTargetNoteInputV1(
		parsed.TargetNote,
		parsed.bytes,
		profile,
	); err != nil {
		return RegistryV1{}, err
	}
	return parsed, nil
}

func ParseActorTaskProgramRegistryV1(raw []byte) (RegistryV1, error) {
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return RegistryV1{}, err
	}
	return parseActorTaskProgramRegistryWithDigestsV1(
		raw,
		authority,
		defaultDigestFunctionsV1(),
	)
}

func parseActorTaskProgramRegistryWithDigestsV1(
	raw []byte,
	authority AuthorityV1,
	digests digestFunctionsV1,
) (RegistryV1, error) {
	if len(raw) < HeaderBytesV1 || len(raw) > MaxRegistryExtentBytesV1 {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: extent %d is out of range",
			len(raw),
		)
	}
	if string(raw[0:8]) != RegistryMagicV1 {
		return RegistryV1{}, fmt.Errorf("Actor program registry v1: bad magic")
	}
	if binary.LittleEndian.Uint32(raw[8:12]) != HeaderVersionV1 ||
		binary.LittleEndian.Uint32(raw[12:16]) != HeaderBytesV1 ||
		binary.LittleEndian.Uint32(raw[16:20]) != RowBytesV1 {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: header or row schema mismatch",
		)
	}
	rowCount := binary.LittleEndian.Uint32(raw[20:24])
	actorCount := binary.LittleEndian.Uint32(raw[24:28])
	taskCount := binary.LittleEndian.Uint32(raw[28:32])
	if rowCount > MaxRowsV1 || actorCount > rowCount || taskCount > rowCount ||
		actorCount+taskCount != rowCount {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: invalid row counts",
		)
	}
	if binary.LittleEndian.Uint32(raw[32:36]) != TargetIDV1 ||
		binary.LittleEndian.Uint32(raw[36:40]) != 0 {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: target or flags mismatch",
		)
	}
	rowsBytes := uint64(rowCount) * RowBytesV1
	if binary.LittleEndian.Uint64(raw[40:48]) != rowsBytes ||
		uint64(len(raw)) != HeaderBytesV1+rowsBytes {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: row extent mismatch",
		)
	}
	var registryDigest DigestV1
	copy(registryDigest[:], raw[48:80])
	var entryABI DigestV1
	copy(entryABI[:], raw[80:112])
	if entryABI != authority.ActorEntryABIDigest {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: stale Actor entry ABI",
		)
	}
	if !allZeroV1(raw[112:128]) {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: header reserved bytes are nonzero",
		)
	}
	registryPreimage := append([]byte(nil), raw...)
	zeroBytesV1(registryPreimage[48:80])
	wantRegistryDigest := digestWithDomainV1(
		digests.registry,
		RegistryDigestDomainV1,
		registryPreimage,
	)
	if registryDigest != wantRegistryDigest {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: registry digest mismatch",
		)
	}
	rows := make([]RowV1, rowCount)
	parsedActors := uint32(0)
	parsedTasks := uint32(0)
	var previousKey DigestV1
	for index := range rows {
		offset := HeaderBytesV1 + index*RowBytesV1
		row, err := parseFinalRowV1(
			raw[offset:offset+RowBytesV1],
			uint32(index),
			authority,
			digests,
		)
		if err != nil {
			return RegistryV1{}, fmt.Errorf(
				"Actor program registry v1: row %d: %w",
				index,
				err,
			)
		}
		if index != 0 && bytes.Compare(previousKey[:], row.ProgramKeyDigest[:]) >= 0 {
			return RegistryV1{}, fmt.Errorf(
				"Actor program registry v1: program keys are not strictly increasing",
			)
		}
		previousKey = row.ProgramKeyDigest
		if row.Kind == EntryKindActorV1 {
			parsedActors++
		} else {
			parsedTasks++
		}
		rows[index] = row
	}
	if parsedActors != actorCount || parsedTasks != taskCount {
		return RegistryV1{}, fmt.Errorf(
			"Actor program registry v1: kind counts mismatch",
		)
	}
	return RegistryV1{
		Header: HeaderV1{
			Version:             HeaderVersionV1,
			HeaderBytes:         HeaderBytesV1,
			RowBytes:            RowBytesV1,
			RowCount:            rowCount,
			ActorRowCount:       actorCount,
			TaskRowCount:        taskCount,
			TargetID:            TargetIDV1,
			RowsBytes:           rowsBytes,
			RegistryDigest:      registryDigest,
			ActorEntryABIDigest: entryABI,
		},
		Rows:  rows,
		bytes: append([]byte(nil), raw...),
	}, nil
}

func ValidateActorTaskProgramTargetNoteInputV1(
	note TargetNoteInputV1,
	registryRaw []byte,
	profile tobj.ObjectRequirementProfileV1,
) error {
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return err
	}
	registry, err := ParseActorTaskProgramRegistryV1(registryRaw)
	if err != nil {
		return err
	}
	if err := tobj.ValidateObjectRequirementProfileV1(profile); err != nil {
		return fmt.Errorf("Actor program registry v1: target-note object table: %w", err)
	}
	if profile.Target != TargetObjectV1 {
		return fmt.Errorf("Actor program registry v1: target-note object target mismatch")
	}
	tableDigest, err := tobj.ObjectContractTableDigestV1(profile)
	if err != nil {
		return fmt.Errorf("Actor program registry v1: target-note object digest: %w", err)
	}
	if note.TargetID != TargetIDV1 ||
		note.RegistryRowCount != registry.Header.RowCount ||
		note.RegistryDigest != registry.Header.RegistryDigest ||
		note.ActorEntryABIDigest != authority.ActorEntryABIDigest ||
		note.ActorSourceAPIDigest != authority.ActorSourceAPIDigest ||
		note.MemoryCallABIDigest != authority.MemoryCallABIDigest ||
		note.ObjectRequirementTableDigest != tableDigest {
		return fmt.Errorf(
			"Actor program registry v1: target-note input mismatch",
		)
	}
	return nil
}

func validateEntryDefinitionV1(
	definition EntryDefinitionV1,
	authority AuthorityV1,
	digests digestFunctionsV1,
) error {
	if definition.Target != TargetObjectV1 {
		return fmt.Errorf("Actor program registry v1: target %q is unsupported", definition.Target)
	}
	operation, _ := kindRulesV1(definition.Kind)
	if operation == 0 {
		return fmt.Errorf("Actor program registry v1: invalid entry kind %d", definition.Kind)
	}
	if err := validateEntrySymbolV1(definition.EntrySymbol); err != nil {
		return err
	}
	if err := validateDescriptorSetV1(
		definition.Kind,
		definition.StateOrPayloadDescriptorDigest,
		definition.MessageOrErrorDescriptorDigest,
		definition.TaskResultDescriptorDigest,
		definition.TaskResultTransferPlanDigest,
		definition.ActorSendableRegistryDigest,
	); err != nil {
		return err
	}
	logical := DigestV1(definition.EntrySymbol.ContractDigest)
	if err := validateCallShapeV1(
		definition.CallShapeBytes,
		definition.Kind,
		logical,
		authority,
		digests,
	); err != nil {
		return err
	}
	return validateObjectRequirementsV1(definition.ObjectRequirements, authority)
}

func validateActorTaskProgramInputWithDigestsV1(
	input ProgramInputV1,
	authority AuthorityV1,
	digests digestFunctionsV1,
) error {
	if input.Origin != SymbolOriginCompilerV1 {
		return fmt.Errorf("Actor program registry v1: candidate is not compiler-owned")
	}
	if input.AlignmentBytes != RowAlignmentBytesV1 ||
		input.CandidateSymbol.Section != tobj.SymbolSectionRDataV1 ||
		input.CandidateSymbol.Offset%RowAlignmentBytesV1 != 0 {
		return fmt.Errorf(
			"Actor program registry v1: candidate section or alignment mismatch",
		)
	}
	if input.CandidateSymbol.HasSignature || input.CandidateSymbol.ParamSlots != 0 ||
		input.CandidateSymbol.ReturnSlots != 0 ||
		!input.CandidateSymbol.HasContractDigest ||
		DigestV1(input.CandidateSymbol.ContractDigest) !=
			authority.RegistryArchitectureDigest ||
		input.CandidateSymbol.HasCallABIDigest ||
		!zeroDigestV1(DigestV1(input.CandidateSymbol.CallABIDigest)) {
		return fmt.Errorf(
			"Actor program registry v1: candidate SymbolV8 metadata mismatch",
		)
	}
	if len(input.RowBytes) != RowBytesV1 || len(input.CallShapeBytes) != CallShapeRowBytesV1 {
		return fmt.Errorf("Actor program registry v1: candidate extent mismatch")
	}
	if binary.LittleEndian.Uint32(input.RowBytes[0:4]) != 0 ||
		!allZeroV1(input.RowBytes[416:448]) {
		return fmt.Errorf("Actor program registry v1: candidate has final-only fields")
	}
	if !validInputSymbolNameV1(input.CandidateSymbol.Name) {
		return fmt.Errorf("Actor program registry v1: malformed candidate name")
	}
	kind := EntryKindV1(binary.LittleEndian.Uint16(input.RowBytes[6:8]))
	operation, mask := kindRulesV1(kind)
	if operation == 0 ||
		binary.LittleEndian.Uint16(input.RowBytes[4:6]) != RowVersionV1 ||
		binary.LittleEndian.Uint32(input.RowBytes[8:12]) != RowBytesV1 ||
		binary.LittleEndian.Uint16(input.RowBytes[12:14]) != operation ||
		binary.LittleEndian.Uint16(input.RowBytes[14:16]) != 0 ||
		binary.LittleEndian.Uint32(input.RowBytes[16:20]) != mask ||
		binary.LittleEndian.Uint32(input.RowBytes[20:24]) !=
			uint32(tobj.SymbolSectionCodeV1) ||
		binary.LittleEndian.Uint32(input.RowBytes[24:28]) != 0 ||
		binary.LittleEndian.Uint32(input.RowBytes[28:32]) != 0 {
		return fmt.Errorf("Actor program registry v1: candidate row schema mismatch")
	}
	if err := validateEntrySymbolV1(input.EntrySymbol); err != nil {
		return err
	}
	logical := DigestV1(input.EntrySymbol.ContractDigest)
	if !bytes.Equal(input.RowBytes[64:96], logical[:]) {
		return fmt.Errorf("Actor program registry v1: logical ABI mismatch")
	}
	wantSymbol := entrySymbolDigestV1(kind, operation, input.EntrySymbol, digests)
	if !bytes.Equal(input.RowBytes[32:64], wantSymbol[:]) {
		return fmt.Errorf("Actor program registry v1: entry symbol identity mismatch")
	}
	var primary, secondary, taskResult, taskTransfer, sendable DigestV1
	copy(primary[:], input.RowBytes[96:128])
	copy(secondary[:], input.RowBytes[128:160])
	copy(taskResult[:], input.RowBytes[160:192])
	copy(taskTransfer[:], input.RowBytes[192:224])
	copy(sendable[:], input.RowBytes[224:256])
	if err := validateDescriptorSetV1(
		kind,
		primary,
		secondary,
		taskResult,
		taskTransfer,
		sendable,
	); err != nil {
		return err
	}
	if err := validateCallShapeV1(
		input.CallShapeBytes,
		kind,
		logical,
		authority,
		digests,
	); err != nil {
		return err
	}
	if !bytes.Equal(input.RowBytes[256:288], input.CallShapeBytes[224:256]) ||
		!bytes.Equal(input.RowBytes[288:320], authority.ActorEntryABIDigest[:]) ||
		!bytes.Equal(input.RowBytes[320:352], authority.ActorSourceAPIDigest[:]) ||
		!bytes.Equal(input.RowBytes[352:384], authority.MemoryCallABIDigest[:]) {
		return fmt.Errorf("Actor program registry v1: current authority digest mismatch")
	}
	wantKey := digestWithDomainV1(
		digests.programKey,
		ProgramKeyDigestDomainV1,
		input.RowBytes[4:384],
	)
	if !bytes.Equal(input.RowBytes[384:416], wantKey[:]) ||
		input.CandidateSymbol.Name != InputSymbolPrefixV1+hex.EncodeToString(wantKey[:]) {
		return fmt.Errorf("Actor program registry v1: candidate key identity mismatch")
	}
	return validateObjectRequirementsV1(input.ObjectRequirements, authority)
}

func validateEntrySymbolV1(symbol tobj.Symbol) error {
	if len(symbol.Name) == 0 || len(symbol.Name) > 65_535 ||
		!utf8.ValidString(symbol.Name) || strings.IndexByte(symbol.Name, 0) >= 0 {
		return fmt.Errorf("Actor program registry v1: malformed Code symbol name")
	}
	if symbol.Name == FinalRegistrySymbolV1 ||
		strings.HasPrefix(symbol.Name, InputSymbolPrefixV1) {
		return fmt.Errorf("Actor program registry v1: Code symbol uses reserved RData name")
	}
	if symbol.Section != tobj.SymbolSectionCodeV1 || symbol.Offset%16 != 0 ||
		!symbol.HasSignature || symbol.ParamSlots != 0 || symbol.ReturnSlots != 1 ||
		!symbol.HasContractDigest || zeroDigestV1(DigestV1(symbol.ContractDigest)) ||
		!symbol.HasCallABIDigest || zeroDigestV1(DigestV1(symbol.CallABIDigest)) {
		return fmt.Errorf("Actor program registry v1: Code symbol metadata mismatch")
	}
	return nil
}

func validateDescriptorSetV1(
	kind EntryKindV1,
	primary DigestV1,
	secondary DigestV1,
	taskResult DigestV1,
	taskTransfer DigestV1,
	sendable DigestV1,
) error {
	if zeroDigestV1(primary) || zeroDigestV1(secondary) {
		return fmt.Errorf("Actor program registry v1: primary descriptor is absent")
	}
	switch kind {
	case EntryKindActorV1:
		if !zeroDigestV1(taskResult) || !zeroDigestV1(taskTransfer) ||
			zeroDigestV1(sendable) {
			return fmt.Errorf("Actor program registry v1: Actor descriptor set mismatch")
		}
	case EntryKindTaskV1:
		if zeroDigestV1(taskResult) || zeroDigestV1(taskTransfer) ||
			!zeroDigestV1(sendable) {
			return fmt.Errorf("Actor program registry v1: Task descriptor set mismatch")
		}
	default:
		return fmt.Errorf("Actor program registry v1: invalid entry kind %d", kind)
	}
	return nil
}

func validateCallShapeV1(
	raw []byte,
	kind EntryKindV1,
	logical DigestV1,
	authority AuthorityV1,
	digests digestFunctionsV1,
) error {
	if len(raw) != CallShapeRowBytesV1 {
		return fmt.Errorf("Actor program registry v1: call-shape extent mismatch")
	}
	operation, _ := kindRulesV1(kind)
	wantFlags := uint32(CallShapeFlagsActorSpawnV1)
	if kind == EntryKindTaskV1 {
		wantFlags = CallShapeFlagsTaskSpawnV1
	}
	if operation == 0 ||
		binary.LittleEndian.Uint16(raw[0:2]) != CallShapeRowVersionV1 ||
		binary.LittleEndian.Uint16(raw[2:4]) != CallShapeRowBytesV1 ||
		binary.LittleEndian.Uint16(raw[4:6]) != operation ||
		EntryKindV1(binary.LittleEndian.Uint16(raw[6:8])) != kind ||
		binary.LittleEndian.Uint16(raw[14:16]) != 0 || raw[23] != 0 ||
		binary.LittleEndian.Uint32(raw[24:28]) != wantFlags ||
		binary.LittleEndian.Uint32(raw[28:32]) != 0 {
		return fmt.Errorf("Actor program registry v1: call-shape schema mismatch")
	}
	inputBytes := binary.LittleEndian.Uint32(raw[8:12])
	inputTokens := binary.LittleEndian.Uint16(raw[12:14])
	resultBytes := binary.LittleEndian.Uint32(raw[16:20])
	resultTokens := binary.LittleEndian.Uint16(raw[20:22])
	resultAlign := raw[22]
	if inputBytes%8 != 0 || inputBytes > MaxInputValueBytesV1 ||
		resultBytes%8 != 0 || resultBytes > MaxResultValueBytesV1 ||
		resultBytes < 48 || inputTokens > MaxOwnerTokenCountV1 ||
		resultTokens > MaxOwnerTokenCountV1 ||
		!powerOfTwoFromOneToSixteenV1(resultAlign) {
		return fmt.Errorf("Actor program registry v1: call-shape span mismatch")
	}
	inputTotal := uint64(inputBytes) + uint64(inputTokens)*8
	resultTotal := uint64(resultBytes) + uint64(resultTokens)*8
	if inputTotal > MaxInputFrameBytesV1 || resultTotal > MaxResultFrameBytesV1 {
		return fmt.Errorf("Actor program registry v1: call-shape total exceeds limit")
	}
	var source, inputLayout, inputOwners, resultLayout, resultOwners, entryABI DigestV1
	copy(source[:], raw[32:64])
	copy(inputLayout[:], raw[64:96])
	copy(inputOwners[:], raw[96:128])
	copy(resultLayout[:], raw[128:160])
	copy(resultOwners[:], raw[160:192])
	copy(entryABI[:], raw[192:224])
	if source != logical || zeroDigestV1(source) || zeroDigestV1(inputLayout) ||
		zeroDigestV1(resultLayout) || entryABI != authority.ActorEntryABIDigest ||
		(zeroDigestV1(inputOwners) != (inputTokens == 0)) ||
		(zeroDigestV1(resultOwners) != (resultTokens == 0)) {
		return fmt.Errorf("Actor program registry v1: call-shape digest binding mismatch")
	}
	wantRowDigest := digestWithDomainV1(
		digests.callShape,
		CallShapeDigestDomainV1,
		raw[:224],
	)
	if !bytes.Equal(raw[224:256], wantRowDigest[:]) {
		return fmt.Errorf("Actor program registry v1: call-shape row digest mismatch")
	}
	return nil
}

func validateObjectRequirementsV1(
	profile tobj.ObjectRequirementProfileV1,
	authority AuthorityV1,
) error {
	if err := tobj.ValidateObjectRequirementProfileV1(profile); err != nil {
		return fmt.Errorf("Actor program registry v1: object requirements: %w", err)
	}
	if profile.Target != TargetObjectV1 ||
		!profile.HasRequirement(tobj.ObjectRequirementActorEntryABIV1) ||
		!profile.HasRequirement(tobj.ObjectRequirementActorRuntimeIntegratedV1) {
		return fmt.Errorf(
			"Actor program registry v1: object requirements omit Actor entry closure",
		)
	}
	if err := requireObjectDigestV1(
		profile,
		tobj.ObjectContractActorEntryABIV1,
		authority.ActorEntryABIDigest,
	); err != nil {
		return err
	}
	return requireObjectDigestV1(
		profile,
		tobj.ObjectContractMemoryCallABIV1,
		authority.MemoryCallABIDigest,
	)
}

func parseFinalRowV1(
	raw []byte,
	ordinal uint32,
	authority AuthorityV1,
	digests digestFunctionsV1,
) (RowV1, error) {
	if len(raw) != RowBytesV1 {
		return RowV1{}, fmt.Errorf("row extent mismatch")
	}
	entryID := binary.LittleEndian.Uint32(raw[0:4])
	kind := EntryKindV1(binary.LittleEndian.Uint16(raw[6:8]))
	operation, mask := kindRulesV1(kind)
	if entryID != FirstEntryIDV1+ordinal || entryID > LastEntryIDV1 {
		return RowV1{}, fmt.Errorf("entry ID is not dense")
	}
	if operation == 0 || binary.LittleEndian.Uint16(raw[4:6]) != RowVersionV1 ||
		binary.LittleEndian.Uint32(raw[8:12]) != RowBytesV1 ||
		binary.LittleEndian.Uint16(raw[12:14]) != operation ||
		binary.LittleEndian.Uint16(raw[14:16]) != 0 ||
		binary.LittleEndian.Uint32(raw[16:20]) != mask ||
		binary.LittleEndian.Uint32(raw[20:24]) != uint32(tobj.SymbolSectionCodeV1) ||
		binary.LittleEndian.Uint32(raw[24:28]) != 0 ||
		binary.LittleEndian.Uint32(raw[28:32]) != 0 {
		return RowV1{}, fmt.Errorf("row schema mismatch")
	}
	row := RowV1{
		EntryID:        entryID,
		Kind:           kind,
		SpawnOperation: operation,
		BindingMask:    mask,
	}
	copy(row.EntrySymbolDigest[:], raw[32:64])
	copy(row.EntryLogicalABIDigest[:], raw[64:96])
	copy(row.StateOrPayloadDescriptorDigest[:], raw[96:128])
	copy(row.MessageOrErrorDescriptorDigest[:], raw[128:160])
	copy(row.TaskResultDescriptorDigest[:], raw[160:192])
	copy(row.TaskResultTransferPlanDigest[:], raw[192:224])
	copy(row.ActorSendableRegistryDigest[:], raw[224:256])
	copy(row.SpawnCallShapeRowDigest[:], raw[256:288])
	copy(row.ActorEntryABIDigest[:], raw[288:320])
	copy(row.ActorSourceAPIDigest[:], raw[320:352])
	copy(row.MemoryCallABIDigest[:], raw[352:384])
	copy(row.ProgramKeyDigest[:], raw[384:416])
	copy(row.RowDigest[:], raw[416:448])
	copy(row.bytes[:], raw)
	if zeroDigestV1(row.EntrySymbolDigest) || zeroDigestV1(row.EntryLogicalABIDigest) ||
		zeroDigestV1(row.SpawnCallShapeRowDigest) {
		return RowV1{}, fmt.Errorf("required identity digest is zero")
	}
	if err := validateDescriptorSetV1(
		kind,
		row.StateOrPayloadDescriptorDigest,
		row.MessageOrErrorDescriptorDigest,
		row.TaskResultDescriptorDigest,
		row.TaskResultTransferPlanDigest,
		row.ActorSendableRegistryDigest,
	); err != nil {
		return RowV1{}, err
	}
	if row.ActorEntryABIDigest != authority.ActorEntryABIDigest ||
		row.ActorSourceAPIDigest != authority.ActorSourceAPIDigest ||
		row.MemoryCallABIDigest != authority.MemoryCallABIDigest {
		return RowV1{}, fmt.Errorf("row authority digest is stale")
	}
	wantKey := digestWithDomainV1(
		digests.programKey,
		ProgramKeyDigestDomainV1,
		raw[4:384],
	)
	if row.ProgramKeyDigest != wantKey {
		return RowV1{}, fmt.Errorf("program key digest mismatch")
	}
	wantRow := digestWithDomainV1(
		digests.programRow,
		ProgramRowDigestDomainV1,
		raw[:416],
	)
	if row.RowDigest != wantRow {
		return RowV1{}, fmt.Errorf("row digest mismatch")
	}
	return row, nil
}

func kindRulesV1(kind EntryKindV1) (uint16, uint32) {
	switch kind {
	case EntryKindActorV1:
		return SpawnOperationActorV1, BindingMaskActorV1
	case EntryKindTaskV1:
		return SpawnOperationTaskV1, BindingMaskTaskV1
	default:
		return 0, 0
	}
}

func entrySymbolPreimageV1(
	kind EntryKindV1,
	operation uint16,
	symbol tobj.Symbol,
) []byte {
	preimage := make([]byte, 0, 8+len(symbol.Name)+64)
	var scalars [8]byte
	binary.LittleEndian.PutUint16(scalars[0:2], uint16(kind))
	binary.LittleEndian.PutUint16(scalars[2:4], operation)
	binary.LittleEndian.PutUint32(scalars[4:8], uint32(len(symbol.Name)))
	preimage = append(preimage, scalars[:]...)
	preimage = append(preimage, []byte(symbol.Name)...)
	preimage = append(preimage, symbol.ContractDigest[:]...)
	preimage = append(preimage, symbol.CallABIDigest[:]...)
	return preimage
}

func entrySymbolDigestV1(
	kind EntryKindV1,
	operation uint16,
	symbol tobj.Symbol,
	digests digestFunctionsV1,
) DigestV1 {
	return digestWithDomainV1(
		digests.entrySymbol,
		EntrySymbolDigestDomainV1,
		entrySymbolPreimageV1(kind, operation, symbol),
	)
}

func digestWithDomainV1(
	digest digestFunctionV1,
	domain string,
	preimage []byte,
) DigestV1 {
	raw := make([]byte, 0, len(domain)+len(preimage))
	raw = append(raw, []byte(domain)...)
	raw = append(raw, preimage...)
	return digest(raw)
}

func validateDigestFunctionsV1(digests digestFunctionsV1) error {
	if digests.callShape == nil || digests.entrySymbol == nil ||
		digests.programKey == nil || digests.programRow == nil ||
		digests.registry == nil {
		return fmt.Errorf("Actor program registry v1: digest function is nil")
	}
	return nil
}

func mergeObjectRequirementsV1(
	profiles []tobj.ObjectRequirementProfileV1,
) (tobj.ObjectRequirementProfileV1, error) {
	if len(profiles) == 0 {
		profile, err := tobj.NewObjectRequirementProfileV1(TargetObjectV1, 0)
		if err != nil {
			return tobj.ObjectRequirementProfileV1{}, err
		}
		return profile, nil
	}
	profile, err := tobj.MergeObjectRequirementProfilesV1(profiles...)
	if err != nil {
		return tobj.ObjectRequirementProfileV1{}, fmt.Errorf(
			"Actor program registry v1: merge object requirements: %w",
			err,
		)
	}
	return profile, nil
}

func requireObjectDigestV1(
	profile tobj.ObjectRequirementProfileV1,
	kind tobj.ObjectContractKindV1,
	want DigestV1,
) error {
	for _, row := range profile.Rows {
		if row.Kind == kind {
			if DigestV1(row.Digest) != want {
				return fmt.Errorf(
					"Actor program registry v1: object kind %d digest mismatch",
					kind,
				)
			}
			return nil
		}
	}
	return fmt.Errorf(
		"Actor program registry v1: object kind %d is absent",
		kind,
	)
}

func validInputSymbolNameV1(name string) bool {
	if !strings.HasPrefix(name, InputSymbolPrefixV1) ||
		len(name) != len(InputSymbolPrefixV1)+64 {
		return false
	}
	for _, value := range []byte(name[len(InputSymbolPrefixV1):]) {
		if !(value >= '0' && value <= '9' || value >= 'a' && value <= 'f') {
			return false
		}
	}
	return true
}

func cloneProgramInputV1(input ProgramInputV1) ProgramInputV1 {
	input.RowBytes = append([]byte(nil), input.RowBytes...)
	input.CallShapeBytes = append([]byte(nil), input.CallShapeBytes...)
	input.ObjectRequirements = tobj.CloneObjectRequirementProfileV1(
		input.ObjectRequirements,
	)
	return input
}

func parseDigestHexV1(text string) (DigestV1, error) {
	var digest DigestV1
	if len(text) != sha256.Size*2 {
		return digest, fmt.Errorf("Actor program registry v1: malformed authority digest")
	}
	raw, err := hex.DecodeString(text)
	if err != nil {
		return digest, fmt.Errorf("Actor program registry v1: decode authority digest: %w", err)
	}
	copy(digest[:], raw)
	if zeroDigestV1(digest) {
		return DigestV1{}, fmt.Errorf("Actor program registry v1: zero authority digest")
	}
	return digest, nil
}

func zeroDigestV1(digest DigestV1) bool {
	return digest == DigestV1{}
}

func allZeroV1(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func zeroBytesV1(raw []byte) {
	for index := range raw {
		raw[index] = 0
	}
}

func powerOfTwoFromOneToSixteenV1(value uint8) bool {
	return value >= 1 && value <= 16 && value&(value-1) == 0
}

type contractFieldV1 struct {
	Bytes  uint32 `json:"bytes"`
	Name   string `json:"name"`
	Offset uint32 `json:"offset"`
	Rule   string `json:"rule"`
}

type contractLayoutV1 struct {
	AlignBytes uint32            `json:"align_bytes"`
	Bytes      uint32            `json:"bytes"`
	Fields     []contractFieldV1 `json:"fields"`
}

type contractDigestRulesV1 struct {
	CallShapeDomain   string `json:"call_shape_domain"`
	EntrySymbolDomain string `json:"entry_symbol_domain"`
	ProgramKeyDomain  string `json:"program_key_domain"`
	ProgramRowDomain  string `json:"program_row_domain"`
	RegistryDomain    string `json:"registry_domain"`
}

type contractAuthorityV1 struct {
	ActorEntryABISHA256          string                  `json:"actor_entry_abi_sha256"`
	ActorSourceAPISHA256         string                  `json:"actor_source_api_sha256"`
	ActorStaticABISHA256         string                  `json:"actor_static_abi_sha256"`
	MemoryCallABIV3SHA256        string                  `json:"memory_callabi_v3_sha256"`
	ObjectRequirementProfile     contractObjectProfileV1 `json:"object_requirement_profile"`
	ObjectRequirementTableSHA256 string                  `json:"object_requirement_table_sha256"`
}

type contractObjectRowV1 struct {
	DigestSHA256 string `json:"digest_sha256"`
	Kind         uint32 `json:"kind"`
}

type contractObjectProfileV1 struct {
	Requirements uint64                `json:"requirements"`
	Rows         []contractObjectRowV1 `json:"rows"`
	Schema       string                `json:"schema"`
	Target       string                `json:"target"`
}

type contractInputV1 struct {
	AlignmentBytes     uint32 `json:"alignment_bytes"`
	ContractSHA256     string `json:"contract_sha256"`
	EntryID            uint32 `json:"entry_id"`
	HasCallABIDigest   bool   `json:"has_call_abi_digest"`
	HasContractDigest  bool   `json:"has_contract_digest"`
	HasSignature       bool   `json:"has_signature"`
	NameRule           string `json:"name_rule"`
	RowDigestZeroBytes uint32 `json:"row_digest_zero_bytes"`
	Section            uint32 `json:"section"`
}

type contractLimitsV1 struct {
	EntryIDMax             uint32 `json:"entry_id_max"`
	EntryIDMin             uint32 `json:"entry_id_min"`
	MaxCompleteExtentBytes uint32 `json:"max_complete_extent_bytes"`
	MaxRows                uint32 `json:"max_rows"`
	MaxSymbolNameBytes     uint32 `json:"max_symbol_name_bytes"`
}

type contractSymbolV1 struct {
	AlignmentBytes uint32 `json:"alignment_bytes"`
	Name           string `json:"name"`
	Section        uint32 `json:"section"`
	WriteProtected bool   `json:"write_protected"`
}

type contractTargetV1 struct {
	ABI          string `json:"abi"`
	Endian       string `json:"endian"`
	ID           uint32 `json:"id"`
	ObjectTarget string `json:"object_target"`
}

type programRegistryContractV1 struct {
	ArchitectureSHA256   string                `json:"architecture_sha256"`
	CanonicalEmptySHA256 string                `json:"canonical_empty_registry_sha256"`
	CurrentAuthority     contractAuthorityV1   `json:"current_authority"`
	DigestRules          contractDigestRulesV1 `json:"digest_rules"`
	FinalSymbol          contractSymbolV1      `json:"final_symbol"`
	Header               contractLayoutV1      `json:"header"`
	Input                contractInputV1       `json:"input"`
	Limits               contractLimitsV1      `json:"limits"`
	Row                  contractLayoutV1      `json:"row"`
	Schema               string                `json:"schema"`
	Target               contractTargetV1      `json:"target"`
	Version              uint32                `json:"version"`
}

func ContractJSONV1() []byte {
	authority, err := CurrentAuthorityV1()
	if err != nil {
		panic(err)
	}
	empty, err := GenerateActorTaskProgramRegistryV1(nil)
	if err != nil {
		panic(err)
	}
	contract := programRegistryContractV1{
		ArchitectureSHA256:   ProgramRegistryArchitectureSHA256V1,
		CanonicalEmptySHA256: hex.EncodeToString(empty.Header.RegistryDigest[:]),
		CurrentAuthority: contractAuthorityV1{
			ActorEntryABISHA256:   hex.EncodeToString(authority.ActorEntryABIDigest[:]),
			ActorSourceAPISHA256:  hex.EncodeToString(authority.ActorSourceAPIDigest[:]),
			ActorStaticABISHA256:  hex.EncodeToString(authority.ActorStaticABIDigest[:]),
			MemoryCallABIV3SHA256: hex.EncodeToString(authority.MemoryCallABIDigest[:]),
			ObjectRequirementProfile: contractObjectProfileFromV1(
				authority.RequiredObjectRequirements,
			),
			ObjectRequirementTableSHA256: hex.EncodeToString(
				authority.RequiredObjectTableDigest[:],
			),
		},
		DigestRules: contractDigestRulesV1{
			CallShapeDomain:   CallShapeDigestDomainV1,
			EntrySymbolDomain: EntrySymbolDigestDomainV1,
			ProgramKeyDomain:  ProgramKeyDigestDomainV1,
			ProgramRowDomain:  ProgramRowDigestDomainV1,
			RegistryDomain:    RegistryDigestDomainV1,
		},
		FinalSymbol: contractSymbolV1{
			AlignmentBytes: RegistryAlignmentBytesV1,
			Name:           FinalRegistrySymbolV1,
			Section:        uint32(tobj.SymbolSectionRDataV1),
			WriteProtected: true,
		},
		Header: contractHeaderLayoutV1(),
		Input: contractInputV1{
			AlignmentBytes:     RowAlignmentBytesV1,
			ContractSHA256:     ProgramRegistryArchitectureSHA256V1,
			EntryID:            0,
			HasCallABIDigest:   false,
			HasContractDigest:  true,
			HasSignature:       false,
			NameRule:           InputSymbolPrefixV1 + "<64-lowercase-hex-key>",
			RowDigestZeroBytes: 32,
			Section:            uint32(tobj.SymbolSectionRDataV1),
		},
		Limits: contractLimitsV1{
			EntryIDMax:             LastEntryIDV1,
			EntryIDMin:             FirstEntryIDV1,
			MaxCompleteExtentBytes: MaxRegistryExtentBytesV1,
			MaxRows:                MaxRowsV1,
			MaxSymbolNameBytes:     65_535,
		},
		Row:    contractRowLayoutV1(),
		Schema: SchemaV1,
		Target: contractTargetV1{
			ABI:          TargetABIV1,
			Endian:       "little",
			ID:           TargetIDV1,
			ObjectTarget: TargetObjectV1,
		},
		Version: HeaderVersionV1,
	}
	raw, err := json.MarshalIndent(contract, "", "  ")
	if err != nil {
		panic("Actor program registry v1: marshal contract: " + err.Error())
	}
	return append(raw, '\n')
}

func contractObjectProfileFromV1(
	profile tobj.ObjectRequirementProfileV1,
) contractObjectProfileV1 {
	rows := make([]contractObjectRowV1, len(profile.Rows))
	for index, row := range profile.Rows {
		rows[index] = contractObjectRowV1{
			DigestSHA256: hex.EncodeToString(row.Digest[:]),
			Kind:         uint32(row.Kind),
		}
	}
	return contractObjectProfileV1{
		Requirements: uint64(profile.Requirements),
		Rows:         rows,
		Schema:       profile.Schema,
		Target:       profile.Target,
	}
}

func contractHeaderLayoutV1() contractLayoutV1 {
	return contractLayoutV1{
		AlignBytes: RegistryAlignmentBytesV1,
		Bytes:      HeaderBytesV1,
		Fields: []contractFieldV1{
			{8, "magic", 0, "TATPRV1 followed by NUL"},
			{4, "abi_version", 8, "u32=1"},
			{4, "header_bytes", 12, "u32=128"},
			{4, "row_bytes", 16, "u32=448"},
			{4, "row_count", 20, "u32=0..4096"},
			{4, "actor_row_count", 24, "u32<=row_count"},
			{4, "task_row_count", 28, "u32<=row_count"},
			{4, "target_id", 32, "u32=1"},
			{4, "flags", 36, "u32=0"},
			{8, "rows_bytes", 40, "u64=row_count*448"},
			{32, "registry_digest", 48, "registry digest rule"},
			{32, "actor_entry_abi_digest", 80, "current object kind 31"},
			{16, "reserved_zero", 112, "all zero"},
		},
	}
}

func contractRowLayoutV1() contractLayoutV1 {
	return contractLayoutV1{
		AlignBytes: RowAlignmentBytesV1,
		Bytes:      RowBytesV1,
		Fields: []contractFieldV1{
			{4, "entry_id", 0, "dense 0x1000+ordinal"},
			{2, "row_version", 4, "u16=1"},
			{2, "entry_kind", 6, "Actor=1 or Task=2"},
			{4, "row_bytes", 8, "u32=448"},
			{2, "spawn_operation", 12, "Actor=1 or Task=14"},
			{2, "reserved_zero0", 14, "u16=0"},
			{4, "binding_mask", 16, "Actor=0x13 or Task=0x0f"},
			{4, "entry_symbol_section", 20, "TOBJ CODE=1"},
			{4, "flags", 24, "u32=0"},
			{4, "reserved_zero1", 28, "u32=0"},
			{32, "entry_symbol_digest", 32, "entry-symbol digest rule"},
			{32, "entry_logical_abi_digest", 64, "nonzero exact logical ABI"},
			{32, "state_or_payload_descriptor_digest", 96, "nonzero"},
			{32, "message_or_error_descriptor_digest", 128, "nonzero"},
			{32, "task_result_descriptor_digest", 160, "Task nonzero; Actor zero"},
			{32, "task_result_transfer_plan_digest", 192, "Task nonzero; Actor zero"},
			{32, "actor_sendable_registry_digest", 224, "Actor nonzero; Task zero"},
			{32, "spawn_call_shape_row_digest", 256, "operation 1 or 14 row"},
			{32, "actor_entry_abi_digest", 288, "current object kind 31"},
			{32, "actor_source_api_digest", 320, "current Actor source API"},
			{32, "memory_callabi_v3_digest", 352, "current Memory CallABI v3"},
			{32, "program_key_digest", 384, "program-key digest rule"},
			{32, "row_digest", 416, "final-row digest rule"},
		},
	}
}

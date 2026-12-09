package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
)

const (
	supervisorPackagedConfigDomainV1 = "tetra.supervisor.packaged-config.v1\x00"
	supervisorFactoryKeyDomainV1     = "tetra.supervisor.factory-key.v1\x00"
	supervisorFactoryDomainV1        = "tetra.supervisor.factory.v1\x00"
	supervisorInitLeafDomainV1       = "tetra.supervisor.factory-init-leaf.v1\x00"
	supervisorDropLeafDomainV1       = "tetra.supervisor.factory-drop-leaf.v1\x00"
	supervisorCaseDomainV1           = "tetra.supervisor.factory-case.v1\x00"
	supervisorSwitchesDomainV1       = "tetra.supervisor.factory-switches.v1\x00"
	supervisorRegistryDomainV1       = "tetra.supervisor.factory-registry-image.v1\x00"
	supervisorInvocationDomainV1     = "tetra.supervisor.factory-invocation.v1\x00"
	supervisorResultDomainV1         = "tetra.supervisor.factory-result.v1\x00"
	supervisorSpecDomainV1           = "tetra.supervisor.spec.v1\x00"
	supervisorRegistryNameDomainV1   = "tetra.actor.registry-name.v1\x00"
	supervisorBackoffDomainV1        = "tetra.supervisor.backoff.v1\x00"
)

type SupervisorFactoryDefinitionV1 struct {
	InitializerLogicalDigest   [32]byte
	EntryLogicalDigest         [32]byte
	StateDescriptorDigest      [32]byte
	MessageDescriptorDigest    [32]byte
	Config                     []byte
	StateAlign                 uint32
	StateBytes                 uint64
	StateMaxBytes              uint64
	StateDescriptorRDataOffset uint64
}

type SupervisorFactoryRegistryV1 struct {
	Header SupervisorFactoryRegistryHeaderV1
	Rows   []SupervisorFactoryRegistryRowV1
	Image  []byte
}

type supervisorFactoryCandidateV1 struct {
	definition   SupervisorFactoryDefinitionV1
	configDigest [32]byte
	keyDigest    [32]byte
	keyPreimage  [160]byte
}

func SupervisorPackagedConfigDigestV1(config []byte) ([32]byte, error) {
	if len(config) > SupervisorFactoryMaxConfigBytesV1 {
		return [32]byte{}, fmt.Errorf("supervisor factory config exceeds 65,536 bytes")
	}
	preimage := make([]byte, 0, len(supervisorPackagedConfigDomainV1)+4+len(config))
	preimage = append(preimage, supervisorPackagedConfigDomainV1...)
	var length [4]byte
	binary.LittleEndian.PutUint32(length[:], uint32(len(config)))
	preimage = append(preimage, length[:]...)
	preimage = append(preimage, config...)
	return sha256.Sum256(preimage), nil
}

func SupervisorFactoryKeyDigestV1(
	initializer [32]byte,
	entry [32]byte,
	stateDescriptor [32]byte,
	messageDescriptor [32]byte,
	configDigest [32]byte,
) [32]byte {
	preimage := make([]byte, 0, len(supervisorFactoryKeyDomainV1)+160)
	preimage = append(preimage, supervisorFactoryKeyDomainV1...)
	for _, digest := range [][32]byte{
		initializer, entry, stateDescriptor, messageDescriptor, configDigest,
	} {
		preimage = append(preimage, digest[:]...)
	}
	return sha256.Sum256(preimage)
}

func SupervisorFactoryDigestV1(id uint32, key [32]byte) [32]byte {
	preimage := make([]byte, 0, len(supervisorFactoryDomainV1)+4+32)
	preimage = append(preimage, supervisorFactoryDomainV1...)
	var rawID [4]byte
	binary.LittleEndian.PutUint32(rawID[:], id)
	preimage = append(preimage, rawID[:]...)
	preimage = append(preimage, key[:]...)
	return sha256.Sum256(preimage)
}

func BuildSupervisorFactoryRegistryV1(
	rdataOffset uint64,
	objectFormatDigest [32]byte,
	definitions []SupervisorFactoryDefinitionV1,
) (SupervisorFactoryRegistryV1, error) {
	if rdataOffset%64 != 0 || objectFormatDigest == ([32]byte{}) {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry RData authority is invalid")
	}
	if len(definitions) > SupervisorFactoryMaxRowsV1 {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry has more than 4,096 rows")
	}
	candidates := make([]supervisorFactoryCandidateV1, 0, len(definitions))
	configPreimages := map[[32]byte][]byte{}
	keyPreimages := map[[32]byte][160]byte{}
	for index, definition := range definitions {
		definition.Config = append([]byte(nil), definition.Config...)
		if err := validateSupervisorFactoryDefinitionV1(definition); err != nil {
			return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor factory %d: %w", index, err)
		}
		configDigest, err := SupervisorPackagedConfigDigestV1(definition.Config)
		if err != nil {
			return SupervisorFactoryRegistryV1{}, err
		}
		if previous, ok := configPreimages[configDigest]; ok &&
			!bytes.Equal(previous, definition.Config) {
			return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor config digest collision")
		}
		configPreimages[configDigest] = append([]byte(nil), definition.Config...)
		var keyPreimage [160]byte
		for digestIndex, digest := range [][32]byte{
			definition.InitializerLogicalDigest,
			definition.EntryLogicalDigest,
			definition.StateDescriptorDigest,
			definition.MessageDescriptorDigest,
			configDigest,
		} {
			copy(keyPreimage[digestIndex*32:(digestIndex+1)*32], digest[:])
		}
		key := SupervisorFactoryKeyDigestV1(
			definition.InitializerLogicalDigest,
			definition.EntryLogicalDigest,
			definition.StateDescriptorDigest,
			definition.MessageDescriptorDigest,
			configDigest,
		)
		if previous, ok := keyPreimages[key]; ok && previous != keyPreimage {
			return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor factory key digest collision")
		}
		keyPreimages[key] = keyPreimage
		candidates = append(candidates, supervisorFactoryCandidateV1{
			definition: definition, configDigest: configDigest,
			keyDigest: key, keyPreimage: keyPreimage,
		})
	}
	sort.Slice(candidates, func(i, j int) bool {
		return bytes.Compare(candidates[i].keyDigest[:], candidates[j].keyDigest[:]) < 0
	})
	unique := candidates[:0]
	for _, candidate := range candidates {
		if len(unique) == 0 || unique[len(unique)-1].keyDigest != candidate.keyDigest {
			unique = append(unique, candidate)
			continue
		}
		previous := unique[len(unique)-1]
		if previous.keyPreimage != candidate.keyPreimage ||
			!supervisorFactoryDefinitionEqualV1(previous.definition, candidate.definition) {
			return SupervisorFactoryRegistryV1{}, fmt.Errorf("duplicate supervisor factory differs")
		}
	}
	rowsBytes, ok := checkedMulSupervisorV1(uint64(len(unique)), SupervisorFactoryRegistryRowBytesV1)
	if !ok {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry row extent overflow")
	}
	rowsOffset, ok := checkedAddSupervisorV1(rdataOffset, SupervisorFactoryRegistryHeaderBytesV1)
	if !ok {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry row offset overflow")
	}
	configOffset, ok := checkedAddSupervisorV1(rowsOffset, rowsBytes)
	if !ok || configOffset%64 != 0 {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry config offset is invalid")
	}
	configRegion := make([]byte, 0)
	rows := make([]SupervisorFactoryRegistryRowV1, len(unique))
	callABI := mustSupervisorDigestV1(SupervisorFactoryMemoryCallABISHA256V1)
	caseDigests := make([][32]byte, len(unique))
	for index, candidate := range unique {
		aligned := alignSupervisorV1(uint64(len(configRegion)), 64)
		if aligned > uint64(len(configRegion)) {
			configRegion = append(configRegion, make([]byte, int(aligned)-len(configRegion))...)
		}
		absoluteConfig, ok := checkedAddSupervisorV1(configOffset, uint64(len(configRegion)))
		if !ok {
			return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor config absolute offset overflow")
		}
		configRegion = append(configRegion, candidate.definition.Config...)
		id := uint32(SupervisorFactoryFirstIDV1 + index)
		factoryDigest := SupervisorFactoryDigestV1(id, candidate.keyDigest)
		caseDigest := supervisorFactoryCaseDigestV1(
			id,
			factoryDigest,
			candidate.definition.InitializerLogicalDigest,
			candidate.definition.StateDescriptorDigest,
			callABI,
		)
		caseDigests[index] = caseDigest
		rows[index] = SupervisorFactoryRegistryRowV1{
			FactoryID:                  id,
			ConfigRDataOffset:          absoluteConfig,
			ConfigBytes:                uint32(len(candidate.definition.Config)),
			StateAlign:                 candidate.definition.StateAlign,
			StateBytes:                 candidate.definition.StateBytes,
			StateMaxBytes:              candidate.definition.StateMaxBytes,
			StateDescriptorRDataOffset: candidate.definition.StateDescriptorRDataOffset,
			ResultMinBytes:             SupervisorFactoryResultBytesV1,
			InitializerLogicalDigest:   candidate.definition.InitializerLogicalDigest,
			EntryLogicalDigest:         candidate.definition.EntryLogicalDigest,
			StateDescriptorDigest:      candidate.definition.StateDescriptorDigest,
			MessageDescriptorDigest:    candidate.definition.MessageDescriptorDigest,
			PackagedConfigDigest:       candidate.configDigest,
			FactoryDigest:              factoryDigest,
			DispatchCaseDigest:         caseDigest,
			CallABIDigest:              callABI,
			FactoryKeyDigest:           candidate.keyDigest,
		}
	}
	finalConfigBytes := alignSupervisorV1(uint64(len(configRegion)), 64)
	if finalConfigBytes > uint64(len(configRegion)) {
		configRegion = append(configRegion, make([]byte, int(finalConfigBytes)-len(configRegion))...)
	}
	totalBytes, ok := checkedAddSupervisorV1(
		SupervisorFactoryRegistryHeaderBytesV1+rowsBytes,
		uint64(len(configRegion)),
	)
	if !ok || totalBytes > SupervisorFactoryMaxRegistryImageBytesV1 {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry image extent is invalid")
	}
	header := SupervisorFactoryRegistryHeaderV1{
		ABIVersion:            1,
		HeaderBytes:           SupervisorFactoryRegistryHeaderBytesV1,
		RowBytes:              SupervisorFactoryRegistryRowBytesV1,
		RowCount:              uint32(len(rows)),
		RowsRDataOffset:       rowsOffset,
		RowsBytes:             rowsBytes,
		ConfigRegionOffset:    configOffset,
		ConfigRegionBytes:     uint64(len(configRegion)),
		DispatchLogicalDigest: SupervisorFactoryDispatchLogicalDigestV1(caseDigests),
		CallABIDigest:         callABI,
		ObjectFormatDigest:    objectFormatDigest,
	}
	image := make([]byte, int(totalBytes))
	encodeSupervisorRegistryHeaderV1(header, image[:SupervisorFactoryRegistryHeaderBytesV1])
	for index, row := range rows {
		offset := SupervisorFactoryRegistryHeaderBytesV1 + index*SupervisorFactoryRegistryRowBytesV1
		encodeSupervisorRegistryRowV1(row, image[offset:offset+SupervisorFactoryRegistryRowBytesV1])
	}
	copy(image[SupervisorFactoryRegistryHeaderBytesV1+int(rowsBytes):], configRegion)
	header.RegistryDigest = supervisorDigestDomainV1(supervisorRegistryDomainV1, image)
	copy(image[48:80], header.RegistryDigest[:])
	parsed, err := ValidateSupervisorFactoryRegistryImageV1(image, rdataOffset, objectFormatDigest)
	if err != nil {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry independent parse: %w", err)
	}
	return parsed, nil
}

func ValidateSupervisorFactoryRegistryImageV1(
	image []byte,
	rdataOffset uint64,
	objectFormatDigest [32]byte,
) (SupervisorFactoryRegistryV1, error) {
	if rdataOffset%64 != 0 || len(image) < SupervisorFactoryRegistryHeaderBytesV1 ||
		len(image) > SupervisorFactoryMaxRegistryImageBytesV1 {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry image extent is invalid")
	}
	header := decodeSupervisorRegistryHeaderV1(image[:SupervisorFactoryRegistryHeaderBytesV1])
	if header.ABIVersion != 1 || header.HeaderBytes != SupervisorFactoryRegistryHeaderBytesV1 ||
		header.RowBytes != SupervisorFactoryRegistryRowBytesV1 ||
		header.RowCount > SupervisorFactoryMaxRowsV1 || header.ReservedZero != ([16]byte{}) ||
		header.CallABIDigest != mustSupervisorDigestV1(SupervisorFactoryMemoryCallABISHA256V1) ||
		header.ObjectFormatDigest != objectFormatDigest {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry header is invalid")
	}
	rowsBytes, ok := checkedMulSupervisorV1(
		uint64(header.RowCount),
		SupervisorFactoryRegistryRowBytesV1,
	)
	wantRowsOffset, addOK := checkedAddSupervisorV1(
		rdataOffset,
		SupervisorFactoryRegistryHeaderBytesV1,
	)
	wantConfigOffset, configOK := checkedAddSupervisorV1(wantRowsOffset, rowsBytes)
	wantTotal, totalOK := checkedAddSupervisorV1(
		SupervisorFactoryRegistryHeaderBytesV1+rowsBytes,
		header.ConfigRegionBytes,
	)
	if !ok || !addOK || !configOK || !totalOK ||
		header.RowsBytes != rowsBytes || header.RowsRDataOffset != wantRowsOffset ||
		header.ConfigRegionOffset != wantConfigOffset ||
		header.ConfigRegionBytes%64 != 0 || wantTotal != uint64(len(image)) {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry extents are invalid")
	}
	zeroDigestImage := append([]byte(nil), image...)
	for index := 48; index < 80; index++ {
		zeroDigestImage[index] = 0
	}
	if supervisorDigestDomainV1(supervisorRegistryDomainV1, zeroDigestImage) != header.RegistryDigest {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry digest mismatch")
	}
	rows := make([]SupervisorFactoryRegistryRowV1, header.RowCount)
	caseDigests := make([][32]byte, header.RowCount)
	for index := range rows {
		offset := SupervisorFactoryRegistryHeaderBytesV1 + index*SupervisorFactoryRegistryRowBytesV1
		row := decodeSupervisorRegistryRowV1(image[offset : offset+SupervisorFactoryRegistryRowBytesV1])
		if err := validateSupervisorRegistryRowV1(
			row,
			uint32(SupervisorFactoryFirstIDV1+index),
			image,
			rdataOffset,
			header,
		); err != nil {
			return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor registry row %d: %w", index, err)
		}
		rows[index] = row
		caseDigests[index] = row.DispatchCaseDigest
	}
	if SupervisorFactoryDispatchLogicalDigestV1(caseDigests) != header.DispatchLogicalDigest {
		return SupervisorFactoryRegistryV1{}, fmt.Errorf("supervisor dispatch logical digest mismatch")
	}
	return SupervisorFactoryRegistryV1{
		Header: header,
		Rows:   rows,
		Image:  append([]byte(nil), image...),
	}, nil
}

func SupervisorFactoryDispatchLogicalDigestV1(caseDigests [][32]byte) [32]byte {
	tree, _, _ := supervisorDispatchTreeBytesV1(caseDigests, 0, len(caseDigests))
	preimage := make([]byte, 0, len(supervisorSwitchesDomainV1)+4+len(tree))
	preimage = append(preimage, supervisorSwitchesDomainV1...)
	var count [4]byte
	binary.LittleEndian.PutUint32(count[:], uint32(len(caseDigests)))
	preimage = append(preimage, count[:]...)
	preimage = append(preimage, tree...)
	return sha256.Sum256(preimage)
}

func SupervisorFactoryDispatchShapeV1(rowCount int) (uint32, uint32, error) {
	if rowCount < 0 || rowCount > SupervisorFactoryMaxRowsV1 {
		return 0, 0, fmt.Errorf("supervisor dispatch row count is invalid")
	}
	digests := make([][32]byte, rowCount)
	for index := range digests {
		digests[index][0] = byte(index + 1)
	}
	_, root, depth := supervisorDispatchTreeBytesV1(digests, 0, len(digests))
	return root, depth, nil
}

func FinalizeSupervisorFactoryInvocationV1(value *SupervisorFactoryInvocationV1) error {
	if value == nil {
		return fmt.Errorf("supervisor factory invocation is nil")
	}
	value.ABIVersion = 1
	value.StructBytes = SupervisorFactoryInvocationBytesV1
	value.InvocationDigest = [32]byte{}
	value.InvocationDigest = supervisorDigestDomainV1(
		supervisorInvocationDomainV1,
		encodeSupervisorInvocationV1(*value),
	)
	return nil
}

func ValidateSupervisorFactoryInvocationV1(
	value SupervisorFactoryInvocationV1,
	row SupervisorFactoryRegistryRowV1,
) RawCallStatusV1 {
	if value.ABIVersion != 1 || value.StructBytes != SupervisorFactoryInvocationBytesV1 ||
		(value.Operation != uint32(SupervisorFactoryOperationInitV1) &&
			value.Operation != uint32(SupervisorFactoryOperationDropV1)) ||
		value.ReservedZeroU32 != 0 || value.ReservedZero != ([56]byte{}) {
		return RawCallStatusABIMismatchV1
	}
	claimed := value.InvocationDigest
	value.InvocationDigest = [32]byte{}
	if supervisorDigestDomainV1(
		supervisorInvocationDomainV1,
		encodeSupervisorInvocationV1(value),
	) != claimed {
		return RawCallStatusABIMismatchV1
	}
	if value.FactoryRegistryID != row.FactoryID || value.StateAlign != row.StateAlign ||
		value.CallSequence == 0 || !validLocalActorRefV1(value.SupervisorRef) ||
		!validLocalActorRefV1(value.ProvisionalChildRef) ||
		value.ChildBinding == (MemoryDomainBindingV1{}) ||
		value.OwnedRegionPtr == 0 || value.OwnedRegionPtr%64 != 0 ||
		value.OwnedRegionBytes != 256 || value.ConfigBytes != uint64(row.ConfigBytes) ||
		value.ExpectedFactoryDigest != row.FactoryDigest ||
		value.ExpectedConfigDigest != row.PackagedConfigDigest ||
		value.ExpectedStateDescriptorDigest != row.StateDescriptorDigest ||
		value.ExpectedCallABIDigest != row.CallABIDigest {
		return RawCallStatusCorruptV1
	}
	allocation := value.RootAllocation
	wantBytes := row.StateBytes
	if wantBytes == 0 {
		wantBytes = 1
	}
	if allocation.PayloadPtr == 0 || allocation.Token == 0 || allocation.UsableBytes < wantBytes ||
		allocation.DomainHandle != value.ChildBinding.DomainHandle ||
		allocation.AllocatorAuthority != value.ChildBinding.AllocatorAuthority ||
		allocation.PayloadPtr%uint64(row.StateAlign) != 0 {
		return RawCallStatusCorruptV1
	}
	if value.Operation == uint32(SupervisorFactoryOperationInitV1) {
		if value.ResultCapacity < SupervisorFactoryResultBytesV1 {
			return RawCallStatusResultTooSmallV1
		}
		if value.ResultPtr == 0 || value.ResultPtr%64 != 0 {
			return RawCallStatusABIMismatchV1
		}
	} else if value.ResultPtr != 0 || value.ResultCapacity != 0 {
		return RawCallStatusABIMismatchV1
	}
	if !supervisorInvocationExtentsDisjointV1(value, wantBytes) {
		return RawCallStatusCorruptV1
	}
	return RawCallStatusOKV1
}

func FinalizeSupervisorFactoryResultV1(value *SupervisorFactoryResultV1) error {
	if value == nil {
		return fmt.Errorf("supervisor factory result is nil")
	}
	value.ABIVersion = 1
	value.StructBytes = SupervisorFactoryResultBytesV1
	value.ResultDigest = [32]byte{}
	value.ResultDigest = supervisorDigestDomainV1(
		supervisorResultDomainV1,
		encodeSupervisorResultV1(*value),
	)
	return nil
}

func ValidateSupervisorFactoryResultV1(
	value SupervisorFactoryResultV1,
	invocation SupervisorFactoryInvocationV1,
	row SupervisorFactoryRegistryRowV1,
) error {
	if value.ABIVersion != 1 || value.StructBytes != SupervisorFactoryResultBytesV1 ||
		value.ReservedZero != ([16]byte{}) || value.FactoryRegistryID != row.FactoryID ||
		value.StateAlign != row.StateAlign || value.CallSequence != invocation.CallSequence ||
		value.StateBytes != row.StateBytes || value.FactoryDigest != row.FactoryDigest ||
		value.ConfigDigest != row.PackagedConfigDigest ||
		value.StateDescriptorDigest != row.StateDescriptorDigest ||
		value.CallABIDigest != row.CallABIDigest {
		return fmt.Errorf("supervisor factory result binding is invalid")
	}
	claimed := value.ResultDigest
	value.ResultDigest = [32]byte{}
	if supervisorDigestDomainV1(supervisorResultDomainV1, encodeSupervisorResultV1(value)) != claimed {
		return fmt.Errorf("supervisor factory result digest mismatch")
	}
	switch SupervisorFactoryOutcomeV1(value.Outcome) {
	case SupervisorFactorySuccessV1:
		if value.Detail != 0 || value.RootAllocation != invocation.RootAllocation {
			return fmt.Errorf("supervisor factory success result is invalid")
		}
	case SupervisorFactoryResourceExhaustedV1:
		if value.Detail != 1 || value.RootAllocation != invocation.RootAllocation {
			return fmt.Errorf("supervisor factory exhaustion result is invalid")
		}
	default:
		return fmt.Errorf("supervisor factory result outcome is invalid")
	}
	return nil
}

func ValidateSupervisorSpecV1(
	header SupervisorSpecHeaderV1,
	children []SupervisorChildSpecV1,
) error {
	if len(children) == 0 || len(children) > SupervisorMaxChildrenV1 ||
		header.ChildCount != uint32(len(children)) || header.Flags != 0 ||
		header.TreeDepth == 0 || header.TreeDepth > 32 ||
		(header.Strategy != uint32(SupervisorStrategyOneForOneV1) &&
			header.Strategy != uint32(SupervisorStrategyRestForOneV1)) ||
		header.ChildSpecsImageOffset%64 != 0 ||
		header.ChildSpecsBytes != uint64(len(children))*SupervisorChildSpecBytesV1 ||
		header.ApplicationIDDigest == ([32]byte{}) || header.RootNameDigest == ([32]byte{}) {
		return fmt.Errorf("supervisor spec header is invalid")
	}
	childBytes := make([]byte, 0, len(children)*SupervisorChildSpecBytesV1)
	seenIDs := map[[32]byte]struct{}{}
	seenNames := map[string]struct{}{}
	for index, child := range children {
		if err := validateSupervisorChildSpecV1(child, uint32(index)); err != nil {
			return fmt.Errorf("supervisor child %d: %w", index, err)
		}
		if _, exists := seenIDs[child.ChildIDDigest]; exists {
			return fmt.Errorf("supervisor child identity is duplicated")
		}
		seenIDs[child.ChildIDDigest] = struct{}{}
		if child.Flags&SupervisorChildFlagHasRegistryNameV1 != 0 {
			name := string(child.RegistryNameBytes[:child.RegistryNameLength])
			if _, exists := seenNames[name]; exists {
				return fmt.Errorf("supervisor registry name is duplicated")
			}
			seenNames[name] = struct{}{}
		}
		childBytes = append(childBytes, encodeSupervisorChildSpecV1(child)...)
	}
	want := SupervisorSpecDigestV1(header, childBytes)
	if header.SpecDigest != want {
		return fmt.Errorf("supervisor spec digest mismatch")
	}
	return nil
}

func SupervisorSpecDigestV1(header SupervisorSpecHeaderV1, childBytes []byte) [32]byte {
	preimage := make([]byte, 0, len(supervisorSpecDomainV1)+4+32+20+32+len(childBytes))
	preimage = append(preimage, supervisorSpecDomainV1...)
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], 1)
	preimage = append(preimage, u32[:]...)
	preimage = append(preimage, header.ApplicationIDDigest[:]...)
	for _, value := range []uint32{header.Strategy, header.ChildCount, header.TreeDepth, 0} {
		binary.LittleEndian.PutUint32(u32[:], value)
		preimage = append(preimage, u32[:]...)
	}
	preimage = append(preimage, header.RootNameDigest[:]...)
	preimage = append(preimage, childBytes...)
	return sha256.Sum256(preimage)
}

func SupervisorRegistryNameDigestV1(name string) ([32]byte, error) {
	if !validSupervisorRegistryNameV1(name) {
		return [32]byte{}, fmt.Errorf("supervisor registry name is invalid")
	}
	preimage := make([]byte, 0, len(supervisorRegistryNameDomainV1)+4+len(name))
	preimage = append(preimage, supervisorRegistryNameDomainV1...)
	var length [4]byte
	binary.LittleEndian.PutUint32(length[:], uint32(len(name)))
	preimage = append(preimage, length[:]...)
	preimage = append(preimage, name...)
	return sha256.Sum256(preimage), nil
}

func SupervisorBackoffMillisV1(
	supervisor ActorRefV1,
	ordinal uint32,
	restartSequence uint64,
	specDigest [32]byte,
) (uint32, error) {
	if !validLocalActorRefV1(supervisor) || ordinal >= SupervisorMaxChildrenV1 ||
		specDigest == ([32]byte{}) {
		return 0, fmt.Errorf("supervisor backoff identity is invalid")
	}
	shift := restartSequence
	if shift > 6 {
		shift = 6
	}
	capMillis := uint64(100) << shift
	if capMillis > 5_000 {
		capMillis = 5_000
	}
	preimage := make([]byte, 0, len(supervisorBackoffDomainV1)+16+8+8+32)
	preimage = append(preimage, supervisorBackoffDomainV1...)
	var raw [16]byte
	binary.LittleEndian.PutUint32(raw[0:4], supervisor.ActorSlot)
	binary.LittleEndian.PutUint32(raw[4:8], supervisor.RouteIndex)
	binary.LittleEndian.PutUint64(raw[8:16], supervisor.Generation)
	preimage = append(preimage, raw[:]...)
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], ordinal)
	preimage = append(preimage, u32[:]...)
	preimage = append(preimage, 0, 0, 0, 0)
	var u64 [8]byte
	binary.LittleEndian.PutUint64(u64[:], restartSequence)
	preimage = append(preimage, u64[:]...)
	preimage = append(preimage, specDigest[:]...)
	digest := sha256.Sum256(preimage)
	random := binary.BigEndian.Uint64(digest[:8])
	return uint32(100 + random%(capMillis-99)), nil
}

func validateSupervisorFactoryDefinitionV1(value SupervisorFactoryDefinitionV1) error {
	if value.InitializerLogicalDigest == ([32]byte{}) || value.EntryLogicalDigest == ([32]byte{}) ||
		value.StateDescriptorDigest == ([32]byte{}) || value.MessageDescriptorDigest == ([32]byte{}) ||
		value.StateAlign == 0 || value.StateAlign > SupervisorFactoryMaxStateAlignV1 ||
		value.StateAlign&(value.StateAlign-1) != 0 || value.StateBytes > value.StateMaxBytes ||
		value.StateMaxBytes > SupervisorFactoryMaxStateBytesV1 ||
		value.StateDescriptorRDataOffset == 0 {
		return fmt.Errorf("supervisor factory definition is invalid")
	}
	if len(value.Config) > SupervisorFactoryMaxConfigBytesV1 {
		return fmt.Errorf("supervisor factory config exceeds 65,536 bytes")
	}
	return nil
}

func validateSupervisorRegistryRowV1(
	row SupervisorFactoryRegistryRowV1,
	wantID uint32,
	image []byte,
	rdataOffset uint64,
	header SupervisorFactoryRegistryHeaderV1,
) error {
	if row.FactoryID != wantID || row.Flags != 0 ||
		row.ConfigBytes > SupervisorFactoryMaxConfigBytesV1 ||
		row.StateAlign == 0 || row.StateAlign > SupervisorFactoryMaxStateAlignV1 ||
		row.StateAlign&(row.StateAlign-1) != 0 || row.StateBytes > row.StateMaxBytes ||
		row.StateMaxBytes > SupervisorFactoryMaxStateBytesV1 || row.StateDescriptorRDataOffset == 0 ||
		row.ResultMinBytes != SupervisorFactoryResultBytesV1 || row.ReservedZeroU64 != 0 ||
		row.ReservedZero != ([32]byte{}) || row.CallABIDigest != header.CallABIDigest {
		return fmt.Errorf("row fixed fields are invalid")
	}
	if row.ConfigRDataOffset < header.ConfigRegionOffset {
		return fmt.Errorf("config offset precedes config region")
	}
	relative := row.ConfigRDataOffset - rdataOffset
	end, ok := checkedAddSupervisorV1(relative, uint64(row.ConfigBytes))
	if !ok || end > uint64(len(image)) || relative%64 != 0 {
		return fmt.Errorf("config extent is invalid")
	}
	configDigest, err := SupervisorPackagedConfigDigestV1(image[relative:end])
	if err != nil || configDigest != row.PackagedConfigDigest {
		return fmt.Errorf("config digest mismatch")
	}
	key := SupervisorFactoryKeyDigestV1(
		row.InitializerLogicalDigest,
		row.EntryLogicalDigest,
		row.StateDescriptorDigest,
		row.MessageDescriptorDigest,
		row.PackagedConfigDigest,
	)
	if key != row.FactoryKeyDigest ||
		SupervisorFactoryDigestV1(row.FactoryID, key) != row.FactoryDigest {
		return fmt.Errorf("factory identity chain is invalid")
	}
	caseDigest := supervisorFactoryCaseDigestV1(
		row.FactoryID,
		row.FactoryDigest,
		row.InitializerLogicalDigest,
		row.StateDescriptorDigest,
		row.CallABIDigest,
	)
	if caseDigest != row.DispatchCaseDigest {
		return fmt.Errorf("factory dispatch-case digest mismatch")
	}
	return nil
}

func validateSupervisorChildSpecV1(child SupervisorChildSpecV1, ordinal uint32) error {
	if child.Ordinal != ordinal || child.ChildIDDigest == ([32]byte{}) ||
		child.FactoryDigest == ([32]byte{}) ||
		child.EntryDigest == ([32]byte{}) || child.StateDescriptorDigest == ([32]byte{}) ||
		child.MessageDescriptorDigest == ([32]byte{}) || child.PackagedConfigDigest == ([32]byte{}) ||
		child.RestartPolicy < uint32(SupervisorRestartPermanentV1) ||
		child.RestartPolicy > uint32(SupervisorRestartTemporaryV1) ||
		child.ShutdownTimeoutMillis != SupervisorShutdownTimeoutMillisV1 ||
		child.Flags&^uint32(
			SupervisorChildFlagHasRegistryNameV1|SupervisorChildFlagIsSupervisorV1,
		) != 0 ||
		child.MaxStateBytes > SupervisorFactoryMaxStateBytesV1 || child.MaxMailboxBytes > 262_144 ||
		child.ReservedZero != ([56]byte{}) {
		return fmt.Errorf("child fixed fields are invalid")
	}
	if child.Flags&SupervisorChildFlagIsSupervisorV1 != 0 {
		if child.FactoryRegistryID != 0 {
			return fmt.Errorf("nested supervisor has a factory registry ID")
		}
	} else if child.FactoryRegistryID < SupervisorFactoryFirstIDV1 ||
		child.FactoryRegistryID > SupervisorFactoryLastIDV1 {
		return fmt.Errorf("ordinary child has an invalid factory registry ID")
	}
	if child.Flags&SupervisorChildFlagHasRegistryNameV1 == 0 {
		if child.RegistryNameLength != 0 || child.RegistryNameBytes != ([64]byte{}) ||
			child.RegistryNameDigest != ([32]byte{}) {
			return fmt.Errorf("absent registry name has nonzero bytes")
		}
		return nil
	}
	if child.RegistryNameLength == 0 || child.RegistryNameLength > 63 {
		return fmt.Errorf("registry name length is invalid")
	}
	for _, value := range child.RegistryNameBytes[child.RegistryNameLength:] {
		if value != 0 {
			return fmt.Errorf("registry name has nonzero padding")
		}
	}
	name := string(child.RegistryNameBytes[:child.RegistryNameLength])
	digest, err := SupervisorRegistryNameDigestV1(name)
	if err != nil || digest != child.RegistryNameDigest {
		return fmt.Errorf("registry name digest is invalid")
	}
	return nil
}

func supervisorFactoryCaseDigestV1(
	id uint32,
	factory [32]byte,
	initializer [32]byte,
	state [32]byte,
	callABI [32]byte,
) [32]byte {
	initPreimage := append([]byte(supervisorInitLeafDomainV1), initializer[:]...)
	initPreimage = append(initPreimage, state[:]...)
	initPreimage = append(initPreimage, callABI[:]...)
	initDigest := sha256.Sum256(initPreimage)
	dropPreimage := append([]byte(supervisorDropLeafDomainV1), state[:]...)
	dropPreimage = append(dropPreimage, callABI[:]...)
	dropDigest := sha256.Sum256(dropPreimage)
	preimage := make([]byte, 0, len(supervisorCaseDomainV1)+4+96)
	preimage = append(preimage, supervisorCaseDomainV1...)
	var rawID [4]byte
	binary.LittleEndian.PutUint32(rawID[:], id)
	preimage = append(preimage, rawID[:]...)
	preimage = append(preimage, factory[:]...)
	preimage = append(preimage, initDigest[:]...)
	preimage = append(preimage, dropDigest[:]...)
	return sha256.Sum256(preimage)
}

func supervisorDispatchTreeBytesV1(
	caseDigests [][32]byte,
	lo int,
	hi int,
) ([]byte, uint32, uint32) {
	if lo == hi {
		return []byte{0}, 0, 0
	}
	mid := lo + (hi-lo)/2
	left, _, leftDepth := supervisorDispatchTreeBytesV1(caseDigests, lo, mid)
	right, _, rightDepth := supervisorDispatchTreeBytesV1(caseDigests, mid+1, hi)
	id := uint32(SupervisorFactoryFirstIDV1 + mid)
	out := make([]byte, 37, 37+len(left)+len(right))
	out[0] = 1
	binary.LittleEndian.PutUint32(out[1:5], id)
	copy(out[5:37], caseDigests[mid][:])
	out = append(out, left...)
	out = append(out, right...)
	if rightDepth > leftDepth {
		leftDepth = rightDepth
	}
	return out, id, leftDepth + 1
}

func supervisorInvocationExtentsDisjointV1(
	value SupervisorFactoryInvocationV1,
	stateBytes uint64,
) bool {
	type extent struct{ start, size uint64 }
	extents := []extent{
		{value.ConfigRDataPtr, value.ConfigBytes},
		{value.OwnedRegionPtr, value.OwnedRegionBytes},
		{value.RootAllocation.PayloadPtr, stateBytes},
	}
	if value.Operation == uint32(SupervisorFactoryOperationInitV1) {
		extents = append(extents, extent{value.ResultPtr, SupervisorFactoryResultBytesV1})
	}
	for index, current := range extents {
		end, ok := checkedAddSupervisorV1(current.start, current.size)
		if !ok || (current.size != 0 && current.start == 0) {
			return false
		}
		for previousIndex := 0; previousIndex < index; previousIndex++ {
			previous := extents[previousIndex]
			previousEnd, previousOK := checkedAddSupervisorV1(previous.start, previous.size)
			if !previousOK || current.size != 0 && previous.size != 0 &&
				current.start < previousEnd && previous.start < end {
				return false
			}
		}
	}
	return true
}

func validSupervisorRegistryNameV1(name string) bool {
	if len(name) == 0 || len(name) > 63 || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	separator := false
	for index := 1; index < len(name); index++ {
		value := name[index]
		if value >= 'a' && value <= 'z' || value >= '0' && value <= '9' {
			separator = false
			continue
		}
		if value != '.' && value != '_' && value != '-' || separator {
			return false
		}
		separator = true
	}
	return !separator
}

func supervisorFactoryDefinitionEqualV1(
	left SupervisorFactoryDefinitionV1,
	right SupervisorFactoryDefinitionV1,
) bool {
	return left.InitializerLogicalDigest == right.InitializerLogicalDigest &&
		left.EntryLogicalDigest == right.EntryLogicalDigest &&
		left.StateDescriptorDigest == right.StateDescriptorDigest &&
		left.MessageDescriptorDigest == right.MessageDescriptorDigest &&
		bytes.Equal(left.Config, right.Config) && left.StateAlign == right.StateAlign &&
		left.StateBytes == right.StateBytes && left.StateMaxBytes == right.StateMaxBytes &&
		left.StateDescriptorRDataOffset == right.StateDescriptorRDataOffset
}

func encodeSupervisorRegistryHeaderV1(value SupervisorFactoryRegistryHeaderV1, out []byte) {
	for index := range out {
		out[index] = 0
	}
	binary.LittleEndian.PutUint32(out[0:4], value.ABIVersion)
	binary.LittleEndian.PutUint32(out[4:8], value.HeaderBytes)
	binary.LittleEndian.PutUint32(out[8:12], value.RowBytes)
	binary.LittleEndian.PutUint32(out[12:16], value.RowCount)
	binary.LittleEndian.PutUint64(out[16:24], value.RowsRDataOffset)
	binary.LittleEndian.PutUint64(out[24:32], value.RowsBytes)
	binary.LittleEndian.PutUint64(out[32:40], value.ConfigRegionOffset)
	binary.LittleEndian.PutUint64(out[40:48], value.ConfigRegionBytes)
	copy(out[48:80], value.RegistryDigest[:])
	copy(out[80:112], value.DispatchLogicalDigest[:])
	copy(out[112:144], value.CallABIDigest[:])
	copy(out[144:176], value.ObjectFormatDigest[:])
	copy(out[176:192], value.ReservedZero[:])
}

func decodeSupervisorRegistryHeaderV1(raw []byte) SupervisorFactoryRegistryHeaderV1 {
	value := SupervisorFactoryRegistryHeaderV1{
		ABIVersion:         binary.LittleEndian.Uint32(raw[0:4]),
		HeaderBytes:        binary.LittleEndian.Uint32(raw[4:8]),
		RowBytes:           binary.LittleEndian.Uint32(raw[8:12]),
		RowCount:           binary.LittleEndian.Uint32(raw[12:16]),
		RowsRDataOffset:    binary.LittleEndian.Uint64(raw[16:24]),
		RowsBytes:          binary.LittleEndian.Uint64(raw[24:32]),
		ConfigRegionOffset: binary.LittleEndian.Uint64(raw[32:40]),
		ConfigRegionBytes:  binary.LittleEndian.Uint64(raw[40:48]),
	}
	copy(value.RegistryDigest[:], raw[48:80])
	copy(value.DispatchLogicalDigest[:], raw[80:112])
	copy(value.CallABIDigest[:], raw[112:144])
	copy(value.ObjectFormatDigest[:], raw[144:176])
	copy(value.ReservedZero[:], raw[176:192])
	return value
}

func encodeSupervisorRegistryRowV1(value SupervisorFactoryRegistryRowV1, out []byte) {
	for index := range out {
		out[index] = 0
	}
	binary.LittleEndian.PutUint32(out[0:4], value.FactoryID)
	binary.LittleEndian.PutUint32(out[4:8], value.Flags)
	binary.LittleEndian.PutUint64(out[8:16], value.ConfigRDataOffset)
	binary.LittleEndian.PutUint32(out[16:20], value.ConfigBytes)
	binary.LittleEndian.PutUint32(out[20:24], value.StateAlign)
	binary.LittleEndian.PutUint64(out[24:32], value.StateBytes)
	binary.LittleEndian.PutUint64(out[32:40], value.StateMaxBytes)
	binary.LittleEndian.PutUint64(out[40:48], value.StateDescriptorRDataOffset)
	binary.LittleEndian.PutUint64(out[48:56], value.ResultMinBytes)
	binary.LittleEndian.PutUint64(out[56:64], value.ReservedZeroU64)
	for index, digest := range [][32]byte{
		value.InitializerLogicalDigest, value.EntryLogicalDigest,
		value.StateDescriptorDigest, value.MessageDescriptorDigest,
		value.PackagedConfigDigest, value.FactoryDigest,
		value.DispatchCaseDigest, value.CallABIDigest, value.FactoryKeyDigest,
	} {
		copy(out[64+index*32:96+index*32], digest[:])
	}
	copy(out[352:384], value.ReservedZero[:])
}

func decodeSupervisorRegistryRowV1(raw []byte) SupervisorFactoryRegistryRowV1 {
	value := SupervisorFactoryRegistryRowV1{
		FactoryID:                  binary.LittleEndian.Uint32(raw[0:4]),
		Flags:                      binary.LittleEndian.Uint32(raw[4:8]),
		ConfigRDataOffset:          binary.LittleEndian.Uint64(raw[8:16]),
		ConfigBytes:                binary.LittleEndian.Uint32(raw[16:20]),
		StateAlign:                 binary.LittleEndian.Uint32(raw[20:24]),
		StateBytes:                 binary.LittleEndian.Uint64(raw[24:32]),
		StateMaxBytes:              binary.LittleEndian.Uint64(raw[32:40]),
		StateDescriptorRDataOffset: binary.LittleEndian.Uint64(raw[40:48]),
		ResultMinBytes:             binary.LittleEndian.Uint64(raw[48:56]),
		ReservedZeroU64:            binary.LittleEndian.Uint64(raw[56:64]),
	}
	digests := []*[32]byte{
		&value.InitializerLogicalDigest, &value.EntryLogicalDigest,
		&value.StateDescriptorDigest, &value.MessageDescriptorDigest,
		&value.PackagedConfigDigest, &value.FactoryDigest,
		&value.DispatchCaseDigest, &value.CallABIDigest, &value.FactoryKeyDigest,
	}
	for index, digest := range digests {
		copy(digest[:], raw[64+index*32:96+index*32])
	}
	copy(value.ReservedZero[:], raw[352:384])
	return value
}

func encodeSupervisorInvocationV1(value SupervisorFactoryInvocationV1) []byte {
	out := make([]byte, SupervisorFactoryInvocationBytesV1)
	binary.LittleEndian.PutUint32(out[0:4], value.ABIVersion)
	binary.LittleEndian.PutUint32(out[4:8], value.StructBytes)
	binary.LittleEndian.PutUint32(out[8:12], value.Operation)
	binary.LittleEndian.PutUint32(out[12:16], value.ReservedZeroU32)
	binary.LittleEndian.PutUint32(out[16:20], value.FactoryRegistryID)
	binary.LittleEndian.PutUint32(out[20:24], value.StateAlign)
	binary.LittleEndian.PutUint64(out[24:32], value.CallSequence)
	encodeSupervisorActorRefV1(out[32:48], value.SupervisorRef)
	encodeSupervisorActorRefV1(out[48:64], value.ProvisionalChildRef)
	binary.LittleEndian.PutUint64(out[64:72], value.ChildBinding.DomainHandle)
	binary.LittleEndian.PutUint64(out[72:80], value.ChildBinding.AllocatorAuthority)
	for index, number := range []uint64{
		value.ConfigRDataPtr, value.ConfigBytes, value.ResultPtr, value.ResultCapacity,
		value.OwnedRegionPtr, value.OwnedRegionBytes,
		value.RootAllocation.PayloadPtr, value.RootAllocation.Token,
		value.RootAllocation.UsableBytes, value.RootAllocation.DomainHandle,
		value.RootAllocation.AllocatorAuthority,
	} {
		binary.LittleEndian.PutUint64(out[80+index*8:88+index*8], number)
	}
	for index, digest := range [][32]byte{
		value.ExpectedFactoryDigest, value.ExpectedConfigDigest,
		value.ExpectedStateDescriptorDigest, value.ExpectedCallABIDigest,
		value.InvocationDigest,
	} {
		copy(out[168+index*32:200+index*32], digest[:])
	}
	copy(out[328:384], value.ReservedZero[:])
	return out
}

func encodeSupervisorResultV1(value SupervisorFactoryResultV1) []byte {
	out := make([]byte, SupervisorFactoryResultBytesV1)
	for index, number := range []uint32{
		value.ABIVersion, value.StructBytes, value.Outcome, value.Detail,
		value.FactoryRegistryID, value.StateAlign,
	} {
		binary.LittleEndian.PutUint32(out[index*4:index*4+4], number)
	}
	binary.LittleEndian.PutUint64(out[24:32], value.CallSequence)
	binary.LittleEndian.PutUint64(out[32:40], value.StateBytes)
	for index, number := range []uint64{
		value.RootAllocation.PayloadPtr, value.RootAllocation.Token,
		value.RootAllocation.UsableBytes, value.RootAllocation.DomainHandle,
		value.RootAllocation.AllocatorAuthority,
	} {
		binary.LittleEndian.PutUint64(out[40+index*8:48+index*8], number)
	}
	copy(out[80:96], value.ReservedZero[:])
	for index, digest := range [][32]byte{
		value.FactoryDigest, value.ConfigDigest, value.StateDescriptorDigest,
		value.CallABIDigest, value.ResultDigest,
	} {
		copy(out[96+index*32:128+index*32], digest[:])
	}
	return out
}

func encodeSupervisorChildSpecV1(value SupervisorChildSpecV1) []byte {
	out := make([]byte, SupervisorChildSpecBytesV1)
	for index, digest := range [][32]byte{
		value.ChildIDDigest, value.FactoryDigest, value.EntryDigest,
		value.StateDescriptorDigest, value.MessageDescriptorDigest,
		value.PackagedConfigDigest, value.RegistryNameDigest,
	} {
		copy(out[index*32:(index+1)*32], digest[:])
	}
	for index, number := range []uint32{
		value.Ordinal, value.RestartPolicy, value.ShutdownTimeoutMillis, value.Flags,
	} {
		binary.LittleEndian.PutUint32(out[224+index*4:228+index*4], number)
	}
	binary.LittleEndian.PutUint64(out[240:248], value.MaxStateBytes)
	binary.LittleEndian.PutUint64(out[248:256], value.MaxMailboxBytes)
	binary.LittleEndian.PutUint32(out[256:260], value.RegistryNameLength)
	binary.LittleEndian.PutUint32(out[260:264], value.FactoryRegistryID)
	copy(out[264:328], value.RegistryNameBytes[:])
	copy(out[328:384], value.ReservedZero[:])
	return out
}

func encodeSupervisorActorRefV1(out []byte, value ActorRefV1) {
	binary.LittleEndian.PutUint32(out[0:4], value.ActorSlot)
	binary.LittleEndian.PutUint32(out[4:8], value.RouteIndex)
	binary.LittleEndian.PutUint64(out[8:16], value.Generation)
}

func supervisorDigestDomainV1(domain string, raw []byte) [32]byte {
	preimage := make([]byte, 0, len(domain)+len(raw))
	preimage = append(preimage, domain...)
	preimage = append(preimage, raw...)
	return sha256.Sum256(preimage)
}

func mustSupervisorDigestV1(value string) [32]byte {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		panic("runtimeabi: invalid supervisor digest " + value)
	}
	var digest [32]byte
	copy(digest[:], raw)
	return digest
}

func checkedAddSupervisorV1(left, right uint64) (uint64, bool) {
	if right > math.MaxUint64-left {
		return 0, false
	}
	return left + right, true
}

func checkedMulSupervisorV1(left, right uint64) (uint64, bool) {
	if left != 0 && right > math.MaxUint64/left {
		return 0, false
	}
	return left * right, true
}

func alignSupervisorV1(value, alignment uint64) uint64 {
	return (value + alignment - 1) &^ (alignment - 1)
}

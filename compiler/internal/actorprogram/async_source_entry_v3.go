package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/format/tobj"
)

const AsyncSourceEntrySchemaV3 = "tetra.actor-program.async-source-entry.v3"

// AsyncSourceOperationInputV3 binds one P1 suspension to one replayed P2
// object. It is metadata for an unselected source leaf. It grants no link or
// execution authority.
type AsyncSourceOperationInputV3 struct {
	OperationID         string
	ResumeEdgeID        string
	CancelEdgeID        string
	DestroyEdgeID       string
	FrameContractDigest [32]byte
	FrameObjectDigest   [32]byte
}

// AsyncSourceEntryInputV3 is the complete address-independent input for one
// scalar async Task P61 row.
type AsyncSourceEntryInputV3 struct {
	Schema                     string
	FunctionID                 string
	SourceContractDigest       DigestV1
	LogicalCallABIDigest       DigestV1
	PhysicalCallABIDigest      DigestV1
	SourceCertificateDigest    DigestV1
	LifecycleCertificateDigest DigestV1
	ParamValueSlots            uint32
	ResultValueSlots           uint32
	Operations                 []AsyncSourceOperationInputV3
}

// AsyncSourceOperationV3 gives the only symbol names that the P3 leaf can use
// for one P2 emission. Names are derived from all operation facts.
type AsyncSourceOperationV3 struct {
	OperationID   string
	SuspendSymbol string
	ResumeSymbol  string
	FailSymbol    string
	CancelSymbol  string
	DestroySymbol string
	Digest        [32]byte
}

// AsyncSourceEntryV3 retains one exact Task P61 row and the operation symbol
// inventory used by the native leaf. The fields are private so callers cannot
// replace a row after construction.
type AsyncSourceEntryV3 struct {
	spec       AsyncSourceEntryInputV3
	input      ProgramInputV1
	registry   []byte
	operations []AsyncSourceOperationV3
	digest     [32]byte
}

func BuildAsyncSourceEntryV3(
	input AsyncSourceEntryInputV3,
) (AsyncSourceEntryV3, error) {
	input.Operations = append([]AsyncSourceOperationInputV3(nil), input.Operations...)
	if err := validateAsyncSourceEntryInputV3(input); err != nil {
		return AsyncSourceEntryV3{}, err
	}
	operations, err := asyncSourceOperationsV3(input.Operations)
	if err != nil {
		return AsyncSourceEntryV3{}, err
	}
	stateWire, err := json.Marshal(struct {
		Schema     string
		Function   string
		Source     DigestV1
		Logical    DigestV1
		Physical   DigestV1
		Admission  DigestV1
		Lifecycle  DigestV1
		Operations []AsyncSourceOperationInputV3
	}{
		input.Schema,
		input.FunctionID,
		input.SourceContractDigest,
		input.LogicalCallABIDigest,
		input.PhysicalCallABIDigest,
		input.SourceCertificateDigest,
		input.LifecycleCertificateDigest,
		input.Operations,
	})
	if err != nil {
		return AsyncSourceEntryV3{}, fmt.Errorf("async source entry v3: encode state: %w", err)
	}
	state := sha256.Sum256(append(
		[]byte("tetra.async-source.frame-state.v3\x00"), stateWire...,
	))
	noError := sha256.Sum256([]byte(
		"tetra.async-source.no-error.v3\x00scalar-int;terminal-status-separate",
	))
	result := sha256.Sum256([]byte(
		"tetra.async-source.scalar-result.v3\x00type=Int;slots=1;ownership=plain",
	))
	transfer := sha256.Sum256([]byte(
		"tetra.async-source.scalar-transfer.v3\x00value=u64;births=0;releases=0",
	))
	profile, err := tobj.NewObjectRequirementProfileV1(
		TargetObjectV1,
		tobj.ObjectRequirementActorEntryABIV1|
			tobj.ObjectRequirementKernelMemrtV1|
			tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return AsyncSourceEntryV3{}, err
	}
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return AsyncSourceEntryV3{}, err
	}
	shape := make([]byte, CallShapeRowBytesV1)
	binary.LittleEndian.PutUint16(shape[0:2], CallShapeRowVersionV1)
	binary.LittleEndian.PutUint16(shape[2:4], CallShapeRowBytesV1)
	binary.LittleEndian.PutUint16(shape[4:6], SpawnOperationTaskV1)
	binary.LittleEndian.PutUint16(shape[6:8], uint16(EntryKindTaskV1))
	binary.LittleEndian.PutUint32(shape[8:12], input.ParamValueSlots*8)
	binary.LittleEndian.PutUint32(shape[16:20], 48)
	shape[22] = 8
	binary.LittleEndian.PutUint32(shape[24:28], CallShapeFlagsTaskSpawnV1)
	copy(shape[32:64], input.SourceContractDigest[:])
	inputLayout := asyncSourceInputLayoutDigestV3(input)
	copy(shape[64:96], inputLayout[:])
	copy(shape[128:160], result[:])
	copy(shape[192:224], authority.ActorEntryABIDigest[:])
	shapeDigest := sha256.Sum256(append(
		[]byte(CallShapeDigestDomainV1), shape[:224]...,
	))
	copy(shape[224:256], shapeDigest[:])
	definition := EntryDefinitionV1{
		Target: TargetObjectV1,
		Kind:   EntryKindTaskV1,
		EntrySymbol: tobj.Symbol{
			Name:              input.FunctionID,
			HasContractDigest: true,
			ContractDigest:    input.SourceContractDigest,
		},
		StateOrPayloadDescriptorDigest: state,
		MessageOrErrorDescriptorDigest: noError,
		TaskResultDescriptorDigest:     result,
		TaskResultTransferPlanDigest:   transfer,
		CallShapeBytes:                 shape,
		ObjectRequirements:             profile,
	}
	programInput, err := BuildSourceEntryDeclarationV3(
		definition,
		input.SourceContractDigest,
	)
	if err != nil {
		return AsyncSourceEntryV3{}, err
	}
	registry, err := GenerateActorTaskProgramRegistryV1([]ProgramInputV1{programInput})
	if err != nil {
		return AsyncSourceEntryV3{}, err
	}
	if registry.Header.RowCount != 1 || registry.Header.ActorRowCount != 0 ||
		registry.Header.TaskRowCount != 1 || len(registry.Rows) != 1 ||
		registry.Rows[0].EntryID != FirstEntryIDV1 ||
		registry.Rows[0].Kind != EntryKindTaskV1 {
		return AsyncSourceEntryV3{}, fmt.Errorf(
			"async source entry v3: exact single Task P61 row is absent",
		)
	}
	resultEntry := AsyncSourceEntryV3{
		spec:       input,
		input:      cloneProgramInputV1(programInput),
		registry:   registry.Bytes(),
		operations: operations,
	}
	resultEntry.digest, err = asyncSourceEntryDigestV3(resultEntry)
	if err != nil {
		return AsyncSourceEntryV3{}, err
	}
	return resultEntry, nil
}

func ValidateAsyncSourceEntryV3(entry AsyncSourceEntryV3) error {
	want, err := BuildAsyncSourceEntryV3(entry.spec)
	if err != nil {
		return err
	}
	if entry.digest == ([32]byte{}) || entry.digest != want.digest ||
		!bytes.Equal(entry.registry, want.registry) ||
		!reflect.DeepEqual(entry.input, want.input) ||
		!reflect.DeepEqual(entry.operations, want.operations) {
		return fmt.Errorf("async source entry v3: retained P61 construction differs")
	}
	return nil
}

func (entry AsyncSourceEntryV3) ProgramInputV3() ProgramInputV1 {
	return cloneProgramInputV1(entry.input)
}

func (entry AsyncSourceEntryV3) RegistryBytesV3() []byte {
	return append([]byte(nil), entry.registry...)
}

func (entry AsyncSourceEntryV3) RowBytesV3() []byte {
	if len(entry.registry) != HeaderBytesV1+RowBytesV1 {
		return nil
	}
	return append([]byte(nil), entry.registry[HeaderBytesV1:]...)
}

func (entry AsyncSourceEntryV3) EntrySymbolV3() tobj.Symbol {
	return entry.input.EntrySymbol
}

func (entry AsyncSourceEntryV3) OperationsV3() []AsyncSourceOperationV3 {
	return append([]AsyncSourceOperationV3(nil), entry.operations...)
}

func (entry AsyncSourceEntryV3) DigestV3() [32]byte {
	return entry.digest
}

func validateAsyncSourceEntryInputV3(input AsyncSourceEntryInputV3) error {
	if input.Schema != AsyncSourceEntrySchemaV3 {
		return fmt.Errorf("async source entry v3: schema %q is invalid", input.Schema)
	}
	if strings.TrimSpace(input.FunctionID) == "" ||
		strings.ContainsRune(input.FunctionID, '\x00') || len(input.FunctionID) > 1024 {
		return fmt.Errorf("async source entry v3: function identity is invalid")
	}
	for name, digest := range map[string]DigestV1{
		"source contract":       input.SourceContractDigest,
		"logical CallABI":       input.LogicalCallABIDigest,
		"physical CallABI":      input.PhysicalCallABIDigest,
		"source certificate":    input.SourceCertificateDigest,
		"lifecycle certificate": input.LifecycleCertificateDigest,
	} {
		if zeroDigestV1(digest) {
			return fmt.Errorf("async source entry v3: %s digest is absent", name)
		}
	}
	if input.ParamValueSlots > MaxInputValueBytesV1/8 ||
		input.ResultValueSlots != 1 {
		return fmt.Errorf("async source entry v3: scalar CallABI shape is invalid")
	}
	if len(input.Operations) == 0 || len(input.Operations) > MaxRowsV1 {
		return fmt.Errorf("async source entry v3: suspension set is absent or too large")
	}
	seen := make(map[string]bool, len(input.Operations)*4)
	for index, operation := range input.Operations {
		for label, value := range map[string]string{
			"operation": operation.OperationID,
			"resume":    operation.ResumeEdgeID,
			"cancel":    operation.CancelEdgeID,
			"destroy":   operation.DestroyEdgeID,
		} {
			if strings.TrimSpace(value) == "" || strings.ContainsRune(value, '\x00') ||
				seen[label+"\x00"+value] {
				return fmt.Errorf(
					"async source entry v3: operation %d %s identity is invalid",
					index,
					label,
				)
			}
			seen[label+"\x00"+value] = true
		}
		if operation.FrameContractDigest == ([32]byte{}) ||
			operation.FrameObjectDigest == ([32]byte{}) {
			return fmt.Errorf(
				"async source entry v3: operation %d P2 identity is absent",
				index,
			)
		}
	}
	return nil
}

func asyncSourceOperationsV3(
	inputs []AsyncSourceOperationInputV3,
) ([]AsyncSourceOperationV3, error) {
	result := make([]AsyncSourceOperationV3, len(inputs))
	seen := make(map[string]bool, len(inputs)*5)
	for index, input := range inputs {
		raw, err := json.Marshal(input)
		if err != nil {
			return nil, err
		}
		digest := sha256.Sum256(append(
			[]byte("tetra.async-source.operation.v3\x00"), raw...,
		))
		suffix := hex.EncodeToString(digest[:])
		operation := AsyncSourceOperationV3{
			OperationID:   input.OperationID,
			SuspendSymbol: "__tetra_async_source_suspend_v3_o" + suffix,
			ResumeSymbol:  "__tetra_async_source_resume_v3_o" + suffix,
			FailSymbol:    "__tetra_async_source_fail_v3_o" + suffix,
			CancelSymbol:  "__tetra_async_source_cancel_v3_o" + suffix,
			DestroySymbol: "__tetra_async_source_destroy_v3_o" + suffix,
			Digest:        digest,
		}
		for _, name := range []string{
			operation.SuspendSymbol,
			operation.ResumeSymbol,
			operation.FailSymbol,
			operation.CancelSymbol,
			operation.DestroySymbol,
		} {
			if seen[name] {
				return nil, fmt.Errorf("async source entry v3: operation symbol collision")
			}
			seen[name] = true
		}
		result[index] = operation
	}
	return result, nil
}

func asyncSourceInputLayoutDigestV3(input AsyncSourceEntryInputV3) [32]byte {
	var slots [8]byte
	binary.LittleEndian.PutUint32(slots[0:4], input.ParamValueSlots)
	binary.LittleEndian.PutUint32(slots[4:8], input.ResultValueSlots)
	raw := make([]byte, 0, 8+64)
	raw = append(raw, slots[:]...)
	raw = append(raw, input.LogicalCallABIDigest[:]...)
	raw = append(raw, input.PhysicalCallABIDigest[:]...)
	return sha256.Sum256(append(
		[]byte("tetra.async-source.call-layout.v3\x00"), raw...,
	))
}

func asyncSourceEntryDigestV3(entry AsyncSourceEntryV3) ([32]byte, error) {
	wire, err := json.Marshal(struct {
		Spec       AsyncSourceEntryInputV3
		Registry   []byte
		Operations []AsyncSourceOperationV3
	}{entry.spec, entry.registry, entry.operations})
	if err != nil {
		return [32]byte{}, fmt.Errorf("async source entry v3: seal: %w", err)
	}
	return sha256.Sum256(append(
		[]byte("tetra.async-source.entry-seal.v3\x00"), wire...,
	)), nil
}

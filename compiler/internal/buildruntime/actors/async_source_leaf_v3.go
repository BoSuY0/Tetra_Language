package actors

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/internal/strictjson"
)

const (
	asyncSourceLeafModuleV3   = "__tetra_async_source_leaf_v3"
	asyncSourceLeafCompilerV3 = "tetra-async-source-leaf-v3"
)

// AsyncSourceLeafV3 owns the replay bytes for one P1 certificate and all of
// its P2 frame objects. The P61 entry is a closed INVALID_STATE gate until the
// final linker consumes the required native authority. No selector uses it.
type AsyncSourceLeafV3 struct {
	certificate plir.AsyncNativeLifecycleCertificateV3
	entry       actorprogram.AsyncSourceEntryV3
	contracts   []runtimeabi.AsyncFrameNativeContractV3
	p2Wires     [][]byte
	wire        []byte
	relocations []tobj.Reloc
	manifest    [32]byte
}

func BuildAsyncSourceLeafV3(
	certificate plir.AsyncNativeLifecycleCertificateV3,
) (*AsyncSourceLeafV3, error) {
	certificate, certificateWire, err := cloneAsyncSourceCertificateV3(certificate)
	if err != nil {
		return nil, err
	}
	if err := validateAsyncSourceScalarCertificateV3(certificate); err != nil {
		return nil, err
	}
	operations := make([]actorprogram.AsyncSourceOperationInputV3, 0,
		len(certificate.Suspensions))
	contracts := make([]runtimeabi.AsyncFrameNativeContractV3, 0,
		len(certificate.Suspensions))
	p2Objects := make([]*tobj.Object, 0, len(certificate.Suspensions))
	p2Wires := make([][]byte, 0, len(certificate.Suspensions))
	for index, suspension := range certificate.Suspensions {
		contract, err := execkernel.BuildAsyncFrameNativeContractFromP1V3(
			certificate,
			index,
		)
		if err != nil {
			return nil, err
		}
		object, err := execkernel.BuildAsyncFrameNativeObjectV3(contract)
		if err != nil {
			return nil, err
		}
		if err := execkernel.ValidateAsyncFrameNativeObjectV3(contract, object); err != nil {
			return nil, err
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			return nil, err
		}
		operations = append(operations, actorprogram.AsyncSourceOperationInputV3{
			OperationID:         suspension.OperationID,
			ResumeEdgeID:        suspension.ResumeEdgeID,
			CancelEdgeID:        suspension.CancelEdgeID,
			DestroyEdgeID:       suspension.DestroyEdgeID,
			FrameContractDigest: contract.DigestV3(),
			FrameObjectDigest:   sha256.Sum256(wire),
		})
		contracts = append(contracts, contract)
		p2Objects = append(p2Objects, object)
		p2Wires = append(p2Wires, bytes.Clone(wire))
	}
	sourceContract, err := asyncSourceDigestTextV3(
		certificate.CallerCallABI.FunctionContract,
		"sha256:",
	)
	if err != nil {
		return nil, err
	}
	logical, err := asyncSourceDigestTextV3(
		certificate.CallerCallABI.LogicalDigest,
		"sha256:",
	)
	if err != nil {
		return nil, err
	}
	physical, err := asyncSourceDigestTextV3(
		certificate.CallerCallABI.Physical.PhysicalDigest,
		"sha256:",
	)
	if err != nil {
		return nil, err
	}
	sourceCertificate, err := asyncSourceDigestTextV3(
		certificate.SourceCertificateDigest,
		"async-admission:sha256:",
	)
	if err != nil {
		return nil, err
	}
	lifecycle := contracts[0].ProofV3().LifecycleCertificateDigest
	entry, err := actorprogram.BuildAsyncSourceEntryV3(
		actorprogram.AsyncSourceEntryInputV3{
			Schema:                     actorprogram.AsyncSourceEntrySchemaV3,
			FunctionID:                 certificate.FunctionID,
			SourceContractDigest:       sourceContract,
			LogicalCallABIDigest:       logical,
			PhysicalCallABIDigest:      physical,
			SourceCertificateDigest:    sourceCertificate,
			LifecycleCertificateDigest: lifecycle,
			ParamValueSlots: uint32(
				certificate.CallerCallABI.Physical.ParamValueSlots,
			),
			ResultValueSlots: uint32(
				certificate.CallerCallABI.Physical.ResultValueSlots,
			),
			Operations: operations,
		},
	)
	if err != nil {
		return nil, err
	}
	object, relocations, replay, err := emitAsyncSourceLeafV3(
		entry,
		certificateWire,
		p2Objects,
		p2Wires,
	)
	if err != nil {
		return nil, err
	}
	manifestWire, err := json.Marshal(struct {
		Entry       [32]byte
		Certificate [32]byte
		Replay      [32]byte
		Code        [32]byte
		Symbols     []tobj.Symbol
		Relocations []tobj.Reloc
	}{
		entry.DigestV3(),
		sha256.Sum256(certificateWire),
		sha256.Sum256(replay),
		sha256.Sum256(object.Code),
		object.Symbols,
		object.Relocs,
	})
	if err != nil {
		return nil, fmt.Errorf("async source leaf v3: encode manifest: %w", err)
	}
	manifest := sha256.Sum256(manifestWire)
	object.RData = append(object.RData, manifest[:]...)
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return nil, fmt.Errorf("async source leaf v3: object: %w", err)
	}
	return &AsyncSourceLeafV3{
		certificate: certificate,
		entry:       entry,
		contracts:   append([]runtimeabi.AsyncFrameNativeContractV3(nil), contracts...),
		p2Wires:     cloneAsyncSourceWiresV3(p2Wires),
		wire:        wire,
		relocations: append([]tobj.Reloc(nil), relocations...),
		manifest:    manifest,
	}, nil
}

func (leaf *AsyncSourceLeafV3) VerifyReplayV3(
	certificate plir.AsyncNativeLifecycleCertificateV3,
) error {
	if leaf == nil {
		return fmt.Errorf("async source leaf v3: artifact is absent")
	}
	want, err := BuildAsyncSourceLeafV3(certificate)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(leaf, want) {
		return fmt.Errorf("async source leaf v3: P1, P2, or complete emission changed")
	}
	return nil
}

func (leaf *AsyncSourceLeafV3) ObjectV3() (*tobj.Object, error) {
	if leaf == nil {
		return nil, fmt.Errorf("async source leaf v3: artifact is absent")
	}
	return tobj.ParseObject(bytes.Clone(leaf.wire))
}

func (leaf *AsyncSourceLeafV3) EntryV3() actorprogram.AsyncSourceEntryV3 {
	if leaf == nil {
		return actorprogram.AsyncSourceEntryV3{}
	}
	return leaf.entry
}

func (leaf *AsyncSourceLeafV3) RelocationsV3() []tobj.Reloc {
	if leaf == nil {
		return nil
	}
	return append([]tobj.Reloc(nil), leaf.relocations...)
}

func (leaf *AsyncSourceLeafV3) ManifestDigestV3() [32]byte {
	if leaf == nil {
		return [32]byte{}
	}
	return leaf.manifest
}

func (leaf *AsyncSourceLeafV3) P2ObjectDigestsV3() [][32]byte {
	if leaf == nil {
		return nil
	}
	result := make([][32]byte, len(leaf.p2Wires))
	for index := range leaf.p2Wires {
		result[index] = sha256.Sum256(leaf.p2Wires[index])
	}
	return result
}

func validateAsyncSourceScalarCertificateV3(
	certificate plir.AsyncNativeLifecycleCertificateV3,
) error {
	physical := certificate.CallerCallABI.Physical
	if certificate.Schema != plir.AsyncNativeLifecycleSchemaV3 ||
		strings.TrimSpace(certificate.FunctionID) == "" ||
		len(certificate.Suspensions) == 0 || physical.Throws ||
		physical.ResultValueSlots != runtimeabi.AsyncFrameResultValueSlotsV3 ||
		physical.ErrorValueSlots != 0 ||
		physical.InoutValueSlots != 0 || len(physical.RawPointerBounds) != 0 ||
		len(physical.ParamTokenSlots) != 0 || physical.ParamValueSlots < 0 {
		return fmt.Errorf("async source leaf v3: P1 scalar certificate is incomplete")
	}
	for index, suspension := range certificate.Suspensions {
		awaited := suspension.AwaitedCallABI.Physical
		if awaited.Throws ||
			awaited.ResultValueSlots != runtimeabi.AsyncFrameResultValueSlotsV3 ||
			awaited.ErrorValueSlots != 0 || awaited.InoutValueSlots != 0 ||
			len(awaited.RawPointerBounds) != 0 || len(awaited.ParamTokenSlots) != 0 ||
			len(suspension.LiveOwnedFrameFacts) != 0 {
			return fmt.Errorf(
				"async source leaf v3: suspension %d needs a later carrier package",
				index,
			)
		}
	}
	return nil
}

func emitAsyncSourceLeafV3(
	entry actorprogram.AsyncSourceEntryV3,
	certificateWire []byte,
	p2Objects []*tobj.Object,
	p2Wires [][]byte,
) (*tobj.Object, []tobj.Reloc, []byte, error) {
	if err := actorprogram.ValidateAsyncSourceEntryV3(entry); err != nil {
		return nil, nil, nil, err
	}
	operations := entry.OperationsV3()
	if len(operations) != len(p2Objects) || len(p2Objects) != len(p2Wires) {
		return nil, nil, nil, fmt.Errorf("async source leaf v3: P2 replay set changed")
	}
	programInput := entry.ProgramInputV3()
	code := []byte{
		0xb8,
		byte(runtimeabi.AsyncFrameNativeInvalidStateV3), 0x00, 0x00, 0x00,
		0xc3,
	}
	for len(code)%16 != 0 {
		code = append(code, 0x90)
	}
	symbols := []tobj.Symbol{programInput.EntrySymbol}
	relocations := make([]tobj.Reloc, 0)
	for index, object := range p2Objects {
		if object == nil {
			return nil, nil, nil, fmt.Errorf(
				"async source leaf v3: P2 object %d is absent",
				index,
			)
		}
		for len(code)%16 != 0 {
			code = append(code, 0x90)
		}
		base := len(code)
		code = append(code, object.Code...)
		operation := operations[index]
		renames := map[string]string{
			runtimeabi.AsyncFrameNativeSuspendV3Symbol: operation.SuspendSymbol,
			runtimeabi.AsyncFrameNativeResumeV3Symbol:  operation.ResumeSymbol,
			runtimeabi.AsyncFrameNativeFailV3Symbol:    operation.FailSymbol,
			runtimeabi.AsyncFrameNativeCancelV3Symbol:  operation.CancelSymbol,
			runtimeabi.AsyncFrameNativeDestroyV3Symbol: operation.DestroySymbol,
		}
		seen := make(map[string]bool, len(renames))
		for _, symbol := range object.Symbols {
			name, ok := renames[symbol.Name]
			if !ok || symbol.Section != tobj.SymbolSectionCodeV1 || seen[symbol.Name] {
				return nil, nil, nil, fmt.Errorf(
					"async source leaf v3: P2 symbol inventory changed",
				)
			}
			// The resumed leaf returns the awaited Int that P2 committed to
			// the frame result cell, so the resume shape is pinned here.
			if symbol.Name == runtimeabi.AsyncFrameNativeResumeV3Symbol &&
				(symbol.ParamSlots != runtimeabi.AsyncFrameNativeResumeParamsV3 ||
					symbol.ReturnSlots != runtimeabi.AsyncFrameNativeResumeReturnsV3) {
				return nil, nil, nil, fmt.Errorf(
					"async source leaf v3: P2 resume does not return the awaited Int",
				)
			}
			seen[symbol.Name] = true
			symbol.Name = name
			symbol.Offset += uint32(base)
			symbols = append(symbols, symbol)
		}
		if len(seen) != len(renames) {
			return nil, nil, nil, fmt.Errorf(
				"async source leaf v3: P2 operation Code is incomplete",
			)
		}
		for _, relocation := range object.Relocs {
			if relocation.Kind != tobj.RelocCallRel32 || relocation.At > ^uint32(0)-uint32(base) {
				return nil, nil, nil, fmt.Errorf(
					"async source leaf v3: P2 relocation inventory changed",
				)
			}
			relocation.At += uint32(base)
			relocations = append(relocations, relocation)
		}
	}
	replay := make([]byte, 0, len(certificateWire)+len(p2Wires)*256)
	replay = append(replay, []byte{'T', 'A', 'S', 'L', 'V', '3', 0, 0}...)
	replay = appendAsyncSourceU32V3(replay, 3)
	replay = appendAsyncSourceU32V3(replay, uint32(len(p2Wires)))
	entryDigest := entry.DigestV3()
	replay = append(replay, entryDigest[:]...)
	replay = appendAsyncSourceBytesV3(replay, certificateWire)
	for _, wire := range p2Wires {
		replay = appendAsyncSourceBytesV3(replay, wire)
	}
	registry := entry.RegistryBytesV3()
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             asyncSourceLeafModuleV3,
		CompilerVersion:    asyncSourceLeafCompilerV3,
		RequirementProfile: &programInput.ObjectRequirements,
		Code:               code,
		RData:              append(registry, replay...),
		RDataAlign:         actorprogram.RegistryAlignmentBytesV1,
		Symbols:            symbols,
		Relocs:             relocations,
	}
	return object, relocations, replay, nil
}

func cloneAsyncSourceCertificateV3(
	certificate plir.AsyncNativeLifecycleCertificateV3,
) (plir.AsyncNativeLifecycleCertificateV3, []byte, error) {
	wire, err := json.Marshal(certificate)
	if err != nil {
		return plir.AsyncNativeLifecycleCertificateV3{}, nil, fmt.Errorf(
			"async source leaf v3: encode P1 certificate: %w",
			err,
		)
	}
	var clone plir.AsyncNativeLifecycleCertificateV3
	if err := strictjson.Decode(wire, &clone, strictjson.DefaultLimits()); err != nil {
		return plir.AsyncNativeLifecycleCertificateV3{}, nil, fmt.Errorf(
			"async source leaf v3: replay P1 certificate: %w",
			err,
		)
	}
	return clone, wire, nil
}

func asyncSourceDigestTextV3(text string, prefix string) ([32]byte, error) {
	var result [32]byte
	if !strings.HasPrefix(text, prefix) || len(text) != len(prefix)+64 {
		return result, fmt.Errorf("async source leaf v3: noncanonical %q digest", prefix)
	}
	raw, err := hex.DecodeString(text[len(prefix):])
	if err != nil {
		return result, fmt.Errorf("async source leaf v3: decode digest: %w", err)
	}
	copy(result[:], raw)
	if result == ([32]byte{}) {
		return [32]byte{}, fmt.Errorf("async source leaf v3: zero digest")
	}
	return result, nil
}

func appendAsyncSourceU32V3(out []byte, value uint32) []byte {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	return append(out, raw[:]...)
}

func appendAsyncSourceBytesV3(out []byte, raw []byte) []byte {
	out = appendAsyncSourceU32V3(out, uint32(len(raw)))
	return append(out, raw...)
}

func cloneAsyncSourceWiresV3(input [][]byte) [][]byte {
	result := make([][]byte, len(input))
	for index := range input {
		result[index] = bytes.Clone(input[index])
	}
	return result
}

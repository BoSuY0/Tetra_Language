package seccompc

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

const ProgramObjectBundleByteLimit = ProgramCount * int(ObjectByteLimit)

// MarshalProgramObjectBundle emits the canonical 32-object bundle as the
// exact compiler-order concatenation. Each closed object carries its own byte
// extent, so the bundle has no second framing grammar.
func MarshalProgramObjectBundle(bundle *Bundle) ([]byte, error) {
	if bundle == nil || len(bundle.Programs) != ProgramCount ||
		len(bundle.CanonicalTemplate) == 0 ||
		bundle.TemplateSHA256 == ([32]byte{}) ||
		bundle.SchemaSHA256 == ([32]byte{}) ||
		bundle.LinuxUAPISHA256 == ([32]byte{}) {
		return nil, errors.New("program object bundle compiler input is incomplete")
	}
	expected := expectedPrograms()
	total := 0
	for index, artifact := range bundle.Programs {
		if artifact.Name != ProgramName(expected[index].Variant, expected[index].Kind) ||
			artifact.Variant != expected[index].Variant ||
			artifact.Kind != expected[index].Kind ||
			artifact.Profile != expected[index].Profile {
			return nil, fmt.Errorf("program object bundle row %d is out of compiler order", index)
		}
		object, err := ParseProgramObject(artifact.Object)
		if err != nil {
			return nil, fmt.Errorf("program object bundle row %d: %w", index, err)
		}
		if object.Header.SchemaSHA256 != bundle.SchemaSHA256 ||
			object.Header.PolicyTemplateSHA256 != bundle.TemplateSHA256 ||
			object.Header.LinuxUAPISHA256 != bundle.LinuxUAPISHA256 ||
			object.Header.SemanticIRSHA256 != artifact.SemanticIRSHA256 ||
			sha256.Sum256(artifact.Object) != artifact.ObjectSHA256 {
			return nil, fmt.Errorf("program object bundle row %d lineage mismatch", index)
		}
		if len(artifact.Object) > ProgramObjectBundleByteLimit-total {
			return nil, errors.New("program object bundle byte extent overflow")
		}
		total += len(artifact.Object)
	}
	result := make([]byte, 0, total)
	for _, artifact := range bundle.Programs {
		result = append(result, artifact.Object...)
	}
	return result, nil
}

// ParseProgramObjectBundle validates the exact self-framed 32-object sequence
// and returns detached objects in the global compiler order.
func ParseProgramObjectBundle(raw []byte) ([]*ProgramObject, error) {
	minimum := ProgramCount * int(ObjectHeaderBytes)
	if len(raw) < minimum || len(raw) > ProgramObjectBundleByteLimit {
		return nil, errors.New("program object bundle byte bound violated")
	}
	expected := expectedPrograms()
	objects := make([]*ProgramObject, 0, ProgramCount)
	cursor := 0
	var schemaSHA [32]byte
	var templateSHA [32]byte
	var uapiSHA [32]byte
	for index := 0; index < ProgramCount; index++ {
		if len(raw)-cursor < int(ObjectHeaderBytes) {
			return nil, fmt.Errorf("program object bundle row %d header is truncated", index)
		}
		total := binary.LittleEndian.Uint32(raw[cursor+16 : cursor+20])
		if total < ObjectHeaderBytes || total > ObjectByteLimit ||
			int(total) > len(raw)-cursor {
			return nil, fmt.Errorf("program object bundle row %d extent is invalid", index)
		}
		object, err := ParseProgramObject(raw[cursor : cursor+int(total)])
		if err != nil {
			return nil, fmt.Errorf("program object bundle row %d: %w", index, err)
		}
		wantKind, _, err := stageKind(expected[index].Kind)
		if err != nil {
			return nil, err
		}
		if object.Header.Kind != wantKind || object.Header.Variant != expected[index].Variant {
			return nil, fmt.Errorf("program object bundle row %d is out of compiler order", index)
		}
		if index == 0 {
			schemaSHA = object.Header.SchemaSHA256
			templateSHA = object.Header.PolicyTemplateSHA256
			uapiSHA = object.Header.LinuxUAPISHA256
			if schemaSHA == ([32]byte{}) || templateSHA == ([32]byte{}) || uapiSHA == ([32]byte{}) {
				return nil, errors.New("program object bundle lineage root is zero")
			}
		} else if object.Header.SchemaSHA256 != schemaSHA ||
			object.Header.PolicyTemplateSHA256 != templateSHA ||
			object.Header.LinuxUAPISHA256 != uapiSHA {
			return nil, fmt.Errorf("program object bundle row %d lineage root drifted", index)
		}
		objects = append(objects, object)
		cursor += int(total)
	}
	if cursor != len(raw) {
		return nil, errors.New("program object bundle has trailing bytes")
	}
	return objects, nil
}

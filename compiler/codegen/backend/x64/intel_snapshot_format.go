package x64

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"tetra_language/internal/strictjson"
)

const IntelCPUIDSnapshotSchemaV1 = "tetra.intel_cpuid_snapshot.v1"

const MaxIntelCPUIDSnapshotDocumentBytes = 4096

type IntelCPUIDSnapshotDocument struct {
	SchemaVersion string             `json:"schema_version"`
	Snapshot      IntelCPUIDSnapshot `json:"snapshot"`
}

// MarshalIntelCPUIDSnapshot emits the canonical durable form of validated
// Intel CPUID evidence. Derived target profiles are intentionally not durable.
func MarshalIntelCPUIDSnapshot(snapshot IntelCPUIDSnapshot) ([]byte, error) {
	if _, err := ResolveIntelTargetProfile(snapshot); err != nil {
		return nil, fmt.Errorf("marshal Intel CPUID snapshot: %w", err)
	}
	return json.Marshal(IntelCPUIDSnapshotDocument{
		SchemaVersion: IntelCPUIDSnapshotSchemaV1,
		Snapshot:      snapshot,
	})
}

// ParseIntelCPUIDSnapshot strictly decodes and revalidates durable Intel CPUID
// evidence before it can be resolved into a new sealed target profile.
func ParseIntelCPUIDSnapshot(raw []byte) (IntelCPUIDSnapshot, error) {
	if len(raw) == 0 || len(raw) > MaxIntelCPUIDSnapshotDocumentBytes {
		return IntelCPUIDSnapshot{}, fmt.Errorf(
			"parse Intel CPUID snapshot: document size %d is outside 1..%d bytes",
			len(raw),
			MaxIntelCPUIDSnapshotDocumentBytes,
		)
	}
	var document IntelCPUIDSnapshotDocument
	if err := strictjson.Decode(raw, &document, strictjson.Limits{
		MaxInputBytes:  MaxIntelCPUIDSnapshotDocumentBytes,
		MaxDepth:       16,
		MaxArrayItems:  64,
		MaxObjectKeys:  128,
		MaxValues:      512,
		MaxStringBytes: 1024,
	}); err != nil {
		return IntelCPUIDSnapshot{}, fmt.Errorf(
			"parse Intel CPUID snapshot: %w",
			normalizeIntelSnapshotStrictJSONError(err),
		)
	}
	if document.SchemaVersion != IntelCPUIDSnapshotSchemaV1 {
		return IntelCPUIDSnapshot{}, fmt.Errorf(
			"parse Intel CPUID snapshot: schema_version is %q, want %q",
			document.SchemaVersion,
			IntelCPUIDSnapshotSchemaV1,
		)
	}
	if _, err := ResolveIntelTargetProfile(document.Snapshot); err != nil {
		return IntelCPUIDSnapshot{}, fmt.Errorf("parse Intel CPUID snapshot: %w", err)
	}
	canonical, err := json.Marshal(document)
	if err != nil {
		return IntelCPUIDSnapshot{}, fmt.Errorf(
			"parse Intel CPUID snapshot: marshal canonical document: %w",
			err,
		)
	}
	if !bytes.Equal(raw, canonical) {
		return IntelCPUIDSnapshot{}, fmt.Errorf(
			"parse Intel CPUID snapshot: document is not canonical JSON",
		)
	}
	return document.Snapshot, nil
}

func normalizeIntelSnapshotStrictJSONError(err error) error {
	if errors.Is(err, strictjson.ErrMultipleTopLevelValues) {
		return errors.New("trailing JSON value")
	}
	const duplicatePrefix = "strict JSON duplicate key "
	if message := err.Error(); strings.HasPrefix(message, duplicatePrefix) {
		return fmt.Errorf(
			"duplicate JSON field %s",
			strings.TrimPrefix(message, duplicatePrefix),
		)
	}
	return err
}

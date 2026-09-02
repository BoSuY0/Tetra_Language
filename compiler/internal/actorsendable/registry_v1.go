package actorsendable

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
)

const (
	ActorSendableRegistrySchemaV1   = "tetra.actor.generated-sendable-registry.v1"
	ActorSendableMaxDepthV1         = 32
	ActorSendableMaxItemsV1         = 4_096
	ActorSendableMaxEncodedBytesV1  = 65_536
	EActorSendableV1                = "E_ACTOR_SENDABLE_V1"
	ActorSendableKindScalarV1       = "scalar"
	ActorSendableKindStructV1       = "struct"
	ActorSendableKindEnumV1         = "enum"
	ActorSendableKindOptionalV1     = "optional"
	ActorSendableKindArrayV1        = "array"
	ActorSendableKindStringV1       = "string"
	ActorSendableKindSliceV1        = "slice"
	ActorSendableKindIslandV1       = "island"
	ActorSendableTransferCopyV1     = "COPY"
	ActorSendableTransferMoveV1     = "MOVE"
	ActorSendableDirectDropActionV1 = "actor.sendable.direct-drop.v1"
)

type ActorSendableFieldV1 struct {
	Name        string `json:"name"`
	TypeDigest  string `json:"type_digest"`
	OffsetSlots int    `json:"offset_slots"`
	Slots       int    `json:"slots"`
	Repeat      int    `json:"repeat,omitempty"`
}

type ActorSendableTypeDescriptorV1 struct {
	TypeName            string                 `json:"type_name"`
	TypeDigest          string                 `json:"type_digest"`
	Kind                string                 `json:"kind"`
	Slots               int                    `json:"slots"`
	Fields              []ActorSendableFieldV1 `json:"fields,omitempty"`
	LocalTransfer       string                 `json:"local_transfer"`
	WireCopy            bool                   `json:"wire_copy"`
	RemoteCopySafe      bool                   `json:"remote_copy_safe"`
	ReleaseDescriptorID string                 `json:"release_descriptor_id,omitempty"`
	SerializerDigest    string                 `json:"serializer_digest"`
	DescriptorDigest    string                 `json:"descriptor_digest"`
}

type ActorSendableRegistryV1 struct {
	Schema            string                          `json:"schema"`
	MaxDepth          int                             `json:"max_depth"`
	MaxItems          int                             `json:"max_items"`
	MaxEncodedBytes   int                             `json:"max_encoded_bytes"`
	ReleasePoolDigest string                          `json:"release_pool_digest"`
	Types             []ActorSendableTypeDescriptorV1 `json:"types"`
	Digest            string                          `json:"digest"`
}

type ActorSendableRootV1 struct {
	Path     string
	TypeName string
}

type ActorSendableRootProofV1 struct {
	Depth          int
	Items          int
	EncodedBytes   int
	LocalTransfer  string
	RemoteCopySafe bool
}

type ActorSendableDiagnosticV1 struct {
	Code   string
	Path   string
	Reason string
}

func CloneActorSendableRegistryV1(
	registry ActorSendableRegistryV1,
) ActorSendableRegistryV1 {
	out := registry
	if registry.Types != nil {
		out.Types = append(
			make([]ActorSendableTypeDescriptorV1, 0, len(registry.Types)),
			registry.Types...,
		)
	}
	for index := range out.Types {
		if registry.Types[index].Fields != nil {
			out.Types[index].Fields = append(
				make([]ActorSendableFieldV1, 0, len(registry.Types[index].Fields)),
				registry.Types[index].Fields...,
			)
		}
	}
	return out
}

func (err *ActorSendableDiagnosticV1) Error() string {
	if err == nil {
		return EActorSendableV1
	}
	path := err.Path
	if path == "" {
		path = "$"
	}
	return fmt.Sprintf("%s at %s: %s", err.Code, path, err.Reason)
}

func actorSendableErrorV1(path, reason string) error {
	return &ActorSendableDiagnosticV1{
		Code: EActorSendableV1, Path: canonicalActorSendablePathV1(path), Reason: reason,
	}
}

func canonicalActorSendablePathV1(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || path == "$" {
		return "$"
	}
	if strings.HasPrefix(path, "$.") || strings.HasPrefix(path, "$[") {
		return path
	}
	return "$." + strings.TrimPrefix(path, ".")
}

func FormatActorSendableDigestV1(digest [32]byte) string {
	return "sha256:" + hex.EncodeToString(digest[:])
}

func FinalizeActorSendableTypeDescriptorV1(
	descriptor ActorSendableTypeDescriptorV1,
) (ActorSendableTypeDescriptorV1, error) {
	descriptor.TypeName = strings.TrimSpace(descriptor.TypeName)
	descriptor.Fields = append([]ActorSendableFieldV1(nil), descriptor.Fields...)
	descriptor.SerializerDigest = ActorSendableSerializerDigestV1(descriptor)
	digest, err := ActorSendableTypeDescriptorDigestV1(descriptor)
	if err != nil {
		return ActorSendableTypeDescriptorV1{}, err
	}
	descriptor.DescriptorDigest = digest
	if err := validateActorSendableTypeDescriptorShapeV1(descriptor); err != nil {
		return ActorSendableTypeDescriptorV1{}, err
	}
	return descriptor, nil
}

func ActorSendableSerializerDigestV1(descriptor ActorSendableTypeDescriptorV1) string {
	payload := struct {
		Domain     string                 `json:"domain"`
		TypeName   string                 `json:"type_name"`
		TypeDigest string                 `json:"type_digest"`
		Kind       string                 `json:"kind"`
		Slots      int                    `json:"slots"`
		Fields     []ActorSendableFieldV1 `json:"fields,omitempty"`
		WireCopy   bool                   `json:"wire_copy"`
		Remote     bool                   `json:"remote_copy_safe"`
	}{
		Domain: "tetra.actor.sendable-serializer.v1", TypeName: descriptor.TypeName,
		TypeDigest: descriptor.TypeDigest, Kind: descriptor.Kind, Slots: descriptor.Slots,
		Fields: descriptor.Fields, WireCopy: descriptor.WireCopy, Remote: descriptor.RemoteCopySafe,
	}
	raw, _ := json.Marshal(payload)
	return FormatActorSendableDigestV1(sha256.Sum256(raw))
}

func ActorSendableTypeDescriptorDigestV1(
	descriptor ActorSendableTypeDescriptorV1,
) (string, error) {
	payload := descriptor
	payload.DescriptorDigest = ""
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return FormatActorSendableDigestV1(sha256.Sum256(raw)), nil
}

func FinalizeActorSendableRegistryV1(
	types []ActorSendableTypeDescriptorV1,
	releasePoolDigest string,
) (ActorSendableRegistryV1, error) {
	registry := ActorSendableRegistryV1{
		Schema:            ActorSendableRegistrySchemaV1,
		MaxDepth:          ActorSendableMaxDepthV1,
		MaxItems:          ActorSendableMaxItemsV1,
		MaxEncodedBytes:   ActorSendableMaxEncodedBytesV1,
		ReleasePoolDigest: releasePoolDigest,
		Types:             append([]ActorSendableTypeDescriptorV1(nil), types...),
	}
	sort.Slice(registry.Types, func(i, j int) bool {
		if registry.Types[i].TypeDigest != registry.Types[j].TypeDigest {
			return registry.Types[i].TypeDigest < registry.Types[j].TypeDigest
		}
		return registry.Types[i].TypeName < registry.Types[j].TypeName
	})
	digest, err := ActorSendableRegistryDigestV1(registry)
	if err != nil {
		return ActorSendableRegistryV1{}, err
	}
	registry.Digest = digest
	if err := ValidateActorSendableRegistryV1(registry); err != nil {
		return ActorSendableRegistryV1{}, err
	}
	return registry, nil
}

func ActorSendableRegistryDigestV1(registry ActorSendableRegistryV1) (string, error) {
	payload := registry
	payload.Digest = ""
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return FormatActorSendableDigestV1(sha256.Sum256(raw)), nil
}

func ValidateActorSendableRegistryV1(registry ActorSendableRegistryV1) error {
	if registry.Schema != ActorSendableRegistrySchemaV1 ||
		registry.MaxDepth != ActorSendableMaxDepthV1 ||
		registry.MaxItems != ActorSendableMaxItemsV1 ||
		registry.MaxEncodedBytes != ActorSendableMaxEncodedBytesV1 {
		return actorSendableErrorV1("$", "registry schema or frozen caps mismatch")
	}
	if err := validateActorSendablePrefixedDigestV1(
		registry.ReleasePoolDigest,
		releasecontract.ReleaseDescriptorPoolDigestPrefix,
	); err != nil {
		return actorSendableErrorV1("$", "release descriptor pool digest is missing or stale")
	}
	byDigest := make(map[string]ActorSendableTypeDescriptorV1, len(registry.Types))
	byName := make(map[string]struct{}, len(registry.Types))
	lastDigest := ""
	for index, descriptor := range registry.Types {
		if index > 0 && descriptor.TypeDigest <= lastDigest {
			return actorSendableErrorV1("$", "type rows are not in unique digest order")
		}
		lastDigest = descriptor.TypeDigest
		if _, duplicate := byDigest[descriptor.TypeDigest]; duplicate {
			return actorSendableErrorV1("$", "duplicate type digest")
		}
		if _, duplicate := byName[descriptor.TypeName]; duplicate {
			return actorSendableErrorV1("$", "duplicate type name")
		}
		if err := validateActorSendableTypeDescriptorShapeV1(descriptor); err != nil {
			return err
		}
		wantSerializer := ActorSendableSerializerDigestV1(descriptor)
		if descriptor.SerializerDigest != wantSerializer {
			return actorSendableErrorV1("$", "serializer digest mismatch for "+descriptor.TypeName)
		}
		wantDescriptor, err := ActorSendableTypeDescriptorDigestV1(descriptor)
		if err != nil || descriptor.DescriptorDigest != wantDescriptor {
			return actorSendableErrorV1("$", "descriptor digest mismatch for "+descriptor.TypeName)
		}
		byDigest[descriptor.TypeDigest] = descriptor
		byName[descriptor.TypeName] = struct{}{}
	}
	for _, descriptor := range registry.Types {
		for _, field := range descriptor.Fields {
			child, ok := byDigest[field.TypeDigest]
			if !ok {
				return actorSendableErrorV1("$", "missing descriptor for "+descriptor.TypeName+"."+field.Name)
			}
			if field.Slots != child.Slots {
				return actorSendableErrorV1(
					"$",
					"nested slot width mismatch for "+descriptor.TypeName+"."+field.Name,
				)
			}
		}
	}
	type transferPropertiesV1 struct {
		localTransfer  string
		wireCopy       bool
		remoteCopySafe bool
	}
	state := make(map[string]uint8, len(byDigest))
	properties := make(map[string]transferPropertiesV1, len(byDigest))
	var visit func(string, string) (transferPropertiesV1, error)
	visit = func(digest, path string) (transferPropertiesV1, error) {
		switch state[digest] {
		case 1:
			return transferPropertiesV1{},
				actorSendableErrorV1(path, "cyclic Sendable descriptor graph")
		case 2:
			return properties[digest], nil
		}
		state[digest] = 1
		row := byDigest[digest]
		want := transferPropertiesV1{
			localTransfer:  ActorSendableTransferCopyV1,
			wireCopy:       true,
			remoteCopySafe: true,
		}
		switch row.Kind {
		case ActorSendableKindStringV1, ActorSendableKindSliceV1:
			want.localTransfer = ActorSendableTransferMoveV1
		case ActorSendableKindIslandV1:
			want.localTransfer = ActorSendableTransferMoveV1
			want.wireCopy = false
			want.remoteCopySafe = false
		}
		for _, field := range row.Fields {
			child, err := visit(
				field.TypeDigest,
				appendActorSendableFieldPathV1(path, field.Name),
			)
			if err != nil {
				return transferPropertiesV1{}, err
			}
			if child.localTransfer == ActorSendableTransferMoveV1 {
				want.localTransfer = ActorSendableTransferMoveV1
			}
			want.wireCopy = want.wireCopy && child.wireCopy
			want.remoteCopySafe = want.remoteCopySafe && child.remoteCopySafe
		}
		if row.LocalTransfer != want.localTransfer || row.WireCopy != want.wireCopy ||
			row.RemoteCopySafe != want.remoteCopySafe {
			return transferPropertiesV1{}, actorSendableErrorV1(
				path,
				"transfer or wire-copy properties mismatch for "+row.TypeName,
			)
		}
		if row.LocalTransfer == ActorSendableTransferCopyV1 &&
			row.ReleaseDescriptorID != "" {
			return transferPropertiesV1{}, actorSendableErrorV1(
				path,
				"COPY type carries an ownership release descriptor for "+row.TypeName,
			)
		}
		state[digest] = 2
		properties[digest] = want
		return want, nil
	}
	for _, descriptor := range registry.Types {
		if _, err := visit(descriptor.TypeDigest, "$"); err != nil {
			return err
		}
	}
	wantDigest, err := ActorSendableRegistryDigestV1(registry)
	if err != nil || registry.Digest != wantDigest {
		return actorSendableErrorV1("$", "registry digest mismatch")
	}
	return nil
}

func ValidateActorSendableRegistryWithPoolV1(
	registry ActorSendableRegistryV1,
	pool releasecontract.ReleaseDescriptorPoolV1,
) error {
	if err := releasecontract.ValidateReleaseDescriptorPoolV1(pool); err != nil {
		return actorSendableErrorV1(
			"$",
			fmt.Sprintf("release descriptor pool is invalid: %v", err),
		)
	}
	if registry.ReleasePoolDigest != pool.Digest {
		return actorSendableErrorV1("$", "release descriptor pool digest mismatch")
	}
	if err := ValidateActorSendableRegistryV1(registry); err != nil {
		return err
	}
	byID := make(map[string]releasecontract.ReleaseDescriptorV1, len(pool.Descriptors))
	for _, descriptor := range pool.Descriptors {
		byID[descriptor.ID] = descriptor
	}
	for _, row := range registry.Types {
		if row.LocalTransfer == ActorSendableTransferCopyV1 {
			if row.ReleaseDescriptorID != "" {
				return actorSendableErrorV1(
					"$",
					"COPY type carries a release descriptor for "+row.TypeName,
				)
			}
			continue
		}
		if row.ReleaseDescriptorID == "" {
			return actorSendableErrorV1(
				"$",
				"MOVE type is missing a release descriptor for "+row.TypeName,
			)
		}
		derived, err := releasederive.DeriveReleaseDescriptorV1(
			releasederive.OwnershipTree{
				Kind:             releasederive.NodeOwnedRuntime,
				ShapeKey:         "actor.sendable." + row.TypeDigest,
				EarlyReleaseSafe: true,
				RuntimeActionID:  ActorSendableDirectDropActionV1,
			},
		)
		if err != nil || derived.Root == nil ||
			derived.Root.Kind != releasecontract.DescriptorRefConcrete ||
			row.ReleaseDescriptorID != derived.Root.DescriptorID {
			return actorSendableErrorV1(
				"$",
				"release descriptor identity is not canonical for "+row.TypeName,
			)
		}
		descriptor, ok := byID[row.ReleaseDescriptorID]
		if !ok {
			return actorSendableErrorV1(
				"$",
				"missing release descriptor "+row.ReleaseDescriptorID,
			)
		}
		if descriptor.OwnershipClass != releasecontract.ReleaseRuntimeOwned ||
			descriptor.Layout.Kind != releasecontract.ReleaseLayoutRuntime ||
			descriptor.Action.Kind != releasecontract.ReleaseActionRuntimeBuiltin ||
			descriptor.Action.RuntimeActionID != ActorSendableDirectDropActionV1 ||
			!descriptor.EarlyReleaseSafe || len(descriptor.Guards) != 0 ||
			len(descriptor.Children) != 0 {
			return actorSendableErrorV1(
				"$",
				"release descriptor is not the generated direct drop for "+row.TypeName,
			)
		}
	}
	return nil
}

func validateActorSendableTypeDescriptorShapeV1(
	descriptor ActorSendableTypeDescriptorV1,
) error {
	if descriptor.TypeName == "" {
		return actorSendableErrorV1("$", "type name is empty")
	}
	if err := validateActorSendableDigestV1(descriptor.TypeDigest); err != nil {
		return actorSendableErrorV1("$", "type digest is missing or stale for "+descriptor.TypeName)
	}
	if descriptor.Slots <= 0 {
		return actorSendableErrorV1("$", "slot count is not positive for "+descriptor.TypeName)
	}
	switch descriptor.Kind {
	case ActorSendableKindScalarV1:
		if len(descriptor.Fields) != 0 || descriptor.LocalTransfer != ActorSendableTransferCopyV1 ||
			!descriptor.WireCopy || !descriptor.RemoteCopySafe {
			return actorSendableErrorV1("$", "scalar transfer row is not canonical")
		}
	case ActorSendableKindStructV1,
		ActorSendableKindOptionalV1, ActorSendableKindArrayV1:
		if (descriptor.LocalTransfer != ActorSendableTransferCopyV1 &&
			descriptor.LocalTransfer != ActorSendableTransferMoveV1) ||
			len(descriptor.Fields) == 0 {
			return actorSendableErrorV1("$", "aggregate transfer row is not canonical")
		}
	case ActorSendableKindEnumV1:
		if descriptor.LocalTransfer != ActorSendableTransferCopyV1 &&
			descriptor.LocalTransfer != ActorSendableTransferMoveV1 {
			return actorSendableErrorV1("$", "enum transfer row is not canonical")
		}
	case ActorSendableKindStringV1:
		if descriptor.LocalTransfer != ActorSendableTransferMoveV1 ||
			len(descriptor.Fields) != 0 || !descriptor.WireCopy ||
			!descriptor.RemoteCopySafe {
			return actorSendableErrorV1("$", "String transfer row is not canonical")
		}
	case ActorSendableKindSliceV1:
		if descriptor.LocalTransfer != ActorSendableTransferMoveV1 ||
			len(descriptor.Fields) != 1 {
			return actorSendableErrorV1("$", "slice transfer row is not canonical")
		}
	case ActorSendableKindIslandV1:
		if descriptor.LocalTransfer != ActorSendableTransferMoveV1 ||
			len(descriptor.Fields) != 0 || descriptor.WireCopy ||
			descriptor.RemoteCopySafe {
			return actorSendableErrorV1("$", "island transfer row is not canonical")
		}
	default:
		return actorSendableErrorV1("$", "forbidden or unknown Sendable kind "+descriptor.Kind)
	}
	seen := make(map[string]struct{}, len(descriptor.Fields))
	for _, field := range descriptor.Fields {
		if strings.TrimSpace(field.Name) == "" {
			return actorSendableErrorV1("$", "field name is empty for "+descriptor.TypeName)
		}
		if _, duplicate := seen[field.Name]; duplicate {
			return actorSendableErrorV1("$", "duplicate field "+descriptor.TypeName+"."+field.Name)
		}
		seen[field.Name] = struct{}{}
		if err := validateActorSendableDigestV1(field.TypeDigest); err != nil ||
			field.OffsetSlots < 0 || field.Slots <= 0 || field.Repeat < 0 {
			return actorSendableErrorV1(
				"$",
				"field layout is invalid for "+descriptor.TypeName+"."+field.Name,
			)
		}
		switch descriptor.Kind {
		case ActorSendableKindArrayV1:
			if field.OffsetSlots != 0 || field.Repeat <= 0 {
				return actorSendableErrorV1(
					"$",
					"array item layout is invalid for "+descriptor.TypeName+"."+field.Name,
				)
			}
		case ActorSendableKindSliceV1:
			if field.OffsetSlots != 0 || field.Repeat != 0 {
				return actorSendableErrorV1(
					"$",
					"slice item layout is invalid for "+descriptor.TypeName+"."+field.Name,
				)
			}
		default:
			if field.Repeat != 0 || field.OffsetSlots > descriptor.Slots ||
				field.Slots > descriptor.Slots-field.OffsetSlots {
				return actorSendableErrorV1(
					"$",
					"field layout is invalid for "+descriptor.TypeName+"."+field.Name,
				)
			}
		}
	}
	if err := validateActorSendableDigestV1(descriptor.SerializerDigest); err != nil {
		return actorSendableErrorV1("$", "serializer digest is missing for "+descriptor.TypeName)
	}
	if err := validateActorSendableDigestV1(descriptor.DescriptorDigest); err != nil {
		return actorSendableErrorV1("$", "descriptor digest is missing for "+descriptor.TypeName)
	}
	if descriptor.ReleaseDescriptorID != "" {
		if strings.TrimSpace(descriptor.ReleaseDescriptorID) != descriptor.ReleaseDescriptorID ||
			validateActorSendablePrefixedDigestV1(
				descriptor.ReleaseDescriptorID,
				releasecontract.ReleaseDescriptorDigestPrefix,
			) != nil {
			return actorSendableErrorV1("$", "release descriptor identity is not canonical")
		}
	}
	return nil
}

func ValidateActorSendableRootV1(
	registry ActorSendableRegistryV1,
	rootDigest string,
	encodedBytes int,
) (ActorSendableRootProofV1, error) {
	if err := ValidateActorSendableRegistryV1(registry); err != nil {
		return ActorSendableRootProofV1{}, err
	}
	if encodedBytes < 0 || encodedBytes > registry.MaxEncodedBytes {
		return ActorSendableRootProofV1{}, actorSendableErrorV1("$", "encoded byte cap exceeded")
	}
	byDigest := make(map[string]ActorSendableTypeDescriptorV1, len(registry.Types))
	for _, descriptor := range registry.Types {
		byDigest[descriptor.TypeDigest] = descriptor
	}
	root, ok := byDigest[rootDigest]
	if !ok {
		return ActorSendableRootProofV1{}, actorSendableErrorV1("$", "root descriptor is missing")
	}
	proof := ActorSendableRootProofV1{
		EncodedBytes:   encodedBytes,
		LocalTransfer:  root.LocalTransfer,
		RemoteCopySafe: root.RemoteCopySafe,
	}
	stack := make(map[string]bool)
	var walk func(string, string, int) error
	walk = func(digest, path string, depth int) error {
		if depth > registry.MaxDepth {
			return actorSendableErrorV1(path, "descriptor depth cap exceeded")
		}
		if depth > proof.Depth {
			proof.Depth = depth
		}
		proof.Items++
		if proof.Items > registry.MaxItems {
			return actorSendableErrorV1(path, "descriptor item cap exceeded")
		}
		if stack[digest] {
			return actorSendableErrorV1(path, "cyclic Sendable descriptor graph")
		}
		stack[digest] = true
		row := byDigest[digest]
		for _, field := range row.Fields {
			repeat := field.Repeat
			if repeat == 0 {
				repeat = 1
			}
			for index := 0; index < repeat; index++ {
				fieldPath := appendActorSendableFieldPathV1(path, field.Name)
				if field.Repeat != 0 {
					fieldPath = fmt.Sprintf("%s[%d]", fieldPath, index)
				}
				if _, ok := byDigest[field.TypeDigest]; !ok {
					return actorSendableErrorV1(fieldPath, "nested descriptor is missing")
				}
				if err := walk(field.TypeDigest, fieldPath, depth+1); err != nil {
					return err
				}
			}
		}
		delete(stack, digest)
		return nil
	}
	if err := walk(rootDigest, "$", 1); err != nil {
		return ActorSendableRootProofV1{}, err
	}
	return proof, nil
}

func appendActorSendableFieldPathV1(base, field string) string {
	if base == "" || base == "$" {
		return "$." + field
	}
	return base + "." + field
}

func validateActorSendableDigestV1(value string) error {
	return validateActorSendablePrefixedDigestV1(value, "sha256:")
}

func validateActorSendablePrefixedDigestV1(value, prefix string) error {
	if !strings.HasPrefix(value, prefix) || len(value) != len(prefix)+64 {
		return fmt.Errorf("not a SHA-256 identity")
	}
	_, err := hex.DecodeString(strings.TrimPrefix(value, prefix))
	return err
}

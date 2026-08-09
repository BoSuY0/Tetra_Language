package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	ActorTaskSourceAPISchemaV1   = "tetra.actor.language.source-api.v1"
	ActorTaskSourceAPIDigestV1   = "fef7f0078340c658d53312ce1fbc96fe48bfb09e9e1fc390f6ca85d04cf41301"
	ActorStateDescriptorSchemaV1 = "tetra.actor.typed-state-descriptor.v1"
	ActorStateTypeShapeSchemaV1  = "tetra.actor.state-type-shape.v1"
)

func CloneActorStateDescriptorV1(
	descriptor *ActorStateDescriptorV1,
) *ActorStateDescriptorV1 {
	if descriptor == nil {
		return nil
	}
	out := *descriptor
	out.Fields = append([]ActorStateDescriptorFieldV1(nil), descriptor.Fields...)
	return &out
}

func NewActorStateDescriptorV1(
	actor string,
	fields []ActorStateDescriptorFieldV1,
) (ActorStateDescriptorV1, error) {
	descriptor := ActorStateDescriptorV1{
		Schema: ActorStateDescriptorSchemaV1,
		Actor:  strings.TrimSpace(actor),
		Fields: append([]ActorStateDescriptorFieldV1(nil), fields...),
	}
	sort.Slice(descriptor.Fields, func(i, j int) bool {
		if descriptor.Fields[i].Slot != descriptor.Fields[j].Slot {
			return descriptor.Fields[i].Slot < descriptor.Fields[j].Slot
		}
		return descriptor.Fields[i].Name < descriptor.Fields[j].Name
	})
	for _, field := range descriptor.Fields {
		if end := field.Slot + field.Slots; end > descriptor.Slots {
			descriptor.Slots = end
		}
	}
	digest, err := actorStateDescriptorDigestV1(descriptor)
	if err != nil {
		return ActorStateDescriptorV1{}, err
	}
	descriptor.Digest = digest
	if err := ValidateActorStateDescriptorV1(descriptor); err != nil {
		return ActorStateDescriptorV1{}, err
	}
	return descriptor, nil
}

func ValidateActorStateDescriptorV1(descriptor ActorStateDescriptorV1) error {
	if descriptor.Schema != ActorStateDescriptorSchemaV1 {
		return fmt.Errorf(
			"actor state descriptor schema %q, want %q",
			descriptor.Schema,
			ActorStateDescriptorSchemaV1,
		)
	}
	if strings.TrimSpace(descriptor.Actor) == "" {
		return fmt.Errorf("actor state descriptor actor is empty")
	}
	if descriptor.Slots < 0 {
		return fmt.Errorf("actor state descriptor slots %d is negative", descriptor.Slots)
	}
	seenNames := make(map[string]struct{}, len(descriptor.Fields))
	nextSlot := 0
	for i, field := range descriptor.Fields {
		if strings.TrimSpace(field.Name) == "" {
			return fmt.Errorf("actor state descriptor field %d name is empty", i)
		}
		if _, exists := seenNames[field.Name]; exists {
			return fmt.Errorf("actor state descriptor field %q is duplicated", field.Name)
		}
		seenNames[field.Name] = struct{}{}
		if strings.TrimSpace(field.TypeName) == "" {
			return fmt.Errorf("actor state descriptor field %q type is empty", field.Name)
		}
		if err := validateSHA256IdentityV1(
			"actor state descriptor field "+field.Name+" type digest",
			field.TypeDigest,
		); err != nil {
			return err
		}
		if field.Slots <= 0 {
			return fmt.Errorf(
				"actor state descriptor field %q slots %d is not positive",
				field.Name,
				field.Slots,
			)
		}
		if field.Slot != nextSlot {
			return fmt.Errorf(
				"actor state descriptor field %q starts at slot %d, want contiguous slot %d",
				field.Name,
				field.Slot,
				nextSlot,
			)
		}
		if field.Mutable && field.Const {
			return fmt.Errorf(
				"actor state descriptor field %q cannot be mutable and const",
				field.Name,
			)
		}
		nextSlot += field.Slots
	}
	if descriptor.Slots != nextSlot {
		return fmt.Errorf(
			"actor state descriptor slots %d, want exact field total %d",
			descriptor.Slots,
			nextSlot,
		)
	}
	if err := validateSHA256IdentityV1(
		"actor state descriptor digest",
		descriptor.Digest,
	); err != nil {
		return err
	}
	digest, err := actorStateDescriptorDigestV1(descriptor)
	if err != nil {
		return err
	}
	if digest != descriptor.Digest {
		return fmt.Errorf(
			"actor state descriptor digest mismatch for %s: declared %s, computed %s",
			descriptor.Actor,
			descriptor.Digest,
			digest,
		)
	}
	return nil
}

func ActorStateTypeDigestV1(
	typeName string,
	types map[string]*TypeInfo,
) (string, error) {
	return actorStateTypeDigestV1(typeName, types, map[string]bool{})
}

type actorStateTypeShapeFieldV1 struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	TypeDigest string `json:"type_digest"`
	Offset     int    `json:"offset"`
	Slots      int    `json:"slots"`
}

type actorStateTypeShapeCaseV1 struct {
	Name           string   `json:"name"`
	Ordinal        int32    `json:"ordinal"`
	PayloadTypes   []string `json:"payload_types"`
	PayloadDigests []string `json:"payload_digests"`
	PayloadSlots   []int    `json:"payload_slots"`
}

type actorStateTypeShapeV1 struct {
	Schema        string                       `json:"schema"`
	Name          string                       `json:"name"`
	Kind          TypeKind                     `json:"kind"`
	Slots         int                          `json:"slots"`
	Repr          string                       `json:"repr,omitempty"`
	ElemType      string                       `json:"elem_type,omitempty"`
	ElemDigest    string                       `json:"elem_digest,omitempty"`
	ArrayLen      int                          `json:"array_len,omitempty"`
	Fields        []actorStateTypeShapeFieldV1 `json:"fields,omitempty"`
	Cases         []actorStateTypeShapeCaseV1  `json:"cases,omitempty"`
	Opaque        bool                         `json:"opaque,omitempty"`
	CompilerOwned bool                         `json:"compiler_owned,omitempty"`
	Affine        bool                         `json:"affine,omitempty"`
	OwnerReturn   bool                         `json:"owner_return_sum,omitempty"`
	PhantomArgs   []string                     `json:"phantom_args,omitempty"`
	InvariantArgs []string                     `json:"invariant_args,omitempty"`
}

func actorStateTypeDigestV1(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) (string, error) {
	info := types[typeName]
	if info == nil {
		return "", fmt.Errorf("actor state type %q has no semantic type descriptor", typeName)
	}
	if visiting[typeName] {
		return "", fmt.Errorf("actor state type %q is recursive", typeName)
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)
	shape := actorStateTypeShapeV1{
		Schema:        ActorStateTypeShapeSchemaV1,
		Name:          info.Name,
		Kind:          info.Kind,
		Slots:         info.SlotCount,
		Repr:          info.Repr,
		ElemType:      info.ElemType,
		ArrayLen:      info.ArrayLen,
		Opaque:        info.Opaque,
		CompilerOwned: info.CompilerOwned,
		Affine:        info.Affine,
		OwnerReturn:   info.OwnerReturnSum,
		PhantomArgs:   append([]string(nil), info.PhantomArgs...),
		InvariantArgs: append([]string(nil), info.InvariantArgs...),
	}
	if info.ElemType != "" {
		digest, err := actorStateTypeDigestV1(info.ElemType, types, visiting)
		if err != nil {
			return "", err
		}
		shape.ElemDigest = digest
	}
	for _, field := range info.Fields {
		digest, err := actorStateTypeDigestV1(field.TypeName, types, visiting)
		if err != nil {
			return "", err
		}
		shape.Fields = append(shape.Fields, actorStateTypeShapeFieldV1{
			Name: field.Name, Type: field.TypeName, TypeDigest: digest,
			Offset: field.Offset, Slots: field.SlotCount,
		})
	}
	for _, enumCase := range info.EnumCases {
		entry := actorStateTypeShapeCaseV1{
			Name: enumCase.Name, Ordinal: enumCase.Ordinal,
			PayloadTypes: append([]string(nil), enumCase.PayloadTypes...),
			PayloadSlots: append([]int(nil), enumCase.PayloadSlots...),
		}
		for _, payloadType := range enumCase.PayloadTypes {
			digest, err := actorStateTypeDigestV1(payloadType, types, visiting)
			if err != nil {
				return "", err
			}
			entry.PayloadDigests = append(entry.PayloadDigests, digest)
		}
		shape.Cases = append(shape.Cases, entry)
	}
	raw, err := json.Marshal(shape)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func actorStateDescriptorDigestV1(descriptor ActorStateDescriptorV1) (string, error) {
	payload := descriptor
	payload.Digest = ""
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func validateSHA256IdentityV1(name, digest string) error {
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		return fmt.Errorf("%s %q is not sha256:<64 hex>", name, digest)
	}
	if _, err := hex.DecodeString(strings.TrimPrefix(digest, "sha256:")); err != nil {
		return fmt.Errorf("%s %q is invalid: %w", name, digest, err)
	}
	return nil
}

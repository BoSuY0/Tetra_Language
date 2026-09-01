package runtimeabi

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
	ActorStateDescriptorSchemaV1 = "tetra.actor.typed-state-descriptor.v1"
	ActorStateMaxBytesV1         = 8 * 1024 * 1024
)

type ActorStateDescriptorV1 struct {
	Schema                 string                        `json:"schema"`
	Actor                  string                        `json:"actor"`
	Fields                 []ActorStateDescriptorFieldV1 `json:"fields"`
	Slots                  int                           `json:"slots"`
	Bytes                  int                           `json:"bytes"`
	Alignment              int                           `json:"alignment"`
	DropOrder              []string                      `json:"drop_order"`
	ReleaseDescriptorID    string                        `json:"release_descriptor_id,omitempty"`
	ReleasePoolDigest      string                        `json:"release_pool_digest,omitempty"`
	SendableRegistryDigest string                        `json:"sendable_registry_digest,omitempty"`
	Digest                 string                        `json:"digest"`
}

type ActorStateDescriptorFieldV1 struct {
	Name       string `json:"name"`
	TypeName   string `json:"type"`
	TypeDigest string `json:"type_digest"`
	Slot       int    `json:"slot"`
	Slots      int    `json:"slots"`
	Mutable    bool   `json:"mutable"`
	Const      bool   `json:"const"`
}

func CloneActorStateDescriptorV1(
	descriptor *ActorStateDescriptorV1,
) *ActorStateDescriptorV1 {
	if descriptor == nil {
		return nil
	}
	out := *descriptor
	if descriptor.Fields != nil {
		out.Fields = append(
			make([]ActorStateDescriptorFieldV1, 0, len(descriptor.Fields)),
			descriptor.Fields...,
		)
	}
	if descriptor.DropOrder != nil {
		out.DropOrder = append(
			make([]string, 0, len(descriptor.DropOrder)),
			descriptor.DropOrder...,
		)
	}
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
	descriptor.Bytes = descriptor.Slots * 8
	descriptor.Alignment = 8
	descriptor.DropOrder = make([]string, len(descriptor.Fields))
	for index := range descriptor.Fields {
		descriptor.DropOrder[index] = descriptor.Fields[len(descriptor.Fields)-1-index].Name
	}
	digest, err := ActorStateDescriptorDigestV1(descriptor)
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
	if strings.TrimSpace(descriptor.Actor) == "" ||
		strings.TrimSpace(descriptor.Actor) != descriptor.Actor {
		return fmt.Errorf("actor state descriptor actor is empty or noncanonical")
	}
	if descriptor.Slots < 0 {
		return fmt.Errorf("actor state descriptor slots %d is negative", descriptor.Slots)
	}
	if descriptor.Slots > ActorStateMaxBytesV1/8 || descriptor.Bytes < 0 ||
		descriptor.Bytes != descriptor.Slots*8 || descriptor.Bytes > ActorStateMaxBytesV1 {
		return fmt.Errorf(
			"actor state descriptor bytes %d, want exact slot bytes within %d",
			descriptor.Bytes,
			ActorStateMaxBytesV1,
		)
	}
	if descriptor.Alignment <= 0 || descriptor.Alignment > 16 ||
		descriptor.Alignment&(descriptor.Alignment-1) != 0 {
		return fmt.Errorf("actor state descriptor alignment %d is invalid", descriptor.Alignment)
	}
	seenNames := make(map[string]struct{}, len(descriptor.Fields))
	nextSlot := 0
	for index, field := range descriptor.Fields {
		if strings.TrimSpace(field.Name) == "" ||
			strings.TrimSpace(field.Name) != field.Name {
			return fmt.Errorf("actor state descriptor field %d name is empty or noncanonical", index)
		}
		if _, exists := seenNames[field.Name]; exists {
			return fmt.Errorf("actor state descriptor field %q is duplicated", field.Name)
		}
		seenNames[field.Name] = struct{}{}
		if strings.TrimSpace(field.TypeName) == "" ||
			strings.TrimSpace(field.TypeName) != field.TypeName {
			return fmt.Errorf("actor state descriptor field %q type is empty or noncanonical", field.Name)
		}
		if err := validateActorStatePrefixedSHA256V1(
			"actor state descriptor field "+field.Name+" type digest",
			field.TypeDigest,
			"sha256:",
		); err != nil {
			return err
		}
		if field.Slot < 0 || field.Slots <= 0 {
			return fmt.Errorf(
				"actor state descriptor field %q slot range %d+%d is invalid",
				field.Name,
				field.Slot,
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
		if field.Slot > descriptor.Slots ||
			field.Slots > descriptor.Slots-field.Slot {
			return fmt.Errorf(
				"actor state descriptor field %q exceeds the state slot range",
				field.Name,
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
	if len(descriptor.DropOrder) != len(descriptor.Fields) {
		return fmt.Errorf("actor state descriptor drop order is incomplete")
	}
	for index, name := range descriptor.DropOrder {
		want := descriptor.Fields[len(descriptor.Fields)-1-index].Name
		if name != want {
			return fmt.Errorf(
				"actor state descriptor drop order %d is %q, want %q",
				index,
				name,
				want,
			)
		}
	}
	boundCount := 0
	if descriptor.ReleaseDescriptorID != "" {
		boundCount++
		if err := validateActorStatePrefixedSHA256V1(
			"actor state descriptor release root",
			descriptor.ReleaseDescriptorID,
			releasecontract.ReleaseDescriptorDigestPrefix,
		); err != nil {
			return err
		}
	}
	if descriptor.ReleasePoolDigest != "" {
		boundCount++
		if err := validateActorStatePrefixedSHA256V1(
			"actor state descriptor release pool binding",
			descriptor.ReleasePoolDigest,
			releasecontract.ReleaseDescriptorPoolDigestPrefix,
		); err != nil {
			return err
		}
	}
	if descriptor.SendableRegistryDigest != "" {
		boundCount++
		if err := validateActorStatePrefixedSHA256V1(
			"actor state descriptor Sendable registry binding",
			descriptor.SendableRegistryDigest,
			"sha256:",
		); err != nil {
			return err
		}
	}
	if boundCount != 0 && boundCount != 3 {
		return fmt.Errorf("actor state descriptor release/Sendable binding is partial")
	}
	if boundCount == 3 {
		unbound := descriptor
		unbound.ReleaseDescriptorID = ""
		unbound.ReleasePoolDigest = ""
		unbound.SendableRegistryDigest = ""
		unbound.Digest = ""
		unboundDigest, err := ActorStateDescriptorDigestV1(unbound)
		if err != nil {
			return err
		}
		derived, err := releasederive.DeriveReleaseDescriptorV1(
			releasederive.OwnershipTree{
				Kind:            releasederive.NodeOwnedRuntime,
				ShapeKey:        "actor.state." + unboundDigest,
				RuntimeActionID: "actor.state.direct-drop.v1",
			},
		)
		if err != nil || derived.Root == nil ||
			derived.Root.Kind != releasecontract.DescriptorRefConcrete ||
			descriptor.ReleaseDescriptorID != derived.Root.DescriptorID {
			return fmt.Errorf("actor state descriptor release root identity is not canonical")
		}
	}
	if err := validateActorStatePrefixedSHA256V1(
		"actor state descriptor digest",
		descriptor.Digest,
		"sha256:",
	); err != nil {
		return err
	}
	digest, err := ActorStateDescriptorDigestV1(descriptor)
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

func BindActorStateDescriptorV1(
	descriptor ActorStateDescriptorV1,
	releaseDescriptorID string,
	releasePoolDigest string,
	sendableRegistryDigest string,
) (ActorStateDescriptorV1, error) {
	descriptor.ReleaseDescriptorID = strings.TrimSpace(releaseDescriptorID)
	descriptor.ReleasePoolDigest = strings.TrimSpace(releasePoolDigest)
	descriptor.SendableRegistryDigest = strings.TrimSpace(sendableRegistryDigest)
	descriptor.Digest = ""
	digest, err := ActorStateDescriptorDigestV1(descriptor)
	if err != nil {
		return ActorStateDescriptorV1{}, err
	}
	descriptor.Digest = digest
	if err := ValidateActorStateDescriptorV1(descriptor); err != nil {
		return ActorStateDescriptorV1{}, err
	}
	return descriptor, nil
}

func ActorStateDescriptorDigestV1(descriptor ActorStateDescriptorV1) (string, error) {
	payload := descriptor
	payload.Digest = ""
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func ParseActorStateDescriptorDigestV1(value string) ([32]byte, error) {
	if err := validateActorStatePrefixedSHA256V1(
		"actor state descriptor digest",
		value,
		"sha256:",
	); err != nil {
		return [32]byte{}, err
	}
	raw, err := hex.DecodeString(strings.TrimPrefix(value, "sha256:"))
	if err != nil {
		return [32]byte{}, err
	}
	var digest [32]byte
	copy(digest[:], raw)
	return digest, nil
}

func validateActorStatePrefixedSHA256V1(name, value, prefix string) error {
	if !strings.HasPrefix(value, prefix) || len(value) != len(prefix)+64 {
		return fmt.Errorf("%s %q is not %s<64 hex>", name, value, prefix)
	}
	if _, err := hex.DecodeString(strings.TrimPrefix(value, prefix)); err != nil {
		return fmt.Errorf("%s %q is invalid: %w", name, value, err)
	}
	return nil
}

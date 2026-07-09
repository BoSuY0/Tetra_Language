package actorsafety

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"tetra_language/compiler/actorwire"
	"tetra_language/compiler/internal/runtimeabi"
)

const ActorHandleContractSchemaV1 = "tetra.actors.handle-contract.v1"

var (
	ErrActorHandleForgedRawRef = errors.New(
		"actor handle contract: forged raw actor ref",
	)
	ErrActorHandleRemoteUnsupported = errors.New(
		"actor handle contract: remote actor handles are unsupported",
	)
)

type ActorHandleContractV1 struct {
	Schema      string `json:"schema"`
	ActorType   string `json:"actor_type"`
	MessageType string `json:"message_type"`
	LocalOnly   bool   `json:"local_only"`
	Generation  bool   `json:"generation"`
	Sendable    bool   `json:"sendable"`
	Domain      string `json:"domain"`
	Digest      string `json:"digest"`
}

type actorHandleContractDigestPayloadV1 struct {
	Schema      string `json:"schema"`
	ActorType   string `json:"actor_type"`
	MessageType string `json:"message_type"`
	LocalOnly   bool   `json:"local_only"`
	Generation  bool   `json:"generation"`
	Sendable    bool   `json:"sendable"`
	Domain      string `json:"domain"`
	ABIVersion  int    `json:"abi_version"`
	RefSlots    int    `json:"ref_slots"`
	Layout      string `json:"layout"`
}

func NewActorHandleContractV1(
	actorType string,
	messageType string,
	domain string,
) (ActorHandleContractV1, error) {
	contract := ActorHandleContractV1{
		Schema:      ActorHandleContractSchemaV1,
		ActorType:   strings.TrimSpace(actorType),
		MessageType: strings.TrimSpace(messageType),
		LocalOnly:   true,
		Generation:  actorABIHasPart("generation"),
		Sendable:    true,
		Domain:      strings.TrimSpace(domain),
	}
	digest, err := actorHandleContractDigest(contract)
	if err != nil {
		return ActorHandleContractV1{}, err
	}
	contract.Digest = digest
	if err := ValidateActorHandleContractV1(contract); err != nil {
		return ActorHandleContractV1{}, err
	}
	return contract, nil
}

func ValidateActorHandleContractV1(contract ActorHandleContractV1) error {
	if contract.Schema != ActorHandleContractSchemaV1 {
		return fmt.Errorf("actor handle contract: schema = %q", contract.Schema)
	}
	if strings.TrimSpace(contract.ActorType) != "actor" {
		return fmt.Errorf("actor handle contract: actor_type = %q", contract.ActorType)
	}
	if strings.TrimSpace(contract.MessageType) == "" {
		return fmt.Errorf("actor handle contract: missing message_type")
	}
	if !contract.LocalOnly {
		return fmt.Errorf(
			"actor handle contract: remote actor handles are not supported",
		)
	}
	if !contract.Generation {
		return fmt.Errorf("actor handle contract: generation is required")
	}
	if !contract.Sendable {
		return fmt.Errorf(
			"actor handle contract: sendable must be true for local actor handles",
		)
	}
	if strings.TrimSpace(contract.Domain) == "" {
		return fmt.Errorf("actor handle contract: missing domain")
	}
	want, err := actorHandleContractDigest(contract)
	if err != nil {
		return err
	}
	if contract.Digest != want {
		return fmt.Errorf("actor handle contract: digest mismatch")
	}
	return nil
}

func ValidateActorHandleRawRef(
	contract ActorHandleContractV1,
	raw uint64,
	currentGeneration uint16,
) error {
	if err := ValidateActorHandleContractV1(contract); err != nil {
		return err
	}
	parts, err := actorwire.DecodeActorRefV2(raw)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrActorHandleForgedRawRef, err)
	}
	if parts.Kind != actorwire.ActorRefLocal {
		return ErrActorHandleRemoteUnsupported
	}
	if currentGeneration != 0 {
		if err := actorwire.ValidateActorRefGeneration(raw, currentGeneration); err != nil {
			return err
		}
	}
	return nil
}

func actorHandleContractDigest(contract ActorHandleContractV1) (string, error) {
	abi := runtimeabi.ActorHandleABI()
	payload := actorHandleContractDigestPayloadV1{
		Schema:      ActorHandleContractSchemaV1,
		ActorType:   strings.TrimSpace(contract.ActorType),
		MessageType: strings.TrimSpace(contract.MessageType),
		LocalOnly:   contract.LocalOnly,
		Generation:  contract.Generation,
		Sendable:    contract.Sendable,
		Domain:      strings.TrimSpace(contract.Domain),
		ABIVersion:  abi.Version,
		RefSlots:    abi.RefSlots,
		Layout:      abi.Layout,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf(
			"actor handle contract: canonical digest payload: %w",
			err,
		)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func actorABIHasPart(part string) bool {
	for _, got := range runtimeabi.ActorHandleABI().RequiredParts {
		if got == part {
			return true
		}
	}
	return false
}

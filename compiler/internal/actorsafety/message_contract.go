package actorsafety

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const ActorMessageContractSchemaV1 = "tetra.actors.message-contract.v1"

var (
	ErrActorMessageBorrowedRequiresCopy = errors.New(
		"actor message contract: borrowed payload requires explicit copy",
	)
	ErrActorMessagePointerUnsupported = errors.New(
		"actor message contract: raw pointer payload is unsupported",
	)
	ErrActorMessageResourceRequiresMove = errors.New(
		"actor message contract: resource payload requires ownership-transfer move contract",
	)
	ErrActorMessageCallableRequiresContract = errors.New(
		"actor message contract: callable payload requires callable contract digest",
	)
	ErrActorMessageCallableUnsafeCapture = errors.New(
		"actor message contract: callable payload has unsafe capture",
	)
	ErrActorMessageHandleRequiresContract = errors.New(
		"actor message contract: actor handle payload requires typed handle contract digest",
	)
)

type ActorMessageContractSpec struct {
	MessageType               string
	PayloadShape              string
	OwnershipMode             string
	TransferKind              string
	CopyKind                  string
	ContainsBorrow            bool
	ContainsPointer           bool
	ContainsResource          bool
	ContainsCallable          bool
	CallableContractDigest    string
	ActorHandleContractDigest string
	OwnershipTransferDigest   string
	ResourceTransferContract  string
}

type ActorMessageContractV1 struct {
	Schema                    string `json:"schema"`
	MessageType               string `json:"message_type"`
	PayloadShape              string `json:"payload_shape"`
	OwnershipMode             string `json:"ownership_mode"`
	TransferKind              string `json:"transfer_kind"`
	CopyKind                  string `json:"copy_kind"`
	ContainsBorrow            bool   `json:"contains_borrow"`
	ContainsPointer           bool   `json:"contains_pointer"`
	ContainsResource          bool   `json:"contains_resource"`
	ContainsCallable          bool   `json:"contains_callable"`
	CallableContractDigest    string `json:"callable_contract_digest,omitempty"`
	ActorHandleContractDigest string `json:"actor_handle_contract_digest,omitempty"`
	OwnershipTransferDigest   string `json:"ownership_transfer_digest,omitempty"`
	ResourceTransferContract  string `json:"resource_transfer_contract,omitempty"`
	ContractDigest            string `json:"contract_digest"`
}

type actorMessageContractDigestPayloadV1 struct {
	Schema                    string `json:"schema"`
	MessageType               string `json:"message_type"`
	PayloadShape              string `json:"payload_shape"`
	OwnershipMode             string `json:"ownership_mode"`
	TransferKind              string `json:"transfer_kind"`
	CopyKind                  string `json:"copy_kind"`
	ContainsBorrow            bool   `json:"contains_borrow"`
	ContainsPointer           bool   `json:"contains_pointer"`
	ContainsResource          bool   `json:"contains_resource"`
	ContainsCallable          bool   `json:"contains_callable"`
	CallableContractDigest    string `json:"callable_contract_digest,omitempty"`
	ActorHandleContractDigest string `json:"actor_handle_contract_digest,omitempty"`
	OwnershipTransferDigest   string `json:"ownership_transfer_digest,omitempty"`
	ResourceTransferContract  string `json:"resource_transfer_contract,omitempty"`
}

func NewActorMessageContractV1(spec ActorMessageContractSpec) (ActorMessageContractV1, error) {
	contract := ActorMessageContractV1{
		Schema:                    ActorMessageContractSchemaV1,
		MessageType:               strings.TrimSpace(spec.MessageType),
		PayloadShape:              strings.TrimSpace(spec.PayloadShape),
		OwnershipMode:             strings.TrimSpace(spec.OwnershipMode),
		TransferKind:              strings.TrimSpace(spec.TransferKind),
		CopyKind:                  strings.TrimSpace(spec.CopyKind),
		ContainsBorrow:            spec.ContainsBorrow,
		ContainsPointer:           spec.ContainsPointer,
		ContainsResource:          spec.ContainsResource,
		ContainsCallable:          spec.ContainsCallable,
		CallableContractDigest:    strings.TrimSpace(spec.CallableContractDigest),
		ActorHandleContractDigest: strings.TrimSpace(spec.ActorHandleContractDigest),
		OwnershipTransferDigest:   strings.TrimSpace(spec.OwnershipTransferDigest),
		ResourceTransferContract:  strings.TrimSpace(spec.ResourceTransferContract),
	}
	digest, err := actorMessageContractDigest(contract)
	if err != nil {
		return ActorMessageContractV1{}, err
	}
	contract.ContractDigest = digest
	if err := ValidateActorMessageContractV1(contract); err != nil {
		return ActorMessageContractV1{}, err
	}
	return contract, nil
}

func ValidateActorMessageContractV1(contract ActorMessageContractV1) error {
	if contract.Schema != ActorMessageContractSchemaV1 {
		return fmt.Errorf("actor message contract: schema = %q", contract.Schema)
	}
	if strings.TrimSpace(contract.MessageType) == "" {
		return fmt.Errorf("actor message contract: missing message_type")
	}
	if strings.TrimSpace(contract.PayloadShape) == "" {
		return fmt.Errorf("actor message contract: missing payload_shape")
	}
	if strings.TrimSpace(contract.OwnershipMode) == "" {
		return fmt.Errorf("actor message contract: missing ownership_mode")
	}
	if strings.TrimSpace(contract.TransferKind) == "" {
		return fmt.Errorf("actor message contract: missing transfer_kind")
	}
	if contract.ContainsPointer {
		return ErrActorMessagePointerUnsupported
	}
	if contract.ContainsBorrow && !actorMessageHasExplicitCopy(contract) {
		return ErrActorMessageBorrowedRequiresCopy
	}
	if contract.ContainsResource {
		if !actorMessageHasResourceMoveContract(contract) {
			return ErrActorMessageResourceRequiresMove
		}
	}
	if contract.ContainsCallable && !isSHA256Digest(contract.CallableContractDigest) {
		return ErrActorMessageCallableRequiresContract
	}
	if contract.PayloadShape == "actor_handle" &&
		!isSHA256Digest(contract.ActorHandleContractDigest) {
		return ErrActorMessageHandleRequiresContract
	}
	want, err := actorMessageContractDigest(contract)
	if err != nil {
		return err
	}
	if contract.ContractDigest != want {
		return fmt.Errorf("actor message contract: digest mismatch")
	}
	return nil
}

func actorMessageContractDigest(contract ActorMessageContractV1) (string, error) {
	payload := actorMessageContractDigestPayloadV1{
		Schema:                    ActorMessageContractSchemaV1,
		MessageType:               strings.TrimSpace(contract.MessageType),
		PayloadShape:              strings.TrimSpace(contract.PayloadShape),
		OwnershipMode:             strings.TrimSpace(contract.OwnershipMode),
		TransferKind:              strings.TrimSpace(contract.TransferKind),
		CopyKind:                  strings.TrimSpace(contract.CopyKind),
		ContainsBorrow:            contract.ContainsBorrow,
		ContainsPointer:           contract.ContainsPointer,
		ContainsResource:          contract.ContainsResource,
		ContainsCallable:          contract.ContainsCallable,
		CallableContractDigest:    strings.TrimSpace(contract.CallableContractDigest),
		ActorHandleContractDigest: strings.TrimSpace(contract.ActorHandleContractDigest),
		OwnershipTransferDigest:   strings.TrimSpace(contract.OwnershipTransferDigest),
		ResourceTransferContract:  strings.TrimSpace(contract.ResourceTransferContract),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("actor message contract: canonical digest payload: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func actorMessageHasExplicitCopy(contract ActorMessageContractV1) bool {
	return contract.TransferKind == "copy" && contract.CopyKind == "explicit_copy"
}

func actorMessageHasResourceMoveContract(contract ActorMessageContractV1) bool {
	if contract.TransferKind != "move" && contract.TransferKind != "zero_copy_move" {
		return false
	}
	return isSHA256Digest(contract.OwnershipTransferDigest) &&
		strings.TrimSpace(contract.ResourceTransferContract) != ""
}

func isSHA256Digest(value string) bool {
	const prefix = "sha256:"
	if !strings.HasPrefix(value, prefix) {
		return false
	}
	hexPart := strings.TrimPrefix(value, prefix)
	if len(hexPart) != 64 {
		return false
	}
	_, err := hex.DecodeString(hexPart)
	return err == nil
}

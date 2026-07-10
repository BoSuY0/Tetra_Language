package plir

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/semantics"
)

const unsupportedSchemaV1 = "tetra.plir." +
	"release-lifecycle-unsupported.v1"

const controlFlowReasonV1 = semantics.ReleaseLifecycleUnsupportedControlFlowV1

const aggregateTransferReasonV1 = semantics.ReleaseLifecycleUnsupportedAggregateTransferV1

const cleanupFrameReasonV1 = semantics.ReleaseLifecycleUnsupportedCleanupFrameV1

const ReleaseLifecycleUnsupportedSchemaV1 = unsupportedSchemaV1

const ReleaseLifecycleUnsupportedControlFlowReasonV1 = controlFlowReasonV1

const ReleaseLifecycleUnsupportedAggregateTransferReasonV1 = aggregateTransferReasonV1

const ReleaseLifecycleUnsupportedCleanupFrameReasonV1 = cleanupFrameReasonV1

const releaseLifecycleUnsupportedDigestPrefixV1 = "release-lifecycle-unsupported:sha256:"

type ReleaseLifecycleUnsupportedV1 struct {
	Schema         string `json:"schema"`
	Reason         string `json:"reason"`
	FunctionID     string `json:"function_id,omitempty"`
	ContractDigest string `json:"contract_digest,omitempty"`
	Digest         string `json:"digest"`
}

func BindReleaseLifecycleUnsupportedV1(
	marker *ReleaseLifecycleUnsupportedV1,
	functionID string,
	contractDigest string,
) (*ReleaseLifecycleUnsupportedV1, error) {
	if err := ValidateReleaseLifecycleUnsupportedV1(marker); err != nil {
		return nil, err
	}
	if strings.TrimSpace(functionID) == "" {
		return nil, fmt.Errorf("release lifecycle unsupported function id is empty")
	}
	if !strings.HasPrefix(contractDigest, "sha256:") {
		return nil, fmt.Errorf(
			"release lifecycle unsupported contract digest %q is invalid",
			contractDigest,
		)
	}
	out := *marker
	out.FunctionID = functionID
	out.ContractDigest = contractDigest
	digest, err := releaseLifecycleUnsupportedDigestV1(out)
	if err != nil {
		return nil, err
	}
	out.Digest = digest
	return &out, nil
}

func NewReleaseLifecycleUnsupportedControlFlowV1() (
	*ReleaseLifecycleUnsupportedV1,
	error,
) {
	return newReleaseLifecycleUnsupportedV1(
		ReleaseLifecycleUnsupportedControlFlowReasonV1,
	)
}

func NewReleaseLifecycleUnsupportedAggregateTransferV1() (
	*ReleaseLifecycleUnsupportedV1,
	error,
) {
	return newReleaseLifecycleUnsupportedV1(
		ReleaseLifecycleUnsupportedAggregateTransferReasonV1,
	)
}

func NewReleaseLifecycleUnsupportedCleanupFrameV1() (
	*ReleaseLifecycleUnsupportedV1,
	error,
) {
	return newReleaseLifecycleUnsupportedV1(
		ReleaseLifecycleUnsupportedCleanupFrameReasonV1,
	)
}

func newReleaseLifecycleUnsupportedV1(
	reason string,
) (*ReleaseLifecycleUnsupportedV1, error) {
	marker := ReleaseLifecycleUnsupportedV1{
		Schema: ReleaseLifecycleUnsupportedSchemaV1,
		Reason: reason,
	}
	digest, err := releaseLifecycleUnsupportedDigestV1(marker)
	if err != nil {
		return nil, err
	}
	marker.Digest = digest
	return &marker, nil
}

func ValidateReleaseLifecycleUnsupportedV1(
	marker *ReleaseLifecycleUnsupportedV1,
) error {
	if marker == nil {
		return nil
	}
	if marker.Schema != ReleaseLifecycleUnsupportedSchemaV1 {
		return fmt.Errorf(
			"release lifecycle unsupported schema %q, want %q",
			marker.Schema,
			ReleaseLifecycleUnsupportedSchemaV1,
		)
	}
	switch marker.Reason {
	case ReleaseLifecycleUnsupportedControlFlowReasonV1,
		ReleaseLifecycleUnsupportedAggregateTransferReasonV1,
		ReleaseLifecycleUnsupportedCleanupFrameReasonV1:
	default:
		return fmt.Errorf(
			"release lifecycle unsupported reason %q is not recognized",
			marker.Reason,
		)
	}
	if !strings.HasPrefix(
		marker.Digest,
		releaseLifecycleUnsupportedDigestPrefixV1,
	) {
		return fmt.Errorf(
			"release lifecycle unsupported digest %q has invalid prefix",
			marker.Digest,
		)
	}
	want, err := releaseLifecycleUnsupportedDigestV1(*marker)
	if err != nil {
		return err
	}
	if marker.Digest != want {
		return fmt.Errorf(
			"release lifecycle unsupported digest %q, want %q",
			marker.Digest,
			want,
		)
	}
	return nil
}

func releaseLifecycleUnsupportedDigestV1(
	marker ReleaseLifecycleUnsupportedV1,
) (string, error) {
	payload := struct {
		Schema         string `json:"schema"`
		Reason         string `json:"reason"`
		FunctionID     string `json:"function_id,omitempty"`
		ContractDigest string `json:"contract_digest,omitempty"`
	}{
		Schema:         marker.Schema,
		Reason:         marker.Reason,
		FunctionID:     marker.FunctionID,
		ContractDigest: marker.ContractDigest,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf(
			"release lifecycle unsupported digest payload: %w",
			err,
		)
	}
	sum := sha256.Sum256(raw)
	return releaseLifecycleUnsupportedDigestPrefixV1 +
		hex.EncodeToString(sum[:]), nil
}

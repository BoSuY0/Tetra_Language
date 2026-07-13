package callabi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

const OwnerTokenABIContractSchemaV1 = "tetra.owner-token-abi.v1"

const OwnerTokenNoParamV1 = -1

const OwnerTokenLaneLimitV1 = 16 * 1024

type OwnerTokenLaneSiteV1 string

const (
	OwnerTokenLaneSiteParamV1  OwnerTokenLaneSiteV1 = "param"
	OwnerTokenLaneSiteResultV1 OwnerTokenLaneSiteV1 = "result"
	OwnerTokenLaneSiteInoutV1  OwnerTokenLaneSiteV1 = "inout"
	OwnerTokenLaneSiteErrorV1  OwnerTokenLaneSiteV1 = "error"
)

type OwnerTokenLaneKindV1 string

const (
	OwnerTokenLaneAuthorityV1  OwnerTokenLaneKindV1 = "authority"
	OwnerTokenLaneProvenanceV1 OwnerTokenLaneKindV1 = "provenance"
	OwnerTokenLaneDropStateV1  OwnerTokenLaneKindV1 = "drop_state"
)

type OwnerTokenLaneV1 struct {
	Site       OwnerTokenLaneSiteV1 `json:"site"`
	ParamIndex int                  `json:"param_index"`
	LeafPath   string               `json:"leaf_path"`
	Kind       OwnerTokenLaneKindV1 `json:"kind"`
	StateWord  uint32               `json:"state_word,omitempty"`
}

type OwnerTokenABIContractV1 struct {
	Schema string             `json:"schema"`
	Lanes  []OwnerTokenLaneV1 `json:"lanes,omitempty"`
	Digest string             `json:"digest"`
}

type ownerTokenABIDigestPayloadV1 struct {
	Schema string             `json:"schema"`
	Lanes  []OwnerTokenLaneV1 `json:"lanes,omitempty"`
}

func NewOwnerTokenABIContractV1(
	lanes []OwnerTokenLaneV1,
) (OwnerTokenABIContractV1, error) {
	if err := validateOwnerTokenLaneCountV1(len(lanes)); err != nil {
		return OwnerTokenABIContractV1{}, err
	}
	canonical, err := canonicalOwnerTokenLanesV1(lanes)
	if err != nil {
		return OwnerTokenABIContractV1{}, err
	}
	contract := OwnerTokenABIContractV1{
		Schema: OwnerTokenABIContractSchemaV1,
		Lanes:  canonical,
	}
	contract.Digest, err = ownerTokenABIContractDigestV1(contract)
	if err != nil {
		return OwnerTokenABIContractV1{}, err
	}
	return contract, nil
}

func ValidateOwnerTokenABIContractV1(contract OwnerTokenABIContractV1) error {
	if contract.Schema != OwnerTokenABIContractSchemaV1 {
		return fmt.Errorf(
			"callabi: owner token contract schema = %q",
			contract.Schema,
		)
	}
	if err := validateOwnerTokenLaneCountV1(len(contract.Lanes)); err != nil {
		return err
	}
	canonical, err := canonicalOwnerTokenLanesV1(contract.Lanes)
	if err != nil {
		return err
	}
	if !sameOwnerTokenLanesV1(contract.Lanes, canonical) {
		return fmt.Errorf("callabi: owner token contract lanes are not canonical")
	}
	want, err := ownerTokenABIContractDigestV1(contract)
	if err != nil {
		return err
	}
	if contract.Digest != want {
		return fmt.Errorf("callabi: owner token contract digest mismatch")
	}
	return nil
}

func canonicalOwnerTokenLanesV1(
	lanes []OwnerTokenLaneV1,
) ([]OwnerTokenLaneV1, error) {
	if err := validateOwnerTokenLaneCountV1(len(lanes)); err != nil {
		return nil, err
	}
	out := append([]OwnerTokenLaneV1(nil), lanes...)
	for i, lane := range out {
		if err := validateOwnerTokenLaneV1(lane); err != nil {
			return nil, fmt.Errorf("callabi: owner token lane %d: %w", i, err)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return ownerTokenLaneLessV1(out[i], out[j])
	})
	for i := 1; i < len(out); i++ {
		if out[i] == out[i-1] {
			return nil, fmt.Errorf(
				"callabi: duplicate owner token lane %s",
				ownerTokenLaneKeyV1(out[i]),
			)
		}
	}
	return out, nil
}

func validateOwnerTokenLaneCountV1(count int) error {
	if count > OwnerTokenLaneLimitV1 {
		return fmt.Errorf(
			"callabi: owner token lane count %d exceeds hard limit %d",
			count,
			OwnerTokenLaneLimitV1,
		)
	}
	return nil
}

func validateOwnerTokenLaneV1(lane OwnerTokenLaneV1) error {
	switch lane.Site {
	case OwnerTokenLaneSiteParamV1, OwnerTokenLaneSiteInoutV1:
		if lane.ParamIndex < 0 {
			return fmt.Errorf("param index = %d, want non-negative", lane.ParamIndex)
		}
	case OwnerTokenLaneSiteResultV1, OwnerTokenLaneSiteErrorV1:
		if lane.ParamIndex != OwnerTokenNoParamV1 {
			return fmt.Errorf(
				"site %q requires no param index (%d)",
				lane.Site,
				OwnerTokenNoParamV1,
			)
		}
	default:
		return fmt.Errorf("unsupported site %q", lane.Site)
	}
	switch lane.Kind {
	case OwnerTokenLaneAuthorityV1, OwnerTokenLaneProvenanceV1:
		if lane.StateWord != 0 {
			return fmt.Errorf(
				"owner-token lane kind %q must not carry state word %d",
				lane.Kind,
				lane.StateWord,
			)
		}
	case OwnerTokenLaneDropStateV1:
		if lane.LeafPath != "" {
			return fmt.Errorf(
				"drop-state lane must not carry leaf path %q",
				lane.LeafPath,
			)
		}
	default:
		return fmt.Errorf("unsupported kind %q", lane.Kind)
	}
	if !isCanonicalOwnerTokenLeafPathV1(lane.LeafPath) {
		return fmt.Errorf("non-canonical leaf path %q", lane.LeafPath)
	}
	return nil
}

func isCanonicalOwnerTokenLeafPathV1(path string) bool {
	if path == "" {
		return true
	}
	return !strings.HasPrefix(path, ".") &&
		!strings.HasSuffix(path, ".") &&
		!strings.Contains(path, "..") &&
		strings.IndexFunc(path, unicode.IsSpace) < 0
}

func ownerTokenLaneLessV1(left, right OwnerTokenLaneV1) bool {
	leftRank := ownerTokenLaneSiteRankV1(left.Site)
	rightRank := ownerTokenLaneSiteRankV1(right.Site)
	if leftRank != rightRank {
		return leftRank < rightRank
	}
	if left.ParamIndex != right.ParamIndex {
		return left.ParamIndex < right.ParamIndex
	}
	if left.LeafPath != right.LeafPath {
		return left.LeafPath < right.LeafPath
	}
	if left.Kind != right.Kind {
		return left.Kind < right.Kind
	}
	return left.StateWord < right.StateWord
}

func ownerTokenLaneSiteRankV1(site OwnerTokenLaneSiteV1) int {
	switch site {
	case OwnerTokenLaneSiteParamV1:
		return 0
	case OwnerTokenLaneSiteResultV1:
		return 1
	case OwnerTokenLaneSiteInoutV1:
		return 2
	case OwnerTokenLaneSiteErrorV1:
		return 3
	default:
		return 4
	}
}

func ownerTokenLaneKeyV1(lane OwnerTokenLaneV1) string {
	return fmt.Sprintf(
		"%s:%d:%s:%s:%d",
		lane.Site,
		lane.ParamIndex,
		lane.LeafPath,
		lane.Kind,
		lane.StateWord,
	)
}

func sameOwnerTokenLanesV1(left, right []OwnerTokenLaneV1) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func ownerTokenABIContractDigestV1(
	contract OwnerTokenABIContractV1,
) (string, error) {
	payload := ownerTokenABIDigestPayloadV1{
		Schema: OwnerTokenABIContractSchemaV1,
		Lanes:  append([]OwnerTokenLaneV1(nil), contract.Lanes...),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("callabi: owner token digest payload: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

package policy

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	PrivacyDescriptorBytesV1             = 128
	PrivacyDescriptorAlignmentV1         = 16
	RemotePrivacyEnvelopeBytesV1         = 80
	ConsentTokenBytesV1                  = 16
	ConsentTokenAlignmentV1              = 8
	PrivacyTokenRecordBytesV1            = 256
	PrivacyTokenRecordAlignmentV1        = 64
	PrivacyProvenanceFanoutMaxV1         = 16
	PrivacyProvenanceDepthMaxV1          = 64
	PrivacyProvenanceModuleNodesMaxV1    = 65536
	PrivacyProvenanceFunctionNodesMaxV1  = 4096
	PrivacyProvenanceRuntimeNodesMaxV1   = 65536
	PrivacyProvenanceRuntimeStorageMaxV1 = 8 * 1024 * 1024
	PrivacyPolicyShardCountV1            = 64
	PrivacyPolicySlotsPerShardV1         = 64
	PrivacyPolicyLiveTokensMaxV1         = 4096
	PrivacyPolicyTokenStorageBytesV1     = PrivacyPolicyLiveTokensMaxV1 * PrivacyTokenRecordBytesV1
	PrivacyPolicyAuditEventsMaxV1        = 4096
	PrivacyPolicyIssuanceRequestsMaxV1   = 128
	PrivacyTokenTTLMinNSV1               = 1_000_000
	PrivacyTokenTTLMaxNSV1               = 300_000_000_000
	RemoteMessageValueBytesMaxV1         = 65456
	RemoteSpawnStateBytesMaxV1           = 65136
)

const (
	PrivacyPurposeRegistrySHA256V1 = runtimeabi.PrivacyPurposeRegistrySHA256V1
	PrivacySinkPolicySHA256V1      = runtimeabi.PrivacySinkPolicySHA256V1
)

type PrivacyFailureCodeV1 uint16

const (
	PrivacyClassDeniedCodeV1       PrivacyFailureCodeV1 = 0x5201
	PrivacyPurposeDeniedCodeV1     PrivacyFailureCodeV1 = 0x5202
	PrivacyProvenanceUnknownCodeV1 PrivacyFailureCodeV1 = 0x5203
	PrivacyTokenUnknownCodeV1      PrivacyFailureCodeV1 = 0x5204
	PrivacyTokenExpiredCodeV1      PrivacyFailureCodeV1 = 0x5205
	PrivacyTokenRevokedCodeV1      PrivacyFailureCodeV1 = 0x5206
	PrivacyTokenConsumedCodeV1     PrivacyFailureCodeV1 = 0x5207
	PrivacyTokenBindingCodeV1      PrivacyFailureCodeV1 = 0x5208
	PrivacyPolicyEpochCodeV1       PrivacyFailureCodeV1 = 0x5209
	PrivacyTokenLimitCodeV1        PrivacyFailureCodeV1 = 0x520a
	PrivacyEntropyCodeV1           PrivacyFailureCodeV1 = 0x520b
	PrivacySinkDeniedCodeV1        PrivacyFailureCodeV1 = 0x520c
	PrivacyRegistryMismatchCodeV1  PrivacyFailureCodeV1 = 0x520d
	PrivacyProvenanceLimitCodeV1   PrivacyFailureCodeV1 = 0x520e
	PrivacyAuditUnavailableCodeV1  PrivacyFailureCodeV1 = 0x520f
)

type PrivacyFailureV1 struct {
	Code PrivacyFailureCodeV1
	Name string
}

func (e *PrivacyFailureV1) Error() string {
	return fmt.Sprintf("%s (0x%04x)", e.Name, uint16(e.Code))
}

var (
	ErrPrivacyClassDeniedV1 = &PrivacyFailureV1{
		PrivacyClassDeniedCodeV1,
		"PRIVACY_CLASS_DENIED",
	}
	ErrPrivacyPurposeDeniedV1 = &PrivacyFailureV1{
		PrivacyPurposeDeniedCodeV1,
		"PRIVACY_PURPOSE_DENIED",
	}
	ErrPrivacyProvenanceUnknownV1 = &PrivacyFailureV1{
		PrivacyProvenanceUnknownCodeV1,
		"PRIVACY_PROVENANCE_UNKNOWN",
	}
	ErrPrivacyTokenUnknownV1 = &PrivacyFailureV1{
		PrivacyTokenUnknownCodeV1,
		"PRIVACY_TOKEN_UNKNOWN",
	}
	ErrPrivacyTokenExpiredV1 = &PrivacyFailureV1{
		PrivacyTokenExpiredCodeV1,
		"PRIVACY_TOKEN_EXPIRED",
	}
	ErrPrivacyTokenRevokedV1 = &PrivacyFailureV1{
		PrivacyTokenRevokedCodeV1,
		"PRIVACY_TOKEN_REVOKED",
	}
	ErrPrivacyTokenConsumedV1 = &PrivacyFailureV1{
		PrivacyTokenConsumedCodeV1,
		"PRIVACY_TOKEN_CONSUMED",
	}
	ErrPrivacyTokenBindingV1 = &PrivacyFailureV1{
		PrivacyTokenBindingCodeV1,
		"PRIVACY_TOKEN_BINDING",
	}
	ErrPrivacyPolicyEpochV1 = &PrivacyFailureV1{
		PrivacyPolicyEpochCodeV1,
		"PRIVACY_POLICY_EPOCH",
	}
	ErrPrivacyTokenLimitV1 = &PrivacyFailureV1{
		PrivacyTokenLimitCodeV1,
		"PRIVACY_TOKEN_LIMIT",
	}
	ErrPrivacyEntropyV1    = &PrivacyFailureV1{PrivacyEntropyCodeV1, "PRIVACY_ENTROPY"}
	ErrPrivacySinkDeniedV1 = &PrivacyFailureV1{
		PrivacySinkDeniedCodeV1,
		"PRIVACY_SINK_DENIED",
	}
	ErrPrivacyRegistryMismatchV1 = &PrivacyFailureV1{
		PrivacyRegistryMismatchCodeV1,
		"PRIVACY_REGISTRY_MISMATCH",
	}
	ErrPrivacyProvenanceLimitV1 = &PrivacyFailureV1{
		PrivacyProvenanceLimitCodeV1,
		"PRIVACY_PROVENANCE_LIMIT",
	}
	ErrPrivacyAuditUnavailableV1 = &PrivacyFailureV1{
		PrivacyAuditUnavailableCodeV1,
		"PRIVACY_AUDIT_UNAVAILABLE",
	}
	ErrPrivacyReservedPurposeV1   = errors.New("privacy purpose mask contains a reserved bit")
	ErrPrivacyPurposeIDV1         = errors.New("privacy purpose id is outside the frozen registry")
	ErrPrivacyProvenanceParentsV1 = errors.New("privacy provenance parents are not canonical")
)

type PrivacyClassV1 uint8

const (
	PrivacyPublicV1 PrivacyClassV1 = iota
	PrivacyInternalV1
	PrivacySensitiveV1
	PrivacySecretV1
	PrivacyCredentialV1
)

func (c PrivacyClassV1) Valid() bool { return c <= PrivacyCredentialV1 }

func (c PrivacyClassV1) String() string {
	switch c {
	case PrivacyPublicV1:
		return "Public"
	case PrivacyInternalV1:
		return "Internal"
	case PrivacySensitiveV1:
		return "Sensitive"
	case PrivacySecretV1:
		return "Secret"
	case PrivacyCredentialV1:
		return "Credential"
	default:
		return fmt.Sprintf("PrivacyClassV1(%d)", c)
	}
}

type PurposeMaskV1 [4]uint64

func PurposeMaskFromIDsV1(ids ...uint16) (PurposeMaskV1, error) {
	var out PurposeMaskV1
	for _, id := range ids {
		if id >= 24 {
			return PurposeMaskV1{}, ErrPrivacyPurposeIDV1
		}
		out[id/64] |= uint64(1) << (id % 64)
	}
	return out, nil
}

func MustPurposeMaskV1(ids ...uint16) PurposeMaskV1 {
	out, err := PurposeMaskFromIDsV1(ids...)
	if err != nil {
		panic(err)
	}
	return out
}

func (m PurposeMaskV1) Validate() error {
	if m[0]&^uint64((1<<24)-1) != 0 || m[1] != 0 || m[2] != 0 || m[3] != 0 {
		return ErrPrivacyReservedPurposeV1
	}
	return nil
}

func (m PurposeMaskV1) Contains(id uint16) bool {
	return id < 256 && m[id/64]&(uint64(1)<<(id%64)) != 0
}

func (m PurposeMaskV1) IsEmpty() bool {
	return m[0]|m[1]|m[2]|m[3] == 0
}

func (m PurposeMaskV1) Intersect(other PurposeMaskV1) PurposeMaskV1 {
	return PurposeMaskV1{m[0] & other[0], m[1] & other[1], m[2] & other[2], m[3] & other[3]}
}

func (m PurposeMaskV1) BytesBE() []byte {
	out := make([]byte, 32)
	for i, word := range m {
		binary.BigEndian.PutUint64(out[i*8:(i+1)*8], word)
	}
	return out
}

func purposeMaskFromBytesBEV1(raw []byte) (PurposeMaskV1, error) {
	if len(raw) != 32 {
		return PurposeMaskV1{}, fmt.Errorf("privacy purpose mask bytes = %d, want 32", len(raw))
	}
	var out PurposeMaskV1
	for i := range out {
		out[i] = binary.BigEndian.Uint64(raw[i*8 : (i+1)*8])
	}
	if err := out.Validate(); err != nil {
		return PurposeMaskV1{}, err
	}
	return out, nil
}

type PrivacyValueV1 struct {
	Class      PrivacyClassV1
	Flags      uint8
	Purposes   PurposeMaskV1
	Provenance [32]byte
}

func JoinPrivacyValueV1(left, right PrivacyValueV1) PrivacyValueV1 {
	class := left.Class
	if right.Class > class {
		class = right.Class
	}
	return PrivacyValueV1{
		Class:      class,
		Flags:      left.Flags | right.Flags,
		Purposes:   left.Purposes.Intersect(right.Purposes),
		Provenance: joinPrivacyProvenanceDigestsV1(left.Provenance, right.Provenance),
	}
}

func joinPrivacyProvenanceDigestsV1(left, right [32]byte) [32]byte {
	if left == ([32]byte{}) {
		return right
	}
	if right == ([32]byte{}) || left == right {
		return left
	}
	parents := [][32]byte{left, right}
	sort.Slice(
		parents,
		func(i, j int) bool { return bytes.Compare(parents[i][:], parents[j][:]) < 0 },
	)
	h := sha256.New()
	h.Write([]byte("tetra.privacy.provenance-union.v1\x00"))
	h.Write(parents[0][:])
	h.Write(parents[1][:])
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

const (
	PrivacyDescriptorDynamicV1      uint8 = 1
	PrivacyDescriptorImplicitFlowV1 uint8 = 2
	PrivacyDescriptorDeclassifiedV1 uint8 = 4
	privacyDescriptorAllowedFlagsV1       = PrivacyDescriptorDynamicV1 | PrivacyDescriptorImplicitFlowV1 | PrivacyDescriptorDeclassifiedV1
	RemotePrivacyDynamicV1          uint8 = 1
	RemotePrivacyImplicitFlowV1     uint8 = 2
	remotePrivacyAllowedFlagsV1           = RemotePrivacyDynamicV1 | RemotePrivacyImplicitFlowV1
)

type PrivacyDescriptorV1 struct {
	Class            PrivacyClassV1
	Flags            uint8
	Purposes         PurposeMaskV1
	SubjectID        [16]byte
	ProvenanceDigest [32]byte
	SinkPolicyDigest [32]byte
}

func (d PrivacyDescriptorV1) Validate() error {
	if !d.Class.Valid() {
		return ErrPrivacyClassDeniedV1
	}
	if d.Flags&^privacyDescriptorAllowedFlagsV1 != 0 {
		return fmt.Errorf("privacy descriptor has unsupported flags 0x%02x", d.Flags)
	}
	if err := d.Purposes.Validate(); err != nil {
		return err
	}
	if zero16V1(d.SubjectID) {
		return ErrPrivacyTokenBindingV1
	}
	if d.ProvenanceDigest == ([32]byte{}) {
		return ErrPrivacyProvenanceUnknownV1
	}
	if d.SinkPolicyDigest != PrivacySinkPolicyDigestBytesV1() {
		return ErrPrivacyRegistryMismatchV1
	}
	return nil
}

func (d PrivacyDescriptorV1) MarshalBinary() ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	out := make([]byte, PrivacyDescriptorBytesV1)
	binary.LittleEndian.PutUint16(out[0:2], 1)
	out[2] = byte(d.Class)
	out[3] = d.Flags
	binary.LittleEndian.PutUint32(out[4:8], 1)
	for i, word := range d.Purposes {
		binary.LittleEndian.PutUint64(out[8+i*8:16+i*8], word)
	}
	copy(out[40:56], d.SubjectID[:])
	copy(out[56:88], d.ProvenanceDigest[:])
	copy(out[88:120], d.SinkPolicyDigest[:])
	return out, nil
}

func ParsePrivacyDescriptorV1(raw []byte) (PrivacyDescriptorV1, error) {
	if len(raw) != PrivacyDescriptorBytesV1 {
		return PrivacyDescriptorV1{}, fmt.Errorf(
			"privacy descriptor bytes = %d, want %d",
			len(raw),
			PrivacyDescriptorBytesV1,
		)
	}
	if binary.LittleEndian.Uint16(raw[0:2]) != 1 || binary.LittleEndian.Uint32(raw[4:8]) != 1 {
		return PrivacyDescriptorV1{}, ErrPrivacyRegistryMismatchV1
	}
	if !allZeroV1(raw[120:128]) {
		return PrivacyDescriptorV1{}, fmt.Errorf("privacy descriptor reserved bytes are nonzero")
	}
	var out PrivacyDescriptorV1
	out.Class = PrivacyClassV1(raw[2])
	out.Flags = raw[3]
	for i := range out.Purposes {
		out.Purposes[i] = binary.LittleEndian.Uint64(raw[8+i*8 : 16+i*8])
	}
	copy(out.SubjectID[:], raw[40:56])
	copy(out.ProvenanceDigest[:], raw[56:88])
	copy(out.SinkPolicyDigest[:], raw[88:120])
	if err := out.Validate(); err != nil {
		return PrivacyDescriptorV1{}, err
	}
	return out, nil
}

type ProvenanceKindV1 uint16

const (
	ProvenanceSourceV1           ProvenanceKindV1 = 1
	ProvenanceTransformV1        ProvenanceKindV1 = 2
	ProvenanceJoinV1             ProvenanceKindV1 = 3
	ProvenanceRemoteImportV1     ProvenanceKindV1 = 4
	ProvenanceTrustedRedactionV1 ProvenanceKindV1 = 5
	ProvenanceImplicitFlowV1     uint8            = 1
	ProvenanceDynamicV1          uint8            = 2
)

type ProvenanceNodeV1 struct {
	Kind                 ProvenanceKindV1
	Class                PrivacyClassV1
	Flags                uint8
	Purposes             PurposeMaskV1
	SubjectID            [16]byte
	OperationID          uint32
	SourceLocationDigest [32]byte
	Parents              [][32]byte
	Depth                uint16
}

func (n ProvenanceNodeV1) canonicalParentsV1() ([][32]byte, error) {
	parents := append([][32]byte(nil), n.Parents...)
	sort.Slice(
		parents,
		func(i, j int) bool { return bytes.Compare(parents[i][:], parents[j][:]) < 0 },
	)
	for i, parent := range parents {
		if parent == ([32]byte{}) {
			return nil, ErrPrivacyProvenanceParentsV1
		}
		if i > 0 && parent == parents[i-1] {
			return nil, ErrPrivacyProvenanceParentsV1
		}
	}
	return parents, nil
}

func (n ProvenanceNodeV1) ValidateV1() error {
	if !n.Class.Valid() {
		return ErrPrivacyClassDeniedV1
	}
	if n.Flags&^(ProvenanceImplicitFlowV1|ProvenanceDynamicV1) != 0 {
		return fmt.Errorf("privacy provenance has unsupported flags 0x%02x", n.Flags)
	}
	if err := n.Purposes.Validate(); err != nil {
		return err
	}
	if zero16V1(n.SubjectID) {
		return ErrPrivacyTokenBindingV1
	}
	if n.SourceLocationDigest == ([32]byte{}) {
		return ErrPrivacyProvenanceUnknownV1
	}
	if n.Depth < 1 || n.Depth > PrivacyProvenanceDepthMaxV1 ||
		len(n.Parents) > PrivacyProvenanceFanoutMaxV1 {
		return ErrPrivacyProvenanceLimitV1
	}
	parents, err := n.canonicalParentsV1()
	if err != nil {
		return err
	}
	switch n.Kind {
	case ProvenanceSourceV1:
		if len(parents) != 0 || n.OperationID != 0 {
			return ErrPrivacyProvenanceParentsV1
		}
	case ProvenanceTransformV1, ProvenanceRemoteImportV1:
		if len(parents) != 1 || n.OperationID != 0 {
			return ErrPrivacyProvenanceParentsV1
		}
	case ProvenanceJoinV1:
		if len(parents) < 2 || len(parents) > PrivacyProvenanceFanoutMaxV1 || n.OperationID != 0 {
			return ErrPrivacyProvenanceParentsV1
		}
	case ProvenanceTrustedRedactionV1:
		if len(parents) != 1 || n.OperationID == 0 {
			return ErrPrivacyProvenanceParentsV1
		}
	default:
		return fmt.Errorf("unknown privacy provenance kind %d", n.Kind)
	}
	return nil
}

func (n ProvenanceNodeV1) DigestV1() ([32]byte, []byte, error) {
	if err := n.ValidateV1(); err != nil {
		return [32]byte{}, nil, err
	}
	parents, _ := n.canonicalParentsV1()
	var preimage bytes.Buffer
	preimage.WriteString("tetra.privacy.provenance.v1\x00")
	_ = binary.Write(&preimage, binary.BigEndian, uint16(n.Kind))
	preimage.WriteByte(byte(n.Class))
	preimage.WriteByte(n.Flags)
	preimage.Write(n.Purposes.BytesBE())
	preimage.Write(n.SubjectID[:])
	_ = binary.Write(&preimage, binary.BigEndian, n.OperationID)
	preimage.Write(n.SourceLocationDigest[:])
	_ = binary.Write(&preimage, binary.BigEndian, uint16(len(parents)))
	_ = binary.Write(&preimage, binary.BigEndian, uint16(0))
	for _, parent := range parents {
		preimage.Write(parent[:])
	}
	raw := preimage.Bytes()
	return sha256.Sum256(raw), append([]byte(nil), raw...), nil
}

type ProvenanceParentV1 struct {
	Digest [32]byte
	Depth  uint16
}

type ProvenanceJoinRequestV1 struct {
	Class                PrivacyClassV1
	Flags                uint8
	Purposes             PurposeMaskV1
	SubjectID            [16]byte
	SourceLocationDigest [32]byte
	Parents              []ProvenanceParentV1
}

type ProvenanceJoinResultV1 struct {
	Root  [32]byte
	Depth uint16
	Nodes []ProvenanceNodeV1
}

func BuildBalancedProvenanceJoinV1(
	request ProvenanceJoinRequestV1,
	nodeBudget int,
) (ProvenanceJoinResultV1, error) {
	if nodeBudget < 1 || len(request.Parents) < 2 ||
		len(request.Parents) > PrivacyProvenanceModuleNodesMaxV1 {
		return ProvenanceJoinResultV1{}, ErrPrivacyProvenanceLimitV1
	}
	if nodeBudget > PrivacyProvenanceFunctionNodesMaxV1 {
		nodeBudget = PrivacyProvenanceFunctionNodesMaxV1
	}
	parents := append([]ProvenanceParentV1(nil), request.Parents...)
	sort.Slice(
		parents,
		func(i, j int) bool { return bytes.Compare(parents[i].Digest[:], parents[j].Digest[:]) < 0 },
	)
	for i, parent := range parents {
		if parent.Digest == ([32]byte{}) || parent.Depth < 1 ||
			parent.Depth > PrivacyProvenanceDepthMaxV1 ||
			i > 0 && parent.Digest == parents[i-1].Digest {
			return ProvenanceJoinResultV1{}, ErrPrivacyProvenanceParentsV1
		}
	}
	result := ProvenanceJoinResultV1{}
	for len(parents) > 1 {
		next := make(
			[]ProvenanceParentV1,
			0,
			(len(parents)+PrivacyProvenanceFanoutMaxV1-1)/PrivacyProvenanceFanoutMaxV1,
		)
		for start := 0; start < len(parents); {
			remaining := len(parents) - start
			width := PrivacyProvenanceFanoutMaxV1
			if remaining < width {
				width = remaining
			}
			if width == 1 {
				next = append(next, parents[start])
				start++
				continue
			}
			if len(result.Nodes) >= nodeBudget {
				return ProvenanceJoinResultV1{}, ErrPrivacyProvenanceLimitV1
			}
			chunk := parents[start : start+width]
			parentDigests := make([][32]byte, len(chunk))
			maxDepth := uint16(0)
			for i, parent := range chunk {
				parentDigests[i] = parent.Digest
				if parent.Depth > maxDepth {
					maxDepth = parent.Depth
				}
			}
			node := ProvenanceNodeV1{
				Kind:                 ProvenanceJoinV1,
				Class:                request.Class,
				Flags:                request.Flags,
				Purposes:             request.Purposes,
				SubjectID:            request.SubjectID,
				SourceLocationDigest: request.SourceLocationDigest,
				Parents:              parentDigests,
				Depth:                maxDepth + 1,
			}
			digest, _, err := node.DigestV1()
			if err != nil {
				return ProvenanceJoinResultV1{}, err
			}
			result.Nodes = append(result.Nodes, node)
			next = append(next, ProvenanceParentV1{Digest: digest, Depth: node.Depth})
			start += width
		}
		parents = next
	}
	result.Root = parents[0].Digest
	result.Depth = parents[0].Depth
	return result, nil
}

type RemotePrivacyEnvelopeV1 struct {
	Class            PrivacyClassV1
	Flags            uint8
	Purposes         PurposeMaskV1
	ProvenanceDigest [32]byte
}

func (e RemotePrivacyEnvelopeV1) Validate() error {
	if !e.Class.Valid() || e.Class == PrivacyCredentialV1 {
		return ErrPrivacyClassDeniedV1
	}
	if e.Flags&^remotePrivacyAllowedFlagsV1 != 0 {
		return fmt.Errorf("remote privacy envelope has unsupported flags 0x%02x", e.Flags)
	}
	if err := e.Purposes.Validate(); err != nil {
		return err
	}
	if e.Purposes.IsEmpty() || !e.Purposes.Contains(11) {
		return ErrPrivacyPurposeDeniedV1
	}
	if e.ProvenanceDigest == ([32]byte{}) {
		return ErrPrivacyProvenanceUnknownV1
	}
	return nil
}

func (e RemotePrivacyEnvelopeV1) MarshalBinary() ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	out := make([]byte, RemotePrivacyEnvelopeBytesV1)
	binary.BigEndian.PutUint16(out[0:2], 1)
	out[2] = byte(e.Class)
	out[3] = e.Flags
	binary.BigEndian.PutUint32(out[4:8], 1)
	copy(out[8:40], e.Purposes.BytesBE())
	copy(out[40:72], e.ProvenanceDigest[:])
	return out, nil
}

func ParseRemotePrivacyEnvelopeV1(raw []byte) (RemotePrivacyEnvelopeV1, error) {
	if len(raw) != RemotePrivacyEnvelopeBytesV1 {
		return RemotePrivacyEnvelopeV1{}, fmt.Errorf(
			"remote privacy envelope bytes = %d, want %d",
			len(raw),
			RemotePrivacyEnvelopeBytesV1,
		)
	}
	if binary.BigEndian.Uint16(raw[0:2]) != 1 || binary.BigEndian.Uint32(raw[4:8]) != 1 {
		return RemotePrivacyEnvelopeV1{}, ErrPrivacyRegistryMismatchV1
	}
	if !allZeroV1(raw[72:80]) {
		return RemotePrivacyEnvelopeV1{}, fmt.Errorf(
			"remote privacy envelope reserved bytes are nonzero",
		)
	}
	purposes, err := purposeMaskFromBytesBEV1(raw[8:40])
	if err != nil {
		return RemotePrivacyEnvelopeV1{}, err
	}
	out := RemotePrivacyEnvelopeV1{Class: PrivacyClassV1(raw[2]), Flags: raw[3], Purposes: purposes}
	copy(out.ProvenanceDigest[:], raw[40:72])
	if err := out.Validate(); err != nil {
		return RemotePrivacyEnvelopeV1{}, err
	}
	return out, nil
}

func (e RemotePrivacyEnvelopeV1) IdentityV1() [32]byte {
	raw, err := e.MarshalBinary()
	if err != nil {
		return [32]byte{}
	}
	return sha256.Sum256(append([]byte("tetra.actor.remote-privacy-envelope.v1\x00"), raw...))
}

func ValidateRemoteEncodedValueBytesV1(size int) error {
	if size < 1 || size > RemoteMessageValueBytesMaxV1 {
		return fmt.Errorf(
			"remote MESSAGE encoded value bytes = %d, want 1..%d",
			size,
			RemoteMessageValueBytesMaxV1,
		)
	}
	return nil
}

func ValidateRemoteSpawnStateBytesV1(size int) error {
	if size < 0 || size > RemoteSpawnStateBytesMaxV1 {
		return fmt.Errorf(
			"remote SPAWN state bytes = %d, want 0..%d",
			size,
			RemoteSpawnStateBytesMaxV1,
		)
	}
	return nil
}

type PrivacySinkV1 struct {
	ID                  uint32
	Name                string
	PurposeID           uint16
	MaxClass            PrivacyClassV1
	Capability          string
	DedicatedCredential bool
}

var privacySinksV1 = []PrivacySinkV1{
	{1, "local.compute", 0, PrivacyCredentialV1, "core.compute", false},
	{2, "local.display", 1, PrivacySecretV1, "surface.present", false},
	{3, "local.clipboard.write", 2, PrivacySensitiveV1, "surface.clipboard", false},
	{4, "local.diagnostics.redacted", 3, PrivacyInternalV1, "diagnostics.write", false},
	{5, "local.telemetry.aggregate", 4, PrivacyInternalV1, "telemetry.aggregate", false},
	{6, "local.crash-report.redacted", 5, PrivacyInternalV1, "crash-report.write", false},
	{7, "file.read.user-selected", 6, PrivacySecretV1, "filesystem.read", false},
	{8, "file.write.user-selected", 7, PrivacySensitiveV1, "filesystem.write", false},
	{9, "network.user-requested", 8, PrivacySensitiveV1, "network.send", false},
	{10, "database.user-requested", 9, PrivacySensitiveV1, "database.query", false},
	{11, "actor.local", 10, PrivacySecretV1, "actor.local-send", false},
	{12, "actor.remote", 11, PrivacySensitiveV1, "actor.remote-send", false},
	{13, "export.user-requested", 12, PrivacySensitiveV1, "export.write", false},
	{14, "authentication", 13, PrivacyCredentialV1, "auth.consume", true},
	{15, "cryptographic-signing", 14, PrivacyCredentialV1, "crypto.sign", true},
	{16, "package.build", 15, PrivacyInternalV1, "package.build", false},
	{17, "notification.user-requested", 16, PrivacyInternalV1, "notification.send", false},
	{18, "open-url.user-requested", 17, PrivacyInternalV1, "open-url", false},
	{19, "accessibility.local", 18, PrivacySecretV1, "surface.accessibility", false},
	{20, "ime.local", 19, PrivacySecretV1, "surface.ime", false},
	{21, "configuration.local", 20, PrivacySensitiveV1, "configuration.write", false},
	{22, "update.verification", 21, PrivacyPublicV1, "update.verify", false},
	{23, "release.evidence.redacted", 22, PrivacyInternalV1, "release.evidence", false},
}

func LookupPrivacySinkV1(id uint32) (PrivacySinkV1, bool) {
	if id == 0 || id > uint32(len(privacySinksV1)) {
		return PrivacySinkV1{}, false
	}
	return privacySinksV1[id-1], true
}

func authorizePrivacySinkV1(
	sinkID uint32,
	capability string,
	value PrivacyValueV1,
	declassificationAuthorized bool,
) error {
	sink, ok := LookupPrivacySinkV1(sinkID)
	if !ok || sink.Capability != capability {
		return ErrPrivacySinkDeniedV1
	}
	if !value.Class.Valid() {
		return ErrPrivacyClassDeniedV1
	}
	if err := value.Purposes.Validate(); err != nil {
		return err
	}
	if !value.Purposes.Contains(sink.PurposeID) {
		return ErrPrivacyPurposeDeniedV1
	}
	if value.Provenance == ([32]byte{}) {
		return ErrPrivacyProvenanceUnknownV1
	}
	if value.Class == PrivacyCredentialV1 && !sink.DedicatedCredential {
		return ErrPrivacyClassDeniedV1
	}
	if value.Class > sink.MaxClass || value.Class == PrivacyCredentialV1 {
		if !declassificationAuthorized {
			return ErrPrivacyClassDeniedV1
		}
	}
	return nil
}

func InvokePrivacySinkV1(
	sinkID uint32,
	capability string,
	value PrivacyValueV1,
	effect func() error,
) error {
	if err := authorizePrivacySinkV1(sinkID, capability, value, false); err != nil {
		return err
	}
	if effect == nil {
		return nil
	}
	return effect()
}

type ConsentTokenV1 [16]byte

func (t ConsentTokenV1) Validate() error {
	if t == (ConsentTokenV1{}) {
		return ErrPrivacyTokenUnknownV1
	}
	return nil
}

type PrivacyTokenStateV1 uint32

const (
	PrivacyTokenFreeV1 PrivacyTokenStateV1 = iota
	PrivacyTokenIssuedV1
	PrivacyTokenConsumedV1
	PrivacyTokenRevokedV1
	PrivacyTokenExpiredV1
	PrivacyTokenRetiredV1
)

type PrivacyIssuerV1 uint16

const (
	PrivacyIssuerHostGestureV1 PrivacyIssuerV1 = 1
	PrivacyIssuerDeploymentV1  PrivacyIssuerV1 = 2
)

type PrivacyTokenRecordV1 struct {
	Token                 ConsentTokenV1
	State                 PrivacyTokenStateV1
	Issuer                PrivacyIssuerV1
	SourceClass           PrivacyClassV1
	TargetClass           PrivacyClassV1
	PurposeID             uint32
	SinkID                uint32
	ProcessEpoch          [16]byte
	PolicyEpoch           uint64
	IssuedMonoNS          uint64
	ExpiresMonoNS         uint64
	SubjectID             [16]byte
	ProvenanceDigest      [32]byte
	PurposeRegistryDigest [32]byte
	SinkPolicyDigest      [32]byte
	AuthorizationDigest   [32]byte
	AuditSequence         uint64
	CallerActorSlot       uint32
	CallerRouteIndex      uint32
	CallerActorGeneration uint64
}

func (r PrivacyTokenRecordV1) ValidateV1() error {
	if err := r.Token.Validate(); err != nil {
		return err
	}
	if r.State > PrivacyTokenRetiredV1 {
		return ErrPrivacyTokenBindingV1
	}
	if r.Issuer != PrivacyIssuerHostGestureV1 && r.Issuer != PrivacyIssuerDeploymentV1 {
		return ErrPrivacyTokenBindingV1
	}
	if !r.SourceClass.Valid() || !r.TargetClass.Valid() || r.TargetClass > r.SourceClass {
		return ErrPrivacyClassDeniedV1
	}
	if r.PurposeID >= 24 {
		return ErrPrivacyPurposeDeniedV1
	}
	sink, ok := LookupPrivacySinkV1(r.SinkID)
	if !ok || uint32(sink.PurposeID) != r.PurposeID {
		return ErrPrivacySinkDeniedV1
	}
	if r.TargetClass > sink.MaxClass ||
		(r.SourceClass == PrivacyCredentialV1 && !sink.DedicatedCredential) {
		return ErrPrivacyClassDeniedV1
	}
	if zero16V1(r.ProcessEpoch) || zero16V1(r.SubjectID) || r.ProvenanceDigest == ([32]byte{}) ||
		r.AuthorizationDigest == ([32]byte{}) {
		return ErrPrivacyTokenBindingV1
	}
	if r.PurposeRegistryDigest != PrivacyPurposeRegistryDigestBytesV1() ||
		r.SinkPolicyDigest != PrivacySinkPolicyDigestBytesV1() {
		return ErrPrivacyRegistryMismatchV1
	}
	if r.ExpiresMonoNS <= r.IssuedMonoNS {
		return ErrPrivacyTokenExpiredV1
	}
	ttl := r.ExpiresMonoNS - r.IssuedMonoNS
	if ttl < PrivacyTokenTTLMinNSV1 || ttl > PrivacyTokenTTLMaxNSV1 {
		return ErrPrivacyTokenExpiredV1
	}
	return nil
}

func (r PrivacyTokenRecordV1) MarshalBinary() ([]byte, error) {
	if err := r.ValidateV1(); err != nil {
		return nil, err
	}
	out := make([]byte, PrivacyTokenRecordBytesV1)
	copy(out[0:16], r.Token[:])
	binary.LittleEndian.PutUint32(out[16:20], uint32(r.State))
	binary.LittleEndian.PutUint16(out[20:22], uint16(r.Issuer))
	out[22] = byte(r.SourceClass)
	out[23] = byte(r.TargetClass)
	binary.LittleEndian.PutUint32(out[24:28], r.PurposeID)
	binary.LittleEndian.PutUint32(out[28:32], r.SinkID)
	copy(out[32:48], r.ProcessEpoch[:])
	binary.LittleEndian.PutUint64(out[48:56], r.PolicyEpoch)
	binary.LittleEndian.PutUint64(out[56:64], r.IssuedMonoNS)
	binary.LittleEndian.PutUint64(out[64:72], r.ExpiresMonoNS)
	copy(out[72:88], r.SubjectID[:])
	copy(out[88:120], r.ProvenanceDigest[:])
	copy(out[120:152], r.PurposeRegistryDigest[:])
	copy(out[152:184], r.SinkPolicyDigest[:])
	copy(out[184:216], r.AuthorizationDigest[:])
	binary.LittleEndian.PutUint64(out[216:224], r.AuditSequence)
	binary.LittleEndian.PutUint32(out[224:228], r.CallerActorSlot)
	binary.LittleEndian.PutUint32(out[228:232], r.CallerRouteIndex)
	binary.LittleEndian.PutUint64(out[232:240], r.CallerActorGeneration)
	return out, nil
}

func ParsePrivacyTokenRecordV1(raw []byte) (PrivacyTokenRecordV1, error) {
	if len(raw) != PrivacyTokenRecordBytesV1 {
		return PrivacyTokenRecordV1{}, fmt.Errorf(
			"privacy token record bytes = %d, want %d",
			len(raw),
			PrivacyTokenRecordBytesV1,
		)
	}
	if !allZeroV1(raw[240:256]) {
		return PrivacyTokenRecordV1{}, ErrPrivacyTokenBindingV1
	}
	var out PrivacyTokenRecordV1
	copy(out.Token[:], raw[0:16])
	out.State = PrivacyTokenStateV1(binary.LittleEndian.Uint32(raw[16:20]))
	out.Issuer = PrivacyIssuerV1(binary.LittleEndian.Uint16(raw[20:22]))
	out.SourceClass = PrivacyClassV1(raw[22])
	out.TargetClass = PrivacyClassV1(raw[23])
	out.PurposeID = binary.LittleEndian.Uint32(raw[24:28])
	out.SinkID = binary.LittleEndian.Uint32(raw[28:32])
	copy(out.ProcessEpoch[:], raw[32:48])
	out.PolicyEpoch = binary.LittleEndian.Uint64(raw[48:56])
	out.IssuedMonoNS = binary.LittleEndian.Uint64(raw[56:64])
	out.ExpiresMonoNS = binary.LittleEndian.Uint64(raw[64:72])
	copy(out.SubjectID[:], raw[72:88])
	copy(out.ProvenanceDigest[:], raw[88:120])
	copy(out.PurposeRegistryDigest[:], raw[120:152])
	copy(out.SinkPolicyDigest[:], raw[152:184])
	copy(out.AuthorizationDigest[:], raw[184:216])
	out.AuditSequence = binary.LittleEndian.Uint64(raw[216:224])
	out.CallerActorSlot = binary.LittleEndian.Uint32(raw[224:228])
	out.CallerRouteIndex = binary.LittleEndian.Uint32(raw[228:232])
	out.CallerActorGeneration = binary.LittleEndian.Uint64(raw[232:240])
	if err := out.ValidateV1(); err != nil {
		return PrivacyTokenRecordV1{}, err
	}
	return out, nil
}

type PrivacyConsumeRequestV1 struct {
	Token            ConsentTokenV1
	SourceClass      PrivacyClassV1
	TargetClass      PrivacyClassV1
	PurposeID        uint32
	SinkID           uint32
	ProcessEpoch     [16]byte
	PolicyEpoch      uint64
	SubjectID        [16]byte
	ProvenanceDigest [32]byte
	Capability       string
	NowMonoNS        uint64
}

type PrivacyAuditEventV1 struct {
	Sequence uint64
	SinkID   uint32
	Result   PrivacyFailureCodeV1
}

type privacyPolicyTokenSlotV1 struct {
	raw      [PrivacyTokenRecordBytesV1]byte
	state    atomic.Uint32
	occupied bool
}

func (s *privacyPolicyTokenSlotV1) tokenV1() ConsentTokenV1 {
	var token ConsentTokenV1
	copy(token[:], s.raw[:ConsentTokenBytesV1])
	return token
}

func (s *privacyPolicyTokenSlotV1) recordV1() (PrivacyTokenRecordV1, error) {
	raw := s.raw
	binary.LittleEndian.PutUint32(raw[16:20], s.state.Load())
	return ParsePrivacyTokenRecordV1(raw[:])
}

func (s *privacyPolicyTokenSlotV1) storeIssuedV1(record PrivacyTokenRecordV1) error {
	raw, err := record.MarshalBinary()
	if err != nil {
		return err
	}
	copy(s.raw[:], raw)
	s.state.Store(uint32(PrivacyTokenIssuedV1))
	s.occupied = true
	return nil
}

func (s *privacyPolicyTokenSlotV1) publishStateV1(state PrivacyTokenStateV1) {
	binary.LittleEndian.PutUint32(s.raw[16:20], uint32(state))
}

type privacyPolicyShardV1 struct {
	mu    sync.Mutex
	slots [PrivacyPolicySlotsPerShardV1]privacyPolicyTokenSlotV1
}

type PrivacyPolicyDomainV1 struct {
	shards     [PrivacyPolicyShardCountV1]privacyPolicyShardV1
	auditMu    sync.Mutex
	audit      [PrivacyPolicyAuditEventsMaxV1]PrivacyAuditEventV1
	auditCount int
	epoch      atomic.Uint64
	shutdown   atomic.Bool
}

func NewPrivacyPolicyDomainV1(epoch uint64) *PrivacyPolicyDomainV1 {
	d := &PrivacyPolicyDomainV1{}
	d.epoch.Store(epoch)
	return d
}

func (d *PrivacyPolicyDomainV1) RegisterIssuedV1(record PrivacyTokenRecordV1) error {
	if d == nil {
		return ErrPrivacyTokenUnknownV1
	}
	if err := record.ValidateV1(); err != nil {
		return err
	}
	if record.State != PrivacyTokenIssuedV1 || record.PolicyEpoch != d.epoch.Load() {
		return ErrPrivacyPolicyEpochV1
	}
	if d.shutdown.Load() {
		return ErrPrivacyTokenRevokedV1
	}
	shard := &d.shards[privacyPolicyShardIndexV1(record.Token)]
	shard.mu.Lock()
	defer shard.mu.Unlock()
	if d.shutdown.Load() || record.PolicyEpoch != d.epoch.Load() {
		return ErrPrivacyPolicyEpochV1
	}
	free := -1
	for index := range shard.slots {
		slot := &shard.slots[index]
		if !slot.occupied {
			if free < 0 {
				free = index
			}
			continue
		}
		if slot.tokenV1() == record.Token {
			return ErrPrivacyEntropyV1
		}
	}
	if free < 0 {
		return ErrPrivacyTokenLimitV1
	}
	slot := &shard.slots[free]
	return slot.storeIssuedV1(record)
}

func (d *PrivacyPolicyDomainV1) ConsumeV1(
	request PrivacyConsumeRequestV1,
	sink func() error,
) error {
	if d == nil {
		return ErrPrivacyTokenUnknownV1
	}
	auditIndex, ok := d.reservePrivacyAuditCreditV1()
	if !ok {
		return ErrPrivacyAuditUnavailableV1
	}
	publishFailure := func(sequence uint64, err error) error {
		d.publishPrivacyAuditV1(auditIndex, PrivacyAuditEventV1{
			Sequence: sequence,
			SinkID:   request.SinkID,
			Result:   privacyFailureCodeForErrorV1(err),
		})
		return err
	}
	shard := &d.shards[privacyPolicyShardIndexV1(request.Token)]
	shard.mu.Lock()
	var slot *privacyPolicyTokenSlotV1
	for index := range shard.slots {
		candidate := &shard.slots[index]
		if candidate.occupied && candidate.tokenV1() == request.Token {
			slot = candidate
			break
		}
	}
	if slot == nil {
		shard.mu.Unlock()
		return publishFailure(0, ErrPrivacyTokenUnknownV1)
	}
	record, err := slot.recordV1()
	if err != nil {
		shard.mu.Unlock()
		return publishFailure(0, ErrPrivacyTokenBindingV1)
	}
	if record.State == PrivacyTokenIssuedV1 && privacyTokenExpiredAtV1(record, request.NowMonoNS) {
		if slot.state.CompareAndSwap(
			uint32(PrivacyTokenIssuedV1),
			uint32(PrivacyTokenExpiredV1),
		) {
			slot.publishStateV1(PrivacyTokenExpiredV1)
			record.State = PrivacyTokenExpiredV1
		} else {
			record.State = PrivacyTokenStateV1(slot.state.Load())
		}
		shard.mu.Unlock()
		err := validatePrivacyConsumeBindingV1(record, request)
		if err == nil {
			err = ErrPrivacyTokenExpiredV1
		}
		return publishFailure(record.AuditSequence, err)
	}
	if err := validatePrivacyConsumeBindingV1(record, request); err != nil {
		shard.mu.Unlock()
		return publishFailure(record.AuditSequence, err)
	}
	before := d.epoch.Load()
	if before != record.PolicyEpoch || before != request.PolicyEpoch {
		shard.mu.Unlock()
		return publishFailure(record.AuditSequence, ErrPrivacyPolicyEpochV1)
	}
	if !slot.state.CompareAndSwap(
		uint32(PrivacyTokenIssuedV1),
		uint32(PrivacyTokenConsumedV1),
	) {
		record.State = PrivacyTokenStateV1(slot.state.Load())
		shard.mu.Unlock()
		err := validatePrivacyConsumeBindingV1(record, request)
		if err == nil {
			err = ErrPrivacyTokenConsumedV1
		}
		return publishFailure(record.AuditSequence, err)
	}
	slot.publishStateV1(PrivacyTokenConsumedV1)
	after := d.epoch.Load()
	if after != before {
		shard.mu.Unlock()
		return publishFailure(record.AuditSequence, ErrPrivacyPolicyEpochV1)
	}
	d.publishPrivacyAuditV1(auditIndex, PrivacyAuditEventV1{
		Sequence: record.AuditSequence,
		SinkID:   record.SinkID,
		Result:   0,
	})
	shard.mu.Unlock()
	if sink == nil {
		return nil
	}
	return sink()
}

func privacyPolicyShardIndexV1(token ConsentTokenV1) int {
	digest := sha256.Sum256(append(
		[]byte("tetra.privacy.policy-shard.v1\x00"),
		token[:]...,
	))
	return int(digest[0] & (PrivacyPolicyShardCountV1 - 1))
}

func (d *PrivacyPolicyDomainV1) reservePrivacyAuditCreditV1() (int, bool) {
	d.auditMu.Lock()
	defer d.auditMu.Unlock()
	if d.auditCount >= len(d.audit) {
		return 0, false
	}
	index := d.auditCount
	d.auditCount++
	return index, true
}

func (d *PrivacyPolicyDomainV1) publishPrivacyAuditV1(index int, event PrivacyAuditEventV1) {
	d.auditMu.Lock()
	defer d.auditMu.Unlock()
	if index >= 0 && index < d.auditCount {
		d.audit[index] = event
	}
}

func privacyFailureCodeForErrorV1(err error) PrivacyFailureCodeV1 {
	var failure *PrivacyFailureV1
	if errors.As(err, &failure) {
		return failure.Code
	}
	return PrivacyTokenBindingCodeV1
}

func (d *PrivacyPolicyDomainV1) RevokeAllV1() {
	if d == nil {
		return
	}
	for {
		current := d.epoch.Load()
		if current == ^uint64(0) || d.epoch.CompareAndSwap(current, current+1) {
			break
		}
	}
	d.shutdown.Store(true)
	for shardIndex := range d.shards {
		shard := &d.shards[shardIndex]
		shard.mu.Lock()
		for slotIndex := range shard.slots {
			slot := &shard.slots[slotIndex]
			if !slot.occupied {
				continue
			}
			if slot.state.CompareAndSwap(
				uint32(PrivacyTokenIssuedV1),
				uint32(PrivacyTokenRevokedV1),
			) {
				slot.publishStateV1(PrivacyTokenRevokedV1)
			}
		}
		shard.mu.Unlock()
	}
}

func validatePrivacyConsumeBindingV1(
	record PrivacyTokenRecordV1,
	request PrivacyConsumeRequestV1,
) error {
	switch record.State {
	case PrivacyTokenConsumedV1:
		return ErrPrivacyTokenConsumedV1
	case PrivacyTokenRevokedV1, PrivacyTokenRetiredV1:
		return ErrPrivacyTokenRevokedV1
	case PrivacyTokenExpiredV1:
		return ErrPrivacyTokenExpiredV1
	case PrivacyTokenIssuedV1:
	default:
		return ErrPrivacyTokenUnknownV1
	}
	if privacyTokenExpiredAtV1(record, request.NowMonoNS) {
		return ErrPrivacyTokenExpiredV1
	}
	if request.Token != record.Token || request.SourceClass != record.SourceClass ||
		request.TargetClass != record.TargetClass || request.PurposeID != record.PurposeID ||
		request.SinkID != record.SinkID || request.ProcessEpoch != record.ProcessEpoch ||
		request.SubjectID != record.SubjectID || request.ProvenanceDigest != record.ProvenanceDigest {
		return ErrPrivacyTokenBindingV1
	}
	sink, ok := LookupPrivacySinkV1(record.SinkID)
	if !ok || sink.Capability != request.Capability {
		return ErrPrivacySinkDeniedV1
	}
	value := PrivacyValueV1{
		Class:      record.SourceClass,
		Purposes:   MustPurposeMaskV1(uint16(record.PurposeID)),
		Provenance: record.ProvenanceDigest,
	}
	return authorizePrivacySinkV1(record.SinkID, request.Capability, value, true)
}

func privacyTokenExpiredAtV1(record PrivacyTokenRecordV1, nowMonoNS uint64) bool {
	return nowMonoNS < record.IssuedMonoNS || nowMonoNS >= record.ExpiresMonoNS
}

type FunctionPrivacySummaryV1 struct {
	Schema                string
	PurposeRegistryDigest [32]byte
	SinkPolicyDigest      [32]byte
	Parameters            []PrivacyValueV1
	Result                PrivacyValueV1
	Throws                PrivacyValueV1
	HasObservableEffects  bool
	ObservableEffects     PrivacyValueV1
	UnknownDispatch       bool
}

const FunctionPrivacySummarySchemaV1 = "tetra.semantic.function-privacy-summary.v1"

func MissingIndirectPrivacySummaryV1() FunctionPrivacySummaryV1 {
	return FunctionPrivacySummaryV1{
		Schema:                FunctionPrivacySummarySchemaV1,
		PurposeRegistryDigest: PrivacyPurposeRegistryDigestBytesV1(),
		SinkPolicyDigest:      PrivacySinkPolicyDigestBytesV1(),
		Result: PrivacyValueV1{
			Class:      PrivacyCredentialV1,
			Flags:      PrivacyDescriptorDynamicV1,
			Purposes:   PurposeMaskV1{},
			Provenance: UnknownDispatchProvenanceDigestV1(),
		},
		Throws: PrivacyValueV1{
			Class:      PrivacyCredentialV1,
			Flags:      PrivacyDescriptorDynamicV1,
			Purposes:   PurposeMaskV1{},
			Provenance: UnknownDispatchProvenanceDigestV1(),
		},
		HasObservableEffects: true,
		ObservableEffects: PrivacyValueV1{
			Class:      PrivacyCredentialV1,
			Flags:      PrivacyDescriptorDynamicV1,
			Purposes:   PurposeMaskV1{},
			Provenance: UnknownDispatchProvenanceDigestV1(),
		},
		UnknownDispatch: true,
	}
}

func (s FunctionPrivacySummaryV1) ValidateV1() error {
	if s.Schema != FunctionPrivacySummarySchemaV1 ||
		s.PurposeRegistryDigest != PrivacyPurposeRegistryDigestBytesV1() ||
		s.SinkPolicyDigest != PrivacySinkPolicyDigestBytesV1() {
		return ErrPrivacyRegistryMismatchV1
	}
	values := append([]PrivacyValueV1(nil), s.Parameters...)
	values = append(values, s.Result, s.Throws, s.ObservableEffects)
	for _, value := range values {
		if !value.Class.Valid() {
			return ErrPrivacyClassDeniedV1
		}
		if value.Flags&^privacyDescriptorAllowedFlagsV1 != 0 {
			return ErrPrivacyTokenBindingV1
		}
		if err := value.Purposes.Validate(); err != nil {
			return err
		}
	}
	if s.UnknownDispatch {
		if !s.HasObservableEffects {
			return ErrPrivacyProvenanceUnknownV1
		}
		for _, value := range []PrivacyValueV1{s.Result, s.Throws, s.ObservableEffects} {
			if value.Class != PrivacyCredentialV1 || !value.Purposes.IsEmpty() ||
				value.Provenance != UnknownDispatchProvenanceDigestV1() ||
				value.Flags != PrivacyDescriptorDynamicV1 {
				return ErrPrivacyProvenanceUnknownV1
			}
		}
	}
	return nil
}

func (s FunctionPrivacySummaryV1) DigestV1() ([32]byte, error) {
	if err := s.ValidateV1(); err != nil {
		return [32]byte{}, err
	}
	h := sha256.New()
	h.Write([]byte("tetra.semantic.function-privacy-summary.v1\x00"))
	h.Write(s.PurposeRegistryDigest[:])
	h.Write(s.SinkPolicyDigest[:])
	var count [4]byte
	binary.BigEndian.PutUint32(count[:], uint32(len(s.Parameters)))
	h.Write(count[:])
	for _, value := range append(
		append([]PrivacyValueV1(nil), s.Parameters...),
		s.Result,
		s.Throws,
		s.ObservableEffects,
	) {
		h.Write([]byte{byte(value.Class), value.Flags})
		h.Write(value.Purposes.BytesBE())
		h.Write(value.Provenance[:])
	}
	if s.HasObservableEffects {
		h.Write([]byte{1})
	} else {
		h.Write([]byte{0})
	}
	if s.UnknownDispatch {
		h.Write([]byte{1})
	} else {
		h.Write([]byte{0})
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out, nil
}

func UnknownDispatchProvenanceDigestV1() [32]byte {
	return sha256.Sum256([]byte("tetra.privacy.provenance.v1\x00UNKNOWN_DISPATCH"))
}

func PrivacyPurposeRegistryDigestBytesV1() [32]byte {
	return runtimeabi.PrivacyPurposeRegistryDigestBytesV1()
}

func PrivacySinkPolicyDigestBytesV1() [32]byte {
	return runtimeabi.PrivacySinkPolicyDigestBytesV1()
}

func zero16V1(value [16]byte) bool { return value == ([16]byte{}) }

func allZeroV1(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

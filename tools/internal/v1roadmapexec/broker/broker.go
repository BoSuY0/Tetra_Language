package broker

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sync"
)

const (
	CampaignPerProcessNOFILE uint64 = 1024
	ReservedBrokerFDs        uint64 = 2
	ReservedProxyFDs         uint64 = 2
	MaxRetainedAttempts             = 1024
	MaxRetainedDescriptors          = 4096
)

type CodeError struct {
	Code string
	Err  error
}

func (e *CodeError) Error() string {
	if e.Err == nil {
		return e.Code
	}
	return e.Code + ": " + e.Err.Error()
}

func (e *CodeError) Unwrap() error { return e.Err }

func coded(code string, err error) error { return &CodeError{Code: code, Err: err} }

func CodeOf(err error) string {
	var target *CodeError
	if errors.As(err, &target) {
		return target.Code
	}
	return ""
}

func IsCode(err error, code string) bool { return CodeOf(err) == code }

type Channel uint8

const (
	ChannelRC    Channel = 0
	ChannelFinal Channel = 1
)

type Attempt struct {
	Channel               Channel
	IntentSHA256          string
	Nonce                 string
	ExecutionGenerationID string
	ID                    string
}

type Binding struct {
	AttemptID    string `json:"attempt_id"`
	GenerationID string `json:"generation_id"`
	Nonce        string `json:"nonce"`
}

func NewAttempt(channel Channel, intentSHA256, nonce, generationID string) (Attempt, error) {
	if channel != ChannelRC && channel != ChannelFinal {
		return Attempt{}, coded("PUBLICATION_ATTEMPT_CHANNEL_INVALID", nil)
	}
	fields := []string{intentSHA256, nonce, generationID}
	decoded := make([][]byte, len(fields))
	for i, field := range fields {
		value, err := decodeDigest(field)
		if err != nil {
			return Attempt{}, err
		}
		decoded[i] = value
	}
	preimage := make([]byte, 0, 126)
	preimage = append(preimage, []byte("tetra-publication-attempt-v1\x00")...)
	preimage = append(preimage, byte(channel))
	for _, field := range decoded {
		preimage = append(preimage, field...)
	}
	if len(preimage) != 126 {
		return Attempt{}, coded("PUBLICATION_ATTEMPT_PREIMAGE_MISMATCH", nil)
	}
	digest := sha256.Sum256(preimage)
	return Attempt{Channel: channel, IntentSHA256: intentSHA256, Nonce: nonce, ExecutionGenerationID: generationID, ID: hex.EncodeToString(digest[:])}, nil
}

func (a Attempt) Binding() Binding {
	return Binding{AttemptID: a.ID, GenerationID: a.ExecutionGenerationID, Nonce: a.Nonce}
}

func (a Attempt) validate() error {
	want, err := NewAttempt(a.Channel, a.IntentSHA256, a.Nonce, a.ExecutionGenerationID)
	if err != nil {
		return err
	}
	if want.ID != a.ID {
		return coded("PUBLICATION_ATTEMPT_ID_MISMATCH", nil)
	}
	return nil
}

func decodeDigest(value string) ([]byte, error) {
	if len(value) != 64 {
		return nil, coded("PUBLICATION_ATTEMPT_FIELD_WIDTH", nil)
	}
	for _, ch := range value {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return nil, coded("PUBLICATION_ATTEMPT_HEX_INVALID", nil)
		}
	}
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return nil, coded("PUBLICATION_ATTEMPT_HEX_INVALID", err)
	}
	return decoded, nil
}

func validateBinding(binding Binding) error {
	for _, value := range []string{binding.AttemptID, binding.GenerationID, binding.Nonce} {
		if _, err := decodeDigest(value); err != nil {
			return coded("DESCRIPTOR_BINDING_MISMATCH", err)
		}
	}
	return nil
}

type DescriptorType string

const (
	DescriptorSecretMemfd   DescriptorType = "SEALED_SECRET_MEMFD"
	DescriptorSemanticProxy DescriptorType = "SEMANTIC_PROXY_SEQPACKET"
	DescriptorDirectNetwork DescriptorType = "DIRECT_NETWORK_SOCKET"
)

type Descriptor struct {
	ID      string
	Type    DescriptorType
	Binding Binding
}

type descriptorRecord struct {
	descriptor Descriptor
	resource   io.Closer
	next       uint64
}

type candidateRecord struct {
	binding Binding
	pid     int
	pidfd   io.Closer
	dead    func() (bool, error)
}

type Registry struct {
	mu          sync.Mutex
	limit       uint64
	usage       uint64
	nextID      uint64
	descriptors map[string]*descriptorRecord
	revoked     map[string]struct{}
	candidates  map[string]candidateRecord
	nonceUse    map[string]string
}

func NewRegistry(perProcessLimit, infrastructureReserved uint64) (*Registry, error) {
	if perProcessLimit == 0 || infrastructureReserved > perProcessLimit {
		return nil, coded("FD_PER_PROCESS_LIMIT_INVALID", nil)
	}
	return &Registry{
		limit:       perProcessLimit,
		usage:       infrastructureReserved,
		descriptors: make(map[string]*descriptorRecord),
		revoked:     make(map[string]struct{}),
		candidates:  make(map[string]candidateRecord),
		nonceUse:    make(map[string]string),
	}, nil
}

func (r *Registry) RegisterCandidate(attempt Attempt, pid int) error {
	if err := attempt.validate(); err != nil {
		return err
	}
	if pid <= 0 {
		return coded("CANDIDATE_IDENTITY_INVALID", nil)
	}
	pidfd, dead, err := openCandidatePIDFD(pid)
	if err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			_ = pidfd.Close()
		}
	}()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.usage == r.limit {
		return coded("FD_UPPER_BOUND_EXCEEDED", nil)
	}
	if _, exists := r.candidates[attempt.ID]; exists {
		return coded("PUBLICATION_ATTEMPT_ID_MISMATCH", nil)
	}
	if len(r.nonceUse) >= MaxRetainedAttempts {
		return coded("PUBLICATION_ATTEMPT_RETENTION_FULL", nil)
	}
	nonceKey := attempt.ExecutionGenerationID + "\x00" + attempt.Nonce
	if prior, exists := r.nonceUse[nonceKey]; exists && prior != attempt.ID {
		return coded("PUBLICATION_ATTEMPT_NONCE_REUSE", nil)
	}
	r.nonceUse[nonceKey] = attempt.ID
	r.candidates[attempt.ID] = candidateRecord{binding: attempt.Binding(), pid: pid, pidfd: pidfd, dead: dead}
	r.usage++
	complete = true
	return nil
}

func (r *Registry) Register(kind DescriptorType, binding Binding, resource io.Closer) (Descriptor, error) {
	if kind == DescriptorDirectNetwork {
		return Descriptor{}, coded("DIRECT_CANDIDATE_SOCKET_FORBIDDEN", nil)
	}
	if kind != DescriptorSecretMemfd && kind != DescriptorSemanticProxy {
		return Descriptor{}, coded("DESCRIPTOR_TYPE_INVALID", nil)
	}
	if resource == nil {
		return Descriptor{}, coded("DESCRIPTOR_RESOURCE_INVALID", nil)
	}
	if err := validateBinding(binding); err != nil {
		return Descriptor{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	candidate, exists := r.candidates[binding.AttemptID]
	if !exists || candidate.binding != binding {
		return Descriptor{}, coded("DESCRIPTOR_BINDING_MISMATCH", nil)
	}
	if r.usage == r.limit {
		return Descriptor{}, coded("FD_UPPER_BOUND_EXCEEDED", nil)
	}
	if r.nextID >= MaxRetainedDescriptors {
		return Descriptor{}, coded("DESCRIPTOR_RETENTION_FULL", nil)
	}
	r.nextID++
	preimage := fmt.Sprintf("tetra-descriptor-v1\x00%s\x00%s\x00%d", kind, binding.AttemptID, r.nextID)
	digest := sha256.Sum256([]byte(preimage))
	descriptor := Descriptor{ID: hex.EncodeToString(digest[:]), Type: kind, Binding: binding}
	r.descriptors[descriptor.ID] = &descriptorRecord{descriptor: descriptor, resource: resource, next: 1}
	r.usage++
	return descriptor, nil
}

func (r *Registry) Authorize(id string, kind DescriptorType, binding Binding, sequence uint64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, wasRevoked := r.revoked[id]; wasRevoked {
		return coded("DESCRIPTOR_REVOKED", nil)
	}
	record, exists := r.descriptors[id]
	if !exists {
		return coded("DESCRIPTOR_UNKNOWN", nil)
	}
	if record.descriptor.Type != kind {
		return coded("DESCRIPTOR_TYPE_MISMATCH", nil)
	}
	if record.descriptor.Binding != binding {
		return coded("DESCRIPTOR_BINDING_MISMATCH", nil)
	}
	if sequence < record.next {
		return coded("DESCRIPTOR_SEQUENCE_REPLAY", nil)
	}
	if sequence > record.next {
		return coded("DESCRIPTOR_SEQUENCE_OUT_OF_ORDER", nil)
	}
	record.next++
	return nil
}

type DeathProof struct {
	PID             int
	Waited          bool
	DescendantsZero bool
}

func (r *Registry) RevokeAfterDeath(attemptID string, proof DeathProof) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	candidate, exists := r.candidates[attemptID]
	if !exists {
		return coded("PUBLICATION_ATTEMPT_ID_MISMATCH", nil)
	}
	if proof.PID != candidate.pid || !proof.Waited || !proof.DescendantsZero {
		return coded("CANDIDATE_DEATH_UNPROVEN", nil)
	}
	dead, err := candidate.dead()
	if err != nil || !dead {
		return coded("CANDIDATE_DEATH_UNPROVEN", err)
	}
	var closing []*descriptorRecord
	for _, record := range r.descriptors {
		if record.descriptor.Binding.AttemptID == attemptID {
			closing = append(closing, record)
		}
	}
	for _, record := range closing {
		if err := record.resource.Close(); err != nil {
			return coded("OLD_ROUND_DESCRIPTOR_STILL_OPEN", err)
		}
	}
	if err := candidate.pidfd.Close(); err != nil {
		return coded("OLD_ROUND_DESCRIPTOR_STILL_OPEN", err)
	}
	for _, record := range closing {
		delete(r.descriptors, record.descriptor.ID)
		r.revoked[record.descriptor.ID] = struct{}{}
		r.usage--
	}
	r.usage--
	delete(r.candidates, attemptID)
	return nil
}

func (r *Registry) Usage() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.usage
}

type TransientLease struct {
	registry *Registry
	count    uint64
	released bool
}

func (r *Registry) ReserveTransient(count uint64) (*TransientLease, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if count > r.limit-r.usage {
		return nil, coded("FD_UPPER_BOUND_EXCEEDED", nil)
	}
	r.usage += count
	return &TransientLease{registry: r, count: count}, nil
}

func (l *TransientLease) Release() error {
	if l == nil || l.registry == nil {
		return coded("FD_RESERVATION_INVALID", nil)
	}
	l.registry.mu.Lock()
	defer l.registry.mu.Unlock()
	if l.released {
		return coded("FD_RESERVATION_ALREADY_RELEASED", nil)
	}
	l.registry.usage -= l.count
	l.released = true
	return nil
}

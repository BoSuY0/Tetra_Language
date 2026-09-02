package actornet

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	BrokerControlBodyBytesV1 = 128
	BrokerControlTimeoutNSV1 = uint64(5_000_000_000)
	BrokerDrainTimeoutNSV1   = uint64(30_000_000_000)

	BrokerAuthorityBundleMaxBytesV1  = uint64(3_211_808)
	BrokerCredentialBundleMaxBytesV1 = uint64(8_544)

	BrokerNodeMaximumV1         = uint32(1_024)
	BrokerPeerMaximumV1         = uint32(2_048)
	BrokerStreamMaximumV1       = uint32(65_536)
	BrokerDeliveryMaximumV1     = uint32(4_096)
	BrokerLocalSessionMaximumV1 = uint32(256)
	BrokerControlSessionMaxV1   = uint32(8)
	BrokerDynamicBufferBytesV1  = uint64(256 * 1024 * 1024)
	BrokerManagedMemoryBytesV1  = uint64(412_090_368)
	BrokerRSSBytesV1            = uint64(536_870_912)

	brokerRequiredMemfdSealsV1 = uintptr(0x000f)
	brokerFGetSealsV1          = uintptr(1034)
)

var (
	ErrBrokerControlInvalidV1   = errors.New("actornet: invalid broker control value")
	ErrBrokerControlClosedV1    = errors.New("actornet: broker control channel closed")
	ErrBrokerControlPeerV1      = errors.New("actornet: broker control peer mismatch")
	ErrBrokerControlSendV1      = errors.New("actornet: broker control send failed")
	ErrBrokerControlUncertainV1 = errors.New(
		"actornet: broker control descriptor transfer is uncertain",
	)
	ErrBrokerDeploymentRollbackV1 = errors.New(
		"actornet: broker deployment would roll authority backward",
	)
)

type BrokerControlOperationV1 uint32

const (
	BrokerControlQueryStatusV1 BrokerControlOperationV1 = iota + 1
	BrokerControlInstallAuthorityV1
	BrokerControlBeginDrainV1
	BrokerControlDrainStatusV1
	BrokerControlShutdownDrainedV1
	BrokerControlInstallCredentialV1
	BrokerControlConfirmCredentialCloseV1
)

type BrokerControlStatusV1 uint32

const (
	BrokerControlOKV1 BrokerControlStatusV1 = iota
	BrokerControlInvalidV1
	BrokerControlUnauthenticatedV1
	BrokerControlStaleV1
	BrokerControlResourceExhaustedV1
	BrokerControlNotReadyV1
	BrokerControlBusyV1
	BrokerControlFailedV1
	BrokerControlDeadlineV1
	BrokerControlShutdownV1
)

type BrokerLifecycleV1 uint32

const (
	BrokerLifecycleUninitializedV1 BrokerLifecycleV1 = iota
	BrokerLifecyclePreflightV1
	BrokerLifecycleStartingV1
	BrokerLifecycleReadyV1
	BrokerLifecycleDrainingV1
	BrokerLifecycleDrainedV1
	BrokerLifecycleFailedPreReadyV1
	BrokerLifecycleFailedPostReadyV1
	BrokerLifecycleShutdownV1
)

const (
	BrokerReadinessAuthorityV1 uint32 = 1 << iota
	BrokerReadinessLocalMemberV1
	BrokerReadinessControlBoundV1
	BrokerReadinessDataBoundV1
	BrokerReadinessAdmissionOpenV1
	BrokerReadinessAuditHealthyV1
	BrokerReadinessRuntimeOwnerV1
	BrokerReadinessTLSCredentialV1
	BrokerReadinessAllV1 = 255
)

type BrokerControlRequestV1 struct {
	Operation              BrokerControlOperationV1
	RequestGeneration      uint64
	ExpectedRootGeneration uint64
	OperationTimeoutNS     uint64
	ObjectBytes            uint64
	ObjectDigest           [32]byte
	OperationBinding       [32]byte
	Flags                  uint32
	absoluteDeadlineNS     uint64
}

func (r BrokerControlRequestV1) MarshalBinary() ([]byte, error) {
	if err := r.validateV1(); err != nil {
		return nil, err
	}
	raw := make([]byte, BrokerControlBodyBytesV1)
	binary.BigEndian.PutUint16(raw[0:2], 1)
	binary.BigEndian.PutUint16(raw[2:4], BrokerControlBodyBytesV1)
	binary.BigEndian.PutUint32(raw[4:8], uint32(r.Operation))
	binary.BigEndian.PutUint64(raw[8:16], r.RequestGeneration)
	binary.BigEndian.PutUint64(raw[16:24], r.ExpectedRootGeneration)
	binary.BigEndian.PutUint64(raw[24:32], r.OperationTimeoutNS)
	binary.BigEndian.PutUint64(raw[32:40], r.ObjectBytes)
	copy(raw[40:72], r.ObjectDigest[:])
	copy(raw[72:104], r.OperationBinding[:])
	binary.BigEndian.PutUint32(raw[104:108], r.Flags)
	return raw, nil
}

func ParseBrokerControlRequestV1(raw []byte) (BrokerControlRequestV1, error) {
	if len(raw) != BrokerControlBodyBytesV1 ||
		binary.BigEndian.Uint16(raw[0:2]) != 1 ||
		binary.BigEndian.Uint16(raw[2:4]) != BrokerControlBodyBytesV1 ||
		!allZeroBrokerBytesV1(raw[108:128]) {
		return BrokerControlRequestV1{}, ErrBrokerControlInvalidV1
	}
	request := BrokerControlRequestV1{
		Operation:              BrokerControlOperationV1(binary.BigEndian.Uint32(raw[4:8])),
		RequestGeneration:      binary.BigEndian.Uint64(raw[8:16]),
		ExpectedRootGeneration: binary.BigEndian.Uint64(raw[16:24]),
		OperationTimeoutNS:     binary.BigEndian.Uint64(raw[24:32]),
		ObjectBytes:            binary.BigEndian.Uint64(raw[32:40]),
		Flags:                  binary.BigEndian.Uint32(raw[104:108]),
	}
	copy(request.ObjectDigest[:], raw[40:72])
	copy(request.OperationBinding[:], raw[72:104])
	if err := request.validateV1(); err != nil {
		return BrokerControlRequestV1{}, err
	}
	return request, nil
}

func (r BrokerControlRequestV1) validateV1() error {
	if r.Operation < BrokerControlQueryStatusV1 ||
		r.Operation > BrokerControlConfirmCredentialCloseV1 ||
		r.RequestGeneration == 0 || r.Flags != 0 {
		return ErrBrokerControlInvalidV1
	}
	zeroDigest := [32]byte{}
	switch r.Operation {
	case BrokerControlQueryStatusV1, BrokerControlDrainStatusV1:
		if r.ExpectedRootGeneration != 0 || r.OperationTimeoutNS != 0 ||
			r.ObjectBytes != 0 || r.ObjectDigest != zeroDigest ||
			r.OperationBinding != zeroDigest {
			return ErrBrokerControlInvalidV1
		}
	case BrokerControlInstallAuthorityV1:
		if !validBrokerRootGenerationV1(r.ExpectedRootGeneration) ||
			r.OperationTimeoutNS != BrokerControlTimeoutNSV1 ||
			r.ObjectBytes == 0 || r.ObjectBytes > BrokerAuthorityBundleMaxBytesV1 ||
			r.ObjectDigest == zeroDigest || r.OperationBinding != zeroDigest {
			return ErrBrokerControlInvalidV1
		}
	case BrokerControlBeginDrainV1:
		if !validBrokerRootGenerationV1(r.ExpectedRootGeneration) ||
			r.OperationTimeoutNS != BrokerDrainTimeoutNSV1 ||
			r.ObjectBytes != 0 || r.ObjectDigest != zeroDigest ||
			r.OperationBinding == zeroDigest {
			return ErrBrokerControlInvalidV1
		}
	case BrokerControlShutdownDrainedV1:
		if !validBrokerRootGenerationV1(r.ExpectedRootGeneration) ||
			r.OperationTimeoutNS != 0 || r.ObjectBytes != 0 ||
			r.ObjectDigest != zeroDigest || r.OperationBinding != zeroDigest {
			return ErrBrokerControlInvalidV1
		}
	case BrokerControlInstallCredentialV1,
		BrokerControlConfirmCredentialCloseV1:
		if !validBrokerRootGenerationV1(r.ExpectedRootGeneration) ||
			r.OperationTimeoutNS != BrokerControlTimeoutNSV1 ||
			r.ObjectBytes == 0 || r.ObjectBytes > BrokerCredentialBundleMaxBytesV1 ||
			r.ObjectDigest == zeroDigest || r.OperationBinding == zeroDigest {
			return ErrBrokerControlInvalidV1
		}
	default:
		return ErrBrokerControlInvalidV1
	}
	return nil
}

type BrokerControlResponseV1 struct {
	Status            BrokerControlStatusV1
	RequestGeneration uint64
	RootGeneration    uint64
	Lifecycle         BrokerLifecycleV1
	ReadinessBits     uint32
	MembershipVersion uint64
	RouteVersion      uint64
	RevocationVersion uint64
	ActiveNodes       uint32
	ActiveSessions    uint32
	ActiveStreams     uint32
	DeliveryRecords   uint32
	NetworkCommitted  uint64
	DedupCommitted    uint64
	EvidenceSequence  uint64
	DetailDigest      [16]byte
}

func (r BrokerControlResponseV1) MarshalBinary() ([]byte, error) {
	if err := r.validateV1(); err != nil {
		return nil, err
	}
	raw := make([]byte, BrokerControlBodyBytesV1)
	binary.BigEndian.PutUint16(raw[0:2], 1)
	binary.BigEndian.PutUint16(raw[2:4], BrokerControlBodyBytesV1)
	binary.BigEndian.PutUint32(raw[4:8], uint32(r.Status))
	binary.BigEndian.PutUint64(raw[8:16], r.RequestGeneration)
	binary.BigEndian.PutUint64(raw[16:24], r.RootGeneration)
	binary.BigEndian.PutUint32(raw[24:28], uint32(r.Lifecycle))
	binary.BigEndian.PutUint32(raw[28:32], r.ReadinessBits)
	binary.BigEndian.PutUint64(raw[32:40], r.MembershipVersion)
	binary.BigEndian.PutUint64(raw[40:48], r.RouteVersion)
	binary.BigEndian.PutUint64(raw[48:56], r.RevocationVersion)
	binary.BigEndian.PutUint32(raw[56:60], r.ActiveNodes)
	binary.BigEndian.PutUint32(raw[60:64], r.ActiveSessions)
	binary.BigEndian.PutUint32(raw[64:68], r.ActiveStreams)
	binary.BigEndian.PutUint32(raw[68:72], r.DeliveryRecords)
	binary.BigEndian.PutUint64(raw[72:80], r.NetworkCommitted)
	binary.BigEndian.PutUint64(raw[80:88], r.DedupCommitted)
	binary.BigEndian.PutUint64(raw[88:96], r.EvidenceSequence)
	copy(raw[96:112], r.DetailDigest[:])
	return raw, nil
}

func ParseBrokerControlResponseV1(raw []byte) (BrokerControlResponseV1, error) {
	if len(raw) != BrokerControlBodyBytesV1 ||
		binary.BigEndian.Uint16(raw[0:2]) != 1 ||
		binary.BigEndian.Uint16(raw[2:4]) != BrokerControlBodyBytesV1 ||
		!allZeroBrokerBytesV1(raw[112:128]) {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	response := BrokerControlResponseV1{
		Status:            BrokerControlStatusV1(binary.BigEndian.Uint32(raw[4:8])),
		RequestGeneration: binary.BigEndian.Uint64(raw[8:16]),
		RootGeneration:    binary.BigEndian.Uint64(raw[16:24]),
		Lifecycle:         BrokerLifecycleV1(binary.BigEndian.Uint32(raw[24:28])),
		ReadinessBits:     binary.BigEndian.Uint32(raw[28:32]),
		MembershipVersion: binary.BigEndian.Uint64(raw[32:40]),
		RouteVersion:      binary.BigEndian.Uint64(raw[40:48]),
		RevocationVersion: binary.BigEndian.Uint64(raw[48:56]),
		ActiveNodes:       binary.BigEndian.Uint32(raw[56:60]),
		ActiveSessions:    binary.BigEndian.Uint32(raw[60:64]),
		ActiveStreams:     binary.BigEndian.Uint32(raw[64:68]),
		DeliveryRecords:   binary.BigEndian.Uint32(raw[68:72]),
		NetworkCommitted:  binary.BigEndian.Uint64(raw[72:80]),
		DedupCommitted:    binary.BigEndian.Uint64(raw[80:88]),
		EvidenceSequence:  binary.BigEndian.Uint64(raw[88:96]),
	}
	copy(response.DetailDigest[:], raw[96:112])
	if err := response.validateV1(); err != nil {
		return BrokerControlResponseV1{}, err
	}
	return response, nil
}

func (r BrokerControlResponseV1) Ready() bool {
	return r.Status == BrokerControlOKV1 &&
		r.Lifecycle == BrokerLifecycleReadyV1 &&
		r.ReadinessBits == BrokerReadinessAllV1
}

func (r BrokerControlResponseV1) Drained() bool {
	return r.Status == BrokerControlOKV1 &&
		r.Lifecycle == BrokerLifecycleDrainedV1 &&
		r.ActiveSessions == 0 && r.ActiveStreams == 0 && r.DeliveryRecords == 0
}

func (r BrokerControlResponseV1) validateV1() error {
	if r.Status > BrokerControlShutdownV1 || r.RequestGeneration == 0 ||
		!validBrokerRootGenerationV1(r.RootGeneration) ||
		r.Lifecycle > BrokerLifecycleShutdownV1 ||
		r.ReadinessBits&^BrokerReadinessAllV1 != 0 ||
		r.ActiveNodes > BrokerNodeMaximumV1 || r.ActiveSessions > BrokerPeerMaximumV1 ||
		r.ActiveStreams > BrokerStreamMaximumV1 ||
		r.DeliveryRecords > BrokerDeliveryMaximumV1 {
		return ErrBrokerControlInvalidV1
	}
	if r.Status == BrokerControlOKV1 {
		if r.DetailDigest != [16]byte{} {
			return ErrBrokerControlInvalidV1
		}
	} else if r.DetailDigest != brokerControlDetailDigestV1(r.Status) {
		return ErrBrokerControlInvalidV1
	}
	if r.Lifecycle == BrokerLifecycleReadyV1 && r.ReadinessBits != BrokerReadinessAllV1 {
		return nil
	}
	return nil
}

func brokerControlDetailDigestV1(status BrokerControlStatusV1) [16]byte {
	hash := sha256.New()
	hash.Write([]byte("tetra.actor.broker-control-detail.v1\x00"))
	var raw [4]byte
	binary.BigEndian.PutUint32(raw[:], uint32(status))
	hash.Write(raw[:])
	full := hash.Sum(nil)
	var result [16]byte
	copy(result[:], full[:16])
	return result
}

const (
	BrokerIPCHeaderBytesV1     = 48
	BrokerIPCAuthTagBytesV1    = 32
	BrokerIPCPrefixBytesV1     = 32
	BrokerIPCLauncherChannelV1 = uint16(3)
	BrokerIPCHasFDV1           = uint32(1)
	BrokerIPCResponseFinalV1   = uint32(2)
)

type BrokerIPCMessageTypeV1 uint16

const (
	BrokerIPCClientHelloV1 BrokerIPCMessageTypeV1 = iota + 1
	BrokerIPCServerChallengeV1
	BrokerIPCClientFinishV1
	BrokerIPCServerFinishV1
	BrokerIPCRequestV1
	BrokerIPCResponseV1
	BrokerIPCEventV1
	BrokerIPCCancelV1
	BrokerIPCCloseV1
	BrokerIPCErrorV1
)

type BrokerIPCHeaderV1 struct {
	ChannelKind     uint16
	MessageType     BrokerIPCMessageTypeV1
	Flags           uint32
	PayloadBytes    uint32
	ConnectionEpoch uint64
	Sequence        uint64
	RequestID       uint64
}

func (h BrokerIPCHeaderV1) MarshalBinary() ([]byte, error) {
	if h.ChannelKind != BrokerIPCLauncherChannelV1 ||
		h.MessageType < BrokerIPCClientHelloV1 || h.MessageType > BrokerIPCErrorV1 ||
		h.Flags&^(BrokerIPCHasFDV1|BrokerIPCResponseFinalV1|4) != 0 {
		return nil, ErrBrokerControlInvalidV1
	}
	raw := make([]byte, BrokerIPCHeaderBytesV1)
	copy(raw[0:8], []byte("TETRAIPC"))
	binary.BigEndian.PutUint16(raw[8:10], 1)
	binary.BigEndian.PutUint16(raw[10:12], BrokerIPCHeaderBytesV1)
	binary.BigEndian.PutUint16(raw[12:14], h.ChannelKind)
	binary.BigEndian.PutUint16(raw[14:16], uint16(h.MessageType))
	binary.BigEndian.PutUint32(raw[16:20], h.Flags)
	binary.BigEndian.PutUint32(raw[20:24], h.PayloadBytes)
	binary.BigEndian.PutUint64(raw[24:32], h.ConnectionEpoch)
	binary.BigEndian.PutUint64(raw[32:40], h.Sequence)
	binary.BigEndian.PutUint64(raw[40:48], h.RequestID)
	return raw, nil
}

func ParseBrokerIPCHeaderV1(raw []byte) (BrokerIPCHeaderV1, error) {
	if len(raw) != BrokerIPCHeaderBytesV1 || string(raw[0:8]) != "TETRAIPC" ||
		binary.BigEndian.Uint16(raw[8:10]) != 1 ||
		binary.BigEndian.Uint16(raw[10:12]) != BrokerIPCHeaderBytesV1 {
		return BrokerIPCHeaderV1{}, ErrBrokerControlInvalidV1
	}
	header := BrokerIPCHeaderV1{
		ChannelKind:     binary.BigEndian.Uint16(raw[12:14]),
		MessageType:     BrokerIPCMessageTypeV1(binary.BigEndian.Uint16(raw[14:16])),
		Flags:           binary.BigEndian.Uint32(raw[16:20]),
		PayloadBytes:    binary.BigEndian.Uint32(raw[20:24]),
		ConnectionEpoch: binary.BigEndian.Uint64(raw[24:32]),
		Sequence:        binary.BigEndian.Uint64(raw[32:40]),
		RequestID:       binary.BigEndian.Uint64(raw[40:48]),
	}
	if _, err := header.MarshalBinary(); err != nil {
		return BrokerIPCHeaderV1{}, err
	}
	return header, nil
}

type BrokerCredentialsV1 struct {
	UID uint32
	GID uint32
	PID uint32
}

type BrokerProcessIdentityV1 struct {
	Credentials      BrokerCredentialsV1
	Starttime        uint64
	ProcessEpoch     [16]byte
	ExecutableSHA256 [32]byte
}

func (i BrokerProcessIdentityV1) validV1() bool {
	return i.Credentials.PID != 0 && i.Starttime != 0 &&
		i.ProcessEpoch != [16]byte{} && i.ExecutableSHA256 != [32]byte{}
}

type BrokerPeerBindingV1 struct {
	Client                 BrokerProcessIdentityV1
	Server                 BrokerProcessIdentityV1
	TicketID               [16]byte
	ProtocolDigest         [32]byte
	LauncherRegistryDigest [32]byte
}

func (b BrokerPeerBindingV1) MarshalBinary() ([]byte, error) {
	if !b.Client.validV1() || !b.Server.validV1() || b.TicketID == [16]byte{} ||
		b.ProtocolDigest == [32]byte{} || b.LauncherRegistryDigest == [32]byte{} {
		return nil, ErrBrokerControlInvalidV1
	}
	raw := make([]byte, 216)
	putBrokerUint32V1(raw[0:4], b.Client.Credentials.UID)
	putBrokerUint32V1(raw[4:8], b.Client.Credentials.GID)
	putBrokerUint32V1(raw[8:12], b.Client.Credentials.PID)
	putBrokerUint32V1(raw[12:16], b.Server.Credentials.UID)
	putBrokerUint32V1(raw[16:20], b.Server.Credentials.GID)
	putBrokerUint32V1(raw[20:24], b.Server.Credentials.PID)
	putBrokerUint64V1(raw[24:32], b.Client.Starttime)
	putBrokerUint64V1(raw[32:40], b.Server.Starttime)
	copy(raw[40:56], b.Client.ProcessEpoch[:])
	copy(raw[56:72], b.Server.ProcessEpoch[:])
	copy(raw[72:104], b.Client.ExecutableSHA256[:])
	copy(raw[104:136], b.Server.ExecutableSHA256[:])
	copy(raw[136:152], b.TicketID[:])
	copy(raw[152:184], b.ProtocolDigest[:])
	copy(raw[184:216], b.LauncherRegistryDigest[:])
	return raw, nil
}

func (b BrokerPeerBindingV1) DigestV1() [32]byte {
	raw, err := b.MarshalBinary()
	if err != nil {
		return [32]byte{}
	}
	return sha256.Sum256(raw)
}

type BrokerLauncherTicketV1 struct {
	TicketID                  [16]byte
	SessionSecret             [32]byte
	LocalProcessEpoch         [16]byte
	ExpectedPeerProcessEpoch  [16]byte
	ProtocolDigest            [32]byte
	ExpectedPeerBindingDigest [32]byte
	IssuedMonoNS              uint64
	ExpiresMonoNS             uint64
}

func (t BrokerLauncherTicketV1) validateV1(nowNS uint64) error {
	if t.TicketID == [16]byte{} || t.SessionSecret == [32]byte{} ||
		t.LocalProcessEpoch == [16]byte{} ||
		t.ExpectedPeerProcessEpoch == [16]byte{} ||
		t.ProtocolDigest == [32]byte{} || t.ExpectedPeerBindingDigest == [32]byte{} ||
		t.ExpiresMonoNS <= t.IssuedMonoNS || nowNS < t.IssuedMonoNS ||
		nowNS >= t.ExpiresMonoNS ||
		t.ExpiresMonoNS-t.IssuedMonoNS > BrokerControlTimeoutNSV1 {
		return ErrBrokerControlInvalidV1
	}
	return nil
}

type brokerLauncherHandshakeStateV1 uint8

const (
	brokerHandshakeNewV1 brokerLauncherHandshakeStateV1 = iota
	brokerHandshakeHelloSentV1
	brokerHandshakeFinishSentV1
	brokerHandshakeAuthenticatedV1
	brokerHandshakeClosedV1
)

type BrokerLauncherHandshakeV1 struct {
	state             brokerLauncherHandshakeStateV1
	ticketID          [16]byte
	sessionSecret     [32]byte
	localProcessEpoch [16]byte
	peerProcessEpoch  [16]byte
	protocolDigest    [32]byte
	issuedMonoNS      uint64
	expiresMonoNS     uint64
	peerBindingBytes  [216]byte
	peerBindingDigest [32]byte
	clientNonce       [32]byte
	clientHelloHeader [BrokerIPCHeaderBytesV1]byte
	clientHelloBody   [96]byte
	connectionEpoch   uint64
	transcriptDigest  [32]byte
	clientKey         [32]byte
	serverKey         [32]byte
}

func NewBrokerLauncherHandshakeV1(
	ticket BrokerLauncherTicketV1,
	binding BrokerPeerBindingV1,
) (*BrokerLauncherHandshakeV1, error) {
	raw, err := binding.MarshalBinary()
	if err != nil || ticket.TicketID != binding.TicketID ||
		ticket.LocalProcessEpoch != binding.Client.ProcessEpoch ||
		ticket.ExpectedPeerProcessEpoch != binding.Server.ProcessEpoch ||
		ticket.ProtocolDigest != binding.ProtocolDigest ||
		ticket.ExpectedPeerBindingDigest != binding.DigestV1() {
		return nil, ErrBrokerControlPeerV1
	}
	var bindingBytes [216]byte
	copy(bindingBytes[:], raw)
	return &BrokerLauncherHandshakeV1{
		ticketID:          ticket.TicketID,
		sessionSecret:     ticket.SessionSecret,
		localProcessEpoch: ticket.LocalProcessEpoch,
		peerProcessEpoch:  ticket.ExpectedPeerProcessEpoch,
		protocolDigest:    ticket.ProtocolDigest,
		issuedMonoNS:      ticket.IssuedMonoNS,
		expiresMonoNS:     ticket.ExpiresMonoNS,
		peerBindingBytes:  bindingBytes,
		peerBindingDigest: ticket.ExpectedPeerBindingDigest,
	}, nil
}

func (h *BrokerLauncherHandshakeV1) StartV1(
	nowNS uint64,
	clientNonce [32]byte,
) ([]byte, error) {
	if h == nil || h.state != brokerHandshakeNewV1 || clientNonce == [32]byte{} {
		return nil, ErrBrokerControlInvalidV1
	}
	ticket := BrokerLauncherTicketV1{
		TicketID:                  h.ticketID,
		SessionSecret:             h.sessionSecret,
		LocalProcessEpoch:         h.localProcessEpoch,
		ExpectedPeerProcessEpoch:  h.peerProcessEpoch,
		ProtocolDigest:            h.protocolDigest,
		ExpectedPeerBindingDigest: h.peerBindingDigest,
		IssuedMonoNS:              h.issuedMonoNS,
		ExpiresMonoNS:             h.expiresMonoNS,
	}
	if err := ticket.validateV1(nowNS); err != nil {
		h.failV1()
		return nil, err
	}
	header := BrokerIPCHeaderV1{
		ChannelKind:  BrokerIPCLauncherChannelV1,
		MessageType:  BrokerIPCClientHelloV1,
		PayloadBytes: 96,
		Sequence:     1,
	}
	headerRaw, err := header.MarshalBinary()
	if err != nil {
		return nil, err
	}
	payload := make([]byte, 96)
	copy(payload[0:32], clientNonce[:])
	copy(payload[32:64], h.protocolDigest[:])
	copy(payload[64:80], h.localProcessEpoch[:])
	copy(payload[80:96], h.ticketID[:])
	tag := brokerHMACV1(
		h.sessionSecret[:],
		[]byte("client-hello\x00"),
		headerRaw,
		payload,
		h.peerBindingDigest[:],
	)
	h.clientNonce = clientNonce
	copy(h.clientHelloHeader[:], headerRaw)
	copy(h.clientHelloBody[:], payload)
	h.state = brokerHandshakeHelloSentV1
	return joinBrokerPacketV1(headerRaw, payload, tag), nil
}

func (h *BrokerLauncherHandshakeV1) AcceptChallengeV1(raw []byte) ([]byte, error) {
	if h == nil || h.state != brokerHandshakeHelloSentV1 ||
		len(raw) != BrokerIPCHeaderBytesV1+144+BrokerIPCAuthTagBytesV1 {
		h.failV1()
		return nil, ErrBrokerControlInvalidV1
	}
	headerRaw := raw[:BrokerIPCHeaderBytesV1]
	payload := raw[BrokerIPCHeaderBytesV1 : BrokerIPCHeaderBytesV1+144]
	tag := raw[BrokerIPCHeaderBytesV1+144:]
	header, err := ParseBrokerIPCHeaderV1(headerRaw)
	if err != nil || header.MessageType != BrokerIPCServerChallengeV1 ||
		header.Flags != 0 || header.PayloadBytes != 144 ||
		header.ConnectionEpoch == 0 || header.Sequence != 1 || header.RequestID != 0 ||
		!h.validChallengePayloadV1(payload, header.ConnectionEpoch) {
		h.failV1()
		return nil, ErrBrokerControlInvalidV1
	}
	transcript := h.transcriptDigestV1(headerRaw, payload)
	expectedTag := brokerHMACV1(
		h.sessionSecret[:],
		[]byte("server-challenge\x00"),
		headerRaw,
		payload,
		transcript[:],
	)
	if !hmac.Equal(tag, expectedTag) {
		h.failV1()
		return nil, ErrBrokerControlPeerV1
	}
	salt := make([]byte, 64)
	copy(salt[0:32], h.clientNonce[:])
	copy(salt[32:64], payload[32:64])
	h.clientKey = brokerHKDFSHA256V1(
		h.sessionSecret[:],
		salt,
		append([]byte("tetra.ipc.c2s.v1\x00"), transcript[:]...),
	)
	h.serverKey = brokerHKDFSHA256V1(
		h.sessionSecret[:],
		salt,
		append([]byte("tetra.ipc.s2c.v1\x00"), transcript[:]...),
	)
	h.connectionEpoch = header.ConnectionEpoch
	h.transcriptDigest = transcript
	finishHeader := BrokerIPCHeaderV1{
		ChannelKind:     BrokerIPCLauncherChannelV1,
		MessageType:     BrokerIPCClientFinishV1,
		PayloadBytes:    64,
		ConnectionEpoch: header.ConnectionEpoch,
		Sequence:        2,
	}
	finishHeaderRaw, err := finishHeader.MarshalBinary()
	if err != nil {
		h.failV1()
		return nil, err
	}
	finishPayload := make([]byte, 64)
	copy(finishPayload[0:32], transcript[:])
	copy(finishPayload[32:64], h.peerBindingDigest[:])
	finishTag := brokerHMACV1(
		h.clientKey[:],
		[]byte("client-finish\x00"),
		finishHeaderRaw,
		finishPayload,
	)
	h.state = brokerHandshakeFinishSentV1
	return joinBrokerPacketV1(finishHeaderRaw, finishPayload, finishTag), nil
}

func (h *BrokerLauncherHandshakeV1) AcceptServerFinishV1(raw []byte) error {
	if h == nil || h.state != brokerHandshakeFinishSentV1 ||
		len(raw) != BrokerIPCHeaderBytesV1+64+BrokerIPCAuthTagBytesV1 {
		h.failV1()
		return ErrBrokerControlInvalidV1
	}
	headerRaw := raw[:BrokerIPCHeaderBytesV1]
	payload := raw[BrokerIPCHeaderBytesV1 : BrokerIPCHeaderBytesV1+64]
	tag := raw[BrokerIPCHeaderBytesV1+64:]
	header, err := ParseBrokerIPCHeaderV1(headerRaw)
	if err != nil || header.MessageType != BrokerIPCServerFinishV1 ||
		header.Flags != 0 || header.PayloadBytes != 64 ||
		header.ConnectionEpoch != h.connectionEpoch || header.Sequence != 2 ||
		header.RequestID != 0 ||
		!hmac.Equal(payload[0:32], h.transcriptDigest[:]) ||
		!hmac.Equal(payload[32:64], h.peerBindingDigest[:]) {
		h.failV1()
		return ErrBrokerControlPeerV1
	}
	expectedTag := brokerHMACV1(
		h.serverKey[:],
		[]byte("server-finish\x00"),
		headerRaw,
		payload,
	)
	if !hmac.Equal(tag, expectedTag) {
		h.failV1()
		return ErrBrokerControlPeerV1
	}
	h.sessionSecret = [32]byte{}
	h.state = brokerHandshakeAuthenticatedV1
	return nil
}

func (h *BrokerLauncherHandshakeV1) AuthenticatedV1() bool {
	return h != nil && h.state == brokerHandshakeAuthenticatedV1
}

func (h *BrokerLauncherHandshakeV1) validChallengePayloadV1(
	payload []byte,
	connectionEpoch uint64,
) bool {
	return len(payload) == 144 && hmac.Equal(payload[0:32], h.clientNonce[:]) &&
		!allZeroBrokerBytesV1(payload[32:64]) &&
		hmac.Equal(payload[64:96], h.protocolDigest[:]) &&
		hmac.Equal(payload[96:112], h.peerProcessEpoch[:]) &&
		binary.BigEndian.Uint64(payload[112:120]) == connectionEpoch &&
		hmac.Equal(payload[120:136], h.ticketID[:]) &&
		allZeroBrokerBytesV1(payload[136:144])
}

func (h *BrokerLauncherHandshakeV1) transcriptDigestV1(
	challengeHeader []byte,
	challengePayload []byte,
) [32]byte {
	hash := sha256.New()
	hash.Write([]byte("tetra.ipc.auth.v1\x00"))
	hash.Write(h.peerBindingBytes[:])
	hash.Write(h.clientHelloHeader[:])
	hash.Write(h.clientHelloBody[:])
	hash.Write(challengeHeader)
	hash.Write(challengePayload)
	var result [32]byte
	copy(result[:], hash.Sum(nil))
	return result
}

func (h *BrokerLauncherHandshakeV1) failV1() {
	if h == nil {
		return
	}
	h.sessionSecret = [32]byte{}
	h.clientKey = [32]byte{}
	h.serverKey = [32]byte{}
	h.state = brokerHandshakeClosedV1
}

func brokerHMACV1(key []byte, parts ...[]byte) []byte {
	mac := hmac.New(sha256.New, key)
	for _, part := range parts {
		mac.Write(part)
	}
	return mac.Sum(nil)
}

func brokerHKDFSHA256V1(secret, salt, info []byte) [32]byte {
	prk := brokerHMACV1(salt, secret)
	blockInput := make([]byte, 0, len(info)+1)
	blockInput = append(blockInput, info...)
	blockInput = append(blockInput, 1)
	block := brokerHMACV1(prk, blockInput)
	var result [32]byte
	copy(result[:], block)
	for index := range prk {
		prk[index] = 0
	}
	return result
}

func joinBrokerPacketV1(header, payload, tag []byte) []byte {
	result := make([]byte, 0, len(header)+len(payload)+len(tag))
	result = append(result, header...)
	result = append(result, payload...)
	result = append(result, tag...)
	return result
}

func putBrokerUint32V1(target []byte, value uint32) {
	binary.BigEndian.PutUint32(target, value)
}

func putBrokerUint64V1(target []byte, value uint64) {
	binary.BigEndian.PutUint64(target, value)
}

type BrokerPacketObservationV1 struct {
	CredentialsCount uint8
	RightsCount      uint8
	ReceivedFDCount  uint8
	Credentials      BrokerCredentialsV1
	MessageTruncated bool
	ControlTruncated bool
}

func (o BrokerPacketObservationV1) validateNoRightsV1(
	expected BrokerCredentialsV1,
) error {
	if o.CredentialsCount != 1 || o.RightsCount != 0 || o.ReceivedFDCount != 0 ||
		o.Credentials != expected || o.MessageTruncated || o.ControlTruncated {
		return ErrBrokerControlPeerV1
	}
	return nil
}

type BrokerPacketSocketV1 interface {
	SendPacketV1(context.Context, []byte, *os.File) (int, error)
	ReceivePacketV1(context.Context, int) ([]byte, BrokerPacketObservationV1, error)
	CloseV1() error
}

type BrokerAuthenticatedControlTransportV1 struct {
	mu               sync.Mutex
	socket           BrokerPacketSocketV1
	peerBinding      [32]byte
	peerCredentials  BrokerCredentialsV1
	connectionEpoch  uint64
	clientKey        [32]byte
	serverKey        [32]byte
	nextSendSequence uint64
	nextRecvSequence uint64
	lastGeneration   uint64
	pending          BrokerControlRequestV1
	hasPending       bool
	closed           bool
}

func OpenBrokerAuthenticatedControlTransportV1(
	ctx context.Context,
	socket BrokerPacketSocketV1,
	ticket BrokerLauncherTicketV1,
	binding BrokerPeerBindingV1,
	nowNS uint64,
	clientNonce [32]byte,
) (*BrokerAuthenticatedControlTransportV1, error) {
	if socket == nil {
		return nil, ErrBrokerControlInvalidV1
	}
	handshake, err := NewBrokerLauncherHandshakeV1(ticket, binding)
	if err != nil {
		_ = socket.CloseV1()
		return nil, err
	}
	hello, err := handshake.StartV1(nowNS, clientNonce)
	if err != nil || sendExactBrokerPacketV1(ctx, socket, hello) != nil {
		handshake.failV1()
		_ = socket.CloseV1()
		return nil, ErrBrokerControlSendV1
	}
	challenge, observed, err := socket.ReceivePacketV1(
		ctx,
		BrokerIPCHeaderBytesV1+144+BrokerIPCAuthTagBytesV1,
	)
	if err != nil || observed.validateNoRightsV1(binding.Server.Credentials) != nil {
		handshake.failV1()
		_ = socket.CloseV1()
		return nil, ErrBrokerControlPeerV1
	}
	finish, err := handshake.AcceptChallengeV1(challenge)
	if err != nil || sendExactBrokerPacketV1(ctx, socket, finish) != nil {
		handshake.failV1()
		_ = socket.CloseV1()
		return nil, ErrBrokerControlPeerV1
	}
	serverFinish, observed, err := socket.ReceivePacketV1(
		ctx,
		BrokerIPCHeaderBytesV1+64+BrokerIPCAuthTagBytesV1,
	)
	if err != nil || observed.validateNoRightsV1(binding.Server.Credentials) != nil ||
		handshake.AcceptServerFinishV1(serverFinish) != nil {
		handshake.failV1()
		_ = socket.CloseV1()
		return nil, ErrBrokerControlPeerV1
	}
	transport := &BrokerAuthenticatedControlTransportV1{
		socket:           socket,
		peerBinding:      handshake.peerBindingDigest,
		peerCredentials:  binding.Server.Credentials,
		connectionEpoch:  handshake.connectionEpoch,
		clientKey:        handshake.clientKey,
		serverKey:        handshake.serverKey,
		nextSendSequence: 3,
		nextRecvSequence: 3,
	}
	handshake.clientKey = [32]byte{}
	handshake.serverKey = [32]byte{}
	return transport, nil
}

func sendExactBrokerPacketV1(
	ctx context.Context,
	socket BrokerPacketSocketV1,
	packet []byte,
) error {
	written, err := socket.SendPacketV1(ctx, packet, nil)
	if err != nil || written != len(packet) {
		return ErrBrokerControlSendV1
	}
	return nil
}

func (t *BrokerAuthenticatedControlTransportV1) PeerBindingV1() [32]byte {
	if t == nil {
		return [32]byte{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return [32]byte{}
	}
	return t.peerBinding
}

func (t *BrokerAuthenticatedControlTransportV1) SendV1(
	ctx context.Context,
	request BrokerControlRequestV1,
	object *BrokerControlObjectV1,
) (BrokerControlSendDispositionV1, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.hasPending || request.RequestGeneration != t.lastGeneration+1 ||
		t.nextSendSequence == 0 || t.nextSendSequence == ^uint64(0) {
		return BrokerControlSendNotTransferredV1, ErrBrokerControlClosedV1
	}
	wantsFD := request.Operation == BrokerControlInstallAuthorityV1 ||
		request.Operation == BrokerControlInstallCredentialV1
	if wantsFD != (object != nil) {
		return BrokerControlSendNotTransferredV1, ErrBrokerControlInvalidV1
	}
	var file *os.File
	if object != nil {
		file = object.FileV1()
		if file == nil {
			return BrokerControlSendNotTransferredV1, ErrBrokerControlInvalidV1
		}
	}
	packet, err := t.requestPacketLockedV1(request, wantsFD)
	if err != nil {
		return BrokerControlSendNotTransferredV1, err
	}
	written, sendErr := t.socket.SendPacketV1(ctx, packet, file)
	if sendErr != nil {
		t.closeLockedV1()
		return BrokerControlSendNotTransferredV1, sendErr
	}
	if written != len(packet) {
		t.closeLockedV1()
		if written > 0 {
			return BrokerControlSendUncertainV1, nil
		}
		return BrokerControlSendNotTransferredV1, ErrBrokerControlSendV1
	}
	t.nextSendSequence++
	t.lastGeneration = request.RequestGeneration
	t.pending = request
	t.hasPending = true
	return BrokerControlSendTransferredV1, nil
}

func (t *BrokerAuthenticatedControlTransportV1) ReceiveV1(
	ctx context.Context,
	request BrokerControlRequestV1,
) (BrokerControlResponseV1, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || !t.hasPending || t.pending != request ||
		t.nextRecvSequence == 0 || t.nextRecvSequence == ^uint64(0) {
		return BrokerControlResponseV1{}, ErrBrokerControlClosedV1
	}
	packet, observed, err := t.socket.ReceivePacketV1(
		ctx,
		BrokerIPCHeaderBytesV1+BrokerIPCPrefixBytesV1+
			BrokerControlBodyBytesV1+BrokerIPCAuthTagBytesV1,
	)
	if err != nil || observed.validateNoRightsV1(t.peerCredentials) != nil {
		t.closeLockedV1()
		return BrokerControlResponseV1{}, ErrBrokerControlPeerV1
	}
	response, err := t.parseResponsePacketLockedV1(packet, request)
	if err != nil {
		t.closeLockedV1()
		return BrokerControlResponseV1{}, err
	}
	t.nextRecvSequence++
	t.pending = BrokerControlRequestV1{}
	t.hasPending = false
	return response, nil
}

func (t *BrokerAuthenticatedControlTransportV1) CloseV1() error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil
	}
	t.closed = true
	t.clientKey = [32]byte{}
	t.serverKey = [32]byte{}
	return t.socket.CloseV1()
}

func (t *BrokerAuthenticatedControlTransportV1) requestPacketLockedV1(
	request BrokerControlRequestV1,
	hasFD bool,
) ([]byte, error) {
	body, err := request.MarshalBinary()
	if err != nil {
		return nil, err
	}
	prefix := make([]byte, BrokerIPCPrefixBytesV1)
	putBrokerUint32V1(prefix[0:4], uint32(request.Operation))
	putBrokerUint64V1(prefix[8:16], request.absoluteDeadlineNS)
	putBrokerUint32V1(prefix[24:28], BrokerControlBodyBytesV1)
	payload := append(prefix, body...)
	flags := uint32(0)
	if hasFD {
		flags = BrokerIPCHasFDV1
	}
	header := BrokerIPCHeaderV1{
		ChannelKind:     BrokerIPCLauncherChannelV1,
		MessageType:     BrokerIPCRequestV1,
		Flags:           flags,
		PayloadBytes:    uint32(len(payload)),
		ConnectionEpoch: t.connectionEpoch,
		Sequence:        t.nextSendSequence,
		RequestID:       request.RequestGeneration,
	}
	headerRaw, err := header.MarshalBinary()
	if err != nil {
		return nil, err
	}
	tag := brokerHMACV1(
		t.clientKey[:],
		[]byte("tetra.ipc.packet.v1\x00"),
		headerRaw,
		payload,
	)
	return joinBrokerPacketV1(headerRaw, payload, tag), nil
}

func (t *BrokerAuthenticatedControlTransportV1) parseResponsePacketLockedV1(
	packet []byte,
	request BrokerControlRequestV1,
) (BrokerControlResponseV1, error) {
	wantBytes := BrokerIPCHeaderBytesV1 + BrokerIPCPrefixBytesV1 +
		BrokerControlBodyBytesV1 + BrokerIPCAuthTagBytesV1
	if len(packet) != wantBytes {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	headerRaw := packet[:BrokerIPCHeaderBytesV1]
	payloadEnd := wantBytes - BrokerIPCAuthTagBytesV1
	payload := packet[BrokerIPCHeaderBytesV1:payloadEnd]
	tag := packet[payloadEnd:]
	header, err := ParseBrokerIPCHeaderV1(headerRaw)
	if err != nil || header.MessageType != BrokerIPCResponseV1 ||
		header.Flags != BrokerIPCResponseFinalV1 ||
		header.PayloadBytes != BrokerIPCPrefixBytesV1+BrokerControlBodyBytesV1 ||
		header.ConnectionEpoch != t.connectionEpoch ||
		header.Sequence != t.nextRecvSequence ||
		header.RequestID != request.RequestGeneration {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	expectedTag := brokerHMACV1(
		t.serverKey[:],
		[]byte("tetra.ipc.packet.v1\x00"),
		headerRaw,
		payload,
	)
	if !hmac.Equal(tag, expectedTag) {
		return BrokerControlResponseV1{}, ErrBrokerControlPeerV1
	}
	prefix := payload[:BrokerIPCPrefixBytesV1]
	response, err := ParseBrokerControlResponseV1(payload[BrokerIPCPrefixBytesV1:])
	if err != nil || binary.BigEndian.Uint32(prefix[0:4]) != uint32(request.Operation) ||
		binary.BigEndian.Uint32(prefix[4:8]) != uint32(response.Status) ||
		binary.BigEndian.Uint64(prefix[8:16]) != 0 ||
		binary.BigEndian.Uint64(prefix[16:24]) != 0 ||
		binary.BigEndian.Uint32(prefix[24:28]) != BrokerControlBodyBytesV1 ||
		binary.BigEndian.Uint32(prefix[28:32]) != 0 {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	return response, nil
}

func (t *BrokerAuthenticatedControlTransportV1) closeLockedV1() {
	if t.closed {
		return
	}
	t.closed = true
	t.clientKey = [32]byte{}
	t.serverKey = [32]byte{}
	_ = t.socket.CloseV1()
}

type BrokerSeqpacketV1 struct {
	mu     sync.Mutex
	file   *os.File
	closed bool
}

func NewBrokerSeqpacketV1(file *os.File) (*BrokerSeqpacketV1, error) {
	if file == nil || file.Fd() >= uintptr(64*len(syscall.FdSet{}.Bits)) {
		return nil, ErrBrokerControlInvalidV1
	}
	kind, err := syscall.GetsockoptInt(int(file.Fd()), syscall.SOL_SOCKET, syscall.SO_TYPE)
	if err != nil || kind != syscall.SOCK_SEQPACKET {
		return nil, ErrBrokerControlInvalidV1
	}
	if err := syscall.SetsockoptInt(
		int(file.Fd()),
		syscall.SOL_SOCKET,
		syscall.SO_PASSCRED,
		1,
	); err != nil {
		return nil, err
	}
	if err := syscall.SetNonblock(int(file.Fd()), true); err != nil {
		return nil, err
	}
	return &BrokerSeqpacketV1{file: file}, nil
}

func (s *BrokerSeqpacketV1) SendPacketV1(
	ctx context.Context,
	packet []byte,
	file *os.File,
) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || len(packet) == 0 {
		return 0, ErrBrokerControlClosedV1
	}
	var ancillary []byte
	if file != nil {
		ancillary = syscall.UnixRights(int(file.Fd()))
	}
	return syscall.SendmsgN(
		int(s.file.Fd()),
		packet,
		ancillary,
		nil,
		syscall.MSG_DONTWAIT|syscall.MSG_NOSIGNAL,
	)
}

func (s *BrokerSeqpacketV1) ReceivePacketV1(
	ctx context.Context,
	maximum int,
) ([]byte, BrokerPacketObservationV1, error) {
	if maximum <= 0 || maximum > 256 {
		return nil, BrokerPacketObservationV1{}, ErrBrokerControlInvalidV1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, BrokerPacketObservationV1{}, ErrBrokerControlClosedV1
	}
	data := make([]byte, maximum)
	control := make([]byte, 52)
	for {
		n, controlBytes, flags, _, err := syscall.Recvmsg(
			int(s.file.Fd()),
			data,
			control,
			syscall.MSG_DONTWAIT|syscall.MSG_CMSG_CLOEXEC,
		)
		if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK) {
			if waitErr := waitBrokerReadableV1(ctx, int(s.file.Fd())); waitErr != nil {
				return nil, BrokerPacketObservationV1{}, waitErr
			}
			continue
		}
		if err != nil {
			return nil, BrokerPacketObservationV1{}, err
		}
		if n == 0 {
			return nil, BrokerPacketObservationV1{}, io.EOF
		}
		observation, parseErr := parseBrokerAncillaryV1(
			control[:controlBytes],
			flags,
		)
		if parseErr != nil {
			return nil, observation, parseErr
		}
		return append([]byte(nil), data[:n]...), observation, nil
	}
}

func (s *BrokerSeqpacketV1) CloseV1() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.file.Close()
}

func parseBrokerAncillaryV1(
	raw []byte,
	flags int,
) (BrokerPacketObservationV1, error) {
	observation := BrokerPacketObservationV1{
		MessageTruncated: flags&syscall.MSG_TRUNC != 0,
		ControlTruncated: flags&syscall.MSG_CTRUNC != 0,
	}
	messages, err := syscall.ParseSocketControlMessage(raw)
	if err != nil {
		return observation, err
	}
	for index := range messages {
		message := &messages[index]
		switch message.Header.Type {
		case syscall.SCM_CREDENTIALS:
			credentials, parseErr := syscall.ParseUnixCredentials(message)
			if parseErr != nil || observation.CredentialsCount == ^uint8(0) {
				return observation, ErrBrokerControlPeerV1
			}
			observation.CredentialsCount++
			observation.Credentials = BrokerCredentialsV1{
				UID: credentials.Uid,
				GID: credentials.Gid,
				PID: uint32(credentials.Pid),
			}
		case syscall.SCM_RIGHTS:
			rights, parseErr := syscall.ParseUnixRights(message)
			if parseErr != nil || observation.RightsCount == ^uint8(0) {
				return observation, ErrBrokerControlPeerV1
			}
			observation.RightsCount++
			for _, fd := range rights {
				if observation.ReceivedFDCount != ^uint8(0) {
					observation.ReceivedFDCount++
				}
				_ = syscall.Close(fd)
			}
		default:
			return observation, ErrBrokerControlPeerV1
		}
	}
	return observation, nil
}

func waitBrokerReadableV1(ctx context.Context, fd int) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(5 * time.Second)
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return context.DeadlineExceeded
	}
	var readSet syscall.FdSet
	index := fd / 64
	if index < 0 || index >= len(readSet.Bits) {
		return ErrBrokerControlInvalidV1
	}
	readSet.Bits[index] |= int64(1) << uint(fd%64)
	timeval := syscall.NsecToTimeval(remaining.Nanoseconds())
	ready, err := syscall.Select(fd+1, &readSet, nil, nil, &timeval)
	if err != nil {
		return err
	}
	if ready == 0 {
		return context.DeadlineExceeded
	}
	return ctx.Err()
}

type BrokerExecutableV1 struct {
	mu     sync.Mutex
	file   *os.File
	sha256 [32]byte
	bytes  uint64
	closed bool
}

func OpenBrokerExecutableV1(
	path string,
	expectedSHA256 [32]byte,
) (*BrokerExecutableV1, error) {
	if path == "" || expectedSHA256 == [32]byte{} {
		return nil, ErrBrokerControlInvalidV1
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	fd, err := syscall.Open(
		absolute,
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,
		0,
	)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "tetra-actor-broker")
	if file == nil {
		_ = syscall.Close(fd)
		return nil, ErrBrokerControlInvalidV1
	}
	fail := func(failure error) (*BrokerExecutableV1, error) {
		_ = file.Close()
		return nil, failure
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil ||
		stat.Mode&syscall.S_IFMT != syscall.S_IFREG || stat.Size <= 0 ||
		stat.Mode&0o022 != 0 || stat.Mode&0o111 == 0 {
		return fail(ErrBrokerControlInvalidV1)
	}
	observed, err := digestBrokerFileV1(file, uint64(stat.Size))
	if err != nil || observed != expectedSHA256 {
		return fail(ErrBrokerControlInvalidV1)
	}
	if err := verifyStaticPIEBrokerELFV1(file); err != nil {
		return fail(err)
	}
	return &BrokerExecutableV1{
		file:   file,
		sha256: expectedSHA256,
		bytes:  uint64(stat.Size),
	}, nil
}

func verifyStaticPIEBrokerELFV1(file *os.File) error {
	image, err := elf.NewFile(file)
	if err != nil {
		return ErrBrokerControlInvalidV1
	}
	defer image.Close()
	if image.Class != elf.ELFCLASS64 || image.Data != elf.ELFDATA2LSB ||
		image.Machine != elf.EM_X86_64 || image.Type != elf.ET_DYN {
		return ErrBrokerControlInvalidV1
	}
	loadCount := 0
	for _, program := range image.Progs {
		if program.Type == elf.PT_INTERP {
			return ErrBrokerControlInvalidV1
		}
		if program.Type == elf.PT_LOAD {
			loadCount++
		}
	}
	if loadCount == 0 {
		return ErrBrokerControlInvalidV1
	}
	libraries, err := image.ImportedLibraries()
	if err != nil || len(libraries) != 0 {
		return ErrBrokerControlInvalidV1
	}
	return nil
}

func (e *BrokerExecutableV1) FileV1() *os.File {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil
	}
	return e.file
}

func (e *BrokerExecutableV1) SHA256V1() [32]byte {
	if e == nil {
		return [32]byte{}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return [32]byte{}
	}
	return e.sha256
}

func (e *BrokerExecutableV1) CloseV1() error {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil
	}
	e.closed = true
	return e.file.Close()
}

type BrokerCandidateProcessV1 interface {
	KillAndReapV1(context.Context) error
}

type BrokerExecveatExecutorV1 interface {
	ExecveatV1(
		context.Context,
		*os.File,
		*os.File,
		*os.File,
	) (BrokerCandidateProcessV1, error)
}

func LaunchBrokerCandidateV1(
	ctx context.Context,
	executor BrokerExecveatExecutorV1,
	image *BrokerExecutableV1,
	controlSocket *os.File,
	ticket *os.File,
) (BrokerCandidateProcessV1, error) {
	if executor == nil || image == nil || controlSocket == nil || ticket == nil {
		return nil, ErrBrokerControlInvalidV1
	}
	imageFile := image.FileV1()
	if imageFile == nil {
		return nil, ErrBrokerControlInvalidV1
	}
	process, err := executor.ExecveatV1(
		ctx,
		imageFile,
		controlSocket,
		ticket,
	)
	if err != nil || process == nil {
		return nil, errors.Join(ErrBrokerControlSendV1, err)
	}
	return process, nil
}

type BrokerControlObjectKindV1 uint8

const (
	BrokerAuthorityObjectV1 BrokerControlObjectKindV1 = iota + 1
	BrokerCredentialObjectV1
)

type brokerCloserV1 interface {
	Close() error
}

type BrokerControlObjectV1 struct {
	mu     sync.Mutex
	kind   BrokerControlObjectKindV1
	bytes  uint64
	digest [32]byte
	file   *os.File
	closer brokerCloserV1
	closed bool
}

func NewBrokerAuthorityObjectV1(
	file *os.File,
	objectBytes uint64,
	completeDigest [32]byte,
) (*BrokerControlObjectV1, error) {
	if objectBytes == 0 || objectBytes > BrokerAuthorityBundleMaxBytesV1 ||
		completeDigest == [32]byte{} {
		return nil, ErrBrokerControlInvalidV1
	}
	if err := verifyBrokerMemfdV1(file, objectBytes); err != nil {
		return nil, err
	}
	observed, err := digestBrokerFileV1(file, objectBytes)
	if err != nil || observed != completeDigest {
		return nil, ErrBrokerControlInvalidV1
	}
	return &BrokerControlObjectV1{
		kind:   BrokerAuthorityObjectV1,
		bytes:  objectBytes,
		digest: completeDigest,
		file:   file,
		closer: file,
	}, nil
}

func NewBrokerCredentialObjectV1(
	file *os.File,
	objectBytes uint64,
	publicBundleDigest [32]byte,
) (*BrokerControlObjectV1, error) {
	if objectBytes == 0 || objectBytes > BrokerCredentialBundleMaxBytesV1 ||
		publicBundleDigest == [32]byte{} {
		return nil, ErrBrokerControlInvalidV1
	}
	if err := verifyBrokerMemfdV1(file, objectBytes); err != nil {
		return nil, err
	}
	return &BrokerControlObjectV1{
		kind:   BrokerCredentialObjectV1,
		bytes:  objectBytes,
		digest: publicBundleDigest,
		file:   file,
		closer: file,
	}, nil
}

func (o *BrokerControlObjectV1) FileV1() *os.File {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return nil
	}
	return o.file
}

func (o *BrokerControlObjectV1) closeOnceV1() error {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return nil
	}
	o.closed = true
	closer := o.closer
	o.mu.Unlock()
	if closer == nil {
		return ErrBrokerControlInvalidV1
	}
	return closer.Close()
}

func verifyBrokerMemfdV1(file *os.File, expectedBytes uint64) error {
	if file == nil || expectedBytes == 0 {
		return ErrBrokerControlInvalidV1
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(int(file.Fd()), &stat); err != nil ||
		stat.Mode&syscall.S_IFMT != syscall.S_IFREG || uint64(stat.Size) != expectedBytes {
		return ErrBrokerControlInvalidV1
	}
	offset, err := file.Seek(0, io.SeekCurrent)
	if err != nil || offset != 0 {
		return ErrBrokerControlInvalidV1
	}
	seals, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		file.Fd(),
		brokerFGetSealsV1,
		0,
	)
	if errno != 0 || seals&brokerRequiredMemfdSealsV1 != brokerRequiredMemfdSealsV1 {
		return ErrBrokerControlInvalidV1
	}
	target, err := os.Readlink("/proc/self/fd/" + fmt.Sprint(file.Fd()))
	if err != nil || (!strings.Contains(target, "/memfd:") &&
		!strings.HasPrefix(target, "memfd:")) {
		return ErrBrokerControlInvalidV1
	}
	return nil
}

func digestBrokerFileV1(file *os.File, objectBytes uint64) ([32]byte, error) {
	if objectBytes > uint64(^uint64(0)>>1) {
		return [32]byte{}, ErrBrokerControlInvalidV1
	}
	hash := sha256.New()
	reader := io.NewSectionReader(file, 0, int64(objectBytes))
	written, err := io.Copy(hash, reader)
	if err != nil || uint64(written) != objectBytes {
		return [32]byte{}, ErrBrokerControlInvalidV1
	}
	var result [32]byte
	copy(result[:], hash.Sum(nil))
	return result, nil
}

type BrokerControlSendDispositionV1 uint8

const (
	BrokerControlSendNotTransferredV1 BrokerControlSendDispositionV1 = iota
	BrokerControlSendTransferredV1
	BrokerControlSendUncertainV1
)

type BrokerControlTransportV1 interface {
	PeerBindingV1() [32]byte
	SendV1(
		context.Context,
		BrokerControlRequestV1,
		*BrokerControlObjectV1,
	) (BrokerControlSendDispositionV1, error)
	ReceiveV1(context.Context, BrokerControlRequestV1) (BrokerControlResponseV1, error)
	CloseV1() error
}

type BrokerControlClientV1 struct {
	mu                 sync.Mutex
	transport          BrokerControlTransportV1
	rootGeneration     uint64
	requestGeneration  uint64
	authorityInstalled bool
	credentialActive   bool
	drainStarted       bool
	terminal           bool
	lastResponse       BrokerControlResponseV1
	candidateProcess   BrokerCandidateProcessV1
}

func NewBrokerControlClientV1(
	transport BrokerControlTransportV1,
	expectedPeerBinding [32]byte,
	rootGeneration uint64,
) (*BrokerControlClientV1, error) {
	if transport == nil || expectedPeerBinding == [32]byte{} ||
		transport.PeerBindingV1() != expectedPeerBinding ||
		!validBrokerRootGenerationV1(rootGeneration) {
		return nil, ErrBrokerControlPeerV1
	}
	return &BrokerControlClientV1{
		transport:      transport,
		rootGeneration: rootGeneration,
	}, nil
}

func (c *BrokerControlClientV1) BindCandidateProcessV1(
	process BrokerCandidateProcessV1,
) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if process == nil || c.terminal || c.requestGeneration != 0 ||
		c.candidateProcess != nil {
		return ErrBrokerControlInvalidV1
	}
	c.candidateProcess = process
	return nil
}

func (c *BrokerControlClientV1) StatusV1(
	ctx context.Context,
) (BrokerControlResponseV1, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	request, err := c.requestLockedV1(BrokerControlQueryStatusV1)
	if err != nil {
		return BrokerControlResponseV1{}, err
	}
	return c.exchangeLockedV1(ctx, request, nil, false)
}

func (c *BrokerControlClientV1) InstallAuthorityV1(
	ctx context.Context,
	object *BrokerControlObjectV1,
	nowNS uint64,
) (BrokerControlResponseV1, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.authorityInstalled || c.requestGeneration != 0 ||
		object == nil || object.kind != BrokerAuthorityObjectV1 {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	deadline, ok := brokerDeadlineV1(nowNS, BrokerControlTimeoutNSV1)
	if !ok {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	request, err := c.requestLockedV1(BrokerControlInstallAuthorityV1)
	if err != nil {
		return BrokerControlResponseV1{}, err
	}
	request.ExpectedRootGeneration = c.rootGeneration
	request.OperationTimeoutNS = BrokerControlTimeoutNSV1
	request.ObjectBytes = object.bytes
	request.ObjectDigest = object.digest
	request.absoluteDeadlineNS = deadline
	response, err := c.exchangeLockedV1(ctx, request, object, true)
	if err == nil && response.Lifecycle == BrokerLifecycleStartingV1 {
		c.authorityInstalled = true
	} else if err == nil {
		c.failLockedV1(ctx)
		err = ErrBrokerControlInvalidV1
	}
	return response, err
}

func (c *BrokerControlClientV1) RefreshAuthorityV1(
	ctx context.Context,
	object *BrokerControlObjectV1,
	nowNS uint64,
) (BrokerControlResponseV1, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.lastResponse.Ready() || object == nil ||
		object.kind != BrokerAuthorityObjectV1 {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	deadline, ok := brokerDeadlineV1(nowNS, BrokerControlTimeoutNSV1)
	if !ok {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	request, err := c.requestLockedV1(BrokerControlInstallAuthorityV1)
	if err != nil {
		return BrokerControlResponseV1{}, err
	}
	request.ExpectedRootGeneration = c.rootGeneration
	request.OperationTimeoutNS = BrokerControlTimeoutNSV1
	request.ObjectBytes = object.bytes
	request.ObjectDigest = object.digest
	request.absoluteDeadlineNS = deadline
	response, err := c.exchangeLockedV1(ctx, request, object, true)
	if err == nil && !response.Ready() {
		c.failLockedV1(ctx)
		return response, ErrBrokerControlInvalidV1
	}
	return response, err
}

func (c *BrokerControlClientV1) AdoptCredentialV1(
	ctx context.Context,
	object *BrokerControlObjectV1,
	handoffNonce [32]byte,
	nowNS uint64,
) (BrokerControlResponseV1, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.authorityInstalled || c.credentialActive || c.requestGeneration != 1 ||
		object == nil || object.kind != BrokerCredentialObjectV1 ||
		handoffNonce == [32]byte{} {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	deadline, ok := brokerDeadlineV1(nowNS, BrokerControlTimeoutNSV1)
	if !ok {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	adopt, err := c.requestLockedV1(BrokerControlInstallCredentialV1)
	if err != nil {
		return BrokerControlResponseV1{}, err
	}
	adopt.ExpectedRootGeneration = c.rootGeneration
	adopt.OperationTimeoutNS = BrokerControlTimeoutNSV1
	adopt.ObjectBytes = object.bytes
	adopt.ObjectDigest = object.digest
	adopt.OperationBinding = handoffNonce
	adopt.absoluteDeadlineNS = deadline
	response, err := c.exchangeLockedV1(ctx, adopt, object, false)
	if err != nil {
		_ = object.closeOnceV1()
		c.failLockedV1(ctx)
		return response, err
	}
	if response.RootGeneration != adopt.ExpectedRootGeneration ||
		response.Lifecycle != BrokerLifecycleStartingV1 ||
		response.ReadinessBits&BrokerReadinessTLSCredentialV1 != 0 {
		_ = object.closeOnceV1()
		c.failLockedV1(ctx)
		return response, ErrBrokerControlInvalidV1
	}
	if err := object.closeOnceV1(); err != nil {
		c.failLockedV1(ctx)
		return response, err
	}
	confirm, err := c.requestLockedV1(BrokerControlConfirmCredentialCloseV1)
	if err != nil {
		c.failLockedV1(ctx)
		return BrokerControlResponseV1{}, err
	}
	confirm.ExpectedRootGeneration = adopt.ExpectedRootGeneration
	confirm.OperationTimeoutNS = adopt.OperationTimeoutNS
	confirm.ObjectBytes = adopt.ObjectBytes
	confirm.ObjectDigest = adopt.ObjectDigest
	confirm.OperationBinding = adopt.OperationBinding
	confirm.absoluteDeadlineNS = adopt.absoluteDeadlineNS
	response, err = c.exchangeLockedV1(ctx, confirm, nil, false)
	if err != nil {
		return response, err
	}
	if response.RootGeneration != confirm.ExpectedRootGeneration ||
		response.Lifecycle != BrokerLifecycleStartingV1 ||
		response.ReadinessBits&BrokerReadinessTLSCredentialV1 == 0 {
		c.failLockedV1(ctx)
		return response, ErrBrokerControlInvalidV1
	}
	c.credentialActive = true
	return response, nil
}

func (c *BrokerControlClientV1) BeginDrainV1(
	ctx context.Context,
	candidateArtifactDigest [32]byte,
	nowNS uint64,
) (BrokerControlResponseV1, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.drainStarted || candidateArtifactDigest == [32]byte{} ||
		!c.lastResponse.Ready() {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	deadline, ok := brokerDeadlineV1(nowNS, BrokerDrainTimeoutNSV1)
	if !ok {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	request, err := c.requestLockedV1(BrokerControlBeginDrainV1)
	if err != nil {
		return BrokerControlResponseV1{}, err
	}
	request.ExpectedRootGeneration = c.rootGeneration
	request.OperationTimeoutNS = BrokerDrainTimeoutNSV1
	request.OperationBinding = candidateArtifactDigest
	request.absoluteDeadlineNS = deadline
	response, err := c.exchangeLockedV1(ctx, request, nil, false)
	if err == nil && response.Lifecycle == BrokerLifecycleDrainingV1 {
		c.drainStarted = true
	} else if err == nil {
		c.failLockedV1(ctx)
		err = ErrBrokerControlInvalidV1
	}
	return response, err
}

func (c *BrokerControlClientV1) DrainStatusV1(
	ctx context.Context,
) (BrokerControlResponseV1, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.drainStarted {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	request, err := c.requestLockedV1(BrokerControlDrainStatusV1)
	if err != nil {
		return BrokerControlResponseV1{}, err
	}
	response, err := c.exchangeLockedV1(ctx, request, nil, false)
	if err == nil && response.Lifecycle != BrokerLifecycleDrainingV1 &&
		response.Lifecycle != BrokerLifecycleDrainedV1 {
		c.failLockedV1(ctx)
		return response, ErrBrokerControlInvalidV1
	}
	return response, err
}

func (c *BrokerControlClientV1) ShutdownDrainedV1(
	ctx context.Context,
) (BrokerControlResponseV1, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.lastResponse.Drained() {
		return BrokerControlResponseV1{}, ErrBrokerControlInvalidV1
	}
	request, err := c.requestLockedV1(BrokerControlShutdownDrainedV1)
	if err != nil {
		return BrokerControlResponseV1{}, err
	}
	request.ExpectedRootGeneration = c.rootGeneration
	response, err := c.exchangeLockedV1(ctx, request, nil, false)
	if err == nil && response.Lifecycle != BrokerLifecycleShutdownV1 {
		c.failLockedV1(ctx)
		return response, ErrBrokerControlInvalidV1
	}
	return response, err
}

func (c *BrokerControlClientV1) CloseV1() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.terminal {
		return nil
	}
	c.terminal = true
	return c.transport.CloseV1()
}

func (c *BrokerControlClientV1) requestLockedV1(
	operation BrokerControlOperationV1,
) (BrokerControlRequestV1, error) {
	if c.terminal || c.requestGeneration >= uint64(^uint64(0)>>1) {
		return BrokerControlRequestV1{}, ErrBrokerControlClosedV1
	}
	c.requestGeneration++
	return BrokerControlRequestV1{
		Operation:         operation,
		RequestGeneration: c.requestGeneration,
	}, nil
}

func (c *BrokerControlClientV1) exchangeLockedV1(
	ctx context.Context,
	request BrokerControlRequestV1,
	object *BrokerControlObjectV1,
	closeAfterSend bool,
) (BrokerControlResponseV1, error) {
	if err := request.validateV1(); err != nil {
		return BrokerControlResponseV1{}, err
	}
	disposition, sendErr := c.transport.SendV1(ctx, request, object)
	if sendErr != nil || disposition == BrokerControlSendNotTransferredV1 {
		if object != nil {
			_ = object.closeOnceV1()
		}
		c.failLockedV1(ctx)
		return BrokerControlResponseV1{}, errors.Join(ErrBrokerControlSendV1, sendErr)
	}
	if disposition == BrokerControlSendUncertainV1 {
		if object != nil {
			_ = object.closeOnceV1()
		}
		c.failLockedV1(ctx)
		return BrokerControlResponseV1{}, ErrBrokerControlUncertainV1
	}
	if disposition != BrokerControlSendTransferredV1 {
		c.failLockedV1(ctx)
		return BrokerControlResponseV1{}, ErrBrokerControlSendV1
	}
	if closeAfterSend && object != nil {
		if err := object.closeOnceV1(); err != nil {
			c.failLockedV1(ctx)
			return BrokerControlResponseV1{}, err
		}
	}
	response, err := c.transport.ReceiveV1(ctx, request)
	if err != nil || response.validateV1() != nil ||
		response.RequestGeneration != request.RequestGeneration {
		c.failLockedV1(ctx)
		if err == nil {
			err = ErrBrokerControlInvalidV1
		}
		return BrokerControlResponseV1{}, err
	}
	c.rootGeneration = response.RootGeneration
	c.lastResponse = response
	if response.Status != BrokerControlOKV1 {
		return response, &BrokerControlFailureV1{Response: response}
	}
	return response, nil
}

func (c *BrokerControlClientV1) failLockedV1(ctx context.Context) {
	if c.terminal {
		return
	}
	c.terminal = true
	_ = c.transport.CloseV1()
	if c.candidateProcess != nil {
		_ = c.candidateProcess.KillAndReapV1(ctx)
		c.candidateProcess = nil
	}
}

type BrokerControlFailureV1 struct {
	Response BrokerControlResponseV1
}

func (e *BrokerControlFailureV1) Error() string {
	return fmt.Sprintf("actornet: broker control status %d", e.Response.Status)
}

type BrokerDeploymentIdentityV1 struct {
	ImageSHA256       [32]byte
	NodeEpoch         uint64
	MembershipVersion uint64
	RouteVersion      uint64
}

func (i BrokerDeploymentIdentityV1) validateV1() error {
	if i.ImageSHA256 == [32]byte{} || i.NodeEpoch == 0 ||
		i.MembershipVersion == 0 || i.RouteVersion == 0 {
		return ErrBrokerControlInvalidV1
	}
	return nil
}

type BrokerPreflightTokenV1 struct {
	generation uint64
	identity   BrokerDeploymentIdentityV1
}

type BrokerDeploymentMachineV1 struct {
	mu                  sync.Mutex
	current             BrokerDeploymentIdentityV1
	candidate           BrokerDeploymentIdentityV1
	preflightGeneration uint64
	preflightOpen       bool
	candidateReady      bool
	currentDrainStarted bool
}

func NewBrokerDeploymentMachineV1(
	current BrokerDeploymentIdentityV1,
) (*BrokerDeploymentMachineV1, error) {
	if err := current.validateV1(); err != nil {
		return nil, err
	}
	return &BrokerDeploymentMachineV1{current: current}, nil
}

func (m *BrokerDeploymentMachineV1) BeginPreflightV1(
	candidate BrokerDeploymentIdentityV1,
) (BrokerPreflightTokenV1, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := candidate.validateV1(); err != nil {
		return BrokerPreflightTokenV1{}, err
	}
	if m.preflightOpen || candidate.NodeEpoch <= m.current.NodeEpoch ||
		candidate.MembershipVersion <= m.current.MembershipVersion ||
		candidate.RouteVersion <= m.current.RouteVersion {
		return BrokerPreflightTokenV1{}, ErrBrokerDeploymentRollbackV1
	}
	if m.preflightGeneration == ^uint64(0) {
		return BrokerPreflightTokenV1{}, ErrBrokerControlInvalidV1
	}
	m.preflightGeneration++
	m.preflightOpen = true
	m.candidate = candidate
	return BrokerPreflightTokenV1{
		generation: m.preflightGeneration,
		identity:   candidate,
	}, nil
}

func (m *BrokerDeploymentMachineV1) FailPreflightV1(token BrokerPreflightTokenV1) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.validPreflightTokenLockedV1(token) {
		return
	}
	m.preflightOpen = false
	m.candidate = BrokerDeploymentIdentityV1{}
	m.candidateReady = false
}

func (m *BrokerDeploymentMachineV1) PassPreflightV1(
	token BrokerPreflightTokenV1,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.validPreflightTokenLockedV1(token) {
		return ErrBrokerControlInvalidV1
	}
	m.candidateReady = true
	return nil
}

func (m *BrokerDeploymentMachineV1) BeginCurrentDrainV1(
	token BrokerPreflightTokenV1,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.validPreflightTokenLockedV1(token) || !m.candidateReady ||
		m.currentDrainStarted {
		return ErrBrokerControlInvalidV1
	}
	m.currentDrainStarted = true
	return nil
}

func (m *BrokerDeploymentMachineV1) CommitCutoverV1(
	token BrokerPreflightTokenV1,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.validPreflightTokenLockedV1(token) || !m.candidateReady ||
		!m.currentDrainStarted {
		return ErrBrokerControlInvalidV1
	}
	m.current = m.candidate
	m.candidate = BrokerDeploymentIdentityV1{}
	m.preflightOpen = false
	m.candidateReady = false
	m.currentDrainStarted = false
	return nil
}

func (m *BrokerDeploymentMachineV1) CurrentV1() BrokerDeploymentIdentityV1 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current
}

func (m *BrokerDeploymentMachineV1) CurrentDrainStartedV1() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.currentDrainStarted
}

func (m *BrokerDeploymentMachineV1) validPreflightTokenLockedV1(
	token BrokerPreflightTokenV1,
) bool {
	return m.preflightOpen && token.generation == m.preflightGeneration &&
		token.identity == m.candidate
}

func validBrokerRootGenerationV1(value uint64) bool {
	return value != 0 && value <= uint64(^uint32(0))
}

func brokerDeadlineV1(nowNS, deltaNS uint64) (uint64, bool) {
	if deltaNS == 0 || nowNS > ^uint64(0)-deltaNS {
		return 0, false
	}
	return nowNS + deltaNS, true
}

func allZeroBrokerBytesV1(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func BrokerDeploymentContractDigestV1(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

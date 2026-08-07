package trustbootstrap

import (
	"bytes"
	"errors"
)

const (
	OperationInstallAuthority          uint32 = 2
	OperationInstallTLSCredentialAdopt uint32 = 6
	OperationConfirmSenderClosed       uint32 = 7

	TLSCredentialValid  uint8  = 128
	controlRequestBytes        = 128
	handoffTimeoutNS    uint64 = 5_000_000_000
)

type ControlRequest struct {
	Operation          uint32
	RequestGeneration  uint64
	RootGeneration     uint64
	TimeoutNS          uint64
	ObjectBytes        uint64
	ObjectDigest       [32]byte
	OperationBinding   [32]byte
	Flags              uint32
	AbsoluteDeadlineNS uint64
	HasFD              bool
	CredentialCount    int
	RightsCount        int
}

type HandoffBinding struct {
	RootGeneration uint64
	ObjectBytes    uint64
	PublicDigest   [32]byte
	Nonce          [32]byte
	DeadlineNS     uint64
}

func (binding HandoffBinding) Operation6() ControlRequest {
	return ControlRequest{
		Operation:          OperationInstallTLSCredentialAdopt,
		RequestGeneration:  2,
		RootGeneration:     binding.RootGeneration,
		TimeoutNS:          handoffTimeoutNS,
		ObjectBytes:        binding.ObjectBytes,
		ObjectDigest:       binding.PublicDigest,
		OperationBinding:   binding.Nonce,
		AbsoluteDeadlineNS: binding.DeadlineNS,
		HasFD:              true,
		CredentialCount:    1,
		RightsCount:        1,
	}
}

func (binding HandoffBinding) Operation7() ControlRequest {
	return ControlRequest{
		Operation:          OperationConfirmSenderClosed,
		RequestGeneration:  3,
		RootGeneration:     binding.RootGeneration,
		TimeoutNS:          handoffTimeoutNS,
		ObjectBytes:        binding.ObjectBytes,
		ObjectDigest:       binding.PublicDigest,
		OperationBinding:   binding.Nonce,
		AbsoluteDeadlineNS: binding.DeadlineNS,
		CredentialCount:    1,
	}
}

type HandoffMachine struct {
	stage         uint8
	readiness     uint8
	authorityRoot uint64
	binding       HandoffBinding
	failed        bool
}

func NewHandoffMachine() *HandoffMachine { return &HandoffMachine{} }

func (machine *HandoffMachine) ReadinessBits() uint8 { return machine.readiness }

func (machine *HandoffMachine) Apply(request ControlRequest, receiverClosed bool) error {
	if machine.failed {
		return errors.New("handoff machine is terminal")
	}
	var err error
	switch machine.stage {
	case 0:
		err = validateAuthorityRequest(request)
		if err == nil {
			machine.authorityRoot = request.RootGeneration
			machine.readiness = 127
			machine.stage = 1
		}
	case 1:
		err = machine.adopt(request, receiverClosed)
	case 2:
		err = machine.confirm(request)
	default:
		err = errors.New("handoff request after completion")
	}
	if err != nil {
		machine.failed = true
		machine.readiness &^= TLSCredentialValid
	}
	return err
}

func validateAuthorityRequest(request ControlRequest) error {
	if request.Operation != OperationInstallAuthority || request.RequestGeneration != 1 ||
		request.RootGeneration == 0 || request.ObjectBytes == 0 ||
		isZero32(request.ObjectDigest) || !isZero32(request.OperationBinding) ||
		request.TimeoutNS != handoffTimeoutNS || request.Flags != 0 ||
		!request.HasFD || request.CredentialCount != 1 || request.RightsCount != 1 {
		return errors.New("authority installation request mismatch")
	}
	return nil
}

func (machine *HandoffMachine) adopt(request ControlRequest, receiverClosed bool) error {
	if request.Operation != OperationInstallTLSCredentialAdopt ||
		request.RequestGeneration != 2 || request.RootGeneration != machine.authorityRoot ||
		request.ObjectBytes == 0 || request.ObjectBytes > credentialMaximumBytes ||
		isZero32(request.ObjectDigest) || isZero32(request.OperationBinding) ||
		request.TimeoutNS != handoffTimeoutNS || request.AbsoluteDeadlineNS == 0 ||
		request.Flags != 0 || !request.HasFD ||
		request.CredentialCount != 1 || request.RightsCount != 1 || !receiverClosed {
		return errors.New("credential adoption request mismatch")
	}
	machine.binding = HandoffBinding{
		RootGeneration: request.RootGeneration,
		ObjectBytes:    request.ObjectBytes,
		PublicDigest:   request.ObjectDigest,
		Nonce:          request.OperationBinding,
		DeadlineNS:     request.AbsoluteDeadlineNS,
	}
	machine.stage = 2
	return nil
}

func (machine *HandoffMachine) confirm(request ControlRequest) error {
	expected := machine.binding.Operation7()
	if request.Operation != expected.Operation ||
		request.RequestGeneration != expected.RequestGeneration ||
		request.RootGeneration != expected.RootGeneration ||
		request.TimeoutNS != expected.TimeoutNS ||
		request.ObjectBytes != expected.ObjectBytes ||
		request.ObjectDigest != expected.ObjectDigest ||
		request.OperationBinding != expected.OperationBinding ||
		request.AbsoluteDeadlineNS != expected.AbsoluteDeadlineNS ||
		request.Flags != 0 || request.HasFD || request.RightsCount != 0 ||
		request.CredentialCount != 1 {
		return errors.New("credential sender-close confirmation mismatch")
	}
	machine.stage = 3
	machine.readiness |= TLSCredentialValid
	return nil
}

func EncodeControlRequest(request ControlRequest) ([]byte, error) {
	if request.Flags != 0 {
		return nil, errors.New("control request flags must be zero")
	}
	raw := make([]byte, controlRequestBytes)
	putU16(raw[0:2], 1)
	putU16(raw[2:4], controlRequestBytes)
	putU32(raw[4:8], request.Operation)
	putU64(raw[8:16], request.RequestGeneration)
	putU64(raw[16:24], request.RootGeneration)
	putU64(raw[24:32], request.TimeoutNS)
	putU64(raw[32:40], request.ObjectBytes)
	copy(raw[40:72], request.ObjectDigest[:])
	copy(raw[72:104], request.OperationBinding[:])
	return raw, nil
}

func DecodeControlRequest(raw []byte) (ControlRequest, error) {
	if len(raw) != controlRequestBytes || readU16(raw[0:2]) != 1 ||
		readU16(raw[2:4]) != controlRequestBytes ||
		!bytes.Equal(raw[108:128], make([]byte, 20)) {
		return ControlRequest{}, errors.New("control request ABI mismatch")
	}
	request := ControlRequest{
		Operation:         readU32(raw[4:8]),
		RequestGeneration: readU64(raw[8:16]),
		RootGeneration:    readU64(raw[16:24]),
		TimeoutNS:         readU64(raw[24:32]),
		ObjectBytes:       readU64(raw[32:40]),
		Flags:             readU32(raw[104:108]),
	}
	copy(request.ObjectDigest[:], raw[40:72])
	copy(request.OperationBinding[:], raw[72:104])
	if request.Flags != 0 {
		return ControlRequest{}, errors.New("control request flags must be zero")
	}
	return request, nil
}

func readU64(raw []byte) uint64 {
	var value uint64
	for _, current := range raw {
		value = value<<8 | uint64(current)
	}
	return value
}

func isZero32(value [32]byte) bool { return value == ([32]byte{}) }

//go:build linux

package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"syscall"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const MaxSemanticFrameBytes = 64 * 1024

func NewSemanticSocketPair() (*os.File, *os.File, error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, coded("PROXY_SEQPACKET_CREATE_FAILED", err)
	}
	brokerSide := os.NewFile(uintptr(fds[0]), "tetra-proxy-broker")
	candidateSide := os.NewFile(uintptr(fds[1]), "tetra-proxy-candidate")
	complete := false
	defer func() {
		if !complete {
			_ = brokerSide.Close()
			_ = candidateSide.Close()
		}
	}()
	for _, fd := range fds {
		kind, err := syscall.GetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_TYPE)
		if err != nil || kind != syscall.SOCK_SEQPACKET {
			return nil, nil, coded("PROXY_SEQPACKET_TYPE_MISMATCH", err)
		}
	}
	complete = true
	return brokerSide, candidateSide, nil
}

func sendPacket(file *os.File, payload []byte) error {
	if file == nil || len(payload) == 0 || len(payload) > MaxSemanticFrameBytes {
		return coded("PROXY_FRAME_TOO_LARGE", nil)
	}
	n, err := syscall.SendmsgN(int(file.Fd()), payload, nil, nil, 0)
	if err != nil {
		return coded("PROXY_FRAME_WRITE_FAILED", err)
	}
	if n != len(payload) {
		return coded("PROXY_FRAME_WRITE_FAILED", syscall.EMSGSIZE)
	}
	return nil
}

func receivePacket(file *os.File) ([]byte, error) {
	if file == nil {
		return nil, coded("PROXY_FRAME_READ_FAILED", nil)
	}
	buffer := make([]byte, MaxSemanticFrameBytes)
	n, _, flags, _, err := syscall.Recvmsg(int(file.Fd()), buffer, nil, syscall.MSG_TRUNC)
	if err != nil {
		return nil, coded("PROXY_FRAME_READ_FAILED", err)
	}
	if n == 0 {
		return nil, coded("PROXY_CHANNEL_REVOKED", nil)
	}
	if n > MaxSemanticFrameBytes || flags&syscall.MSG_TRUNC != 0 {
		return nil, coded("PROXY_FRAME_TOO_LARGE", nil)
	}
	return buffer[:n], nil
}

func canonicalMessage(value any) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.Canonicalize(data)
}

func decodeMessage(data []byte, value any) error {
	canonicalBytes, err := canonical.Canonicalize(data)
	if err != nil || string(canonicalBytes) != string(data) {
		return coded("PROXY_FRAME_INVALID", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return coded("PROXY_FRAME_INVALID", err)
	}
	if decoder.More() {
		return coded("PROXY_FRAME_INVALID", errors.New("trailing JSON"))
	}
	return nil
}

func ServeOne(ctx context.Context, channel *os.File, p *Proxy) error {
	payload, err := receivePacket(channel)
	if err != nil {
		return err
	}
	var request SemanticRequest
	if err := decodeMessage(payload, &request); err != nil {
		return err
	}
	response, handleErr := p.Handle(ctx, request)
	if handleErr != nil {
		response = SemanticResponse{ErrorCode: CodeOf(handleErr), ErrorMessage: CodeOf(handleErr)}
	}
	encoded, err := canonicalMessage(response)
	if err != nil {
		return coded("PROXY_FRAME_INVALID", err)
	}
	return sendPacket(channel, encoded)
}

func Call(channel *os.File, request SemanticRequest) (SemanticResponse, error) {
	encoded, err := canonicalMessage(request)
	if err != nil {
		return SemanticResponse{}, coded("PROXY_FRAME_INVALID", err)
	}
	if err := sendPacket(channel, encoded); err != nil {
		return SemanticResponse{}, err
	}
	payload, err := receivePacket(channel)
	if err != nil {
		return SemanticResponse{}, err
	}
	var response SemanticResponse
	if err := decodeMessage(payload, &response); err != nil {
		return SemanticResponse{}, err
	}
	if response.ErrorCode != "" {
		return SemanticResponse{}, coded(response.ErrorCode, nil)
	}
	return response, nil
}

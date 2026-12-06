package actornet

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"syscall"
	"time"
)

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

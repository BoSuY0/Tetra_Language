package runtimeabi

import (
	"crypto/sha256"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"syscall"
)

const (
	TransientDataFdLeaseCapacityV1    = 24
	TransientDataFdLeaseBytesV1       = 128
	TransientDataFdLeaseAlignV1       = 64
	TransientDataFdSurfaceFrameMaxV1  = 8
	TransientDataFdSurfaceGPUMaxV1    = 16
	TransientDataFdFrameRemoteBytesV1 = 268435456
	TransientDataFdGPURemoteBytesV1   = 268435456
	linuxFGetSealsV1                  = 1034
	linuxRequiredMemfdSealsV1         = 0x0f
)

type TransientDataFdStateV1 uint8

const (
	TransientDataFdFreeV1 TransientDataFdStateV1 = iota
	TransientDataFdBuildingV1
	TransientDataFdSealedV1
	TransientDataFdSendReservedV1
	TransientDataFdSendEnteredV1
	TransientDataFdRemoteOwnedV1
	TransientDataFdClosedV1
	TransientDataFdRetiredV1
)

type TransientDataFdSubtypeV1 uint32

const (
	TransientDataFdSurfaceFrameV1 TransientDataFdSubtypeV1 = iota + 1
	TransientDataFdSurfaceGPUV1
)

type TransientDataFdLeaseV1 struct {
	Control              atomic.Uint64
	RawFD                int32
	Subtype              uint32
	OwnerDomainHandle    uint64
	TransferObjectHandle uint64
	LogicalBytes         uint64
	MappedBytes          uint64
	ContentDigest        [32]byte
	PolicyDigest         [32]byte
	ReservedZero         [16]byte
}

type TransientDataFdLeaseRegistryV1 struct {
	Leases [TransientDataFdLeaseCapacityV1]TransientDataFdLeaseV1
}

func PackTransientDataFdControlV1(state TransientDataFdStateV1, generation uint32) (uint64, bool) {
	if state > TransientDataFdRetiredV1 || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(state), true
}

func UnpackTransientDataFdControlV1(word uint64) (
	state TransientDataFdStateV1,
	generation uint32,
	ok bool,
) {
	if word&0xffffff00 != 0 {
		return 0, 0, false
	}
	state = TransientDataFdStateV1(word)
	generation = uint32(word >> 32)
	if state > TransientDataFdRetiredV1 || generation == 0 {
		return 0, 0, false
	}
	return state, generation, true
}

func EncodeTransientDataFdHandleV1(slot uint32, generation uint32) uint64 {
	if slot >= TransientDataFdLeaseCapacityV1 || generation == 0 {
		return 0
	}
	return uint64(generation)<<32 | uint64(slot+1)
}

type TransientDataFdLeaseModelV1 struct {
	Lease       TransientDataFdLeaseV1
	slot        uint32
	generation  uint32
	sendAttempt atomic.Bool
	localClosed atomic.Bool
	disposition IPCTransferDispositionV1
	mu          sync.Mutex
}

func NewTransientDataFdLeaseModelV1(
	slot uint32,
	generation uint32,
	subtype TransientDataFdSubtypeV1,
	ownerDomainHandle uint64,
	transferObjectHandle uint64,
	logicalBytes uint64,
	mappedBytes uint64,
	contentDigest [32]byte,
	policyDigest [32]byte,
) (*TransientDataFdLeaseModelV1, error) {
	if slot >= TransientDataFdLeaseCapacityV1 || generation == 0 ||
		(subtype != TransientDataFdSurfaceFrameV1 && subtype != TransientDataFdSurfaceGPUV1) ||
		ownerDomainHandle == 0 || transferObjectHandle == 0 || logicalBytes == 0 ||
		mappedBytes == 0 || logicalBytes > mappedBytes || isZeroDigestV1(contentDigest) ||
		isZeroDigestV1(policyDigest) {
		return nil, fmt.Errorf("TFD1001 invalid transient fd lease identity")
	}
	if _, _, ok := DecodeKernelHandleV1(ownerDomainHandle); !ok {
		return nil, fmt.Errorf("TFD1001 invalid transient owner-domain handle")
	}
	if _, _, ok := DecodeKernelHandleV1(transferObjectHandle); !ok {
		return nil, fmt.Errorf("TFD1001 invalid transfer-object handle")
	}
	if (subtype == TransientDataFdSurfaceFrameV1 && slot >= TransientDataFdSurfaceFrameMaxV1) ||
		(subtype == TransientDataFdSurfaceGPUV1 && slot < TransientDataFdSurfaceFrameMaxV1) ||
		mappedBytes%4096 != 0 {
		return nil, fmt.Errorf("TFD1002 subtype partition or sealed mapping extent mismatch")
	}
	limit := uint64(TransientDataFdFrameRemoteBytesV1)
	if subtype == TransientDataFdSurfaceGPUV1 {
		limit = uint64(TransientDataFdGPURemoteBytesV1)
	}
	if logicalBytes > limit || mappedBytes > limit {
		return nil, fmt.Errorf("TFD1002 transient fd byte governor exceeded")
	}
	model := &TransientDataFdLeaseModelV1{slot: slot, generation: generation}
	model.Lease.RawFD = -1
	model.Lease.Subtype = uint32(subtype)
	model.Lease.OwnerDomainHandle = ownerDomainHandle
	model.Lease.TransferObjectHandle = transferObjectHandle
	model.Lease.LogicalBytes = logicalBytes
	model.Lease.MappedBytes = mappedBytes
	model.Lease.ContentDigest = contentDigest
	model.Lease.PolicyDigest = policyDigest
	word, _ := PackTransientDataFdControlV1(TransientDataFdBuildingV1, model.generation)
	model.Lease.Control.Store(word)
	return model, nil
}

// PublishSealedV1 authenticates the actual Linux memfd rather than accepting
// caller assertions. Exact seals also prove that no writable shared mapping
// survived F_ADD_SEALS, and the content digest is recomputed with pread.
func (model *TransientDataFdLeaseModelV1) PublishSealedV1(rawFD int) error {
	if model == nil || rawFD < 0 {
		return fmt.Errorf("TFD1012 invalid transient memfd")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	handle := model.HandleV1()
	fail := func(cause error) error {
		_ = syscall.Close(rawFD)
		model.localClosed.Store(true)
		closed, _ := PackTransientDataFdControlV1(TransientDataFdClosedV1, model.generation)
		building, _ := PackTransientDataFdControlV1(TransientDataFdBuildingV1, model.generation)
		model.Lease.Control.CompareAndSwap(building, closed)
		return cause
	}
	building, _ := PackTransientDataFdControlV1(TransientDataFdBuildingV1, model.generation)
	if model.Lease.Control.Load() != building {
		return fail(fmt.Errorf("TFD1013 transient lease is not BUILDING"))
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(rawFD, &stat); err != nil || stat.Size != int64(model.Lease.MappedBytes) ||
		stat.Mode&syscall.S_IFMT != syscall.S_IFREG ||
		stat.Nlink != 0 {
		return fail(fmt.Errorf("TFD1014 memfd identity or exact extent mismatch"))
	}
	fdFlags, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		uintptr(rawFD),
		uintptr(syscall.F_GETFD),
		0,
	)
	if errno != 0 || fdFlags&syscall.FD_CLOEXEC == 0 {
		return fail(fmt.Errorf("TFD1015 memfd lacks FD_CLOEXEC"))
	}
	openFlags, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		uintptr(rawFD),
		uintptr(syscall.F_GETFL),
		0,
	)
	if errno != 0 || int(openFlags)&syscall.O_ACCMODE != syscall.O_RDWR ||
		int(openFlags)&syscall.O_APPEND != 0 {
		return fail(fmt.Errorf("TFD1016 memfd access flags mismatch"))
	}
	seals, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(rawFD), linuxFGetSealsV1, 0)
	if errno != 0 || seals != linuxRequiredMemfdSealsV1 {
		return fail(fmt.Errorf("TFD1017 exact write/grow/shrink/seal proof missing"))
	}
	digest, err := digestTransientFDV1(rawFD, model.Lease.LogicalBytes)
	if err != nil || digest != model.Lease.ContentDigest {
		return fail(fmt.Errorf("TFD1018 sealed content digest mismatch"))
	}
	model.Lease.RawFD = int32(rawFD)
	if err := model.transitionV1(handle, TransientDataFdBuildingV1, TransientDataFdSealedV1); err != nil {
		model.Lease.RawFD = -1
		return fail(err)
	}
	return nil
}

func digestTransientFDV1(rawFD int, logicalBytes uint64) ([32]byte, error) {
	hasher := sha256.New()
	buffer := make([]byte, 64*1024)
	var offset uint64
	for offset < logicalBytes {
		want := uint64(len(buffer))
		if remaining := logicalBytes - offset; remaining < want {
			want = remaining
		}
		read, err := syscall.Pread(rawFD, buffer[:int(want)], int64(offset))
		if err != nil {
			return [32]byte{}, err
		}
		if read == 0 {
			return [32]byte{}, io.ErrUnexpectedEOF
		}
		_, _ = hasher.Write(buffer[:read])
		offset += uint64(read)
	}
	var digest [32]byte
	copy(digest[:], hasher.Sum(nil))
	return digest, nil
}

func (model *TransientDataFdLeaseModelV1) HandleV1() uint64 {
	if model == nil {
		return 0
	}
	return EncodeTransientDataFdHandleV1(model.slot, model.generation)
}

func (model *TransientDataFdLeaseModelV1) transitionV1(
	handle uint64,
	from TransientDataFdStateV1,
	to TransientDataFdStateV1,
) error {
	if model == nil || handle == 0 || handle != model.HandleV1() {
		return fmt.Errorf("TFD1003 stale transient fd handle")
	}
	old, _ := PackTransientDataFdControlV1(from, model.generation)
	next, _ := PackTransientDataFdControlV1(to, model.generation)
	if !model.Lease.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("TFD1004 transient fd state transition rejected")
	}
	return nil
}

func (model *TransientDataFdLeaseModelV1) ReserveSendV1() (uint64, error) {
	if model == nil {
		return 0, fmt.Errorf("TFD1005 missing transient fd lease")
	}
	handle := model.HandleV1()
	if err := model.transitionV1(handle, TransientDataFdSealedV1, TransientDataFdSendReservedV1); err != nil {
		return 0, err
	}
	return handle, nil
}

func (model *TransientDataFdLeaseModelV1) CancelReservedSendV1(handle uint64) error {
	if model == nil || model.sendAttempt.Load() {
		return fmt.Errorf("TFD1006 send can no longer be canceled")
	}
	return model.transitionV1(handle, TransientDataFdSendReservedV1, TransientDataFdSealedV1)
}

func (model *TransientDataFdLeaseModelV1) EnterSendV1(handle uint64) error {
	if model == nil || !model.sendAttempt.CompareAndSwap(false, true) {
		return fmt.Errorf("TFD1007 sendmsg already entered")
	}
	if err := model.transitionV1(handle, TransientDataFdSendReservedV1, TransientDataFdSendEnteredV1); err != nil {
		model.sendAttempt.Store(false)
		return err
	}
	return nil
}

func (model *TransientDataFdLeaseModelV1) CompleteSendV1(
	handle uint64,
	syscallResult int64,
	exactPacketBytes uint64,
) (IPCTransferDispositionV1, error) {
	if model == nil || !model.sendAttempt.Load() || exactPacketBytes == 0 {
		return IPCTransferNoneV1, fmt.Errorf("TFD1008 sendmsg was not entered")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, generation, ok := UnpackTransientDataFdControlV1(model.Lease.Control.Load())
	if !ok || generation != model.generation || state != TransientDataFdSendEnteredV1 ||
		handle != model.HandleV1() {
		return IPCTransferNoneV1, fmt.Errorf("TFD1009 send completion is stale")
	}
	if syscallResult < 0 {
		model.closeLocalFDV1()
		if err := model.transitionV1(handle, TransientDataFdSendEnteredV1, TransientDataFdClosedV1); err != nil {
			return IPCTransferNoneV1, err
		}
		model.disposition = IPCTransferNotTransferredV1
		return IPCTransferNotTransferredV1, nil
	}
	if syscallResult == 0 || uint64(syscallResult) > exactPacketBytes {
		return IPCTransferNoneV1, fmt.Errorf("TFD1019 impossible nonnegative sendmsg result")
	}
	model.closeLocalFDV1()
	if err := model.transitionV1(handle, TransientDataFdSendEnteredV1, TransientDataFdRemoteOwnedV1); err != nil {
		return IPCTransferNoneV1, err
	}
	if uint64(syscallResult) == exactPacketBytes {
		model.disposition = IPCTransferRemoteOwnedV1
		return IPCTransferRemoteOwnedV1, nil
	}
	model.disposition = IPCTransferOwnershipUncertainV1
	return IPCTransferOwnershipUncertainV1, nil
}

func (model *TransientDataFdLeaseModelV1) closeLocalFDV1() {
	if model.localClosed.CompareAndSwap(false, true) {
		rawFD := int(model.Lease.RawFD)
		model.Lease.RawFD = -1
		if rawFD >= 0 {
			// Never retry close, including EINTR; the number may already be reused.
			_ = syscall.Close(rawFD)
		}
	}
}

func (model *TransientDataFdLeaseModelV1) AcknowledgeRemoteCloseV1(handle uint64) error {
	if model == nil || !model.localClosed.Load() || model.disposition != IPCTransferRemoteOwnedV1 {
		return fmt.Errorf("TFD1010 local fd has not closed")
	}
	return model.transitionV1(handle, TransientDataFdRemoteOwnedV1, TransientDataFdClosedV1)
}

func (model *TransientDataFdLeaseModelV1) ReapUncertainTransferV1(handle uint64) error {
	if model == nil || !model.localClosed.Load() ||
		model.disposition != IPCTransferOwnershipUncertainV1 {
		return fmt.Errorf("TFD1011 uncertain transfer has no closed local authority")
	}
	return model.transitionV1(handle, TransientDataFdRemoteOwnedV1, TransientDataFdClosedV1)
}

type ReceivedFdGuardV1 struct {
	fd          int
	transferred atomic.Bool
	closed      atomic.Bool
}

func NewReceivedFdGuardV1(fd int) (*ReceivedFdGuardV1, error) {
	if fd < 0 {
		return nil, fmt.Errorf("SCMFD1001 invalid received fd")
	}
	return &ReceivedFdGuardV1{fd: fd}, nil
}

func (guard *ReceivedFdGuardV1) TransferV1() (int, error) {
	if guard == nil || guard.closed.Load() || !guard.transferred.CompareAndSwap(false, true) {
		return -1, fmt.Errorf("SCMFD1002 received fd is not transferable")
	}
	return guard.fd, nil
}

func (guard *ReceivedFdGuardV1) CloseOnceV1() error {
	if guard == nil || guard.transferred.Load() || !guard.closed.CompareAndSwap(false, true) {
		return fmt.Errorf("SCMFD1003 received fd already consumed")
	}
	// Linux close(2) is never retried after any return, including EINTR: the
	// numeric descriptor may already have been reused by another thread.
	return syscall.Close(guard.fd)
}

func isZeroDigestV1(value [32]byte) bool {
	return value == [32]byte{}
}

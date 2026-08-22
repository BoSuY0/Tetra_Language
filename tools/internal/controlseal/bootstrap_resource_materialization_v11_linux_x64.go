//go:build linux && amd64

package controlseal

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	bootstrapResourceSysMemfdCreateV11  = 319
	bootstrapResourceMFDCloexecV11      = 0x0001
	bootstrapResourceMFDAllowSealingV11 = 0x0002
	bootstrapResourceFAddSealsV11       = 1033
	bootstrapResourceOPathV11           = 0x200000
	bootstrapResourceODirectoryV11      = 0x010000
	bootstrapResourceOCloexecV11        = 0x080000
	bootstrapResourceSockCloexecV11     = 0x080000
	bootstrapResourceSOLSocketV11       = 1
	bootstrapResourceSODomainV11        = 39
	bootstrapResourceSOProtocolV11      = 38
	bootstrapResourceSOCookieV11        = 57
)

type bootstrapResourceFDOwnerV11 struct {
	fds []int
}

func (owner *bootstrapResourceFDOwnerV11) track(fd int) int {
	owner.fds = append(owner.fds, fd)
	return fd
}

func (owner *bootstrapResourceFDOwnerV11) close(fd int) error {
	for index := len(owner.fds) - 1; index >= 0; index-- {
		if owner.fds[index] == fd {
			owner.fds[index] = -1
			return syscall.Close(fd)
		}
	}
	return syscall.EBADF
}

func (owner *bootstrapResourceFDOwnerV11) closeAll() {
	for index := len(owner.fds) - 1; index >= 0; index-- {
		if owner.fds[index] >= 0 {
			_ = syscall.Close(owner.fds[index])
			owner.fds[index] = -1
		}
	}
}

func (owner *bootstrapResourceFDOwnerV11) live() []int {
	result := make([]int, 0, len(owner.fds))
	for _, fd := range owner.fds {
		if fd >= 0 {
			result = append(result, fd)
		}
	}
	return result
}

// MaterializeBootstrapResourcesV11 creates the exact eight raw C11 objects
// after ReadyAccepted, freezes all nine descriptor rows, and returns their
// independently replayable envelope and resource receipt.
func MaterializeBootstrapResourcesV11(
	input BootstrapResourceMaterializationInputV11,
) (BootstrapResourceMaterializationResultV11, error) {
	var result BootstrapResourceMaterializationResultV11
	if err := validateBootstrapResourceMaterializationInputV11(input); err != nil {
		return result, err
	}
	creationStartedNS, err := bootstrapResourceMonotonicAfterV11(
		input.ReadyAcceptedSentMonotonicNS,
	)
	if err != nil || creationStartedNS >= input.TerminalDeadlineMonotonicNS {
		return result, failure("CSE3002", "bootstrap resource creation boundary expired")
	}
	observedStarttime, err := readBootstrapResourceProcStarttimeV11(input.CandidateTGID)
	if err != nil || observedStarttime != input.CandidateStarttime {
		return result, failure("CSE3002", "candidate starttime changed before resource creation")
	}

	owner := bootstrapResourceFDOwnerV11{}
	success := false
	defer func() {
		if !success {
			owner.closeAll()
		}
	}()
	var creation [ControlSealBootstrapRawObjectCountV1]uint64

	receiptWriter, err := bootstrapResourceMemfdCreateV11("tetra-cs-receipt-v11")
	if err != nil {
		return result, err
	}
	owner.track(receiptWriter)
	creation[0], err = monotonicNowV1()
	if err != nil {
		return result, failure("CSE3002", "sample receipt creation time: %v", err)
	}

	procFD, err := syscall.Open(
		"/proc/"+strconv.FormatUint(uint64(input.CandidateTGID), 10),
		bootstrapResourceOPathV11|bootstrapResourceODirectoryV11|bootstrapResourceOCloexecV11,
		0,
	)
	if err != nil {
		return result, failure("CSE3002", "open bound candidate proc directory: %v", err)
	}
	owner.track(procFD)
	creation[1], err = monotonicNowV1()
	if err != nil {
		return result, failure("CSE3002", "sample proc-directory creation time: %v", err)
	}

	sockets, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|bootstrapResourceSockCloexecV11,
		0,
	)
	if err != nil {
		return result, failure("CSE3002", "create direct proc socketpair: %v", err)
	}
	candidateSocket := owner.track(sockets[0])
	workerSocket := owner.track(sockets[1])
	creation[2], err = monotonicNowV1()
	if err != nil {
		return result, failure("CSE3002", "sample socketpair creation time: %v", err)
	}
	creation[3] = creation[2]
	for _, fd := range []int{candidateSocket, workerSocket} {
		if err := syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_PASSCRED, 1); err != nil {
			return result, failure("CSE3002", "enable direct proc SO_PASSCRED: %v", err)
		}
	}

	candidateELFFD, candidateELFCreatedNS, err := bootstrapResourceImmutableCopyV11(
		&owner,
		"tetra-cs-candidate-v11",
		input.Closure.Inputs.CandidateELF,
	)
	if err != nil {
		return result, err
	}
	creation[4] = candidateELFCreatedNS
	rtmLinkEvidenceFD, rtmCreatedNS, err := bootstrapResourceImmutableCopyV11(
		&owner,
		"tetra-cs-rtm-link-v11",
		input.Closure.Inputs.RTMLinkEvidence,
	)
	if err != nil {
		return result, err
	}
	creation[5] = rtmCreatedNS

	snapshotContainerWriter, err := bootstrapResourceMemfdCreateV11("tetra-cs-snapshot-v11")
	if err != nil {
		return result, err
	}
	owner.track(snapshotContainerWriter)
	creation[6], err = monotonicNowV1()
	if err != nil {
		return result, failure("CSE3002", "sample snapshot-container creation time: %v", err)
	}
	snapshotReceiptWriter, err := bootstrapResourceMemfdCreateV11("tetra-cs-snapshot-receipt-v11")
	if err != nil {
		return result, err
	}
	owner.track(snapshotReceiptWriter)
	creation[7], err = monotonicNowV1()
	if err != nil {
		return result, failure("CSE3002", "sample snapshot-receipt creation time: %v", err)
	}

	receiptReader, err := bootstrapResourceReopenReadOnlyV11(&owner, receiptWriter)
	if err != nil {
		return result, err
	}
	receiptMonitor, err := bootstrapResourceReopenReadOnlyV11(&owner, receiptWriter)
	if err != nil {
		return result, err
	}
	snapshotContainerMonitor, err := bootstrapResourceReopenReadOnlyV11(
		&owner,
		snapshotContainerWriter,
	)
	if err != nil {
		return result, err
	}
	snapshotReceiptMonitor, err := bootstrapResourceReopenReadOnlyV11(
		&owner,
		snapshotReceiptWriter,
	)
	if err != nil {
		return result, err
	}

	if afterStarttime, startErr := readBootstrapResourceProcStarttimeV11(
		input.CandidateTGID,
	); startErr != nil || afterStarttime != input.CandidateStarttime {
		return result, failure("CSE3002", "candidate starttime changed while resources materialized")
	}
	procFacts, err := loadBootstrapResourceProcFactsV11(procFD)
	if err != nil {
		return result, err
	}
	socketFacts, err := bootstrapResourceSocketPairFactsV11(candidateSocket, workerSocket)
	if err != nil {
		return result, err
	}

	rightsByRow := [...]int{
		receiptWriter,
		procFD,
		candidateSocket,
		receiptReader,
		candidateELFFD,
		rtmLinkEvidenceFD,
		snapshotContainerWriter,
		snapshotReceiptWriter,
		workerSocket,
	}
	rows := CanonicalControlSealDescriptorRowsV1()
	for index, fd := range rightsByRow {
		rows[index], err = bootstrapResourceDescriptorRowV11(rows[index], fd)
		if err != nil {
			return result, err
		}
	}

	readyAcceptedSHA256, err := input.ReadyAccepted.DigestV1()
	if err != nil {
		return result, err
	}
	controllerIdentity, _ := input.Closure.Contract.Digest("controller_identity_sha256")
	identity := input.Closure.Contract.ExecutionIdentityV1()
	envelope := ControlSealBootstrapCapabilityEnvelopeV1{
		AttemptBindingSHA256:        identity.AttemptBindingSHA256,
		ExecutionGenerationID:       identity.ExecutionGenerationID,
		CandidateTraceReceiptSHA256: input.CandidateTraceReceiptSHA256,
		WorkerTraceReceiptSHA256:    input.WorkerTraceReceiptSHA256,
		TraceReceiptPairSHA256:      input.TraceReceiptPairSHA256,
		CandidateIdentitySHA256:     input.CandidateIdentitySHA256,
		WorkerIdentitySHA256:        input.WorkerIdentitySHA256,
		ControllerIdentitySHA256:    controllerIdentity,
		CaptureContractSHA256:       input.Closure.Contract.SHA256,
		SourceTreeSHA256:            identity.SourceTreeSHA256,
		HeadCommitSHA256:            identity.HeadCommitSHA256,
		TerminalDeadlineMonotonicNS: input.TerminalDeadlineMonotonicNS,
		ControllerPID:               uint32(syscall.Getpid()),
		ControllerTID:               uint32(syscall.Gettid()),
		CaptureReadySHA256:          input.ReadyAccepted.CaptureReadySHA256,
		Rows:                        rows,
	}
	receipt := ControlSealBootstrapResourceReceiptV1{
		AttemptBindingSHA256:                envelope.AttemptBindingSHA256,
		ExecutionGenerationID:               envelope.ExecutionGenerationID,
		CaptureReadyAcceptedSHA256:          readyAcceptedSHA256,
		ControllerIdentitySHA256:            envelope.ControllerIdentitySHA256,
		CandidateIdentitySHA256:             envelope.CandidateIdentitySHA256,
		ReadyAcceptedSentMonotonicNS:        input.ReadyAcceptedSentMonotonicNS,
		ResourceCreationStartedMonotonicNS:  creationStartedNS,
		ControllerPID:                       envelope.ControllerPID,
		ControllerTID:                       envelope.ControllerTID,
		CandidateTGID:                       input.CandidateTGID,
		CandidateStarttime:                  input.CandidateStarttime,
		ProcFSMagic:                         procFacts.magic,
		ProcMountNamespaceDev:               procFacts.mountNamespaceDev,
		ProcMountNamespaceIno:               procFacts.mountNamespaceIno,
		ProcDirectoryStDev:                  envelope.Rows[1].StDev,
		ProcDirectoryStIno:                  envelope.Rows[1].StIno,
		ProcDirectoryStMode:                 envelope.Rows[1].StMode,
		ProcDirectoryStUID:                  envelope.Rows[1].StUID,
		ProcDirectoryStGID:                  envelope.Rows[1].StGID,
		ProcDirectoryStNlink:                envelope.Rows[1].StNlink,
		CandidateSocketCookie:               socketFacts.candidateCookie,
		WorkerSocketCookie:                  socketFacts.workerCookie,
		CandidateSocketStDev:                envelope.Rows[2].StDev,
		CandidateSocketStIno:                envelope.Rows[2].StIno,
		WorkerSocketStDev:                   envelope.Rows[8].StDev,
		WorkerSocketStIno:                   envelope.Rows[8].StIno,
		SocketDomain:                        socketFacts.domain,
		SocketType:                          socketFacts.socketType,
		SocketProtocol:                      socketFacts.protocol,
		CandidatePasscred:                   socketFacts.candidatePasscred,
		WorkerPasscred:                      socketFacts.workerPasscred,
		OrderedRawObjectCreationMonotonicNS: creation,
	}
	receipt.ProcBindingSHA256, err = receipt.BoundProcDirectoryDigestV1(envelope.Rows[1])
	if err != nil {
		return result, err
	}
	receipt.ProcTransferChannelPairSHA256, err = receipt.ProcTransferChannelPairDigestV1()
	if err != nil {
		return result, err
	}
	candidateELFSHA256 := sha256.Sum256(input.Closure.Inputs.CandidateELF)
	rtmLinkEvidenceSHA256 := sha256.Sum256(input.Closure.Inputs.RTMLinkEvidence)
	receipt.ObjectExtensions = CanonicalControlSealBootstrapObjectExtensionsV1(
		receipt.ProcBindingSHA256,
		receipt.ProcTransferChannelPairSHA256,
		candidateELFSHA256,
		rtmLinkEvidenceSHA256,
		input.Closure.Contract.SHA256,
	)
	for index := range envelope.Rows {
		envelope.Rows[index].ObjectIdentitySHA256, err =
			ControlSealBootstrapObjectIdentityDigestV1(
				envelope.AttemptBindingSHA256,
				envelope.ExecutionGenerationID,
				envelope.Rows[index],
				receipt.ObjectExtensions[index],
			)
		if err != nil {
			return result, err
		}
	}
	envelope.DescriptorTableSHA256 = envelope.DescriptorTableDigestV1()
	receipt.DescriptorTableSHA256 = envelope.DescriptorTableSHA256
	receipt.EnvelopeFrozenMonotonicNS, err = monotonicNowV1()
	if err != nil {
		return result, failure("CSE3002", "sample bootstrap envelope freeze time: %v", err)
	}
	receipt.BootstrapEnvelopeSHA256, err = envelope.DigestV1()
	if err != nil {
		return result, err
	}
	if err := ValidateControlSealBootstrapResourceClosureV1(
		receipt,
		envelope,
		candidateELFSHA256,
		rtmLinkEvidenceSHA256,
	); err != nil {
		return result, err
	}
	if _, err := receipt.MarshalBinary(); err != nil {
		return result, err
	}

	result = BootstrapResourceMaterializationResultV11{
		Envelope:                   envelope,
		Receipt:                    receipt,
		CandidateRights:            [3]int{receiptWriter, procFD, candidateSocket},
		WorkerRights:               [6]int{receiptReader, candidateELFFD, rtmLinkEvidenceFD, snapshotContainerWriter, snapshotReceiptWriter, workerSocket},
		ReceiptMonitorFD:           receiptMonitor,
		SnapshotContainerMonitorFD: snapshotContainerMonitor,
		SnapshotReceiptMonitorFD:   snapshotReceiptMonitor,
		ownedFDs:                   owner.live(),
	}
	success = true
	return result, nil
}

func validateBootstrapResourceMaterializationInputV11(
	input BootstrapResourceMaterializationInputV11,
) error {
	if !trustedCaptureContractV11(input.Closure.Contract) ||
		input.ReadyAcceptedSentMonotonicNS == 0 ||
		input.CandidateTGID == 0 || input.CandidateStarttime == 0 ||
		input.CandidateTGID == uint32(syscall.Getpid()) ||
		input.TerminalDeadlineMonotonicNS <= input.ReadyAcceptedSentMonotonicNS ||
		digestIsZero(input.CandidateIdentitySHA256) ||
		digestIsZero(input.WorkerIdentitySHA256) ||
		input.CandidateIdentitySHA256 == input.WorkerIdentitySHA256 ||
		digestIsZero(input.CandidateTraceReceiptSHA256) ||
		digestIsZero(input.WorkerTraceReceiptSHA256) ||
		digestIsZero(input.TraceReceiptPairSHA256) {
		return failure("CSE3002", "bootstrap resource materialization input is incomplete")
	}
	if err := ValidateCaptureRuntimeInputDigestsV11(
		input.Closure.Contract,
		input.Closure.Inputs,
	); err != nil {
		return failure("CSE3002", "bootstrap resource static closure is invalid: %v", err)
	}
	identity := input.Closure.Contract.ExecutionIdentityV1()
	if input.ReadyAccepted.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		digestIsZero(input.ReadyAccepted.CaptureReadySHA256) ||
		digestIsZero(input.ReadyAccepted.ControllerReauthenticationSHA256) {
		return failure("CSE3002", "ReadyAccepted authority differs from C11")
	}
	if _, err := input.ReadyAccepted.MarshalBinary(); err != nil {
		return err
	}
	return nil
}

func bootstrapResourceMonotonicAfterV11(boundary uint64) (uint64, error) {
	for attempt := 0; attempt < 16; attempt++ {
		value, err := monotonicNowV1()
		if err != nil {
			return 0, err
		}
		if value > boundary {
			return value, nil
		}
	}
	return 0, failure("CSE3002", "monotonic clock did not advance after ReadyAccepted")
}

func bootstrapResourceMemfdCreateV11(name string) (int, error) {
	encoded := append([]byte(name), 0)
	value, _, errno := syscall.Syscall(
		bootstrapResourceSysMemfdCreateV11,
		uintptr(unsafe.Pointer(&encoded[0])),
		uintptr(bootstrapResourceMFDCloexecV11|bootstrapResourceMFDAllowSealingV11),
		0,
	)
	if errno != 0 {
		return -1, failure("CSE3002", "create bootstrap memfd: %v", errno)
	}
	return int(value), nil
}

func bootstrapResourceImmutableCopyV11(
	owner *bootstrapResourceFDOwnerV11,
	name string,
	raw []byte,
) (int, uint64, error) {
	if len(raw) == 0 {
		return -1, 0, failure("CSE3002", "immutable bootstrap source is empty")
	}
	writer, err := bootstrapResourceMemfdCreateV11(name)
	if err != nil {
		return -1, 0, err
	}
	owner.track(writer)
	createdNS, err := monotonicNowV1()
	if err != nil {
		return -1, 0, failure("CSE3002", "sample immutable object creation time: %v", err)
	}
	for offset := 0; offset < len(raw); {
		written, writeErr := syscall.Pwrite(writer, raw[offset:], int64(offset))
		if writeErr == syscall.EINTR {
			continue
		}
		if writeErr != nil || written <= 0 {
			return -1, 0, failure("CSE3002", "write immutable bootstrap object: %v", writeErr)
		}
		offset += written
	}
	if err := syscall.Fsync(writer); err != nil {
		return -1, 0, failure("CSE3002", "sync immutable bootstrap object: %v", err)
	}
	if _, err := bootstrapResourceFcntlV11(
		writer,
		bootstrapResourceFAddSealsV11,
		uintptr(ControlSealRequiredSealsV1),
	); err != nil {
		return -1, 0, failure("CSE3002", "seal immutable bootstrap object: %v", err)
	}
	seals, err := fcntlGetV6(writer, runtimeInputFGetSealsV8)
	if err != nil || seals != runtimeInputRequiredSealsV8 {
		return -1, 0, failure("CSE3002", "immutable bootstrap seal readback drifted")
	}
	reader, err := bootstrapResourceReopenReadOnlyV11(owner, writer)
	if err != nil {
		return -1, 0, err
	}
	replay := make([]byte, len(raw))
	if err := preadFullV6(reader, replay); err != nil || !bytes.Equal(replay, raw) {
		return -1, 0, failure("CSE3002", "immutable bootstrap copy readback drifted")
	}
	if err := owner.close(writer); err != nil {
		return -1, 0, failure("CSE3002", "close immutable bootstrap writer: %v", err)
	}
	return reader, createdNS, nil
}

func bootstrapResourceReopenReadOnlyV11(
	owner *bootstrapResourceFDOwnerV11,
	source int,
) (int, error) {
	var before syscall.Stat_t
	if err := syscall.Fstat(source, &before); err != nil {
		return -1, failure("CSE3002", "stat bootstrap reopen source: %v", err)
	}
	fd, err := syscall.Open(
		fmt.Sprintf("/proc/self/fd/%d", source),
		syscall.O_RDONLY|bootstrapResourceOCloexecV11,
		0,
	)
	if err != nil {
		return -1, failure("CSE3002", "reopen bootstrap object read-only: %v", err)
	}
	owner.track(fd)
	flags, flagErr := fcntlGetV6(fd, syscall.F_GETFL)
	fdFlags, fdFlagErr := fcntlGetV6(fd, syscall.F_GETFD)
	var after syscall.Stat_t
	statErr := syscall.Fstat(fd, &after)
	if flagErr != nil || fdFlagErr != nil || statErr != nil ||
		int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY ||
		fdFlags&syscall.FD_CLOEXEC == 0 || before.Dev != after.Dev || before.Ino != after.Ino {
		return -1, failure("CSE3002", "bootstrap read-only reopen identity drifted")
	}
	return fd, nil
}

type bootstrapResourceProcFactsV11 struct {
	magic             uint64
	mountNamespaceDev uint64
	mountNamespaceIno uint64
}

func loadBootstrapResourceProcFactsV11(procFD int) (bootstrapResourceProcFactsV11, error) {
	var facts bootstrapResourceProcFactsV11
	var fs syscall.Statfs_t
	if err := syscall.Fstatfs(procFD, &fs); err != nil || uint64(fs.Type) != 0x9fa0 {
		return facts, failure("CSE3002", "bound proc directory is not procfs")
	}
	namespaceFD, err := syscall.Open(
		"/proc/self/ns/mnt",
		bootstrapResourceOPathV11|bootstrapResourceOCloexecV11,
		0,
	)
	if err != nil {
		return facts, failure("CSE3002", "open controller mount namespace: %v", err)
	}
	defer syscall.Close(namespaceFD)
	var namespace syscall.Stat_t
	if err := syscall.Fstat(namespaceFD, &namespace); err != nil ||
		namespace.Dev == 0 || namespace.Ino == 0 {
		return facts, failure("CSE3002", "controller mount namespace identity is invalid")
	}
	facts.magic = uint64(fs.Type)
	facts.mountNamespaceDev = uint64(namespace.Dev)
	facts.mountNamespaceIno = uint64(namespace.Ino)
	return facts, nil
}

type bootstrapResourceSocketFactsV11 struct {
	candidateCookie   uint64
	workerCookie      uint64
	domain            uint32
	socketType        uint32
	protocol          uint32
	candidatePasscred uint32
	workerPasscred    uint32
}

func bootstrapResourceSocketPairFactsV11(
	candidateFD int,
	workerFD int,
) (bootstrapResourceSocketFactsV11, error) {
	var facts bootstrapResourceSocketFactsV11
	candidatePasscred, err := syscall.GetsockoptInt(
		candidateFD,
		syscall.SOL_SOCKET,
		syscall.SO_PASSCRED,
	)
	if err != nil {
		return facts, failure("CSE3002", "read candidate SO_PASSCRED: %v", err)
	}
	workerPasscred, err := syscall.GetsockoptInt(
		workerFD,
		syscall.SOL_SOCKET,
		syscall.SO_PASSCRED,
	)
	if err != nil {
		return facts, failure("CSE3002", "read worker SO_PASSCRED: %v", err)
	}
	domain, err := syscall.GetsockoptInt(
		candidateFD,
		bootstrapResourceSOLSocketV11,
		bootstrapResourceSODomainV11,
	)
	if err != nil {
		return facts, failure("CSE3002", "read socket domain: %v", err)
	}
	socketType, err := syscall.GetsockoptInt(
		candidateFD,
		syscall.SOL_SOCKET,
		syscall.SO_TYPE,
	)
	if err != nil {
		return facts, failure("CSE3002", "read socket type: %v", err)
	}
	protocol, err := syscall.GetsockoptInt(
		candidateFD,
		bootstrapResourceSOLSocketV11,
		bootstrapResourceSOProtocolV11,
	)
	if err != nil {
		return facts, failure("CSE3002", "read socket protocol: %v", err)
	}
	candidateCookie, err := bootstrapResourceGetsockoptUint64V11(
		candidateFD,
		bootstrapResourceSOCookieV11,
	)
	if err != nil {
		return facts, err
	}
	workerCookie, err := bootstrapResourceGetsockoptUint64V11(
		workerFD,
		bootstrapResourceSOCookieV11,
	)
	if err != nil {
		return facts, err
	}
	if candidatePasscred != 1 || workerPasscred != 1 || domain != syscall.AF_UNIX ||
		socketType != syscall.SOCK_SEQPACKET || protocol != 0 ||
		candidateCookie == 0 || workerCookie == 0 || candidateCookie == workerCookie {
		return facts, failure("CSE3002", "direct proc socketpair facts drifted")
	}
	facts.candidateCookie = candidateCookie
	facts.workerCookie = workerCookie
	facts.domain = uint32(domain)
	facts.socketType = uint32(socketType)
	facts.protocol = uint32(protocol)
	facts.candidatePasscred = uint32(candidatePasscred)
	facts.workerPasscred = uint32(workerPasscred)
	return facts, nil
}

func bootstrapResourceDescriptorRowV11(
	row ControlSealBootstrapDescriptorRowV1,
	fd int,
) (ControlSealBootstrapDescriptorRowV1, error) {
	flags, err := fcntlGetV6(fd, syscall.F_GETFL)
	if err != nil {
		return row, failure("CSE3002", "read bootstrap descriptor status flags: %v", err)
	}
	fdFlags, err := fcntlGetV6(fd, syscall.F_GETFD)
	if err != nil || fdFlags&syscall.FD_CLOEXEC == 0 {
		return row, failure("CSE3002", "bootstrap descriptor lacks FD_CLOEXEC")
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil || stat.Size < 0 || stat.Nlink > 1<<32-1 {
		return row, failure("CSE3002", "bootstrap descriptor stat is invalid")
	}
	row.RawFGetFL = uint32(flags)
	row.RawFGetFD = uint32(fdFlags)
	row.StMode = uint32(stat.Mode)
	row.StUID = stat.Uid
	row.StGID = stat.Gid
	row.StNlink = uint32(stat.Nlink)
	row.StDev = uint64(stat.Dev)
	row.StIno = uint64(stat.Ino)
	if row.Ordinal == 4 || row.Ordinal == 5 {
		if stat.Size == 0 {
			return row, failure("CSE3002", "immutable bootstrap descriptor is empty")
		}
		row.InitialSize = uint64(stat.Size)
		row.TerminalSizeMin = uint64(stat.Size)
		row.TerminalSizeMax = uint64(stat.Size)
	}
	return row, nil
}

func bootstrapResourceGetsockoptUint64V11(fd int, option int) (uint64, error) {
	var value uint64
	length := uint32(unsafe.Sizeof(value))
	_, _, errno := syscall.Syscall6(
		syscall.SYS_GETSOCKOPT,
		uintptr(fd),
		bootstrapResourceSOLSocketV11,
		uintptr(option),
		uintptr(unsafe.Pointer(&value)),
		uintptr(unsafe.Pointer(&length)),
		0,
	)
	if errno != 0 || length != uint32(unsafe.Sizeof(value)) || value == 0 {
		return 0, failure("CSE3002", "read bootstrap socket cookie: %v", errno)
	}
	return value, nil
}

func bootstrapResourceFcntlV11(fd int, command int, argument uintptr) (uintptr, error) {
	value, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		uintptr(fd),
		uintptr(command),
		argument,
	)
	if errno != 0 {
		return 0, errno
	}
	return value, nil
}

func readBootstrapResourceProcStarttimeV11(tgid uint32) (uint64, error) {
	raw, err := os.ReadFile("/proc/" + strconv.FormatUint(uint64(tgid), 10) + "/stat")
	if err != nil {
		return 0, err
	}
	closing := strings.LastIndexByte(string(raw), ')')
	if closing < 0 {
		return 0, failure("CSE3002", "candidate proc stat command terminator is absent")
	}
	fields := strings.Fields(string(raw[closing+1:]))
	if len(fields) <= 19 {
		return 0, failure("CSE3002", "candidate proc stat is short")
	}
	value, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || value == 0 {
		return 0, failure("CSE3002", "candidate proc starttime is invalid")
	}
	return value, nil
}

func closeBootstrapResourceFDV11(fd int) error {
	return syscall.Close(fd)
}

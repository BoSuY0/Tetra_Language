//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"syscall"
)

// ObserveControlSealReceiptSealReadbackV2 performs the only authorized live
// C7 receipt observation. Each kernel operation uses its fixed raw callsite.
func ObserveControlSealReceiptSealReadbackV2(
	input ControlSealReceiptSealReadbackInputV2,
) (ControlSealReceiptSealReadbackV2, error) {
	var record ControlSealReceiptSealReadbackV2
	if err := validateControlSealReceiptSealReadbackInputV2(input); err != nil {
		return record, err
	}

	startedNS, err := monotonicNowV1()
	if err != nil || startedNS <= input.CandidateReceiptSealedObservation.ReceivedMonotonicNS {
		return record, failure("CSE3004", "receipt readback did not start after candidate signal")
	}

	var before syscall.Stat_t
	beforeResult := controlSealReceiptReadbackBeforeFstatV2(
		input.ReceiptMonitorFD,
		&before,
	)
	if beforeResult != 0 {
		return record, failure("CSE3004", "receipt readback before fstat failed")
	}
	statusFlags, err := controlSealReceiptReadbackFcntlV2(input.ReceiptMonitorFD, syscall.F_GETFL)
	if err != nil {
		return record, err
	}
	descriptorFlags, err := controlSealReceiptReadbackFcntlV2(input.ReceiptMonitorFD, syscall.F_GETFD)
	if err != nil {
		return record, err
	}
	var runtimeReceipt [controlSealMemrtReceiptBytesV1]byte
	preadResult := controlSealReceiptReadbackPread64V2(
		input.ReceiptMonitorFD,
		&runtimeReceipt[0],
		len(runtimeReceipt),
		0,
	)
	if preadResult != controlSealMemrtReceiptBytesV1 {
		return record, failure("CSE3004", "receipt readback pread64 did not return 160 bytes")
	}
	readNS, err := monotonicNowV1()
	if err != nil || readNS < startedNS {
		return record, failure("CSE3004", "receipt readback time changed after pread64")
	}
	seals, err := controlSealReceiptReadbackFcntlV2(input.ReceiptMonitorFD, runtimeInputFGetSealsV8)
	if err != nil {
		return record, err
	}
	var after syscall.Stat_t
	afterResult := controlSealReceiptReadbackAfterFstatV2(
		input.ReceiptMonitorFD,
		&after,
	)
	if afterResult != 0 {
		return record, failure("CSE3004", "receipt readback after fstat failed")
	}
	completedNS, err := monotonicNowV1()
	if err != nil || completedNS < readNS {
		return record, failure("CSE3004", "receipt readback completion time changed")
	}

	beforeStat, err := controlSealReceiptMonitorStatV2(
		before,
		statusFlags,
		descriptorFlags,
		seals,
	)
	if err != nil {
		return record, err
	}
	afterStat, err := controlSealReceiptMonitorStatV2(
		after,
		statusFlags,
		descriptorFlags,
		seals,
	)
	if err != nil {
		return record, err
	}
	if err := validateControlSealReceiptSinkRowV2(
		input.ReceiptSinkRow,
		beforeStat,
		afterStat,
	); err != nil {
		return record, err
	}

	record = ControlSealReceiptSealReadbackV2{
		AttemptBindingSHA256:           input.AttemptBindingSHA256,
		ExecutionGenerationID:          input.ExecutionGenerationID,
		SinkObjectIdentitySHA256:       input.ReceiptSinkRow.ObjectIdentitySHA256,
		BootstrapCommitSHA256:          input.BootstrapCommitSHA256,
		PrivateSinkReservationSHA256:   input.PrivateSinkReservationSHA256,
		ControllerIdentitySHA256:       input.ControllerIdentitySHA256,
		C7R2ProgramSHA256:              input.C7R2ProgramSHA256,
		TerminalCallsiteManifestSHA256: input.TerminalCallsiteManifestSHA256,
		BeforeStat:                     beforeStat,
		RuntimeReceipt:                 runtimeReceipt,
		RuntimeReceiptSHA256:           controlSealReceiptReadbackSHA256V2(runtimeReceipt),
		AfterStat:                      afterStat,
		Pread64CallsiteSHA256:          input.CallsiteSHA256[1],
		BeforeFstatCallsiteSHA256:      input.CallsiteSHA256[0],
		AfterFstatCallsiteSHA256:       input.CallsiteSHA256[2],
		SealReadbackCallsiteSHA256:     input.CallsiteSHA256[3],
		ObservationStartedNS:           startedNS,
		ReceiptReadNS:                  readNS,
		ObservationCompletedNS:         completedNS,
	}
	if record.RuntimeReceiptSHA256 !=
		input.CandidateReceiptSealedObservation.Record.RuntimeReceiptSHA256 {
		return ControlSealReceiptSealReadbackV2{}, failure(
			"CSE3004",
			"live receipt bytes differ from the authenticated candidate signal",
		)
	}
	if err := record.validate(); err != nil {
		return ControlSealReceiptSealReadbackV2{}, failure(
			"CSE3004",
			"live receipt readback is not canonical: %v",
			err,
		)
	}
	return record, nil
}

func validateControlSealReceiptSealReadbackInputV2(
	input ControlSealReceiptSealReadbackInputV2,
) error {
	if input.ReceiptMonitorFD < 0 || input.WorkerCommitSentMonotonicNS == 0 ||
		input.WorkerCommitSentMonotonicNS >= input.CandidateCommitSentMonotonicNS ||
		input.CandidateReceiptSealedObservation.ReceivedMonotonicNS <=
			input.CandidateCommitSentMonotonicNS {
		return failure("CSE3004", "live receipt readback input is incomplete")
	}
	if err := requireControlSealDigestsV3(
		"CSE3004",
		input.AttemptBindingSHA256,
		input.ExecutionGenerationID,
		input.BootstrapCommitSHA256,
		input.PrivateSinkReservationSHA256,
		input.ControllerIdentitySHA256,
		input.C7R2ProgramSHA256,
		input.TerminalCallsiteManifestSHA256,
		input.ReceiptSinkRow.ObjectIdentitySHA256,
		input.CallsiteSHA256[0],
		input.CallsiteSHA256[1],
		input.CallsiteSHA256[2],
		input.CallsiteSHA256[3],
	); err != nil {
		return err
	}
	if err := validateControlSealReceiptSinkRowStaticV2(input.ReceiptSinkRow); err != nil {
		return err
	}
	signal := input.CandidateReceiptSealedObservation
	if err := ValidateCredentialledPacket(
		signal.Observation,
		input.CandidatePeer,
		ControlSealCandidateReceiptSealedBytesV1,
		0,
	); err != nil {
		return failure("CSE3004", "candidate receipt signal is not authenticated: %v", err)
	}
	parsed, err := ParseCandidateReceiptSealedV1(signal.Wire[:])
	if err != nil {
		return err
	}
	digest, err := parsed.DigestV1()
	if err != nil || parsed != signal.Record || digest != signal.SHA256 ||
		parsed.AttemptBindingSHA256 != input.AttemptBindingSHA256 ||
		parsed.ExecutionGenerationID != input.ExecutionGenerationID ||
		parsed.BootstrapCommitSHA256 != input.BootstrapCommitSHA256 {
		return failure("CSE3004", "candidate receipt signal authority differs")
	}
	return nil
}

func validateControlSealReceiptSinkRowStaticV2(
	row ControlSealBootstrapDescriptorRowV1,
) error {
	want := CanonicalControlSealDescriptorRowsV1()[0]
	if row.Ordinal != want.Ordinal || row.Recipient != want.Recipient ||
		row.TargetFD != want.TargetFD || row.Role != want.Role ||
		row.Access != want.Access || row.InitialSeals != want.InitialSeals ||
		row.TerminalSeals != want.TerminalSeals ||
		row.InitialSize != want.InitialSize ||
		row.TerminalSizeMin != want.TerminalSizeMin ||
		row.TerminalSizeMax != want.TerminalSizeMax ||
		row.PolicyFlags != want.PolicyFlags ||
		row.RawFGetFL&syscall.O_ACCMODE != syscall.O_RDWR ||
		row.RawFGetFL&syscall.O_APPEND != 0 ||
		row.RawFGetFD != syscall.FD_CLOEXEC ||
		row.StDev == 0 || row.StIno == 0 ||
		row.StMode&syscall.S_IFMT != syscall.S_IFREG {
		return failure("CSE3004", "receipt sink row differs from row 0 authority")
	}
	return nil
}

func validateControlSealReceiptSinkRowV2(
	row ControlSealBootstrapDescriptorRowV1,
	before ControlSealReceiptMonitorStatV2,
	after ControlSealReceiptMonitorStatV2,
) error {
	if err := validateControlSealReceiptSinkRowStaticV2(row); err != nil {
		return err
	}
	if before != after || before.StDev != row.StDev ||
		before.StIno != row.StIno || before.StMode != row.StMode ||
		before.StUID != row.StUID || before.StGID != row.StGID ||
		before.StNlink != row.StNlink {
		return failure("CSE3004", "receipt monitor metadata differs from row 0")
	}
	return nil
}

func controlSealReceiptMonitorStatV2(
	stat syscall.Stat_t,
	statusFlags uintptr,
	descriptorFlags uintptr,
	seals uintptr,
) (ControlSealReceiptMonitorStatV2, error) {
	if stat.Size < 0 || stat.Nlink > uint64(^uint32(0)) ||
		statusFlags > uintptr(^uint32(0)) ||
		descriptorFlags > uintptr(^uint32(0)) || seals > uintptr(^uint32(0)) {
		return ControlSealReceiptMonitorStatV2{}, failure(
			"CSE3004",
			"receipt monitor scalar does not fit the exact record",
		)
	}
	record := ControlSealReceiptMonitorStatV2{
		StDev:       uint64(stat.Dev),
		StIno:       uint64(stat.Ino),
		StMode:      uint32(stat.Mode),
		StUID:       stat.Uid,
		StGID:       stat.Gid,
		StNlink:     uint32(stat.Nlink),
		StSize:      uint64(stat.Size),
		RawFGetFL:   uint32(statusFlags),
		RawFGetFD:   uint32(descriptorFlags),
		Seals:       uint32(seals),
		FstatResult: 0,
		FstatErrno:  0,
	}
	if err := record.validate(); err != nil {
		return ControlSealReceiptMonitorStatV2{}, failure(
			"CSE3004",
			"receipt monitor stat is not canonical: %v",
			err,
		)
	}
	return record, nil
}

func controlSealReceiptReadbackBeforeFstatV2(
	fd int,
	stat *syscall.Stat_t,
) uintptr {
	raw := controlSealReceiptReadbackBeforeFstatRawV2(uintptr(fd), stat)
	value, err := controlSealReceiptReadbackResultV2("before fstat", raw)
	if err != nil {
		return ^uintptr(0)
	}
	return value
}

func controlSealReceiptReadbackAfterFstatV2(
	fd int,
	stat *syscall.Stat_t,
) uintptr {
	raw := controlSealReceiptReadbackAfterFstatRawV2(uintptr(fd), stat)
	value, err := controlSealReceiptReadbackResultV2("after fstat", raw)
	if err != nil {
		return ^uintptr(0)
	}
	return value
}

func controlSealReceiptReadbackFcntlV2(fd int, command int) (uintptr, error) {
	raw := controlSealReceiptReadbackFcntlRawV2(uintptr(fd), uintptr(command), 0)
	return controlSealReceiptReadbackResultV2("fcntl", raw)
}

func controlSealReceiptReadbackPread64V2(
	fd int,
	buffer *byte,
	length int,
	offset uintptr,
) uintptr {
	raw := controlSealReceiptReadbackPread64RawV2(
		uintptr(fd),
		buffer,
		uintptr(length),
		offset,
	)
	value, err := controlSealReceiptReadbackResultV2("pread64", raw)
	if err != nil {
		return ^uintptr(0)
	}
	return value
}

func controlSealReceiptReadbackResultV2(
	operation string,
	raw uintptr,
) (uintptr, error) {
	if raw > ^uintptr(0)-4095 {
		errno := syscall.Errno(-int64(raw))
		return 0, failure("CSE3004", "receipt readback %s failed: %v", operation, errno)
	}
	return raw, nil
}

func controlSealReceiptReadbackSHA256V2(
	runtimeReceipt [controlSealMemrtReceiptBytesV1]byte,
) [32]byte {
	return sha256.Sum256(runtimeReceipt[:])
}

func controlSealReceiptReadbackBeforeFstatRawV2(
	fd uintptr,
	stat *syscall.Stat_t,
) (result uintptr)

func controlSealReceiptReadbackAfterFstatRawV2(
	fd uintptr,
	stat *syscall.Stat_t,
) (result uintptr)

func controlSealReceiptReadbackFcntlRawV2(
	fd uintptr,
	command uintptr,
	argument uintptr,
) (result uintptr)

func controlSealReceiptReadbackPread64RawV2(
	fd uintptr,
	buffer *byte,
	length uintptr,
	offset uintptr,
) (result uintptr)

func controlSealReceiptReadbackBeforeFstatAddressV2() (result uintptr)
func controlSealReceiptReadbackPread64AddressV2() (result uintptr)
func controlSealReceiptReadbackAfterFstatAddressV2() (result uintptr)
func controlSealReceiptReadbackFcntlAddressV2() (result uintptr)

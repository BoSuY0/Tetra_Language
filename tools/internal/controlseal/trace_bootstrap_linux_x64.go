//go:build linux && amd64

package controlseal

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
)

const protectedTraceMaximumProcBytesV1 = 64 << 10

type protectedTraceBootstrapDependenciesV8 struct {
	processIdentity func(ProtectedEndpointV1, uint32) ([32]byte, error)
	exchange        func(TraceAuthorityExchangeInputV8) (TraceAuthorityTranscriptV1, error)
}

// BootstrapProtectedTraceEndpointsV8 launches the worker and candidate from
// sealed descriptor copies, authenticates their exact Hello packets, obtains
// the two ordered pidfd receipts from the C8 trace authority, and forwards a
// receipt only after the signed six-packet transcript has passed replay.
func BootstrapProtectedTraceEndpointsV8(
	input ProtectedTraceBootstrapInputV8,
) (ProtectedTraceBootstrapResultV8, error) {
	return bootstrapProtectedTraceEndpointsV8(input, protectedTraceBootstrapDependenciesV8{
		processIdentity: protectedTraceEndpointProcessIdentityV1,
		exchange:        ExchangeTraceAuthorityV8,
	})
}

func bootstrapProtectedTraceEndpointsV8(
	input ProtectedTraceBootstrapInputV8,
	dependencies protectedTraceBootstrapDependenciesV8,
) (result ProtectedTraceBootstrapResultV8, resultErr error) {
	result.Candidate.PIDFD, result.Candidate.ControlFD = -1, -1
	result.Worker.PIDFD, result.Worker.ControlFD = -1, -1
	if dependencies.processIdentity == nil || dependencies.exchange == nil ||
		input.AuthorityFD < 0 || input.CandidateELFFD < 0 || input.WorkerELFFD < 0 ||
		input.AuthorityFD == input.CandidateELFFD ||
		input.AuthorityFD == input.WorkerELFFD ||
		input.CandidateELFFD == input.WorkerELFFD ||
		input.DeadlineMonotonicNS == 0 {
		return result, failure(
			"CSE3001",
			"protected trace bootstrap input is incomplete or aliased",
		)
	}
	if err := ValidateCaptureRuntimeInputDigestsV8(
		input.Closure.Contract, input.Closure.Inputs,
	); err != nil {
		return result, err
	}
	if err := ValidateControllerExecutableBytesV8(
		input.Closure.Contract, input.Closure.Inputs.CurrentExecutable,
	); err != nil {
		return result, err
	}
	now, err := monotonicNowV1()
	if err != nil || now >= input.DeadlineMonotonicNS {
		return result, failure(
			"CSE3001",
			"protected trace bootstrap deadline is invalid or expired",
		)
	}

	candidateDigest, candidateOK := input.Closure.Contract.Digest("candidate_elf_sha256")
	workerDigest, workerOK := input.Closure.Contract.Digest("worker_elf_sha256")
	if !candidateOK || !workerOK {
		return result, failure("CSE3001", "protected endpoint executable digest is absent")
	}
	candidateExecutable, err := MaterializeSealedExecutableV1(
		input.CandidateELFFD, candidateDigest,
	)
	if err != nil {
		return result, err
	}
	defer candidateExecutable.Close()
	workerExecutable, err := MaterializeSealedExecutableV1(
		input.WorkerELFFD, workerDigest,
	)
	if err != nil {
		return result, err
	}
	defer workerExecutable.Close()

	defer func() {
		if resultErr != nil {
			closeProtectedTraceBootstrapResultV8(&result)
		}
	}()
	result.Worker, resultErr = LaunchProtectedEndpointV1(
		int(workerExecutable.Fd()), "tetra-control-seal-worker-v3",
	)
	if resultErr != nil {
		return result, resultErr
	}
	result.Candidate, resultErr = LaunchProtectedEndpointV1(
		int(candidateExecutable.Fd()), "tetra-control-seal-candidate-v3",
	)
	if resultErr != nil {
		return result, resultErr
	}

	attempt := input.Closure.Contract.ExecutionIdentityV1().AttemptBindingSHA256
	result.CandidateHello, resultErr = receiveProtectedTraceHelloV1(
		result.Candidate, TraceRoleCandidate, attempt, input.DeadlineMonotonicNS,
	)
	if resultErr != nil {
		return result, resultErr
	}
	result.WorkerHello, resultErr = receiveProtectedTraceHelloV1(
		result.Worker, TraceRoleWorker, attempt, input.DeadlineMonotonicNS,
	)
	if resultErr != nil {
		return result, resultErr
	}
	result.CandidateProcessIdentitySHA256, resultErr = dependencies.processIdentity(
		result.Candidate, TraceRoleCandidate,
	)
	if resultErr != nil {
		return result, asProtectedTraceFailureV1(resultErr)
	}
	result.WorkerProcessIdentitySHA256, resultErr = dependencies.processIdentity(
		result.Worker, TraceRoleWorker,
	)
	if resultErr != nil {
		return result, asProtectedTraceFailureV1(resultErr)
	}

	exchangeInput := TraceAuthorityExchangeInputV8{
		Contract:                     input.Closure.Contract,
		AuthorityFD:                  input.AuthorityFD,
		CandidatePIDFD:               result.Candidate.PIDFD,
		WorkerPIDFD:                  result.Worker.PIDFD,
		AttemptBindingSHA256:         attempt,
		CandidateTraceHelloSHA256:    sha256.Sum256(result.CandidateHello[:]),
		WorkerTraceHelloSHA256:       sha256.Sum256(result.WorkerHello[:]),
		CandidatePIDFDIdentitySHA256: result.CandidateProcessIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    result.WorkerProcessIdentitySHA256,
		DeadlineMonotonicNS:          input.DeadlineMonotonicNS,
	}
	result.Transcript, resultErr = dependencies.exchange(exchangeInput)
	if resultErr != nil {
		return result, asProtectedTraceFailureV1(resultErr)
	}
	if resultErr = validateProtectedTraceBootstrapTranscriptV8(
		input.Closure.Contract, exchangeInput, result.Transcript,
	); resultErr != nil {
		return result, resultErr
	}
	if resultErr = sendProtectedTraceReceiptV1(
		result.Candidate,
		TraceRoleCandidate,
		attempt,
		result.CandidateProcessIdentitySHA256,
		result.Transcript.Exchange.Candidate.Response,
		input.DeadlineMonotonicNS,
	); resultErr != nil {
		return result, resultErr
	}
	if resultErr = sendProtectedTraceReceiptV1(
		result.Worker,
		TraceRoleWorker,
		attempt,
		result.WorkerProcessIdentitySHA256,
		result.Transcript.Exchange.Worker.Response,
		input.DeadlineMonotonicNS,
	); resultErr != nil {
		return result, resultErr
	}
	return result, nil
}

func receiveProtectedTraceHelloV1(
	endpoint ProtectedEndpointV1,
	role uint32,
	attempt [32]byte,
	deadline uint64,
) ([ProtectedTraceHelloBytesV1]byte, error) {
	result, _, _, err := receiveProtectedTraceHelloObservationV1(
		endpoint, role, attempt, deadline,
	)
	return result, err
}

func sendProtectedTraceReceiptV1(
	endpoint ProtectedEndpointV1,
	role uint32,
	attempt [32]byte,
	processIdentity [32]byte,
	receipt [TraceResponseBytesV1]byte,
	deadline uint64,
) error {
	if err := validateProtectedTraceEndpointV1(endpoint); err != nil {
		return err
	}
	gotRole, gotAttempt, err := validateTraceReceiptV1(receipt[:])
	if err != nil || gotRole != role || gotAttempt != attempt ||
		digestAt(receipt[:], 160) != processIdentity {
		return failure("CSE3001", "protected trace receipt does not bind its endpoint")
	}
	if err := waitTraceAuthorityFDV1(endpoint.ControlFD, pollOutV1, deadline); err != nil {
		return err
	}
	written, err := syscall.SendmsgN(
		endpoint.ControlFD, receipt[:], nil, nil, syscall.MSG_DONTWAIT,
	)
	if err != nil || written != len(receipt) {
		return failure("CSE3001", "forward exact protected trace receipt: %v", err)
	}
	return nil
}

func validateProtectedTraceBootstrapTranscriptV8(
	contract CaptureContractV8,
	input TraceAuthorityExchangeInputV8,
	transcript TraceAuthorityTranscriptV1,
) error {
	if _, err := ValidateTraceAuthorityTranscriptV1(transcript); err != nil {
		return err
	}
	identity, identityOK := contract.Digest("trace_authority_identity_sha256")
	if !trustedCaptureContractV8(contract) || !identityOK ||
		transcript.Exchange.ContractSHA256 != contract.SHA256 ||
		transcript.Exchange.AuthorityIdentitySHA256 != identity ||
		transcript.PublicKey != contract.TraceAuthorityPublicKey ||
		transcript.KeyID != contract.TraceAuthorityKeyID {
		return failure("CSE3001", "protected trace transcript differs from C8 authority")
	}
	candidate, candidateErr := parseTraceRequestV1(transcript.Exchange.Candidate.Request)
	worker, workerErr := parseTraceRequestV1(transcript.Exchange.Worker.Request)
	if candidateErr != nil || workerErr != nil ||
		candidate.Role != TraceRoleCandidate || candidate.Sequence != 0 ||
		worker.Role != TraceRoleWorker || worker.Sequence != 1 ||
		candidate.AttemptBindingSHA256 != input.AttemptBindingSHA256 ||
		worker.AttemptBindingSHA256 != input.AttemptBindingSHA256 ||
		candidate.TraceHelloSHA256 != input.CandidateTraceHelloSHA256 ||
		worker.TraceHelloSHA256 != input.WorkerTraceHelloSHA256 ||
		candidate.PIDFDIdentitySHA256 != input.CandidatePIDFDIdentitySHA256 ||
		worker.PIDFDIdentitySHA256 != input.WorkerPIDFDIdentitySHA256 {
		return failure("CSE3001", "protected trace transcript request projection drifted")
	}
	return nil
}

func validateProtectedTraceEndpointV1(endpoint ProtectedEndpointV1) error {
	if endpoint.Process == nil || endpoint.Process.Pid <= 0 ||
		endpoint.PIDFD < 0 || endpoint.ControlFD < 0 ||
		endpoint.PIDFD == endpoint.ControlFD {
		return failure("CSE3001", "protected trace endpoint authority is incomplete")
	}
	if _, _, errno := syscall.Syscall6(
		linuxSysPIDFDSendSignal,
		uintptr(endpoint.PIDFD),
		0,
		0,
		0,
		0,
		0,
	); errno != 0 {
		return failure("CSE3001", "protected trace endpoint is not alive: %v", errno)
	}
	return nil
}

func protectedTraceEndpointProcessIdentityV1(
	endpoint ProtectedEndpointV1,
	role uint32,
) ([32]byte, error) {
	if role != TraceRoleCandidate && role != TraceRoleWorker {
		return [32]byte{}, failure("CSE3001", "protected trace process role is invalid")
	}
	if err := validateProtectedTraceEndpointV1(endpoint); err != nil {
		return [32]byte{}, err
	}
	bootRaw, err := readBoundedProcFileV1(
		"/proc/sys/kernel/random/boot_id", 64,
	)
	if err != nil {
		return [32]byte{}, err
	}
	bootID, err := decodeTraceBootIDV1(string(bootRaw))
	if err != nil {
		return [32]byte{}, err
	}
	prefix := "/proc/" + strconv.Itoa(endpoint.Process.Pid)
	statusRaw, err := readBoundedProcFileV1(prefix+"/status", protectedTraceMaximumProcBytesV1)
	if err != nil {
		return [32]byte{}, err
	}
	statRaw, err := readBoundedProcFileV1(prefix+"/stat", 8<<10)
	if err != nil {
		return [32]byte{}, err
	}
	starttime, err := parseProtectedTraceStarttimeV1(statRaw)
	if err != nil {
		return [32]byte{}, err
	}
	status, err := parseProtectedTraceStatusV1(statusRaw)
	if err != nil {
		return [32]byte{}, err
	}
	if status.TGID != uint64(endpoint.Process.Pid) || status.Threads != 1 ||
		status.TracerPID != 0 || status.CoreDumping != 0 ||
		status.TraceIsolation != 1 || status.TraceDumpable != 0 ||
		status.TraceExecGeneration == 0 {
		return [32]byte{}, failure("CSE3001", "protected trace process state is not exact")
	}
	var namespace syscall.Stat_t
	if err := syscall.Stat(prefix+"/ns/pid", &namespace); err != nil || namespace.Ino == 0 {
		return [32]byte{}, failure("CSE3001", "read protected trace PID namespace: %v", err)
	}
	major, minor := protectedTraceDeviceNumbersV1(uint64(namespace.Dev))
	if err := validateProtectedTraceEndpointV1(endpoint); err != nil {
		return [32]byte{}, err
	}
	return protectedTraceProcessIdentityV1(bootID, protectedTraceProcessSampleV1{
		PIDNamespaceMajor:   major,
		PIDNamespaceMinor:   minor,
		PIDNamespaceInode:   namespace.Ino,
		TGID:                uint32(status.TGID),
		StarttimeTicks:      starttime,
		TraceExecGeneration: status.TraceExecGeneration,
	})
}

type protectedTraceStatusV1 struct {
	TGID                uint64
	Threads             uint64
	TracerPID           uint64
	CoreDumping         uint64
	Seccomp             uint64
	SeccompFilters      uint64
	TraceIsolation      uint64
	TraceExecGeneration uint64
	TraceDumpable       uint64
}

func parseProtectedTraceStatusV1(raw []byte) (protectedTraceStatusV1, error) {
	if len(raw) == 0 || len(raw) > protectedTraceMaximumProcBytesV1 ||
		raw[len(raw)-1] != '\n' || bytes.Contains(raw, []byte{'\r'}) {
		return protectedTraceStatusV1{}, failure(
			"CSE3001",
			"protected trace status framing is invalid",
		)
	}
	wanted := map[string]*uint64{}
	result := protectedTraceStatusV1{}
	wanted["Tgid"] = &result.TGID
	wanted["Threads"] = &result.Threads
	wanted["TracerPid"] = &result.TracerPID
	wanted["CoreDumping"] = &result.CoreDumping
	wanted["Seccomp"] = &result.Seccomp
	wanted["Seccomp_filters"] = &result.SeccompFilters
	wanted["TraceIsolation"] = &result.TraceIsolation
	wanted["TraceExecGeneration"] = &result.TraceExecGeneration
	wanted["TraceDumpable"] = &result.TraceDumpable
	seen := make(map[string]bool, len(wanted))
	for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		name, value, found := strings.Cut(line, ":")
		target, required := wanted[name]
		if !found || !required {
			continue
		}
		fields := strings.Fields(value)
		if seen[name] || len(fields) != 1 {
			return protectedTraceStatusV1{}, failure(
				"CSE3001",
				"protected trace status row %s is duplicated or malformed",
				name,
			)
		}
		parsed, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return protectedTraceStatusV1{}, failure(
				"CSE3001",
				"protected trace status row %s is invalid",
				name,
			)
		}
		*target = parsed
		seen[name] = true
	}
	if len(seen) != len(wanted) {
		return protectedTraceStatusV1{}, failure(
			"CSE3001",
			"protected trace status required row is absent",
		)
	}
	for name, value := range map[string]uint64{
		"Tgid":            result.TGID,
		"Threads":         result.Threads,
		"TracerPid":       result.TracerPID,
		"CoreDumping":     result.CoreDumping,
		"Seccomp":         result.Seccomp,
		"Seccomp_filters": result.SeccompFilters,
		"TraceIsolation":  result.TraceIsolation,
		"TraceDumpable":   result.TraceDumpable,
	} {
		if value > uint64(^uint32(0)) {
			return protectedTraceStatusV1{}, failure(
				"CSE3001",
				"protected trace status row %s exceeds u32",
				name,
			)
		}
	}
	return result, nil
}

func parseProtectedTraceStarttimeV1(raw []byte) (uint64, error) {
	closeIndex := bytes.LastIndexByte(raw, ')')
	if closeIndex < 0 {
		return 0, failure("CSE3001", "protected trace stat comm field is malformed")
	}
	fields := strings.Fields(string(raw[closeIndex+1:]))
	if len(fields) < 20 {
		return 0, failure("CSE3001", "protected trace stat field set is incomplete")
	}
	value, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || value == 0 {
		return 0, failure("CSE3001", "protected trace starttime is invalid")
	}
	return value, nil
}

func readBoundedProcFileV1(path string, maximum int64) ([]byte, error) {
	if path == "" || maximum <= 0 {
		return nil, failure("CSE3001", "protected trace proc read bound is invalid")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, failure("CSE3001", "open protected trace proc input: %v", err)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || len(raw) == 0 || int64(len(raw)) > maximum {
		return nil, failure("CSE3001", "read bounded protected trace proc input: %v", err)
	}
	return raw, nil
}

func protectedTraceDeviceNumbersV1(device uint64) (uint32, uint32) {
	major := uint32(
		(device&0x0000_0000_000f_ff00)>>8 |
			(device&0xffff_f000_0000_0000)>>32,
	)
	minor := uint32(
		(device & 0x0000_0000_0000_00ff) |
			(device&0x0000_0fff_fff0_0000)>>12,
	)
	return major, minor
}

func closeProtectedTraceBootstrapResultV8(result *ProtectedTraceBootstrapResultV8) {
	if result == nil {
		return
	}
	closeProtectedTraceEndpointV8(&result.Candidate)
	closeProtectedTraceEndpointV8(&result.Worker)
}

func closeProtectedTraceEndpointV8(endpoint *ProtectedEndpointV1) {
	if endpoint == nil {
		return
	}
	if endpoint.ControlFD >= 0 {
		_ = syscall.Shutdown(endpoint.ControlFD, syscall.SHUT_RDWR)
		_ = syscall.Close(endpoint.ControlFD)
		endpoint.ControlFD = -1
	}
	if endpoint.PIDFD >= 0 {
		_, _, _ = syscall.Syscall6(
			linuxSysPIDFDSendSignal,
			uintptr(endpoint.PIDFD),
			uintptr(syscall.SIGKILL),
			0,
			0,
			0,
			0,
		)
	}
	if endpoint.Process != nil {
		_ = endpoint.Process.Kill()
		_, _ = endpoint.Process.Wait()
		endpoint.Process = nil
	}
	if endpoint.PIDFD >= 0 {
		_ = syscall.Close(endpoint.PIDFD)
		endpoint.PIDFD = -1
	}
}

func asProtectedTraceFailureV1(err error) error {
	if err == nil || FailureCode(err) != "" {
		return err
	}
	return failure("CSE3001", "protected trace bootstrap: %v", err)
}

//go:build linux && amd64

package controlseal

import "syscall"

// MaterializeBootstrapResourcesV15 creates the unchanged exact post-Ready
// resource set only after the active C15 closure is independently verified.
func MaterializeBootstrapResourcesV15(
	input BootstrapResourceMaterializationInputV15,
) (BootstrapResourceMaterializationResultV15, error) {
	legacy := BootstrapResourceMaterializationInputV14{
		Closure: RuntimeInputClosureV14{
			Contract: CaptureContractV14{
				captureContractFieldsV6: input.Closure.Contract.captureContractFieldsV6,
			},
			Inputs: input.Closure.Inputs,
		},
		ReadyAccepted:                input.ReadyAccepted,
		ReadyAcceptedSentMonotonicNS: input.ReadyAcceptedSentMonotonicNS,
		CandidateTGID:                input.CandidateTGID,
		CandidateStarttime:           input.CandidateStarttime,
		CandidateIdentitySHA256:      input.CandidateIdentitySHA256,
		WorkerIdentitySHA256:         input.WorkerIdentitySHA256,
		CandidateTraceReceiptSHA256:  input.CandidateTraceReceiptSHA256,
		WorkerTraceReceiptSHA256:     input.WorkerTraceReceiptSHA256,
		TraceReceiptPairSHA256:       input.TraceReceiptPairSHA256,
		TerminalDeadlineMonotonicNS:  input.TerminalDeadlineMonotonicNS,
	}
	return materializeBootstrapResourcesV14(
		legacy,
		func(BootstrapResourceMaterializationInputV14) error {
			return validateBootstrapResourceMaterializationInputV15(input)
		},
	)
}

func validateBootstrapResourceMaterializationInputV15(
	input BootstrapResourceMaterializationInputV15,
) error {
	if !trustedCaptureContractV15(input.Closure.Contract) ||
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
		return failure("CSE3002", "C15 bootstrap resource materialization input is incomplete")
	}
	if err := ValidateCaptureRuntimeInputDigestsV15(
		input.Closure.Contract,
		input.Closure.Inputs,
	); err != nil {
		return failure("CSE3002", "C15 bootstrap resource static closure is invalid: %v", err)
	}
	identity := input.Closure.Contract.ExecutionIdentityV1()
	if input.ReadyAccepted.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		digestIsZero(input.ReadyAccepted.CaptureReadySHA256) ||
		digestIsZero(input.ReadyAccepted.ControllerReauthenticationSHA256) {
		return failure("CSE3002", "ReadyAccepted authority differs from C15")
	}
	if _, err := input.ReadyAccepted.MarshalBinary(); err != nil {
		return err
	}
	return nil
}

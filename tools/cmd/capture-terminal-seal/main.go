package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"tetra_language/tools/internal/controlseal"
)

type captureCLIOptions struct {
	contractFD            int
	traceAuthorityFD      int
	candidateELFFD        int
	workerELFFD           int
	controllerELFFD       int
	policyTemplateFD      int
	callsiteManifestFD    int
	compilerReceiptFD     int
	seccompObjectBundleFD int
	candidatePolicyFD     int
	workerPolicyFD        int
	controllerPolicyFD    int
	seccompFinalFD        int
	rtmManifestFD         int
	rtmLinkEvidenceFD     int
	outputFD              int
	currentExecutableFD   int
}

func main() {
	if handled, err := controlseal.RunEndpointExecHelperV1(os.Args[1:]); handled {
		if err != nil {
			os.Exit(127)
		}
		os.Exit(126)
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func parseCaptureCLI(arguments []string) (captureCLIOptions, error) {
	want := [...]string{
		"--contract-fd", "3",
		"--trace-authority-fd", "4",
		"--candidate-elf-fd", "5",
		"--worker-elf-fd", "6",
		"--controller-elf-fd", "7",
		"--policy-template-fd", "8",
		"--callsite-manifest-fd", "9",
		"--compiler-receipt-fd", "10",
		"--seccomp-object-bundle-fd", "11",
		"--candidate-policy-fd", "12",
		"--worker-policy-fd", "13",
		"--controller-policy-fd", "14",
		"--seccomp-final-fd", "15",
		"--rtm-manifest-fd", "16",
		"--rtm-link-evidence-fd", "17",
		"--output-fd", "18",
		"--current-executable-fd", "19",
	}
	if len(arguments) != len(want) {
		return captureCLIOptions{}, errors.New("CSE3001: exact descriptor-only argv is required")
	}
	for index := range want {
		if arguments[index] != want[index] {
			return captureCLIOptions{}, errors.New("CSE3001: exact descriptor-only argv is required")
		}
	}
	return captureCLIOptions{
		contractFD: 3, traceAuthorityFD: 4,
		candidateELFFD: 5, workerELFFD: 6, controllerELFFD: 7,
		policyTemplateFD: 8, callsiteManifestFD: 9, compilerReceiptFD: 10,
		seccompObjectBundleFD: 11,
		candidatePolicyFD:     12,
		workerPolicyFD:        13,
		controllerPolicyFD:    14,
		seccompFinalFD:        15,
		rtmManifestFD:         16,
		rtmLinkEvidenceFD:     17,
		outputFD:              18,
		currentExecutableFD:   19,
	}, nil
}

func run(arguments []string, stdout, stderr io.Writer) int {
	options, err := parseCaptureCLI(arguments)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := captureTerminalSeal(options); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func captureTerminalSeal(options captureCLIOptions) error {
	closure, err := controlseal.LoadCaptureRuntimeInputClosureV15(
		options.contractFD,
		controlseal.RuntimeInputFDsV15{
			CandidateELF:        options.candidateELFFD,
			WorkerELF:           options.workerELFFD,
			ControllerELF:       options.controllerELFFD,
			PolicyTemplate:      options.policyTemplateFD,
			CallsiteManifest:    options.callsiteManifestFD,
			CompilerReceipt:     options.compilerReceiptFD,
			SeccompObjectBundle: options.seccompObjectBundleFD,
			CandidatePolicy:     options.candidatePolicyFD,
			WorkerPolicy:        options.workerPolicyFD,
			ControllerPolicy:    options.controllerPolicyFD,
			SeccompFinal:        options.seccompFinalFD,
			RTMManifest:         options.rtmManifestFD,
			RTMLinkEvidence:     options.rtmLinkEvidenceFD,
			CurrentExecutable:   options.currentExecutableFD,
		},
	)
	if err != nil {
		return err
	}
	if err := controlseal.ValidateControllerExecutableBytesV15(
		closure.Contract,
		closure.Inputs.CurrentExecutable,
	); err != nil {
		return err
	}
	if _, err := controlseal.ValidateSeccompStaticInputsV8(closure.Inputs); err != nil {
		return err
	}
	if _, err := controlseal.ValidateRuntimeTrustStaticInputsV8(closure.Inputs); err != nil {
		return err
	}
	return errors.New("CSE3001: terminal capture mechanics are not available")
}

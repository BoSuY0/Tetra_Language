package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"tetra_language/tools/internal/controlseal"
)

type validateCLIOptions struct {
	rawEvidenceFD         int
	contractFD            int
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
	verdictFD             int
	currentExecutableFD   int
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func parseValidateCLI(arguments []string) (validateCLIOptions, error) {
	want := [...]string{
		"--raw-evidence-fd", "3",
		"--contract-fd", "4",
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
		"--verdict-fd", "18",
		"--current-executable-fd", "19",
	}
	if len(arguments) != len(want) {
		return validateCLIOptions{}, errors.New("CSE3009: exact descriptor-only argv is required")
	}
	for index := range want {
		if arguments[index] != want[index] {
			return validateCLIOptions{}, errors.New("CSE3009: exact descriptor-only argv is required")
		}
	}
	return validateCLIOptions{
		rawEvidenceFD: 3, contractFD: 4,
		candidateELFFD: 5, workerELFFD: 6, controllerELFFD: 7,
		policyTemplateFD: 8, callsiteManifestFD: 9, compilerReceiptFD: 10,
		seccompObjectBundleFD: 11,
		candidatePolicyFD:     12,
		workerPolicyFD:        13,
		controllerPolicyFD:    14,
		seccompFinalFD:        15,
		rtmManifestFD:         16,
		rtmLinkEvidenceFD:     17,
		verdictFD:             18,
		currentExecutableFD:   19,
	}, nil
}

func run(arguments []string, stdout, stderr io.Writer) int {
	options, err := parseValidateCLI(arguments)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := validateTerminalSeal(options); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func validateTerminalSeal(options validateCLIOptions) error {
	closure, err := controlseal.LoadValidatorRuntimeInputClosureV15(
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
	if _, err := controlseal.ValidateSeccompStaticInputsV8(closure.Inputs); err != nil {
		return err
	}
	if _, err := controlseal.ValidateRuntimeTrustStaticInputsV8(closure.Inputs); err != nil {
		return err
	}
	envelope, err := controlseal.LoadSealedRawEvidenceOutputFDV15(
		options.rawEvidenceFD,
		closure.Contract,
	)
	if err != nil {
		return err
	}
	verdict, err := controlseal.BuildDomainVerdictV15(
		closure.Contract,
		closure.Inputs,
		envelope,
	)
	if err != nil {
		return err
	}
	return controlseal.WriteNewOutputFDV6(options.verdictFD, verdict, 2<<20)
}

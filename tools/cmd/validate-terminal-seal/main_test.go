package main

import (
	"bytes"
	"testing"
)

func validateV8Arguments() []string {
	return []string{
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
}

func TestCSE3009ValidateTerminalSealCLIIsFDOnly(t *testing.T) {
	want := validateV8Arguments()
	mutations := [][]string{
		append(append([]string(nil), want...), "extra"),
		append([]string(nil), want[:len(want)-2]...),
		append([]string{"--raw-evidence", "raw.bin"}, want[2:]...),
		append([]string{"--raw-evidence-fd", "4"}, want[2:]...),
		append([]string(nil), want...),
		append([]string(nil), want...),
	}
	mutations[4][2], mutations[4][4] = mutations[4][4], mutations[4][2]
	mutations[5][18] = "--object-bundle-fd"
	for _, arguments := range mutations {
		if _, err := parseValidateCLI(arguments); err == nil {
			t.Fatalf("arguments passed: %q", arguments)
		}
		var stdout, stderr bytes.Buffer
		if code := run(arguments, &stdout, &stderr); code == 0 {
			t.Fatalf("arguments passed: %q", arguments)
		}
	}
}

func TestCSE3009ValidateTerminalSealCLIExactDescriptorContract(t *testing.T) {
	options, err := parseValidateCLI(validateV8Arguments())
	if err != nil {
		t.Fatal(err)
	}
	if options.rawEvidenceFD != 3 ||
		options.contractFD != 4 ||
		options.candidateELFFD != 5 ||
		options.workerELFFD != 6 ||
		options.controllerELFFD != 7 ||
		options.policyTemplateFD != 8 ||
		options.callsiteManifestFD != 9 ||
		options.compilerReceiptFD != 10 ||
		options.seccompObjectBundleFD != 11 ||
		options.candidatePolicyFD != 12 ||
		options.workerPolicyFD != 13 ||
		options.controllerPolicyFD != 14 ||
		options.seccompFinalFD != 15 ||
		options.rtmManifestFD != 16 ||
		options.rtmLinkEvidenceFD != 17 ||
		options.verdictFD != 18 ||
		options.currentExecutableFD != 19 {
		t.Fatalf("descriptor contract = %+v", options)
	}
}

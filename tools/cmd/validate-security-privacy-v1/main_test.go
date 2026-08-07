package main

import (
	"path/filepath"
	"runtime"
	"testing"
)

func repositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestSecurityPrivacyContractsMatchTD008SP1(t *testing.T) {
	if err := validateRepositoryContracts(repositoryRoot(t)); err != nil {
		t.Fatal(err)
	}
}

func TestForbiddenIPCReceivePrimitivesRemainAbsent(t *testing.T) {
	if err := validateForbiddenSourcePrimitives(repositoryRoot(t)); err != nil {
		t.Fatal(err)
	}
}

func TestRecvmsgRightsLeakMatrix(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the frozen physical IPC ABI is linux-x64")
	}
	results, err := runRightsLeakMatrix()
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 20 {
		t.Fatalf("probe count = %d, want 20", len(results))
	}
	for _, result := range results {
		wantAccepted := false
		switch result.Profile {
		case "NONE", "RECEIVE_CREDENTIALS_ONLY":
			wantAccepted = result.SentRights == 0
		case "RECEIVE_CREDENTIALS_AT_MOST_ONE_FD":
			wantAccepted = result.SentRights <= 1
		case "RECEIVE_EXACT_ONE_FD_ONLY":
			wantAccepted = result.SentRights == 1
		default:
			t.Fatalf("unexpected profile %q", result.Profile)
		}
		if result.Accepted != wantAccepted {
			t.Fatalf(
				"%s with %d rights accepted=%t, want %t",
				result.Profile,
				result.SentRights,
				result.Accepted,
				wantAccepted,
			)
		}
		if result.FDBefore != result.FDAfter {
			t.Fatalf(
				"%s with %d rights leaked descriptors: before=%d after=%d",
				result.Profile,
				result.SentRights,
				result.FDBefore,
				result.FDAfter,
			)
		}
	}
}

func TestReceiveOutcomeSemantics(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the frozen physical IPC ABI is linux-x64")
	}
	results, err := runReceiveOutcomeProbes()
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 4 {
		t.Fatalf("probe count = %d, want 4", len(results))
	}
	for _, result := range results {
		if !result.Passed {
			t.Fatalf("%s did not pass", result.Name)
		}
	}
}

func TestDeterministicNegativeCases(t *testing.T) {
	for _, testCase := range []negativeCase{
		{Name: "implicit-flow", Kind: negativeImplicitFlow},
		{Name: "cap-plus-one", Kind: negativeCapPlusOne},
		{Name: "operation-6-substitution", Kind: negativeOperation6},
		{Name: "operation-7-substitution", Kind: negativeOperation7},
		{Name: "ancillary-profile-mismatch", Kind: negativeAncillaryProfileMismatch},
		{Name: "replay", Kind: negativeReplay},
		{Name: "wrong-peer", Kind: negativeWrongPeer},
		{Name: "token-double-consume", Kind: negativeTokenDoubleConsume},
		{Name: "revocation", Kind: negativeRevocation},
	} {
		t.Run(testCase.Name, func(t *testing.T) {
			if err := executeNegativeCase(testCase); err != nil {
				t.Fatal(err)
			}
		})
	}
}

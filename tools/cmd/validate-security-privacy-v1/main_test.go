package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

func TestForbiddenIPCReceivePrimitivesAllowOutputTruncationInspection(t *testing.T) {
	root := t.TempDir()
	actornet := filepath.Join(root, "cli", "internal", "actornet")
	safety := filepath.Join(root, "compiler", "tests", "safety")
	for _, directory := range []string{actornet, safety} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(actornet, "receive.go")
	allowed := []byte("package actornet\nimport \"syscall\"\n" +
		"func truncated(flags int) bool { " +
		"return flags&syscall.MSG_TRUNC != 0 }\n")
	if err := os.WriteFile(path, allowed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateForbiddenSourcePrimitives(root); err != nil {
		t.Fatalf("output MSG_TRUNC inspection was rejected: %v", err)
	}
	forbidden := []byte("package actornet\nimport \"syscall\"\n" +
		"func receive(fd int, data, control []byte) { " +
		"syscall.Recvmsg(fd, data, control, nil, syscall.MSG_TRUNC) }\n")
	if err := os.WriteFile(path, forbidden, 0o600); err != nil {
		t.Fatal(err)
	}
	err := validateForbiddenSourcePrimitives(root)
	if err == nil || !strings.Contains(err.Error(), "syscall.MSG_TRUNC") {
		t.Fatalf("input MSG_TRUNC error = %v", err)
	}
	aliased := []byte("package actornet\nimport \"syscall\"\n" +
		"func receive(fd int, data, control []byte) { " +
		"flags := syscall.MSG_TRUNC; " +
		"syscall.Recvmsg(fd, data, control, nil, flags) }\n")
	if err := os.WriteFile(path, aliased, 0o600); err != nil {
		t.Fatal(err)
	}
	err = validateForbiddenSourcePrimitives(root)
	if err == nil || !strings.Contains(err.Error(), "syscall.MSG_TRUNC") {
		t.Fatalf("aliased input MSG_TRUNC error = %v", err)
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

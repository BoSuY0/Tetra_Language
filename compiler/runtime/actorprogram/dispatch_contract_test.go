package actorprogram

import (
	"crypto/sha256"
	"os"
	"strings"
	"testing"
)

func TestDispatchSuccessorV3ExactRoleDigests(t *testing.T) {
	common := sha256.Sum256([]byte(dispatchCallABICommonPreimageV3))
	wantCommon := mustDispatchSuccessorDigestV3(t,
		"e4e2dcd880e9a997048b9ceca9cd3ea8954048c4727a48adb6f37d31ce9d71f2")
	if common != wantCommon {
		t.Fatal("common CallABI preimage changed")
	}
	cases := []struct {
		role DispatchRoleV3
		hex  string
	}{
		{DispatchRoleActorLeafV3,
			"29f4fce596c92e11429bb13acce9cdcbf7a09ea2e03012ea40e9536abaa58d01"},
		{DispatchRoleTaskLeafV3,
			"4d73866619ec028ade9e38739167e7fc5dffb4dcea0ecbce85246ff37813f38e"},
		{DispatchRoleActorDispatchV3,
			"c6f05bb07494bbb92e460b18f5b1ef15d89f337f0eff4a4344529d0a30bb27ee"},
		{DispatchRoleTaskDispatchV3,
			"9178fb0d8bd25130a9acdeab3e72708f2df7b226422ec5455a5410f50d1dcb68"},
		{DispatchRoleActorValidatorV3,
			"cf43ee714e5fcba5586621be2e9e682fff4d2e0f29aeda1b4233204812bd7ed5"},
		{DispatchRoleTaskValidatorV3,
			"edecc4e02d0e04e5ca2774f67e6c7b00116cc6e79958436b2bf544ca8c3443e8"},
		{DispatchRoleFatalV3,
			"0c33d677d91236a9342793394a7f1933ac827723a6c36db3883343478002012b"},
		{DispatchRoleActorTrampolineV3,
			"cfaca81e0477e550b002dcbd5ba4537121bb484db0acd1078fd7f97a03d2e465"},
		{DispatchRoleTaskTrampolineV3,
			"5575718d093c7475277e3062f73ea199c183c4f4850cd35c6b6bd1a5a433bb67"},
		{DispatchRoleStartupVerifierV3,
			"c61a57ac92a86af4267773e6f4facd8f8b6a52bbac0e600be2cb5a3eab315c9b"},
	}
	seen := make(map[DigestV1]bool)
	for _, test := range cases {
		got, err := DispatchRoleCallABIDigestV3(test.role)
		if err != nil {
			t.Fatal(err)
		}
		if got != mustDispatchSuccessorDigestV3(t, test.hex) || seen[got] {
			t.Fatalf("role %d digest differs or duplicates another role", test.role)
		}
		seen[got] = true
	}
	for _, role := range []DispatchRoleV3{0, 11, 65535} {
		if _, err := DispatchRoleCallABIDigestV3(role); err == nil {
			t.Fatalf("accepted unassigned role %d", role)
		}
	}
	if BuiltinPermitContractDigestV2() != mustDispatchSuccessorDigestV3(t,
		"1778d26161f31173037bd55f8e56ce24cdeab99a132f7dd375c08d3a059b91f4") {
		t.Fatal("permit preimage changed")
	}
	if RuntimeLocatorLayoutDigestV2() != mustDispatchSuccessorDigestV3(t,
		"c419997ad20c2aa2b399e07bc90d3ec80a80977c93f00b6956f4468685d6c315") {
		t.Fatal("locator preimage changed")
	}
}

func TestDispatchSuccessorV3DocumentedPreimages(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/architecture/actor_task_program_dispatch_v2.md")
	if err != nil {
		t.Fatal(err)
	}
	roles := make([]string, 0, 10)
	for role := DispatchRoleActorLeafV3; role <= DispatchRoleStartupVerifierV3; role++ {
		block, err := dispatchRolePreimageV3(role)
		if err != nil {
			t.Fatal(err)
		}
		roles = append(roles, block)
	}
	for _, test := range []struct {
		name string
		want string
	}{
		{"callabi-common", dispatchCallABICommonPreimageV3},
		{"callabi-roles", strings.Join(roles, "\n")},
		{"builtin-permit", builtinPermitPreimageV2},
		{"locator-layout", runtimeLocatorLayoutPreimageV2},
	} {
		t.Run(test.name, func(t *testing.T) {
			start := "<!-- P68-V2-DIGEST " + test.name + " START -->\n" + "```text\n"
			end := "```\n<!-- P68-V2-DIGEST " + test.name + " END -->"
			text := string(raw)
			if strings.Count(text, start) != 1 || strings.Count(text, end) != 1 {
				t.Fatal("missing or duplicate preimage marker")
			}
			_, after, _ := strings.Cut(text, start)
			got, _, ok := strings.Cut(after, end)
			if !ok || got != test.want {
				t.Fatal("documented preimage differs from executable contract")
			}
		})
	}
	if !strings.Contains(dispatchStartupVerifierPreimageV3,
		"authority=RTM_v1_authenticated_coordinator_R15_and_three_manifest_capabilities\n") {
		t.Fatal("successor changed RTM authority")
	}
}

func TestDispatchSuccessorV3PredecessorIdentitiesStaySeparate(t *testing.T) {
	for role := ProviderRoleV1(1); role <= ProviderRoleCountV1; role++ {
		oldKind, oldOperation, oldABI, err := providerRoleRulesV1(role)
		if err != nil {
			t.Fatal(err)
		}
		kind, operation, abi, err := providerRoleRulesV2(ProviderRoleV2(role))
		if err != nil {
			t.Fatal(err)
		}
		if kind != oldKind || operation != oldOperation || abi == oldABI {
			t.Fatalf("role %d changed kind or reused predecessor ABI", role)
		}
	}
	if BuiltinPermitContractDigestV2() ==
		mustDispatchSuccessorDigestV3(t, builtinPermitContractSHA256V1) {
		t.Fatal("successor reused predecessor permit")
	}
	for _, role := range []ProviderRoleV2{0, 7, 65535} {
		if _, _, _, err := providerRoleRulesV2(role); err == nil {
			t.Fatalf("accepted extra provider role %d", role)
		}
	}
}

func mustDispatchSuccessorDigestV3(t *testing.T, value string) DigestV1 {
	t.Helper()
	digest, err := parseDigestHexV1(value)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

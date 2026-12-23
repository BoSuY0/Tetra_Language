package scriptstest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestActorClaimsRegressionWorkflowRunsManuallyWithoutReleaseGate(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(
			repoRoot(t),
			".github",
			"workflows",
			"actor-claims-regression.yml",
		),
	)
	if err != nil {
		t.Fatalf("read actor claims regression workflow: %v", err)
	}
	text := string(raw)
	assertManualWorkflowTrigger(t, text)
	for _, want := range []string{
		"name: actor-claims-regression",
		"  workflow_dispatch:",
		"actor-claims-regression-linux:",
		"runs-on: ubuntu-24.04",
		"timeout-minutes: 15",
		"actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
		"actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
		"go-version: \"1.26.5\"",
		("go run ./tools/cmd/repo validate-actor-capabilities --manifest docs" +
			"/contracts/actors/actor-capability-manifest.v1.json"),
		("go test ./tools/internal/repocmd/validate-actor-capabilities ./tools/valida" +
			"tors/actorprod ./tools/validators/actordist ./tools/internal/repocmd/valida" +
			"te-actor-runtime-foundation ./tools/internal/repocmd/validate-distributed-a" +
			"ctor-runtime ./tools/scriptstest -run 'ActorCapability|ActorRu" +
			"ntimeFoundation|DistributedActor|ActorClaimsRegression' -count" +
			"=1"),
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("actor claims regression workflow missing %q", want)
		}
	}
	section := workflowJobSection(text, "actor-claims-regression-linux:")
	for _, forbidden := range []string{("actor-runtime-foundation-linux-x64-gat" +
		"e.sh"), "continue-on-error", "|| true", "set +e", "GOCACHE=/tmp", "GOTMPDIR=/tmp"} {
		if strings.Contains(section, forbidden) {
			t.Fatalf(
				"actor claims regression workflow must not contain release gate, bypass, or tmpfs marker %q",
				forbidden,
			)
		}
	}
}

func containsWorkflowFragment(text, fragment string) bool {
	text = strings.ReplaceAll(text, "\\\r\n", "")
	text = strings.ReplaceAll(text, "\\\n", "")
	return strings.Contains(
		strings.Join(strings.Fields(text), ""),
		strings.Join(strings.Fields(fragment), ""),
	)
}

func TestActorClaimsRegressionManualRunIncludesLegacyActorDocs(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(
			repoRoot(t),
			".github",
			"workflows",
			"actor-claims-regression.yml",
		),
	)
	if err != nil {
		t.Fatalf("read actor claims regression workflow: %v", err)
	}
	trigger := strings.SplitN(string(raw), "\npermissions:", 2)[0]
	assertManualWorkflowTrigger(t, string(raw))
	if strings.Contains(trigger, "paths:") || strings.Contains(trigger, "paths-ignore:") {
		t.Fatal("manual actor checks must not filter out legacy actor documentation")
	}
}

func assertManualWorkflowTrigger(t *testing.T, text string) {
	t.Helper()
	trigger := strings.SplitN(text, "\npermissions:", 2)[0]
	if !strings.Contains(trigger, "  workflow_dispatch:") {
		t.Fatal("workflow must allow manual dispatch")
	}
	for _, event := range []string{"  push:", "  pull_request:", "  schedule:"} {
		if strings.Contains(trigger, event) {
			t.Fatalf("manual workflow must not use %s", event)
		}
	}
}

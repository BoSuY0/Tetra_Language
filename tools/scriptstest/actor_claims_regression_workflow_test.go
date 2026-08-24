package scriptstest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestActorClaimsRegressionWorkflowRunsOnPRAndPushWithoutReleaseGate(t *testing.T) {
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
	for _, want := range []string{
		"name: actor-claims-regression",
		"  pull_request:",
		"  push:",
		"  workflow_dispatch:",
		"actor-claims-regression-linux:",
		"runs-on: ubuntu-24.04",
		"timeout-minutes: 15",
		"actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
		"actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
		"go-version: \"1.26.5\"",
		("go run ./tools/cmd/validate-actor-capabilities --manifest docs" +
			"/contracts/actors/actor-capability-manifest.v1.json"),
		("go test ./tools/cmd/validate-actor-capabilities ./tools/valida" +
			"tors/actorprod ./tools/validators/actordist ./tools/cmd/valida" +
			"te-actor-runtime-foundation ./tools/cmd/validate-distributed-a" +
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

func TestActorClaimsRegressionWorkflowCoversLegacyActorDocs(t *testing.T) {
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
	for _, want := range []string{
		`"docs/spec/runtime/actors.md"`,
		`"docs/user/platform/async_actors_guide.md"`,
		`"docs/audits/runtime/actors/**"`,
		`"docs/plans/**actor**"`,
		`"docs/plans/**actors**"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf(
				"actor claims regression workflow missing actor docs path filter %q",
				want,
			)
		}
	}
}

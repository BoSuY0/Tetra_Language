package driver

import (
	"tetra_language/compiler/driver/entryledger"
)

// FeatureStatus is the release-truth lifecycle label for a public Tetra feature.
type FeatureStatus string

const (
	FeatureStatusCurrent             FeatureStatus = "current"
	FeatureStatusExperimental        FeatureStatus = "experimental"
	FeatureStatusReleaseCandidate    FeatureStatus = "release_candidate"
	FeatureStatusUnsupported         FeatureStatus = "unsupported"
	FeatureStatusLegacyCompatibility FeatureStatus = "legacy_compatibility"
	FeatureStatusPlanned             FeatureStatus = "planned"
	FeatureStatusPostV1              FeatureStatus = "post-v1"
)

// FeatureInfo is a machine-readable release-truth registry entry.
type FeatureInfo struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Status    FeatureStatus `json:"status"`
	Since     string        `json:"since,omitempty"`
	Scope     string        `json:"scope"`
	Stability string        `json:"stability"`
	Docs      []string      `json:"docs"`
}

// FullV1FeatureGateCommand binds one typed A0 gate identifier to an exact
// repository command. The feature ledger copies these bindings without
// treating command presence as implementation or release evidence.
type FullV1FeatureGateCommand struct {
	ID              string   `json:"id"`
	Argv            []string `json:"argv"`
	EnvironmentRefs []string `json:"environment_refs"`
	Availability    string   `json:"availability"`
}

// FullV1FeatureGateCommands returns the executable command registry consumed
// by docs/contracts/compiler/full-v1-feature-ledger.v1.json. The returned
// slices are detached so callers cannot mutate the compiler's frozen view.
func FullV1FeatureGateCommands() []FullV1FeatureGateCommand {
	entryledger.Unrecordable("FullV1FeatureGateCommands", "entry replay is not implemented")
	commands := []FullV1FeatureGateCommand{
		fullV1FeatureGateCommand(
			"actor-runtime-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Actor|Actors|Runtime|Ownership", "-count=1",
		),
		fullV1FeatureGateCommand(
			"actor-task-transfer-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Actor|Task|Ownership|Transfer", "-count=1",
		),
		fullV1FeatureGateCommand(
			"async-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Async|Await|Task|TypedError", "-count=1",
		),
		fullV1FeatureGateCommand(
			"callable-level0-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Closure|FunctionType|Callable|Type", "-count=1",
		),
		fullV1FeatureGateCommand(
			"capsule-metadata-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Capsule|Property", "-count=1",
		),
		fullV1FeatureGateCommand(
			"cli-tests",
			"go", "test", "-buildvcs=false", "./cli/...", "-count=1",
		),
		fullV1FeatureGateCommand(
			"compiler-safety-tests",
			"go", "test", "-buildvcs=false", "./compiler/tests/safety/...", "-count=1",
		),
		fullV1FeatureGateCommand(
			"diagnostic-validation",
			"go", "test", "-buildvcs=false", "./tools/internal/repocmd/validate-diagnostic/...", "-count=1",
		),
		fullV1FeatureGateCommand(
			"eco-validator-tests",
			"go", "test", "-buildvcs=false", "./cli/tests/eco", "./tools/validators/eco",
			"./tools/internal/repocmd/validate-eco-lock", "./tools/internal/repocmd/validate-eco-materialization",
			"./tools/cmd/validate-eco-mirror", "./tools/internal/repocmd/validate-eco-needmap",
			"./tools/internal/repocmd/validate-eco-publish", "./tools/internal/repocmd/validate-eco-seed",
			"./tools/internal/repocmd/validate-eco-trust", "./tools/internal/repocmd/validate-eco-unpack",
			"./tools/internal/repocmd/validate-eco-vault", "-count=1",
		),
		fullV1FeatureGateCommand(
			"formatter-check",
			"go", "run", "-buildvcs=false", "./cli/cmd/tetra", "fmt", "--check",
			"examples", "lib", "runtime/selfhost",
		),
		fullV1FeatureGateCommand(
			"frontend-tests",
			"go", "test", "-buildvcs=false", "./compiler/frontend/syntax/...", "-count=1",
		),
		fullV1FeatureGateCommand(
			"full-ci",
			"bash", "scripts/ci/test-all.sh", "--full", "--keep-going",
		),
		fullV1FeatureGateCommand(
			"generic-semantics-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Generic|Monomorph|Module|Inference", "-count=1",
		),
		fullV1FeatureGateCommand(
			"lifetime-ssa-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Ownership|Borrow|Consume|Inout|Lifetime|Task", "-count=1",
		),
		fullV1FeatureGateCommand(
			"lifetime-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Lifetime|Resource|Island|Task", "-count=1",
		),
		fullV1FeatureGateCommandWithEnvironment(
			"linux-native-smoke",
			[]string{"TETRA_V1_REPORT_DIR"},
			"go", "run", "-buildvcs=false", "./cli/cmd/tetra", "smoke",
			"--target", "linux-x64", "--run=false", "--report",
			"${TETRA_V1_REPORT_DIR}/linux-x64-smoke.json",
		),
		fullV1FeatureGateCommand(
			"lsp-smoke-tests",
			"go", "test", "-buildvcs=false", "./tools/internal/repocmd/validate-lsp-smoke/...", "-count=1",
		),
		fullV1FeatureGateCommand(
			"lsp-stdio-tests",
			"go", "test", "-buildvcs=false", "./tools/internal/repocmd/validate-lsp-stdio/...", "-count=1",
		),
		fullV1FeatureSuccessorGateCommand(
			"native-actor-platform-linux-x64-gate",
			[]string{"TETRA_V1_REPORT_DIR"},
			"bash", "scripts/release/native-actor-platform-linux-x64-gate.sh",
			"--report-dir", "${TETRA_V1_REPORT_DIR}/actors",
		),
		fullV1FeatureGateCommand(
			"ownership-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Ownership|Borrow|Consume|Inout", "-count=1",
		),
		fullV1FeatureGateCommand(
			"privacy-consent-budget-tests",
			"go", "test", "-buildvcs=false", "./compiler/tests/safety/...",
			"-run", "Privacy|Consent|Budget|Effect", "-count=1",
		),
		fullV1FeatureGateCommand(
			"protocol-semantics-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Protocol|Conformance|Extension|Generic", "-count=1",
		),
		fullV1FeatureGateCommandWithEnvironment(
			"release-gate",
			[]string{"TETRA_V1_REPORT_DIR"},
			"bash", "scripts/release/gate.sh", "--report-dir", "${TETRA_V1_REPORT_DIR}",
		),
		fullV1FeatureGateCommand(
			"runtime-abi-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Runtime|ABI|Object|Link", "-count=1",
		),
		fullV1FeatureGateCommand(
			"semantic-type-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Type|Inference|Enum|Optional|Extension|Module", "-count=1",
		),
		fullV1FeatureGateCommand(
			"task-runtime-tests",
			"go", "test", "-buildvcs=false", "./compiler/...",
			"-run", "Task|Runtime|Async|Stress", "-count=1",
		),
		fullV1FeatureGateCommand(
			"tools-tests",
			"go", "test", "-buildvcs=false", "./tools/...", "-count=1",
		),
		fullV1FeatureGateCommandWithEnvironment(
			"validate-api-docs",
			[]string{"TETRA_V1_GENERATED_DOCS"},
			"go", "run", "-buildvcs=false", "./tools/cmd/repo", "validate-api-docs",
			"--docs", "${TETRA_V1_GENERATED_DOCS}",
		),
		fullV1FeatureGateCommand(
			"validate-flow-only",
			"go", "run", "-buildvcs=false", "./tools/cmd/repo", "validate-flow-only",
			"examples", "lib", "runtime/selfhost",
		),
		fullV1FeatureGateCommand(
			"verify-docs",
			"go", "run", "-buildvcs=false", "./tools/cmd/repo", "verify-docs",
			"--manifest", "docs/generated/manifest.json",
		),
		fullV1FeatureGateCommandWithEnvironment(
			"web-smoke",
			[]string{"TETRA_V1_REPORT_DIR"},
			"bash", "scripts/release/web-smoke.sh", "--report",
			"${TETRA_V1_REPORT_DIR}/wasm32-web.json",
		),
	}
	for index := range commands {
		commands[index].Argv = append([]string(nil), commands[index].Argv...)
		commands[index].EnvironmentRefs = append(
			[]string{}, commands[index].EnvironmentRefs...,
		)
	}
	return commands
}

func fullV1FeatureGateCommand(id string, argv ...string) FullV1FeatureGateCommand {
	return FullV1FeatureGateCommand{
		ID: id, Argv: argv, EnvironmentRefs: []string{}, Availability: "REPOSITORY_COMMAND",
	}
}

func fullV1FeatureGateCommandWithEnvironment(
	id string,
	environmentRefs []string,
	argv ...string,
) FullV1FeatureGateCommand {
	command := fullV1FeatureGateCommand(id, argv...)
	command.EnvironmentRefs = environmentRefs
	return command
}

func fullV1FeatureSuccessorGateCommand(
	id string,
	environmentRefs []string,
	argv ...string,
) FullV1FeatureGateCommand {
	command := fullV1FeatureGateCommandWithEnvironment(id, environmentRefs, argv...)
	command.Availability = "SUCCESSOR_PENDING"
	return command
}

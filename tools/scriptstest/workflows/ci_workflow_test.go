package workflows

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/gatecontract"
)

const workflowUploadArtifactAction = "actions/upload-artifact@" +
	"043fb46d1a93c77aae656e7c1c64a875d1fc6a0a"

func TestWorkflowToolchainPinsAreExact(t *testing.T) {
	files, err := filepath.Glob(
		filepath.Join(repoRoot(t), ".github", "workflows", "*.yml"),
	)
	if err != nil {
		t.Fatalf("glob workflows: %v", err)
	}
	if len(files) != 7 {
		t.Fatalf("workflow count = %d, want 7", len(files))
	}
	allowedActions := map[string]bool{
		("actions/checkout@" +
			"9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0"): true,
		("actions/download-artifact@" +
			"3e5f45b2cfb9172054b4087a40e8e0b5a5461e7c"): true,
		("actions/setup-go@" +
			"924ae3a1cded613372ab5595356fb5720e22ba16"): true,
		("actions/upload-artifact@" +
			"043fb46d1a93c77aae656e7c1c64a875d1fc6a0a"): true,
	}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(raw)
		for _, forbidden := range []string{
			"ubuntu-latest", "windows-latest", "macos-latest",
			"go-version: \"1.25.x\"", "github.com/rhysd/actionlint/cmd/actionlint@",
		} {
			if strings.Contains(text, forbidden) {
				t.Fatalf("workflow %s contains forbidden identity %q", path, forbidden)
			}
		}
		wantGo := `go-version: "1.26.5"`
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
				wantGo = `go-version: "1.26.5"`
				if filepath.Base(path) == "ci.yml" && line == "  supply-chain-vulnerability-scan-linux:" {
					wantGo = `go-version: "1.26.12"`
				}
			}
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "uses: ") {
				ref := strings.TrimSpace(strings.TrimPrefix(trimmed, "uses: "))
				if !allowedActions[ref] {
					t.Fatalf("workflow %s contains unbound action %q", path, ref)
				}
			}
			if strings.HasPrefix(trimmed, "go-version:") && trimmed != wantGo {
				t.Fatalf("workflow %s contains nonfrozen Go version %q", path, trimmed)
			}
		}
	}
	ciRaw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	if !strings.Contains(
		string(ciRaw),
		"go run -buildvcs=false ./tools/cmd/repo validate-toolchain-lock --workflow-only",
	) {
		t.Fatal("ci workflow does not run the repository-owned workflow pin validator")
	}
}

func TestGoJobDirectoriesExistBeforeSetup(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range []string{"fast-smoke-linux:", "fast-go-linux:", "nightly-full-linux:"} {
		section := workflowJobSection(string(raw), job)
		checkout := strings.Index(section, "uses: actions/checkout@")
		mkdir := strings.Index(section, `mkdir -p "$GOCACHE" "$GOTMPDIR"`)
		setup := strings.Index(section, "uses: actions/setup-go@")
		if checkout < 0 || mkdir <= checkout || setup <= mkdir {
			t.Errorf("%s create Go directories after checkout and before setup-go", job)
		}
	}
}

func TestCIWorkflowIncludesManualStabilizationAndRobustnessJobs(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"workflow_dispatch:",
		"test-all-quick-linux:",
		"test-all-quick-linux:\n    if: github.event_name == 'workflow_dispatch'",
		"bash scripts/ci/test-all.sh --quick --keep-going --report-dir reports/ci-test-all-quick",
		"stabilization-linux:",
		"stabilization-linux:\n    if: github.event_name == 'workflow_dispatch'",
		"bash scripts/ci/with-headless-wayland.sh --socket wayland-test-all-stabilization-ci --",
		("bash scripts/ci/test-all.sh --stabilization --keep-going --rep" +
			"ort-dir reports/ci-test-all-stabilization"),
		"test-all-stabilization-linux",
		"coverage-linux:",
		("go test ./compiler/... ./cli/... ./tools/... -covermode=atomic -" +
			"coverprofile=coverage.out -count=1"),
		"if: always()",
		"race-linux:",
		"go test -race ./compiler/... ./cli/... ./tools/... -count=1",
		"supply-chain-vulnerability-scan-linux:",
		"go install golang.org/x/vuln/cmd/govulncheck@v1.3.0",
		"govulncheck ./compiler/... ./cli/... ./tools/...",
		"fuzz-short-linux:",
		"bash scripts/dev/fuzz-nightly.sh --short --out-dir \"$RUNNER_TEMP/fuzz-short\"",
		"fuzz-nightly-linux:",
		"bash scripts/dev/fuzz-nightly.sh --fuzztime 5m --out-dir \"$RUNNER_TEMP/fuzz-nightly\"",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("ci workflow missing %q", want)
		}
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

func TestCIWorkflowPinsLineLengthMigrationRatchet(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"Line-length migration ratchet gate",
		"--baseline tools/cmd/validate/line-length/baseline.json",
		"--ratchet",
		("migration_sha=\"39b698a76abd765e9b108b6e8a7ade1fbad2ed63e360624ba068" +
			"0ffe7734b016\""),
		"approved one-time line-length migration baseline bootstrap",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("ci workflow missing line-length migration policy %q", want)
		}
	}
	if strings.Contains(text, "--changed-from HEAD^") {
		t.Fatal("migration ratchet must validate the complete baseline-covered tree")
	}
}

func TestCIWorkflowHasLeastPrivilegeConcurrencyAndTimeouts(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"permissions:\n  contents: read",
		"concurrency:\n  group: ${{ github.workflow }}-" +
			"${{ github.event_name }}-${{ github.ref }}",
		"cancel-in-progress: true",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("ci workflow missing %q", want)
		}
	}
	for _, job := range []string{
		"fast-smoke-linux:",
		"desktop-build:",
		"desktop-native:",
		"fast-go-linux:",
		"nightly-full-linux:",
		"test:",
		"test-all-quick-linux:",
		"stabilization-linux:",
		"coverage-linux:",
		"race-linux:",
		"supply-chain-vulnerability-scan-linux:",
		"fuzz-short-linux:",
		"fuzz-nightly-linux:",
		"release-v1-0-0-readiness-linux:",
		"surface-product-slice-linux:",
		"surface-release-readiness-linux:",
		"memory-islands-surface-release-readiness-linux:",
		"actor-runtime-foundation-linux:",
		"ram-contract-release-readiness-linux:",
		"memory-100-prod-stable-linux:",
		"techempower-report-schemas-linux:",
		"lint-workflows-and-shell-linux:",
	} {
		if !workflowJobHasField(text, job, "timeout-minutes:") {
			t.Fatalf("ci workflow job %s missing job-level timeout-minutes", job)
		}
	}
}

func TestCIWorkflowIncludesSurfaceReleaseReadinessJob(t *testing.T) {
	root := repoRoot(t)
	contract := loadSurfaceReleaseContract(t, root)
	reportRoot := "reports/surface-product-v1"
	raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"surface-release-readiness-linux:",
		"surface-release-readiness-linux:\n    if: github.event_name == 'workflow_dispatch'",
		"runs-on: ubuntu-24.04",
		"timeout-minutes: 90",
		"actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
		"actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
		"go-version: \"1.26.5\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: Surface Morph gate",
		"bash scripts/release/surface/morph-gate.sh --report-dir reports/surface-morph-gate",
		"name: Surface product gate",
		"bash scripts/release/surface/product-gate.sh --report-dir " + reportRoot,
		"name: Surface experimental regression gate",
		"bash scripts/release/surface/gate.sh --report-dir reports/surface-experimental-regression",
		"name: Safe view lifetime gate",
		"bash scripts/release/safe-view-lifetime/gate.sh --report-dir reports/safe-view-lifetime",
		"name: Surface API stability gate",
		("bash scripts/release/surface/api-stability-gate.sh --report-dir " +
			"reports/surface-api-stability-v1"),
		"name: Full tests",
		"bash scripts/ci/test.sh",
		"name: Docs and manifest",
		"go run ./tools/cmd/repo gen-manifest -o docs/generated/manifest.json",
		"go run ./tools/cmd/repo validate-manifest --manifest docs/generated/manifest.json",
		"go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json",
		"git diff --exit-code -- docs/generated/manifest.json",
		"name: Surface final readiness",
		"mkdir -p reports/surface-ui-production-final",
		"go run ./tools/cmd/repo validate-surface-final-readiness --write",
		"--report-dir reports/surface-ui-production-final",
		"--product-report-dir reports/surface-product-v1",
		"--current-git-head \"${GITHUB_SHA}\"",
		("go run ./tools/cmd/repo validate-artifact-hashes --write --root " +
			"reports/surface-ui-production-final --out reports/surface-ui-production-" +
			"final/artifact-hashes.json"),
		("go run ./tools/cmd/repo validate-artifact-hashes --manifest reports/" +
			"surface-ui-production-final/artifact-hashes.json"),
		("go run ./tools/cmd/repo validate-surface-final-readiness --report-" +
			"dir reports/surface-ui-production-final --expected-scope surface-v1-" +
			"linux-web --require-clean --require-package"),
		"name: Upload release reports",
		"if: always()",
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
		"name: tetra-surface-release-v1-${{ github.sha }}",
		"path: |",
		"reports/surface-morph-gate",
		"reports/surface-experimental-regression",
		"reports/safe-view-lifetime",
		"reports/surface-api-stability-v1",
		"reports/surface-ui-production-final",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("ci workflow missing Surface release readiness detail %q", want)
		}
	}
	jobSection := workflowJobSection(text, "surface-release-readiness-linux:")
	if jobSection == "" {
		t.Fatalf("ci workflow missing surface-release-readiness-linux job section")
	}
	assertWorkflowUploadsContractArtifacts(t, jobSection, reportRoot, contract)
	if strings.Contains(text, "continue-on-error: true") {
		t.Fatalf(
			"Surface release readiness job must not silently continue after missing production dependencies",
		)
	}
}

func TestCIWorkflowDoesNotRepeatTheCanonicalGoSuite(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	job := workflowJobSection(string(raw), "surface-release-readiness-linux:")
	if strings.Count(job, "bash scripts/ci/test.sh") != 1 {
		t.Fatal("surface readiness must run the canonical suite exactly once")
	}
	for _, line := range strings.Split(job, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "go test ") && strings.Contains(line, "./compiler/...") {
			t.Fatalf("surface readiness repeats the canonical Go suite: %s", line)
		}
	}
}

func TestCIWorkflowIncludesSurfaceProductSliceJob(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"surface-product-slice-linux:",
		"surface-product-slice-linux:\n    if: github.event_name == 'workflow_dispatch'",
		"runs-on: ubuntu-24.04",
		"timeout-minutes: 90",
		"actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
		"actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
		"go-version: \"1.26.5\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: Surface product-slice gate",
		"export GOTELEMETRY=off",
		`export GOCACHE="${PWD}/.cache/go-build-surface-product-slice-ci"`,
		`export GOTMPDIR="${PWD}/.cache/go-tmp-surface-product-slice-ci"`,
		"command -v weston",
		"sudo apt-get install -y weston",
		"wayland-surface-product-slice-ci",
		("bash scripts/release/surface/surface-product-slice-gate.sh --" +
			"report-dir reports/surface-product-slice-ci"),
		"name: Upload Surface product-slice reports",
		"if: always()",
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
		"name: tetra-surface-product-slice-${{ github.sha }}-linux-x64",
		"path: reports/surface-product-slice-ci",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("ci workflow missing Surface product-slice detail %q", want)
		}
	}
}

func TestCIWorkflowIncludesIntegratedMemoryIslandsSurfaceReadinessJob(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"memory-islands-surface-release-readiness-linux:",
		"memory-islands-surface-release-readiness-linux:\n" +
			"    if: github.event_name == 'workflow_dispatch'",
		"runs-on: ubuntu-24.04",
		"timeout-minutes: 120",
		"actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
		"actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
		"go-version: \"1.26.5\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: Integrated Memory/Islands/Surface release gate",
		("bash scripts/release/post_v0_4/memory-islands-surface-" +
			"production-gate.sh --report-dir reports/memory-islands-surface-" +
			"production"),
		"name: Upload integrated Memory/Islands/Surface release reports",
		"if: always()",
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
		"name: tetra-memory-islands-surface-${{ github.sha }}",
		"path: reports/memory-islands-surface-production",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("ci workflow missing integrated release readiness detail %q", want)
		}
	}
	if strings.Contains(text, "continue-on-error: true") {
		t.Fatalf(
			("integrated Memory/Islands/Surface readiness job must not " +
				"silently continue after missing production dependencies"),
		)
	}
}

func TestCIWorkflowIncludesMemory100ProdStableGateJob(t *testing.T) {
	root := repoRoot(t)
	contract := loadMemory100Contract(t, root)
	reportRoot := "reports/memory-100/final"
	raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"memory-100-prod-stable-linux:",
		"memory-100-prod-stable-linux:\n    if: github.event_name == 'workflow_dispatch'",
		"runs-on: ubuntu-24.04",
		"timeout-minutes: 150",
		"actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
		"actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
		"go-version: \"1.26.5\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: Memory100 prod-stable gate",
		"export GOTELEMETRY=off",
		`export GOCACHE="${PWD}/.cache/go-build-memory-100-prod-stable-ci"`,
		`export GOTMPDIR="${PWD}/.cache/go-tmp-memory-100-prod-stable-ci"`,
		`mkdir -p "$GOCACHE" "$GOTMPDIR"`,
		("bash scripts/release/post_v0_4/memory-100-prod-stable-gate.sh --" +
			"report-dir reports/memory-100/final"),
		"name: Upload Memory100 prod-stable reports",
		"if: always()",
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
		"name: tetra-memory-100-prod-stable-${{ github.sha }}-linux-x64",
		"path: " + reportRoot,
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("ci workflow missing Memory100 prod-stable detail %q", want)
		}
	}
	section := workflowJobSection(text, "memory-100-prod-stable-linux:")
	assertOrderedFragments(
		t,
		section,
		"name: Memory100 prod-stable gate",
		("bash scripts/release/post_v0_4/memory-100-prod-stable-gate.sh --" +
			"report-dir reports/memory-100/final"),
		"name: Upload Memory100 prod-stable reports",
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
	)
	for _, forbidden := range []string{
		"continue-on-error",
		"|| true",
		"set +e",
		"GOCACHE=/tmp",
		"GOTMPDIR=/tmp",
	} {
		if strings.Contains(section, forbidden) {
			t.Fatalf(
				"Memory100 CI gate must not contain bypass or tmpfs cache marker %q",
				forbidden,
			)
		}
	}
	assertWorkflowUploadsContractArtifacts(t, section, reportRoot, contract)
}

func TestCIWorkflowIncludesActorRuntimeFoundationGateJob(t *testing.T) {
	root := repoRoot(t)
	contract := loadActorRuntimeFoundationContract(t, root)
	reportRoot := "reports/actor-runtime-foundation/final"
	raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	section := workflowJobSection(text, "actor-runtime-foundation-linux:")
	if section == "" {
		t.Fatalf("ci workflow missing actor-runtime-foundation-linux job")
	}
	for _, want := range []string{
		"actor-runtime-foundation-linux:",
		"actor-runtime-foundation-linux:\n    if: github.event_name == 'workflow_dispatch'",
		"runs-on: ubuntu-24.04",
		"timeout-minutes: 120",
		"actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
		"fetch-depth: 2",
		"actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
		"go-version: \"1.26.5\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: Actor runtime foundation gate",
		("bash scripts/release/post_v0_4/actor-runtime-foundation-linux-" +
			"x64-gate.sh --report-dir ") + reportRoot,
		"name: Upload actor runtime foundation reports",
		"if: always()",
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
		"name: tetra-actor-runtime-foundation-${{ github.sha }}-linux-x64",
		"reports/actor-runtime-foundation/final/**",
	} {
		if !containsWorkflowFragment(section, want) {
			t.Fatalf("ci workflow missing actor runtime foundation detail %q", want)
		}
	}
	assertOrderedFragments(
		t,
		section,
		"name: Actor runtime foundation gate",
		("bash scripts/release/post_v0_4/actor-runtime-foundation-linux-" +
			"x64-gate.sh --report-dir reports/actor-runtime-foundation/final"),
		"name: Upload actor runtime foundation reports",
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
	)
	if strings.Contains(section, "continue-on-error") {
		t.Fatalf("actor runtime foundation CI gate must not use continue-on-error")
	}
	assertWorkflowUploadsContractArtifacts(t, section, reportRoot, contract)
}

func TestCIWorkflowIncludesRAMContractReleaseReadinessJob(t *testing.T) {
	root := repoRoot(t)
	contract := loadRAMContract(t, root)
	reportRoot := "reports/ram-contract-release"
	raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"ram-contract-release-readiness-linux:",
		"ram-contract-release-readiness-linux:\n    if: github.event_name == 'workflow_dispatch'",
		"runs-on: ubuntu-24.04",
		"timeout-minutes: 60",
		"actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
		"actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
		"go-version: \"1.26.5\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: RAM contract release gate",
		"bash scripts/release/post_v0_4/ram-contract-linux-x64-smoke.sh --report-dir " + reportRoot,
		"name: Upload RAM contract release reports",
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
		"name: tetra-ram-contract-${{ github.sha }}-linux-x64",
		"path: " + reportRoot,
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf(
				"ci workflow missing RAM contract release readiness detail %q",
				want,
			)
		}
	}
	section := workflowJobSection(text, "ram-contract-release-readiness-linux:")
	assertWorkflowUploadsContractArtifacts(t, section, reportRoot, contract)
	if strings.Contains(section, "continue-on-error") {
		t.Fatalf("RAM contract CI gate must not use continue-on-error")
	}
}

func TestSurfaceReleaseReadinessWorkflowRunsNonOptionalSurfaceGates(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"surface-release-readiness-linux:",
		"bash scripts/release/surface/product-gate.sh --report-dir reports/surface-product-v1",
		"bash scripts/release/surface/gate.sh --report-dir reports/surface-experimental-regression",
		"bash scripts/release/safe-view-lifetime/gate.sh --report-dir reports/safe-view-lifetime",
		("bash scripts/release/surface/api-stability-gate.sh --report-dir " +
			"reports/surface-api-stability-v1"),
		"go run ./tools/cmd/repo validate-surface-final-readiness --write",
		("go run ./tools/cmd/repo validate-surface-final-readiness --report-" +
			"dir reports/surface-ui-production-final --expected-scope surface-v1-" +
			"linux-web --require-clean --require-package"),
		"reports/surface-product-v1",
		"reports/surface-experimental-regression",
		"reports/safe-view-lifetime",
		"reports/surface-api-stability-v1",
		"reports/surface-ui-production-final",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf(
				"ci workflow missing non-optional Surface release readiness detail %q",
				want,
			)
		}
	}
}

func TestSurfaceProductGateWorkflowWiringHasNoBypass(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	section := workflowJobSection(text, "surface-release-readiness-linux:")
	assertOrderedFragments(
		t,
		section,
		"name: Surface Morph gate",
		"name: Surface product gate",
		"bash scripts/release/surface/product-gate.sh --report-dir reports/surface-product-v1",
		"name: Surface experimental regression gate",
		"name: Surface final readiness",
		"validate-surface-final-readiness --write",
		"validate-surface-final-readiness --report-dir reports/surface-ui-production-final",
		"name: Upload release reports",
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
	)
	for _, forbidden := range []string{
		"continue-on-error",
		"|| true",
		"set +e",
		"GOCACHE=/tmp",
		"GOTMPDIR=/tmp",
	} {
		if strings.Contains(section, forbidden) {
			t.Fatalf(
				"Surface product gate CI job must not contain bypass or tmpfs cache marker %q",
				forbidden,
			)
		}
	}
}

func TestSurfaceProductSliceGateWorkflowWiringHasNoBypass(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	section := workflowJobSection(text, "surface-product-slice-linux:")
	assertOrderedFragments(
		t,
		section,
		"name: Surface product-slice gate",
		`export GOCACHE="${PWD}/.cache/go-build-surface-product-slice-ci"`,
		`export GOTMPDIR="${PWD}/.cache/go-tmp-surface-product-slice-ci"`,
		("bash scripts/release/surface/surface-product-slice-gate.sh --" +
			"report-dir reports/surface-product-slice-ci"),
		"name: Upload Surface product-slice reports",
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
	)
	for _, forbidden := range []string{
		"continue-on-error",
		"|| true",
		"set +e",
		"GOCACHE=/tmp",
		"GOTMPDIR=/tmp",
	} {
		if strings.Contains(section, forbidden) {
			t.Fatalf(
				"Surface product-slice CI job must not contain bypass or tmpfs cache marker %q",
				forbidden,
			)
		}
	}
}

func TestSurfaceReleaseGatesHaveNoContinueOnError(t *testing.T) {
	for _, rel := range []string{
		filepath.Join(".github", "workflows", "ci.yml"),
		filepath.Join(".github", "workflows", "release-packages.yml"),
	} {
		raw, err := os.ReadFile(filepath.Join(repoRoot(t), rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(raw)
		if strings.Contains(text, "continue-on-error: true") {
			t.Fatalf("%s must not use continue-on-error for release gates", rel)
		}
	}
}

func TestCIWorkflowIncludesSupplyChainVulnerabilityScan(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := workflowJobSection(string(raw), "supply-chain-vulnerability-scan-linux:")
	for _, want := range []string{
		"supply-chain-vulnerability-scan-linux:",
		"supply-chain-vulnerability-scan-linux:\n    if: github.event_name == 'workflow_dispatch'",
		"runs-on: ubuntu-24.04",
		"timeout-minutes: 20",
		"actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
		"actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
		"go-version: \"1.26.12\"",
		"name: Install govulncheck",
		"go install golang.org/x/vuln/cmd/govulncheck@v1.3.0",
		"name: govulncheck",
		"shell: bash",
		"govulncheck ./compiler/... ./cli/... ./tools/...",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf(
				"ci workflow missing supply-chain vulnerability scan detail %q",
				want,
			)
		}
	}
}

func TestDesktopSmokeRunsOnMatchingHosts(t *testing.T) {
	text := readText(t, filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	build := workflowJobSection(text, "desktop-build:")
	run := workflowJobSection(text, "desktop-native:")
	programs := "name: tetra-v1.0.0-${{ github.sha }}-programs-${{ matrix.target }}"
	for _, want := range []string{
		"target: [macos-arm64, macos-x64, windows-x64]",
		"bash scripts/dev/bootstrap.sh",
		`python3 -B scripts/ci/native_smoke.py build "$TARGET" programs`,
		"--validate-only --report programs/cross.json",
		programs,
	} {
		if !strings.Contains(build, want) {
			t.Fatalf("desktop build missing %q", want)
		}
	}
	for _, want := range []string{
		"needs: desktop-build",
		"runs-on: ${{ matrix.os }}",
		"os: macos-15 target: macos-arm64 report: macos-smoke.json",
		"os: macos-15-intel target: macos-x64 report: macos-smoke.json",
		"os: windows-2022 target: windows-x64 report: windows-smoke.json",
		"uses: actions/download-artifact@",
		programs,
		`"$py" -B scripts/ci/native_smoke.py run "$TARGET" programs`,
		"path: ${{ matrix.report }}",
		"if-no-files-found: error",
	} {
		if !containsWorkflowFragment(run, want) {
			t.Fatalf("native execution missing %q", want)
		}
	}
	if strings.Contains(build+run, "continue-on-error") {
		t.Fatal("native smoke must block on failure")
	}
}

func TestCIWorkflowIncludesCurrentV100ReleaseReadinessJob(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"release-v1-0-0-readiness-linux:",
		"release-v1-0-0-readiness-linux:\n    if: github.event_name == 'workflow_dispatch'",
		"needs: test",
		"cmp ./tetra ./t",
		"[[ $(./t version) == v1.0.0 ]]",
		"./tetra doctor",
		"./t check -I . tetra-compiler",
		"bash scripts/ci/standalone-cli.sh ./t",
		"mkdir -p reports/ci-release-v1.0.0-readiness reports/v1.0.0",
		"./tetra features --format=json > reports/v1.0.0/features.json",
		"./tetra targets --format=json > reports/v1.0.0/targets.json",
		"./tetra smoke --target linux-x64 --run=true --report reports/v1.0.0/linux-host-smoke.json",
		"bash scripts/release/v0_4_0/distributed-actors-linux-x64-smoke.sh --report-dir reports/v1.0.0",
		"bash scripts/release/v0_4_0/native-ui-linux-x64-smoke.sh --report-dir reports/v1.0.0",
		"cp reports/v1.0.0/features.json reports/ci-release-v1.0.0-readiness/features.json",
		"cp reports/v1.0.0/targets.json reports/ci-release-v1.0.0-readiness/targets.json",
		"go run ./tools/cmd/repo validate-v0-4-readiness \\",
		"--expected-version v1.0.0 \\",
		"--features reports/v1.0.0/features.json \\",
		"--targets reports/v1.0.0/targets.json \\",
		"--manifest docs/generated/manifest.json \\",
		"docs/release/v0_4/data/v0_4_0_scope_decisions.json > reports/v1.0.0/scope.json",
		"--scope-decisions reports/v1.0.0/scope.json",
		"go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json",
		("go run ./tools/cmd/repo validate-v0-4-completion-audit --audit docs/" +
			"release/v0_4/v0_4_0_completion_audit.md --expected-status achieved"),
		"name: tetra-v1.0.0-${{ github.sha }}-release-readiness-linux",
		"path: |",
		"reports/ci-release-v1.0.0-readiness",
		"reports/v1.0.0",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf(
				"ci workflow missing current v1.0.0 release readiness detail %q",
				want,
			)
		}
	}
	if strings.Contains(text, "v0.3.0") || strings.Contains(text, "v0_3_0") ||
		strings.Contains(text, "v0.4.0") {
		t.Fatalf("ci workflow contains stale release assumptions")
	}
}

func TestCIWorkflowValidatesTechEmpowerReportSchemas(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"techempower-report-schemas-linux:",
		"techempower-report-schemas-linux:\n    if: github.event_name == 'workflow_dispatch'",
		"timeout-minutes: 20",
		"name: Validate TechEmpower report schemas",
		("go run ./tools/cmd/repo validate-techempower-report --report docs/" +
			"benchmarks/techempower_local_smoke_skip_db_report.json --allow-skip-db"),
		("go run ./tools/cmd/repo validate-techempower-report --report docs/" +
			"benchmarks/techempower_scram_single_query_local_report.json"),
		("go run ./tools/cmd/repo validate-techempower-report --report docs/" +
			"benchmarks/techempower_scram_single_query_matrix_local_report.json"),
		("go run ./tools/cmd/repo validate-techempower-report --report docs/" +
			"benchmarks/techempower_scram_endpoint_matrix_local_report.json"),
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("ci workflow missing TechEmpower report schema detail %q", want)
		}
	}
}

func TestCIWorkflowArtifactNamesAreReleaseAware(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	names := workflowUploadArtifactNames(string(raw))
	want := []string{
		"tetra-repo-health-${{ github.sha }}",
		"tetra-v1.0.0-${{ github.sha }}-programs-${{ matrix.target }}",
		"tetra-v1.0.0-${{ github.sha }}-native-${{ matrix.target }}",
		"tetra-v1.0.0-${{ github.sha }}-smoke-${{ runner.os }}",
		"tetra-v1.0.0-${{ github.sha }}-test-all-quick-linux",
		"tetra-v1.0.0-${{ github.sha }}-memory-leak-soak-linux",
		"tetra-v1.0.0-${{ github.sha }}-memory-runtime-latency-linux",
		"tetra-v1.0.0-${{ github.sha }}-test-all-stabilization-linux",
		"tetra-v1.0.0-${{ github.sha }}-release-readiness-linux",
		"tetra-surface-product-slice-${{ github.sha }}-linux-x64",
		"tetra-surface-release-v1-${{ github.sha }}",
		"tetra-memory-islands-surface-${{ github.sha }}",
		"tetra-actor-runtime-foundation-${{ github.sha }}-linux-x64",
		"tetra-ram-contract-${{ github.sha }}-linux-x64",
		"tetra-memory-100-prod-stable-${{ github.sha }}-linux-x64",
		"tetra-v1.0.0-${{ github.sha }}-coverage-linux",
		"tetra-v1.0.0-${{ github.sha }}-fuzz-short-linux",
		"tetra-v1.0.0-${{ github.sha }}-fuzz-nightly-linux",
	}
	if len(names) != len(want) {
		t.Fatalf("ci workflow upload-artifact names = %v, want %v", names, want)
	}
	for _, wantName := range want {
		if !stringSliceContains(names, wantName) {
			t.Fatalf(
				"ci workflow upload-artifact names = %v, missing %q",
				names,
				wantName,
			)
		}
	}
	for _, name := range names {
		if strings.Contains(name, "full-platform-ui-runtime") {
			t.Fatalf("ci workflow duplicates standalone full-platform artifact %q", name)
		}
	}
	for _, name := range names {
		if !strings.Contains(name, "${{ github.sha }}") {
			t.Fatalf("ci workflow artifact name %q missing git SHA metadata", name)
		}
		if !strings.Contains(name, "v1.0.0") &&
			!strings.Contains(name, "repo-health") &&
			!strings.Contains(name, "surface-product-slice") &&
			!strings.Contains(name, "surface-release-v1") &&
			!strings.Contains(name, "memory-islands-surface") &&
			!strings.Contains(name, "actor-runtime-foundation") &&
			!strings.Contains(name, "ram-contract") &&
			!strings.Contains(name, "memory-100-prod-stable") &&
			!strings.Contains(name, "full-platform-ui-runtime") {
			t.Fatalf("ci workflow artifact name %q missing release-aware scope", name)
		}
	}
}

func TestCIWorkflowIncludesMinimalActionAndShellLinting(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"lint-workflows-and-shell-linux:",
		"bash -n",
		"go run -buildvcs=false ./tools/cmd/repo validate-toolchain-lock --workflow-only",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("ci workflow missing linting detail %q", want)
		}
	}
}

func TestPullRequestRunsNativeSources(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	job := workflowJobSection(string(raw), "fast-smoke-linux:")
	for _, want := range []string{
		"github.event_name == 'pull_request'",
		"validate-test-report --run-native=./tetra",
		"--source-roots=examples,lib,packages --source-target=linux-x64",
		"--source-jobs=4",
		"TETRA_NATIVE_TEST_COMPILER=\"$PWD/tetra\" go test -count=1 ./tools/internal/verify/native",
	} {
		if !strings.Contains(job, want) {
			t.Errorf("native PR job missing %q", want)
		}
	}
}

func TestCIWorkflowValidatesSmokeJSONReportsBeforeUpload(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"),
	)
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := workflowJobSection(string(raw), "test:")
	if text == "" {
		t.Fatalf("ci workflow missing test job")
	}
	compactText := compactWorkflowText(text)
	for _, report := range []string{
		`smoke_${target}.json`,
		`smoke_${target}_islands_debug.json`,
	} {
		run := `--report "` + report + `"`
		validate := ("go run ./tools/cmd/repo smoke-report-to-checklist --validate-only -" +
			"-report \"") + report + `"`
		runIndex := strings.Index(compactText, compactWorkflowText(run))
		if runIndex < 0 {
			t.Fatalf("ci workflow missing smoke report generation %q", run)
		}
		validateIndex := strings.Index(compactText, compactWorkflowText(validate))
		if validateIndex < 0 {
			t.Fatalf("ci workflow missing smoke report validation %q", validate)
		}
		if validateIndex < runIndex {
			t.Fatalf("ci workflow validates %q before it is generated", report)
		}
	}
	uploadIndex := strings.Index(
		compactText,
		compactWorkflowText("uses: "+workflowUploadArtifactAction),
	)
	if uploadIndex < 0 {
		t.Fatalf("ci workflow missing smoke report upload")
	}
	validateIndex := strings.LastIndex(
		compactText,
		compactWorkflowText("go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report"),
	)
	if validateIndex < 0 || uploadIndex < validateIndex {
		t.Fatalf("ci workflow must validate smoke JSON reports before upload")
	}
}

func workflowJobHasField(workflow, job, field string) bool {
	inJob := false
	for _, line := range strings.Split(workflow, "\n") {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") {
			inJob = line == "  "+job
			continue
		}
		if inJob && strings.Contains(line, "    "+field) {
			return true
		}
	}
	return false
}

func workflowUploadArtifactNames(workflow string) []string {
	lines := strings.Split(workflow, "\n")
	var names []string
	for i, line := range lines {
		if !strings.Contains(line, "uses: "+workflowUploadArtifactAction) {
			continue
		}
		for _, candidate := range lines[i+1:] {
			if strings.HasPrefix(candidate, "      - ") {
				break
			}
			trimmed := strings.TrimSpace(candidate)
			if strings.HasPrefix(trimmed, "name: ") {
				names = append(names, strings.TrimPrefix(trimmed, "name: "))
				break
			}
		}
	}
	return names
}

func workflowJobSection(workflow, job string) string {
	lines := strings.Split(workflow, "\n")
	var section []string
	inJob := false
	for _, line := range lines {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") {
			if inJob {
				break
			}
			inJob = line == "  "+job
		}
		if inJob {
			section = append(section, line)
		}
	}
	return strings.Join(section, "\n")
}

func assertWorkflowUploadsContractArtifacts(
	t *testing.T,
	workflowSection, reportRoot string,
	contract gatecontract.Contract,
) {
	t.Helper()
	uploadPaths := workflowUploadPaths(workflowSection)
	if len(uploadPaths) == 0 {
		t.Fatalf("workflow section has no upload-artifact paths for %s", reportRoot)
	}
	var missing []string
	for _, artifactPath := range ciArtifactPaths(t, contract) {
		expectedPath := reportRoot + "/" + artifactPath
		if !workflowUploadPathsCover(uploadPaths, expectedPath) {
			missing = append(missing, expectedPath)
		}
	}
	if len(missing) > 0 {
		t.Fatalf(
			("workflow upload paths do not cover Surface release contract ci" +
				"_artifacts under %s\nmissing: %q\nupload paths: %q"),
			reportRoot,
			missing,
			uploadPaths,
		)
	}
}

func workflowUploadPaths(workflowSection string) []string {
	lines := strings.Split(workflowSection, "\n")
	var paths []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "path:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(trimmed, "path:"))
		if value != "" && value != "|" && value != ">" {
			paths = append(paths, normalizeWorkflowUploadPath(value))
			continue
		}
		baseIndent := len(line) - len(strings.TrimLeft(line, " "))
		for j := i + 1; j < len(lines); j++ {
			candidate := lines[j]
			candidateTrimmed := strings.TrimSpace(candidate)
			if candidateTrimmed == "" || strings.HasPrefix(candidateTrimmed, "#") {
				continue
			}
			indent := len(candidate) - len(strings.TrimLeft(candidate, " "))
			if indent <= baseIndent {
				break
			}
			paths = append(paths, normalizeWorkflowUploadPath(candidateTrimmed))
		}
	}
	return paths
}

func workflowUploadPathsCover(uploadPaths []string, artifactPath string) bool {
	for _, uploadPath := range uploadPaths {
		if uploadPath == "" {
			continue
		}
		if strings.HasSuffix(uploadPath, "/**/*") {
			uploadPath = strings.TrimSuffix(uploadPath, "/**/*")
		} else if strings.HasSuffix(uploadPath, "/**") {
			uploadPath = strings.TrimSuffix(uploadPath, "/**")
		}
		if artifactPath == uploadPath ||
			strings.HasPrefix(artifactPath, uploadPath+"/") {
			return true
		}
	}
	return false
}

func normalizeWorkflowUploadPath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, "\"'")
	return strings.TrimSuffix(path, "/")
}

func stringSliceContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

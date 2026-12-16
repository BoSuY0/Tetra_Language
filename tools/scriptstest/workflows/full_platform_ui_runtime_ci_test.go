package workflows

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFullPlatformUIRuntimeWorkflowProducesTargetHostReports(t *testing.T) {
	path := filepath.Join(
		repoRoot(t),
		".github",
		"workflows",
		"full-platform-ui-runtime.yml",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read full-platform UI runtime workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"name: full-platform-ui-runtime",
		"workflow_dispatch:",
		"contents: read",
		"target-host-ui-runtime:",
		"fail-fast: false",
		"runs-on: ${{ matrix.os }}",
		`case "${{ runner.os }}" in`,
		`Windows) tetra_bin="$RUNNER_TEMP/tetra.exe" ;;`,
		`*) tetra_bin="$RUNNER_TEMP/tetra" ;;`,
		`go build -o "$tetra_bin" ./cli/cmd/tetra`,
		`"$tetra_bin" version`,
		"os: windows-2025",
		"target: windows-x64",
		"report: windows-ui-runtime.json",
		"os: macos-15-intel",
		"target: macos-x64",
		"report: macos-ui-runtime.json",
		("go run ./tools/cmd/repo platform-ui-runtime-smoke --target \"${{ " +
			"matrix.target }}\" --report \"${{ matrix.report }}\""),
		`version="$("$tetra_bin" version)"`,
		`printf 'version=%s\n' "$version" >>"$GITHUB_OUTPUT"`,
		`expected_version: ${{ steps.reference.outputs.version }}`,
		`test -n "$expected_version"`,
		"expected_git_head=\"$(git rev-parse HEAD)\"",
		("go run ./tools/cmd/repo validate-windows-ui-runtime --report windows-" +
			"ui-runtime.json --expected-version \"$expected_version\" --expected-git-" +
			"head \"$expected_git_head\""),
		("go run ./tools/cmd/repo validate-macos-ui-runtime --report macos-ui-" +
			"runtime.json --expected-version \"$expected_version\" --expected-git-head " +
			"\"$expected_git_head\""),
		"uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
		"name: tetra-full-platform-ui-runtime-${{ github.sha }}-${{ matrix.target }}",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("full-platform UI runtime workflow missing %q", want)
		}
	}
}

func TestFullPlatformUIRuntimeWorkflowRunsManually(t *testing.T) {
	path := filepath.Join(
		repoRoot(t),
		".github",
		"workflows",
		"full-platform-ui-runtime.yml",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read full-platform UI runtime workflow: %v", err)
	}
	text := string(raw)
	assertManualWorkflowTrigger(t, text)
	for _, want := range []string{
		"on:",
		"workflow_dispatch:",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("full-platform UI runtime workflow missing trigger %q", want)
		}
	}
}

func TestFullPlatformUIRuntimeWorkflowFetchesHistoryForDocVerification(t *testing.T) {
	path := filepath.Join(
		repoRoot(t),
		".github",
		"workflows",
		"full-platform-ui-runtime.yml",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read full-platform UI runtime workflow: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "target-host-ui-runtime:") ||
		!strings.Contains(text, "fetch-depth: 2") {
		t.Fatalf(
			"full-platform UI runtime target-host jobs must fetch HEAD^ for report git-head checks",
		)
	}
	gateSection := workflowJobSection(text, "full-platform-ui-runtime-gate-linux:")
	if !strings.Contains(gateSection, "fetch-depth: 0") {
		t.Fatalf(
			"full-platform UI runtime Linux aggregation gate must fetch full history for docs verification",
		)
	}
}

func TestFullPlatformUIRuntimeWorkflowEnablesWindowsLongPathsBeforeCheckout(
	t *testing.T,
) {
	path := filepath.Join(
		repoRoot(t),
		".github",
		"workflows",
		"full-platform-ui-runtime.yml",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read full-platform UI runtime workflow: %v", err)
	}
	targetHostSection := workflowJobSection(string(raw), "target-host-ui-runtime:")
	assertOrderedFragments(
		t,
		targetHostSection,
		"Enable Git long paths on Windows",
		"if: runner.os == 'Windows'",
		"shell: pwsh",
		"git config --global core.longpaths true",
		"uses: actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
	)
}

func TestFullPlatformUIRuntimeWorkflowAggregatesTargetHostReports(t *testing.T) {
	path := filepath.Join(
		repoRoot(t),
		".github",
		"workflows",
		"full-platform-ui-runtime.yml",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read full-platform UI runtime workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"full-platform-ui-runtime-gate-linux:",
		"needs: target-host-ui-runtime",
		"runs-on: ubuntu-24.04",
		("TETRA_WINDOWS_UI_RUNTIME_REPORT: >- ${{ format(" +
			"'reports/full-platform-ui-runtime-targets/{0}-windows-x64/{1}'," +
			"format('tetra-full-platform-ui-runtime-{0}',github.sha)," +
			"'windows-ui-runtime.json') }}"),
		("TETRA_MACOS_UI_RUNTIME_REPORT: >- ${{ format(" +
			"'reports/full-platform-ui-runtime-targets/{0}-macos-x64/{1}'," +
			"format('tetra-full-platform-ui-runtime-{0}',github.sha)," +
			"'macos-ui-runtime.json') }}"),
		"uses: actions/download-artifact@3e5f45b2cfb9172054b4087a40e8e0b5a5461e7c",
		"Build CLI for aggregation gate",
		"bash scripts/dev/bootstrap.sh",
		"pattern: tetra-full-platform-ui-runtime-${{ github.sha }}-*",
		"path: reports/full-platform-ui-runtime-targets",
		("bash scripts/release/full_platform/ui-runtime-gate.sh --report-" +
			"dir reports/full-platform-ui-runtime"),
		"name: tetra-full-platform-ui-runtime-${{ github.sha }}-gate",
		"path: reports/full-platform-ui-runtime",
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf(
				"full-platform UI runtime workflow missing aggregation detail %q",
				want,
			)
		}
	}
}

func TestMainCIWorkflowDoesNotDuplicateFullPlatformTargetHostJob(t *testing.T) {
	path := filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read CI workflow: %v", err)
	}
	if strings.Contains(string(raw), "full-platform-ui-runtime-target-host:") {
		t.Fatal("CI workflow duplicates the standalone full-platform target-host job")
	}
}

func TestFullPlatformUIRuntimeWorkflowRunsWindowsThreadAffinityRegression(
	t *testing.T,
) {
	path := filepath.Join(
		repoRoot(t),
		".github",
		"workflows",
		"full-platform-ui-runtime.yml",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read workflow: %v", err)
	}
	section := workflowJobSection(string(raw), "target-host-ui-runtime:")
	for _, want := range []string{
		"timeout-minutes: 45",
		"Windows UI OS-thread affinity regression",
		"if: runner.os == 'Windows'",
		"go test -buildvcs=false \\",
		"./tools/internal/repocmd/platform-ui-runtime-smoke \\",
		"-run '^TestWindowsPlatformProbeCompletesUnderSchedulerPressure$' \\",
		"-count=20 \\",
		"-timeout=10m",
	} {
		if !containsWorkflowFragment(section, want) {
			t.Fatalf("workflow missing Windows thread-affinity detail %q", want)
		}
	}
	assertOrderedFragments(
		t,
		section,
		"uses: actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
		"Windows UI OS-thread affinity regression",
		"Target-host UI runtime smoke",
	)
	regressionIndex := strings.Index(section, "Windows UI OS-thread affinity regression")
	if regressionIndex < 0 {
		t.Fatal("workflow missing Windows thread-affinity step")
	}
	regressionSection := section[regressionIndex:]
	assertOrderedFragments(
		t,
		regressionSection,
		"if: runner.os == 'Windows'",
		"-run '^TestWindowsPlatformProbeCompletesUnderSchedulerPressure$'",
		"-count=20",
		"-timeout=10m",
		"Target-host UI runtime smoke",
	)
}

func TestFullPlatformUIRuntimeWorkflowAllowsCurrentGitHubMacOSIntelLabel(t *testing.T) {
	path := filepath.Join(repoRoot(t), ".github", "actionlint.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read actionlint config: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "macos-15-intel") {
		t.Fatalf(
			"actionlint config must allow GitHub's current Intel macOS runner label",
		)
	}
}

func TestMainCIWorkflowDelegatesFullPlatformUIRuntimeFanIn(t *testing.T) {
	root := repoRoot(t)
	ciPath := filepath.Join(root, ".github", "workflows", "ci.yml")
	ciRaw, err := os.ReadFile(ciPath)
	if err != nil {
		t.Fatalf("read CI workflow: %v", err)
	}
	for _, forbidden := range []string{
		"full-platform-ui-runtime-target-host:",
		"full-platform-ui-runtime-gate-linux:",
	} {
		if strings.Contains(string(ciRaw), forbidden) {
			t.Fatalf("CI workflow duplicates standalone job %q", forbidden)
		}
	}
	standalonePath := filepath.Join(root, ".github", "workflows", "full-platform-ui-runtime.yml")
	standaloneRaw, err := os.ReadFile(standalonePath)
	if err != nil {
		t.Fatalf("read standalone workflow: %v", err)
	}
	text := string(standaloneRaw)
	for _, want := range []string{
		"target-host-ui-runtime:",
		"full-platform-ui-runtime-gate-linux:",
		"needs: target-host-ui-runtime",
		"os: windows-2025",
		"target: windows-x64",
		"os: macos-15-intel",
		"target: macos-x64",
		("go run ./tools/cmd/repo platform-ui-runtime-smoke --target \"${{ " +
			"matrix.target }}\" --report \"${{ matrix.report }}\""),
		`expected_version: ${{ steps.reference.outputs.version }}`,
		`test -n "$expected_version"`,
		"expected_git_head=\"$(git rev-parse HEAD)\"",
		("go run ./tools/cmd/repo validate-windows-ui-runtime --report windows-" +
			"ui-runtime.json --expected-version \"$expected_version\" --expected-git-" +
			"head \"$expected_git_head\""),
		("go run ./tools/cmd/repo validate-macos-ui-runtime --report macos-ui-" +
			"runtime.json --expected-version \"$expected_version\" --expected-git-head " +
			"\"$expected_git_head\""),
		("TETRA_WINDOWS_UI_RUNTIME_REPORT: >- ${{ format(" +
			"'reports/full-platform-ui-runtime-targets/{0}-windows-x64/{1}'," +
			"format('tetra-full-platform-ui-runtime-{0}',github.sha)," +
			"'windows-ui-runtime.json') }}"),
		("TETRA_MACOS_UI_RUNTIME_REPORT: >- ${{ format(" +
			"'reports/full-platform-ui-runtime-targets/{0}-macos-x64/{1}'," +
			"format('tetra-full-platform-ui-runtime-{0}',github.sha)," +
			"'macos-ui-runtime.json') }}"),
		"Build CLI for aggregation gate",
		"bash scripts/dev/bootstrap.sh",
		("bash scripts/release/full_platform/ui-runtime-gate.sh --report-" +
			"dir reports/full-platform-ui-runtime"),
	} {
		if !containsWorkflowFragment(text, want) {
			t.Fatalf("standalone workflow missing full-platform UI runtime detail %q", want)
		}
	}
}

package command

import (
	"strings"
	"testing"
)

func TestValidateTargetHostEvidenceRequestAcceptsExactHandoff(t *testing.T) {
	raw := []byte(("{\n  \"schema\": \"tetra.ui.target-host-evidence-request.v1\"," +
		"\n  \"status\": \"request\",\n  \"production_evidence\": false" +
		",\n  \"repo\": \"BoSuY0/Tetra_Language\",\n  \"branch\": \"cod" +
		"ex/full-platform-ui-runtime\",\n  \"expected_version\": \"v0.4" +
		".0\",\n  \"expected_git_head\": \"abcdef1234567890\",\n  \"war" +
		"ning\": \"This request bundle is not runtime evidence. Only va" +
		"lidator-passing target-host reports from the same Git commit c" +
		"ount.\",\n  \"targets\": [\n    {\n      \"target\": \"windows" +
		"-x64\",\n      \"host_requirement\": \"real Windows x64 host\"" +
		",\n      \"report\": \"windows-ui-runtime.json\",\n      \"com" +
		"mand\": \"git clone https://github.com/BoSuY0/Tetra_Language.g" +
		"it tetra-ui-runtime && cd tetra-ui-runtime && git fetch origin" +
		" codex/full-platform-ui-runtime && git checkout abcdef12345678" +
		"90 && pwsh -File scripts/release/full_platform/windows-ui-runt" +
		"ime-smoke.ps1 -Report windows-ui-runtime.json -ExpectedVersion" +
		" v0.4.0 -ExpectedGitHead abcdef1234567890\"\n    },\n    {\n  " +
		"    \"target\": \"macos-x64\",\n      \"host_requirement\": \"" +
		"real macOS x64 host\",\n      \"report\": \"macos-ui-runtime.j" +
		"son\",\n      \"command\": \"git clone https://github.com/BoSu" +
		"Y0/Tetra_Language.git tetra-ui-runtime && cd tetra-ui-runtime " +
		"&& git fetch origin codex/full-platform-ui-runtime && git chec" +
		"kout abcdef1234567890 && bash scripts/release/full_platform/ta" +
		"rget-host-ui-runtime-smoke.sh --target macos-x64 --report maco" +
		"s-ui-runtime.json --expected-version v0.4.0 --expected-git-hea" +
		"d abcdef1234567890\"\n    }\n  ],\n  \"aggregation\": {\n    " +
		"\"host_requirement\": \"Linux aggregation host with the same G" +
		"it commit checked out\",\n    \"command\": \"TETRA_WINDOWS_UI_" +
		"RUNTIME_REPORT=/path/windows-ui-runtime.json TETRA_MACOS_UI_RU" +
		"NTIME_REPORT=/path/macos-ui-runtime.json bash scripts/release/" +
		"full_platform/ui-runtime-gate.sh --report-dir reports/full-pla" +
		"tform-ui-runtime\"\n  }\n}"))
	opts := requestValidationOptions{
		ExpectedRepo:    "BoSuY0/Tetra_Language",
		ExpectedBranch:  "codex/full-platform-ui-runtime",
		ExpectedVersion: "v0.4.0",
		ExpectedGitHead: "abcdef1234567890",
	}
	if err := validateTargetHostEvidenceRequest(raw, opts); err != nil {
		t.Fatalf("validateTargetHostEvidenceRequest: %v", err)
	}
}

func TestValidateTargetHostEvidenceRequestRejectsRuntimeEvidenceClaims(t *testing.T) {
	raw := []byte(("{\n  \"schema\": \"tetra.ui.target-host-evidence-request.v1\"," +
		"\n  \"status\": \"ready\",\n  \"production_evidence\": true,\n" +
		"  \"repo\": \"BoSuY0/Tetra_Language.git\",\n  \"branch\": \"co" +
		"dex/full-platform-ui-runtime\",\n  \"expected_version\": \"v0." +
		"4.0\",\n  \"expected_git_head\": \"abcdef1234567890\",\n  \"wa" +
		"rning\": \"READY production runtime evidence\",\n  \"targets\"" +
		": [\n    {\n      \"target\": \"windows-x64\",\n      \"host_r" +
		"equirement\": \"real Windows x64 host\",\n      \"report\": \"" +
		"windows-ui-runtime.json\",\n      \"command\": \"git clone htt" +
		"ps://github.com/BoSuY0/Tetra_Language.git.git tetra-ui-runtime" +
		" && git checkout abcdef1234567890\"\n    }\n  ],\n  \"aggregat" +
		"ion\": {\n    \"host_requirement\": \"Linux aggregation host\"" +
		",\n    \"command\": \"echo READY\"\n  }\n}"))
	err := validateTargetHostEvidenceRequest(raw, requestValidationOptions{
		ExpectedRepo:    "BoSuY0/Tetra_Language",
		ExpectedBranch:  "codex/full-platform-ui-runtime",
		ExpectedVersion: "v0.4.0",
		ExpectedGitHead: "abcdef1234567890",
	})
	if err == nil {
		t.Fatalf("expected fake target-host request to fail")
	}
	for _, want := range []string{
		"status",
		"production_evidence",
		"repo",
		".git.git",
		"READY",
		"macos-x64",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q: %v", want, err)
		}
	}
}

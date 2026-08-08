package surfacesecurity

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateReportAcceptsScopedSecuritySandbox(t *testing.T) {
	report := validSecurityReport()
	if err := ValidateReport(mustJSON(t, report)); err != nil {
		t.Fatalf("ValidateReport returned error: %v", err)
	}
}

func TestValidateReportRejectsNetworkAccessWithoutPermission(t *testing.T) {
	report := validSecurityReport()
	report.HostCalls = append(report.HostCalls, HostCall{
		ID:         "host.network.fetch",
		Kind:       "network",
		Permission: "network",
		Operation:  "fetch",
		Allowed:    true,
		Evidence:   "network fetch attempted without declared permission",
	})

	err := ValidateReport(mustJSON(t, report))
	if err == nil {
		t.Fatal("expected network host call without permission to be rejected")
	}
	if !strings.Contains(err.Error(), "network") || !strings.Contains(err.Error(), "permission") {
		t.Fatalf("error = %q, want network permission rejection", err.Error())
	}
}

func TestValidateReportRejectsUnsafeUntrustedAssets(t *testing.T) {
	report := validSecurityReport()
	report.Assets.Items[1].Sanitized = false
	report.Assets.Items[1].Accepted = true

	err := ValidateReport(mustJSON(t, report))
	if err == nil {
		t.Fatal("expected unsafe SVG asset to be rejected")
	}
	if !strings.Contains(err.Error(), "SVG") && !strings.Contains(err.Error(), "asset") {
		t.Fatalf("error = %q, want unsafe SVG/asset rejection", err.Error())
	}
}

func TestValidateReportRejectsUserJSAndRemoteCodeExecution(t *testing.T) {
	report := validSecurityReport()
	report.IPC.UserJSBridge = true
	report.SupplyChain.Dependencies = append(report.SupplyChain.Dependencies, Dependency{
		Name:     "reactive-user-script",
		Kind:     "user-js",
		Allowed:  true,
		Evidence: "script bridge",
	})

	err := ValidateReport(mustJSON(t, report))
	if err == nil {
		t.Fatal("expected user JS bridge/dependency to be rejected")
	}
	if !strings.Contains(err.Error(), "user JS") && !strings.Contains(err.Error(), "user-js") {
		t.Fatalf("error = %q, want user JS rejection", err.Error())
	}
}

func validSecurityReport() Report {
	return Report{
		Schema:         SchemaV1,
		Status:         "pass",
		Level:          LevelSecuritySandboxV1,
		Scope:          "surface-v1-scoped-linux-web-security",
		ReleaseScope:   "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
		Permissions:    securityPermissions(),
		HostCalls:      securityHostCalls(),
		Assets:         securityAssets(),
		IPC:            securityIPC(),
		SupplyChain:    securitySupplyChain(),
		Operations:     securityOperations(),
		NegativeGuards: securityNegativeGuards(),
		NonClaims:      securityNonClaims(),
		Cases:          securityCases(),
	}
}

func securityPermissions() PermissionModel {
	return PermissionModel{
		Policy:   "explicit-deny-by-default",
		Manifest: securityArtifact("surface-permissions.json", 128),
		Declared: []Permission{
			securityPermission(
				"filesystem",
				"app-bundle-readonly",
				true,
				"app-bundle",
				"read-only package root",
			),
			securityPermission("network", "denied", false, "none", "no network host calls"),
			securityPermission(
				"clipboard",
				"host-gated",
				true,
				"user-gesture",
				"host diagnostic required",
			),
			securityPermission("window", "host-gated", true, "surface-window", "target-host trace"),
			securityPermission(
				"open-url",
				"denied",
				false,
				"none",
				"no default external URL launch",
			),
			securityPermission(
				"notifications",
				"denied",
				false,
				"none",
				"no notification permission",
			),
		},
	}
}

func securityArtifact(path string, size int64) ArtifactRef {
	return ArtifactRef{
		Path:   path,
		SHA256: "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Size:   size,
	}
}

func securityPermission(
	name string,
	mode string,
	granted bool,
	scope string,
	evidence string,
) Permission {
	return Permission{
		Name:     name,
		Mode:     mode,
		Granted:  granted,
		Scope:    scope,
		Evidence: evidence,
	}
}

func securityHostCalls() []HostCall {
	return []HostCall{
		securityHostCall(
			"host.fs.bundle.read",
			"filesystem",
			"filesystem",
			"read-app-bundle",
			true,
			"app-bundle-readonly",
		),
		securityHostCall(
			"host.clipboard.write",
			"clipboard",
			"clipboard",
			"write-text",
			true,
			"host-gated user gesture",
		),
		securityHostCall(
			"host.network.fetch.rejected",
			"network",
			"network",
			"fetch",
			false,
			"network denied diagnostic",
		),
	}
}

func securityHostCall(
	id string,
	kind string,
	permission string,
	operation string,
	allowed bool,
	evidence string,
) HostCall {
	return HostCall{
		ID:         id,
		Kind:       kind,
		Permission: permission,
		Operation:  operation,
		Allowed:    allowed,
		Evidence:   evidence,
	}
}

func securityAssets() AssetSandbox {
	return AssetSandbox{
		Policy:            "safe-local-assets-only",
		DecodeBeforeHash:  false,
		NetworkFetch:      false,
		UserScriptAllowed: false,
		Items: []AssetItem{
			securityAsset("font-ui", "font", "local", true, true, true, "font-table-hash-verified-v1", true),
			securityAsset(
				"icon-vector",
				"svg",
				"local",
				true,
				true,
				true,
				"svg-tiny-static-sanitized-v1",
				true,
			),
			securityAsset("remote-logo", "image", "remote", false, false, false, "none", false),
		},
	}
}

func securityAsset(
	id string,
	kind string,
	source string,
	trusted bool,
	hashVerified bool,
	sanitized bool,
	decoder string,
	accepted bool,
) AssetItem {
	return AssetItem{
		ID:           id,
		Kind:         kind,
		Source:       source,
		Trusted:      trusted,
		HashVerified: hashVerified,
		Sanitized:    sanitized,
		Decoder:      decoder,
		Accepted:     accepted,
	}
}

func securityIPC() IPCModel {
	return IPCModel{
		Policy:              "typed-host-abi-only",
		UserJSBridge:        false,
		RawEval:             false,
		RemoteCodeExecution: false,
		Channels: []IPCChannel{
			securityIPCChannel("surface.host.window"),
			securityIPCChannel("surface.host.clipboard"),
		},
	}
}

func securityIPCChannel(name string) IPCChannel {
	return IPCChannel{Name: name, Direction: "host", Typed: true, Authenticated: true}
}

func securitySupplyChain() SupplyChain {
	return SupplyChain{
		CapsuleVerified:       true,
		PackageHashesVerified: true,
		LockfileRequired:      true,
		NoPostinstallScripts:  true,
		Dependencies: []Dependency{
			securityDependency("tetra-surface-app", "tetra-package", true, "sha256 package report"),
			securityDependency("electron", "electron", false, "runtime dependency rejected"),
			securityDependency("react", "react", false, "runtime dependency rejected"),
			securityDependency("user-script", "user-js", false, "user JS rejected"),
		},
	}
}

func securityDependency(name string, kind string, allowed bool, evidence string) Dependency {
	return Dependency{Name: name, Kind: kind, Allowed: allowed, Evidence: evidence}
}

func securityOperations() []Operation {
	return []Operation{
		securityOperation("permissions manifest validated", "permissions"),
		securityOperation("asset sandbox validated", "asset-sandbox"),
		securityOperation("ipc policy validated", "ipc"),
		securityOperation("supply-chain policy validated", "supply-chain"),
	}
}

func securityOperation(name string, kind string) Operation {
	return Operation{Name: name, Kind: kind, Ran: true, Pass: true}
}

func securityNegativeGuards() NegativeGuards {
	return NegativeGuards{
		FilesystemWithoutPermissionRejected: true,
		NetworkWithoutPermissionRejected:    true,
		ClipboardWithoutPermissionRejected:  true,
		UnsafeSVGRejected:                   true,
		UntrustedFontRejected:               true,
		UserJSRejected:                      true,
		RemoteCodeExecutionRejected:         true,
		PackageWithoutHashesRejected:        true,
		IPCUntypedRejected:                  true,
	}
}

func securityNonClaims() []string {
	return []string{
		"No network access by default.",
		"No filesystem access outside the app bundle by default.",
		"No user JavaScript, remote code execution, Electron, React, DOM UI, or browser plugin sandbox.",
		"No arbitrary untrusted SVG/font/image decoder support.",
	}
}

func securityCases() []CaseReport {
	return []CaseReport{
		securityCase("network without permission rejected", "negative"),
		securityCase("filesystem without permission rejected", "negative"),
		securityCase("clipboard without permission rejected", "negative"),
		securityCase("untrusted SVG rejected", "negative"),
		securityCase("user JS rejected", "negative"),
		securityCase("package without hashes rejected", "negative"),
		securityCase("typed IPC only", "positive"),
	}
}

func securityCase(name string, kind string) CaseReport {
	return CaseReport{Name: name, Kind: kind, Ran: true, Pass: true}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

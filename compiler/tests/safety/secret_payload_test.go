package compiler_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
)

func secretProgram(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile("../../../examples/cli/privacy/main.t4")
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

func TestSecretPayloadNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 consent broker")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "__rt"), 0700); err != nil {
		t.Fatal(err)
	}
	broker := buildPrivacyBrokerTestFixture(t, dir)
	path := filepath.Join(dir, "broker.tobj")
	if err := compiler.WriteObject(path, broker); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "main.t4")
	if err := os.WriteFile(src, []byte(secretProgram(t)), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "test")
	options := compiler.BuildOptions{
		Jobs: 1, RuntimeObjectPath: path, ReleaseOptimize: true, MemoryRuntimeV2: true,
	}
	if _, err := compiler.BuildFileWithStatsOpt(src, out, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if data, err := exec.CommandContext(ctx, out).CombinedOutput(); err != nil ||
		!bytes.Equal(data, []byte("approvedgreenOK")) {
		t.Fatalf("native privacy program: %v, output %q", err, data)
	}
	// Check optimized code in the application object, excluding broker and
	// runtime code. Each drop must retain concrete stores, even on early exits.
	object := filepath.Join(dir, "main.tobj")
	if _, err := compiler.BuildFileWithStatsOpt(src, object, "linux-x64", compiler.BuildOptions{
		Emit: compiler.EmitObject, Jobs: 1, ReleaseOptimize: true,
	}); err != nil {
		t.Fatal(err)
	}
	app, err := compiler.ReadObject(object)
	if err != nil {
		t.Fatal(err)
	}
	wipe := []byte{0x59, 0x5f, 0x31, 0xc0, 0xf3, 0xaa}
	if n := bytes.Count(app.Code, wipe); n < 11 {
		t.Fatalf("expected optimized stores for 8 inline slots and 3 byte buffers, got %d", n)
	}
	options.RuntimeObjectPath = filepath.Join(dir, "denied.tobj")
	denial := testConsentIssuer(t, dir, false)
	if err := compiler.WriteObject(options.RuntimeObjectPath, denial); err != nil {
		t.Fatal(err)
	}
	denied := filepath.Join(dir, "denied")
	if _, err := compiler.BuildFileWithStatsOpt(src, denied, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, denied)
	cmd.Dir = dir
	data, err := cmd.Output()
	if err == nil || ctx.Err() != nil || len(data) != 0 || cmd.ProcessState.ExitCode() != 70 {
		t.Fatalf("denied consent must stop before output: %v, %q", err, data)
	}
}

func TestSecretPayloadDenied(t *testing.T) {
	src := secretProgram(t)
	for _, tc := range []struct{ old, new, want string }{
		{"print(declassify(label, token))", "print(label)", "declassify"},
		{"print(declassify(data, token))", "print(data)", "declassify"},
		{"drop(account)", "print(account)", "declassify"},
		{"drop(account)", "let duplicate = account", "declassify"},
		{"token: consent.token) -> Int\nuses alloc, io, mem, privacy\nprivacy\nconsent(token):",
			"token: consume consent.token) -> Int\nuses alloc, io, mem, privacy\nprivacy:",
			"declassify requires the consent(token) parameter"},
		{"let label:", "var label:", "immutable local"},
		{"uses alloc, io, mem, privacy\nprivacy\nconsent",
			"uses alloc, io, mem\nprivacy\nconsent", "privacy"},
		{"print(plain.label)", "print(plain.label)\n    print(label)", "consumed"},
		{"declassify(label, token)", "declassify(label, core.consent_token())", "consent(token)"},
		{"drop(label)", "drop(label)\n    drop(label)", "consumed"},
		{"drop(label)", "drop(label)\n    print(declassify(label, token))", "consumed"},
	} {
		err := checkPrivacyV1File(strings.Replace(src, tc.old, tc.new, 1))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: want %q, got %v", tc.new, tc.want, err)
		}
	}
}

func TestSecretPayloadSinkBoundaries(t *testing.T) {
	for _, sink := range []string{"log", "format_error"} {
		src := strings.Replace(secretProgram(t), "func review",
			"func "+sink+"(s: String) -> void\nuses io:\n    print(s)\n\nfunc review", 1)
		src = strings.Replace(src, "print(declassify(label, token))", sink+"(label)", 1)
		err := checkPrivacyV1File(src)
		if err == nil || !strings.Contains(err.Error(), "declassify") {
			t.Errorf("%s: expected private argument diagnostic, got %v", sink, err)
		}
	}
	for _, sink := range []string{"core.net_send", "core.net_write"} {
		src := strings.Replace(secretProgram(t), "uses alloc, io, mem, privacy",
			"uses alloc, capability, io, mem, privacy", 1)
		src = strings.Replace(src, "print(declassify(data, token))",
			"unsafe:\n        let io_cap: cap.io = core.cap_io()\n"+
				"        let status = "+sink+"(-1, data, 0, 2, io_cap)", 1)
		err := checkPrivacyV1File(src)
		if err == nil || !strings.Contains(err.Error(), "declassify") {
			t.Errorf("%s: expected private argument diagnostic, got %v", sink, err)
		}
	}
}

func TestSecretPayloadCannotEscapeBacking(t *testing.T) {
	err := checkPrivacyV1File(`module main

func leak(token: consent.token) -> String
uses alloc, mem, privacy
privacy
consent(token):
    let s = secret.seal("private")
    let value = declassify(s, token)
    return value

func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "return") {
		t.Fatalf("expected a lifetime error on return, got %v", err)
	}
}

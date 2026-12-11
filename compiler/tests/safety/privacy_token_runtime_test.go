package compiler_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/driver/buildnative"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/buildruntime"
	"tetra_language/compiler/runtime/runtimeabi"
	selfhostrt "tetra_language/runtime/selfhost"
)

func TestLinuxX64PrivacyRuntimeConsumesBrokerGrantOnce(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires Linux x64")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "__rt"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Exercise the real provider boundary without provisioning a production privacy context.
	const probe = `
@export("__tetra_test_consent_gate_main")
func main() -> Int
uses io, link:
    let token = token_current()
    if same_token(token, zero_token()) || same_token(token, TokenWords(a: 21, b: 34, c: 55, d: 89)):
        return 11
    if token_consume(token.a, token.b, token.c, token.d) != 0:
        return 12
    if token_consume(token.a, token.b, token.c, token.d) != TOKEN_UNKNOWN:
        return 13
    if !same_token(token_current(), zero_token()):
        return 14
    return 0
`
	broker := buildPrivacyBrokerTestFixture(t, dir)
	gate := buildPrivacyFixture(
		t, dir, "privacy_token", string(selfhostrt.PrivacyTokenLinuxX64())+probe,
	)
	if err := buildruntime.BindLinuxX64PrivacyTokenGate(broker, gate); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "consent")
	if err := buildnative.LinkLinuxX64Userland(
		out, []*compiler.Object{broker, gate}, "__tetra_test_consent_gate_main", true,
	); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if output, err := exec.CommandContext(ctx, out).CombinedOutput(); err != nil {
		t.Fatalf("native consent probe: %v: %s", err, output)
	}
}

func buildPrivacyBrokerTestFixture(t *testing.T, dir string) *compiler.Object {
	t.Helper()
	return testConsentIssuer(t, dir, true)
}

func testConsentIssuer(t *testing.T, dir string, allowed bool) *compiler.Object {
	t.Helper()
	source := `module __rt.consent_issuer

repr(C) struct Grant:
    a: i32
    b: i32
    c: i32
    d: i32

@export("__tetra_privacy_token_current_v1")
func current() -> Grant:
    return Grant(a: 21, b: 34, c: 55, d: 89)

@export("__tetra_privacy_token_consume_v1")
func consume(a: i32, b: i32, c: i32, d: i32) -> i32:
    if a == 21 && b == 34 && c == 55 && d == 89:
        return 0
    return 0x5201

func main() -> Int:
    return 0
`
	if !allowed {
		source = strings.Replace(source, "        return 0\n", "        return 0x5201\n", 1)
	}
	obj := buildPrivacyFixture(t, dir, "consent_issuer", source)
	for _, binding := range runtimeabi.RequiredPrivacyBrokerRegistryBindingsV1() {
		obj.Symbols = append(obj.Symbols, tobj.Symbol{
			Name: binding.Symbol, Section: tobj.SymbolSectionRDataV1, Offset: uint32(len(obj.RData)),
		})
		obj.RData = append(obj.RData, binding.Digest[:]...)
	}
	if err := buildruntime.ValidatePrivacyBrokerRuntimeObjectV1(obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

func buildPrivacyFixture(t *testing.T, dir, module, source string) *compiler.Object {
	t.Helper()
	src := filepath.Join(dir, "__rt", module+".tetra")
	objPath := filepath.Join(dir, module+".tobj")
	if err := os.WriteFile(src, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if installed := os.Getenv("TETRA_PHASE9_COMPILER"); installed != "" {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, installed,
			"build", "--target", "linux-x64", "--emit", "tobj", "-o", objPath, src)
		command.Dir = dir
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("installed compiler: %v: %s", err, output)
		}
	} else {
		if _, err := compiler.BuildFileWithStatsOpt(src, objPath, "linux-x64", compiler.BuildOptions{
			Jobs: 1, Emit: compiler.EmitObject, ProjectRoot: dir,
		}); err != nil {
			t.Fatal(err)
		}
	}
	obj, err := compiler.ReadObject(objPath)
	if err != nil {
		t.Fatal(err)
	}
	return obj
}

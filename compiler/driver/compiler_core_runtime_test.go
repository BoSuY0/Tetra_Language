package driver

import (
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
)

func TestBuildCoreSerializationSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "data", "core_serialization_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCoreFilesystemSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "platform", "core_filesystem_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCoreNetworkingSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "platform", "core_networking_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCoreNetSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "platform", "core_net_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCoreJSONSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "data", "core_json_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCoreHTTPSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "platform", "core_http_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCorePostgresSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "runtime", "core_postgres_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCorePostgresPreparedSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "runtime", "core_postgres_prepared_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCorePostgresResultSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "runtime", "core_postgres_result_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCoreAsyncSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "actors", "async", "core_async_smoke.tetra"),
	)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("core async smoke output = %q (exit %d), want empty output and exit 42",
			stdout, exitCode)
	}
}

func TestBuildCoreSyncSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "runtime", "core_sync_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCoreTimeSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "platform", "core_time_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildCoreCryptoSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "core", "memory", "core_crypto_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildExtensionSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "smoke", "language", "extension_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestBuildGenericSmoke(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	root := projectRoot(t)
	stdout, exitCode := buildAndRunFile(
		t,
		filepath.Join(root, "examples", "cli", "smoke", "language", "generic_smoke.tetra"),
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: got %d, want 42", exitCode)
	}
}

func TestCoreV015SemanticDiagnostics(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "bool from int",
			src:  "func main() -> Int:\n  let x: Bool = 1\n  return 0\n",
			want: "type mismatch: expected 'bool', got 'i32'",
		},
		{
			name: "int from bool",
			src:  "func main() -> Int:\n  let x: Int = true\n  return x\n",
			want: "type mismatch: expected 'i32', got 'bool'",
		},
		{
			name: "duplicate enum case",
			src:  "enum Color:\n  case red\n  case red\nfunc main() -> Int:\n  return 0\n",
			want: "duplicate enum case 'red'",
		},
		{
			name: "unknown enum case",
			src:  "enum Color:\n  case red\nfunc main() -> Int:\n  let c: Color = Color.blue\n  return 0\n",
			want: "unknown enum case 'blue'",
		},
		{
			name: "compare different enums",
			src: ("enum A:\n  case one\nenum B:\n  case one\nfunc main() -> Int:\n  " +
				"let a: A = A.one\n  let b: B = B.one\n  if a == b:\n    return " +
				"1\n  return 0\n"),
			want: "cannot compare 'A' and 'B'",
		},
		{
			name: "invalid match pattern",
			src: ("enum Color:\n  case red\nfunc main() -> Int:\n  let c: Color = " +
				"Color.red\n  match c:\n  case 1:\n    return 1\n  return 0\n"),
			want: "match pattern type mismatch",
		},
		{
			name: "multiple defaults",
			src: ("func main() -> Int:\n  match 1:\n  case _:\n    return 1\n  " +
				"case _:\n    return 2\n  return 0\n"),
			want: "match default must be last",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := buildOnly(t, tt.src)
			if err == nil {
				t.Fatalf("expected build error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestBuildFlowStructSyntax(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := ("struct Vec2:\n  x: Int\n  y: Int\n\nfunc sum(v: Vec2) -> Int:\n  " +
		"return v.x + v.y\n\nfunc main() -> Int:\n  let v: Vec2 = " +
		"Vec2(x: 40, y: 2)\n  return sum(v)\n")
	_, exitCode := buildAndRun(t, src)
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: %d", exitCode)
	}
}

func TestBuildFlowIslandSyntax(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := ("func main() -> Int\nuses alloc, islands, io, mem:\n  " +
		"island(64) as isl:\n    var msg: []UInt8 = " +
		"core.island_make_u8(isl, 2)\n    msg[0] = 79\n    msg[1] = " +
		"10\n    print(msg)\n  return 0\n")
	_, lowered := checkAndLowerIslandSourceForTest(t, src)
	requireLoweredIslandInstrKinds(
		t,
		lowered,
		ir.IRIslandNew,
		ir.IRIslandMakeSliceU8,
		ir.IRIslandFree,
	)
	stdout, exitCode := buildAndRun(t, src)
	if stdout != "O\n" || exitCode != 0 {
		t.Fatalf("default Island output=%q exit=%d, want O newline and exit 0", stdout, exitCode)
	}
	requireIslandPhysicalBindingDiagnostic(t, src, BuildOptions{
		MemoryRuntimePolicy: MemoryRuntimeLegacy,
	})
}

func TestBuildFlowUnsafeCapMemSyntax(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := ("func main() -> Int\nuses alloc, capability, mem:\n  var out: " +
		"Int = 1\n  unsafe:\n    let mem: cap.mem = core.cap_mem()\n    " +
		"let p: ptr = core.__alloc_bytes_internal(4)\n    let _: Int = " +
		"core.store_i32(p, 42, mem)\n    out = core.load_i32(p, mem)\n " +
		" return out\n")
	_, exitCode := buildAndRun(t, src)
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: %d", exitCode)
	}
}

func TestBuildBudgetedUnsafeCallsPreserveIRStack(t *testing.T) {
	t.Parallel()
	src := `func main() -> Int
uses alloc, budget, capability, mem
budget(16):
    var out: Int = 1
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = core.__alloc_bytes_internal(4)
        let _: Int = core.store_i32(p, 42, mem)
        out = core.load_i32(p, mem)
    return out
`
	if err := buildOnly(t, src); err != nil {
		t.Fatalf("BuildFile: %v", err)
	}
}

func TestBuildBudgetRuntimeGuardAllowsAndFailsDeterministically(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	okSrc := `func tick() -> Int
uses budget
budget(1):
    return 9

func main() -> Int
uses budget
budget(4):
    return tick()
`
	stdout, exitCode := buildAndRun(t, okSrc)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 9 {
		t.Fatalf("exit code = %d, want 9", exitCode)
	}

	failSrc := `func tick() -> Int
uses budget
budget(1):
    return 9

func main() -> Int
uses budget
budget(0):
    return tick()
`
	err := buildOnly(t, failSrc)
	if err == nil {
		t.Fatalf("expected compile-time budget context rejection")
	}
	if !strings.Contains(
		err.Error(),
		"budget context for call to 'tick' requires caller budget at least 1, got 0",
	) {
		t.Fatalf("error = %v", err)
	}
}

func TestBuildBudgetFailureABIReturnAndThrowShapes(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	tests := []struct {
		name     string
		src      string
		wantExit int
	}{
		{
			name: "non throwing multi slot return defaults to zero slots",
			src: `struct Pair:
    x: Int
    y: Int

func one() -> Int:
    return 7

func pair() -> Pair
uses budget
budget(0):
    return Pair(x: one(), y: 8)

func main() -> Int
uses budget
budget(16):
    let p: Pair = pair()
    return p.x + p.y
`,
			wantExit: 0,
		},
		{
			name: "throwing compact result returns thrown default payload",
			src: `enum BudgetTrap:
    case exhausted
    case other

func one() -> Int:
    return 99

func guarded() -> Int throws BudgetTrap
uses budget
budget(0):
    return one()

func main() -> Int
uses budget
budget(16):
    return catch guarded():
    case BudgetTrap.exhausted:
        21
    case BudgetTrap.other:
        22
`,
			wantExit: 21,
		},
		{
			name: "throwing non compact result returns thrown zero payload",
			src: `enum BudgetTrap:
    case exhausted(Int)
    case other(Int)

func one() -> Int:
    return 99

func guarded() -> Int throws BudgetTrap
uses budget
budget(0):
    return one()

func main() -> Int
uses budget
budget(16):
    return catch guarded():
    case BudgetTrap.exhausted(code):
        30 + code
    case BudgetTrap.other(otherCode):
        40 + otherCode
`,
			wantExit: 30,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, exitCode := buildAndRun(t, tt.src)
			if stdout != "" {
				t.Fatalf("stdout mismatch: %q", stdout)
			}
			if exitCode != tt.wantExit {
				t.Fatalf("exit code = %d, want %d", exitCode, tt.wantExit)
			}
		})
	}
}

func TestBuildPrivacyConsentRequiresAuthenticatedBrokerProvider(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `func require_token(token: consent.token) -> Int
uses privacy
privacy
consent(token):
    return 33

func main() -> Int
uses privacy
privacy:
    let token: consent.token = core.consent_token()
    return require_token(token)
`
	err := buildOnly(t, src)
	if err == nil || !strings.Contains(
		err.Error(),
		"privacy broker runtime object is required for consent/token use",
	) {
		t.Fatalf("build error = %v, want authenticated-provider diagnostic", err)
	}
}

func TestBuildPrivacySealUnsealStaticOnlyDeterministicIdentity(t *testing.T) {
	t.Parallel()
	src := `func roundtrip(token: consent.token, value: Int) -> Int
uses privacy
privacy
consent(token):
    let sealed: secret.i32 = core.secret_seal_i32(value, token)
    return core.secret_unseal_i32(sealed, token)

func main() -> Int
uses privacy
privacy:
    let token: consent.token = core.consent_token()
    return roundtrip(token, 17)
`
	_, first := checkedAndLoweredProgram(t, src)
	_, second := checkedAndLoweredProgram(t, src)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("privacy lowering is not deterministic:\nfirst=%#v\nsecond=%#v", first, second)
	}
	want := map[string]struct{}{
		runtimeabi.PrivacyTokenCurrentSymbolV1: {},
		runtimeabi.PrivacyTokenConsumeSymbolV1: {},
	}
	for _, function := range first.Funcs {
		for _, instruction := range function.Instrs {
			if instruction.Kind == ir.IRCall {
				delete(want, instruction.Name)
			}
		}
	}
	if len(want) != 0 {
		t.Fatalf("privacy lowering omitted exact broker symbols: %#v", want)
	}
}

package compiler

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/t4iface"
)

func TestCheckedInterfaceMaterializesInferredBorrowedResultOwnership(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, parameter, result string
		origin, unknown, borrow bool
	}{
		{"default_parameter", "", "", true, false, true},
		{"borrow_parameter", "borrow", "", true, false, true},
		{"consume_parameter", "consume", "", true, false, false},
		{"frame_born", "", "", false, false, false},
		{"unknown_origin", "", "", false, true, false},
		{"proved_owned_result", "", "owned", true, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			parameter := test.parameter
			if parameter != "" {
				parameter += " "
			}
			source := "module lib.resources\n" +
				"pub func frame_resources(builder: " + parameter + "FrameResources) " +
				"-> FrameResources:\n    return builder\n"
			file, err := ParseFile([]byte(source), "resources.tetra")
			if err != nil {
				t.Fatal(err)
			}
			name := "lib.resources.frame_resources"
			sig := semantics.FuncSig{
				Public: true, ParamNames: []string{"builder"},
				ParamTypes: []string{"FrameResources"}, ParamOwnership: []string{test.parameter},
				ParamSlots: 1, ReturnType: "FrameResources", ReturnSlots: 1,
				ReturnOwnership: test.result, ReturnRegionParam: -1,
			}
			if test.unknown {
				sig.ReturnRegionParam = -2
			}
			if test.origin {
				sig.ReturnRegionSummary = semantics.ReturnRegionSummary{"pixels": 0}
			}
			checked := &semantics.CheckedProgram{
				ReleaseABI: releasecontract.ReleaseABIV1,
				Funcs: []semantics.CheckedFunc{{
					Name: name, Module: file.Module, Decl: file.Funcs[0],
				}},
				FuncSigs: map[string]semantics.FuncSig{name: sig},
			}
			raw, err := GenerateInterfaceFromCheckedProgram(file, checked)
			if err != nil {
				t.Fatal(err)
			}
			borrow := bytes.Contains(raw, []byte("-> borrow FrameResources:"))
			if borrow != test.borrow {
				t.Fatalf("interface borrowed result = %t, want %t:\n%s", borrow, test.borrow, raw)
			}
		})
	}
}

func TestT4IGenerationContainsContractBlockAndHashCoversIt(t *testing.T) {
	t.Parallel()
	src := []byte(`module lib.views

pub func view(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()
`)
	out1 := generateCheckedInterfaceForTest(t, src, "lib/views.t4")
	out2 := generateCheckedInterfaceForTest(t, src, "lib/views.t4")
	if !bytes.Equal(out1, out2) {
		t.Fatalf("same checked source generated different .t4i bytes")
	}
	text := string(out1)
	if strings.Count(text, t4iface.ContractBlockBegin) != 1 ||
		strings.Count(text, t4iface.ContractBlockEnd) != 1 {
		t.Fatalf("generated .t4i block count mismatch:\n%s", text)
	}
	if _, err := t4iface.DecodeInterfaceContractBlock(out1); err != nil {
		t.Fatalf("DecodeInterfaceContractBlock generated .t4i: %v\n%s", err, text)
	}
	if _, err := InterfaceFingerprintFromT4I(out1); err != nil {
		t.Fatalf("InterfaceFingerprintFromT4I generated .t4i: %v", err)
	}
	tampered := []byte(
		strings.Replace(
			text,
			t4iface.ContractBlockBegin,
			t4iface.ContractBlockBegin+" ",
			1,
		),
	)
	if _, err := InterfaceFingerprintFromT4I(tampered); err == nil ||
		!strings.Contains(err.Error(), "invalid .t4i hash") {
		t.Fatalf("tampered contract block hash error = %v, want invalid .t4i hash", err)
	}
}

func TestT4IContractChangeChangesInterfaceHash(t *testing.T) {
	t.Parallel()
	srcA := []byte(`module lib.views

pub func choose(a: borrow []u8, b: borrow []u8) -> borrow []u8:
    return a.borrow()
`)
	srcB := []byte(
		strings.Replace(string(srcA), "return a.borrow()", "return b.borrow()", 1),
	)
	hashA := interfaceHashForCheckedSource(t, srcA, "lib/views.t4")
	hashB := interfaceHashForCheckedSource(t, srcB, "lib/views.t4")
	if hashA == hashB {
		t.Fatalf(
			"contract-changing return provenance did not change interface hash: %s",
			hashA,
		)
	}
}

func TestT4ILoaderUsesContractNotSyntheticBodySummary(t *testing.T) {
	t.Parallel()
	src := []byte(`module lib.views

pub func choose(a: borrow []u8, b: borrow []u8) -> borrow []u8:
    return a.borrow()
`)
	iface := generateCheckedInterfaceForTest(t, src, "lib/views.t4")
	tampered := rehashT4IForTest(
		t,
		[]byte(strings.Replace(string(iface), "return a", "return b", 1)),
	)
	checked := checkAppWithInterfaceForTest(t, tampered, []byte(`module app.main
import lib.views as views

func relay(a: borrow []u8, b: borrow []u8) -> borrow []u8:
    return views.choose(a, b)

func main() -> Int:
    return 0
`))
	got := checked.FuncSigs["lib.views.choose"].ReturnRegionParam
	if got != 0 {
		t.Fatalf("loaded ReturnRegionParam = %d, want contract source param 0", got)
	}
}

func TestT4ILoaderRejectsSignatureAndContractTampering(t *testing.T) {
	t.Parallel()
	src := []byte(`module lib.views

pub func view(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()
`)
	iface := generateCheckedInterfaceForTest(t, src, "lib/views.t4")
	signatureTampered := rehashT4IForTest(
		t,
		[]byte(strings.Replace(string(iface), "xs: borrow []u8", "xs: []u8", 1)),
	)
	_, err := checkAppWithInterface(signatureTampered, []byte(`module app.main
import lib.views as views

func main() -> Int:
    return 0
`))
	if err == nil || !strings.Contains(err.Error(), "contract") {
		t.Fatalf("signature tamper error = %v, want contract rejection", err)
	}

	report, err := t4iface.DecodeInterfaceContractBlock(iface)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	report.Functions[0].Contract.Result.Type = "bool"
	block := unsafeContractBlockForTest(t, report)
	contractTampered := rehashT4IForTest(
		t,
		replaceContractBlockForTest(t, iface, block),
	)
	_, err = checkAppWithInterface(contractTampered, []byte(`module app.main
import lib.views as views

func main() -> Int:
    return 0
`))
	if err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("contract tamper error = %v, want digest rejection", err)
	}
}

func TestTOBJSymbolContractDigestMatchesGeneratedT4I(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, filepath.FromSlash("lib/views.t4"))
	outPath := filepath.Join(tmp, "views.tobj")
	src := []byte(`module lib.views

pub func view(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()

pub @export("add_c")
func add(a: Int, b: Int) -> Int:
    return a + b
`)
	if err := os.MkdirAll(filepath.Dir(srcPath), 0o755); err != nil {
		t.Fatalf("mkdir source dir: %v", err)
	}
	if err := os.WriteFile(srcPath, src, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	iface := generateCheckedInterfaceForTest(t, src, srcPath)
	report, err := t4iface.DecodeInterfaceContractBlock(iface)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	digests := map[string]string{}
	for _, fn := range report.Functions {
		digests[fn.Name] = fn.Digest
	}
	if digests["lib.views.view"] == "" || digests["lib.views.add"] == "" {
		t.Fatalf(
			"generated interface missing lib.views.view contract: %#v",
			report.Functions,
		)
	}

	if _, err := BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		BuildOptions{Emit: EmitLibrary},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	obj, err := ReadObject(outPath)
	if err != nil {
		t.Fatalf("ReadObject: %v", err)
	}
	internal := requireObjectSymbolForTest(t, obj, "lib.views.view")
	addInternal := requireObjectSymbolForTest(t, obj, "lib.views.add")
	alias := requireObjectSymbolForTest(t, obj, "add_c")
	if !internal.HasContractDigest {
		t.Fatalf("internal symbol missing contract digest: %#v", internal)
	}
	if got := internal.ContractDigestString(); got != digests["lib.views.view"] {
		t.Fatalf("internal symbol digest = %s, want %s", got, digests["lib.views.view"])
	}
	if got := addInternal.ContractDigestString(); got != digests["lib.views.add"] {
		t.Fatalf(
			"exported internal symbol digest = %s, want %s",
			got,
			digests["lib.views.add"],
		)
	}
	if !alias.HasContractDigest {
		t.Fatalf("alias symbol missing contract digest: %#v", alias)
	}
	if alias.ContractDigest != addInternal.ContractDigest {
		t.Fatalf("alias/internal digest mismatch: alias=%s internal=%s",
			alias.ContractDigestString(),
			addInternal.ContractDigestString(),
		)
	}
}

func TestTOBJSymbolContractDigestBindsPrivacySummary(t *testing.T) {
	t.Parallel()
	type builtPrivacyContract struct {
		contract t4iface.InterfaceFunctionContractV1
		symbol   Symbol
	}
	build := func(label, body string) builtPrivacyContract {
		t.Helper()
		tmp := t.TempDir()
		srcPath := filepath.Join(tmp, filepath.FromSlash("lib/privacy.t4"))
		outPath := filepath.Join(tmp, label+".tobj")
		src := []byte(`module lib.privacy

pub func project(value: Int) -> Int
uses privacy
privacy:
  return ` + body + `
`)
		if err := os.MkdirAll(filepath.Dir(srcPath), 0o755); err != nil {
			t.Fatalf("mkdir source dir: %v", err)
		}
		if err := os.WriteFile(srcPath, src, 0o644); err != nil {
			t.Fatalf("write source: %v", err)
		}
		iface := generateCheckedInterfaceForTest(t, src, srcPath)
		report, err := t4iface.DecodeInterfaceContractBlock(iface)
		if err != nil {
			t.Fatalf("DecodeInterfaceContractBlock: %v", err)
		}
		if len(report.Functions) != 1 {
			t.Fatalf("generated function contracts = %d, want 1", len(report.Functions))
		}
		if _, err := BuildFileWithStatsOpt(
			srcPath,
			outPath,
			"linux-x64",
			BuildOptions{Emit: EmitLibrary},
		); err != nil {
			t.Fatalf("BuildFileWithStatsOpt: %v", err)
		}
		obj, err := ReadObject(outPath)
		if err != nil {
			t.Fatalf("ReadObject: %v", err)
		}
		return builtPrivacyContract{
			contract: report.Functions[0],
			symbol:   requireObjectSymbolForTest(t, obj, "lib.privacy.project"),
		}
	}

	constant := build("constant", "0")
	parameter := build("parameter", "value")
	if constant.contract.Contract.Privacy.Digest ==
		parameter.contract.Contract.Privacy.Digest {
		t.Fatalf(
			"privacy summary digest did not change with parameter flow: %s",
			constant.contract.Contract.Privacy.Digest,
		)
	}
	if constant.contract.Digest == parameter.contract.Digest {
		t.Fatalf(
			"function contract digest did not bind privacy summary: %s",
			constant.contract.Digest,
		)
	}
	for label, built := range map[string]builtPrivacyContract{
		"constant":  constant,
		"parameter": parameter,
	} {
		if !built.symbol.HasContractDigest {
			t.Fatalf("%s TOBJ symbol missing contract digest", label)
		}
		if got := built.symbol.ContractDigestString(); got != built.contract.Digest {
			t.Fatalf(
				"%s TOBJ symbol digest = %s, want generated T4I digest %s",
				label,
				got,
				built.contract.Digest,
			)
		}
	}
}

func TestT4IPrivacySummaryRejectsSecretArgumentBeforeImportedObservableEffect(t *testing.T) {
	t.Parallel()
	iface := generateCheckedInterfaceForTest(t, []byte(`module lib.privacy

var stored: Int = 0

pub func stash(value: Int) -> Int:
  stored = value
  return 0
`), "lib/privacy.t4")
	report, err := t4iface.DecodeInterfaceContractBlock(iface)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 1 ||
		!report.Functions[0].Contract.Privacy.HasObservableEffects ||
		!equalIntSlice(
			report.Functions[0].Contract.Privacy.ObservableEffects.ParameterSources,
			[]int{0},
		) {
		t.Fatalf("serialized stash privacy summary = %#v", report.Functions)
	}

	_, err = checkAppWithInterface(iface, []byte(`module app.main
import lib.privacy as vault

func main() -> Int
uses privacy
privacy:
  let token: consent.token = core.consent_token()
  let sealed: secret.i32 = core.secret_seal_i32(7, token)
  let raw: Int = core.secret_unseal_i32(sealed, token)
  return vault.stash(raw)
`))
	if err == nil || !strings.Contains(
		err.Error(),
		"secret-tainted value cannot reach observable effect through call 'lib.privacy.stash'",
	) {
		t.Fatalf("imported observable effect error = %v", err)
	}
}

func TestT4IUnknownCallbackSummaryRejectsSecretArgumentAcrossInterface(t *testing.T) {
	t.Parallel()
	iface := generateCheckedInterfaceForTest(t, []byte(`module lib.callbacks

pub func dispatch(callback: fn(Int) -> Int, value: Int) -> Int:
  callback(value)
  return 0
`), "lib/callbacks.t4")
	report, err := t4iface.DecodeInterfaceContractBlock(iface)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 1 ||
		!report.Functions[0].Contract.Privacy.UnknownDispatch ||
		!report.Functions[0].Contract.Privacy.HasObservableEffects {
		t.Fatalf("serialized callback privacy summary = %#v", report.Functions)
	}

	_, err = checkAppWithInterface(iface, []byte(`module app.main
import lib.callbacks as callbacks

func identity(value: Int) -> Int:
  return value

func main() -> Int
uses privacy
privacy:
  let token: consent.token = core.consent_token()
  let sealed: secret.i32 = core.secret_seal_i32(7, token)
  let raw: Int = core.secret_unseal_i32(sealed, token)
  return callbacks.dispatch(identity, raw)
`))
	if err == nil || !strings.Contains(
		err.Error(),
		"secret-tainted value cannot be passed through unknown callback target 'lib.callbacks.dispatch'",
	) {
		t.Fatalf("imported unknown callback error = %v", err)
	}
}

func equalIntSlice(left, right []int) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func TestT4ILegacyMissingContractIsAlwaysRejected(t *testing.T) {
	t.Parallel()
	trivial := t4iface.WithHashHeader([]byte(`module lib.math
func add(a: Int, b: Int) -> Int:
    return 0
`))
	_, err := checkAppWithInterface(trivial, []byte(`module app.main
import lib.math as math

func main() -> Int:
    return math.add(40, 2)
	`))
	if err == nil || !strings.Contains(err.Error(), "missing function-contract block") {
		t.Fatalf("old trivial .t4i error = %v, want v3 regeneration rejection", err)
	}

	memorySensitive := t4iface.WithHashHeader([]byte(`module lib.views
func view(xs: borrow []u8) -> borrow []u8:
    return xs
`))
	_, err = checkAppWithInterface(memorySensitive, []byte(`module app.main
import lib.views as views

func main() -> Int:
    return 0
`))
	if err == nil || !strings.Contains(err.Error(), "missing function-contract block") {
		t.Fatalf(
			"old memory-sensitive .t4i error = %v, want missing contract rejection",
			err,
		)
	}
}

func requireObjectSymbolForTest(t *testing.T, obj *Object, name string) Symbol {
	t.Helper()
	if obj == nil {
		t.Fatalf("object is nil")
	}
	for _, sym := range obj.Symbols {
		if sym.Name == name {
			return sym
		}
	}
	t.Fatalf("object missing symbol %q: %#v", name, obj.Symbols)
	return Symbol{}
}

func generateCheckedInterfaceForTest(t *testing.T, src []byte, filename string) []byte {
	t.Helper()
	file, err := ParseFile(src, filename)
	if err != nil {
		t.Fatalf("ParseFile source: %v", err)
	}
	checked, err := CheckWorldOpt(&World{
		EntryModule: file.Module,
		Files:       []*FileAST{file},
		ByModule:    map[string]*FileAST{file.Module: file},
	}, CheckOptions{RequireMain: false})
	if err != nil {
		t.Fatalf("CheckWorld source: %v", err)
	}
	out, err := GenerateInterfaceFromCheckedProgram(file, checked)
	if err != nil {
		t.Fatalf("GenerateInterfaceFromCheckedProgram: %v", err)
	}
	return out
}

func interfaceHashForCheckedSource(t *testing.T, src []byte, filename string) string {
	t.Helper()
	out := generateCheckedInterfaceForTest(t, src, filename)
	hash, err := InterfaceFingerprintFromT4I(out)
	if err != nil {
		t.Fatalf("InterfaceFingerprintFromT4I: %v", err)
	}
	return hash
}

func unsafeContractBlockForTest(
	t *testing.T,
	report t4iface.InterfaceFunctionContractsV1,
) []byte {
	t.Helper()
	payload, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal unsafe contract block: %v", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	var b strings.Builder
	b.WriteString(t4iface.ContractBlockBegin)
	b.WriteByte('\n')
	for len(encoded) > t4iface.ContractBlockLineLength {
		b.WriteString("// ")
		b.WriteString(encoded[:t4iface.ContractBlockLineLength])
		b.WriteByte('\n')
		encoded = encoded[t4iface.ContractBlockLineLength:]
	}
	b.WriteString("// ")
	b.WriteString(encoded)
	b.WriteByte('\n')
	b.WriteString(t4iface.ContractBlockEnd)
	b.WriteByte('\n')
	return []byte(b.String())
}

func checkAppWithInterfaceForTest(
	t *testing.T,
	iface []byte,
	appSrc []byte,
) *CheckedProgram {
	t.Helper()
	checked, err := checkAppWithInterface(iface, appSrc)
	if err != nil {
		t.Fatalf("CheckWorld app/interface: %v\ninterface:\n%s", err, iface)
	}
	return checked
}

func checkAppWithInterface(iface []byte, appSrc []byte) (*CheckedProgram, error) {
	ifaceFile, err := ParseFile(iface, "lib/views.t4i")
	if err != nil {
		return nil, err
	}
	if ifaceFile.Module == "lib.math" {
		ifaceFile.Path = "lib/math.t4i"
	}
	ifaceFile.InterfaceHash, err = InterfaceFingerprintFromT4I(iface)
	if err != nil {
		return nil, err
	}
	app, err := ParseFile(appSrc, "app/main.t4")
	if err != nil {
		return nil, err
	}
	return CheckWorld(&World{
		EntryModule: app.Module,
		Files:       []*FileAST{ifaceFile, app},
		ByModule: map[string]*FileAST{
			ifaceFile.Module: ifaceFile,
			app.Module:       app,
		},
		InterfaceModules: map[string]bool{ifaceFile.Module: true},
		InterfaceHashes:  map[string]string{ifaceFile.Module: ifaceFile.InterfaceHash},
	})
}

func rehashT4IForTest(t *testing.T, raw []byte) []byte {
	t.Helper()
	_, body, ok, err := t4iface.SplitHashHeader(raw)
	if err != nil {
		t.Fatalf("SplitHashHeader: %v", err)
	}
	if !ok {
		t.Fatalf("test fixture missing .t4i hash")
	}
	return t4iface.WithHashHeader(body)
}

func replaceContractBlockForTest(t *testing.T, raw []byte, block []byte) []byte {
	t.Helper()
	text := string(raw)
	begin := strings.Index(text, t4iface.ContractBlockBegin)
	end := strings.Index(text, t4iface.ContractBlockEnd)
	if begin < 0 || end < 0 {
		t.Fatalf("contract block not found")
	}
	end += len(t4iface.ContractBlockEnd)
	return []byte(text[:begin] + string(block) + text[end:])
}

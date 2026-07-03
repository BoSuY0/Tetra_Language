package compiler

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/t4iface"
)

func TestT4IGenerationContainsContractBlockAndHashCoversIt(t *testing.T) {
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
	tampered := []byte(strings.Replace(text, t4iface.ContractBlockBegin, t4iface.ContractBlockBegin+" ", 1))
	if _, err := InterfaceFingerprintFromT4I(tampered); err == nil ||
		!strings.Contains(err.Error(), "invalid .t4i hash") {
		t.Fatalf("tampered contract block hash error = %v, want invalid .t4i hash", err)
	}
}

func TestT4IContractChangeChangesInterfaceHash(t *testing.T) {
	srcA := []byte(`module lib.views

pub func choose(a: borrow []u8, b: borrow []u8) -> borrow []u8:
    return a.borrow()
`)
	srcB := []byte(strings.Replace(string(srcA), "return a.borrow()", "return b.borrow()", 1))
	hashA := interfaceHashForCheckedSource(t, srcA, "lib/views.t4")
	hashB := interfaceHashForCheckedSource(t, srcB, "lib/views.t4")
	if hashA == hashB {
		t.Fatalf("contract-changing return provenance did not change interface hash: %s", hashA)
	}
}

func TestT4ILoaderUsesContractNotSyntheticBodySummary(t *testing.T) {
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
	contractTampered := rehashT4IForTest(t, replaceContractBlockForTest(t, iface, block))
	_, err = checkAppWithInterface(contractTampered, []byte(`module app.main
import lib.views as views

func main() -> Int:
    return 0
`))
	if err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("contract tamper error = %v, want digest rejection", err)
	}
}

func TestT4ILegacyMissingContractPolicy(t *testing.T) {
	trivial := t4iface.WithHashHeader([]byte(`module lib.math
func add(a: Int, b: Int) -> Int:
    return 0
`))
	if _, err := checkAppWithInterface(trivial, []byte(`module app.main
import lib.math as math

func main() -> Int:
    return math.add(40, 2)
`)); err != nil {
		t.Fatalf("old trivial .t4i rejected: %v", err)
	}

	memorySensitive := t4iface.WithHashHeader([]byte(`module lib.views
func view(xs: borrow []u8) -> borrow []u8:
    return xs
`))
	_, err := checkAppWithInterface(memorySensitive, []byte(`module app.main
import lib.views as views

func main() -> Int:
    return 0
`))
	if err == nil || !strings.Contains(err.Error(), "missing function-contract block") {
		t.Fatalf("old memory-sensitive .t4i error = %v, want missing contract rejection", err)
	}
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

func checkAppWithInterfaceForTest(t *testing.T, iface []byte, appSrc []byte) *CheckedProgram {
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

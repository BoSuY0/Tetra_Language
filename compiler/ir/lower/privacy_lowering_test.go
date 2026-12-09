package lower

import (
	"testing"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

func TestLowerPrivacySealUnsealI32DropsOpaqueTokenWithoutArithmeticSentinel(t *testing.T) {
	src := []byte(`
func seal(token: consent.token, value: Int) -> secret.i32
uses privacy
privacy
consent(token):
    return core.secret_seal_i32(value, token)

func unseal(token: consent.token, value: secret.i32) -> Int
uses privacy
privacy
consent(token):
    return core.secret_unseal_i32(value, token)

func main() -> Int:
    return 0
`)
	prog, err := frontend.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	irProg, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}

	seal := findLoweredFuncByName(t, irProg, "seal")
	unseal := findLoweredFuncByName(t, irProg, "unseal")
	for _, fn := range []ir.IRFunc{seal, unseal} {
		if countCall(
			fn.Instrs,
			runtimeabi.PrivacyTokenConsumeSymbolV1,
			runtimeabi.PrivacyConsentTokenSlotsV1,
			1,
		) != 1 {
			t.Fatalf("%s missing exact broker consume call: %#v", fn.Name, fn.Instrs)
		}
		if countInstrKind(fn, ir.IRMulI32) != 0 ||
			countInstrKind(fn, ir.IRAddI32) != 0 {
			t.Fatalf("%s still uses arithmetic token erasure: %#v", fn.Name, fn.Instrs)
		}
		if stores := countInstrKind(fn, ir.IRStoreLocal); stores <
			runtimeabi.PrivacyConsentTokenSlotsV1+1 {
			t.Fatalf("%s token/status store count = %d: %#v", fn.Name, stores, fn.Instrs)
		}
	}
}

func TestLowerConsentTokenUsesBrokerIssueAndConsumeABI(t *testing.T) {
	src := []byte(`
func require_token(token: consent.token) -> Int
uses privacy
privacy
consent(token):
    return 7

func main() -> Int
uses privacy
privacy:
    let token: consent.token = core.consent_token()
    return require_token(token)
`)
	prog, err := frontend.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	irProg, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}

	requireToken := findLoweredFuncByName(t, irProg, "require_token")
	assertExactConsentGuardV1(t, requireToken)

	mainFn := findLoweredFuncByName(t, irProg, "main")
	if countCall(
		mainFn.Instrs,
		runtimeabi.PrivacyTokenCurrentSymbolV1,
		0,
		runtimeabi.PrivacyConsentTokenSlotsV1,
	) != 1 {
		t.Fatalf("main missing exact broker token acquisition call: %#v", mainFn.Instrs)
	}
	for _, instr := range mainFn.Instrs {
		if instr.Kind == ir.IRConstI32 && instr.Imm == -0x43544f4b {
			t.Fatalf("main still embeds the removed consent sentinel: %#v", mainFn.Instrs)
		}
	}
}

func findLoweredFuncByName(t *testing.T, prog *ir.IRProgram, name string) ir.IRFunc {
	t.Helper()
	for _, fn := range prog.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("lowered function %q not found", name)
	return ir.IRFunc{}
}

func countKindPattern(instrs []ir.IRInstr, pattern []ir.IRInstrKind) int {
	if len(pattern) == 0 {
		return 0
	}
	count := 0
	for i := 0; i+len(pattern) <= len(instrs); i++ {
		ok := true
		for j := range pattern {
			if instrs[i+j].Kind != pattern[j] {
				ok = false
				break
			}
		}
		if ok {
			count++
		}
	}
	return count
}

func assertExactConsentGuardV1(t *testing.T, fn ir.IRFunc) {
	t.Helper()
	for i := 0; i+9 < len(fn.Instrs); i++ {
		base := fn.Instrs[i].Local
		loads := true
		for slot := 0; slot < runtimeabi.PrivacyConsentTokenSlotsV1; slot++ {
			instr := fn.Instrs[i+slot]
			if instr.Kind != ir.IRLoadLocal || instr.Local != base+slot {
				loads = false
				break
			}
		}
		call := fn.Instrs[i+4]
		store := fn.Instrs[i+5]
		if loads && call.Kind == ir.IRCall &&
			call.Name == runtimeabi.PrivacyTokenConsumeSymbolV1 &&
			call.ArgSlots == runtimeabi.PrivacyConsentTokenSlotsV1 &&
			call.RetSlots == 1 && store.Kind == ir.IRStoreLocal &&
			fn.Instrs[i+6].Kind == ir.IRLoadLocal &&
			fn.Instrs[i+6].Local == store.Local &&
			fn.Instrs[i+7].Kind == ir.IRConstI32 &&
			fn.Instrs[i+7].Imm == 0 &&
			fn.Instrs[i+8].Kind == ir.IRCmpEqI32 &&
			fn.Instrs[i+9].Kind == ir.IRJmpIfZero {
			return
		}
	}
	t.Fatalf("%s missing exact consent guard; instrs=%#v", fn.Name, fn.Instrs)
}

func containsConstI32(instrs []ir.IRInstr, imm int32) bool {
	for _, instr := range instrs {
		if instr.Kind == ir.IRConstI32 && instr.Imm == imm {
			return true
		}
	}
	return false
}

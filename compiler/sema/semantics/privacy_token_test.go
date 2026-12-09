package semantics

import "testing"

func TestConsentTokenV1IsOpaqueFourSlotAffineAndNonsendable(t *testing.T) {
	types := baseTypes()
	token := types["consent.token"]
	if token == nil {
		t.Fatal("consent.token type missing")
	}
	if token.Kind != TypeOpaque || token.SlotCount != 4 || !token.RuntimeOwned ||
		!token.Opaque || !token.CompilerOwned || !token.Affine ||
		token.UserConstructible || token.UserAssignable || token.ActorSendable {
		t.Fatalf("consent.token contract = %#v", token)
	}

	sigs, err := builtinFuncSigs(types)
	if err != nil {
		t.Fatalf("builtinSignatures: %v", err)
	}
	if got := sigs["core.consent_token"]; got.ParamSlots != 0 || got.ReturnSlots != 4 {
		t.Fatalf("core.consent_token signature = %#v", got)
	}
	for _, name := range []string{"core.secret_seal_i32", "core.secret_unseal_i32"} {
		if got := sigs[name]; got.ParamSlots != 5 {
			t.Fatalf("%s ParamSlots = %d, want 5", name, got.ParamSlots)
		}
	}
}

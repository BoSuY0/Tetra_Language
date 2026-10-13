package linkcore

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
)

func p68CompanionsForTestV2(t *testing.T) (*tobj.Object, *tobj.Object) {
	t.Helper()
	query, err := memrt.BuildLinuxX64ActorBindingQueryObject()
	if err != nil {
		t.Fatal(err)
	}
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	return query, full
}

func TestP68QueryObjectPinMatchesNativeConstructorV2(t *testing.T) {
	query, _ := p68CompanionsForTestV2(t)
	wire, err := tobj.MarshalObject(query)
	if err != nil {
		t.Fatal(err)
	}
	actual := fmt.Sprintf("%x", sha256.Sum256(wire))
	if actual != exactP68QueryObjectSHA256V2 {
		t.Fatalf("query constructor TOBJ SHA-256 = %s, want %s",
			actual, exactP68QueryObjectSHA256V2)
	}
}

func TestP68PermitV2RejectsValidatorCodeSubstitution(t *testing.T) {
	constructed, err := actorprogramrt.BuildValidatorV2(actorprogram.EntryKindActorV1)
	if err != nil {
		t.Fatal(err)
	}
	name := "__tetra_actor_program_validate_v2"
	provider := &tobj.Object{
		Code:    append([]byte(nil), constructed.Code...),
		Symbols: []tobj.Symbol{{Name: name, Section: tobj.SymbolSectionCodeV1}},
	}
	role := provider.Symbols[0]
	if err := validateP68ValidatorTemplateV2(provider, role, constructed.Code); err != nil {
		t.Fatal(err)
	}
	provider.Code[constructed.QueryRel32-2] = 0xb8
	if err := validateP68ValidatorTemplateV2(provider, role, constructed.Code); err == nil {
		t.Fatal("E8 byte inside a forged MOV immediate passed constructor validation")
	}
	provider.Code[constructed.QueryRel32-2] = constructed.Code[constructed.QueryRel32-2]
	provider.Code = append(provider.Code, 0xe8, 0, 0, 0, 0)
	if err := validateP68ValidatorTemplateV2(provider, role, constructed.Code); err == nil {
		t.Fatal("unrelocated extra call in owned trailing Code passed validation")
	}
}

func TestP68PermitV2RequiresExactQueryAndFullMemoryBodies(t *testing.T) {
	query, full := p68CompanionsForTestV2(t)
	if err := validateP68ExactCompanionsV2(query, full); err != nil {
		t.Fatal(err)
	}
	query.Code[0] ^= 1
	if err := validateP68ExactCompanionsV2(query, full); err == nil {
		t.Fatal("changed query Code was accepted")
	}
	query.Code[0] ^= 1
	query.Relocs[0].Addend++
	if err := validateP68ExactCompanionsV2(query, full); err == nil {
		t.Fatal("changed private-root relocation was accepted")
	}
	query.Relocs[0].Addend--
	full.Code[0] ^= 1
	if err := validateP68ExactCompanionsV2(query, full); err == nil {
		t.Fatal("changed full Memory provider was accepted")
	}
}

func p68ProviderRoleFixtureV2(t *testing.T) *tobj.Object {
	t.Helper()
	object := &tobj.Object{Target: "linux-x64", Code: []byte{0xc3, 0xc3, 0xc3, 0xc3, 0xc3, 0xc3}}
	for index, rule := range []struct {
		role    actorprogram.DispatchRoleV3
		name    string
		returns int
	}{
		{actorprogram.DispatchRoleActorTrampolineV3,
			"__tetra_actor_program_entry_trampoline_v2", 1},
		{actorprogram.DispatchRoleTaskTrampolineV3,
			"__tetra_task_program_entry_trampoline_v2", 1},
		{actorprogram.DispatchRoleActorValidatorV3,
			"__tetra_actor_program_validate_v2", 1},
		{actorprogram.DispatchRoleTaskValidatorV3,
			"__tetra_task_program_validate_v2", 1},
		{actorprogram.DispatchRoleFatalV3,
			"__tetra_actor_task_program_dispatch_corrupt_v2", 0},
		{actorprogram.DispatchRoleStartupVerifierV3,
			"__tetra_actor_task_program_startup_verify_v2", 1},
	} {
		abi, err := actorprogram.DispatchRoleCallABIDigestV3(rule.role)
		if err != nil {
			t.Fatal(err)
		}
		object.Symbols = append(object.Symbols, tobj.Symbol{
			Name: rule.name, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(index), HasSignature: true,
			ReturnSlots: rule.returns, HasCallABIDigest: true,
			CallABIDigest: abi,
		})
	}
	return object
}

func TestP68PermitV2RoleMetadataCannotSubstituteAnABI(t *testing.T) {
	provider := p68ProviderRoleFixtureV2(t)
	if err := validateP68ProviderRoleMetadataV2(provider); err != nil {
		t.Fatal(err)
	}
	provider.Symbols[2].CallABIDigest[0] ^= 1
	if err := validateP68ProviderRoleMetadataV2(provider); err == nil {
		t.Fatal("changed validator ABI was accepted")
	}
	provider.Symbols[2].CallABIDigest[0] ^= 1
	provider.Symbols = append(provider.Symbols, provider.Symbols[2])
	if err := validateP68ProviderRoleMetadataV2(provider); err == nil {
		t.Fatal("duplicate role symbol was accepted")
	}
}

func p68PermitStateInputForTestV2(t *testing.T) p68PermitInputV2 {
	t.Helper()
	query, full := p68CompanionsForTestV2(t)
	return p68PermitInputV2{
		image: &Result{
			Text: []byte{0xc3}, Symbols: map[string]int{"entry": 0},
		},
		provider: query, query: query, fullMemory: full,
		actorCaller: query, taskCaller: query, coordinatorCaller: query,
	}
}

// The test constructs the private state directly to isolate linear consumption.
// It does not call prepareP68PermitV2 or create production authority.
func TestP68PermitV2SingleUseErasesState(t *testing.T) {
	input := p68PermitStateInputForTestV2(t)
	digest, err := p68PermitInputDigestV2(input)
	if err != nil {
		t.Fatal(err)
	}
	permit := &p68PermitV2{
		state: p68PermitReadyV2, input: retainP68PermitInputV2(input), digest: digest,
	}
	if err := permit.consumeV2(input); err != nil {
		t.Fatal(err)
	}
	if permit.state != p68PermitUsedV2 || permit.input.image != nil ||
		permit.input.query != nil || permit.digest != ([32]byte{}) {
		t.Fatal("consumed permit retained its image capability")
	}
	if err := permit.consumeV2(input); err == nil {
		t.Fatal("single-use permit was replayed")
	}
}

func TestP68PermitV2MutationBurnsOneUseState(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(p68PermitInputV2)
	}{
		{"query Code", func(input p68PermitInputV2) { input.query.Code[0] ^= 1 }},
		{"final Text", func(input p68PermitInputV2) { input.image.Text[0] ^= 1 }},
		{"final symbol", func(input p68PermitInputV2) { input.image.Symbols["entry"] = 1 }},
		{"import calls", func(input p68PermitInputV2) {
			input.image.ImportCalls = []ImportCallRel32Reloc{{At: 1, Name: "import"}}
		}},
		{"BSS size", func(input p68PermitInputV2) { input.image.BSSSize = 1 }},
		{"entry offset", func(input p68PermitInputV2) { input.image.EntryOffset = 1 }},
		{"contract profile", func(input p68PermitInputV2) {
			input.image.ObjectContractProfile.Schema = "changed"
		}},
		{"private linked state", func(input p68PermitInputV2) {
			input.image.hasPrivateMemrtRoot = true
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := p68PermitStateInputForTestV2(t)
			digest, err := p68PermitInputDigestV2(input)
			if err != nil {
				t.Fatal(err)
			}
			permit := &p68PermitV2{
				state: p68PermitReadyV2, input: retainP68PermitInputV2(input), digest: digest,
			}
			test.mutate(input)
			if err := permit.consumeV2(input); err == nil {
				t.Fatal("changed permit input was accepted")
			}
			if err := permit.consumeV2(input); err == nil {
				t.Fatal("burned permit was replayed")
			}
			if permit.input.image != nil || permit.digest != ([32]byte{}) {
				t.Fatal("failed consume retained image data")
			}
		})
	}
}

func TestP68PermitV2IncompleteProductionClosureAlwaysDenies(t *testing.T) {
	input := p68PermitStateInputForTestV2(t)
	input.provider = p68ProviderRoleFixtureV2(t)
	if permit, err := prepareP68PermitV2(input); err == nil || permit != nil {
		t.Fatal("structural role metadata created a production permit")
	}
}

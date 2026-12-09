package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func sourceEntryDeclarationFixtureV3(t *testing.T, kind EntryKindV1, seed string) ProgramInputV1 {
	t.Helper()
	definition := testEntryDefinitionV1(t, kind, seed)
	input, err := BuildSourceEntryDeclarationV3(definition, definition.EntrySymbol.ContractDigest)
	if err != nil {
		t.Fatal(err)
	}
	return input
}

func TestSourceEntryDeclarationsV3BindActorAndTaskToDispatchAndNote(t *testing.T) {
	inputs := []ProgramInputV1{
		sourceEntryDeclarationFixtureV3(t, EntryKindActorV1, "source-actor"),
		sourceEntryDeclarationFixtureV3(t, EntryKindTaskV1, "source-task"),
	}
	registry, err := GenerateActorTaskProgramRegistryV1(inputs)
	if err != nil {
		t.Fatal(err)
	}
	binding := DispatchBindingV3{
		DispatchSectionAddress: 0x400000, RegistryAddress: 0x20000000,
		ProviderSectionAddress: 0x600000,
	}
	binding.LeafSectionAddress = binding.DispatchSectionAddress +
		uint64(DispatchSectionBytesV2(registry.Header.ActorRowCount, registry.Header.TaskRowCount))
	// These existing fixture bytes prove only the metadata join. They are not
	// source-derived native bodies and never grant source or permit origin.
	leaves, err := BuildLeafDirectoryV2(registry, binding.LeafSectionAddress,
		binding.RegistryAddress, leafCodesForTestV2(registry, binding.LeafSectionAddress,
			binding.RegistryAddress))
	if err != nil {
		t.Fatal(err)
	}
	providers := mustProviderDirectoryForTestV2(t)
	binding.LeafDirectoryBytes, binding.LeafSectionBytes = leaves.Bytes, leaves.Code
	binding.ProviderDirectoryBytes, binding.ProviderSectionBytes = providers.Bytes, providers.Code
	plan, err := BuildDispatchPlanV3(registry, binding)
	if err != nil {
		t.Fatal(err)
	}
	join := TargetNoteJoinV3{
		CallShapeTableDigest:  sha256.Sum256([]byte("fixture-shape-table")),
		CapabilityUnionDigest: sha256.Sum256([]byte("fixture-capability-union")),
		CallShapeRowCount:     2,
	}
	note, err := BuildActorProgramTargetNoteV3(registry, plan, binding, join)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateSourceEntryDeclarationsV3(
		inputs, registry, plan, binding, note, join,
	); err != nil {
		t.Fatal(err)
	}
	for _, input := range inputs {
		rebound, ok := registry.Rebinding(input.CandidateSymbol.Name)
		if !ok {
			t.Fatal("source declaration has no P61 row")
		}
		row := registry.Rows[rebound.EntryID-FirstEntryIDV1]
		leaf, ok := leaves.Row(row.EntryID)
		if !ok || leaf.RowDigest != row.RowDigest ||
			leaf.EntrySymbolDigest != row.EntrySymbolDigest ||
			leaf.LeafCallABIDigest != input.EntrySymbol.CallABIDigest {
			t.Fatal("source symbol, P61 row and v3 leaf ABI differ")
		}
	}
	cases := []struct {
		name   string
		mutate func([]ProgramInputV1, *DispatchPlanV3, *ActorProgramTargetNoteV3)
	}{
		{"logical source", func(in []ProgramInputV1, _ *DispatchPlanV3, _ *ActorProgramTargetNoteV3) {
			in[0].EntrySymbol.ContractDigest[0] ^= 1
		}},
		{"ordinary symbol", func(in []ProgramInputV1, _ *DispatchPlanV3, _ *ActorProgramTargetNoteV3) {
			in[0].EntrySymbol.Name = "app.ordinary.source"
		}},
		{"dispatch Code", func(_ []ProgramInputV1, p *DispatchPlanV3, _ *ActorProgramTargetNoteV3) {
			p.Code[0] ^= 1
		}},
		{"target note", func(_ []ProgramInputV1, _ *DispatchPlanV3, n *ActorProgramTargetNoteV3) {
			n.raw[144] ^= 1
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			badInputs := []ProgramInputV1{cloneProgramInputV1(inputs[0]), cloneProgramInputV1(inputs[1])}
			badPlan, badNote := plan.Clone(), note
			tc.mutate(badInputs, &badPlan, &badNote)
			if err := ValidateSourceEntryDeclarationsV3(
				badInputs, registry, badPlan, binding, badNote, join,
			); err == nil {
				t.Fatal("substituted source join accepted")
			}
		})
	}
	if !bytes.Equal(plan.Code, bindingCodeForSourceTestV3(t, registry, binding)) {
		t.Fatal("mutation escaped the plan clone")
	}
}

func bindingCodeForSourceTestV3(
	t *testing.T, registry RegistryV1, binding DispatchBindingV3,
) []byte {
	t.Helper()
	plan, err := BuildDispatchPlanV3(registry, binding)
	if err != nil {
		t.Fatal(err)
	}
	return plan.Code
}

func TestSourceEntryDeclarationV3RefusesSubstitutedLogicalIdentity(t *testing.T) {
	for _, kind := range []EntryKindV1{EntryKindActorV1, EntryKindTaskV1} {
		definition := testEntryDefinitionV1(t, kind, "source-identity")
		logical := definition.EntrySymbol.ContractDigest
		logical[0] ^= 1
		if _, err := BuildSourceEntryDeclarationV3(definition, logical); err == nil {
			t.Fatal("substituted source identity accepted")
		}
	}
}

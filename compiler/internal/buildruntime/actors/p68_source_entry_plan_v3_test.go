package actors

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/semantics"
)

func sourceEntryPlanFixtureV3(
	t *testing.T, name string, kind actorprogram.EntryKindV1, memory bool,
) (*semantics.CheckedProgram, actorprogram.EntryDefinitionV1) {
	t.Helper()
	sig := semantics.FuncSig{
		ReturnType: "Int", ReturnSlots: 1, ReturnRegionParam: -1, ReturnResourceParam: -1,
	}
	if memory {
		sig.Effects = []string{"mem"}
	}
	checked := &semantics.CheckedProgram{
		Funcs: []semantics.CheckedFunc{{
			Name: name, ExplicitMemoryRuntimeV2: true,
			ReturnType: sig.ReturnType, ReturnSlots: sig.ReturnSlots, Effects: sig.Effects,
		}},
		FuncSigs: map[string]semantics.FuncSig{name: sig},
	}
	logicalText, err := semantics.FunctionContractDigest(name, sig)
	if err != nil {
		t.Fatal(err)
	}
	logicalBytes, err := hex.DecodeString(strings.TrimPrefix(logicalText, "sha256:"))
	if err != nil {
		t.Fatal(err)
	}
	var logical actorprogram.DigestV1
	copy(logical[:], logicalBytes)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementActorEntryABIV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	authority, err := actorprogram.CurrentAuthorityV1()
	if err != nil {
		t.Fatal(err)
	}
	shape := make([]byte, actorprogram.CallShapeRowBytesV1)
	binary.LittleEndian.PutUint16(shape, 1)
	binary.LittleEndian.PutUint16(shape[2:], actorprogram.CallShapeRowBytesV1)
	operation := uint16(actorprogram.SpawnOperationActorV1)
	flags := uint32(actorprogram.CallShapeFlagsActorSpawnV1)
	if kind == actorprogram.EntryKindTaskV1 {
		operation, flags = actorprogram.SpawnOperationTaskV1, actorprogram.CallShapeFlagsTaskSpawnV1
	}
	binary.LittleEndian.PutUint16(shape[4:], operation)
	binary.LittleEndian.PutUint16(shape[6:], uint16(kind))
	binary.LittleEndian.PutUint32(shape[8:], 8)
	binary.LittleEndian.PutUint32(shape[16:], 48)
	shape[22] = 16
	binary.LittleEndian.PutUint32(shape[24:], flags)
	copy(shape[32:], logical[:])
	for offset, text := range map[int]string{
		64: "fixture-input-layout", 128: "fixture-result-layout",
	} {
		digest := sha256.Sum256([]byte(text))
		copy(shape[offset:], digest[:])
	}
	copy(shape[192:], authority.ActorEntryABIDigest[:])
	row := append([]byte(actorprogram.CallShapeDigestDomainV1), shape[:224]...)
	digest := sha256.Sum256(row)
	copy(shape[224:], digest[:])
	definition := actorprogram.EntryDefinitionV1{
		Target: "linux-x64", Kind: kind,
		EntrySymbol: tobj.Symbol{
			Name: name, HasContractDigest: true, ContractDigest: logical,
		},
		StateOrPayloadDescriptorDigest: sha256.Sum256([]byte("fixture-primary")),
		MessageOrErrorDescriptorDigest: sha256.Sum256([]byte("fixture-secondary")),
		CallShapeBytes:                 shape, ObjectRequirements: profile,
	}
	if kind == actorprogram.EntryKindActorV1 {
		definition.ActorSendableRegistryDigest = sha256.Sum256([]byte("fixture-sendable"))
	} else {
		definition.TaskResultDescriptorDigest = sha256.Sum256([]byte("fixture-result"))
		definition.TaskResultTransferPlanDigest = sha256.Sum256([]byte("fixture-transfer"))
	}
	return checked, definition
}

func TestSourceEntryPlanV3DerivesNamedActorAndTaskMemoryABI(t *testing.T) {
	kinds := []actorprogram.EntryKindV1{actorprogram.EntryKindActorV1, actorprogram.EntryKindTaskV1}
	for _, kind := range kinds {
		for _, memory := range []bool{false, true} {
			t.Run(fmt.Sprintf("kind%d_memory%v", kind, memory), func(t *testing.T) {
				name := fmt.Sprintf("app.entry%d", kind)
				checked, definition := sourceEntryPlanFixtureV3(t, name, kind, memory)
				plan, err := BuildSourceEntryPlanV3(name, definition, checked)
				if err != nil {
					t.Fatal(err)
				}
				if plan.RequiresMemoryDomain != memory ||
					(plan.OrdinaryCallABIDigest != "") != memory ||
					plan.Input.EntrySymbol.Name == name || plan.Input.EntrySymbol.ParamSlots != 0 {
					t.Fatalf("source/leaf Memory plan differs: %+v", plan)
				}
				if err := actorprogram.ValidateActorTaskProgramInputV1(plan.Input); err != nil {
					t.Fatal(err)
				}
				if memory {
					if _, _, err := actorDispatchEntryCallV3(name, "main", checked); err == nil ||
						!strings.Contains(err.Error(), "process-root substitution is forbidden") {
						t.Fatalf("legacy Memory entry refusal changed: %v", err)
					}
				}
			})
		}
	}
}

func TestSourceEntryPlanV3RefusesAutoLaneAndSourceSubstitution(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*semantics.CheckedProgram, *actorprogram.EntryDefinitionV1)
	}{
		{"default and auto", func(c *semantics.CheckedProgram, _ *actorprogram.EntryDefinitionV1) {
			c.Funcs[0].ExplicitMemoryRuntimeV2 = false
			c.Funcs[0].CanonicalAggregateReleaseV1 = true
		}},
		{"changed source", func(_ *semantics.CheckedProgram, d *actorprogram.EntryDefinitionV1) {
			d.EntrySymbol.Name = "app.other"
		}},
		{"changed logical digest", func(_ *semantics.CheckedProgram, d *actorprogram.EntryDefinitionV1) {
			d.EntrySymbol.ContractDigest[0] ^= 1
		}},
		{"changed signature", func(c *semantics.CheckedProgram, _ *actorprogram.EntryDefinitionV1) {
			c.Funcs[0].ReturnSlots++
		}},
		{"duplicate source", func(c *semantics.CheckedProgram, _ *actorprogram.EntryDefinitionV1) {
			c.Funcs = append(c.Funcs, c.Funcs[0])
		}},
		{"async source", func(c *semantics.CheckedProgram, _ *actorprogram.EntryDefinitionV1) {
			sig := c.FuncSigs["app.entry"]
			sig.Async = true
			c.FuncSigs["app.entry"] = sig
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checked, definition := sourceEntryPlanFixtureV3(
				t, "app.entry", actorprogram.EntryKindActorV1, true,
			)
			tc.mutate(checked, &definition)
			if _, err := BuildSourceEntryPlanV3("app.entry", definition, checked); err == nil {
				t.Fatal("substituted or unselected source plan accepted")
			}
		})
	}
}

package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const currentEmptyRegistryDigestV1 = "f307d499ee8d833188543eb6c3bb21a6" +
	"f8c6a0dcf09b94bbecd64635374e51d2"

func TestActorTaskProgramRegistryCanonicalImagesV1(t *testing.T) {
	tests := []struct {
		name       string
		kinds      []EntryKindV1
		actorCount uint32
		taskCount  uint32
	}{
		{name: "empty"},
		{name: "actor", kinds: []EntryKindV1{EntryKindActorV1}, actorCount: 1},
		{name: "task", kinds: []EntryKindV1{EntryKindTaskV1}, taskCount: 1},
		{
			name: "mixed",
			kinds: []EntryKindV1{
				EntryKindTaskV1,
				EntryKindActorV1,
				EntryKindTaskV1,
			},
			actorCount: 1,
			taskCount:  2,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			inputs := make([]ProgramInputV1, len(test.kinds))
			for index, kind := range test.kinds {
				inputs[index] = mustProgramInputV1(
					t,
					testEntryDefinitionV1(t, kind, test.name+string(rune('a'+index))),
				)
			}
			registry, err := GenerateActorTaskProgramRegistryV1(inputs)
			if err != nil {
				t.Fatalf("GenerateActorTaskProgramRegistryV1: %v", err)
			}
			if len(registry.Bytes()) != HeaderBytesV1+len(inputs)*RowBytesV1 {
				t.Fatalf("registry extent = %d", len(registry.Bytes()))
			}
			if registry.Header.RowCount != uint32(len(inputs)) ||
				registry.Header.ActorRowCount != test.actorCount ||
				registry.Header.TaskRowCount != test.taskCount {
				t.Fatalf("header counts = %+v", registry.Header)
			}
			assertRegistryImageIndependentV1(t, registry.Bytes())
			parsed, err := ParseActorTaskProgramRegistryV1(registry.Bytes())
			if err != nil {
				t.Fatalf("ParseActorTaskProgramRegistryV1: %v", err)
			}
			if !bytes.Equal(parsed.Bytes(), registry.Bytes()) {
				t.Fatal("parsed bytes differ")
			}
			for index, row := range parsed.Rows {
				if row.EntryID != FirstEntryIDV1+uint32(index) {
					t.Fatalf("row %d ID = %#x", index, row.EntryID)
				}
				if index != 0 && bytes.Compare(
					parsed.Rows[index-1].ProgramKeyDigest[:],
					row.ProgramKeyDigest[:],
				) >= 0 {
					t.Fatalf("program keys not strictly increasing at %d", index)
				}
			}
			if err := ValidateActorTaskProgramTargetNoteInputV1(
				registry.TargetNote,
				registry.Bytes(),
				registry.ObjectRequirements,
			); err != nil {
				t.Fatalf("ValidateActorTaskProgramTargetNoteInputV1: %v", err)
			}
		})
	}
	empty, err := GenerateActorTaskProgramRegistryV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(empty.Header.RegistryDigest[:]); got != currentEmptyRegistryDigestV1 {
		t.Fatalf("empty registry digest = %s", got)
	}
}

func TestActorTaskProgramInputAndRegistryIgnoreSourceOrderV1(t *testing.T) {
	actor := mustProgramInputV1(
		t,
		testEntryDefinitionV1(t, EntryKindActorV1, "actor"),
	)
	task := mustProgramInputV1(
		t,
		testEntryDefinitionV1(t, EntryKindTaskV1, "task"),
	)
	first, err := GenerateActorTaskProgramRegistryV1(
		[]ProgramInputV1{actor, task, actor},
	)
	if err != nil {
		t.Fatal(err)
	}
	second, err := GenerateActorTaskProgramRegistryV1(
		[]ProgramInputV1{task, actor},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("source reorder or byte-identical duplicate changed the image")
	}
	if len(first.Rows) != 2 || len(first.Rebindings) != 2 {
		t.Fatalf("deduplicated rows/rebindings = %d/%d", len(first.Rows), len(first.Rebindings))
	}
	for _, input := range []ProgramInputV1{actor, task} {
		binding, ok := first.Rebinding(input.CandidateSymbol.Name)
		if !ok || binding.EntryID < FirstEntryIDV1 ||
			binding.OffsetBytes < HeaderBytesV1 {
			t.Fatalf("missing final rebinding for %q", input.CandidateSymbol.Name)
		}
	}
}

func TestActorTaskProgramRegistryExactRowLimitV1(t *testing.T) {
	profile := testObjectRequirementsV1(t, tobj.ObjectRequirementActorEntryABIV1)
	inputs := make([]ProgramInputV1, MaxRowsV1+1)
	for index := range inputs {
		definition := testEntryDefinitionV1(
			t,
			EntryKindActorV1,
			"max-"+fixedDecimalV1(index),
		)
		definition.ObjectRequirements = profile
		inputs[index] = mustProgramInputV1(t, definition)
	}
	maximum, err := GenerateActorTaskProgramRegistryV1(inputs[:MaxRowsV1])
	if err != nil {
		t.Fatalf("4,096 rows: %v", err)
	}
	if len(maximum.Bytes()) != MaxRegistryExtentBytesV1 {
		t.Fatalf("maximum extent = %d", len(maximum.Bytes()))
	}
	if _, err := GenerateActorTaskProgramRegistryV1(inputs); err == nil ||
		!strings.Contains(err.Error(), "4,096") {
		t.Fatalf("4,097 rows error = %v", err)
	}
}

func TestActorTaskProgramInputRejectsMalformedBoundariesV1(t *testing.T) {
	good := mustProgramInputV1(
		t,
		testEntryDefinitionV1(t, EntryKindActorV1, "boundary"),
	)
	tests := []struct {
		name   string
		mutate func(*ProgramInputV1)
	}{
		{"source-defined", func(input *ProgramInputV1) { input.Origin = SymbolOriginSourceV1 }},
		{"wrong section", func(input *ProgramInputV1) {
			input.CandidateSymbol.Section = tobj.SymbolSectionCodeV1
		}},
		{"wrong alignment", func(input *ProgramInputV1) { input.AlignmentBytes = 32 }},
		{"short row", func(input *ProgramInputV1) { input.RowBytes = input.RowBytes[:447] }},
		{"name prefix", func(input *ProgramInputV1) {
			input.CandidateSymbol.Name = "user." + input.CandidateSymbol.Name
		}},
		{"name uppercase key", func(input *ProgramInputV1) {
			input.CandidateSymbol.Name = strings.ToUpper(input.CandidateSymbol.Name)
		}},
		{"name key mismatch", func(input *ProgramInputV1) {
			name := input.CandidateSymbol.Name
			input.CandidateSymbol.Name = name[:len(name)-1] + "0"
		}},
		{"provisional ID", func(input *ProgramInputV1) {
			binary.LittleEndian.PutUint32(input.RowBytes[0:4], FirstEntryIDV1)
		}},
		{"provisional row digest", func(input *ProgramInputV1) { input.RowBytes[416] = 1 }},
		{"row version", func(input *ProgramInputV1) { input.RowBytes[4] = 2 }},
		{"row extent", func(input *ProgramInputV1) { input.RowBytes[8] = 0 }},
		{"reserved", func(input *ProgramInputV1) { input.RowBytes[14] = 1 }},
		{"flags", func(input *ProgramInputV1) { input.RowBytes[24] = 1 }},
		{"key", func(input *ProgramInputV1) { input.RowBytes[384] ^= 1 }},
		{"shape extent", func(input *ProgramInputV1) {
			input.CallShapeBytes = input.CallShapeBytes[:255]
		}},
		{"shape digest", func(input *ProgramInputV1) { input.CallShapeBytes[224] ^= 1 }},
		{"entry name", func(input *ProgramInputV1) { input.EntrySymbol.Name = "" }},
		{"entry section", func(input *ProgramInputV1) {
			input.EntrySymbol.Section = tobj.SymbolSectionRDataV1
		}},
		{"entry signature", func(input *ProgramInputV1) { input.EntrySymbol.ParamSlots = 1 }},
		{"entry contract marker", func(input *ProgramInputV1) {
			input.EntrySymbol.HasContractDigest = false
		}},
		{"entry call ABI marker", func(input *ProgramInputV1) {
			input.EntrySymbol.HasCallABIDigest = false
		}},
		{"entry logical ABI", func(input *ProgramInputV1) { input.EntrySymbol.ContractDigest[0] ^= 1 }},
		{"entry call ABI", func(input *ProgramInputV1) { input.EntrySymbol.CallABIDigest[0] ^= 1 }},
		{"candidate signature", func(input *ProgramInputV1) {
			input.CandidateSymbol.HasSignature = true
		}},
		{"candidate contract", func(input *ProgramInputV1) {
			input.CandidateSymbol.ContractDigest[0] ^= 1
		}},
		{"candidate call ABI", func(input *ProgramInputV1) {
			input.CandidateSymbol.HasCallABIDigest = true
		}},
		{"object requirement", func(input *ProgramInputV1) {
			input.ObjectRequirements = testObjectRequirementsV1(t, 0)
		}},
		{"object row", func(input *ProgramInputV1) {
			input.ObjectRequirements.Rows[0].Digest[0] ^= 1
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := cloneProgramInputForTestV1(good)
			test.mutate(&input)
			if err := ValidateActorTaskProgramInputV1(input); err == nil {
				t.Fatal("malformed input accepted")
			}
		})
	}
}

func TestActorTaskProgramDefinitionRejectsStaleAndKindSubstitutionV1(t *testing.T) {
	actor := testEntryDefinitionV1(t, EntryKindActorV1, "actor-invalid")
	task := testEntryDefinitionV1(t, EntryKindTaskV1, "task-invalid")
	tests := []struct {
		name       string
		definition EntryDefinitionV1
		mutate     func(*EntryDefinitionV1)
	}{
		{"target", actor, func(value *EntryDefinitionV1) { value.Target = "windows-x64" }},
		{"kind", actor, func(value *EntryDefinitionV1) { value.Kind = 3 }},
		{"zero state", actor, func(value *EntryDefinitionV1) {
			value.StateOrPayloadDescriptorDigest = DigestV1{}
		}},
		{"actor task result", actor, func(value *EntryDefinitionV1) {
			value.TaskResultDescriptorDigest = testDigestV1("forbidden")
		}},
		{"zero sendable", actor, func(value *EntryDefinitionV1) {
			value.ActorSendableRegistryDigest = DigestV1{}
		}},
		{"zero task result", task, func(value *EntryDefinitionV1) {
			value.TaskResultDescriptorDigest = DigestV1{}
		}},
		{"task sendable", task, func(value *EntryDefinitionV1) {
			value.ActorSendableRegistryDigest = testDigestV1("forbidden")
		}},
		{"shape operation", actor, func(value *EntryDefinitionV1) {
			binary.LittleEndian.PutUint16(value.CallShapeBytes[4:6], SpawnOperationTaskV1)
			resealCallShapeForTestV1(value.CallShapeBytes)
		}},
		{"shape kind", actor, func(value *EntryDefinitionV1) {
			binary.LittleEndian.PutUint16(value.CallShapeBytes[6:8], uint16(EntryKindTaskV1))
			resealCallShapeForTestV1(value.CallShapeBytes)
		}},
		{"shape flags", actor, func(value *EntryDefinitionV1) {
			binary.LittleEndian.PutUint32(value.CallShapeBytes[24:28], CallShapeFlagsTaskSpawnV1)
			resealCallShapeForTestV1(value.CallShapeBytes)
		}},
		{"shape entry ABI", actor, func(value *EntryDefinitionV1) {
			value.CallShapeBytes[192] ^= 1
			resealCallShapeForTestV1(value.CallShapeBytes)
		}},
		{"shape logical ABI", actor, func(value *EntryDefinitionV1) {
			value.CallShapeBytes[32] ^= 1
			resealCallShapeForTestV1(value.CallShapeBytes)
		}},
		{"shape unaligned value", actor, func(value *EntryDefinitionV1) {
			binary.LittleEndian.PutUint32(value.CallShapeBytes[8:12], 7)
			resealCallShapeForTestV1(value.CallShapeBytes)
		}},
		{"shape token count", actor, func(value *EntryDefinitionV1) {
			binary.LittleEndian.PutUint16(value.CallShapeBytes[12:14], MaxOwnerTokenCountV1+1)
			value.CallShapeBytes[96] = 1
			resealCallShapeForTestV1(value.CallShapeBytes)
		}},
		{"shape token digest absent", actor, func(value *EntryDefinitionV1) {
			value.CallShapeBytes[96] = 1
			resealCallShapeForTestV1(value.CallShapeBytes)
		}},
		{"shape result alignment", actor, func(value *EntryDefinitionV1) {
			value.CallShapeBytes[22] = 3
			resealCallShapeForTestV1(value.CallShapeBytes)
		}},
		{"entry symbol NUL", actor, func(value *EntryDefinitionV1) {
			value.EntrySymbol.Name = "app\x00entry"
		}},
		{"entry symbol too long", actor, func(value *EntryDefinitionV1) {
			value.EntrySymbol.Name = strings.Repeat("x", 65_536)
		}},
		{"stale profile target", actor, func(value *EntryDefinitionV1) {
			value.ObjectRequirements.Target = "linux-arm64"
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := cloneEntryDefinitionForTestV1(test.definition)
			test.mutate(&value)
			if _, err := BuildActorTaskProgramInputV1(value); err == nil {
				t.Fatal("invalid definition accepted")
			}
		})
	}
}

func TestActorTaskProgramCallShapeAcceptsExactBoundariesV1(t *testing.T) {
	maximum := testEntryDefinitionV1(t, EntryKindActorV1, "shape-maximum")
	binary.LittleEndian.PutUint32(maximum.CallShapeBytes[8:12], MaxInputValueBytesV1)
	binary.LittleEndian.PutUint16(maximum.CallShapeBytes[12:14], MaxOwnerTokenCountV1)
	binary.LittleEndian.PutUint32(maximum.CallShapeBytes[16:20], MaxResultValueBytesV1)
	binary.LittleEndian.PutUint16(maximum.CallShapeBytes[20:22], MaxOwnerTokenCountV1)
	inputOwners := testDigestV1("maximum input owners")
	resultOwners := testDigestV1("maximum result owners")
	copy(maximum.CallShapeBytes[96:128], inputOwners[:])
	copy(maximum.CallShapeBytes[160:192], resultOwners[:])
	resealCallShapeForTestV1(maximum.CallShapeBytes)
	if _, err := BuildActorTaskProgramInputV1(maximum); err != nil {
		t.Fatalf("exact maximum call shape: %v", err)
	}

	zeroSized := testEntryDefinitionV1(t, EntryKindTaskV1, "shape-zero")
	binary.LittleEndian.PutUint32(zeroSized.CallShapeBytes[8:12], 0)
	resealCallShapeForTestV1(zeroSized.CallShapeBytes)
	if _, err := BuildActorTaskProgramInputV1(zeroSized); err != nil {
		t.Fatalf("present zero-sized input: %v", err)
	}
}

func TestActorTaskProgramRegistryRejectsFinalImageMutationsV1(t *testing.T) {
	input := mustProgramInputV1(
		t,
		testEntryDefinitionV1(t, EntryKindActorV1, "final"),
	)
	registry, err := GenerateActorTaskProgramRegistryV1([]ProgramInputV1{input})
	if err != nil {
		t.Fatal(err)
	}
	good := registry.Bytes()
	tests := []struct {
		name   string
		mutate func([]byte)
		reseal bool
	}{
		{"magic", func(raw []byte) { raw[0] ^= 1 }, true},
		{"version", func(raw []byte) { raw[8] = 2 }, true},
		{"header bytes", func(raw []byte) { raw[12] = 64 }, true},
		{"row bytes", func(raw []byte) { raw[16] = 0 }, true},
		{"row count", func(raw []byte) { raw[20] = 2 }, true},
		{"actor count", func(raw []byte) { raw[24] = 0 }, true},
		{"task count", func(raw []byte) { raw[28] = 1 }, true},
		{"target", func(raw []byte) { raw[32] = 2 }, true},
		{"header flags", func(raw []byte) { raw[36] = 1 }, true},
		{"rows extent", func(raw []byte) { raw[40] = 0 }, true},
		{"registry digest", func(raw []byte) { raw[48] ^= 1 }, false},
		{"entry ABI", func(raw []byte) { raw[80] ^= 1 }, true},
		{"header reserved", func(raw []byte) { raw[112] = 1 }, true},
		{"sparse ID", func(raw []byte) {
			binary.LittleEndian.PutUint32(raw[128:132], FirstEntryIDV1+1)
			resealFinalRowsForTestV1(raw, false)
		}, false},
		{"row version", func(raw []byte) { raw[132] = 2 }, true},
		{"row kind", func(raw []byte) { raw[134] = byte(EntryKindTaskV1) }, true},
		{"row extent", func(raw []byte) { raw[136] = 0 }, true},
		{"row operation", func(raw []byte) { raw[140] = byte(SpawnOperationTaskV1) }, true},
		{"row reserved", func(raw []byte) { raw[142] = 1 }, true},
		{"row mask", func(raw []byte) { raw[144] = 0 }, true},
		{"row section", func(raw []byte) { raw[148] = 2 }, true},
		{"row flags", func(raw []byte) { raw[152] = 1 }, true},
		{"row required digest", func(raw []byte) { zeroBytesForTestV1(raw[160:192]) }, true},
		{"row forbidden digest", func(raw []byte) { raw[288] = 1 }, true},
		{"row stale entry ABI", func(raw []byte) { raw[416] ^= 1 }, true},
		{"row stale source API", func(raw []byte) { raw[448] ^= 1 }, true},
		{"row stale Memory", func(raw []byte) { raw[480] ^= 1 }, true},
		{"program key", func(raw []byte) {
			raw[512] ^= 1
			resealFinalRowsForTestV1(raw, false)
		}, false},
		{"row digest", func(raw []byte) {
			raw[544] ^= 1
			resealRegistryForTestV1(raw)
		}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			raw := append([]byte(nil), good...)
			test.mutate(raw)
			if test.reseal {
				resealFinalRowsForTestV1(raw, true)
			}
			if _, err := ParseActorTaskProgramRegistryV1(raw); err == nil {
				t.Fatal("mutated final image accepted")
			}
		})
	}
	for _, raw := range [][]byte{good[:127], append(append([]byte(nil), good...), 0)} {
		if _, err := ParseActorTaskProgramRegistryV1(raw); err == nil {
			t.Fatalf("invalid extent %d accepted", len(raw))
		}
	}
}

func TestActorTaskProgramRegistryRejectsDigestCollisionsV1(t *testing.T) {
	constant := testDigestV1("forced collision")
	actorDefinition := testEntryDefinitionV1(t, EntryKindActorV1, "collision-a")
	taskDefinition := testEntryDefinitionV1(t, EntryKindTaskV1, "collision-b")

	t.Run("program key", func(t *testing.T) {
		digests := defaultDigestFunctionsV1()
		digests.programKey = func([]byte) DigestV1 { return constant }
		actor := mustProgramInputWithDigestsForTestV1(t, actorDefinition, digests)
		task := mustProgramInputWithDigestsForTestV1(t, taskDefinition, digests)
		if _, err := generateActorTaskProgramRegistryWithDigestsV1(
			[]ProgramInputV1{actor, task},
			digests,
		); err == nil || !strings.Contains(err.Error(), "key digest collision") {
			t.Fatalf("program-key collision error = %v", err)
		}
	})

	t.Run("entry symbol", func(t *testing.T) {
		digests := defaultDigestFunctionsV1()
		digests.entrySymbol = func([]byte) DigestV1 { return constant }
		actor := mustProgramInputWithDigestsForTestV1(t, actorDefinition, digests)
		task := mustProgramInputWithDigestsForTestV1(t, taskDefinition, digests)
		if _, err := generateActorTaskProgramRegistryWithDigestsV1(
			[]ProgramInputV1{actor, task},
			digests,
		); err == nil || !strings.Contains(err.Error(), "symbol digest collision") {
			t.Fatalf("symbol collision error = %v", err)
		}
	})

	t.Run("call shape", func(t *testing.T) {
		digests := defaultDigestFunctionsV1()
		digests.callShape = func([]byte) DigestV1 { return constant }
		first := cloneEntryDefinitionForTestV1(actorDefinition)
		first = resealDefinitionCallShapeWithDigestsForTestV1(first, digests)
		actor := mustProgramInputWithDigestsForTestV1(t, first, digests)
		other := cloneEntryDefinitionForTestV1(first)
		other.EntrySymbol.Name += ".other"
		other.EntrySymbol.ContractDigest = testDigestV1("other logical")
		copy(other.CallShapeBytes[32:64], other.EntrySymbol.ContractDigest[:])
		other.CallShapeBytes[64] ^= 1
		other = resealDefinitionCallShapeWithDigestsForTestV1(other, digests)
		second := mustProgramInputWithDigestsForTestV1(t, other, digests)
		if _, err := generateActorTaskProgramRegistryWithDigestsV1(
			[]ProgramInputV1{actor, second},
			digests,
		); err == nil || !strings.Contains(err.Error(), "call-shape digest collision") {
			t.Fatalf("call-shape collision error = %v", err)
		}
	})
}

func TestActorTaskProgramRegistryRejectsOneSymbolWithDivergentProgramsV1(t *testing.T) {
	firstDefinition := testEntryDefinitionV1(t, EntryKindActorV1, "same-symbol")
	secondDefinition := cloneEntryDefinitionForTestV1(firstDefinition)
	secondDefinition.StateOrPayloadDescriptorDigest = testDigestV1("different state")
	first := mustProgramInputV1(t, firstDefinition)
	second := mustProgramInputV1(t, secondDefinition)
	if _, err := GenerateActorTaskProgramRegistryV1(
		[]ProgramInputV1{first, second},
	); err == nil || !strings.Contains(err.Error(), "divergent programs") {
		t.Fatalf("divergent symbol error = %v", err)
	}
}

func TestActorTaskProgramRegistryMergesValidatedObjectRequirementsV1(t *testing.T) {
	actorDefinition := testEntryDefinitionV1(t, EntryKindActorV1, "requirements-a")
	taskDefinition := testEntryDefinitionV1(t, EntryKindTaskV1, "requirements-b")
	taskDefinition.ObjectRequirements = testObjectRequirementsV1(
		t,
		tobj.ObjectRequirementActorEntryABIV1|tobj.ObjectRequirementIslandBackingV1,
	)
	registry, err := GenerateActorTaskProgramRegistryV1([]ProgramInputV1{
		mustProgramInputV1(t, actorDefinition),
		mustProgramInputV1(t, taskDefinition),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !registry.ObjectRequirements.HasRequirement(
		tobj.ObjectRequirementActorEntryABIV1,
	) || !registry.ObjectRequirements.HasRequirement(
		tobj.ObjectRequirementIslandBackingV1,
	) {
		t.Fatalf("merged requirements = %#x", registry.ObjectRequirements.Requirements)
	}
	tampered := registry.TargetNote
	tampered.ObjectRequirementTableDigest[0] ^= 1
	if err := ValidateActorTaskProgramTargetNoteInputV1(
		tampered,
		registry.Bytes(),
		registry.ObjectRequirements,
	); err == nil {
		t.Fatal("stale target-note object table accepted")
	}
	tampered = registry.TargetNote
	tampered.RegistryRowCount++
	if err := ValidateActorTaskProgramTargetNoteInputV1(
		tampered,
		registry.Bytes(),
		registry.ObjectRequirements,
	); err == nil {
		t.Fatal("stale target-note registry count accepted")
	}
	for _, test := range []struct {
		name   string
		mutate func(*TargetNoteInputV1)
	}{
		{"target", func(value *TargetNoteInputV1) { value.TargetID++ }},
		{"registry", func(value *TargetNoteInputV1) { value.RegistryDigest[0] ^= 1 }},
		{"entry ABI", func(value *TargetNoteInputV1) {
			value.ActorEntryABIDigest[0] ^= 1
		}},
		{"source API", func(value *TargetNoteInputV1) {
			value.ActorSourceAPIDigest[0] ^= 1
		}},
		{"Memory CallABI", func(value *TargetNoteInputV1) {
			value.MemoryCallABIDigest[0] ^= 1
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			value := registry.TargetNote
			test.mutate(&value)
			if err := ValidateActorTaskProgramTargetNoteInputV1(
				value,
				registry.Bytes(),
				registry.ObjectRequirements,
			); err == nil {
				t.Fatal("stale target-note input accepted")
			}
		})
	}
}

func TestActorTaskProgramRegistryCurrentAuthorityV1(t *testing.T) {
	authority, err := CurrentAuthorityV1()
	if err != nil {
		t.Fatal(err)
	}
	assertDigestHexV1(
		t,
		authority.ActorEntryABIDigest,
		runtimeabi.ActorStaticABIEntryArchitectureSHA256V1,
	)
	assertDigestHexV1(
		t,
		authority.ActorSourceAPIDigest,
		runtimeabi.ActorStaticABISourceAPISHA256V1,
	)
	assertDigestHexV1(
		t,
		authority.ActorStaticABIDigest,
		runtimeabi.ActorStaticABIDigestSHA256V1,
	)
	assertDigestHexV1(
		t,
		authority.MemoryCallABIDigest,
		callabi.MemoryCallABIContractDigestV3,
	)
	if !authority.RequiredObjectRequirements.HasRequirement(
		tobj.ObjectRequirementActorEntryABIV1,
	) {
		t.Fatal("current object requirements omit Actor entry ABI")
	}
	wantTable, err := tobj.ObjectContractTableDigestV1(
		authority.RequiredObjectRequirements,
	)
	if err != nil || authority.RequiredObjectTableDigest != wantTable {
		t.Fatalf("current object requirement table digest = %x, %v", wantTable, err)
	}
}

func TestActorTaskProgramRegistryContractMatchesRepositoryV1(t *testing.T) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	contractPath := filepath.Join(
		filepath.Dir(filename),
		"..", "..", "..",
		"docs", "contracts", "actors", "actor-program-registry.v1.json",
	)
	want, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	got := ContractJSONV1()
	if !json.Valid(got) {
		t.Fatal("ContractJSONV1 is not JSON")
	}
	if !bytes.Equal(got, want) {
		t.Fatal("repository contract differs from current generated bytes")
	}
	for _, forbidden := range []string{
		"function_pointer", "runtime_registration", "mutable", "fnv", "probing",
	} {
		if bytes.Contains(bytes.ToLower(got), []byte(forbidden)) {
			t.Fatalf("contract contains forbidden field or fallback %q", forbidden)
		}
	}
}

func testEntryDefinitionV1(
	t *testing.T,
	kind EntryKindV1,
	seed string,
) EntryDefinitionV1 {
	t.Helper()
	logical := testDigestV1("logical:" + seed)
	entryABI := mustDigestHexForTestV1(
		t,
		runtimeabi.ActorStaticABIEntryArchitectureSHA256V1,
	)
	operation := uint16(SpawnOperationActorV1)
	flags := uint32(CallShapeFlagsActorSpawnV1)
	if kind == EntryKindTaskV1 {
		operation = uint16(SpawnOperationTaskV1)
		flags = CallShapeFlagsTaskSpawnV1
	}
	shape := make([]byte, CallShapeRowBytesV1)
	binary.LittleEndian.PutUint16(shape[0:2], CallShapeRowVersionV1)
	binary.LittleEndian.PutUint16(shape[2:4], CallShapeRowBytesV1)
	binary.LittleEndian.PutUint16(shape[4:6], operation)
	binary.LittleEndian.PutUint16(shape[6:8], uint16(kind))
	binary.LittleEndian.PutUint32(shape[8:12], 8)
	binary.LittleEndian.PutUint32(shape[16:20], 48)
	shape[22] = 16
	binary.LittleEndian.PutUint32(shape[24:28], flags)
	copy(shape[32:64], logical[:])
	inputLayout := testDigestV1("input-layout:" + seed)
	resultLayout := testDigestV1("result-layout:" + seed)
	copy(shape[64:96], inputLayout[:])
	copy(shape[128:160], resultLayout[:])
	copy(shape[192:224], entryABI[:])
	resealCallShapeForTestV1(shape)
	definition := EntryDefinitionV1{
		Target: TargetObjectV1,
		Kind:   kind,
		EntrySymbol: tobj.Symbol{
			Name:              "app.program." + seed,
			Section:           tobj.SymbolSectionCodeV1,
			HasSignature:      true,
			ParamSlots:        0,
			ReturnSlots:       1,
			HasContractDigest: true,
			ContractDigest:    logical,
			HasCallABIDigest:  true,
			CallABIDigest:     testDigestV1("physical-call:" + seed),
		},
		StateOrPayloadDescriptorDigest: testDigestV1("primary:" + seed),
		MessageOrErrorDescriptorDigest: testDigestV1("secondary:" + seed),
		CallShapeBytes:                 shape,
		ObjectRequirements: testObjectRequirementsV1(
			t,
			tobj.ObjectRequirementActorEntryABIV1,
		),
	}
	if kind == EntryKindActorV1 {
		definition.ActorSendableRegistryDigest = testDigestV1("sendable:" + seed)
	} else {
		definition.TaskResultDescriptorDigest = testDigestV1("task-result:" + seed)
		definition.TaskResultTransferPlanDigest = testDigestV1("task-transfer:" + seed)
	}
	return definition
}

func testObjectRequirementsV1(
	t *testing.T,
	requirements tobj.ObjectRequirementV1,
) tobj.ObjectRequirementProfileV1 {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(TargetObjectV1, requirements)
	if err != nil {
		t.Fatalf("NewObjectRequirementProfileV1: %v", err)
	}
	return profile
}

func mustProgramInputV1(t *testing.T, definition EntryDefinitionV1) ProgramInputV1 {
	t.Helper()
	input, err := BuildActorTaskProgramInputV1(definition)
	if err != nil {
		t.Fatalf("BuildActorTaskProgramInputV1: %v", err)
	}
	return input
}

func mustProgramInputWithDigestsForTestV1(
	t *testing.T,
	definition EntryDefinitionV1,
	digests digestFunctionsV1,
) ProgramInputV1 {
	t.Helper()
	input, err := buildActorTaskProgramInputWithDigestsV1(definition, digests)
	if err != nil {
		t.Fatalf("buildActorTaskProgramInputWithDigestsV1: %v", err)
	}
	return input
}

func cloneProgramInputForTestV1(input ProgramInputV1) ProgramInputV1 {
	input.RowBytes = append([]byte(nil), input.RowBytes...)
	input.CallShapeBytes = append([]byte(nil), input.CallShapeBytes...)
	input.ObjectRequirements = tobj.CloneObjectRequirementProfileV1(
		input.ObjectRequirements,
	)
	return input
}

func cloneEntryDefinitionForTestV1(value EntryDefinitionV1) EntryDefinitionV1 {
	value.CallShapeBytes = append([]byte(nil), value.CallShapeBytes...)
	value.ObjectRequirements = tobj.CloneObjectRequirementProfileV1(
		value.ObjectRequirements,
	)
	return value
}

func testDigestV1(text string) DigestV1 {
	return sha256.Sum256([]byte(text))
}

func mustDigestHexForTestV1(t *testing.T, text string) DigestV1 {
	t.Helper()
	raw, err := hex.DecodeString(text)
	if err != nil || len(raw) != sha256.Size {
		t.Fatalf("decode digest %q: %v", text, err)
	}
	var digest DigestV1
	copy(digest[:], raw)
	return digest
}

func assertDigestHexV1(t *testing.T, got DigestV1, want string) {
	t.Helper()
	if hex.EncodeToString(got[:]) != want {
		t.Fatalf("digest = %x, want %s", got, want)
	}
}

func resealCallShapeForTestV1(raw []byte) {
	digest := sha256.Sum256(append(
		[]byte(CallShapeDigestDomainV1),
		raw[:224]...,
	))
	copy(raw[224:256], digest[:])
}

func resealDefinitionCallShapeWithDigestsForTestV1(
	definition EntryDefinitionV1,
	digests digestFunctionsV1,
) EntryDefinitionV1 {
	digest := digests.callShape(append(
		[]byte(CallShapeDigestDomainV1),
		definition.CallShapeBytes[:224]...,
	))
	copy(definition.CallShapeBytes[224:256], digest[:])
	return definition
}

func resealFinalRowsForTestV1(raw []byte, recomputeKey bool) {
	rowCount := int(binary.LittleEndian.Uint32(raw[20:24]))
	if rowCount < 0 || len(raw) < HeaderBytesV1+rowCount*RowBytesV1 {
		return
	}
	for index := 0; index < rowCount; index++ {
		row := raw[HeaderBytesV1+index*RowBytesV1:][:RowBytesV1]
		if recomputeKey {
			key := sha256.Sum256(append(
				[]byte(ProgramKeyDigestDomainV1),
				row[4:384]...,
			))
			copy(row[384:416], key[:])
		}
		rowDigest := sha256.Sum256(append(
			[]byte(ProgramRowDigestDomainV1),
			row[:416]...,
		))
		copy(row[416:448], rowDigest[:])
	}
	resealRegistryForTestV1(raw)
}

func resealRegistryForTestV1(raw []byte) {
	if len(raw) < HeaderBytesV1 {
		return
	}
	copy(raw[48:80], make([]byte, 32))
	digest := sha256.Sum256(append(
		[]byte(RegistryDigestDomainV1),
		raw...,
	))
	copy(raw[48:80], digest[:])
}

func assertRegistryImageIndependentV1(t *testing.T, raw []byte) {
	t.Helper()
	if len(raw) < HeaderBytesV1 || string(raw[:8]) != RegistryMagicV1 {
		t.Fatal("registry header magic or extent")
	}
	rowCount := binary.LittleEndian.Uint32(raw[20:24])
	if len(raw) != HeaderBytesV1+int(rowCount)*RowBytesV1 {
		t.Fatal("registry row extent mismatch")
	}
	copyForDigest := append([]byte(nil), raw...)
	wantRegistry := append([]byte(nil), copyForDigest[48:80]...)
	zeroBytesForTestV1(copyForDigest[48:80])
	gotRegistry := sha256.Sum256(append(
		[]byte(RegistryDigestDomainV1),
		copyForDigest...,
	))
	if !bytes.Equal(gotRegistry[:], wantRegistry) {
		t.Fatal("independent registry digest mismatch")
	}
	for index := uint32(0); index < rowCount; index++ {
		row := raw[HeaderBytesV1+int(index)*RowBytesV1:][:RowBytesV1]
		key := sha256.Sum256(append(
			[]byte(ProgramKeyDigestDomainV1),
			row[4:384]...,
		))
		if !bytes.Equal(key[:], row[384:416]) {
			t.Fatalf("independent key mismatch at row %d", index)
		}
		rowDigest := sha256.Sum256(append(
			[]byte(ProgramRowDigestDomainV1),
			row[:416]...,
		))
		if !bytes.Equal(rowDigest[:], row[416:448]) {
			t.Fatalf("independent row digest mismatch at row %d", index)
		}
	}
}

func fixedDecimalV1(value int) string {
	const digits = "0123456789"
	var out [6]byte
	for index := len(out) - 1; index >= 0; index-- {
		out[index] = digits[value%10]
		value /= 10
	}
	return string(out[:])
}

func zeroBytesForTestV1(raw []byte) {
	for index := range raw {
		raw[index] = 0
	}
}

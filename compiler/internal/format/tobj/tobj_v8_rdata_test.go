package tobj

import (
	"bytes"
	"encoding/binary"
	"sort"
	"strings"
	"testing"
)

func TestTOBJv10RDataGoldenRoundTrip(t *testing.T) {
	profile, err := NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatalf("baseline profile: %v", err)
	}
	obj := &Object{
		Target:               "linux-x64",
		Module:               "app.main",
		CompilerVersion:      "test",
		MemoryPlanSchema:     MemoryPlanSchemaV2,
		MemoryPlanDigest:     "sha256:plan",
		MemoryLoweringSchema: MemoryLoweringSchemaV2,
		MemoryLoweringDigest: "sha256:lowering",
		RequirementProfile:   &profile,
		Code:                 []byte{0xc3, 0, 0, 0, 0, 0, 0, 0, 0},
		RData:                []byte("immutable"),
		Data:                 []byte("mutable"),
		Symbols: []Symbol{
			{Name: "main", Section: SymbolSectionCodeV1, Offset: 0},
			{Name: "literal", Section: SymbolSectionRDataV1, Offset: 0},
			{Name: "state", Section: SymbolSectionDataV1, Offset: 0},
		},
		Relocs: []Reloc{
			{Kind: RelocRDataDisp32, At: 1, Addend: 0},
			{Kind: RelocDataDisp32, At: 5, Addend: 0},
		},
	}

	var wire bytes.Buffer
	if err := writeObject(&wire, obj); err != nil {
		t.Fatalf("write v10 object: %v", err)
	}
	if got := wire.Bytes()[4]; got != 10 {
		t.Fatalf("wire version = %d, want 10", got)
	}
	tableOff := objectContractTableOffsetV8ForTest(t, wire.Bytes())
	if tableOff%8 != 0 {
		t.Fatalf("contract table offset = %d, want absolute 8-byte alignment", tableOff)
	}
	if got := binary.LittleEndian.Uint32(wire.Bytes()[tableOff:]); got != 4 {
		t.Fatalf("baseline row count = %d, want 4", got)
	}
	if got := binary.LittleEndian.Uint32(wire.Bytes()[tableOff+4:]); got != 0 {
		t.Fatalf("table reserved = %d, want zero", got)
	}
	if got := binary.LittleEndian.Uint64(wire.Bytes()[tableOff+8:]); got != 0 {
		t.Fatalf("baseline requirements = %#x, want zero", got)
	}
	wantKinds := []uint32{1, 2, 20, 21}
	for i, want := range wantKinds {
		row := tableOff + 16 + i*40
		if got := binary.LittleEndian.Uint32(wire.Bytes()[row:]); got != want {
			t.Fatalf("row %d kind = %d, want %d", i, got, want)
		}
		if got := binary.LittleEndian.Uint32(wire.Bytes()[row+4:]); got != 0 {
			t.Fatalf("row %d flags = %d, want zero", i, got)
		}
		if bytes.Equal(wire.Bytes()[row+8:row+40], make([]byte, 32)) {
			t.Fatalf("row %d digest is zero", i)
		}
	}

	got, err := readObject(bytes.NewReader(wire.Bytes()))
	if err != nil {
		t.Fatalf("read v10 object: %v", err)
	}
	if got.Version != 10 || !bytes.Equal(got.RData, obj.RData) || !bytes.Equal(got.Data, obj.Data) {
		t.Fatalf(
			"round trip sections = version %d rdata %q data %q",
			got.Version,
			got.RData,
			got.Data,
		)
	}
	if got.RequirementProfile == nil || len(got.RequirementProfile.Rows) != 4 {
		t.Fatalf("round trip profile = %#v", got.RequirementProfile)
	}
	if got.Symbols[1].Section != SymbolSectionRDataV1 ||
		got.Symbols[2].Section != SymbolSectionDataV1 {
		t.Fatalf("round trip symbol sections = %#v", got.Symbols)
	}
}

func TestTOBJv8RDataRejectsMalformedContractTable(t *testing.T) {
	profile, err := NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	obj := &Object{
		Target: "linux-x64", Module: "m", RequirementProfile: &profile,
		Code: []byte{0xc3}, Symbols: []Symbol{{Name: "main", Section: SymbolSectionCodeV1}},
	}
	var wire bytes.Buffer
	if err := writeObject(&wire, obj); err != nil {
		t.Fatal(err)
	}
	off := objectContractTableOffsetV8ForTest(t, wire.Bytes())
	tests := []struct {
		name string
		edit func([]byte)
		want string
	}{
		{"reserved", func(raw []byte) { raw[off+4] = 1 }, "reserved"},
		{"unknown requirement", func(raw []byte) { raw[off+8+2] = 4 }, "unknown requirement"},
		{"zero digest", func(raw []byte) {
			for i := off + 24; i < off+56; i++ {
				raw[i] = 0
			}
		}, "zero digest"},
		{
			"descending row",
			func(raw []byte) { binary.LittleEndian.PutUint32(raw[off+16+40:], 1) },
			"strictly increasing",
		},
		{
			"unknown kind",
			func(raw []byte) { binary.LittleEndian.PutUint32(raw[off+16:], 33) },
			"unknown contract kind",
		},
		{"wrong digest", func(raw []byte) { raw[off+24] ^= 0xff }, "digest mismatch"},
		{
			"count 65",
			func(raw []byte) { binary.LittleEndian.PutUint32(raw[off:], 65) },
			"row count",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := append([]byte(nil), wire.Bytes()...)
			tc.edit(raw)
			_, err := readObject(bytes.NewReader(raw))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestTOBJv10RDataRejectsStaleAndMissingProfiles(t *testing.T) {
	if CurrentObjectVersion() != 10 {
		t.Fatalf("current object version = %d, want 10", CurrentObjectVersion())
	}
	_, err := readObject(bytes.NewReader([]byte{'T', 'O', 'B', 'J', 7}))
	if err == nil || !strings.Contains(err.Error(), StaleObjectRebuildRequiredDiagnosticV1) {
		t.Fatalf("v7 error = %v, want stable rebuild-required diagnostic", err)
	}
	var wire bytes.Buffer
	err = writeObject(&wire, &Object{
		Target: "linux-x64", Module: "m", Code: []byte{0xc3},
		Symbols: []Symbol{{Name: "main", Section: SymbolSectionCodeV1}},
	})
	if err == nil || !strings.Contains(err.Error(), "missing object contract table") {
		t.Fatalf("missing profile error = %v", err)
	}
}

func TestTOBJv8RequirementClosureAndRowsRejectEveryBitAndRowMutation(t *testing.T) {
	for bit := uint(0); bit < 18; bit++ {
		requested := ObjectRequirementV1(1) << bit
		profile, err := NewObjectRequirementProfileV1("linux-x64", requested)
		if err != nil {
			t.Fatalf("bit %d profile: %v", bit, err)
		}
		if !profile.HasRequirement(requested) {
			t.Fatalf("bit %d disappeared from its closure %#x", bit, profile.Requirements)
		}
		assertTOBJv8RequirementImplications(t, profile.Requirements)
		raw, err := ObjectContractTableBytesV1(profile)
		if err != nil {
			t.Fatalf("bit %d table: %v", bit, err)
		}
		if parsed, err := ParseObjectContractTableBytesV1("linux-x64", raw); err != nil ||
			parsed.Requirements != profile.Requirements {
			t.Fatalf("bit %d round trip = %#v, %v", bit, parsed, err)
		}

		baseline, err := NewObjectRequirementProfileV1("linux-x64", 0)
		if err != nil {
			t.Fatal(err)
		}
		mutated, err := ObjectContractTableBytesV1(baseline)
		if err != nil {
			t.Fatal(err)
		}
		binary.LittleEndian.PutUint64(mutated[8:16], uint64(requested))
		if _, err := ParseObjectContractTableBytesV1("linux-x64", mutated); err == nil {
			t.Fatalf("bit %d was accepted without its exact implied rows", bit)
		}
	}

	full, err := NewObjectRequirementProfileV1("linux-x64", objectRequirementKnownMaskV1)
	if err != nil {
		t.Fatal(err)
	}
	fullRaw, err := ObjectContractTableBytesV1(full)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Rows) != 32 {
		t.Fatalf("full closure row count = %d, want every kind 1..32", len(full.Rows))
	}
	for removed := range full.Rows {
		mutated := make([]byte, 16+(len(full.Rows)-1)*40)
		copy(mutated[:16], fullRaw[:16])
		binary.LittleEndian.PutUint32(mutated[:4], uint32(len(full.Rows)-1))
		write := 16
		for index := range full.Rows {
			if index == removed {
				continue
			}
			copy(mutated[write:write+40], fullRaw[16+index*40:16+(index+1)*40])
			write += 40
		}
		if _, err := ParseObjectContractTableBytesV1("linux-x64", mutated); err == nil {
			t.Fatalf("full closure accepted missing kind %d", full.Rows[removed].Kind)
		}
	}

	baseline, err := NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	for kind := ObjectContractKindV1(1); kind <= ObjectContractActorRuntimeIntegratedV1; kind++ {
		if baseline.HasRow(kind) {
			continue
		}
		digest, err := objectContractDigestV1("linux-x64", kind)
		if err != nil {
			t.Fatal(err)
		}
		rows := append([]ObjectRequirementRowIdentityV1(nil), baseline.Rows...)
		rows = append(rows, ObjectRequirementRowIdentityV1{Kind: kind, Digest: digest})
		sort.Slice(rows, func(i, j int) bool { return rows[i].Kind < rows[j].Kind })
		mutated := rawObjectContractTableV1(0, rows)
		if _, err := ParseObjectContractTableBytesV1("linux-x64", mutated); err == nil {
			t.Fatalf("zero-bit profile accepted extra kind %d", kind)
		}
	}
}

func TestTOBJv8KernelMemrtClosesEveryExecutionOwnedArena(t *testing.T) {
	profile, err := NewObjectRequirementProfileV1(
		"linux-x64",
		ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatalf("kernel memrt profile: %v", err)
	}
	wantRequirements := ObjectRequirementUsesMemoryV1 |
		ObjectRequirementKernelMemrtV1 |
		ObjectRequirementOwnerRequestV1 |
		ObjectRequirementOwnerIslandV1 |
		ObjectRequirementOwnerRuntimeV1 |
		ObjectRequirementRuntimeHandle1V1 |
		ObjectRequirementIslandBackingV1
	if profile.Requirements&wantRequirements != wantRequirements {
		t.Fatalf(
			"kernel memrt closure = %#x, want execution-owner requirements %#x",
			profile.Requirements,
			wantRequirements,
		)
	}
	for _, kind := range []ObjectContractKindV1{
		ObjectContractRequestOwnerLayoutV1,
		ObjectContractIslandOwnerLayoutV1,
		ObjectContractRuntimeOwnerLayoutV1,
		ObjectContractIslandLayoutV1,
		ObjectContractIslandBackingProviderV1,
	} {
		if !profile.HasRow(kind) {
			t.Fatalf("kernel memrt closure lacks contract kind %d", kind)
		}
	}
}

func TestTOBJv8RejectsEveryLifecycleNameSectionAndRelocationNamespace(t *testing.T) {
	profile, err := NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	newObject := func() *Object {
		return &Object{
			Target: "linux-x64", Module: "ordinary", RequirementProfile: &profile,
			Code: make([]byte, 16), RData: make([]byte, 16), Data: make([]byte, 16),
			Symbols: []Symbol{{Name: "main", Section: SymbolSectionCodeV1}},
		}
	}
	relocationKinds := []RelocKind{
		RelocCallRel32,
		RelocIATDisp32,
		RelocFuncAddrDisp32,
		RelocDataAbs32,
		RelocFuncAddrAbs32,
		RelocRDataDisp32,
		RelocDataDisp32,
		RelocImportCallRel32,
		RelocDataFuncDisp32,
		RelocDataFuncAbs64,
		RelocDataDataAbs64,
	}
	for reserved := range lifecycleReservedSymbolsV1 {
		reserved := reserved
		t.Run(reserved, func(t *testing.T) {
			for _, section := range []SymbolSectionV1{
				SymbolSectionCodeV1,
				SymbolSectionRDataV1,
				SymbolSectionDataV1,
			} {
				object := newObject()
				object.Symbols = append(object.Symbols, Symbol{Name: reserved, Section: section})
				if _, err := MarshalObject(object); err == nil ||
					!strings.Contains(err.Error(), "reserved lifecycle symbol") {
					t.Fatalf("section %d reserved definition error = %v", section, err)
				}
			}
			for _, kind := range relocationKinds {
				object := newObject()
				object.Relocs = []Reloc{{Kind: kind, Name: reserved}}
				if _, err := MarshalObject(object); err == nil ||
					!strings.Contains(err.Error(), "reserved lifecycle symbol") {
					t.Fatalf("relocation kind %d reserved target error = %v", kind, err)
				}
			}
			for field, mutate := range map[string]func(*Object){
				"module":          func(object *Object) { object.Module = reserved },
				"compiler":        func(object *Object) { object.CompilerVersion = reserved },
				"public_api":      func(object *Object) { object.PublicAPIHash = reserved },
				"memory_plan":     func(object *Object) { object.MemoryPlanSchema = reserved },
				"memory_lowering": func(object *Object) { object.MemoryLoweringDigest = reserved },
			} {
				object := newObject()
				mutate(object)
				if _, err := MarshalObject(object); err == nil ||
					!strings.Contains(err.Error(), "reserved lifecycle symbol") {
					t.Fatalf("%s reserved field error = %v", field, err)
				}
			}
		})
	}
	for kind := ObjectContractKindV1(1); kind <= ObjectContractActorRuntimeIntegratedV1; kind++ {
		object := newObject()
		object.Symbols = append(object.Symbols, Symbol{
			Name: ObjectContractKindSymbolV1(kind), Section: SymbolSectionRDataV1,
		})
		if _, err := MarshalObject(object); err == nil ||
			!strings.Contains(err.Error(), "reserved object-contract kind symbol") {
			t.Fatalf("kind %d reserved symbol error = %v", kind, err)
		}
	}
}

func assertTOBJv8RequirementImplications(t *testing.T, bits ObjectRequirementV1) {
	t.Helper()
	require := func(trigger, implied ObjectRequirementV1, name string) {
		if bits&trigger != 0 && bits&implied != implied {
			t.Fatalf("%s closure %#x lacks %#x", name, bits, implied)
		}
	}
	require(ObjectRequirementKernelMemrtV1,
		ObjectRequirementUsesMemoryV1|ObjectRequirementRuntimeHandle1V1|
			ObjectRequirementOwnerRequestV1|ObjectRequirementOwnerIslandV1|
			ObjectRequirementOwnerRuntimeV1|ObjectRequirementIslandBackingV1,
		"kernel memrt")
	require(ObjectRequirementRuntimeHandle1V1|ObjectRequirementRuntimeHandle2V1|
		ObjectRequirementRuntimeHandle3V1|ObjectRequirementRuntimeHandle4V1|
		ObjectRequirementRuntimeHandle5V1,
		ObjectRequirementKernelMemrtV1|ObjectRequirementOwnerRuntimeV1,
		"runtime handle")
	require(ObjectRequirementOwnerSurfaceRenderV1|ObjectRequirementOwnerSurfaceTextV1,
		ObjectRequirementOwnerSurfaceRenderV1|ObjectRequirementOwnerSurfaceTextV1|
			ObjectRequirementRuntimeHandle2V1,
		"surface owner")
	require(ObjectRequirementActorRuntimeIntegratedV1,
		ObjectRequirementTaskResultV1|ObjectRequirementOwnerActorTaskV1|
			ObjectRequirementRuntimeHandle3V1|ObjectRequirementRuntimeHandle5V1|
			ObjectRequirementActorEntryABIV1|ObjectRequirementStructuredScopeV1,
		"actor runtime")
	require(ObjectRequirementIslandBackingV1|ObjectRequirementOwnerIslandV1,
		ObjectRequirementIslandBackingV1|ObjectRequirementOwnerIslandV1,
		"island backing")
}

func rawObjectContractTableV1(
	requirements ObjectRequirementV1,
	rows []ObjectRequirementRowIdentityV1,
) []byte {
	raw := make([]byte, 16+40*len(rows))
	binary.LittleEndian.PutUint32(raw[:4], uint32(len(rows)))
	binary.LittleEndian.PutUint64(raw[8:16], uint64(requirements))
	for index, row := range rows {
		offset := 16 + index*40
		binary.LittleEndian.PutUint32(raw[offset:offset+4], uint32(row.Kind))
		copy(raw[offset+8:offset+40], row.Digest[:])
	}
	return raw
}

func objectContractTableOffsetV8ForTest(t *testing.T, raw []byte) int {
	t.Helper()
	r := bytes.NewReader(raw[5:])
	for i := 0; i < 2; i++ {
		if _, err := readString(r); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.Seek(64, 1); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		if _, err := readString(r); err != nil {
			t.Fatal(err)
		}
	}
	off := len(raw) - r.Len()
	return (off + 7) &^ 7
}

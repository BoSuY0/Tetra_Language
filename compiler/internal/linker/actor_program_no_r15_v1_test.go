package linker

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"testing"

	"golang.org/x/arch/x86/x86asm"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/actorsrt"
	buildactors "tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// actorProgramNoR15TLSCheckV1 is the documented WorkerLocal authentication
// `cmp r15, fs:[0x20]`. It reads r15 and is the only register use of r15 that
// the Actor entry, dispatch and switch Code may contain.
var actorProgramNoR15TLSCheckV1 = []byte{0x64, 0x4c, 0x3b, 0x3c, 0x25, 0x20, 0x00, 0x00, 0x00}

// actorProgramNoR15CETV1 lists the exact shadow-stack instructions the switch
// emits that x86asm cannot decode. None of them names r15.
var actorProgramNoR15CETV1 = [][]byte{
	{0xf3, 0x0f, 0x01, 0x2a},       // RSTORSSP [rdx]
	{0xf3, 0x0f, 0x01, 0xea},       // SAVEPREVSSP
	{0xf3, 0x48, 0x0f, 0x1e, 0xc8}, // RDSSPQ rax
}

var actorProgramNoR15SwitchSymbolsV1 = []string{
	buildactors.ActorContextSwitchSymbolV2,
	buildactors.ActorSafepointSymbolV2,
	buildactors.ActorReadSSPSymbolV2,
}

type actorProgramNoR15CodeV1 struct {
	name string
	code []byte
	// tls is the exact number of documented TLS checks the Code must hold.
	tls int
}

func actorProgramNoR15IsR15V1(reg x86asm.Reg) bool {
	switch reg {
	case x86asm.R15, x86asm.R15L, x86asm.R15W, x86asm.R15B:
		return true
	}
	return false
}

// actorProgramNoR15CheckV1 decodes code linearly and rejects every instruction
// that saves, restores, writes or copies r15. A load through [r15+disp] into
// another register reads WorkerLocal and is admitted; the exact TLS check is
// admitted and counted.
func actorProgramNoR15CheckV1(code []byte) (int, error) {
	tlsChecks := 0
	for pc := 0; pc < len(code); {
		if cet := actorProgramNoR15CETPrefixV1(code[pc:]); cet > 0 {
			pc += cet
			continue
		}
		inst, err := x86asm.Decode(code[pc:], 64)
		if err != nil {
			return tlsChecks, fmt.Errorf("decode at %d: %w", pc, err)
		}
		raw := code[pc : pc+inst.Len]
		if bytes.Equal(raw, actorProgramNoR15TLSCheckV1) {
			tlsChecks++
			pc += inst.Len
			continue
		}
		for index, arg := range inst.Args {
			switch value := arg.(type) {
			case x86asm.Reg:
				if actorProgramNoR15IsR15V1(value) {
					return tlsChecks, fmt.Errorf(
						"%v at %d saves, restores or writes r15", inst, pc)
				}
			case x86asm.Mem:
				if !actorProgramNoR15IsR15V1(value.Base) &&
					!actorProgramNoR15IsR15V1(value.Index) {
					continue
				}
				destination, isReg := inst.Args[0].(x86asm.Reg)
				if inst.Op != x86asm.MOV || index != 1 || !isReg ||
					actorProgramNoR15IsR15V1(destination) {
					return tlsChecks, fmt.Errorf(
						"%v at %d uses r15 other than a WorkerLocal load", inst, pc)
				}
			}
		}
		pc += inst.Len
	}
	return tlsChecks, nil
}

func actorProgramNoR15CETPrefixV1(code []byte) int {
	for _, cet := range actorProgramNoR15CETV1 {
		if bytes.HasPrefix(code, cet) {
			return len(cet)
		}
	}
	return 0
}

func actorProgramNoR15SymbolRangesV1(object *tobj.Object) map[string][2]int {
	offsets := make([]int, 0, len(object.Symbols))
	for _, symbol := range object.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			offsets = append(offsets, int(symbol.Offset))
		}
	}
	sort.Ints(offsets)
	ranges := map[string][2]int{}
	for _, symbol := range object.Symbols {
		if symbol.Section != tobj.SymbolSectionCodeV1 {
			continue
		}
		start, end := int(symbol.Offset), len(object.Code)
		for _, offset := range offsets {
			if offset > start {
				end = offset
				break
			}
		}
		ranges[symbol.Name] = [2]int{start, end}
	}
	return ranges
}

func actorProgramNoR15DispatchCodesV1(t *testing.T) []actorProgramNoR15CodeV1 {
	t.Helper()
	const (
		dispatchAddress = uint64(0x0040_0000)
		registryAddress = uint64(0x2000_0000)
		providerAddress = uint64(0x0060_0000)
	)
	actor, err := actorprogram.BuildProgramEntryTrampolineV2(
		providerAddress, providerAddress+0x100, providerAddress+0x200)
	if err != nil {
		t.Fatal(err)
	}
	task, err := actorprogram.BuildProgramEntryTrampolineV2(
		providerAddress+32, providerAddress+0x300, providerAddress+0x400)
	if err != nil {
		t.Fatal(err)
	}
	registry := actorProgramNoR15RegistryV1(t)
	leafAddress := dispatchAddress + uint64(actorprogram.DispatchSectionBytesV2(
		registry.Header.ActorRowCount, registry.Header.TaskRowCount))
	leaves, err := actorprogram.BuildFixtureLeafSectionV2(registry, leafAddress, registryAddress)
	if err != nil {
		t.Fatalf("BuildFixtureLeafSectionV2: %v", err)
	}
	providers := make([]actorprogram.ProviderCodeV1, actorprogram.ProviderRoleCountV1)
	for index := range providers {
		providers[index] = actorprogram.ProviderCodeV1{
			Role: actorprogram.ProviderRoleV1(index + 1),
			Code: []byte{0x31, 0xc0, 0xc3},
			SymbolIdentityDigest: actorProgramNoR15DigestV1(
				fmt.Sprintf("provider-symbol-%d", index)),
			PreInjectionUnitDigest: actorProgramNoR15DigestV1("no-r15 provider unit"),
			EdgeManifestDigest: actorProgramNoR15DigestV1(
				fmt.Sprintf("provider-edges-%d", index)),
			EdgeCount: 1,
		}
	}
	providers[0].Code, providers[1].Code = actor[:], task[:]
	directory, err := actorprogram.BuildProviderDirectoryV1(providers)
	if err != nil {
		t.Fatalf("BuildProviderDirectoryV1: %v", err)
	}
	plan, err := actorprogram.BuildDispatchPlanV2(registry, actorprogram.DispatchBindingV2{
		DispatchSectionAddress: dispatchAddress,
		RegistryAddress:        registryAddress,
		ProviderSectionAddress: providerAddress,
		ProviderDirectoryBytes: directory.Bytes,
		ProviderSectionBytes:   directory.Code,
		LeafSectionAddress:     leafAddress,
		LeafDirectoryBytes:     leaves.Bytes,
		LeafSectionBytes:       leaves.Code,
	})
	if err != nil {
		t.Fatalf("BuildDispatchPlanV2: %v", err)
	}
	return []actorProgramNoR15CodeV1{
		{name: "actor entry trampoline", code: actor[:]},
		{name: "task entry trampoline", code: task[:]},
		{name: "dispatch plan", code: plan.Code},
		{name: "leaf directory Code", code: leaves.Code},
	}
}

func actorProgramNoR15SwitchCodesV1(t *testing.T) []actorProgramNoR15CodeV1 {
	t.Helper()
	standalone, err := buildactors.BuildActorSwitchV2LinuxX64()
	if err != nil {
		t.Fatalf("BuildActorSwitchV2LinuxX64: %v", err)
	}
	runtimeObject, err := actorsrt.BuildLinuxX64([]string{"main"})
	if err != nil {
		t.Fatalf("actorsrt.BuildLinuxX64: %v", err)
	}
	want := actorProgramNoR15SymbolRangesV1(standalone)
	got := actorProgramNoR15SymbolRangesV1(runtimeObject)
	tls := map[string]int{
		buildactors.ActorContextSwitchSymbolV2: 2,
		buildactors.ActorSafepointSymbolV2:     1,
		buildactors.ActorReadSSPSymbolV2:       1,
	}
	codes := make([]actorProgramNoR15CodeV1, 0, 2*len(actorProgramNoR15SwitchSymbolsV1))
	for _, name := range actorProgramNoR15SwitchSymbolsV1 {
		wantRange, okWant := want[name]
		gotRange, okGot := got[name]
		if !okWant || !okGot {
			t.Fatalf("switch symbol %q missing: standalone=%v runtime=%v",
				name, okWant, okGot)
		}
		wantCode := standalone.Code[wantRange[0]:wantRange[1]]
		gotCode := runtimeObject.Code[gotRange[0]:gotRange[1]]
		if !bytes.Equal(wantCode, gotCode) {
			t.Fatalf("runtime object %q bytes differ from the switch emitter", name)
		}
		codes = append(codes,
			actorProgramNoR15CodeV1{name: "switch " + name, code: wantCode, tls: tls[name]},
			actorProgramNoR15CodeV1{
				name: "runtime object " + name, code: gotCode, tls: tls[name],
			})
	}
	return codes
}

func TestActorProgramNoR15V1EntryPathsDoNotSaveR15(t *testing.T) {
	codes := append(actorProgramNoR15DispatchCodesV1(t), actorProgramNoR15SwitchCodesV1(t)...)
	for _, code := range codes {
		if len(code.code) == 0 {
			t.Fatalf("%s: empty Code", code.name)
		}
		tlsChecks, err := actorProgramNoR15CheckV1(code.code)
		if err != nil {
			t.Fatalf("%s: %v", code.name, err)
		}
		if tlsChecks != code.tls ||
			bytes.Count(code.code, actorProgramNoR15TLSCheckV1) != code.tls {
			t.Fatalf("%s: TLS checks decoded=%d bytes=%d want %d", code.name, tlsChecks,
				bytes.Count(code.code, actorProgramNoR15TLSCheckV1), code.tls)
		}
		t.Logf("%s: %d bytes, %d TLS checks, no r15 save/restore/write",
			code.name, len(code.code), tlsChecks)
	}
}

func TestActorProgramNoR15V1RejectsR15Mutations(t *testing.T) {
	codes := actorProgramNoR15DispatchCodesV1(t)
	trampoline := codes[0].code
	insert := func(at int, extra ...byte) []byte {
		mutated := append([]byte(nil), trampoline[:at]...)
		mutated = append(mutated, extra...)
		return append(mutated, trampoline[at:]...)
	}
	switches := actorProgramNoR15SwitchCodesV1(t)
	context := switches[0].code
	saveR14 := []byte{0x4c, 0x89, 0x34, 0x24}
	if bytes.Count(context, saveR14) != 1 {
		t.Fatal("context switch has no single r14 frame save to mutate")
	}
	saveR15 := bytes.Replace(context, saveR14, []byte{0x4c, 0x89, 0x3c, 0x24}, 1)
	for _, mutation := range []struct {
		name string
		code []byte
		want string
	}{
		{"push r15 after cld", insert(1, 0x41, 0x57), "saves, restores or writes r15"},
		{"pop r15 before ret", insert(21, 0x41, 0x5f), "saves, restores or writes r15"},
		{"mov r15,rax", insert(1, 0x49, 0x89, 0xc7), "saves, restores or writes r15"},
		{"lea rax,[r15]", insert(1, 0x49, 0x8d, 0x07), "other than a WorkerLocal load"},
		{"store [r15],rax", insert(1, 0x49, 0x89, 0x07), "other than a WorkerLocal load"},
		{"frame save mov [rsp],r15", saveR15, "saves, restores or writes r15"},
	} {
		_, err := actorProgramNoR15CheckV1(mutation.code)
		if err == nil || !strings.Contains(err.Error(), mutation.want) {
			t.Fatalf("%s: accepted or wrong diagnostic: %v", mutation.name, err)
		}
		t.Logf("%s rejected: %v", mutation.name, err)
	}
}

func actorProgramNoR15DigestV1(text string) [32]byte {
	return sha256.Sum256([]byte(text))
}

func actorProgramNoR15RegistryV1(t *testing.T) actorprogram.RegistryV1 {
	t.Helper()
	entryABIRaw, err := hex.DecodeString(runtimeabi.ActorStaticABIEntryArchitectureSHA256V1)
	if err != nil || len(entryABIRaw) != 32 {
		t.Fatalf("entry ABI digest: %v", err)
	}
	inputs := make([]actorprogram.ProgramInputV1, 0, 2)
	for index, kind := range []actorprogram.EntryKindV1{
		actorprogram.EntryKindActorV1,
		actorprogram.EntryKindTaskV1,
	} {
		seed := fmt.Sprintf("no-r15-dispatch-%d", index)
		logical := sha256.Sum256([]byte("logical:" + seed))
		operation := uint16(actorprogram.SpawnOperationActorV1)
		flags := uint32(actorprogram.CallShapeFlagsActorSpawnV1)
		if kind == actorprogram.EntryKindTaskV1 {
			operation = actorprogram.SpawnOperationTaskV1
			flags = actorprogram.CallShapeFlagsTaskSpawnV1
		}
		shape := make([]byte, actorprogram.CallShapeRowBytesV1)
		binary.LittleEndian.PutUint16(shape[0:2], actorprogram.CallShapeRowVersionV1)
		binary.LittleEndian.PutUint16(shape[2:4], actorprogram.CallShapeRowBytesV1)
		binary.LittleEndian.PutUint16(shape[4:6], operation)
		binary.LittleEndian.PutUint16(shape[6:8], uint16(kind))
		binary.LittleEndian.PutUint32(shape[8:12], 8)
		binary.LittleEndian.PutUint32(shape[16:20], 48)
		shape[22] = 16
		binary.LittleEndian.PutUint32(shape[24:28], flags)
		copy(shape[32:64], logical[:])
		inputLayout := sha256.Sum256([]byte("input:" + seed))
		resultLayout := sha256.Sum256([]byte("result:" + seed))
		copy(shape[64:96], inputLayout[:])
		copy(shape[128:160], resultLayout[:])
		copy(shape[192:224], entryABIRaw)
		shapeDigest := sha256.Sum256(append(
			[]byte(actorprogram.CallShapeDigestDomainV1), shape[:224]...))
		copy(shape[224:256], shapeDigest[:])
		requirements, err := tobj.NewObjectRequirementProfileV1(
			actorprogram.TargetObjectV1,
			tobj.ObjectRequirementActorEntryABIV1,
		)
		if err != nil {
			t.Fatal(err)
		}
		definition := actorprogram.EntryDefinitionV1{
			Target: actorprogram.TargetObjectV1,
			Kind:   kind,
			EntrySymbol: tobj.Symbol{
				Name:              "app.no_r15." + seed,
				Section:           tobj.SymbolSectionCodeV1,
				HasSignature:      true,
				ReturnSlots:       1,
				HasContractDigest: true,
				ContractDigest:    logical,
				HasCallABIDigest:  true,
				CallABIDigest:     sha256.Sum256([]byte("physical:" + seed)),
			},
			StateOrPayloadDescriptorDigest: sha256.Sum256([]byte("primary:" + seed)),
			MessageOrErrorDescriptorDigest: sha256.Sum256([]byte("secondary:" + seed)),
			CallShapeBytes:                 shape,
			ObjectRequirements:             requirements,
		}
		if kind == actorprogram.EntryKindActorV1 {
			definition.ActorSendableRegistryDigest = sha256.Sum256([]byte("sendable:" + seed))
		} else {
			definition.TaskResultDescriptorDigest = sha256.Sum256([]byte("task-result:" + seed))
			definition.TaskResultTransferPlanDigest = sha256.Sum256(
				[]byte("task-transfer:" + seed))
		}
		input, err := actorprogram.BuildActorTaskProgramInputV1(definition)
		if err != nil {
			t.Fatalf("BuildActorTaskProgramInputV1: %v", err)
		}
		inputs = append(inputs, input)
	}
	registry, err := actorprogram.GenerateActorTaskProgramRegistryV1(inputs)
	if err != nil {
		t.Fatalf("GenerateActorTaskProgramRegistryV1: %v", err)
	}
	return registry
}

package buildruntime

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestRuntimeObjectSignatureAndAnnotation(t *testing.T) {
	sig, ok := RuntimeObjectSignature("__tetra_fs_exists")
	if !ok {
		t.Fatalf("RuntimeObjectSignature did not find filesystem symbol")
	}
	if sig.ParamSlots != 3 || sig.ReturnSlots != 1 {
		t.Fatalf(
			"RuntimeObjectSignature slots = (%d, %d), want (3, 1)",
			sig.ParamSlots,
			sig.ReturnSlots,
		)
	}

	obj := &tobj.Object{Symbols: []tobj.Symbol{
		{Name: "__tetra_fs_exists"},
		{Name: "__tetra_custom_runtime_hook"},
	}}
	AnnotateRuntimeObjectSignatures(obj)

	if !obj.Symbols[0].HasSignature {
		t.Fatalf("AnnotateRuntimeObjectSignatures did not mark known runtime symbol")
	}
	if obj.Symbols[0].ParamSlots != 3 || obj.Symbols[0].ReturnSlots != 1 {
		t.Fatalf(
			"annotated slots = (%d, %d), want (3, 1)",
			obj.Symbols[0].ParamSlots,
			obj.Symbols[0].ReturnSlots,
		)
	}
	if obj.Symbols[1].HasSignature {
		t.Fatalf("AnnotateRuntimeObjectSignatures marked unknown runtime symbol")
	}
}

func TestActorLifecycleRuntimeSymbolsExposeV2Signatures(t *testing.T) {
	want := []string{
		"__tetra_actor_status",
		"__tetra_actor_status_raw",
		"__tetra_actor_wait",
		"__tetra_actor_wait_until",
		"__tetra_actor_stop",
		"__tetra_actor_exit_reason",
		"__tetra_actor_link",
		"__tetra_actor_unlink",
		"__tetra_actor_monitor",
		"__tetra_actor_demonitor",
		"__tetra_actor_set_trap_exit",
	}
	got := RequiredActorLifecycleRuntimeSymbols()
	if len(got) != len(want) {
		t.Fatalf("lifecycle runtime symbols = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("lifecycle runtime symbols = %#v, want %#v", got, want)
		}
		sig, ok := RuntimeObjectSignature(got[i])
		if !ok {
			t.Fatalf("missing runtime object signature for %s", got[i])
		}
		if sig.ReturnSlots < 1 {
			t.Fatalf("%s return slots = %d, want at least 1", got[i], sig.ReturnSlots)
		}
	}
}

func TestValidateRuntimeObjectSymbols(t *testing.T) {
	obj := &tobj.Object{Symbols: []tobj.Symbol{
		{Name: "__tetra_fs_exists", HasSignature: true, ParamSlots: 3, ReturnSlots: 1},
	}}
	if err := ValidateRuntimeObjectSymbols(obj, ("missing filesystem run" +
		"time object"), RequiredFilesystemRuntimeSymbols()); err != nil {
		t.Fatalf("ValidateRuntimeObjectSymbols error = %v", err)
	}

	err := ValidateRuntimeObjectSymbols(
		nil,
		"missing filesystem runtime object",
		RequiredFilesystemRuntimeSymbols(),
	)
	if err == nil ||
		!strings.Contains(err.Error(), "missing filesystem runtime object") {
		t.Fatalf("nil object error = %v, want missing-object diagnostic", err)
	}

	bad := &tobj.Object{Symbols: []tobj.Symbol{
		{Name: "__tetra_fs_exists", HasSignature: true, ParamSlots: 2, ReturnSlots: 1},
	}}
	err = ValidateRuntimeObjectSymbols(
		bad,
		"missing filesystem runtime object",
		RequiredFilesystemRuntimeSymbols(),
	)
	if err == nil || !strings.Contains(err.Error(), "signature mismatch") {
		t.Fatalf("signature mismatch error = %v, want mismatch diagnostic", err)
	}
}

func TestValidateMemoryRuntimeV1ObjectRequiresExactSignaturesAndDigests(t *testing.T) {
	provider, err := BuildEmbeddedMemoryRuntimeV1Object("linux-x64")
	if err != nil {
		t.Fatalf("BuildEmbeddedMemoryRuntimeV1Object: %v", err)
	}
	if err := ValidateMemoryRuntimeV1Object(provider); err != nil {
		t.Fatalf("ValidateMemoryRuntimeV1Object: %v", err)
	}

	missingSignature := cloneRuntimeObjectForTest(provider)
	missingSignature.Symbols[0].HasSignature = false
	if err := ValidateMemoryRuntimeV1Object(missingSignature); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1004") {
		t.Fatalf("missing signature error = %v, want MEMRT1004", err)
	}

	wrongDigest := cloneRuntimeObjectForTest(provider)
	wrongDigest.Symbols[0].ContractDigest[0] ^= 0xff
	if err := ValidateMemoryRuntimeV1Object(wrongDigest); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1005") {
		t.Fatalf("wrong digest error = %v, want MEMRT1005", err)
	}
}

func TestMemoryRuntimeProviderProfilesExposeEmbeddedV2Selection(t *testing.T) {
	if got := RequiredMemoryRuntimeV2FullProviderSymbols(); !reflect.DeepEqual(
		got,
		runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols(),
	) {
		t.Fatalf("v2 full provider symbols = %#v", got)
	}
	v1, err := BuildEmbeddedMemoryRuntimeV1Object("linux-x64")
	if err != nil {
		t.Fatalf("BuildEmbeddedMemoryRuntimeV1Object: %v", err)
	}
	profile, err := ValidateMemoryRuntimeProviderObject(v1)
	if err != nil {
		t.Fatalf("ValidateMemoryRuntimeProviderObject: %v", err)
	}
	if profile != MemoryRuntimeProviderProfileV1 {
		t.Fatalf("embedded provider profile = %d, want v1", profile)
	}

	caller := memoryRuntimeCallerForTest(runtimeabi.MemoryRuntimeAllocateV2Symbol)
	selected, err := SelectMemoryRuntimeProvider(
		"linux-x64",
		[]*tobj.Object{caller},
	)
	if err != nil || len(selected) != 2 {
		t.Fatalf("generic v2 selection = %#v, error = %v", selected, err)
	}
	selected, err = SelectMemoryRuntimeV1Provider(
		"linux-x64",
		[]*tobj.Object{caller},
	)
	if err != nil || len(selected) != 2 {
		t.Fatalf("legacy selection route = %#v, error = %v", selected, err)
	}
}

func TestSelectMemoryRuntimeV1ProviderUsesExactRelocationMatrix(t *testing.T) {
	t.Run("no references omits embedded provider", func(t *testing.T) {
		objects := []*tobj.Object{memoryRuntimeCallerForTest("")}
		selected, err := SelectMemoryRuntimeV1Provider("linux-x64", objects)
		if err != nil {
			t.Fatalf("SelectMemoryRuntimeV1Provider: %v", err)
		}
		if len(selected) != len(objects) || countMemoryRuntimeProvidersForTest(selected) != 0 {
			t.Fatalf("selected objects = %#v, want unchanged without __memrt", selected)
		}
	})

	t.Run("unresolved known reference adds one embedded provider", func(t *testing.T) {
		objects := []*tobj.Object{memoryRuntimeCallerForTest("__tetra_memory_reserve_v1")}
		selected, err := SelectMemoryRuntimeV1Provider("linux-x64", objects)
		if err != nil {
			t.Fatalf("SelectMemoryRuntimeV1Provider: %v", err)
		}
		if len(selected) != len(objects)+1 || countMemoryRuntimeProvidersForTest(selected) != 1 {
			t.Fatalf("selected provider count = %d, objects = %d",
				countMemoryRuntimeProvidersForTest(selected), len(selected))
		}
		selectedAgain, err := SelectMemoryRuntimeV1Provider("linux-x64", selected)
		if err != nil {
			t.Fatalf("idempotent SelectMemoryRuntimeV1Provider: %v", err)
		}
		if countMemoryRuntimeProvidersForTest(selectedAgain) != 1 {
			t.Fatalf("idempotent selection added duplicate provider")
		}
	})

	t.Run("full external provider is reused", func(t *testing.T) {
		external, err := BuildEmbeddedMemoryRuntimeV1Object("linux-x64")
		if err != nil {
			t.Fatalf("BuildEmbeddedMemoryRuntimeV1Object: %v", err)
		}
		external.Module = "external.memory.runtime"
		objects := []*tobj.Object{
			memoryRuntimeCallerForTest("__tetra_memory_commit_v1"),
			external,
		}
		selected, err := SelectMemoryRuntimeV1Provider("linux-x64", objects)
		if err != nil {
			t.Fatalf("SelectMemoryRuntimeV1Provider: %v", err)
		}
		if len(selected) != len(objects) || selected[1] != external {
			t.Fatalf("selector replaced or duplicated full external provider")
		}
	})
}

func TestSelectMemoryRuntimeV1ProviderRejectsPartialMismatchAndUnknownPrefix(t *testing.T) {
	provider, err := BuildEmbeddedMemoryRuntimeV1Object("linux-x64")
	if err != nil {
		t.Fatalf("BuildEmbeddedMemoryRuntimeV1Object: %v", err)
	}

	partial := cloneRuntimeObjectForTest(provider)
	partial.Symbols = partial.Symbols[:1]
	_, err = SelectMemoryRuntimeV1Provider("linux-x64", []*tobj.Object{
		memoryRuntimeCallerForTest("__tetra_memory_reserve_v1"), partial,
	})
	if err == nil || !strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("partial provider error = %v, want MEMRT1003", err)
	}

	mismatch := cloneRuntimeObjectForTest(provider)
	mismatch.Symbols[0].ParamSlots++
	_, err = SelectMemoryRuntimeV1Provider("linux-x64", []*tobj.Object{
		memoryRuntimeCallerForTest("__tetra_memory_reserve_v1"), mismatch,
	})
	if err == nil || !strings.Contains(err.Error(), "MEMRT1004") {
		t.Fatalf("signature mismatch error = %v, want MEMRT1004", err)
	}

	digestMismatch := cloneRuntimeObjectForTest(provider)
	digestMismatch.Symbols[0].ContractDigest[0] ^= 0xff
	_, err = SelectMemoryRuntimeV1Provider("linux-x64", []*tobj.Object{
		memoryRuntimeCallerForTest("__tetra_memory_reserve_v1"), digestMismatch,
	})
	if err == nil || !strings.Contains(err.Error(), "MEMRT1005") {
		t.Fatalf("digest mismatch error = %v, want MEMRT1005", err)
	}

	duplicate := cloneRuntimeObjectForTest(provider)
	duplicate.Symbols = append(duplicate.Symbols, duplicate.Symbols[0])
	_, err = SelectMemoryRuntimeV1Provider("linux-x64", []*tobj.Object{
		memoryRuntimeCallerForTest("__tetra_memory_reserve_v1"), duplicate,
	})
	if err == nil || !strings.Contains(err.Error(), "MEMRT1006") {
		t.Fatalf("duplicate provider error = %v, want MEMRT1006", err)
	}

	_, err = SelectMemoryRuntimeV1Provider("linux-x64", []*tobj.Object{
		memoryRuntimeCallerForTest("__tetra_memory_future_v9"),
	})
	if err == nil || !strings.Contains(err.Error(), "MEMRT1002") {
		t.Fatalf("unknown prefix error = %v, want MEMRT1002", err)
	}

	_, err = SelectMemoryRuntimeV1Provider("linux-x32", []*tobj.Object{
		memoryRuntimeCallerForTargetForTest("linux-x32", "__tetra_memory_reserve_v1"),
	})
	if err == nil || !strings.Contains(err.Error(), "MEMRT1001") {
		t.Fatalf("unsupported target error = %v, want MEMRT1001", err)
	}
}

func TestExecutionKernelProviderSelectionUsesRuntimeHandle1Closure(t *testing.T) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle1V1,
	)
	if err != nil {
		t.Fatal(err)
	}
	caller := &tobj.Object{
		Target: "linux-x64",
		Module: "execution-kernel-caller",
		Code:   []byte{0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		RequirementProfile: &profile,
	}
	if !ObjectsReferenceExecutionKernelV1([]*tobj.Object{caller}) {
		t.Fatal("RuntimeHandle1 requirement did not select execution kernel")
	}
	selected, err := SelectExecutionKernelV1Provider("linux-x64", []*tobj.Object{caller}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 3 || selected[0] != caller {
		t.Fatalf("selected object count/order = %d", len(selected))
	}
	if err := ValidateExecutionKernelV1Objects(selected[1:]); err != nil {
		t.Fatalf("selected execution-kernel providers: %v", err)
	}
	if _, err := SelectExecutionKernelV1Provider("linux-x32", []*tobj.Object{caller}, nil); err == nil {
		t.Fatal("execution kernel selected for unsupported target")
	}
}

func TestExecutionKernelProviderSelectionRejectsUnknownOrPartialExternalProvider(t *testing.T) {
	unknown := &tobj.Object{
		Target: "linux-x64", Module: "external", Code: []byte{0xc3},
		Symbols: []tobj.Symbol{{
			Name: "__tetra_exec_v1_arbitrary_callback", Section: tobj.SymbolSectionCodeV1,
		}},
	}
	if _, err := SelectExecutionKernelV1Provider("linux-x64", []*tobj.Object{unknown}, nil); err == nil {
		t.Fatal("arbitrary callback/provider prefix accepted")
	}
	providers, err := BuildEmbeddedExecutionKernelV1Objects("linux-x64", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SelectExecutionKernelV1Provider("linux-x64", providers[:1], nil); err == nil {
		t.Fatal("partial external execution-kernel provider accepted")
	}
}

func cloneRuntimeObjectForTest(obj *tobj.Object) *tobj.Object {
	clone := *obj
	clone.Code = append([]byte(nil), obj.Code...)
	clone.RData = append([]byte(nil), obj.RData...)
	clone.Data = append([]byte(nil), obj.Data...)
	clone.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	clone.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	return &clone
}

func memoryRuntimeCallerForTest(symbol string) *tobj.Object {
	return memoryRuntimeCallerForTargetForTest("linux-x64", symbol)
}

func memoryRuntimeCallerForTargetForTest(target, symbol string) *tobj.Object {
	obj := &tobj.Object{
		Target: target,
		Module: "caller",
		Code:   []byte{0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Offset: 0, HasSignature: true, ReturnSlots: 1,
		}},
	}
	if symbol != "" {
		obj.Code = []byte{0xe8, 0, 0, 0, 0, 0xc3}
		obj.Relocs = []tobj.Reloc{{Kind: tobj.RelocCallRel32, At: 1, Name: symbol}}
	}
	return obj
}

func countMemoryRuntimeProvidersForTest(objects []*tobj.Object) int {
	count := 0
	for _, obj := range objects {
		if obj != nil && obj.Module == "__memrt" {
			count++
		}
	}
	return count
}

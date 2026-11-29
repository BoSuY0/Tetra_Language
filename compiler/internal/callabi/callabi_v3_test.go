package callabi

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

const callABIV3TestFunctionDigest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func emptyOwnerTokenContractV3Test(t *testing.T) OwnerTokenABIContractV1 {
	t.Helper()
	contract, err := NewOwnerTokenABIContractV1(nil)
	if err != nil {
		t.Fatalf("NewOwnerTokenABIContractV1: %v", err)
	}
	return contract
}

func TestCallableTypeContractV3IsCanonicalAndIdentitySensitive(t *testing.T) {
	request := CallableTypeContractRequestV3{
		ParamTypes:      []string{"i32", "Task<app.Error>"},
		ParamOwnership:  []string{"borrow", "consume"},
		ReturnType:      "TaskJoinResult<app.Error>",
		ReturnOwnership: "owned",
		ThrowsType:      "",
		Effects:         []string{"privacy", "mem"},
	}
	first, err := DeriveCallableTypeContractDigestV3(request)
	if err != nil {
		t.Fatalf("DeriveCallableTypeContractDigestV3: %v", err)
	}
	reordered := request
	reordered.Effects = []string{"mem", "privacy"}
	second, err := DeriveCallableTypeContractDigestV3(reordered)
	if err != nil {
		t.Fatalf("derive reordered callable: %v", err)
	}
	if first != second {
		t.Fatalf("canonical effect order changed callable identity: %q != %q", first, second)
	}
	changed := request
	changed.ParamOwnership = []string{"borrow", "borrow"}
	third, err := DeriveCallableTypeContractDigestV3(changed)
	if err != nil {
		t.Fatalf("derive changed callable: %v", err)
	}
	if third == first {
		t.Fatalf("callable ownership mutation did not change identity")
	}
	duplicateEffects := request
	duplicateEffects.Effects = []string{"mem", "mem"}
	if _, err := DeriveCallableTypeContractDigestV3(duplicateEffects); err == nil ||
		!strings.Contains(err.Error(), "canonical set") {
		t.Fatalf("duplicate callable effects error = %v", err)
	}
	missingOwnership := request
	missingOwnership.ParamOwnership = missingOwnership.ParamOwnership[:1]
	if _, err := DeriveCallableTypeContractDigestV3(missingOwnership); err == nil ||
		!strings.Contains(err.Error(), "length mismatch") {
		t.Fatalf("callable ownership length error = %v", err)
	}
}

func TestLinuxX64CallABIV3OrdersMemoryBindingAfterSRetBeforeSource(t *testing.T) {
	owners := emptyOwnerTokenContractV3Test(t)
	makeRequest := func(resultSlots int) LinuxX64CallABIRequestV3 {
		return LinuxX64CallABIRequestV3{
			ParamLayouts: []LinuxX64ParamLayoutV2{{
				Mode: LinuxX64ParamInputV2, InputValueSlots: 1,
			}},
			ParamValueSlots:               1,
			ResultValueSlots:              resultSlots,
			OwnerTokens:                   owners,
			RequiresMemDomain:             true,
			LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
		}
	}
	direct, err := DeriveLinuxX64CallABIV3(makeRequest(1))
	if err != nil {
		t.Fatalf("derive register CallABI v3: %v", err)
	}
	if direct.SRetFrame != nil || direct.MemoryDomainSlot != 0 ||
		direct.AllocatorAuthoritySlot != 1 || direct.SourceValueBaseSlot != 2 ||
		direct.PhysicalParamSlots != 3 {
		t.Fatalf("register CallABI v3 hidden order = %#v", direct)
	}

	framed, err := DeriveLinuxX64CallABIV3(makeRequest(11))
	if err != nil {
		t.Fatalf("derive sret CallABI v3: %v", err)
	}
	if framed.SRetFrame == nil || framed.SRetFrame.HiddenParamSlot != 0 ||
		framed.MemoryDomainSlot != 1 || framed.AllocatorAuthoritySlot != 2 ||
		framed.SourceValueBaseSlot != 3 || framed.PhysicalParamSlots != 4 {
		t.Fatalf("sret CallABI v3 hidden order = %#v", framed)
	}
	if err := ValidateLinuxX64CallABIV3(framed); err != nil {
		t.Fatalf("ValidateLinuxX64CallABIV3: %v", err)
	}
}

func TestLinuxX64CallABIV3OrdersRawPointerBoundsBeforeSource(t *testing.T) {
	owners := emptyOwnerTokenContractV3Test(t)
	makeRequest := func(resultSlots int) LinuxX64CallABIRequestV3 {
		return LinuxX64CallABIRequestV3{
			ParamLayouts: []LinuxX64ParamLayoutV2{
				{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
				{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
			},
			ParamValueSlots:               2,
			ResultValueSlots:              resultSlots,
			OwnerTokens:                   owners,
			RequiresMemDomain:             true,
			RawPointerBoundsParams:        []int{0, 1},
			LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
		}
	}
	direct, err := DeriveLinuxX64CallABIV3(makeRequest(1))
	if err != nil {
		t.Fatalf("derive raw-bounds CallABI v3: %v", err)
	}
	wantDirect := []LinuxX64RawPointerBoundsV3{
		{ParamIndex: 0, BaseSlot: 2, UsableSlot: 3},
		{ParamIndex: 1, BaseSlot: 4, UsableSlot: 5},
	}
	if !reflect.DeepEqual(direct.RawPointerBounds, wantDirect) ||
		direct.SourceValueBaseSlot != 6 || direct.PhysicalParamSlots != 8 {
		t.Fatalf("register raw-bounds CallABI v3 = %#v", direct)
	}

	framed, err := DeriveLinuxX64CallABIV3(makeRequest(11))
	if err != nil {
		t.Fatalf("derive sret raw-bounds CallABI v3: %v", err)
	}
	wantFramed := []LinuxX64RawPointerBoundsV3{
		{ParamIndex: 0, BaseSlot: 3, UsableSlot: 4},
		{ParamIndex: 1, BaseSlot: 5, UsableSlot: 6},
	}
	if !reflect.DeepEqual(framed.RawPointerBounds, wantFramed) ||
		framed.SourceValueBaseSlot != 7 || framed.PhysicalParamSlots != 9 {
		t.Fatalf("sret raw-bounds CallABI v3 = %#v", framed)
	}
	if err := ValidateLinuxX64CallABIV3(framed); err != nil {
		t.Fatalf("ValidateLinuxX64CallABIV3 raw bounds: %v", err)
	}
	tampered := framed
	tampered.RawPointerBounds = append(
		[]LinuxX64RawPointerBoundsV3(nil),
		framed.RawPointerBounds...,
	)
	tampered.RawPointerBounds[0].BaseSlot++
	if err := ValidateLinuxX64CallABIV3(tampered); err == nil {
		t.Fatal("raw pointer bounds slot tamper was accepted")
	}
}

func TestLinuxX64CallABIV3OrdersPrivacyAfterRawBoundsBeforeSource(t *testing.T) {
	owners := emptyOwnerTokenContractV3Test(t)
	makeRequest := func(resultSlots int) LinuxX64CallABIRequestV3 {
		return LinuxX64CallABIRequestV3{
			ParamLayouts: []LinuxX64ParamLayoutV2{{
				Mode: LinuxX64ParamInputV2, InputValueSlots: 1,
			}},
			ParamValueSlots:               1,
			ResultValueSlots:              resultSlots,
			OwnerTokens:                   owners,
			RequiresMemDomain:             true,
			RequiresPrivacyContext:        true,
			RawPointerBoundsParams:        []int{0},
			LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
		}
	}
	direct, err := DeriveLinuxX64CallABIV3(makeRequest(1))
	if err != nil {
		t.Fatal(err)
	}
	if direct.PrivacyContextBaseSlot != 4 ||
		direct.PrivacyContextSlotCount != LinuxX64PrivacyContextSlotCountV3 ||
		direct.SourceValueBaseSlot != 12 || direct.PhysicalParamSlots != 13 ||
		direct.PrivacyCallABIContract != PrivacyCallABIContractDigestV1 {
		t.Fatalf("direct privacy CallABI = %#v", direct)
	}
	framed, err := DeriveLinuxX64CallABIV3(makeRequest(11))
	if err != nil {
		t.Fatal(err)
	}
	if framed.PrivacyContextBaseSlot != 5 || framed.SourceValueBaseSlot != 13 ||
		framed.PhysicalParamSlots != 14 {
		t.Fatalf("framed privacy CallABI = %#v", framed)
	}
	if err := ValidateLinuxX64CallABIV3(framed); err != nil {
		t.Fatalf("ValidateLinuxX64CallABIV3 privacy: %v", err)
	}
	tampered := framed
	tampered.PrivacyContextBaseSlot++
	if err := ValidateLinuxX64CallABIV3(tampered); err == nil {
		t.Fatal("privacy context slot substitution was accepted")
	}
}

func TestPrivacyCallContextV1AuthenticatesAllEightSlots(t *testing.T) {
	context := PrivacyCallContextV1{
		DescriptorHandle:       3<<32 | 5,
		RegistryHandle:         PrivacyRegistryHandleV1,
		RegistryGeneration:     3,
		Ordinal:                4,
		DescriptorDigestQwords: [4]uint64{1, 2, 3, 4},
	}
	if err := AuthenticatePrivacyCallContextV1(context, context); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*PrivacyCallContextV1){
		"descriptor": func(value *PrivacyCallContextV1) { value.DescriptorHandle++ },
		"registry":   func(value *PrivacyCallContextV1) { value.RegistryHandle++ },
		"generation": func(value *PrivacyCallContextV1) { value.RegistryGeneration++ },
		"ordinal":    func(value *PrivacyCallContextV1) { value.Ordinal++ },
		"digest":     func(value *PrivacyCallContextV1) { value.DescriptorDigestQwords[2]++ },
	} {
		t.Run(name, func(t *testing.T) {
			tampered := context
			mutate(&tampered)
			if err := AuthenticatePrivacyCallContextV1(context, tampered); err == nil {
				t.Fatal("tampered privacy context was accepted")
			}
		})
	}
}

func TestLinuxX64CallABIV3BindsRawPointerLeafIdentity(t *testing.T) {
	abi, err := DeriveLinuxX64CallABIV3(LinuxX64CallABIRequestV3{
		ParamLayouts: []LinuxX64ParamLayoutV2{{
			Mode: LinuxX64ParamInputV2, InputValueSlots: 3,
		}},
		ParamValueSlots:   3,
		OwnerTokens:       emptyOwnerTokenContractV3Test(t),
		RequiresMemDomain: true,
		RawPointerBoundsLeaves: []LinuxX64RawPointerParamV3{
			{ParamIndex: 0, ValueSlot: 1},
			{ParamIndex: 0, ValueSlot: 2},
		},
		LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
	})
	if err != nil {
		t.Fatalf("derive raw pointer leaf CallABI v3: %v", err)
	}
	want := []LinuxX64RawPointerBoundsV3{
		{ParamIndex: 0, ValueSlot: 1, BaseSlot: 2, UsableSlot: 3},
		{ParamIndex: 0, ValueSlot: 2, BaseSlot: 4, UsableSlot: 5},
	}
	if !reflect.DeepEqual(abi.RawPointerBounds, want) {
		t.Fatalf("raw pointer leaf identities = %#v, want %#v", abi.RawPointerBounds, want)
	}
	tampered := abi
	tampered.RawPointerBounds = append(
		[]LinuxX64RawPointerBoundsV3(nil),
		abi.RawPointerBounds...,
	)
	tampered.RawPointerBounds[0].ValueSlot++
	if err := ValidateLinuxX64CallABIV3(tampered); err == nil {
		t.Fatal("raw pointer leaf identity tamper was accepted")
	}
}

func TestLinuxX64CallABIV3RejectsNoncanonicalRawPointerBoundsParams(t *testing.T) {
	request := LinuxX64CallABIRequestV3{
		ParamLayouts: []LinuxX64ParamLayoutV2{
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
		},
		ParamValueSlots:               2,
		OwnerTokens:                   emptyOwnerTokenContractV3Test(t),
		RequiresMemDomain:             true,
		RawPointerBoundsParams:        []int{1, 0},
		LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
	}
	if _, err := DeriveLinuxX64CallABIV3(request); err == nil ||
		!strings.Contains(err.Error(), "canonical set") {
		t.Fatalf("noncanonical raw bounds parameter error = %v", err)
	}
	request.RawPointerBoundsParams = []int{2}
	if _, err := DeriveLinuxX64CallABIV3(request); err == nil ||
		!strings.Contains(err.Error(), "out of range") {
		t.Fatalf("out-of-range raw bounds parameter error = %v", err)
	}
	request.RawPointerBoundsParams = []int{0}
	request.RequiresMemDomain = false
	if _, err := DeriveLinuxX64CallABIV3(request); err == nil ||
		!strings.Contains(err.Error(), "require a memory domain") {
		t.Fatalf("unbound raw bounds parameter error = %v", err)
	}
}

func TestLinuxX64CallABIV3MemoryPairHonorsPhysicalSlotBound(t *testing.T) {
	owners := emptyOwnerTokenContractV3Test(t)
	request := LinuxX64CallABIRequestV3{
		ParamLayouts: []LinuxX64ParamLayoutV2{{
			Mode:            LinuxX64ParamInputV2,
			InputValueSlots: LinuxX64PhysicalParamSlotLimitV2 - 2,
		}},
		ParamValueSlots:               LinuxX64PhysicalParamSlotLimitV2 - 2,
		OwnerTokens:                   owners,
		RequiresMemDomain:             true,
		LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
	}
	atLimit, err := DeriveLinuxX64CallABIV3(request)
	if err != nil {
		t.Fatalf("derive CallABI v3 at physical bound: %v", err)
	}
	if atLimit.PhysicalParamSlots != LinuxX64PhysicalParamSlotLimitV2 {
		t.Fatalf(
			"physical params = %d, want %d",
			atLimit.PhysicalParamSlots,
			LinuxX64PhysicalParamSlotLimitV2,
		)
	}
	request.ParamLayouts[0].InputValueSlots++
	request.ParamValueSlots++
	if _, err := DeriveLinuxX64CallABIV3(request); err == nil ||
		!strings.Contains(err.Error(), "physical parameter slots") ||
		!strings.Contains(err.Error(), "hard limit") {
		t.Fatalf("CallABI v3 physical bound error = %v", err)
	}
}

func TestLinuxX64CallABIV3RejectsLogicalAndPhysicalIdentityTamper(t *testing.T) {
	owners := emptyOwnerTokenContractV3Test(t)
	abi, err := DeriveLinuxX64CallABIV3(LinuxX64CallABIRequestV3{
		OwnerTokens:                   owners,
		RequiresMemDomain:             true,
		LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
	})
	if err != nil {
		t.Fatalf("DeriveLinuxX64CallABIV3: %v", err)
	}
	withoutMemory, err := DeriveLogicalCallABIDigestV3(LogicalCallABIRequestV3{
		FunctionContractDigest: callABIV3TestFunctionDigest,
		RequiresMemDomain:      false,
	})
	if err != nil {
		t.Fatalf("DeriveLogicalCallABIDigestV3: %v", err)
	}
	if withoutMemory == abi.LogicalDigest || abi.LogicalDigest == abi.PhysicalDigest ||
		abi.Digest != abi.PhysicalDigest {
		t.Fatalf("CallABI v3 digest namespaces = %#v", abi)
	}

	tamperedLogical := abi
	tamperedLogical.LogicalDigest = withoutMemory
	if err := ValidateLinuxX64CallABIV3(tamperedLogical); err == nil {
		t.Fatalf("logical identity tamper was accepted")
	}
	tamperedPhysical := abi
	tamperedPhysical.PhysicalDigest = "sha256:" + strings.Repeat("0", 64)
	tamperedPhysical.Digest = tamperedPhysical.PhysicalDigest
	if err := ValidateLinuxX64CallABIV3(tamperedPhysical); err == nil {
		t.Fatalf("physical identity tamper was accepted")
	}
	if _, err := DeriveLogicalCallABIDigestV3(LogicalCallABIRequestV3{
		FunctionContractDigest: "not-a-digest",
	}); err == nil {
		t.Fatalf("malformed semantic function identity was accepted")
	}
}

func TestIRMemoryCallABIV3BindingRejectsIdentityAndSlotSubstitution(t *testing.T) {
	fn := ir.IRFunc{
		Name:                    "app.sum",
		ParamSlots:              4,
		RequiresCallABIDigest:   true,
		CallABIDigest:           "sha256:" + strings.Repeat("a", 64),
		LogicalCallABIDigest:    "sha256:" + strings.Repeat("b", 64),
		RequiresMemDomain:       true,
		MemoryDomainLocal:       0,
		AllocatorAuthorityLocal: 1,
		SourceValueBaseLocal:    2,
	}
	if base, err := IRFunctionSourceValueBaseV3(fn); err != nil || base != 2 {
		t.Fatalf("IR CallABI v3 source base = %d err=%v, want 2", base, err)
	}
	call := ir.IRInstr{
		Kind:                    ir.IRCall,
		Name:                    "app.consume",
		ArgSlots:                2,
		CallABIDigest:           "sha256:" + strings.Repeat("c", 64),
		LogicalCallABIDigest:    "sha256:" + strings.Repeat("d", 64),
		RequiresMemDomain:       true,
		MemoryDomainLocal:       0,
		AllocatorAuthorityLocal: 1,
	}
	if err := ValidateIRCallMemoryBindingV3(fn, call); err != nil {
		t.Fatalf("ValidateIRCallMemoryBindingV3: %v", err)
	}

	tamperedFn := fn
	tamperedFn.CallABIDigest = tamperedFn.LogicalCallABIDigest
	if _, err := IRFunctionSourceValueBaseV3(tamperedFn); err == nil {
		t.Fatalf("physical/logical function digest substitution was accepted")
	}
	tamperedFn = fn
	tamperedFn.MemoryDomainLocal, tamperedFn.AllocatorAuthorityLocal = 1, 0
	if _, err := IRFunctionSourceValueBaseV3(tamperedFn); err == nil {
		t.Fatalf("swapped function memory binding was accepted")
	}
	tamperedFn = fn
	tamperedFn.SourceValueBaseLocal = 3
	if _, err := IRFunctionSourceValueBaseV3(tamperedFn); err == nil {
		t.Fatalf("noncanonical hidden source prefix was accepted")
	}
	tamperedCall := call
	tamperedCall.CallABIDigest = tamperedCall.LogicalCallABIDigest
	if err := ValidateIRCallMemoryBindingV3(fn, tamperedCall); err == nil {
		t.Fatalf("physical/logical call digest substitution was accepted")
	}
	tamperedCall = call
	tamperedCall.AllocatorAuthorityLocal = 0
	if err := ValidateIRCallMemoryBindingV3(fn, tamperedCall); err == nil {
		t.Fatalf("call binding slot substitution was accepted")
	}
}

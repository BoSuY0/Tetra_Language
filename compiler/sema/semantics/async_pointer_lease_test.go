package semantics

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/runtime/runtimeabi"
)

const asyncPointerLeaseMainV4 = "\nfunc main() -> Int\nuses alloc, capability, mem:\n" +
	"    return fallback()\n"

func asyncPointerLeasePackV4(t *testing.T, pack string) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "examples/services/microservices", pack))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func asyncPointerLeaseCheckedV4(t *testing.T, source string) *CheckedProgram {
	t.Helper()
	return checkedAsyncNativeAdmissionV3(t, source+asyncPointerLeaseMainV4, false)
}

const (
	asyncPointerLeaseThrowPackV4 = "compiler_async_throw_memory_ptr_pack/lib/" +
		"async_throw_memory.tetra"
	asyncPointerLeaseOptionalPackV4 = "compiler_async_optional_memory_ptr_pack/lib/" +
		"async_optional_memory.tetra"
	asyncPointerLeaseGenericPackV4 = "compiler_async_generic_memory_ptr_pack/lib/" +
		"async_generic_memory.tetra"
	asyncPointerLeaseEnumPackV4 = "compiler_async_enum_memory_ptr_pack/lib/" +
		"async_enum_memory.tetra"
	asyncPointerLeaseMemoryPackV4 = "compiler_async_memory_pack/lib/async_memory.tetra"
)

type asyncPointerLeaseRowV4 struct {
	set     int
	pack    string
	root    string
	carrier string
	offset  uint64
	size    int
	throws  bool
}

func asyncPointerLeaseRowsV4() []asyncPointerLeaseRowV4 {
	return []asyncPointerLeaseRowV4{
		{19, asyncPointerLeaseThrowPackV4, "lib.async_throw_memory.load_local",
			runtimeabi.AsyncPointerCarrierDirectV4, 4, 104, true},
		{20, asyncPointerLeaseOptionalPackV4, "lib.async_optional_memory.load_optional_local",
			runtimeabi.AsyncPointerCarrierOptionalV4, 0, 112, false},
		{20, asyncPointerLeaseOptionalPackV4,
			"lib.async_optional_memory.load_throw_optional_local",
			runtimeabi.AsyncPointerCarrierOptionalV4, 0, 112, true},
		{21, asyncPointerLeaseGenericPackV4, "lib.async_generic_memory.load_generic_local",
			runtimeabi.AsyncPointerCarrierGenericV4, 0, 104, false},
		{21, asyncPointerLeaseGenericPackV4,
			"lib.async_generic_memory.load_throw_generic_local",
			runtimeabi.AsyncPointerCarrierGenericV4, 0, 104, true},
		{22, asyncPointerLeaseEnumPackV4, "lib.async_enum_memory.load_route_local",
			runtimeabi.AsyncPointerCarrierRouteV4, 0, 112, false},
		{22, asyncPointerLeaseEnumPackV4, "lib.async_enum_memory.load_throw_route_local",
			runtimeabi.AsyncPointerCarrierRouteV4, 0, 112, true},
	}
}

func TestAsyncPointerLeaseV4CertifiesSetsNineteenToTwentyTwo(t *testing.T) {
	programs := map[string]*CheckedProgram{}
	certified := map[int]int{}
	for _, row := range asyncPointerLeaseRowsV4() {
		checked := programs[row.pack]
		if checked == nil {
			checked = asyncPointerLeaseCheckedV4(t, asyncPointerLeasePackV4(t, row.pack))
			programs[row.pack] = checked
		}
		certificate, refusal := BuildAsyncPointerLeaseCertificateV4(checked, row.root)
		if refusal != nil {
			t.Fatalf("set %d %s refused: %v", row.set, row.root, refusal)
		}
		wantFlags := runtimeabi.AsyncPointerLeaseFlagReadV4 |
			runtimeabi.AsyncPointerLeaseFlagResultTransferV4
		switch {
		case certificate.Status != "UNSELECTED_CONTRACT" || certificate.Selection != "NONE":
			t.Fatalf("%s status/selection = %s/%s", row.root, certificate.Status,
				certificate.Selection)
		case certificate.PredecessorCode != "ASYNCV3P1109":
			t.Fatalf("%s predecessor = %s", row.root, certificate.PredecessorCode)
		case certificate.Carrier.Kind != row.carrier || certificate.Carrier.Size != row.size:
			t.Fatalf("%s carrier = %s/%d, want %s/%d", row.root, certificate.Carrier.Kind,
				certificate.Carrier.Size, row.carrier, row.size)
		case certificate.OffsetBytes != row.offset || certificate.LimitOffsetExclusive != 8 ||
			certificate.RequiredUsableBytes != 8:
			t.Fatalf("%s bounds = %d..%d", row.root, certificate.OffsetBytes,
				certificate.LimitOffsetExclusive)
		case certificate.AccessFlags != wantFlags:
			t.Fatalf("%s flags = %d", row.root, certificate.AccessFlags)
		case certificate.SourceParamName != "base" || certificate.SourceParamIndex != 0 ||
			certificate.SourceFlatSlot != 0 || certificate.TargetParamIndex != 0:
			t.Fatalf("%s source = %s/%d/%d/%d", row.root, certificate.SourceParamName,
				certificate.SourceParamIndex, certificate.SourceFlatSlot,
				certificate.TargetParamIndex)
		case certificate.TargetThrows != row.throws || certificate.CapabilityParam != "memory_cap":
			t.Fatalf("%s throws/cap = %v/%s", row.root, certificate.TargetThrows,
				certificate.CapabilityParam)
		case !strings.HasPrefix(certificate.Digest, "sha256:"):
			t.Fatalf("%s digest = %q", row.root, certificate.Digest)
		}
		if err := ValidateAsyncPointerLeaseCertificateV4(checked, certificate); err != nil {
			t.Fatalf("%s validate: %v", row.root, err)
		}
		again, refusal := BuildAsyncPointerLeaseCertificateV4(checked, row.root)
		if refusal != nil || !reflect.DeepEqual(again, certificate) {
			t.Fatalf("%s certificate is not deterministic", row.root)
		}
		certified[row.set]++
	}
	if !reflect.DeepEqual(certified, map[int]int{19: 1, 20: 2, 21: 2, 22: 2}) {
		t.Fatalf("certified sets = %v", certified)
	}

	memory := asyncPointerLeaseCheckedV4(t,
		asyncPointerLeasePackV4(t, asyncPointerLeaseMemoryPackV4))
	_, refusal := BuildAsyncPointerLeaseCertificateV4(memory, "lib.async_memory.relay_sum")
	if refusal == nil || refusal.Code != AsyncPointerLeaseRefusalInoutPrerequisiteV4 ||
		refusal.PredecessorCode != "ASYNCV3P1110" ||
		!strings.Contains(refusal.Reason, "corpus_prerequisite_only=18") {
		t.Fatalf("set 18 relay_sum refusal = %+v", refusal)
	}
	t.Logf("certified %v; set 18 refused with %s", certified, refusal.Code)
}

func TestAsyncPointerLeaseV4RefusesUnprovedPointers(t *testing.T) {
	throwPack := asyncPointerLeasePackV4(t, asyncPointerLeaseThrowPackV4)
	const awaitLine = "    let cell: ptr = try await derive(base, 4, memory_cap, false)\n"
	const loadLine = "        return core.load_i32(cell, memory_cap)\n"
	const failLine = "    if fail:\n        throw MemoryAsyncErr.failed\n" +
		"    unsafe:\n        return core.ptr_add(base, offset, memory_cap)\n"
	const loadBlock = awaitLine + "    unsafe:\n" + loadLine
	for _, required := range []string{awaitLine, loadBlock, failLine} {
		if strings.Count(throwPack, required) != 1 {
			t.Fatalf("throw pack fixture lost %q", required)
		}
	}
	root := "lib.async_throw_memory.load_local"
	cases := []struct {
		name    string
		old     string
		new     string
		code    string
		subject string
	}{
		{"alias", loadLine, "        let alias: ptr = cell\n" +
			"        return core.load_i32(alias, memory_cap)\n",
			AsyncPointerLeaseRefusalEscapeV4, "let:alias"},
		{"compare", loadLine, "        if cell == base:\n            return 3\n" + loadLine,
			AsyncPointerLeaseRefusalEscapeV4, "if"},
		{"source_after_await", loadLine, "        return core.load_i32(base, memory_cap)\n",
			AsyncPointerLeaseRefusalSourceV4, "core.load_i32"},
		{"source_alias", awaitLine, "    let alias: ptr = base\n" +
			strings.Replace(awaitLine, "derive(base,", "derive(alias,", 1),
			AsyncPointerLeaseRefusalSourceV4, "await:base"},
		{"negative_offset", loadLine,
			"        let back: ptr = core.ptr_add(cell, -4, memory_cap)\n" +
				"        return core.load_i32(back, memory_cap)\n",
			AsyncPointerLeaseRefusalBoundsV4, "let:back"},
		{"non_literal_offset", awaitLine, "    let step: Int = 4\n" +
			strings.Replace(awaitLine, "base, 4,", "base, step,", 1),
			AsyncPointerLeaseRefusalBoundsV4, "target:ptr_add"},
		{"stored_capability", awaitLine, "    let kept: cap.mem = memory_cap\n" + awaitLine,
			AsyncPointerLeaseRefusalCapabilityStorageV4, "let:kept"},
		{"missing_access", loadLine, "        return 7\n",
			AsyncPointerLeaseRefusalBoundsV4, "uses"},
		{"disagreeing_paths", failLine, "    if fail:\n        return base\n" +
			"    unsafe:\n        return core.ptr_add(base, offset, memory_cap)\n",
			AsyncPointerLeaseRefusalDerivationV4, "target:" + "lib.async_throw_memory.derive"},
		{"second_await", loadLine, "        let again: ptr = try await derive(base, 4, " +
			"memory_cap, false)\n" + loadLine,
			AsyncPointerLeaseRefusalSecondLeaseV4, "await"},
	}
	counts := map[string]int{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			old, replacement := tc.old, tc.new
			if old == loadLine {
				old, replacement = loadBlock, awaitLine+"    unsafe:\n"+replacement
			}
			source := strings.Replace(throwPack, old, replacement, 1)
			checked := asyncPointerLeaseCheckedV4(t, source)
			_, refusal := BuildAsyncPointerLeaseCertificateV4(checked, root)
			if refusal == nil {
				t.Fatalf("%s certified an unproved pointer", tc.name)
			}
			if refusal.Code != tc.code || refusal.Subject != tc.subject {
				t.Fatalf("%s refusal = %s at %s (%s), want %s at %s", tc.name, refusal.Code,
					refusal.Subject, refusal.Reason, tc.code, tc.subject)
			}
			if !strings.Contains(refusal.Error(), refusal.Code) {
				t.Fatalf("%s refusal text lacks its code", tc.name)
			}
			counts[refusal.Code]++
		})
	}

	scope := []struct {
		pack string
		root string
	}{
		{asyncPointerLeaseThrowPackV4, "lib.async_throw_memory.relay_int"},
		{asyncPointerLeaseThrowPackV4, "lib.async_throw_memory.derive"},
		{asyncPointerLeaseEnumPackV4, "lib.async_enum_memory.relay_int_route"},
		{asyncPointerLeaseGenericPackV4, "lib.async_generic_memory.relay_int"},
		{asyncPointerLeaseOptionalPackV4, "lib.async_optional_memory.maybe_base"},
	}
	for _, item := range scope {
		checked := asyncPointerLeaseCheckedV4(t, asyncPointerLeasePackV4(t, item.pack))
		_, refusal := BuildAsyncPointerLeaseCertificateV4(checked, item.root)
		if refusal == nil || refusal.Code != AsyncPointerLeaseRefusalScopeV4 {
			t.Fatalf("%s scope refusal = %+v", item.root, refusal)
		}
		counts[refusal.Code]++
	}
	if _, refusal := BuildAsyncPointerLeaseCertificateV4(nil, root); refusal == nil ||
		refusal.Code != AsyncPointerLeaseRefusalPredecessorV4 {
		t.Fatalf("nil checked refusal = %+v", refusal)
	}
	counts[AsyncPointerLeaseRefusalPredecessorV4]++
	t.Logf("refused %d unproved roots: %v", len(cases)+len(scope)+1, counts)
}

func TestAsyncPointerLeaseV4RejectsCertificateMutations(t *testing.T) {
	checked := asyncPointerLeaseCheckedV4(t,
		asyncPointerLeasePackV4(t, asyncPointerLeaseEnumPackV4))
	certificate, refusal := BuildAsyncPointerLeaseCertificateV4(checked,
		"lib.async_enum_memory.load_throw_route_local")
	if refusal != nil {
		t.Fatal(refusal)
	}
	rejected, total := 0, 0
	reject := func(name string, mutate func(*AsyncPointerLeaseCertificateV4), restamp bool) {
		t.Helper()
		mutant := certificate
		mutant.Uses = append([]AsyncPointerLeaseUseV4(nil), certificate.Uses...)
		mutate(&mutant)
		if restamp {
			digest, err := asyncPointerLeaseCertificateDigestV4(mutant)
			if err != nil {
				t.Fatal(err)
			}
			mutant.Digest = digest
		}
		total++
		if err := ValidateAsyncPointerLeaseCertificateV4(checked, mutant); err == nil {
			t.Errorf("mutation %s was accepted", name)
			return
		}
		rejected++
	}
	value := reflect.ValueOf(certificate)
	for index := 0; index < value.NumField(); index++ {
		field := value.Type().Field(index)
		for _, restamp := range []bool{false, true} {
			if field.Name == "Digest" && restamp {
				continue
			}
			reject(field.Name, func(mutant *AsyncPointerLeaseCertificateV4) {
				target := reflect.ValueOf(mutant).Elem().Field(index)
				switch target.Kind() {
				case reflect.String:
					target.SetString(target.String() + "x")
				case reflect.Int:
					target.SetInt(target.Int() + 1)
				case reflect.Uint32, reflect.Uint64:
					target.SetUint(target.Uint() ^ 2)
				case reflect.Bool:
					target.SetBool(!target.Bool())
				case reflect.Slice:
					mutant.Uses = mutant.Uses[:len(mutant.Uses)-1]
				case reflect.Struct:
					mutant.Carrier.Size += 8
				default:
					t.Fatalf("field %s kind %s has no mutation", field.Name, target.Kind())
				}
			}, restamp)
		}
	}
	for index := range certificate.Uses {
		for _, restamp := range []bool{false, true} {
			reject("use_start", func(mutant *AsyncPointerLeaseCertificateV4) {
				mutant.Uses[index].AccessStart++
			}, restamp)
			reject("use_kind", func(mutant *AsyncPointerLeaseCertificateV4) {
				mutant.Uses[index].Kind += "x"
			}, restamp)
		}
	}
	for _, restamp := range []bool{false, true} {
		reject("widen_limit", func(mutant *AsyncPointerLeaseCertificateV4) {
			mutant.LimitOffsetExclusive, mutant.RequiredUsableBytes = 16, 16
		}, restamp)
		reject("overflowing_use", func(mutant *AsyncPointerLeaseCertificateV4) {
			mutant.Uses = append(mutant.Uses, AsyncPointerLeaseUseV4{
				Kind: AsyncPointerLeaseUseReadV4, Source: "overflow",
				AccessStart: ^uint64(0) - 4, Width: 10,
			})
		}, restamp)
		reject("drop_transfer_flag", func(mutant *AsyncPointerLeaseCertificateV4) {
			mutant.AccessFlags &^= runtimeabi.AsyncPointerLeaseFlagResultTransferV4
		}, restamp)
		reject("selected", func(mutant *AsyncPointerLeaseCertificateV4) {
			mutant.Selection = "ASYNC_POINTER_LEASE_V4"
		}, restamp)
	}
	// The exact replay above already refuses an overflowing use; the integrity
	// check that lowering relies on must refuse it on its own, without wrapping.
	overflow := certificate
	overflow.Uses = append(append([]AsyncPointerLeaseUseV4(nil), certificate.Uses...),
		AsyncPointerLeaseUseV4{Kind: AsyncPointerLeaseUseReadV4, Source: "overflow",
			AccessStart: ^uint64(0) - 4, Width: certificate.LimitOffsetExclusive + 2})
	digest, err := asyncPointerLeaseCertificateDigestV4(overflow)
	if err != nil {
		t.Fatal(err)
	}
	overflow.Digest = digest
	total++
	if err := VerifyAsyncPointerLeaseCertificateIntegrityV4(overflow); err == nil {
		t.Errorf("integrity check accepted an overflowing use")
	} else {
		rejected++
	}
	if rejected != total {
		t.Fatalf("rejected %d of %d certificate mutations", rejected, total)
	}
	t.Logf("rejected %d certificate mutations", rejected)
}

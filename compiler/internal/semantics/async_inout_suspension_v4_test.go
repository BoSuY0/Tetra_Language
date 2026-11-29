package semantics

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

const asyncInoutSetEighteenRootV4 = "lib.async_memory.relay_sum"

func asyncInoutCheckedV4(t *testing.T, extra string) *CheckedProgram {
	t.Helper()
	pack := asyncPointerLeasePackV4(t, asyncPointerLeaseMemoryPackV4)
	return asyncPointerLeaseCheckedV4(t, pack+extra)
}

func asyncInoutCertificateV4(t *testing.T) (*CheckedProgram, AsyncInoutSuspensionCertificateV4) {
	t.Helper()
	checked := asyncInoutCheckedV4(t, "")
	certificate, refusal := BuildAsyncInoutSuspensionCertificateV4(checked,
		asyncInoutSetEighteenRootV4)
	if refusal != nil {
		t.Fatalf("set 18 refused: %v", refusal)
	}
	return checked, certificate
}

func TestAsyncInoutSuspensionV4CertifiesSetEighteen(t *testing.T) {
	checked, certificate := asyncInoutCertificateV4(t)
	if err := ValidateAsyncInoutSuspensionCertificateV4(checked, certificate); err != nil {
		t.Fatal(err)
	}
	again, refusal := BuildAsyncInoutSuspensionCertificateV4(checked, asyncInoutSetEighteenRootV4)
	if refusal != nil || !reflect.DeepEqual(again, certificate) {
		t.Fatal("certificate is not deterministic")
	}
	facts := 0
	value := reflect.ValueOf(certificate)
	for index := 0; index < value.NumField(); index++ {
		if value.Field(index).Kind() == reflect.Struct {
			facts++
		}
	}
	switch {
	case facts != 8:
		t.Fatalf("facts = %d, want 8", facts)
	case certificate.Status != "UNSELECTED_CONTRACT" || certificate.Selection != "NONE":
		t.Fatalf("status/selection = %s/%s", certificate.Status, certificate.Selection)
	case certificate.PredecessorCode != "ASYNCV3P1110":
		t.Fatalf("predecessor = %s", certificate.PredecessorCode)
	case len(certificate.Call.Awaits) != 2 ||
		certificate.Call.Awaits[0].Target != "lib.async_memory.read_offset" ||
		certificate.Call.Awaits[1].Target != "lib.async_memory.read_offset":
		t.Fatalf("awaits = %+v", certificate.Call.Awaits)
	case certificate.Slot.ParamName != "out" || certificate.Slot.ParamIndex != 3 ||
		certificate.Slot.FlatSlot != 3 || certificate.Slot.ValueBytes != 8:
		t.Fatalf("slot = %+v", certificate.Slot)
	case certificate.Shadow.FrameSlotBytes != 136 || certificate.Shadow.TokenOffset != 136 ||
		certificate.Shadow.OwnerTokenCount != 0:
		t.Fatalf("shadow = %+v", certificate.Shadow)
	case certificate.Shadow.ShadowWrites != 1 || certificate.Shadow.ShadowReads != 1 ||
		certificate.Terminal.WritebackSites != 1:
		t.Fatalf("shadow uses = %+v", certificate.Access.Uses)
	case len(certificate.Carrier.PointerLeaves) != 2:
		t.Fatalf("pointer leaves = %d", len(certificate.Carrier.PointerLeaves))
	case certificate.Carrier.CapabilityParam != "memory_cap":
		t.Fatalf("capability = %s", certificate.Carrier.CapabilityParam)
	}
	for index, leaf := range certificate.Carrier.PointerLeaves {
		want := []string{"left_base", "right_base"}[index]
		if leaf.ParamName != want || leaf.ParamIndex != index || leaf.FlatSlot != index ||
			leaf.AwaitOrdinal != index+1 || leaf.OffsetBytes != 0 ||
			leaf.LimitOffsetExclusive != 8 || leaf.RequiredUsableBytes != 8 ||
			leaf.AccessFlags != runtimeabi.AsyncPointerLeaseFlagReadV4 ||
			!reflect.DeepEqual(leaf.Accesses, []AsyncInoutPointerAccessV4{{4, 4}}) {
			t.Fatalf("leaf %d = %+v", index, leaf)
		}
	}
	for _, forbidden := range AsyncInoutSuspensionChildFrameForbiddenV4 {
		if !asyncInoutContainsV4(certificate.Shadow.ChildFrameForbidden, forbidden) {
			t.Fatalf("child frame forbidden list lacks %s", forbidden)
		}
	}
	if certificate.Carrier.CapabilityRule != AsyncInoutSuspensionCapabilityRuleV4 {
		t.Fatal("cap.mem is not rematerialized per segment")
	}
	t.Logf("set 18 certified: %d facts, %d pointer leaves, slot %d bytes, digest %s",
		facts, len(certificate.Carrier.PointerLeaves), certificate.Shadow.FrameSlotBytes,
		certificate.Digest)
}

func asyncInoutContainsV4(items []string, item string) bool {
	for _, candidate := range items {
		if candidate == item {
			return true
		}
	}
	return false
}

const asyncInoutHeadV4 = "\nasync func %s(left_base: ptr, right_base: ptr, " +
	"memory_cap: cap.mem, out: inout Int) -> Int\nuses mem:\n"

func asyncInoutVariantV4(name, body string) string {
	return fmt.Sprintf(asyncInoutHeadV4, name) + body
}

func TestAsyncInoutSuspensionV4RefusesUnprovedInout(t *testing.T) {
	const left = "    let left: Int = await read_offset(left_base, 4, memory_cap)\n"
	const right = "    let right: Int = await read_offset(right_base, 4, memory_cap)\n"
	const tail = "    out = left + right\n    return out\n"
	helpers := "\nasync func bump(out: inout Int) -> Int:\n    out = 1\n    return 1\n" +
		"\nasync func flag(x: Int) -> Bool:\n    return x > 0\n"
	cases := []struct {
		name   string
		source string
		code   string
	}{
		{"inout_bool", "\nasync func v_inout_bool(left_base: ptr, memory_cap: cap.mem, " +
			"out: inout Bool) -> Int\nuses mem:\n" + left + "    out = left > 0\n" +
			"    return left\n", AsyncInoutSuspensionRefusalInoutTypeV4},
		{"second_inout", "\nasync func v_second_inout(left_base: ptr, memory_cap: cap.mem, " +
			"out: inout Int, more: inout Int) -> Int\nuses mem:\n" + left +
			"    out = left\n    more = left\n    return left\n",
			AsyncInoutSuspensionRefusalSecondInoutV4},
		{"nested_inout", asyncInoutVariantV4("v_nested_inout", left+
			"    let again: Int = await bump(out)\n    out = left\n    return left\n"),
			AsyncInoutSuspensionRefusalNestedInoutV4},
		{"read_before_await", asyncInoutVariantV4("v_read_before_await",
			"    let seed: Int = out\n"+left+right+"    out = left + right + seed\n"+
				"    return left\n"), AsyncInoutSuspensionRefusalAccessV4},
		{"await_argument", asyncInoutVariantV4("v_await_argument", left+
			"    let right: Int = await read_offset(right_base, out, memory_cap)\n"+tail),
			AsyncInoutSuspensionRefusalAccessV4},
		{"write_between_awaits", asyncInoutVariantV4("v_write_between_awaits",
			left+"    out = left\n"+right+"    return right\n"),
			AsyncInoutSuspensionRefusalAccessV4},
		{"missing_writeback", asyncInoutVariantV4("v_missing_writeback",
			left+right+"    return left + right\n"), AsyncInoutSuspensionRefusalWritebackV4},
		{"duplicate_writeback", asyncInoutVariantV4("v_duplicate_writeback",
			left+right+"    out = left\n"+tail), AsyncInoutSuspensionRefusalWritebackV4},
		{"self_read_writeback", asyncInoutVariantV4("v_self_read_writeback",
			left+right+"    out = out + left + right\n    return out\n"),
			AsyncInoutSuspensionRefusalWritebackV4},
		{"stored_capability", asyncInoutVariantV4("v_stored_capability",
			"    let kept: cap.mem = memory_cap\n"+left+right+tail),
			AsyncInoutSuspensionRefusalCapabilityV4},
		{"second_pointer_lease", asyncInoutVariantV4("v_second_pointer_lease", left+
			"    let right: Int = await read_offset(left_base, 4, memory_cap)\n"+tail),
			AsyncInoutSuspensionRefusalPointerLeafV4},
		{"pointer_write", asyncInoutVariantV4("v_pointer_write", left+
			"    let right: Int = await write_then_read(right_base, 4, 7, memory_cap)\n"+tail),
			AsyncInoutSuspensionRefusalPointerLeafV4},
		{"pointer_escape", asyncInoutVariantV4("v_pointer_escape",
			"    let alias: ptr = left_base\n"+left+right+tail),
			AsyncInoutSuspensionRefusalPointerLeafV4},
		{"computed_offset", asyncInoutVariantV4("v_computed_offset", left+
			"    let step: Int = 4\n"+
			"    let right: Int = await read_offset(right_base, step, memory_cap)\n"+tail),
			AsyncInoutSuspensionRefusalPointerLeafV4},
		{"non_int_child", asyncInoutVariantV4("v_non_int_child", left+right+
			"    let ok: Bool = await flag(left)\n"+tail), AsyncInoutSuspensionRefusalCarrierV4},
		{"conditional_writeback", asyncInoutVariantV4("v_conditional_writeback", left+right+
			"    if left > 0:\n        out = left\n    return left\n"),
			AsyncInoutSuspensionRefusalEscapeV4},
		{"no_await", "\nasync func v_no_await(out: inout Int) -> Int:\n    out = 2\n" +
			"    return 2\n", AsyncInoutSuspensionRefusalScopeV4},
	}
	counts := map[string]int{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checked := asyncInoutCheckedV4(t, helpers+tc.source)
			id := "lib.async_memory.v_" + tc.name
			_, refusal := BuildAsyncInoutSuspensionCertificateV4(checked, id)
			if refusal == nil {
				t.Fatalf("%s certified an unproved inout root", tc.name)
			}
			if refusal.Code != tc.code {
				t.Fatalf("%s refusal = %s at %s (%s; P1 %s), want %s", tc.name, refusal.Code,
					refusal.Subject, refusal.Reason, refusal.PredecessorCode, tc.code)
			}
			_, again := BuildAsyncInoutSuspensionCertificateV4(checked, id)
			if again == nil || !reflect.DeepEqual(again, refusal) {
				t.Fatalf("%s refusal is not stable", tc.name)
			}
			if !strings.Contains(refusal.Error(), refusal.Code) || refusal.Source == "" {
				t.Fatalf("%s refusal lacks its code or source", tc.name)
			}
			counts[refusal.Code]++
		})
	}
	checked := asyncInoutCheckedV4(t, "")
	for _, item := range []struct {
		root string
		code string
	}{
		{"lib.async_memory.read_offset", AsyncInoutSuspensionRefusalScopeV4},
		{"lib.async_memory.missing", AsyncInoutSuspensionRefusalPredecessorV4},
	} {
		_, refusal := BuildAsyncInoutSuspensionCertificateV4(checked, item.root)
		if refusal == nil || refusal.Code != item.code {
			t.Fatalf("%s refusal = %+v, want %s", item.root, refusal, item.code)
		}
		counts[refusal.Code]++
	}
	_, refusal := BuildAsyncInoutSuspensionCertificateV4(nil, asyncInoutSetEighteenRootV4)
	if refusal == nil || refusal.Code != AsyncInoutSuspensionRefusalPredecessorV4 {
		t.Fatalf("nil checked refusal = %+v", refusal)
	}
	counts[AsyncInoutSuspensionRefusalPredecessorV4]++
	t.Logf("refused %d unproved roots: %v", len(cases)+3, counts)
}

func TestAsyncInoutSuspensionV4KeepsPointerRoots(t *testing.T) {
	programs := map[string]*CheckedProgram{}
	refused := map[int]int{}
	for _, row := range asyncPointerLeaseRowsV4() {
		checked := programs[row.pack]
		if checked == nil {
			checked = asyncPointerLeaseCheckedV4(t, asyncPointerLeasePackV4(t, row.pack))
			programs[row.pack] = checked
		}
		before, refusal := BuildAsyncPointerLeaseCertificateV4(checked, row.root)
		if refusal != nil {
			t.Fatalf("set %d %s P9 refused: %v", row.set, row.root, refusal)
		}
		_, inout := BuildAsyncInoutSuspensionCertificateV4(checked, row.root)
		if inout == nil || inout.Code != AsyncInoutSuspensionRefusalPointerRootsV4 ||
			inout.PredecessorCode != AsyncInoutSuspensionPointerRootCodeV4 ||
			!strings.Contains(inout.Reason, "corpus_unchanged=19,20,21,22") {
			t.Fatalf("set %d %s P10 refusal = %+v", row.set, row.root, inout)
		}
		after, refusal := BuildAsyncPointerLeaseCertificateV4(checked, row.root)
		if refusal != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("set %d %s P9 certificate changed", row.set, row.root)
		}
		if err := ValidateAsyncPointerLeaseCertificateV4(checked, after); err != nil {
			t.Fatalf("set %d %s P9 validate: %v", row.set, row.root, err)
		}
		refused[row.set]++
	}
	if !reflect.DeepEqual(refused, map[int]int{19: 1, 20: 2, 21: 2, 22: 2}) {
		t.Fatalf("refused sets = %v", refused)
	}
	memory := asyncInoutCheckedV4(t, "")
	_, refusal := BuildAsyncPointerLeaseCertificateV4(memory, asyncInoutSetEighteenRootV4)
	if refusal == nil || refusal.Code != AsyncPointerLeaseRefusalInoutPrerequisiteV4 {
		t.Fatalf("P9 set 18 refusal changed: %+v", refusal)
	}
	t.Logf("P10 left %v to P9; P9 set 18 still %s", refused, refusal.Code)
}

func TestAsyncInoutSuspensionV4PointerBindingMatchesPredecessor(t *testing.T) {
	_, certificate := asyncInoutCertificateV4(t)
	if AsyncInoutSuspensionPointerReadFlagV4 != runtimeabi.AsyncPointerLeaseFlagReadV4 {
		t.Fatalf("P10 read flag %d, P9 read flag %d", AsyncInoutSuspensionPointerReadFlagV4,
			runtimeabi.AsyncPointerLeaseFlagReadV4)
	}
	for _, leaf := range certificate.Carrier.PointerLeaves {
		if leaf.AccessFlags != runtimeabi.AsyncPointerLeaseFlagReadV4 {
			t.Fatalf("leaf %s access flags %d", leaf.ParamName, leaf.AccessFlags)
		}
		want := runtimeabi.AsyncPointerLeaseDigestTextV4("source_leaf", asyncInoutSetEighteenRootV4,
			leaf.ParamName, fmt.Sprint(leaf.ParamIndex), fmt.Sprint(leaf.FlatSlot), leaf.Target,
			leaf.TargetSourceBodyDigest, fmt.Sprint(leaf.OffsetBytes),
			fmt.Sprint(leaf.LimitOffsetExclusive))
		if leaf.SourceLeafDigest != want {
			t.Fatalf("leaf %s digest %s, want P9 formula %s", leaf.ParamName,
				leaf.SourceLeafDigest, want)
		}
	}
	for _, row := range asyncPointerLeaseRowsV4() {
		checked := asyncPointerLeaseCheckedV4(t, asyncPointerLeasePackV4(t, row.pack))
		pointer, refusal := BuildAsyncPointerLeaseCertificateV4(checked, row.root)
		if refusal != nil {
			t.Fatal(refusal)
		}
		got := asyncInoutPointerLeafDigestPartsV4(pointer.FunctionID, pointer.SourceParamName,
			pointer.SourceParamIndex, pointer.SourceFlatSlot, pointer.Target,
			pointer.TargetSourceBodyDigest, pointer.OffsetBytes, pointer.LimitOffsetExclusive)
		if got != pointer.SourceLeafDigest {
			t.Fatalf("%s: P10 leaf formula %s, P9 leaf %s", row.root, got,
				pointer.SourceLeafDigest)
		}
	}
	t.Logf("%d relay_sum leaves and %d P9 leaves share one formula",
		len(certificate.Carrier.PointerLeaves), len(asyncPointerLeaseRowsV4()))
}

// asyncInoutMutationsV4 returns one mutation per scalar leaf and per slice of
// the certificate, addressed by a reflect path.
func asyncInoutMutationsV4(value reflect.Value, path string, out map[string]func(reflect.Value)) {
	switch value.Kind() {
	case reflect.Struct:
		for index := 0; index < value.NumField(); index++ {
			name := path + "." + value.Type().Field(index).Name
			asyncInoutMutationsV4(value.Field(index), name, out)
		}
	case reflect.Slice:
		if value.Len() > 0 {
			out[path+"[drop]"] = nil
			for index := 0; index < value.Len(); index++ {
				asyncInoutMutationsV4(value.Index(index), fmt.Sprintf("%s[%d]", path, index), out)
			}
		}
		out[path+"[grow]"] = nil
	default:
		out[path] = nil
	}
}

func asyncInoutResolveV4(root reflect.Value, path string) (reflect.Value, string) {
	parts := strings.Split(strings.TrimPrefix(path, "."), ".")
	value := root
	for index, part := range parts {
		name, suffix, _ := strings.Cut(part, "[")
		if name != "" {
			value = value.FieldByName(name)
		}
		for suffix != "" {
			token, rest, _ := strings.Cut(suffix, "]")
			suffix = strings.TrimPrefix(rest, "[")
			if token == "drop" || token == "grow" {
				if index != len(parts)-1 || suffix != "" {
					panic("slice action is not terminal: " + path)
				}
				return value, token
			}
			var element int
			fmt.Sscan(token, &element)
			value = value.Index(element)
		}
	}
	return value, ""
}

func TestAsyncInoutSuspensionV4RejectsCertificateMutations(t *testing.T) {
	checked, certificate := asyncInoutCertificateV4(t)
	paths := map[string]func(reflect.Value){}
	asyncInoutMutationsV4(reflect.ValueOf(certificate), "", paths)
	rejected, total := 0, 0
	for path := range paths {
		for _, restamp := range []bool{false, true} {
			if path == ".Digest" && restamp {
				continue
			}
			mutant := asyncInoutDeepCopyV4(t, certificate)
			target, action := asyncInoutResolveV4(reflect.ValueOf(&mutant).Elem(), path)
			switch {
			case action == "drop":
				target.Set(target.Slice(0, target.Len()-1))
			case action == "grow":
				target.Set(reflect.Append(target, reflect.New(target.Type().Elem()).Elem()))
			case target.Kind() == reflect.String:
				target.SetString(target.String() + "x")
			case target.Kind() == reflect.Int:
				target.SetInt(target.Int() + 1)
			case target.Kind() >= reflect.Uint8 && target.Kind() <= reflect.Uint64:
				target.SetUint(target.Uint() ^ 2)
			default:
				t.Fatalf("%s kind %s has no mutation", path, target.Kind())
			}
			if restamp {
				digest, err := asyncInoutCertificateDigestV4(mutant)
				if err != nil {
					t.Fatal(err)
				}
				mutant.Digest = digest
			}
			total++
			if err := ValidateAsyncInoutSuspensionCertificateV4(checked, mutant); err == nil {
				t.Errorf("mutation %s (restamp=%v) was accepted", path, restamp)
				continue
			}
			if restamp {
				if err := VerifyAsyncInoutSuspensionCertificateIntegrityV4(mutant); err != nil &&
					strings.Contains(err.Error(), "certificate digest differs") {
					t.Errorf("restamped mutation %s failed only on its digest", path)
				}
			}
			rejected++
		}
	}
	if rejected != total || total < 150 {
		t.Fatalf("rejected %d of %d mutations", rejected, total)
	}
	t.Logf("rejected %d of %d certificate mutations over %d paths", rejected, total, len(paths))
}

func asyncInoutDeepCopyV4(
	t *testing.T,
	certificate AsyncInoutSuspensionCertificateV4,
) AsyncInoutSuspensionCertificateV4 {
	t.Helper()
	var copied AsyncInoutSuspensionCertificateV4
	reflectDeepCopyV4(reflect.ValueOf(&copied).Elem(), reflect.ValueOf(certificate))
	if !reflect.DeepEqual(copied, certificate) {
		t.Fatal("deep copy differs")
	}
	return copied
}

func reflectDeepCopyV4(dst, src reflect.Value) {
	switch src.Kind() {
	case reflect.Struct:
		for index := 0; index < src.NumField(); index++ {
			reflectDeepCopyV4(dst.Field(index), src.Field(index))
		}
	case reflect.Slice:
		if src.IsNil() {
			return
		}
		dst.Set(reflect.MakeSlice(src.Type(), src.Len(), src.Len()))
		for index := 0; index < src.Len(); index++ {
			reflectDeepCopyV4(dst.Index(index), src.Index(index))
		}
	default:
		dst.Set(src)
	}
}

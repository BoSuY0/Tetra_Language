package memoryfacts

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// normalizeClaimReferenceForTest is the whole rule of normalizeClaim.
func normalizeClaimReferenceForTest(claim string) string {
	return strings.ToLower(strings.TrimSpace(claim))
}

// capMemAuthorizationContextReferenceForTest is the whole rule of
// capMemAuthorizationContext.
func capMemAuthorizationContextReferenceForTest(validatorName string, reason string) bool {
	context := strings.ToLower(
		strings.TrimSpace(validatorName) + " " + strings.TrimSpace(reason),
	)
	return strings.Contains(context, "cap.mem") || strings.Contains(context, "cap_mem")
}

// textsWithEachByteForTest returns base with every byte value put in place of
// each of its bytes and put in at each gap.
func textsWithEachByteForTest(base string) []string {
	texts := []string{base}
	for index := 0; index <= len(base); index++ {
		for value := 0; value < 256; value++ {
			char := string([]byte{byte(value)})
			texts = append(texts, base[:index]+char+base[index:])
			if index < len(base) {
				texts = append(texts, base[:index]+char+base[index+1:])
			}
		}
	}
	return texts
}

// The one-pass answer of normalizeClaim is the trimmed, lowercased claim.
// Every byte value is tried at every place of a canonical claim, which covers
// capitals, each kind of ASCII space, control bytes, and bytes that start,
// continue or break a rune.
func TestNormalizeClaimAnswersLikeTrimAndLower(t *testing.T) {
	claims := []string{
		"", " ", "x", "X", " x", "x ", "a b", "A B", "\ta\n", "a\x00", "\x7f", "a\x7fb",
		"\xc3\x89cole", "\xc3\xa9cole", "x\xc2\xa0", "\xc2\xa0x", "x\xc2\x85", "\xe2\x84\xaa",
		"\xff", "a\xffB", "\xe3\x80\x80x\xe3\x80\x80", "NO_ALIAS", "Bounds.Check.Eliminated",
	}
	claims = append(claims, textsWithEachByteForTest(ClaimBoundsCheckEliminated)...)
	claims = append(claims, textsWithEachByteForTest("a.b_c-1")...)
	unchanged, changed := 0, 0
	for _, claim := range claims {
		want := normalizeClaimReferenceForTest(claim)
		if got := normalizeClaim(claim); got != want {
			t.Fatalf("normalizeClaim(%q) = %q, want %q", claim, got, want)
		}
		if want == claim {
			unchanged++
		} else {
			changed++
		}
	}
	if unchanged < 1000 || changed < 500 {
		t.Fatalf("the sweep left %d claims as they were and changed %d", unchanged, changed)
	}
}

// Searching each ASCII text as it stands answers like searching the trimmed,
// joined, lowercased context.
func TestCapMemAuthorizationContextAnswersLikeTheJoinedContext(t *testing.T) {
	parts := []string{
		"", " ", "cap.mem", "cap_mem", "CAP.MEM", "CAP_MEM", "Cap.Mem", "cAp_mEm",
		"cap", ".mem", "_mem", "cap.", "cap_", "mem", "cap.me", "ap.mem", "c", "m",
		"cap mem", "cap-mem", "cap..mem", "cap._mem", "capcap.mem", "cap.memcap.mem",
		"ccap.mem", "cap.cap_mem", "cacap.mem", "cap.mecap.mem",
		" cap.mem ", "\tcap_mem\n", "xcap.memx", "x cap_mem x", "cap. mem", "cap .mem",
		"island.kernel", "validator: cap.mem authority", "reason with CAP_MEM inside",
		"cap.m\xc3\xa9m", "\xc3\xa9 cap.mem", "cap.mem \xc3\xa9", "\xff cap.mem", "cap_mem\xff",
		"\xe2\x84\xaa cap.mem", "cap\xc2\xa0.mem", "\xc2\xa0cap.mem\xc2\xa0", "CAP.M\xc3\x89M",
		"cap.me\x00m", "cap\x00.mem", "\x00cap.mem\x00", "cap.mem\x7f", "cap.me",
		"cap.mEM", "cAP_MEm", "Cap.me", "ca", "cap.m", "xxxxxxcap.me", "xxxxxxcap.mem",
		"cap.mem checked twice", "CAP_MEM, then a second clause", "c cap.mem c cap.me",
	}
	authorized, refused := 0, 0
	compare := func(validatorName, reason string) {
		t.Helper()
		want := capMemAuthorizationContextReferenceForTest(validatorName, reason)
		if got := capMemAuthorizationContext(validatorName, reason); got != want {
			t.Fatalf("capMemAuthorizationContext(%q, %q) = %v, want %v",
				validatorName, reason, got, want)
		}
		if got := CapMemAuthorizationContext(validatorName, reason); got != want {
			t.Fatalf("CapMemAuthorizationContext(%q, %q) = %v, want %v",
				validatorName, reason, got, want)
		}
		if want {
			authorized++
		} else {
			refused++
		}
	}
	for _, validatorName := range parts {
		for _, reason := range parts {
			compare(validatorName, reason)
		}
	}
	// Every byte value at every place of each spelling, on either side.
	for _, base := range []string{"cap.mem", "CAP_MEM", "xcap_mem", "cap.memx"} {
		for _, text := range textsWithEachByteForTest(base) {
			compare(text, "")
			compare("", text)
			compare(text, "plain")
			compare("\xc3\xa9", text)
		}
	}
	// A spelling cut between the two texts is not a mention: a space joins them.
	for cut := 1; cut < len("cap.mem"); cut++ {
		compare("cap.mem"[:cut], "cap.mem"[cut:])
		compare("CAP_MEM"[:cut], "CAP_MEM"[cut:])
		if capMemAuthorizationContext("cap.mem"[:cut], "cap.mem"[cut:]) {
			t.Fatalf("a spelling cut at %d between the two texts counts as a mention", cut)
		}
	}
	if authorized < 2000 || refused < 2000 {
		t.Fatalf("the sweep authorized %d contexts and refused %d", authorized, refused)
	}
}

// validateReleaseGuardIDsReferenceForTest is the guard rule with its set of
// seen guards built for every fact, as it was before facts with no guard
// returned early.
func validateReleaseGuardIDsReferenceForTest(f Fact) error {
	seen := map[string]struct{}{}
	for _, guardID := range f.ReleaseGuardIDs {
		guardID = strings.TrimSpace(guardID)
		if guardID == "" {
			return fmt.Errorf(
				"memoryfacts: release fact %q has empty guard ID",
				f.ID,
			)
		}
		if _, duplicate := seen[guardID]; duplicate {
			return fmt.Errorf(
				"memoryfacts: release fact %q duplicates guard %q",
				f.ID,
				guardID,
			)
		}
		seen[guardID] = struct{}{}
	}
	return nil
}

func TestValidateReleaseGuardIDsKeepsItsRulingsAndMessages(t *testing.T) {
	for _, test := range []struct {
		guards []string
		want   string
	}{
		{nil, ""},
		{[]string{}, ""},
		{[]string{"a"}, ""},
		{[]string{"a", "b", "c"}, ""},
		{[]string{" a ", "b"}, ""},
		{[]string{""}, `memoryfacts: release fact "release:fact" has empty guard ID`},
		{[]string{" \t"}, `memoryfacts: release fact "release:fact" has empty guard ID`},
		{[]string{"a", ""}, `memoryfacts: release fact "release:fact" has empty guard ID`},
		{[]string{"a", "a"}, `memoryfacts: release fact "release:fact" duplicates guard "a"`},
		{[]string{"a", " a "}, `memoryfacts: release fact "release:fact" duplicates guard "a"`},
		{
			[]string{"a", "b", "a", ""},
			`memoryfacts: release fact "release:fact" duplicates guard "a"`,
		},
		{
			[]string{"", "a", "a"},
			`memoryfacts: release fact "release:fact" has empty guard ID`,
		},
	} {
		fact := Fact{ID: "release:fact", ReleaseGuardIDs: test.guards}
		got := ""
		if err := validateReleaseGuardIDs(&fact); err != nil {
			got = err.Error()
		}
		reference := ""
		if err := validateReleaseGuardIDsReferenceForTest(fact); err != nil {
			reference = err.Error()
		}
		if got != test.want || reference != test.want {
			t.Fatalf("guards %q: error = %q, the rule with the set built first gives %q, want %q",
				test.guards, got, reference, test.want)
		}
	}
}

// factsForValidationReadOnlyTest builds the same facts on each call: accepted
// and refused ones, with every field kind validation reads.
func factsForValidationReadOnlyTest() []Fact {
	plain := Fact{
		ID:              "fact:plain",
		FunctionID:      "main",
		ValueID:         "v",
		SourceStage:     StagePLIR,
		ProvenanceClass: ProvenanceSafeKnown,
		UnsafeClass:     UnsafeSafe,
		Claim:           ClaimProvenanceKnown,
		ValidationState: ValidationNotRun,
	}
	spaced := plain
	spaced.ID = "fact:spaced"
	spaced.Claim = "  Provenance_Known "
	spaced.ValidatorName = " CAP.MEM validator "
	spaced.DerivedFactIDs = []FactID{"fact:z", "fact:a"}

	mixed := plain
	mixed.ID = "fact:mixed"
	mixed.Claim = " Provenance_Known\t"
	mixed.ValidatorName = "Cap. Mem"
	mixed.DerivedFactIDs = []FactID{"fact:z", "fact:a"}

	child := plain
	child.ID = "fact:child"
	child.ParentFactID = "fact:parent"

	orphan := plain
	orphan.ID = "fact:orphan"
	orphan.ParentFactID = "fact:missing"

	unknown := plain
	unknown.ID = "fact:unknown"
	unknown.ProvenanceClass = ProvenanceUnsafeUnknown
	unknown.UnsafeClass = UnsafeUnknown

	island := plain
	island.ID = "fact:island"
	island.IslandID = " island "
	island.StoragePlan = StorageExplicitIsland

	descriptor := validReleaseFactForTest(ClaimReleaseDescriptor)
	descriptor.ID = "fact:descriptor"
	descriptor.ReleaseBindingID = ""
	descriptor.ReleaseBindingDigest = ""
	descriptor.ReleaseValueID = ""
	descriptor.ReleaseBirthID = ""
	descriptor.ReleaseGuardIDs = []string{" zeta ", "alpha"}

	duplicate := descriptor
	duplicate.ID = "fact:duplicate"
	duplicate.ReleaseGuardIDs = []string{"guard", " guard"}

	token := validReleaseFactForTest(ClaimReleaseTokenBinding)
	token.ID = "fact:token"
	ordinal := uint32(3)
	token.ReleaseTokenOrdinal = &ordinal
	token.ReleaseAllocationKind = "alloc_intent"
	token.ReleaseAllocationValueID = "allocation"

	flag := validReleaseFactForTest(ClaimReleaseDropFlagBinding)
	flag.ID = "fact:flag"
	word, bit := uint32(1), uint8(7)
	flag.ReleaseDropFlagID = "initialized"
	flag.ReleaseDropFlagMode = "bitset"
	flag.ReleaseDropFlagStateValueID = "state"
	flag.ReleaseDropFlagWordIndex = &word
	flag.ReleaseDropFlagBitIndex = &bit

	use := validReleaseFactForTest(ClaimReleaseUse)
	use.ID = "fact:use"
	use.ReleaseUseRole = "consume"

	badUse := validReleaseFactForTest(ClaimReleaseUse)
	badUse.ID = "fact:bad-use"
	badUse.ReleaseUseRole = "borrow"

	facts := []Fact{
		plain, spaced, mixed, child, orphan, unknown, island, descriptor, duplicate, token,
		flag, use, badUse, {},
	}
	// The defaults a graph fills in before it validates a new fact.
	for index := range facts {
		if facts[index].ID == "" {
			continue
		}
		facts[index].ProgramID = "program"
		if facts[index].ValidationState == "" {
			facts[index].ValidationState = ValidationNotRun
		}
		if facts[index].CostClass == "" {
			facts[index].CostClass = inferCostClass(&facts[index])
		}
	}
	return facts
}

// Validation and cost inference get a pointer to the fact. They read it and
// leave every field, slice element and pointed-to number as it was, for
// accepted and for refused facts.
func TestFactValidationLeavesTheFactAsItWas(t *testing.T) {
	graph := NewGraph("program")
	parent := factsForValidationReadOnlyTest()[0]
	parent.ID = "fact:parent"
	if _, err := graph.AddFact(parent); err != nil {
		t.Fatal(err)
	}
	facts := factsForValidationReadOnlyTest()
	untouched := factsForValidationReadOnlyTest()
	accepted, refused := 0, 0
	for index := range facts {
		err := graph.validateFact(&facts[index])
		if err == nil {
			accepted++
		} else {
			refused++
		}
		if !reflect.DeepEqual(facts[index], untouched[index]) {
			t.Fatalf("validating fact %q (%v) changed it:\n got %+v\nwant %+v",
				untouched[index].ID, err, facts[index], untouched[index])
		}
		inferCostClass(&facts[index])
		isUnsafeUnknown(&facts[index])
		islandBackedFact(&facts[index])
		requiresLoweredArtifact(&facts[index])
		zeroCostProvenClaimDisallowed(&facts[index])
		factClaimLevelForCost(&facts[index])
		_ = validateReleaseFact(&facts[index])
		if !reflect.DeepEqual(facts[index], untouched[index]) {
			t.Fatalf("a validation helper changed fact %q", untouched[index].ID)
		}
	}
	if accepted < 7 || refused < 6 {
		t.Fatalf("validation accepted %d facts and refused %d", accepted, refused)
	}

	// The whole-graph check reads the stored facts and leaves them as they were.
	stored := NewGraph("program")
	if _, err := stored.AddFact(parent); err != nil {
		t.Fatal(err)
	}
	for _, fact := range factsForValidationReadOnlyTest() {
		_, _ = stored.AddFact(fact)
	}
	before := stored.Facts()
	if len(before) < 7 {
		t.Fatalf("only %d facts were stored", len(before))
	}
	if err := stored.Validate(); err != nil {
		t.Fatalf("stored facts do not validate: %v", err)
	}
	if after := stored.Facts(); !reflect.DeepEqual(after, before) {
		t.Fatalf("Validate changed the stored facts:\n got %+v\nwant %+v", after, before)
	}
}
